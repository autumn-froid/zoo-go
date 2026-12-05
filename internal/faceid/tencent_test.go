package faceid

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return fn(r)
}

func TestTencentClientSignAndDetectFlow(t *testing.T) {
	var seenActions []string
	mockTransport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "TC3-HMAC-SHA256 Credential=AKID_TEST/2026-12-05/faceid/tc3_request, SignedHeaders=content-type;host, Signature=") {
			t.Errorf("unexpected Authorization header: %s", auth)
		}
		if r.Header.Get("X-TC-Version") != DefaultAPIVersion {
			t.Errorf("X-TC-Version = %s", r.Header.Get("X-TC-Version"))
		}
		action := r.Header.Get("X-TC-Action")
		seenActions = append(seenActions, action)

		var reqBody map[string]any
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		var respBody string
		switch action {
		case "DetectAuth":
			if reqBody["RuleId"] != "rule_01" || reqBody["Name"] != "张三" {
				t.Errorf("unexpected DetectAuth payload: %+v", reqBody)
			}
			respBody = `{"Response":{"BizToken":"biz_abc123","Url":"https://open.weixin.qq.com/faceid/mock","RequestId":"req_1"}}`
		case "GetDetectInfoEnhanced":
			switch reqBody["BizToken"] {
			case "biz_abc123":
				respBody = `{"Response":{"Text":{"ErrCode":0,"ErrMsg":"Success","Name":"张三","IdCard":"11010519900307123X","Comparestatus":0,"Comparemsg":"Success","Sim":"96.5","Livestatus":0,"Livemsg":"Success"}}}`
			case "biz_fail":
				respBody = `{"Response":{"Text":{"ErrCode":1001,"ErrMsg":"Failed","Comparestatus":-1,"Comparemsg":"人脸比对相似度过低","Sim":"41.2","Livestatus":0,"Livemsg":"Success"}}}`
			case "biz_pending":
				respBody = `{"Response":{"Error":{"Code":"FailedOperation.UnFinished","Message":"not finished"}}}`
			}
		default:
			t.Errorf("unexpected action: %s", action)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(respBody)),
		}, nil
	})

	client, err := NewTencentClient(TencentConfig{
		SecretID:   "AKID_TEST",
		SecretKey:  "SECRET_TEST",
		RuleID:     "rule_01",
		HTTPClient: &http.Client{Transport: mockTransport},
	})
	if err != nil {
		t.Fatalf("NewTencentClient() error = %v", err)
	}
	client.now = func() time.Time { return time.Date(2026, 12, 5, 7, 0, 0, 0, time.UTC) }

	startRes, err := client.StartDetectAuth(context.Background(), StartAuthRequest{
		UserID:   "u_1",
		RealName: "张三",
		IDNumber: "11010519900307123X",
	})
	if err != nil {
		t.Fatalf("StartDetectAuth() error = %v", err)
	}
	if startRes.BizToken != "biz_abc123" || !strings.HasPrefix(startRes.VerifyURL, "https://") {
		t.Fatalf("unexpected startRes: %+v", startRes)
	}

	passRes, err := client.GetDetectResult(context.Background(), "biz_abc123")
	if err != nil {
		t.Fatalf("GetDetectResult(pass) error = %v", err)
	}
	if !passRes.Passed || passRes.Pending || passRes.Similarity != 96.5 {
		t.Fatalf("unexpected passRes: %+v", passRes)
	}

	failRes, err := client.GetDetectResult(context.Background(), "biz_fail")
	if err != nil {
		t.Fatalf("GetDetectResult(fail) error = %v", err)
	}
	if failRes.Passed || failRes.Pending || !strings.Contains(failRes.Reason, "相似度过低") {
		t.Fatalf("unexpected failRes: %+v", failRes)
	}

	pendRes, err := client.GetDetectResult(context.Background(), "biz_pending")
	if err != nil {
		t.Fatalf("GetDetectResult(pending) error = %v", err)
	}
	if pendRes.Passed || !pendRes.Pending {
		t.Fatalf("unexpected pendRes: %+v", pendRes)
	}
	if len(seenActions) != 4 {
		t.Fatalf("seenActions = %v, want 4 calls", seenActions)
	}
}
