package translation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bashkir-school/backend/internal/config"
	"bashkir-school/backend/internal/domain"
)

type audioFile struct {
	Name  string `json:"name"`
	URI   string `json:"uri"`
	State string `json:"state"`
}
type audioSegment struct {
	StartMS int64  `json:"startMs"`
	EndMS   int64  `json:"endMs"`
	Text    string `json:"text"`
}

func (c *Client) Transcribe(ctx context.Context, audio []byte, mime, language string) (string, error) {
	key := config.Env("AI_API_KEY", "")
	if key == "" {
		return "", errors.New("Ключ ИИ не настроен на сервере")
	}
	base := strings.TrimRight(config.Env("AI_AUDIO_API_URL", "https://generativelanguage.googleapis.com"), "/")
	model := strings.TrimPrefix(config.Env("AI_AUDIO_MODEL", c.Model()), "models/")
	if !regexp.MustCompile(`^[a-zA-Z0-9._-]+$`).MatchString(model) {
		return "", errors.New("Некорректная модель распознавания")
	}
	if mime == "audio/wave" || mime == "audio/x-wav" {
		mime = "audio/wav"
	}
	if mime == "application/ogg" {
		mime = "audio/ogg"
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 120 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(ctx context.Context, method, address string, body io.Reader, headers map[string]string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, method, address, body)
		if err != nil {
			return nil, errors.New("Не удалось подготовить запрос распознавания")
		}
		req.Header.Set("x-goog-api-key", key)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		response, err := client.Do(req)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return nil, errors.New("Расшифровка заняла слишком много времени. Попробуйте более короткую запись")
			}
			return nil, errors.New("Не удалось связаться с сервисом распознавания. Повторите запрос")
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			response.Body.Close()
			return nil, fmt.Errorf("Сервис распознавания: HTTP %d. Проверьте доступ к модели и лимиты", response.StatusCode)
		}
		return response, nil
	}
	metadata := bytes.NewBufferString(`{"file":{"display_name":"audio-transcription"}}`)
	start, err := request(ctx, http.MethodPost, base+"/upload/v1beta/files", metadata, map[string]string{"Content-Type": "application/json", "X-Goog-Upload-Protocol": "resumable", "X-Goog-Upload-Command": "start", "X-Goog-Upload-Header-Content-Length": strconv.Itoa(len(audio)), "X-Goog-Upload-Header-Content-Type": mime})
	if err != nil {
		return "", err
	}
	uploadURL := start.Header.Get("X-Goog-Upload-URL")
	start.Body.Close()
	// Only the configured Gemini origin may receive the file and key.
	origin, originErr := url.Parse(base)
	destination, destErr := url.Parse(uploadURL)
	if originErr != nil || destErr != nil || destination.Host != origin.Host || destination.Scheme != origin.Scheme || destination.User != nil {
		return "", errors.New("Сервис вернул некорректный адрес загрузки")
	}
	uploaded, err := request(ctx, http.MethodPost, uploadURL, bytes.NewReader(audio), map[string]string{"Content-Type": mime, "X-Goog-Upload-Offset": "0", "X-Goog-Upload-Command": "upload, finalize"})
	if err != nil {
		return "", err
	}
	var result struct {
		File audioFile `json:"file"`
	}
	err = json.NewDecoder(io.LimitReader(uploaded.Body, 1<<20)).Decode(&result)
	uploaded.Body.Close()
	if err != nil || !strings.HasPrefix(result.File.Name, "files/") || result.File.URI == "" {
		return "", errors.New("Не удалось загрузить аудио для распознавания")
	}
	file := result.File
	if !regexp.MustCompile(`^files/[a-zA-Z0-9_-]+$`).MatchString(file.Name) {
		return "", errors.New("Некорректный идентификатор аудио")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		res, err := request(cleanup, http.MethodDelete, base+"/v1beta/"+file.Name, nil, nil)
		if err == nil {
			res.Body.Close()
		}
	}()
	for file.State == "PROCESSING" {
		select {
		case <-ctx.Done():
			return "", errors.New("Сервис не успел подготовить аудио. Повторите запрос")
		case <-time.After(time.Second):
		}
		state, err := request(ctx, http.MethodGet, base+"/v1beta/"+file.Name, nil, nil)
		if err != nil {
			return "", err
		}
		err = json.NewDecoder(io.LimitReader(state.Body, 1<<20)).Decode(&file)
		state.Body.Close()
		if err != nil {
			return "", errors.New("Не удалось получить состояние аудио")
		}
	}
	if file.State == "FAILED" {
		return "", errors.New("Сервис не смог обработать аудиофайл")
	}
	segmentSchema := map[string]any{"type": "OBJECT", "properties": map[string]any{"startMs": map[string]any{"type": "INTEGER"}, "endMs": map[string]any{"type": "INTEGER"}, "text": map[string]any{"type": "STRING"}}, "required": []string{"startMs", "endMs", "text"}}
	payload := map[string]any{
		"contents": []any{map[string]any{"role": "user", "parts": []any{
			map[string]any{"fileData": map[string]string{"mimeType": mime, "fileUri": file.URI}},
			map[string]string{"text": fmt.Sprintf("Transcribe the actual speech in this audio. Source language code: %s. Keep the original language, do not translate. Return JSON with segments, each having integer startMs and endMs measured from the start of this audio in milliseconds, and text. Segment by meaningful sentences. Times must be chronological, non-overlapping and accurate. Return at most 500 segments; each text must have at most 2000 characters. Do not invent speech or explanations. For silence return an empty segments array.", language) + scriptInstruction(language)},
		}}},
		"generationConfig": map[string]any{"temperature": 0, "responseMimeType": "application/json", "responseSchema": map[string]any{"type": "OBJECT", "properties": map[string]any{"segments": map[string]any{"type": "ARRAY", "items": segmentSchema}}, "required": []string{"segments"}}},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	response, err := request(ctx, http.MethodPost, base+"/v1beta/models/"+model+":generateContent", bytes.NewReader(body), map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return "", err
	}
	var generated struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&generated)
	response.Body.Close()
	if err != nil || len(generated.Candidates) == 0 {
		return "", errors.New("ИИ не вернул расшифровку")
	}
	if reason := generated.Candidates[0].FinishReason; reason != "" && reason != "STOP" {
		return "", errors.New("ИИ не завершил расшифровку. Попробуйте более короткую запись")
	}
	var text strings.Builder
	for _, part := range generated.Candidates[0].Content.Parts {
		if !part.Thought {
			text.WriteString(part.Text)
		}
	}
	var transcript struct {
		Segments []audioSegment `json:"segments"`
	}
	if err = json.Unmarshal([]byte(text.String()), &transcript); err != nil {
		return "", errors.New("ИИ вернул неверный формат расшифровки")
	}
	for _, segment := range transcript.Segments {
		if err := validateScript(segment.Text, language); err != nil {
			return "", err
		}
	}
	return segmentsToWebVTT(transcript.Segments)
}

func segmentsToWebVTT(segments []audioSegment) (string, error) {
	if len(segments) == 0 {
		return "", errors.New("Речь не найдена. Проверьте запись или заполните расшифровку вручную")
	}
	if len(segments) > 500 {
		return "", errors.New("Слишком много фрагментов. Разделите аудио на несколько файлов")
	}
	var out strings.Builder
	out.WriteString("WEBVTT\n\n")
	for _, segment := range segments {
		text := strings.TrimSpace(segment.Text)
		if strings.Contains(text, "-->") {
			return "", errors.New("Некорректный текст расшифровки")
		}
		text = strings.Join(strings.Fields(text), " ")
		fmt.Fprintf(&out, "%s --> %s\n%s\n\n", vttTimestamp(segment.StartMS), vttTimestamp(segment.EndMS), text)
	}
	result := out.String()
	if len(result) > domain.MaxLiteratureBytes {
		return "", errors.New("Расшифровка слишком большая")
	}
	if _, err := domain.ParseWebVTT(result); err != nil {
		return "", errors.New("ИИ вернул неверные таймкоды. Повторите запрос или исправьте расшифровку вручную")
	}
	return result, nil
}
func vttTimestamp(ms int64) string {
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, (ms/60000)%60, (ms/1000)%60, ms%1000)
}
