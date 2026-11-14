package translation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"bashkir-school/backend/internal/config"
	"bashkir-school/backend/internal/domain"
)

type Client struct{}

func (c *Client) Configured() bool { return config.Env("AI_API_KEY", "") != "" }
func (c *Client) Model() string    { return config.Env("AI_MODEL", "gemini-3.1-flash-lite") }

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func (c *Client) Generate(ctx context.Context, text, source, target string) (domain.AITranslation, error) {
	key := strings.TrimSpace(os.Getenv("AI_API_KEY"))
	if key == "" {
		return domain.AITranslation{}, errors.New("AI_API_KEY не настроен в .env")
	}
	url := config.Env("AI_API_URL", "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions")
	model := c.Model()
	request := map[string]any{"model": model, "temperature": 0.4, "response_format": map[string]string{"type": "json_object"}, "messages": []map[string]string{
		{"role": "system", "content": "You are a language teacher. Output ONLY valid JSON with string keys first and second. Produce two potentially accurate translations of the source text into the target language, preserving its meaning in both. Use natural synonymous wording when possible; for a word with only one natural translation the two values may be identical. Never deliberately introduce mistakes. Do not provide explanations. Do not invent source or metadata. Never include explanation in the translation strings. Never include markdown." + scriptInstruction(target)},
		{"role": "user", "content": fmt.Sprintf("Source language: %s. Target language: %s. Source text: %q. Produce two potentially accurate translations, with no explanations.", source, target, text)},
	}}
	b, _ := json.Marshal(request)
	timeoutCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(timeoutCtx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return domain.AITranslation{}, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 32 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return domain.AITranslation{}, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 128*1024))
	if err != nil {
		return domain.AITranslation{}, err
	}
	if res.StatusCode != 200 {
		return domain.AITranslation{}, fmt.Errorf("AI HTTP %d (проверьте ключ, модель и лимиты)", res.StatusCode)
	}
	var chat chatResponse
	if err = json.Unmarshal(data, &chat); err != nil {
		return domain.AITranslation{}, err
	}
	if len(chat.Choices) == 0 {
		return domain.AITranslation{}, errors.New("AI вернул пустой ответ")
	}
	var out domain.AITranslation
	if err = json.Unmarshal([]byte(chat.Choices[0].Message.Content), &out); err != nil {
		return domain.AITranslation{}, fmt.Errorf("некорректный JSON модели: %w", err)
	}
	out.First = strings.TrimSpace(out.First)
	out.Second = strings.TrimSpace(out.Second)
	if out.First == "" || out.Second == "" || utf8.RuneCountInString(out.First) > 2000 || utf8.RuneCountInString(out.Second) > 2000 {
		return domain.AITranslation{}, errors.New("модель вернула пустые или слишком длинные варианты")
	}
	for _, text := range []string{out.First, out.Second} {
		if err := validateScript(text, target); err != nil {
			return domain.AITranslation{}, err
		}
	}
	return out, nil
}
