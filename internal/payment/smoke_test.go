package payment

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zoo-go/internal/store"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return fn(r)
}

func TestSmokePaymentOneFenEndToEndWithCallback(t *testing.T) {
	st, err := store.New(filepath.Join(t.TempDir(), "smoke.db"))
	if err != nil {
		t.Fatalf("store.New() error = %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	now := time.Unix(1_800_000_000, 0)
	session, err := st.Login("o_real_wechat_openid_001", "真机测试主人", "", "", now)
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	merchantKey := generateRSAKey(t)
	platformKey := generateRSAKey(t)
	apiKey := "01234567890123456789012345678901"

	var capturedOutTradeNo string
	var capturedTotal float64
	mockTransport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		verifyAuthorization(t, r.Header.Get("Authorization"), &merchantKey.PublicKey, r.Method, r.URL.RequestURI(), body)
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		capturedOutTradeNo, _ = payload["out_trade_no"].(string)
		amountMap, _ := payload["amount"].(map[string]any)
		capturedTotal, _ = amountMap["total"].(float64)

		respBody := []byte(`{"prepay_id":"wx_smoke_prepay_001"}`)
		ts := "1800000000"
		nonce := "smoke-resp-nonce"
		msg := strings.Join([]string{ts, nonce, string(respBody), ""}, "\n")
		hdr := http.Header{}
		hdr.Set("Content-Type", "application/json")
		hdr.Set("Wechatpay-Timestamp", ts)
		hdr.Set("Wechatpay-Nonce", nonce)
		hdr.Set("Wechatpay-Signature", signForTest(t, platformKey, msg))
		hdr.Set("Wechatpay-Serial", "PUB_KEY_ID_TEST")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     hdr,
			Body:       io.NopCloser(strings.NewReader(string(respBody))),
		}, nil
	})

	client := newTestClient(t, merchantKey, platformKey, apiKey, "https://api.mch.weixin.qq.com", now)
	client.httpClient = &http.Client{Transport: mockTransport}

	svc := NewService(st, client, nil)
	svc.now = func() time.Time { return now }

	// 1. Create 0.01 CNY (1 fen) JSAPI payment challenge.
	challenge, err := svc.CreateSmokeChallenge(context.Background(), session.Profile.ID, 1)
	if err != nil {
		t.Fatalf("CreateSmokeChallenge() error = %v", err)
	}
	if capturedTotal != 1 {
		t.Fatalf("JSAPI amount.total = %v, want 1 (0.01 CNY)", capturedTotal)
	}
	if len(capturedOutTradeNo) > 32 || !strings.HasPrefix(capturedOutTradeNo, store.SmokeOutTradeNoPrefix) {
		t.Fatalf("unexpected out_trade_no: %q (len=%d)", capturedOutTradeNo, len(capturedOutTradeNo))
	}
	if challenge.Params.Package != "prepay_id=wx_smoke_prepay_001" || challenge.Params.SignType != "RSA" {
		t.Fatalf("unexpected wx.requestPayment params: %+v", challenge.Params)
	}
	// Verify wx.requestPayment paySign matches merchant RSA private key.
	paySignMsg := "wx-app-id\n" + challenge.Params.TimeStamp + "\n" + challenge.Params.NonceStr + "\n" + challenge.Params.Package + "\n"
	verifySignature(t, &merchantKey.PublicKey, paySignMsg, challenge.Params.PaySign)

	// 2. Simulate real WeChat Pay async callback notification (/v1/payments/wechat/notify).
	plaintext, _ := json.Marshal(map[string]any{
		"appid":          "wx-app-id",
		"mchid":          "1900000001",
		"out_trade_no":   capturedOutTradeNo,
		"transaction_id": "42000000999999",
		"trade_state":    "SUCCESS",
		"success_time":   "2026-12-12T11:35:00+08:00",
		"amount":         map[string]any{"total": 1},
	})
	nonce := "1234567890ab"
	aad := "transaction"
	ciphertext := encryptNotification(t, []byte(apiKey), nonce, plaintext, aad)
	envelope, _ := json.Marshal(map[string]any{
		"id":         "ev_smoke_1",
		"event_type": "TRANSACTION.SUCCESS",
		"resource": map[string]any{
			"algorithm":       "AEAD_AES_256_GCM",
			"ciphertext":      ciphertext,
			"associated_data": aad,
			"nonce":           nonce,
			"original_type":   "transaction",
		},
	})
	cbTS := formatInt(now.Unix())
	cbNonce := "cb-smoke-nonce"
	cbMsg := strings.Join([]string{cbTS, cbNonce, string(envelope), ""}, "\n")
	cbHeader := http.Header{}
	cbHeader.Set("Wechatpay-Timestamp", cbTS)
	cbHeader.Set("Wechatpay-Nonce", cbNonce)
	cbHeader.Set("Wechatpay-Signature", signForTest(t, platformKey, cbMsg))
	cbHeader.Set("Wechatpay-Serial", "PUB_KEY_ID_TEST")

	handled, err := svc.HandlePaymentNotification(cbHeader, envelope)
	if err != nil || !handled {
		t.Fatalf("HandlePaymentNotification() handled=%v err=%v", handled, err)
	}

	// 3. Verify smoke order is PAID and marked notifyVerified=true.
	synced, err := svc.SyncSmokePayment(context.Background(), session.Profile.ID, capturedOutTradeNo)
	if err != nil {
		t.Fatalf("SyncSmokePayment() error = %v", err)
	}
	if synced.Status != "PAID" || !synced.NotifyVerified || synced.WeChatTransactionID != "42000000999999" || synced.NotifiedAt == nil {
		t.Fatalf("unexpected synced smoke order: %+v", synced)
	}
}
