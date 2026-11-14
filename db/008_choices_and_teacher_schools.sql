-- Persist choice order and distractors; the client never receives correctness flags.
ALTER TABLE tasks ADD COLUMN answer_options jsonb NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE answers DROP CONSTRAINT answers_answer_type_check;
ALTER TABLE answers ADD CONSTRAINT answers_answer_type_check CHECK(answer_type IN ('confirmation','correction','choice'));
UPDATE tasks t SET answer_options=jsonb_build_array(t.expected_translation,wrong.translation)
FROM candidates wrong
WHERE t.expected_translation IS NOT NULL AND wrong.fragment_id=t.fragment_id AND wrong.lang_pair=t.lang_pair
AND wrong.is_correct=FALSE AND normalize_translation(wrong.translation)<>normalize_translation(t.expected_translation)
AND jsonb_array_length(t.answer_options)=0;
UPDATE tasks SET status='retired' WHERE status='pending' AND jsonb_array_length(answer_options)<>2;
-- Existing classes establish a teacher's initial school. Future assignments are administrator-owned.
UPDATE users u SET school_id=c.school_id FROM classes c WHERE c.teacher_id=u.id AND u.role='teacher' AND u.school_id IS NULL;
