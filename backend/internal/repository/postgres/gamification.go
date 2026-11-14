package postgres

import (
	"context"

	"bashkir-school/backend/internal/service"
)

func (q *Queries) GetLearningProgress(ctx context.Context, id string) (service.GetLearningProgressRecord, error) {
	var record service.GetLearningProgressRecord
	err := q.db.QueryRow(ctx, `SELECT xp,
       streak,
       longest_streak,
    (SELECT count(*)
     FROM tasks
     WHERE user_id = $1
         AND status = 'completed'),
    (SELECT count(*) FROM translation_votes v
     JOIN candidates c ON c.id=v.candidate_id
     LEFT JOIN candidates root ON root.id=c.canonical_id
     JOIN translations tr ON tr.fragment_id=v.fragment_id AND tr.lang_pair=v.lang_pair AND tr.status='confirmed'
     AND normalize_translation(tr.translation)=normalize_translation(COALESCE(root.translation,c.translation))
     WHERE v.user_id=$1)
FROM users
WHERE id = $1`, id).Scan(&record.XP, &record.Streak, &record.Longest, &record.Completed, &record.Confirmed)
	return record,

		persistenceError(err)
}

func (q *Queries) CountCompletedTasks(ctx context.Context, id string) (service.CountCompletedTasksRecord, error) {
	var record service.CountCompletedTasksRecord
	err := q.db.QueryRow(ctx, `SELECT count(*)
FROM tasks
WHERE user_id = $1
    AND status = 'completed'`, id).Scan(&record.Done)
	return record, persistenceError(err)
}

func (q *Queries) ListAchievements(ctx context.Context) ([]service.ListAchievementsRecord, error) {
	rows, err := q.db.Query(ctx, `SELECT code,
       title,
       description,
       threshold,
       criterion
FROM achievements
ORDER BY criterion,threshold`)
	if err != nil {
		return nil, persistenceError(err)
	}
	defer rows.Close()
	records := []service.ListAchievementsRecord{}
	for rows.Next() {
		var record service.ListAchievementsRecord
		if err = rows.Scan(&record.Code, &record.Title, &record.Desc, &record.Threshold, &record.Criterion); err != nil {
			return nil, persistenceError(err)
		}
		records = append(records, record)
	}
	return records, persistenceError(rows.Err())
}
