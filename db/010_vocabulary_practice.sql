-- Separate repeat sessions, with server-side options and replay-safe rewards.
CREATE TABLE vocabulary_practice (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES users(id),
 fragment_id uuid NOT NULL REFERENCES fragments(id), lang_pair text NOT NULL,
 expected_translation text NOT NULL, answer_options jsonb NOT NULL,
 result jsonb, created_at timestamptz NOT NULL DEFAULT now(), completed_at timestamptz,
 FOREIGN KEY(user_id,fragment_id,lang_pair) REFERENCES vocabulary(user_id,fragment_id,lang_pair)
);
CREATE UNIQUE INDEX vocabulary_one_pending ON vocabulary_practice(user_id,fragment_id,lang_pair) WHERE completed_at IS NULL;
