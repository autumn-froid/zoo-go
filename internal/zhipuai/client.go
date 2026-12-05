package zhipuai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	DefaultEndpoint    = "https://open.bigmodel.cn/api/paas/v4/chat/completions"
	DefaultTextModel   = "glm-4-flash"
	DefaultVisionModel = "glm-4v-flash"
)

type Config struct {
	APIKey      string
	Endpoint    string
	TextModel   string
	VisionModel string
	HTTPClient  *http.Client
}

type Client struct {
	apiKey      string
	endpoint    string
	textModel   string
	visionModel string
	httpClient  *http.Client
}

func NewFromEnv() *Client {
	return New(Config{
		APIKey:      os.Getenv("ZHIPU_API_KEY"),
		Endpoint:    os.Getenv("ZHIPU_BASE_URL"),
		TextModel:   os.Getenv("ZHIPU_TEXT_MODEL"),
		VisionModel: os.Getenv("ZHIPU_VISION_MODEL"),
	})
}

func New(cfg Config) *Client {
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	textModel := strings.TrimSpace(cfg.TextModel)
	if textModel == "" {
		textModel = DefaultTextModel
	}
	visionModel := strings.TrimSpace(cfg.VisionModel)
	if visionModel == "" {
		visionModel = DefaultVisionModel
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 35 * time.Second}
	}
	return &Client{
		apiKey:      strings.TrimSpace(cfg.APIKey),
		endpoint:    endpoint,
		textModel:   textModel,
		visionModel: visionModel,
		httpClient:  httpClient,
	}
}

func (c *Client) Enabled() bool {
	return c != nil && c.apiKey != ""
}

func (c *Client) TextModel() string {
	return c.textModel
}

func (c *Client) VisionModel() string {
	return c.visionModel
}

type DailyTipOutput struct {
	Title string   `json:"title"`
	Tip   string   `json:"tip"`
	Tags  []string `json:"tags"`
	Model string   `json:"model,omitempty"`
}

type ModerationOutput struct {
	Decision       string `json:"decision"` // APPROVE | REJECT | MANUAL_REVIEW
	RiskLevel      string `json:"riskLevel"`
	Reason         string `json:"reason"`
	UserFacingNote string `json:"userFacingNote"`
	Model          string `json:"model,omitempty"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type contentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Code    any    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (c *Client) GenerateDailyPetTip(ctx context.Context, in DailyTipInput) (DailyTipOutput, error) {
	if !c.Enabled() {
		return DailyTipOutput{}, errors.New("ZHIPU_API_KEY is not configured")
	}
	raw, err := c.callChat(ctx, chatRequest{
		Model:       c.textModel,
		Temperature: 0.65,
		MaxTokens:   320,
		Messages: []chatMessage{
			{Role: "system", Content: DailyPetTipSystemPrompt},
			{Role: "user", Content: BuildDailyPetTipUserPrompt(in)},
		},
	})
	if err != nil {
		return DailyTipOutput{}, err
	}
	var out DailyTipOutput
	if err := unmarshalModelJSON(raw, &out); err != nil {
		return DailyTipOutput{}, fmt.Errorf("parse daily tip JSON: %w", err)
	}
	out.Title = strings.TrimSpace(out.Title)
	out.Tip = strings.TrimSpace(out.Tip)
	if out.Title == "" || out.Tip == "" {
		return DailyTipOutput{}, errors.New("model returned empty title or tip")
	}
	cleanTags := make([]string, 0, 2)
	for _, t := range out.Tags {
		t = strings.TrimSpace(strings.TrimPrefix(t, "#"))
		if t != "" && len(cleanTags) < 3 {
			cleanTags = append(cleanTags, t)
		}
	}
	if len(cleanTags) == 0 {
		cleanTags = []string{"今日贴士", "安心照护"}
	}
	out.Tags = cleanTags
	out.Model = c.textModel
	return out, nil
}

// ModerateMoment reviews text (via free glm-4-flash) or text+images (via free glm-4v-flash).
// imageSources may be local file paths (encoded as base64 data URIs) or http(s) URLs.
func (c *Client) ModerateMoment(ctx context.Context, in MomentModerationInput, imageSources []string) (ModerationOutput, error) {
	if !c.Enabled() {
		return ModerationOutput{}, errors.New("ZHIPU_API_KEY is not configured")
	}
	model := c.textModel
	var userContent any = BuildMomentModerationUserPrompt(in)

	if len(imageSources) > 0 {
		parts := []contentPart{{Type: "text", Text: BuildMomentModerationUserPrompt(in)}}
		attached := 0
		for _, src := range imageSources {
			if attached >= 4 {
				break
			}
			uri, err := toImageURI(src)
			if err != nil {
				continue
			}
			parts = append(parts, contentPart{
				Type:     "image_url",
				ImageURL: &imageURL{URL: uri},
			})
			attached++
		}
		if attached > 0 {
			model = c.visionModel
			userContent = parts
		}
	}

	raw, err := c.callChat(ctx, chatRequest{
		Model:       model,
		Temperature: 0.1,
		MaxTokens:   260,
		Messages: []chatMessage{
			{Role: "system", Content: MomentModerationSystemPrompt},
			{Role: "user", Content: userContent},
		},
	})
	if err != nil {
		return ModerationOutput{}, err
	}
	var out ModerationOutput
	if err := unmarshalModelJSON(raw, &out); err != nil {
		return ModerationOutput{}, fmt.Errorf("parse moderation JSON: %w", err)
	}
	out.Decision = strings.ToUpper(strings.TrimSpace(out.Decision))
	switch out.Decision {
	case "APPROVE", "REJECT", "MANUAL_REVIEW":
	default:
		out.Decision = "MANUAL_REVIEW"
	}
	out.RiskLevel = strings.ToUpper(strings.TrimSpace(out.RiskLevel))
	switch out.RiskLevel {
	case "LOW", "MEDIUM", "HIGH":
	default:
		out.RiskLevel = "MEDIUM"
	}
	out.Reason = strings.TrimSpace(out.Reason)
	out.UserFacingNote = strings.TrimSpace(out.UserFacingNote)
	out.Model = model
	return out, nil
}

func (c *Client) callChat(ctx context.Context, payload chatRequest) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	var parsed chatResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("zhipu status %d invalid JSON: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if resp.StatusCode >= 300 || parsed.Error != nil {
		msg := strings.TrimSpace(string(respBytes))
		if parsed.Error != nil && parsed.Error.Message != "" {
			msg = parsed.Error.Message
		}
		return "", fmt.Errorf("zhipu API error (%d): %s", resp.StatusCode, msg)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("zhipu API returned no choices")
	}
	return parsed.Choices[0].Message.Content, nil
}

func unmarshalModelJSON(raw string, dst any) error {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, "```"); end >= 0 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		s = s[start : end+1]
	}
	return json.Unmarshal([]byte(s), dst)
}

func toImageURI(source string) (string, error) {
	s := strings.TrimSpace(source)
	if s == "" {
		return "", errors.New("empty image source")
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "data:image/") {
		return s, nil
	}
	data, err := os.ReadFile(s)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(s))
	// Zhipu glm-4v-flash accepts JPEG/PNG; transcode GIF (first frame) or mismatched formats into clean JPEG.
	if ext == ".gif" || ext == ".webp" {
		if img, _, decErr := image.Decode(bytes.NewReader(data)); decErr == nil {
			var buf bytes.Buffer
			if encErr := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); encErr == nil {
				return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
			}
		}
	}
	mime := "image/jpeg"
	switch ext {
	case ".png":
		mime = "image/png"
	case ".webp":
		mime = "image/webp"
	}
	return fmt.Sprintf("data:%s;base64,%s", mime, base64.StdEncoding.EncodeToString(data)), nil
}
