package telegram

import (
	"bashkir-school/backend/internal/service"
	"context"
	"encoding/json"
	"net/mail"
	"strings"
)

func (b *Bot) registration(ctx context.Context, token string, tg, chat, messageID int64, input string) {
	record, err := b.app.BotDialogue(ctx, tg)
	if err != nil {
		b.fail(token, chat, err)
		return
	}
	d := dialogue{}
	_ = json.Unmarshal(record.Context, &d)
	state := record.State
	switch {
	case input == "/cancel":
		if err = b.save(ctx, tg, "idle", dialogue{}); err != nil {
			b.fail(token, chat, err)
			return
		}
		b.send(token, chat, 0, "Регистрация отменена. /register — создать аккаунт.", nil)
	case input == "/register":
		if err = b.save(ctx, tg, "register_name", dialogue{}); err != nil {
			b.fail(token, chat, err)
			return
		}
		b.send(token, chat, 0, "Как вас зовут?\n/cancel — отмена", nil)
	case state == "register_name" && !strings.HasPrefix(input, "/"):
		if len([]rune(input)) < 2 || len([]rune(input)) > 100 {
			b.send(token, chat, 0, "Имя должно содержать 2–100 символов.", nil)
			return
		}
		d.Text = input
		if err = b.save(ctx, tg, "register_email", d); err != nil {
			b.fail(token, chat, err)
			return
		}
		b.send(token, chat, 0, "Укажите email для входа на сайт.", nil)
	case state == "register_email" && !strings.HasPrefix(input, "/"):
		email := strings.ToLower(input)
		address, e := mail.ParseAddress(email)
		if e != nil || address.Address != email {
			b.send(token, chat, 0, "Укажите корректный email.", nil)
			return
		}
		d.Query = email
		if err = b.save(ctx, tg, "register_password", d); err != nil {
			b.fail(token, chat, err)
			return
		}
		b.send(token, chat, 0, "Придумайте пароль (8–72 байта) для входа на сайт.", nil)
	case state == "register_password" && !strings.HasPrefix(input, "/"):
		if messageID != 0 {
			_ = b.tgCall(token, "deleteMessage", map[string]any{"chat_id": chat, "message_id": messageID})
		}
		err = b.app.RegisterTelegram(ctx, tg, service.RegisterInput{DisplayName: d.Text, Email: d.Query, Password: input, LanguagePair: "ba-ru"})
		if err != nil {
			b.fail(token, chat, err)
			return
		}
		b.send(token, chat, 0, "Аккаунт создан. На сайте доступны вход с вашим email и паролем и тот же прогресс.", menu())
	default:
		b.send(token, chat, 0, "Һаумыһығыҙ!\n/register — создать аккаунт\nУже зарегистрированы? Получите код в профиле сайта и отправьте /start КОД.", nil)
	}
}
