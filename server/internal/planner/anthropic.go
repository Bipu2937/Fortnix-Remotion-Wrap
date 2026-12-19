package planner

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Anthropic calls the Messages API with the self-hoster's own API key.
type Anthropic struct {
	APIKey string
	Model  string
}

func (a *Anthropic) Name() string { return "anthropic:" + a.Model }

func (a *Anthropic) Complete(ctx context.Context, system, user string) (string, error) {
	return a.send(ctx, system, user)
}

// CompleteWithImages sends JPEG images with the text, for the visual check.
func (a *Anthropic) CompleteWithImages(ctx context.Context, system, user string, jpegs [][]byte) (string, error) {
	content := []map[string]any{}
	for _, img := range jpegs {
		content = append(content, map[string]any{"type": "image", "source": map[string]any{
			"type": "base64", "media_type": "image/jpeg", "data": base64.StdEncoding.EncodeToString(img)}})
	}
	content = append(content, map[string]any{"type": "text", "text": user})
	return a.send(ctx, system, content)
}

func (a *Anthropic) send(ctx context.Context, system string, content any) (string, error) {
	if a.APIKey == "" {
		return "", fmt.Errorf("no Anthropic API key: set ANTHROPIC_API_KEY in .env or add it in Settings")
	}
	base := strings.TrimRight(os.Getenv("FNX_ANTHROPIC_BASE_URL"), "/")
	if base == "" {
		base = "https://api.anthropic.com"
	}
	body, _ := json.Marshal(map[string]any{
		"model":      a.Model,
		"max_tokens": 4096,
		"system":     system,
		"messages":   []map[string]any{{"role": "user", "content": content}},
	})
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/messages", bytes.NewReader(body))
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", a.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not reach the Anthropic API: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &out)
	if res.StatusCode >= 300 {
		msg := res.Status
		if out.Error != nil {
			msg = out.Error.Message
		}
		return "", fmt.Errorf("Anthropic API error: %s", msg)
	}
	var b strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	return b.String(), nil
}
