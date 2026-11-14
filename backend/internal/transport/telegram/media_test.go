package telegram

import (
	"bashkir-school/backend/internal/domain"
	"bashkir-school/backend/internal/service"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type mediaStore struct{ captureStore }

func (s *mediaStore) FindUserByTelegram(context.Context, int64) (service.FindUserByTelegramRecord, error) {
	return service.FindUserByTelegramRecord{ID: "admin"}, nil
}
func (s *mediaStore) GetUserProfile(context.Context, string) (service.GetUserProfileRecord, error) {
	return service.GetUserProfileRecord{ID: "admin", Role: "admin", LanguagePair: "ba-ru"}, nil
}
func TestAudioRequiresExplicitConsentBeforeDownload(t *testing.T) {
	store := &mediaStore{}
	downloads := 0
	lastText := ""
	b := New(service.New(store, nil, nil), &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		body := `{"ok":true}`
		if strings.HasSuffix(r.URL.Path, "/getFile") {
			downloads++
			body = `{"ok":true,"result":{"file_path":"voice/audio.ogg","file_size":12}}`
		} else if strings.Contains(r.URL.Path, "/file/") {
			body = "OggS00000000"
		} else {
			var msg map[string]any
			_ = json.NewDecoder(r.Body).Decode(&msg)
			lastText, _ = msg["text"].(string)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})})
	ctx := context.Background()
	b.receive(ctx, "fake", 1, 1, attachment{ID: "voice-id", Name: "sample.ogg", Size: 12})
	var d dialogue
	if err := json.Unmarshal(store.raw, &d); err != nil {
		t.Fatal(err)
	}
	if store.state != "upload_metadata" || downloads != 0 {
		t.Fatal("download before metadata/consent")
	}
	p := domain.Parameters{Actor: domain.Actor{ID: "admin", Role: "admin"}}
	if !b.uploadText(ctx, "fake", 1, 1, p, store.state, d, "Аудиотест | Авторский материал") {
		t.Fatal("missing upload dialogue")
	}
	if downloads != 0 || !strings.Contains(lastText, "Gemini") {
		t.Fatal("consent was not requested", downloads, lastText)
	}
	if err := json.Unmarshal(store.raw, &d); err != nil {
		t.Fatal(err)
	}
	b.uploadAction(ctx, "fake", 1, 1, 0, p, store.state, d, "transcribe")
	if downloads != 1 {
		t.Fatal("confirmed audio was not fetched", downloads)
	}
}
func TestTelegramFilePathAndSizeValidation(t *testing.T) {
	for _, response := range []string{`{"ok":true,"result":{"file_path":"../secret","file_size":1}}`, `{"ok":true,"result":{"file_path":"audio/test.ogg","file_size":1001}}`, `{"ok":false}`} {
		calls := 0
		b := New(nil, &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
		})})
		if _, err := b.download(context.Background(), "fake", "id", 1000); err == nil || calls != 1 {
			t.Fatal("invalid Telegram file accepted", response, err, calls)
		}
	}
}
