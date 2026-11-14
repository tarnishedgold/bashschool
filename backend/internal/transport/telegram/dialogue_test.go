package telegram

import (
	"bashkir-school/backend/internal/service"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestTelegramRejectsAPIErrorAndEditsResult(t *testing.T) {
	calls := []string{}
	b := New(nil, &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.URL.Path)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path == "/botfake/editMessageText" {
			if body["message_id"] != float64(42) {
				t.Fatal(body)
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":false}`))}, nil
	})})
	if err := b.tgCall("fake", "sendMessage", map[string]any{}); err == nil {
		t.Fatal("API ok=false was ignored")
	}
	b.send("fake", 123, 42, "Правильно", keyboard{{button{Text: "Правильно", Data: "done", Style: "success"}}})
	if calls[len(calls)-1] != "/botfake/editMessageText" {
		t.Fatal(calls)
	}
}

type captureStore struct {
	service.Store
	state string
	raw   []byte
}

func (s *captureStore) SaveBotDialogue(_ context.Context, _ int64, state string, _ *string, raw []byte) (service.Command, error) {
	s.state = state
	s.raw = raw
	return nil, nil
}
func TestCardBoundsKeyboardAndCallbackData(t *testing.T) {
	store := &captureStore{}
	var payload map[string]any
	b := New(service.New(store, nil, nil), &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		_ = json.NewDecoder(r.Body).Decode(&payload)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true}`))}, nil
	})})
	d := dialogue{Nonce: "00000000-0000-4000-a000-000000000000", Page: 2, Text: "Черновики"}
	for i := 0; i < 150; i++ {
		d.Options = append(d.Options, "Длинный фрагмент "+strings.Repeat("а", 100))
	}
	b.card(context.Background(), "fake", 1, 1, 0, "draft_list", d)
	rows := payload["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
	if len(rows) != 8 {
		t.Fatal("unbounded keyboard", len(rows))
	}
	for _, row := range rows {
		for _, value := range row.([]any) {
			button := value.(map[string]any)
			if len(button["callback_data"].(string)) > 64 {
				t.Fatal("Telegram callback too long")
			}
		}
	}
	if store.state != "draft_list" {
		t.Fatal(store.state)
	}
}
