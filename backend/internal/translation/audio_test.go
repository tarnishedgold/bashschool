package translation

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"bashkir-school/backend/internal/domain"
)

func TestAudioTranscriptionUploadsAndRemovesFile(t *testing.T) {
	for _, invalidTimes := range []bool{false, true} {
		t.Run(map[bool]string{false: "valid", true: "invalid timestamps"}[invalidTimes], func(t *testing.T) {
			t.Setenv("AI_API_KEY", "audio-test-key")
			t.Setenv("AI_AUDIO_MODEL", "gemini-3.1-flash-lite")
			var deleted atomic.Bool
			audio := []byte("test audio bytes")
			var server *httptest.Server
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("x-goog-api-key") != "audio-test-key" || r.URL.RawQuery != "" {
					t.Error("missing authentication or secret in URL")
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/upload/v1beta/files":
					if r.Header.Get("X-Goog-Upload-Protocol") != "resumable" || r.Header.Get("X-Goog-Upload-Header-Content-Type") != "audio/wav" {
						t.Error("wrong upload metadata")
					}
					w.Header().Set("X-Goog-Upload-URL", server.URL+"/upload-data")
					io.WriteString(w, `{}`)
				case "/upload-data":
					data, _ := io.ReadAll(r.Body)
					if string(data) != string(audio) || r.Header.Get("X-Goog-Upload-Command") != "upload, finalize" {
						t.Error("audio bytes not uploaded")
					}
					json.NewEncoder(w).Encode(map[string]any{"file": map[string]string{"name": "files/test-audio", "uri": server.URL + "/v1beta/files/test-audio", "state": "ACTIVE"}})
				case "/v1beta/models/gemini-3.1-flash-lite:generateContent":
					var payload struct {
						Contents []struct {
							Parts []struct {
								FileData struct {
									MimeType string `json:"mimeType"`
									FileURI  string `json:"fileUri"`
								} `json:"fileData"`
								Text string `json:"text"`
							} `json:"parts"`
						} `json:"contents"`
					}
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
						t.Error(err)
					}
					if len(payload.Contents) != 1 || len(payload.Contents[0].Parts) != 2 || payload.Contents[0].Parts[0].FileData.MimeType != "audio/wav" || !strings.Contains(payload.Contents[0].Parts[1].Text, "Source language code: ba") {
						t.Error("audio or source language missing")
					}
					end := int64(2400)
					if invalidTimes {
						end = 0
					}
					data, _ := json.Marshal(map[string]any{"segments": []audioSegment{{StartMS: 100, EndMS: end, Text: "Һаумыһығыҙ!"}}})
					json.NewEncoder(w).Encode(map[string]any{"candidates": []any{map[string]any{"finishReason": "STOP", "content": map[string]any{"parts": []any{map[string]string{"text": string(data)}}}}}})
				case "/v1beta/files/test-audio":
					if r.Method != http.MethodDelete {
						t.Error("file not deleted")
					}
					deleted.Store(true)
					io.WriteString(w, `{}`)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			t.Setenv("AI_AUDIO_API_URL", server.URL)
			result, err := (&Client{}).Transcribe(context.Background(), audio, "audio/wave", "ba")
			if !deleted.Load() {
				t.Error("temporary Google file not removed")
			}
			if invalidTimes {
				if err == nil {
					t.Fatal("invalid timestamps accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			cues, err := domain.ParseWebVTT(result)
			if err != nil || len(cues) != 1 || cues[0].Text != "Һаумыһығыҙ!" || cues[0].StartMS != 100 || cues[0].EndMS != 2400 {
				t.Fatal("invalid generated VTT", result, err)
			}
		})
	}
}
func TestAudioUploadRejectsForeignOrigin(t *testing.T) {
	t.Setenv("AI_API_KEY", "private-key")
	var leaked atomic.Bool
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Store(true) }))
	defer foreign.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Goog-Upload-URL", foreign.URL+"/upload")
	}))
	defer server.Close()
	t.Setenv("AI_AUDIO_API_URL", server.URL)
	_, err := (&Client{}).Transcribe(context.Background(), []byte("audio"), "audio/wav", "ba")
	if err == nil || leaked.Load() || strings.Contains(err.Error(), "private-key") {
		t.Fatal("unsafe upload redirect", err)
	}
}
func TestWebVTTRejectsEmptyAndOverlappingTranscription(t *testing.T) {
	for _, segments := range [][]audioSegment{nil, {{0, 2000, "Первый"}, {1000, 3000, "Второй"}}, {{0, 1000, ""}}, {{-1, 1000, "Текст"}}} {
		if _, err := segmentsToWebVTT(segments); err == nil {
			t.Errorf("invalid transcript accepted: %#v", segments)
		}
	}
}
