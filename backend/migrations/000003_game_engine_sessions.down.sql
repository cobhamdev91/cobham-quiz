DELETE FROM user_question_progress WHERE status = 'unseen';

ALTER TABLE user_question_progress
    DROP CONSTRAINT IF EXISTS user_question_progress_status_check;

ALTER TABLE user_question_progress
    ADD CONSTRAINT user_question_progress_status_check
    CHECK (status IN ('wrong', 'mastered'));

DROP INDEX IF EXISTS idx_user_question_progress_user_filter;
DROP INDEX IF EXISTS idx_player_answers_session_player_time;
DROP INDEX IF EXISTS idx_session_questions_session_order;
DROP INDEX IF EXISTS idx_game_sessions_host_created;

ALTER TABLE player_answers
    DROP COLUMN IF EXISTS skipped,
    DROP COLUMN IF EXISTS timed_out,
    DROP COLUMN IF EXISTS score_breakdown;

ALTER TABLE session_players
    DROP COLUMN IF EXISTS total_latency_ms,
    DROP COLUMN IF EXISTS best_streak,
    DROP COLUMN IF EXISTS answered_count,
    DROP COLUMN IF EXISTS correct_count,
    DROP COLUMN IF EXISTS player_token_hash;

ALTER TABLE game_sessions
    DROP COLUMN IF EXISTS paused_remaining_ms,
    DROP COLUMN IF EXISTS session_deadline_at,
    DROP COLUMN IF EXISTS question_deadline_at,
    DROP COLUMN IF EXISTS question_started_at,
    DROP COLUMN IF EXISTS shuffle_seed,
    DROP COLUMN IF EXISTS total_questions,
    DROP COLUMN IF EXISTS current_question_index,
    DROP COLUMN IF EXISTS version,
    DROP COLUMN IF EXISTS quiz_title;

