package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"bashkir-school/backend/internal/domain"
	"bashkir-school/backend/internal/security"
	"bashkir-school/backend/internal/service"
)

type button struct {
	Text  string `json:"text"`
	Data  string `json:"callback_data"`
	Style string `json:"style,omitempty"`
}
type keyboard [][]button

func btn(text, data string) button { return button{Text: text, Data: data} }
func menu() keyboard {
	return keyboard{{btn("Задания", "go:daily"), btn("Словарь", "go:vocabulary")}, {btn("Переводы", "go:community"), btn("Библиотека переводов", "go:library")}, {btn("Цели", "go:quests"), btn("Профиль", "go:profile")}, {btn("Достижения", "go:achievements"), btn("Языки", "go:pairs")}}
}

type dialogue struct {
	File         attachment               `json:"file,omitempty"`
	Title        string                   `json:"title,omitempty"`
	License      string                   `json:"license,omitempty"`
	Transcript   string                   `json:"transcript,omitempty"`
	Material     string                   `json:"material,omitempty"`
	AudioCaption string                   `json:"audioCaption,omitempty"`
	Nonce        string                   `json:"nonce"`
	Kind         string                   `json:"kind"`
	ID           string                   `json:"id"`
	Pair         string                   `json:"pair"`
	Text         string                   `json:"text"`
	Options      []string                 `json:"options"`
	IDs          []string                 `json:"ids,omitempty"`
	Session      string                   `json:"session,omitempty"`
	Queue        []service.VocabularyItem `json:"queue,omitempty"`
	Previews     []string                 `json:"previews,omitempty"`
	Lines        []string                 `json:"lines,omitempty"`
	Page         int                      `json:"page,omitempty"`
	Query        string                   `json:"query,omitempty"`
}

func (b *Bot) tgCall(token, method string, body any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", "https://api.telegram.org/bot"+token+"/"+method, bytes.NewReader(payload))
	if err != nil {
		return errors.New("invalid telegram request")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := b.client.Do(req)
	if err != nil {
		return errors.New("telegram transport failure")
	}
	defer res.Body.Close()
	var envelope struct {
		OK bool `json:"ok"`
	}
	if err = json.NewDecoder(res.Body).Decode(&envelope); err != nil || res.StatusCode != 200 || !envelope.OK {
		return fmt.Errorf("telegram %s rejected request (%d)", method, res.StatusCode)
	}
	return nil
}
func (b *Bot) send(token string, chat, messageID int64, text string, keys keyboard) {
	// Telegram counts UTF-16 units; 1900 runes also fits when every rune is astral.
	chunks := []string{}
	r := []rune(text)
	for len(r) > 1900 {
		chunks = append(chunks, string(r[:1900]))
		r = r[1900:]
	}
	chunks = append(chunks, string(r))
	for i, chunk := range chunks {
		payload := map[string]any{"chat_id": chat, "text": chunk}
		if i == len(chunks)-1 && keys != nil {
			payload["reply_markup"] = map[string]any{"inline_keyboard": keys}
		}
		method := "sendMessage"
		if messageID != 0 && len(chunks) == 1 {
			method = "editMessageText"
			payload["message_id"] = messageID
			if keys == nil {
				payload["reply_markup"] = map[string]any{"inline_keyboard": keyboard{}}
			}
		}
		if err := b.tgCall(token, method, payload); err != nil {
			log.Println("telegram send:", err)
		}
	}
}
func (b *Bot) fail(token string, chat int64, err error) {
	text := "Не удалось выполнить действие. Попробуйте ещё раз."
	var e *domain.Error
	if errors.As(err, &e) {
		text = e.Message
	}
	b.send(token, chat, 0, text, nil)
}
func (b *Bot) save(ctx context.Context, tg int64, state string, d dialogue) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	var task *string
	if d.Kind == "daily" && d.ID != "" {
		task = &d.ID
	}
	return b.app.SaveBotDialogue(ctx, tg, state, task, raw)
}
func (b *Bot) Handle(ctx context.Context, token string, tg, chat int64, input string, callback bool) {
	b.handle(ctx, token, tg, chat, input, callback, 0)
}
func (b *Bot) handle(ctx context.Context, token string, tg, chat int64, input string, callback bool, messageID int64) {
	if chat != tg {
		b.send(token, chat, 0, "Откройте личный чат с ботом.", nil)
		return
	}
	input = strings.TrimSpace(input)
	if len([]rune(input)) > 2000 {
		b.send(token, chat, 0, "Сообщение должно быть не длиннее 2000 символов.", nil)
		return
	}
	id, err := b.app.TelegramAccount(ctx, tg)
	if errors.Is(err, service.ErrNotFound) {
		if strings.HasPrefix(input, "/start ") {
			if err = b.app.LinkTelegram(ctx, tg, strings.TrimSpace(strings.TrimPrefix(input, "/start "))); err == nil {
				_ = b.save(ctx, tg, "idle", dialogue{})
				b.send(token, chat, 0, "Аккаунт привязан.", menu())
				return
			}
		}
		b.registration(ctx, token, tg, chat, messageID, input)
		return
	}
	if err != nil {
		b.fail(token, chat, err)
		return
	}
	p := domain.Parameters{Actor: domain.Actor{ID: id}}
	me, err := b.app.Me(ctx, p)
	if err != nil {
		b.fail(token, chat, err)
		return
	}
	profile := me.Value.(domain.Object)
	p.Actor.Role = profile["role"].(string)
	pair := profile["languagePair"].(string)
	p.Filters = map[string]string{"langPair": pair}
	record, err := b.app.BotDialogue(ctx, tg)
	if err != nil {
		b.fail(token, chat, err)
		return
	}
	d := dialogue{}
	if len(record.Context) > 0 {
		if err = json.Unmarshal(record.Context, &d); err != nil {
			b.fail(token, chat, err)
			return
		}
	}
	edit := int64(0)
	if callback {
		edit = messageID
	}
	if callback && strings.HasPrefix(input, "go:") {
		input = "/" + strings.TrimPrefix(input, "go:")
	}
	if callback && strings.HasPrefix(input, "act:") {
		parts := strings.Split(input, ":")
		if len(parts) != 3 || parts[1] != d.Nonce || d.Nonce == "" {
			b.send(token, chat, 0, "Эта кнопка устарела. Откройте нужный раздел заново.", nil)
			return
		}
		action := parts[2]
		if b.uploadAction(ctx, token, tg, chat, edit, p, record.State, d, action) {
			return
		}
		if b.extraAction(ctx, token, tg, chat, edit, p, record.State, d, action) {
			return
		}
		if action == "next" {
			if d.Kind == "review" {
				b.review(ctx, token, tg, chat, edit, p, d.Queue)
				return
			}
			input = "/" + d.Kind
		} else if action == "own" && record.State == "community" {
			if err = b.save(ctx, tg, "proposal", d); err != nil {
				b.fail(token, chat, err)
				return
			}
			b.send(token, chat, edit, "Напишите свой вариант перевода:\n\n"+d.Text, keyboard{{btn("Отмена", "go:community")}})
			return
		} else if record.State == "waiting_answer" || record.State == "review" || record.State == "community" || record.State == "moderation" || record.State == "pairs" {
			index, e := strconv.Atoi(action)
			if e != nil || index < 0 || index >= len(d.Options) {
				b.send(token, chat, 0, "Выберите доступный вариант.", nil)
				return
			}
			p.ID = d.ID
			p.Filters["langPair"] = d.Pair
			var result domain.Result
			switch record.State {
			case "waiting_answer":
				var out domain.Object
				out, err = b.app.Answer(ctx, id, d.ID, service.AnswerInput{AnswerType: "choice", Translation: d.Options[index], IdempotencyKey: d.Nonce})
				result = domain.OK(out)
			case "review":
				result, err = b.app.RepeatVocabulary(ctx, p, service.ReviewInput{SessionID: d.Session, Translation: d.Options[index], LanguagePair: d.Pair})
			case "community":
				result, err = b.app.VoteTranslation(ctx, p, service.VoteInput{Translation: d.Options[index], LanguagePair: d.Pair})
			case "moderation":
				if !staff(p) {
					b.send(token, chat, 0, "Нет доступа к модерации.", nil)
					return
				}
				result, err = b.app.ResolveCase(ctx, p, service.ResolveCaseInput{CandidateID: d.IDs[index]})
			case "pairs":
				selected := d.IDs[index]
				result, err = b.app.UpdateMe(ctx, p, service.UpdateMeInput{LanguagePair: &selected})
			}
			if err != nil {
				b.fail(token, chat, err)
				return
			}
			if record.State == "pairs" {
				if err = b.save(ctx, tg, "idle", dialogue{}); err != nil {
					b.fail(token, chat, err)
					return
				}
				b.send(token, chat, edit, "Выбрано: "+d.Options[index], menu())
				return
			}
			if err = b.save(ctx, tg, "result", d); err != nil {
				b.fail(token, chat, err)
				return
			}
			keys := keyboard{{btn("Следующий перевод", "act:"+d.Nonce+":next")}, {btn("Меню", "go:start")}}
			text := "Перевод принят.\n/daily — задания; /quests — цели."
			if record.State == "community" {
				text = fmt.Sprintf("Голос сохранён. Бонус целей: %v XP.", result.Value.(domain.Object)["questBonusXp"])
			}
			if record.State == "moderation" {
				text = "Перевод утверждён."
			}
			if record.State == "waiting_answer" || record.State == "review" {
				out := result.Value.(domain.Object)
				correct := out["correct"] == true
				verdict := "Неправильно"
				style := "danger"
				if correct {
					verdict = "Правильно"
					style = "success"
				}
				text = fmt.Sprintf("%s\n\n%s\n\nПравильный перевод: %v\n+%v XP. Всего: %v XP", verdict, d.Text, out["correctTranslation"], out["xpEarned"], out["totalXp"])
				keys = append(keyboard{{button{Text: verdict + ": " + short(d.Options[index], 45), Data: "done", Style: style}}}, keys...)
			}
			b.send(token, chat, edit, text, keys)
			return
		} else {
			b.send(token, chat, 0, "Ответ уже обработан. Нажмите «Следующий перевод».", nil)
			return
		}
	}
	if callback && input == "done" {
		return
	}
	if !strings.HasPrefix(input, "/") && b.uploadText(ctx, token, tg, chat, p, record.State, d, input) {
		return
	}
	if !strings.HasPrefix(input, "/") && record.State == "draft_edit" {
		if p.Actor.Role != "admin" {
			b.send(token, chat, 0, "Нет доступа к черновикам.", nil)
			return
		}
		first, second, ok := strings.Cut(input, "\n---\n")
		if !ok {
			b.send(token, chat, 0, "Разделите два перевода строкой ---", nil)
			return
		}
		p.ID = d.ID
		_, err = b.app.SaveManualTranslations(ctx, p, service.SaveManualTranslationsInput{LanguagePair: d.Pair, First: first, Second: second})
		if err != nil {
			b.fail(token, chat, err)
			return
		}
		if err = b.save(ctx, tg, "draft", d); err != nil {
			b.fail(token, chat, err)
			return
		}
		b.draftCard(token, chat, 0, d, "Переводы сохранены.\n\n"+first+"\n\n"+second)
		return
	}
	if !strings.HasPrefix(input, "/") && record.State == "proposal" {
		p.ID = d.ID
		p.Filters["langPair"] = d.Pair
		_, err = b.app.VoteTranslation(ctx, p, service.VoteInput{Translation: input, LanguagePair: d.Pair})
		if err != nil {
			b.fail(token, chat, err)
			return
		}
		if err = b.save(ctx, tg, "result", d); err != nil {
			b.fail(token, chat, err)
			return
		}
		b.send(token, chat, 0, "Ваш перевод отправлен на рассмотрение.", keyboard{{btn("Следующий перевод", "go:community")}})
		return
	}
	command, arg, _ := strings.Cut(input, " ")
	command = strings.Split(command, "@")[0]
	arg = strings.TrimSpace(arg)
	switch command {
	case "/start", "/help", "/cancel":
		if err = b.save(ctx, tg, "idle", dialogue{}); err != nil {
			b.fail(token, chat, err)
			return
		}
		text := "Һаумыһығыҙ!\n/daily — задания\n/vocabulary — словарь\n/review — повторить слова\n/community — переводы сообщества\n/library слово — поиск переводов\n/export json|csv — выгрузка\n/quests — цели\n/profile — профиль\n/achievements — достижения\n/leaders — рейтинг\n/pairs — языки\n/cancel — отмена"
		if p.Actor.Role == "teacher" || p.Actor.Role == "admin" {
			text += "\n/classes — мои классы\n/class ID — ученики\n/addstudent ID_класса ID_ученика\n/newclass название — создать класс\n/report ID_класса — отчёт"
		}
		if staff(p) {
			text += "\n/moderation — спорные переводы\n/synonyms ID_фрагмента — группы равнозначных переводов"
		}
		if p.Actor.Role == "admin" {
			text += "\n/drafts слово — черновики на проверке\n/schools — школы\n/school ID_преподавателя ID_школы\n/role ID_пользователя роль\nДля загрузки отправьте TXT или аудио MP3, WAV, OGG"
		}
		b.send(token, chat, edit, text, menu())
	case "/daily":
		result, e := b.app.DailyTask(ctx, p)
		if e != nil {
			b.fail(token, chat, e)
			return
		}
		out := result.Value.(domain.Object)
		d = dialogue{Nonce: security.UUID(), Kind: "daily", ID: out["taskId"].(string), Pair: pair, Text: out["sourceText"].(string), Options: out["options"].([]string)}
		raw, _ := json.Marshal(out["source"])
		var source struct {
			MaterialID string `json:"materialId"`
			HasAudio   bool   `json:"hasAudio"`
			Start, End *int64
		}
		_ = json.Unmarshal(raw, &source)
		if source.HasAudio {
			d.Material = source.MaterialID
		}
		b.card(ctx, token, tg, chat, edit, "waiting_answer", d)
	case "/vocabulary":
		b.vocabulary(ctx, token, tg, chat, edit, p, arg)
	case "/review":
		result, e := b.app.Vocabulary(ctx, p)
		if e != nil {
			b.fail(token, chat, e)
			return
		}
		b.review(ctx, token, tg, chat, edit, p, result.Value.([]service.VocabularyItem))
	case "/community":
		result, e := b.app.Community(ctx, p)
		if e != nil {
			b.fail(token, chat, e)
			return
		}
		items := result.Value.([]service.CommunityItem)
		if len(items) == 0 {
			b.send(token, chat, edit, "Пока нет переводов для голосования.", menu())
			return
		}
		item := items[0]
		d = dialogue{Nonce: security.UUID(), Kind: "community", ID: item.ID, Pair: pair, Text: item.Text}
		for _, c := range item.Candidates {
			d.Options = append(d.Options, c.Translation)
		}
		b.card(ctx, token, tg, chat, edit, "community", d)
	case "/export":
		if arg == "" {
			arg = "json"
		}
		p.Filters["format"] = arg
		result, e := b.app.ExportTranslations(ctx, p)
		if e != nil {
			b.fail(token, chat, e)
			return
		}
		file := result.File
		if file == nil {
			raw, e := json.MarshalIndent(result.Value, "", "  ")
			if e != nil {
				b.fail(token, chat, e)
				return
			}
			file = &domain.File{Name: "translations.json", Data: raw}
		}
		if e = b.document(token, chat, *file, "Библиотека переводов · "+pair); e != nil {
			b.fail(token, chat, e)
		}
	case "/library":
		b.library(ctx, token, tg, chat, edit, p, arg)
	case "/profile":
		result, e := b.app.Progress(ctx, p)
		if e != nil {
			b.fail(token, chat, e)
			return
		}
		v := result.Value.(domain.Object)
		b.send(token, chat, edit, fmt.Sprintf("%v\nID: %s\nРоль: %v\nЯзыки: %s\nУровень: %v\nОпыт уровня: %v/%v XP\nВсего: %v XP\nСерия: %v дней\nВыполнено заданий: %v", profile["displayName"], id, p.Actor.Role, pair, v["level"], v["xpInLevel"], v["xpForNextLevel"], v["xp"], v["streak"], v["completedTasks"]), menu())
	case "/quests":
		result, e := b.app.DailyQuests(ctx, p)
		if e != nil {
			b.fail(token, chat, e)
			return
		}
		text := "Цели на сегодня\n"
		for _, category := range []string{"exercises", "translations"} {
			title := "Задания"
			if category == "translations" {
				title = "Переводы"
			}
			text += "\n" + title + "\n"
			for _, q := range result.Value.(domain.Object)["quests"].([]domain.Object) {
				if q["category"] == category {
					text += fmt.Sprintf("%v: %v/%v (+%v XP)\n", q["title"], q["progress"], q["goal"], q["rewardXp"])
				}
			}
		}
		b.send(token, chat, edit, text, menu())
	case "/achievements":
		result, e := b.app.Achievements(ctx, p)
		if e != nil {
			b.fail(token, chat, e)
			return
		}
		text := "Достижения\n"
		for _, a := range result.Value.([]domain.Object) {
			status := "Не получено"
			if a["unlocked"] == true {
				status = "Получено"
			}
			text += fmt.Sprintf("\n%v — %s\n%v (%v/%v)\n", a["name"], status, a["description"], a["progress"], a["threshold"])
		}
		b.send(token, chat, edit, text, menu())
	case "/pairs":
		result, e := b.app.ListPairs(ctx, p)
		if e != nil {
			b.fail(token, chat, e)
			return
		}
		raw, _ := json.Marshal(result.Value)
		var pairs []struct{ Code, Name string }
		_ = json.Unmarshal(raw, &pairs)
		d = dialogue{Nonce: security.UUID(), Kind: "pairs", Text: "Выберите направление перевода"}
		for _, x := range pairs {
			d.Options = append(d.Options, x.Name)
			d.IDs = append(d.IDs, x.Code)
		}
		b.card(ctx, token, tg, chat, edit, "pairs", d)
	case "/leaders":
		result, e := b.app.Leaderboard(ctx, p)
		if e != nil {
			b.fail(token, chat, e)
			return
		}
		text := "Рейтинг за неделю\n"
		for _, x := range result.Value.(domain.Object)["entries"].([]domain.Object) {
			text += fmt.Sprintf("%v. %v — %v\n", x["rank"], x["displayName"], x["score"])
		}
		b.send(token, chat, edit, text, menu())
	default:
		if b.staffCommand(ctx, token, tg, chat, edit, p, command, arg) {
			return
		}
		b.send(token, chat, 0, "Выберите раздел в меню. /help — команды.", menu())
	}
}
func short(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
func staff(p domain.Parameters) bool { return p.Actor.Role == "moderator" || p.Actor.Role == "admin" }
func (b *Bot) card(ctx context.Context, token string, tg, chat, edit int64, state string, d dialogue) {
	if err := b.save(ctx, tg, state, d); err != nil {
		b.fail(token, chat, err)
		return
	}
	text := d.Text + "\n"
	keys := keyboard{}
	start := d.Page * 6
	if start < 0 || start >= len(d.Options) {
		start = 0
		d.Page = 0
	}
	end := start + 6
	if end > len(d.Options) {
		end = len(d.Options)
	}
	for i := start; i < end; i++ {
		option := d.Options[i]
		text += fmt.Sprintf("\n%d. %s", i+1, option)
		keys = append(keys, []button{btn(fmt.Sprintf("%d. %s", i+1, short(option, 45)), fmt.Sprintf("act:%s:%d", d.Nonce, i))})
	}
	nav := []button{}
	if start > 0 {
		nav = append(nav, btn("Назад", "act:"+d.Nonce+":prevoptions"))
	}
	if end < len(d.Options) {
		nav = append(nav, btn("Далее", "act:"+d.Nonce+":nextoptions"))
	}
	if len(nav) > 0 {
		keys = append(keys, nav)
	}
	if state == "community" {
		keys = append(keys, []button{btn("Предложить свой перевод", "act:"+d.Nonce+":own")})
	}
	if d.Material != "" {
		keys = append(keys, []button{btn("Слушать аудио", "act:"+d.Nonce+":audio")})
	}
	keys = append(keys, []button{btn("Меню", "go:start")})
	b.send(token, chat, edit, text, keys)
}
func (b *Bot) review(ctx context.Context, token string, tg, chat, edit int64, p domain.Parameters, items []service.VocabularyItem) {
	if len(items) == 0 {
		b.send(token, chat, edit, "Повторение завершено. /daily — новые задания.", menu())
		return
	}
	item := items[0]
	p.ID = item.ID
	p.Filters["langPair"] = item.Pair
	result, err := b.app.VocabularyPractice(ctx, p)
	if err != nil {
		b.fail(token, chat, err)
		return
	}
	v := result.Value.(domain.Object)
	d := dialogue{Nonce: security.UUID(), Kind: "review", ID: item.ID, Pair: item.Pair, Text: v["sourceText"].(string), Options: v["options"].([]string), Session: v["sessionId"].(string), Queue: items[1:]}
	b.card(ctx, token, tg, chat, edit, "review", d)
}
