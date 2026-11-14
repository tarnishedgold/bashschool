package translation

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGeminiCompatibleRequestAndTranslation(t *testing.T) {
	t.Setenv("AI_API_KEY", "test-gemini-key")
	t.Setenv("AI_MODEL", "gemini-3.1-flash-lite")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected endpoint: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-gemini-key" {
			t.Error("missing Gemini-compatible authentication")
		}
		if r.URL.RawQuery != "" {
			t.Error("credentials must not be sent in URL")
		}
		var payload struct {
			Model          string `json:"model"`
			ResponseFormat struct {
				Type string `json:"type"`
			} `json:"response_format"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if payload.Model != "gemini-3.1-flash-lite" || payload.ResponseFormat.Type != "json_object" {
			t.Errorf("unexpected Gemini configuration: %#v", payload)
		}
		if len(payload.Messages) != 2 || !strings.Contains(payload.Messages[1].Content, "Source language: ba. Target language: ru.") {
			t.Error("translation direction missing")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `{"first":"Спасибо!","second":"Благодарю!"}`}}}})
	}))
	defer server.Close()
	t.Setenv("AI_API_URL", server.URL+"/chat/completions")
	client := &Client{}
	result, err := client.Generate(context.Background(), "Рәхмәт!", "ba", "ru")
	if err != nil || result.First != "Спасибо!" || result.Second != "Благодарю!" {
		t.Fatalf("translation result: %#v, %v", result, err)
	}
}
func TestGeminiDefaultModelAndSafeFailure(t *testing.T) {
	t.Setenv("AI_MODEL", "")
	t.Setenv("AI_API_KEY", "test-secret")
	client := &Client{}
	if client.Model() != "gemini-3.1-flash-lite" {
		t.Fatal("wrong default model")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "test-secret: rejected", http.StatusUnauthorized)
	}))
	defer server.Close()
	t.Setenv("AI_API_URL", server.URL)
	_, err := client.Generate(context.Background(), "Рәхмәт", "ba", "ru")
	if err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "test-secret") {
		t.Fatalf("unsafe or missing API error: %v", err)
	}
}
