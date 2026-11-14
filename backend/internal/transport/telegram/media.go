package telegram

import (
	"bashkir-school/backend/internal/domain"
	"bashkir-school/backend/internal/security"
	"bashkir-school/backend/internal/service"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
	"unicode/utf8"
)

type attachment struct {
	ID   string `json:"file_id"`
	Name string `json:"file_name"`
	MIME string `json:"mime_type"`
	Size int64  `json:"file_size"`
}

func (b *Bot) receive(ctx context.Context, token string, tg, chat int64, file attachment) {
	if tg != chat {
		return
	}
	id, err := b.app.TelegramAccount(ctx, tg)
	if err != nil {
		b.send(token, chat, 0, "Сначала привяжите аккаунт. /start", nil)
		return
	}
	p := domain.Parameters{Actor: domain.Actor{ID: id}}
	me, err := b.app.Me(ctx, p)
	if err != nil {
		b.fail(token, chat, err)
		return
	}
	v := me.Value.(domain.Object)
	if v["role"] != "admin" {
		b.send(token, chat, 0, "Загрузка исходных материалов доступна администратору.", nil)
		return
	}
	if file.Size > domain.MaxAudioBytes {
		b.send(token, chat, 0, "Размер файла не должен превышать 20 МБ.", nil)
		return
	}
	if file.Name == "" {
		file.Name = "audio.ogg"
	}
	ext := strings.ToLower(path.Ext(file.Name))
	kind := "audio"
	switch ext {
	case ".txt":
		kind = "text"
		if file.Size > domain.MaxLiteratureBytes {
			b.send(token, chat, 0, "TXT должен быть не больше 1 МБ.", nil)
			return
		}
	case ".wav", ".mp3", ".ogg":
	default:
		b.send(token, chat, 0, "Отправьте TXT в UTF-8 или аудио MP3, WAV, OGG.", nil)
		return
	}
	d := dialogue{Nonce: security.UUID(), Kind: kind, File: file, Pair: v["languagePair"].(string)}
	if err = b.save(ctx, tg, "upload_metadata", d); err != nil {
		b.fail(token, chat, err)
		return
	}
	b.send(token, chat, 0, "Файл: "+file.Name+"\nУкажите название и лицензию или разрешение на использование через |\nНапример: Учебные фразы | Авторский материал\n/cancel — отмена", nil)
}
func (b *Bot) uploadText(ctx context.Context, token string, tg, chat int64, p domain.Parameters, state string, d dialogue, input string) bool {
	if state != "upload_metadata" && state != "audio_edit" {
		return false
	}
	if p.Actor.Role != "admin" {
		b.send(token, chat, 0, "Нет доступа к загрузке материалов.", nil)
		return true
	}
	if state == "audio_edit" {
		if _, err := domain.ParseWebVTT(input); err != nil {
			b.fail(token, chat, domain.Failure(domain.Invalid, "INVALID_TRANSCRIPT", err.Error()))
			return true
		}
		d.Transcript = input
		if err := b.save(ctx, tg, "upload_ready", d); err != nil {
			b.fail(token, chat, err)
			return true
		}
		b.audioReady(token, chat, 0, d)
		return true
	}
	title, license, ok := strings.Cut(input, "|")
	if !ok || len(strings.TrimSpace(title)) < 2 || len(strings.TrimSpace(license)) < 3 {
		b.send(token, chat, 0, "Укажите название | лицензию или разрешение", nil)
		return true
	}
	d.Title = strings.TrimSpace(title)
	d.License = strings.TrimSpace(license)
	if err := b.save(ctx, tg, "upload_ready", d); err != nil {
		b.fail(token, chat, err)
		return true
	}
	text := "Подтвердите право использования исходного текста."
	label := "Подтвердить права и создать черновики"
	action := "importtext"
	if d.Kind == "audio" {
		text = "Подтвердите право использования аудио и согласие передать его в Gemini для расшифровки."
		label = "Подтвердить и расшифровать"
		action = "transcribe"
	}
	b.send(token, chat, 0, text, keyboard{{btn(label, "act:"+d.Nonce+":"+action)}, {btn("Отмена", "go:cancel")}})
	return true
}
func (b *Bot) uploadAction(ctx context.Context, token string, tg, chat, edit int64, p domain.Parameters, state string, d dialogue, action string) bool {
	if state != "upload_ready" {
		return false
	}
	if p.Actor.Role != "admin" {
		b.send(token, chat, 0, "Нет доступа к загрузке материалов.", nil)
		return true
	}
	if action == "edittranscript" {
		if err := b.save(ctx, tg, "audio_edit", d); err != nil {
			b.fail(token, chat, err)
			return true
		}
		b.send(token, chat, edit, "Отправьте исправленный WebVTT (до 2000 символов).", nil)
		return true
	}
	if action != "transcribe" && action != "importaudio" && action != "importtext" {
		return true
	}
	data, err := b.download(ctx, token, d.File.ID, domain.MaxAudioBytes)
	if err != nil {
		b.fail(token, chat, err)
		return true
	}
	fields := service.UploadFields{"title": d.Title, "license": d.License, "rightsConfirmed": "true", "sourceLang": strings.Split(d.Pair, "-")[0]}
	var result domain.Result
	if action == "importtext" && d.Kind == "text" {
		if len(data) > domain.MaxLiteratureBytes || !utf8.Valid(data) {
			b.send(token, chat, 0, "Нужен TXT в UTF-8 до 1 МБ.", nil)
			return true
		}
		result, err = b.app.ImportLiterature(ctx, p, service.LiteratureUpload{UploadFields: fields, Text: string(data)})
	} else if d.Kind == "audio" {
		mime := http.DetectContentType(data)
		if strings.HasPrefix(mime, "audio/vnd.wave") {
			mime = "audio/wav"
		}
		fields["aiConsent"] = "true"
		in := service.AudioUpload{UploadFields: fields, Audio: data, Filename: d.File.Name, ContentType: mime}
		if action == "transcribe" {
			result, err = b.app.TranscribeAudio(ctx, p, in)
			if err == nil {
				d.Transcript = result.Value.(domain.Object)["transcript"].(string)
				if err = b.save(ctx, tg, "upload_ready", d); err != nil {
					b.fail(token, chat, err)
					return true
				}
				b.audioReady(token, chat, edit, d)
				_ = b.document(token, chat, domain.File{Name: "transcript.vtt", Data: []byte(d.Transcript)}, "Расшифровка WebVTT")
				return true
			}
		} else if action == "importaudio" {
			fields["transcript"] = d.Transcript
			result, err = b.app.ImportAudio(ctx, p, in)
		}
	}
	if err != nil {
		b.fail(token, chat, err)
		return true
	}
	// Clearing state after a committed import makes duplicate button clicks harmless.
	if err = b.save(ctx, tg, "idle", dialogue{}); err != nil {
		b.fail(token, chat, err)
		return true
	}
	b.send(token, chat, edit, "Материал добавлен. Фрагменты доступны в черновиках на проверке.", keyboard{{btn("Черновики", "go:drafts")}})
	return true
}
func (b *Bot) audioReady(token string, chat, edit int64, d dialogue) {
	b.send(token, chat, edit, "Расшифровка готова.\n\n"+short(d.Transcript, 1200), keyboard{{btn("Создать отрезки", "act:"+d.Nonce+":importaudio")}, {btn("Изменить расшифровку", "act:"+d.Nonce+":edittranscript")}, {btn("Отмена", "go:cancel")}})
}
func (b *Bot) download(ctx context.Context, token, id string, limit int64) ([]byte, error) {
	payload, _ := json.Marshal(map[string]string{"file_id": id})
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.telegram.org/bot"+token+"/getFile", bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("invalid telegram request")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := b.client.Do(req)
	if err != nil {
		return nil, errors.New("telegram file unavailable")
	}
	var out struct {
		OK     bool `json:"ok"`
		Result struct {
			Path string `json:"file_path"`
			Size int64  `json:"file_size"`
		} `json:"result"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&out)
	res.Body.Close()
	if err != nil || res.StatusCode != 200 || !out.OK || out.Result.Size > limit || out.Result.Path == "" || strings.Contains(out.Result.Path, "..") || strings.ContainsAny(out.Result.Path, "?#:\\") {
		return nil, errors.New("telegram file unavailable or too large")
	}
	req, err = http.NewRequestWithContext(ctx, "GET", "https://api.telegram.org/file/bot"+token+"/"+strings.TrimPrefix(out.Result.Path, "/"), nil)
	if err != nil {
		return nil, errors.New("invalid telegram file")
	}
	res, err = b.client.Do(req)
	if err != nil {
		return nil, errors.New("telegram file download failed")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || res.StatusCode != 200 || int64(len(data)) > limit {
		return nil, errors.New("telegram file unavailable or too large")
	}
	return data, nil
}
func (b *Bot) document(token string, chat int64, file domain.File, caption string) error {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("chat_id", fmt.Sprint(chat))
	_ = writer.WriteField("caption", short(caption, 500))
	part, err := writer.CreateFormFile("document", path.Base(file.Name))
	if err != nil {
		return err
	}
	if _, err = part.Write(file.Data); err != nil {
		return err
	}
	if err = writer.Close(); err != nil {
		return err
	}
	req, err := http.NewRequest("POST", "https://api.telegram.org/bot"+token+"/sendDocument", &body)
	if err != nil {
		return errors.New("invalid telegram upload")
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	res, err := b.client.Do(req)
	if err != nil {
		return errors.New("telegram upload failed")
	}
	defer res.Body.Close()
	var out struct {
		OK bool `json:"ok"`
	}
	if json.NewDecoder(res.Body).Decode(&out) != nil || res.StatusCode != 200 || !out.OK {
		return errors.New("telegram upload rejected")
	}
	return nil
}
