package service

import (
	"context"
	"time"

	"bashkir-school/backend/internal/domain"
)

// Daily challenges are server-owned; clients cannot choose their rewards or progress.
type questDefinition struct {
	Code, Title, Description string
	Goal, RewardXP           int
}

var dailyQuestDefinitions = []questDefinition{
	{"three_translations", "Вклад в переводы", "Проголосуйте за перевод 3 фрагментов", 3, 50},
	{"five_translations", "Мастер переводов", "Проголосуйте за перевод 5 фрагментов", 5, 100},
	{"one_correction", "Внимательный переводчик", "Предложите новый вариант перевода", 1, 25},
	{"three_exercises", "Первые 3 задания", "Правильно выполните 3 учебных задания", 3, 50},
	{"five_exercises", "Практика языка", "Правильно выполните 5 учебных заданий", 5, 100},
	{"one_correct_exercise", "Верный ответ", "Правильно ответьте на учебное задание", 1, 25},
}

func questCount(code string, total, correct, votes, corrections int) int {
	switch code {
	case "three_translations", "five_translations":
		return votes
	case "one_correction":
		return corrections
	case "one_correct_exercise":
		return correct
	default:
		return total
	}
}

// beginDailyQuests ensures that each user receives the same challenge list throughout a day.
func (s *Service) beginDailyQuests(ctx context.Context, tx Transaction, userID string) error {
	_, err := tx.EnsureDailyQuests(ctx, userID)
	return err
}

// awardDailyQuestBonuses is called in the same transaction as task completion.
// It receives a locked user row from answerCore, preventing concurrent double rewards.
func (s *Service) awardDailyQuestBonuses(ctx context.Context, tx Transaction, userID string) (int, []string, error) {
	if err := s.beginDailyQuests(ctx, tx, userID); err != nil {
		return 0, nil, err
	}
	var total, corrections int
	recordCountDailyAnswers, err := tx.CountDailyAnswers(ctx, userID)
	total, corrections = recordCountDailyAnswers.Total,
		recordCountDailyAnswers.Corrections

	if err != nil {
		return 0, nil, err
	}

	votes, err := tx.CommunityCount(ctx, userID, false)
	if err != nil {
		return 0, nil, err
	}
	proposed, err := tx.CommunityCount(ctx, userID, true)
	if err != nil {
		return 0, nil, err
	}
	var bonus int
	unlocked := []string{}
	for _, quest := range dailyQuestDefinitions {
		count := questCount(quest.Code, total, corrections, votes, proposed)
		if count < quest.Goal {
			continue
		}
		var questID string
		// A row may be rewarded once; RETURNING only occurs on the first update.
		recordClaimQuestReward, err := tx.ClaimQuestReward(ctx, userID, quest.Code)
		questID = recordClaimQuestReward.QuestID

		if err == ErrNotFound {
			continue
		}
		if err != nil {
			return 0, nil, err
		}
		_, err = tx.RecordQuestReward(ctx, userID, questID, quest.RewardXP)
		if err != nil {
			return 0, nil, err
		}
		bonus += quest.RewardXP
		unlocked = append(unlocked, quest.Title)
	}
	if bonus > 0 {
		_, err = tx.AddQuestExperience(ctx, bonus, userID)
		if err != nil {
			return 0, nil, err
		}
	}
	return bonus, unlocked, nil
}

func (s *Service) DailyQuests(ctx context.Context, p domain.Parameters) (domain.Result, error) {

	userID := p.Actor.ID
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return domain.Result{}, domain.Failure(domain.Internal, "DB_ERROR", "Не удалось получить ежедневные цели")
	}
	defer tx.Rollback(ctx)
	if err := s.beginDailyQuests(ctx, tx, userID); err != nil {
		return domain.Result{}, domain.Failure(domain.Internal, "DB_ERROR", "Не удалось создать ежедневные цели")
	}
	var total, corrections int
	var recordGetDailyAnswerCounts GetDailyAnswerCountsRecord
	recordGetDailyAnswerCounts, err = tx.GetDailyAnswerCounts(ctx, userID)
	total, corrections = recordGetDailyAnswerCounts.Total,
		recordGetDailyAnswerCounts.Corrections

	if err != nil {
		return domain.Result{}, domain.Failure(domain.Internal, "DB_ERROR", "Не удалось подсчитать прогресс")
	}

	votes, err := tx.CommunityCount(ctx, userID, false)
	if err != nil {
		return domain.Result{}, err
	}
	proposed, err := tx.CommunityCount(ctx, userID, true)
	if err != nil {
		return domain.Result{}, err
	}
	rows1, err := tx.ListDailyQuestClaims(ctx, userID)
	if err != nil {
		return domain.Result{}, domain.Failure(domain.Internal, "DB_ERROR", "Не удалось загрузить цели")
	}
	claimed := map[string]*time.Time{}
	for _, row := range rows1 {
		var code string
		var awarded *time.Time
		{
			code, awarded = row.Code, row.Awarded
		}

		claimed[code] = awarded
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Result{}, domain.Failure(domain.Internal, "DB_ERROR", "Ошибка фиксации целей")
	}

	items := []domain.Object{}
	for _, definition := range dailyQuestDefinitions {
		count := questCount(definition.Code, total, corrections, votes, proposed)
		if count > definition.Goal {
			count = definition.Goal
		}
		items = append(items, domain.Object{
			"category": questCategory(definition.Code), "code": definition.Code, "title": definition.Title,
			"description": definition.Description, "goal": definition.Goal,
			"progress": count, "rewardXp": definition.RewardXP,
			"completed": count >= definition.Goal, "rewarded": claimed[definition.Code] != nil,
		})
	}
	return domain.OK(domain.Object{"date": time.Now().UTC().Format("2006-01-02"), "quests": items}), nil
}

func questCategory(code string) string {
	if code == "three_translations" || code == "five_translations" || code == "one_correction" {
		return "translations"
	}
	return "exercises"
}
