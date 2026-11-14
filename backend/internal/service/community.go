package service

import (
	"bashkir-school/backend/internal/domain"
	"context"
	"encoding/json"
	"strings"
)

type CommunityItem struct {
	ID         string               `json:"id"`
	Text       string               `json:"text"`
	Candidates []CommunityCandidate `json:"candidates"`
}
type CommunityCandidate struct {
	ID          string `json:"id"`
	Translation string `json:"translation"`
	Votes       int    `json:"votes"`
}
type VocabularyItem struct {
	ID          string `json:"id"`
	SourceText  string `json:"sourceText"`
	Translation string `json:"translation"`
	Pair        string `json:"languagePair"`
	Reviews     int    `json:"reviews"`
}
type VocabularyPracticeRecord struct {
	ID, SourceText, Expected string
	Options, Result          []byte
}
type CommunityRepository interface {
	TranslationsEquivalent(context.Context, string, string, string, string) (bool, error)
	CreateVocabularyPractice(context.Context, string, string, string) (VocabularyPracticeRecord, error)
	LockVocabularyPractice(context.Context, string, string, string, string) (VocabularyPracticeRecord, error)
	RewardVocabularyPractice(context.Context, string, string) (Command, error)
	CompleteVocabularyPractice(context.Context, string, []byte) error
	ListCommunity(context.Context, string, string) ([]CommunityItem, error)
	CommunityEligible(context.Context, string, string) (bool, error)
	SaveCommunityVote(context.Context, string, string, string, string) error
	ExpectedTranslation(context.Context, string) (string, error)
	GradeExercise(context.Context, string, string, string, string, string) (bool, error)
	LearnVocabulary(context.Context, string, string, string, string) error
	ListVocabulary(context.Context, string, string) ([]VocabularyItem, error)
	ReviewVocabulary(context.Context, string, string, string) (string, error)
	CommunityCount(context.Context, string, bool) (int, error)
}
type VoteInput struct {
	Translation  string `json:"translation" binding:"required,max=2000"`
	LanguagePair string `json:"languagePair" binding:"required"`
}
type ReviewInput struct {
	SessionID    string `json:"sessionId" binding:"required,uuid"`
	Translation  string `json:"translation" binding:"required,max=2000"`
	LanguagePair string `json:"languagePair" binding:"required"`
}

func (s *Service) Community(ctx context.Context, p domain.Parameters) (domain.Result, error) {
	pair := p.Filter("langPair", "ba-ru")
	if !s.validPair(ctx, pair) {
		return domain.Result{}, domain.Failure(domain.Invalid, "INVALID_PAIR", "Пара недоступна")
	}
	items, err := s.store.ListCommunity(ctx, p.Actor.ID, pair)
	if err != nil {
		return domain.Result{}, err
	}
	return domain.OK(items), nil
}
func (s *Service) VoteTranslation(ctx context.Context, p domain.Parameters, in VoteInput) (domain.Result, error) {
	text := strings.TrimSpace(in.Translation)
	if text == "" || !s.validPair(ctx, in.LanguagePair) {
		return domain.Result{}, domain.Failure(domain.Invalid, "INVALID_VOTE", "Укажите перевод и действующую языковую пару")
	}
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return domain.Result{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.LockUserProgress(ctx, p.Actor.ID); err != nil {
		return domain.Result{}, err
	}
	if _, err = tx.LockAnswerFragment(ctx, p.ID); err != nil {
		return domain.Result{}, domain.Failure(domain.NotFound, "NOT_FOUND", "Фрагмент не найден")
	}
	eligible, err := tx.CommunityEligible(ctx, p.ID, in.LanguagePair)
	if err != nil {
		return domain.Result{}, err
	}
	if !eligible {
		return domain.Result{}, domain.Failure(domain.Conflict, "ALREADY_APPROVED", "Фрагмент недоступен или уже утверждён")
	}
	if err = tx.SaveCommunityVote(ctx, p.Actor.ID, p.ID, in.LanguagePair, text); err != nil {
		return domain.Result{}, err
	}
	if err = s.reconcileTranslation(ctx, tx, p.ID, in.LanguagePair); err != nil {
		return domain.Result{}, err
	}
	bonus, quests, err := s.awardDailyQuestBonuses(ctx, tx, p.Actor.ID)
	if err != nil {
		return domain.Result{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.Result{}, err
	}
	return domain.OK(domain.Object{"status": "accepted", "questBonusXp": bonus, "unlockedQuests": quests}), nil
}
func (s *Service) Vocabulary(ctx context.Context, p domain.Parameters) (domain.Result, error) {
	items, err := s.store.ListVocabulary(ctx, p.Actor.ID, p.Filter("langPair", "ba-ru"))
	if err != nil {
		return domain.Result{}, err
	}
	return domain.OK(items), nil
}

func (s *Service) VocabularyPractice(ctx context.Context, p domain.Parameters) (domain.Result, error) {
	item, err := s.store.CreateVocabularyPractice(ctx, p.Actor.ID, p.ID, p.Filter("langPair", "ba-ru"))
	if err != nil {
		return domain.Result{}, domain.Failure(domain.NotFound, "NOT_FOUND", "Слово не найдено или для него пока нет вариантов повторения")
	}
	options := []string{}
	if err = json.Unmarshal(item.Options, &options); err != nil {
		return domain.Result{}, err
	}
	return domain.OK(domain.Object{"sessionId": item.ID, "fragmentId": p.ID, "sourceText": item.SourceText, "options": options}), nil
}
func (s *Service) RepeatVocabulary(ctx context.Context, p domain.Parameters, in ReviewInput) (domain.Result, error) {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return domain.Result{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.LockUserProgress(ctx, p.Actor.ID); err != nil {
		return domain.Result{}, err
	}
	session, err := tx.LockVocabularyPractice(ctx, p.Actor.ID, p.ID, in.LanguagePair, in.SessionID)
	if err != nil {
		return domain.Result{}, domain.Failure(domain.NotFound, "NOT_FOUND", "Карточка повторения не найдена")
	}
	if len(session.Result) > 0 {
		out := domain.Object{}
		if err = json.Unmarshal(session.Result, &out); err != nil {
			return domain.Result{}, err
		}
		out["alreadyProcessed"] = true
		return domain.OK(out), nil
	}
	options := []string{}
	if err = json.Unmarshal(session.Options, &options); err != nil {
		return domain.Result{}, err
	}
	valid := false
	for _, option := range options {
		if in.Translation == option {
			valid = true
		}
	}
	if !valid {
		return domain.Result{}, domain.Failure(domain.Invalid, "INVALID_CHOICE", "Выберите один из вариантов карточки")
	}
	correct, err := tx.TranslationsEquivalent(ctx, p.ID, in.LanguagePair, in.Translation, session.Expected)
	if err != nil {
		return domain.Result{}, err
	}
	reward := 0
	if correct {
		tag, err := tx.RewardVocabularyPractice(ctx, p.Actor.ID, session.ID)
		if err != nil {
			return domain.Result{}, err
		}
		if tag.RowsAffected() == 1 {
			reward = 10
		}
	}
	progress, err := tx.AdvanceUserProgress(ctx, p.Actor.ID, reward)
	if err != nil {
		return domain.Result{}, err
	}
	if _, err = tx.ReviewVocabulary(ctx, p.Actor.ID, p.ID, in.LanguagePair); err != nil {
		return domain.Result{}, err
	}
	out := domain.Object{"correct": correct, "correctTranslation": session.Expected, "xpEarned": reward, "totalXp": progress.XP}
	raw, err := json.Marshal(out)
	if err != nil {
		return domain.Result{}, err
	}
	if err = tx.CompleteVocabularyPractice(ctx, session.ID, raw); err != nil {
		return domain.Result{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.Result{}, err
	}
	return domain.OK(out), nil
}
