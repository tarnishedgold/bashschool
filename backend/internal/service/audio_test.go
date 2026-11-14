package service

import (
	"bashkir-school/backend/internal/domain"
	"context"
	"testing"
)

type audioTranslatorStub struct {
	called     bool
	transcript string
}

func (s *audioTranslatorStub) Generate(context.Context, string, string, string) (domain.AITranslation, error) {
	return domain.AITranslation{}, nil
}
func (s *audioTranslatorStub) Configured() bool { return true }
func (s *audioTranslatorStub) Model() string    { return "test-audio" }
func (s *audioTranslatorStub) Transcribe(_ context.Context, data []byte, mime, source string) (string, error) {
	s.called = true
	return s.transcript, nil
}
func TestTranscribeAudioRequiresAdminConsentAndValidMedia(t *testing.T) {
	for _, tc := range []struct {
		name, role, mime, consent string
		wantCall                  bool
	}{
		{"student", "student", "audio/wave", "true", false},
		{"no consent", "admin", "audio/wave", "false", false},
		{"invalid media", "admin", "text/plain", "true", false},
		{"success", "admin", "audio/wave", "true", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			translator := &audioTranslatorStub{transcript: "WEBVTT\n\n00:00.000 --> 00:02.000\nҺаумыһығыҙ!\n"}
			app := New(nil, nil, translator)
			result, err := app.TranscribeAudio(context.Background(), domain.Parameters{Actor: domain.Actor{ID: "test", Role: tc.role}}, AudioUpload{Audio: []byte("audio"), ContentType: tc.mime, UploadFields: UploadFields{"rightsConfirmed": "true", "aiConsent": tc.consent, "sourceLang": "ba"}})
			if translator.called != tc.wantCall {
				t.Fatal("invalid permission check")
			}
			if tc.wantCall {
				if err != nil || result.Value.(domain.Object)["segments"] != 1 {
					t.Fatal(result, err)
				}
			} else if err == nil {
				t.Fatal("invalid upload accepted")
			}
		})
	}
}
