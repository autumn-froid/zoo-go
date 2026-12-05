package zhipuai

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGenerateDailyPetTipParsesMarkdownFencedJSON(t *testing.T) {
	var capturedModel string
	client := New(Config{
		APIKey:    "test-key",
		TextModel: "glm-4-flash",
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				var req map[string]any
				_ = json.NewDecoder(r.Body).Decode(&req)
				capturedModel, _ = req["model"].(string)
				body := `{"choices":[{"message":{"content":"` + "```json\\n{\\\"title\\\":\\\"天气偏干记得帮年糕补水\\\",\\\"tip\\\":\\\"今天晴朗 4°C 湿度 32% 偏干，给 2 岁的年糕换一碗温凉饮水，梳毛时轻拍防静电更舒服。\\\",\\\"tags\\\":[\\\"补水提醒\\\",\\\"防静电\\\"]}\\n```" + `"}}]}`
				return &http.Response{
					StatusCode: 200,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(body)),
				}, nil
			}),
		},
	})

	out, err := client.GenerateDailyPetTip(context.Background(), DailyTipInput{
		Date: "2026-12-05", PetName: "年糕", Species: "猫", Breed: "英短", Age: "2 岁",
		Weather: "晴朗微风", TemperatureC: 4, HumidityPct: 32,
	})
	if err != nil {
		t.Fatalf("GenerateDailyPetTip() error = %v", err)
	}
	if capturedModel != "glm-4-flash" {
		t.Fatalf("model = %q, want glm-4-flash", capturedModel)
	}
	if out.Title != "天气偏干记得帮年糕补水" || len(out.Tags) != 2 {
		t.Fatalf("unexpected tip output: %+v", out)
	}
}

func TestModerateMomentSwitchesToVisionModelWhenImagesPresent(t *testing.T) {
	tmpDir := t.TempDir()
	imgFile := filepath.Join(tmpDir, "cat.jpg")
	if err := os.WriteFile(imgFile, []byte{0xff, 0xd8, 0xff, 0xd9}, 0o600); err != nil {
		t.Fatalf("write temp image: %v", err)
	}

	var capturedBody []byte
	client := New(Config{
		APIKey:      "test-key",
		TextModel:   "glm-4-flash",
		VisionModel: "glm-4v-flash",
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				capturedBody, _ = io.ReadAll(r.Body)
				body := `{"choices":[{"message":{"content":"{\"decision\":\"APPROVE\",\"riskLevel\":\"LOW\",\"reason\":\"正常毛孩子生日记录，画面温馨合规\",\"userFacingNote\":\"\"}"}}]}`
				return &http.Response{
					StatusCode: 200,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(body)),
				}, nil
			}),
		},
	})

	out, err := client.ModerateMoment(context.Background(), MomentModerationInput{
		Mood: "BIRTHDAY", PetName: "年糕", MilestoneText: "2 岁啦", Content: "年糕生日快乐！", ImageCount: 1,
	}, []string{imgFile})
	if err != nil {
		t.Fatalf("ModerateMoment() error = %v", err)
	}
	if out.Decision != "APPROVE" || out.Model != "glm-4v-flash" {
		t.Fatalf("unexpected moderation output: %+v", out)
	}
	if !bytes.Contains(capturedBody, []byte("data:image/jpeg;base64,")) {
		t.Fatalf("expected base64 data URI in vision request")
	}
}
