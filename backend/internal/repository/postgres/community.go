package postgres

import (
	"bashkir-school/backend/internal/service"
	"context"
)

func (q *Queries) ListCommunity(ctx context.Context, user, pair string) ([]service.CommunityItem, error) {
	rows, err := q.db.Query(ctx, `SELECT f.id,f.text_ba FROM fragments f JOIN language_pairs lp ON lp.code=$2 AND lp.active AND lp.source_lang=f.source_lang
 WHERE f.review_status='published' AND EXISTS(SELECT 1 FROM candidates c WHERE c.fragment_id=f.id AND c.lang_pair=$2)
 AND NOT EXISTS(SELECT 1 FROM translations tr WHERE tr.fragment_id=f.id AND tr.lang_pair=$2 AND tr.status='confirmed')
 AND NOT EXISTS(SELECT 1 FROM translation_votes v WHERE v.user_id=$1 AND v.fragment_id=f.id AND v.lang_pair=$2)
 ORDER BY f.created_at,f.id LIMIT 30`, user, pair)
	if err != nil {
		return nil, err
	}
	items := []service.CommunityItem{}
	for rows.Next() {
		var item service.CommunityItem
		if err = rows.Scan(&item.ID, &item.Text); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range items {
		candidates, err := q.db.Query(ctx, `SELECT c.id,c.translation,count(v.user_id)::int FROM candidates c LEFT JOIN translation_votes v ON v.candidate_id=c.id WHERE c.fragment_id=$1 AND c.lang_pair=$2 AND c.is_correct IS DISTINCT FROM FALSE GROUP BY c.id ORDER BY c.created_at,c.id`, items[i].ID, pair)
		if err != nil {
			return nil, err
		}
		items[i].Candidates = []service.CommunityCandidate{}
		for candidates.Next() {
			var c service.CommunityCandidate
			if err = candidates.Scan(&c.ID, &c.Translation, &c.Votes); err != nil {
				candidates.Close()
				return nil, err
			}
			items[i].Candidates = append(items[i].Candidates, c)
		}
		err = candidates.Err()
		candidates.Close()
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}
func (q *Queries) CommunityEligible(ctx context.Context, id, pair string) (bool, error) {
	var eligible bool
	err := q.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fragments f JOIN language_pairs lp ON lp.code=$2 AND lp.active AND lp.source_lang=f.source_lang WHERE f.id=$1 AND f.review_status='published'
 AND EXISTS(SELECT 1 FROM candidates c WHERE c.fragment_id=f.id AND c.lang_pair=$2)
 AND NOT EXISTS(SELECT 1 FROM translations tr WHERE tr.fragment_id=f.id AND tr.lang_pair=$2 AND tr.status='confirmed'))`, id, pair).Scan(&eligible)
	return eligible, err
}
func (q *Queries) SaveCommunityVote(ctx context.Context, user, id, pair, text string) error {
	var existing bool
	if err := q.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM candidates WHERE fragment_id=$1 AND lang_pair=$2 AND normalize_translation(translation)=normalize_translation($3))`, id, pair, text).Scan(&existing); err != nil {
		return err
	}
	var candidate string
	err := q.db.QueryRow(ctx, `INSERT INTO candidates(fragment_id,lang_pair,translation,normalized_text) VALUES($1,$2,$3,normalize_translation($3)) ON CONFLICT(fragment_id,lang_pair,translation) DO UPDATE SET translation=EXCLUDED.translation RETURNING id`, id, pair, text).Scan(&candidate)
	if err != nil {
		return err
	}
	_, err = q.exec(ctx, `INSERT INTO translation_votes(user_id,fragment_id,lang_pair,candidate_id,is_proposal) VALUES($1,$2,$3,$4,$5) ON CONFLICT(user_id,fragment_id,lang_pair) DO NOTHING`, user, id, pair, candidate, !existing)
	if err != nil {
		return err
	}
	// Open a review case immediately, so moderation may approve before five votes.
	_, err = q.exec(ctx, `INSERT INTO moderation_cases(fragment_id,lang_pair) VALUES($1,$2) ON CONFLICT(fragment_id,lang_pair) DO NOTHING`, id, pair)
	return err
}
func (q *Queries) ExpectedTranslation(ctx context.Context, id string) (string, error) {
	var text string
	err := q.db.QueryRow(ctx, `SELECT COALESCE(expected_translation,'') FROM tasks WHERE id=$1`, id).Scan(&text)
	return text, err
}
func (q *Queries) GradeExercise(ctx context.Context, task, fragment, pair, text, expected string) (bool, error) {
	var correct bool
	err := q.db.QueryRow(ctx, `UPDATE answers SET is_correct=translations_equivalent($4,$5,$2,$3) WHERE task_id=$1 RETURNING is_correct`, task, text, expected, fragment, pair).Scan(&correct)
	return correct, err
}
func (q *Queries) LearnVocabulary(ctx context.Context, user, id, pair, expected string) error {
	_, err := q.exec(ctx, `INSERT INTO vocabulary(user_id,fragment_id,lang_pair,source_text,translation) SELECT $1,id,$3,text_ba,$4 FROM fragments WHERE id=$2 ON CONFLICT(user_id,fragment_id,lang_pair) DO UPDATE SET translation=EXCLUDED.translation`, user, id, pair, expected)
	return err
}
func (q *Queries) ListVocabulary(ctx context.Context, user, pair string) ([]service.VocabularyItem, error) {
	rows, err := q.db.Query(ctx, `SELECT fragment_id,source_text,translation,lang_pair,reviews FROM vocabulary WHERE user_id=$1 AND lang_pair=$2 ORDER BY reviewed_at NULLS FIRST,learned_at DESC`, user, pair)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []service.VocabularyItem{}
	for rows.Next() {
		var item service.VocabularyItem
		if err = rows.Scan(&item.ID, &item.SourceText, &item.Translation, &item.Pair, &item.Reviews); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
func (q *Queries) ReviewVocabulary(ctx context.Context, user, id, pair string) (string, error) {
	var text string
	err := q.db.QueryRow(ctx, `UPDATE vocabulary SET reviews=reviews+1,reviewed_at=now() WHERE user_id=$1 AND fragment_id=$2 AND lang_pair=$3 RETURNING translation`, user, id, pair).Scan(&text)
	return text, err
}
func (q *Queries) CommunityCount(ctx context.Context, user string, corrections bool) (int, error) {
	var count int
	err := q.db.QueryRow(ctx, `SELECT count(*)::int FROM translation_votes v JOIN candidates c ON c.id=v.candidate_id WHERE v.user_id=$1 AND v.created_at::date=CURRENT_DATE AND (NOT $2 OR v.is_proposal)`, user, corrections).Scan(&count)
	return count, err
}

func (q *Queries) CreateVocabularyPractice(ctx context.Context, user, id, pair string) (service.VocabularyPracticeRecord, error) {
	var record service.VocabularyPracticeRecord
	err := q.db.QueryRow(ctx, `WITH entry AS (
 SELECT v.*,wrong.translation AS wrong FROM vocabulary v
 JOIN fragments source ON source.id=v.fragment_id
 JOIN LATERAL(
 SELECT bank.translation FROM translations bank JOIN fragments other ON other.id=bank.fragment_id
 WHERE bank.lang_pair=v.lang_pair AND bank.status='confirmed' AND bank.fragment_id<>v.fragment_id
 AND other.review_status='published' AND other.source_lang=source.source_lang
 AND normalize_translation(other.text_ba)<>normalize_translation(source.text_ba)
 AND NOT translations_equivalent(v.fragment_id,v.lang_pair,bank.translation,v.translation)
 AND NOT EXISTS(SELECT 1 FROM candidates aliases WHERE aliases.fragment_id=v.fragment_id AND aliases.lang_pair=v.lang_pair AND (aliases.is_correct=TRUE OR aliases.canonical_id IS NOT NULL OR aliases.is_seed) AND normalize_translation(aliases.translation)=normalize_translation(bank.translation))
 ORDER BY random() LIMIT 1) wrong ON TRUE
 WHERE v.user_id=$1 AND v.fragment_id=$2 AND v.lang_pair=$3
 ), chosen AS (
 INSERT INTO vocabulary_practice(user_id,fragment_id,lang_pair,expected_translation,answer_options)
 SELECT user_id,fragment_id,lang_pair,translation,CASE WHEN random()<0.5 THEN jsonb_build_array(translation,wrong) ELSE jsonb_build_array(wrong,translation) END FROM entry
 ON CONFLICT(user_id,fragment_id,lang_pair) WHERE completed_at IS NULL DO UPDATE SET user_id=EXCLUDED.user_id
 RETURNING id,answer_options)
 SELECT chosen.id,v.source_text,chosen.answer_options FROM chosen JOIN vocabulary v ON v.user_id=$1 AND v.fragment_id=$2 AND v.lang_pair=$3`, user, id, pair).Scan(&record.ID, &record.SourceText, &record.Options)
	return record, persistenceError(err)
}
func (q *Queries) LockVocabularyPractice(ctx context.Context, user, fragment, pair, id string) (service.VocabularyPracticeRecord, error) {
	var record service.VocabularyPracticeRecord
	err := q.db.QueryRow(ctx, `SELECT id,expected_translation,answer_options,result FROM vocabulary_practice WHERE id=$4 AND user_id=$1 AND fragment_id=$2 AND lang_pair=$3 AND (completed_at IS NULL OR result IS NOT NULL) FOR UPDATE`, user, fragment, pair, id).Scan(&record.ID, &record.Expected, &record.Options, &record.Result)
	return record, persistenceError(err)
}
func (q *Queries) RewardVocabularyPractice(ctx context.Context, user, sessionID string) (service.Command, error) {
	return q.exec(ctx, `INSERT INTO xp_events(user_id,reason,source_id,amount) VALUES($1,'vocabulary_review',$2,10) ON CONFLICT DO NOTHING`, user, sessionID)
}
func (q *Queries) CompleteVocabularyPractice(ctx context.Context, id string, result []byte) error {
	_, err := q.exec(ctx, `UPDATE vocabulary_practice SET result=$2,completed_at=now() WHERE id=$1`, id, result)
	return err
}

func (q *Queries) TranslationsEquivalent(ctx context.Context, id, pair, left, right string) (bool, error) {
	var equal bool
	err := q.db.QueryRow(ctx, `SELECT translations_equivalent($1,$2,$3,$4)`, id, pair, left, right).Scan(&equal)
	return equal, err
}
