-- Old intentionally wrong draft suggestions must not become potential translations.
UPDATE candidates c SET is_seed=FALSE,is_correct=FALSE
FROM fragment_ai_suggestions ai JOIN fragments f ON f.id=ai.fragment_id
WHERE f.review_status='draft' AND c.fragment_id=ai.fragment_id AND c.lang_pair=ai.lang_pair AND c.translation=ai.wrong_translation;
UPDATE fragment_ai_suggestions ai SET wrong_translation='',error_explanation=''
FROM fragments f WHERE f.id=ai.fragment_id AND f.review_status='draft';
ALTER TABLE fragment_ai_suggestions RENAME COLUMN reference_translation TO first_translation;
ALTER TABLE fragment_ai_suggestions RENAME COLUMN wrong_translation TO second_translation;

UPDATE tasks SET status='retired' WHERE status='pending';
UPDATE vocabulary_practice SET completed_at=now() WHERE completed_at IS NULL;
