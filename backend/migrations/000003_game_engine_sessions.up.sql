ALTER TABLE game_sessions
    ADD COLUMN IF NOT EXISTS quiz_title TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS version BIGINT NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS current_question_index INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS total_questions INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS shuffle_seed BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS question_started_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS question_deadline_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS session_deadline_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS paused_remaining_ms INT NOT NULL DEFAULT 0;

ALTER TABLE session_players
    ADD COLUMN IF NOT EXISTS player_token_hash TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS correct_count INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS answered_count INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS best_streak INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS total_latency_ms BIGINT NOT NULL DEFAULT 0;

ALTER TABLE player_answers
    ADD COLUMN IF NOT EXISTS score_breakdown JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS timed_out BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS skipped BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_game_sessions_host_created
    ON game_sessions (host_user_id, created_at DESC)
    WHERE host_user_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_session_questions_session_order
    ON session_questions (session_id, order_index);

CREATE INDEX IF NOT EXISTS idx_player_answers_session_player_time
    ON player_answers (session_id, session_player_id, answered_at);

CREATE INDEX IF NOT EXISTS idx_user_question_progress_user_filter
    ON user_question_progress (user_id, status, is_flagged);

ALTER TABLE user_question_progress
    DROP CONSTRAINT IF EXISTS user_question_progress_status_check;

ALTER TABLE user_question_progress
    ADD CONSTRAINT user_question_progress_status_check
    CHECK (status IN ('unseen', 'wrong', 'mastered'));

