package service

import (
	"bashkir-school/backend/internal/domain"
	"context"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"net/mail"
	"strings"
)

// RegisterTelegram creates and binds the student atomically; no plaintext password is persisted.
func (s *Service) RegisterTelegram(ctx context.Context, tg int64, in RegisterInput) error {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	address, err := mail.ParseAddress(in.Email)
	if err != nil || address.Address != in.Email || len(in.Email) > 254 || len([]rune(in.DisplayName)) < 2 || len([]rune(in.DisplayName)) > 100 || len(in.Password) < 8 || len(in.Password) > 72 {
		return domain.Failure(domain.Invalid, "INVALID_REGISTRATION", "Проверьте имя, email и пароль (8–72 байта)")
	}
	if in.LanguagePair == "" {
		in.LanguagePair = "ba-ru"
	}
	if !s.validPair(ctx, in.LanguagePair) {
		return domain.Failure(domain.Invalid, "INVALID_PAIR", "Языковая пара недоступна")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.FindUserByTelegram(ctx, tg); err == nil {
		return domain.Failure(domain.Conflict, "ALREADY_LINKED", "Telegram уже привязан к аккаунту")
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	user, err := tx.CreateUser(ctx, in.Email, string(hash), in.DisplayName, in.LanguagePair)
	if errors.Is(err, ErrConflict) {
		return domain.Failure(domain.Conflict, "EMAIL_EXISTS", "Почта уже зарегистрирована. Привяжите аккаунт кодом из профиля на сайте.")
	}
	if err != nil {
		return err
	}
	tag, err := tx.AssignTelegramAccount(ctx, tg, user.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrConflict
	}
	_, err = tx.SaveBotDialogue(ctx, tg, "idle", nil, []byte(`{}`))
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
