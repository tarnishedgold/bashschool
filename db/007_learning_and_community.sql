-- Separate community validation from exercises. Existing data is preserved.
CREATE TABLE translation_votes (
 user_id uuid NOT NULL REFERENCES users(id), fragment_id uuid NOT NULL REFERENCES fragments(id),
 lang_pair text NOT NULL REFERENCES language_pairs(code), candidate_id uuid NOT NULL REFERENCES candidates(id),
 is_proposal boolean NOT NULL DEFAULT FALSE, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(user_id,fragment_id,lang_pair)
);
INSERT INTO translation_votes(user_id,fragment_id,lang_pair,candidate_id,created_at)
SELECT DISTINCT ON(a.user_id,t.fragment_id,t.lang_pair) a.user_id,t.fragment_id,t.lang_pair,a.candidate_id,a.created_at
FROM answers a JOIN tasks t ON t.id=a.task_id ORDER BY a.user_id,t.fragment_id,t.lang_pair,a.created_at DESC,a.id DESC;
UPDATE translation_votes v SET is_proposal=NOT c.is_seed FROM candidates c WHERE c.id=v.candidate_id;
ALTER TABLE tasks ADD COLUMN expected_translation text;
ALTER TABLE answers ADD COLUMN is_correct boolean;
UPDATE tasks SET expected_translation=tr.translation FROM translations tr WHERE tr.fragment_id=tasks.fragment_id AND tr.lang_pair=tasks.lang_pair AND tr.status='confirmed';
ALTER TABLE tasks DROP CONSTRAINT tasks_status_check;
ALTER TABLE tasks ADD CONSTRAINT tasks_status_check CHECK(status IN ('pending','completed','retired'));
UPDATE tasks SET status='retired' WHERE status='pending' AND expected_translation IS NULL;
CREATE TABLE vocabulary (
 user_id uuid NOT NULL REFERENCES users(id), fragment_id uuid NOT NULL REFERENCES fragments(id),
 lang_pair text NOT NULL, source_text text NOT NULL, translation text NOT NULL,
 learned_at timestamptz NOT NULL DEFAULT now(), reviewed_at timestamptz,
 reviews int NOT NULL DEFAULT 0, PRIMARY KEY(user_id,fragment_id,lang_pair)
);
INSERT INTO vocabulary(user_id,fragment_id,lang_pair,source_text,translation)
SELECT DISTINCT ON(t.user_id,t.fragment_id,t.lang_pair) t.user_id,t.fragment_id,t.lang_pair,f.text_ba,t.expected_translation
FROM tasks t JOIN answers a ON a.task_id=t.id JOIN fragments f ON f.id=t.fragment_id
WHERE t.status='completed' AND t.expected_translation IS NOT NULL
ORDER BY t.user_id,t.fragment_id,t.lang_pair,t.completed_at DESC;
ALTER TABLE daily_quests DROP CONSTRAINT daily_quests_code_check;
ALTER TABLE daily_quests ADD CONSTRAINT daily_quests_code_check CHECK(code IN
 ('three_translations','five_translations','one_correction','three_exercises','five_exercises','one_correct_exercise'));
-- Class membership, rather than a student's profile edit, determines school.
CREATE FUNCTION sync_member_school() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 UPDATE users SET school_id=(SELECT school_id FROM classes WHERE id=NEW.class_id) WHERE id=NEW.user_id;
 RETURN NEW;
END $$;
CREATE TRIGGER class_member_school AFTER INSERT OR UPDATE ON class_members FOR EACH ROW EXECUTE FUNCTION sync_member_school();
UPDATE users u SET school_id=cl.school_id FROM class_members cm JOIN classes cl ON cl.id=cm.class_id WHERE cm.user_id=u.id;

INSERT INTO moderation_cases(fragment_id,lang_pair)
SELECT DISTINCT f.id,c.lang_pair FROM fragments f JOIN candidates c ON c.fragment_id=f.id
WHERE f.review_status='published' AND NOT EXISTS(SELECT 1 FROM translations tr WHERE tr.fragment_id=f.id AND tr.lang_pair=c.lang_pair AND tr.status='confirmed')
ON CONFLICT(fragment_id,lang_pair) DO NOTHING;
CREATE INDEX translation_votes_fragment_pair ON translation_votes(fragment_id,lang_pair);
CREATE INDEX translation_votes_user_date ON translation_votes(user_id,created_at);
