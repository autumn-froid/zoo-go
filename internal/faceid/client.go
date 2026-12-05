package faceid

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	DefaultEndpoint         = "faceid.tencentcloudapi.com"
	DefaultRegion           = "ap-beijing"
	DefaultAPIVersion       = "2018-03-01"
	DefaultService          = "faceid"
	DefaultMiniProgramAppID = "wx1ece204642793251" // 腾讯慧眼人脸核身官方小程序 AppID
)

// Provider abstracts real-name + liveness facial identity verification (e.g. Tencent Cloud FaceID / 慧眼).
type Provider interface {
	Name() string
	MiniProgramAppID() string
	StartDetectAuth(ctx context.Context, req StartAuthRequest) (StartAuthResponse, error)
	GetDetectResult(ctx context.Context, bizToken string) (DetectResult, error)
}

type StartAuthRequest struct {
	UserID      string
	RealName    string
	IDNumber    string
	RedirectURL string
}

type StartAuthResponse struct {
	BizToken  string `json:"bizToken"`
	VerifyURL string `json:"verifyUrl"`
	RequestID string `json:"requestId,omitempty"`
}

type DetectResult struct {
	BizToken   string  `json:"bizToken"`
	Passed     bool    `json:"passed"`
	Pending    bool    `json:"pending"`
	Reason     string  `json:"reason,omitempty"`
	Similarity float64 `json:"similarity,omitempty"`
	RealName   string  `json:"realName,omitempty"`
	IDNumber   string  `json:"idNumber,omitempty"`
	RawJSON    string  `json:"-"`
}

type TencentConfig struct {
	SecretID         string
	SecretKey        string
	RuleID           string
	Region           string
	Endpoint         string
	RedirectURL      string
	MiniProgramAppID string
	HTTPClient       *http.Client
}

type TencentClient struct {
	secretID    string
	secretKey   string
	ruleID      string
	region      string
	endpoint    string
	redirectURL string
	mpAppID     string
	httpClient  *http.Client
	now         func() time.Time
}

func NewTencentClient(cfg TencentConfig) (*TencentClient, error) {
	secretID := strings.TrimSpace(cfg.SecretID)
	secretKey := strings.TrimSpace(cfg.SecretKey)
	ruleID := strings.TrimSpace(cfg.RuleID)
	if secretID == "" || secretKey == "" || ruleID == "" {
		return nil, errors.New("TENCENT_FACEID_SECRET_ID, TENCENT_FACEID_SECRET_KEY, and TENCENT_FACEID_RULE_ID are required")
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = DefaultRegion
	}
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	mpAppID := strings.TrimSpace(cfg.MiniProgramAppID)
	if mpAppID == "" {
		mpAppID = DefaultMiniProgramAppID
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 12 * time.Second}
	}
	return &TencentClient{
		secretID:    secretID,
		secretKey:   secretKey,
		ruleID:      ruleID,
		region:      region,
		endpoint:    endpoint,
		redirectURL: strings.TrimSpace(cfg.RedirectURL),
		mpAppID:     mpAppID,
		httpClient:  httpClient,
		now:         time.Now,
	}, nil
}

func (c *TencentClient) Name() string {
	return "TENCENT_FACEID"
}

func (c *TencentClient) MiniProgramAppID() string {
	return c.mpAppID
}

func (c *TencentClient) StartDetectAuth(ctx context.Context, req StartAuthRequest) (StartAuthResponse, error) {
	payload := map[string]any{
		"RuleId": c.ruleID,
		"IdCard": strings.TrimSpace(req.IDNumber),
		"Name":   strings.TrimSpace(req.RealName),
	}
	redirect := strings.TrimSpace(req.RedirectURL)
	if redirect == "" {
		redirect = c.redirectURL
	}
	if redirect != "" {
		payload["RedirectUrl"] = redirect
	}
	if strings.TrimSpace(req.UserID) != "" {
		payload["Extra"] = strings.TrimSpace(req.UserID)
	}
	raw, err := c.call(ctx, "DetectAuth", payload)
	if err != nil {
		return StartAuthResponse{}, err
	}
	var env struct {
		Response struct {
			Url       string `json:"Url"`
			BizToken  string `json:"BizToken"`
			RequestId string `json:"RequestId"`
			Error     *struct {
				Code    string `json:"Code"`
				Message string `json:"Message"`
			} `json:"Error"`
		} `json:"Response"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return StartAuthResponse{}, fmt.Errorf("decode DetectAuth response: %w", err)
	}
	if env.Response.Error != nil {
		return StartAuthResponse{}, fmt.Errorf("tencent faceid DetectAuth %s: %s", env.Response.Error.Code, env.Response.Error.Message)
	}
	if strings.TrimSpace(env.Response.BizToken) == "" {
		return StartAuthResponse{}, errors.New("tencent faceid DetectAuth returned empty BizToken")
	}
	return StartAuthResponse{
		BizToken:  env.Response.BizToken,
		VerifyURL: env.Response.Url,
		RequestID: env.Response.RequestId,
	}, nil
}

// GetDetectResult fetches text-only verification status (InfoType="1") from Tencent Cloud FaceID
// so no raw biometric/ID images need to be persisted on our servers.
func (c *TencentClient) GetDetectResult(ctx context.Context, bizToken string) (DetectResult, error) {
	bizToken = strings.TrimSpace(bizToken)
	if bizToken == "" {
		return DetectResult{}, errors.New("bizToken is required")
	}
	payload := map[string]any{
		"BizToken": bizToken,
		"RuleId":   c.ruleID,
		"InfoType": "1",
	}
	raw, err := c.call(ctx, "GetDetectInfoEnhanced", payload)
	if err != nil {
		return DetectResult{}, err
	}
	var env struct {
		Response struct {
			Text *struct {
				ErrCode       int     `json:"ErrCode"`
				ErrMsg        string  `json:"ErrMsg"`
				IdCard        string  `json:"IdCard"`
				Name          string  `json:"Name"`
				Comparestatus int     `json:"Comparestatus"`
				Comparemsg    string  `json:"Comparemsg"`
				Sim           string  `json:"Sim"`
				Livestatus    int     `json:"Livestatus"`
				Livemsg       string  `json:"Livemsg"`
				SimFloat      float64 `json:"-"`
			} `json:"Text"`
			Error *struct {
				Code    string `json:"Code"`
				Message string `json:"Message"`
			} `json:"Error"`
		} `json:"Response"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return DetectResult{}, fmt.Errorf("decode GetDetectInfoEnhanced response: %w", err)
	}
	if env.Response.Error != nil {
		// Unfinished verification sessions return FailedOperation.UnFinished or similar codes.
		code := env.Response.Error.Code
		if strings.Contains(code, "UnFinished") || strings.Contains(code, "NotFinish") {
			return DetectResult{
				BizToken: bizToken,
				Pending:  true,
				Reason:   "人脸核身尚未完成，请先在腾讯慧眼页面完成认证",
				RawJSON:  string(raw),
			}, nil
		}
		return DetectResult{}, fmt.Errorf("tencent faceid GetDetectInfoEnhanced %s: %s", code, env.Response.Error.Message)
	}
	res := DetectResult{
		BizToken: bizToken,
		RawJSON:  string(raw),
	}
	if env.Response.Text == nil {
		res.Pending = true
		res.Reason = "人脸核身结果尚未生成，请稍后再查"
		return res, nil
	}
	txt := env.Response.Text
	res.RealName = strings.TrimSpace(txt.Name)
	res.IDNumber = strings.TrimSpace(txt.IdCard)
	if txt.Sim != "" {
		_, _ = fmt.Sscanf(txt.Sim, "%f", &res.Similarity)
	}
	if txt.ErrCode == 0 && txt.Livestatus == 0 && txt.Comparestatus == 0 {
		res.Passed = true
		return res, nil
	}
	// Build a concise human-readable failure reason.
	reasons := []string{}
	if txt.Livestatus != 0 && strings.TrimSpace(txt.Livemsg) != "" {
		reasons = append(reasons, txt.Livemsg)
	}
	if txt.Comparestatus != 0 && strings.TrimSpace(txt.Comparemsg) != "" {
		reasons = append(reasons, txt.Comparemsg)
	}
	if len(reasons) == 0 && strings.TrimSpace(txt.ErrMsg) != "" {
		reasons = append(reasons, txt.ErrMsg)
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "人脸核身未通过，请确认本人光线充足后重试")
	}
	res.Reason = strings.Join(reasons, "；")
	return res, nil
}

func (c *TencentClient) call(ctx context.Context, action string, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	scheme := "https://"
	host := c.endpoint
	if strings.HasPrefix(host, "http://") {
		scheme = "http://"
		host = strings.TrimPrefix(host, "http://")
	} else if strings.HasPrefix(host, "https://") {
		host = strings.TrimPrefix(host, "https://")
	}
	url := scheme + host
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	ts := c.now().UTC()
	authHeader := signTC3(c.secretID, c.secretKey, DefaultService, host, body, ts)
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Host", host)
	req.Header.Set("X-TC-Action", action)
	req.Header.Set("X-TC-Version", DefaultAPIVersion)
	req.Header.Set("X-TC-Timestamp", fmt.Sprintf("%d", ts.Unix()))
	req.Header.Set("X-TC-Region", c.region)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("tencent faceid HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, nil
}

// signTC3 implements Tencent Cloud API v3 TC3-HMAC-SHA256 signing.
func signTC3(secretID, secretKey, service, host string, payload []byte, now time.Time) string {
	const algorithm = "TC3-HMAC-SHA256"
	const signedHeaders = "content-type;host"

	date := now.UTC().Format("2006-01-02")
	timestamp := fmt.Sprintf("%d", now.UTC().Unix())
	canonicalHeaders := fmt.Sprintf("content-type:application/json; charset=utf-8\nhost:%s\n", strings.ToLower(host))
	hashedPayload := sha256Hex(payload)
	canonicalRequest := strings.Join([]string{
		http.MethodPost,
		"/",
		"",
		canonicalHeaders,
		signedHeaders,
		hashedPayload,
	}, "\n")

	credentialScope := fmt.Sprintf("%s/%s/tc3_request", date, service)
	stringToSign := strings.Join([]string{
		algorithm,
		timestamp,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	secretDate := hmacSHA256([]byte("TC3"+secretKey), date)
	secretService := hmacSHA256(secretDate, service)
	secretSigning := hmacSHA256(secretService, "tc3_request")
	signature := hex.EncodeToString(hmacSHA256(secretSigning, stringToSign))

	return fmt.Sprintf("%s Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		algorithm, secretID, credentialScope, signedHeaders, signature)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, msg string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(msg))
	return mac.Sum(nil)
}
