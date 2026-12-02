DROP INDEX IF EXISTS idx_game_sessions_room_created;
DROP INDEX IF EXISTS idx_teams_room;
DROP INDEX IF EXISTS idx_room_members_room;
DROP INDEX IF EXISTS idx_rooms_status_created;
DROP INDEX IF EXISTS idx_player_answers_team_question;

DELETE FROM player_answers WHERE session_player_id IS NULL;

ALTER TABLE player_answers
	ALTER COLUMN session_player_id SET NOT NULL,
	DROP COLUMN IF EXISTS team_id;

ALTER TABLE session_players
	DROP COLUMN IF EXISTS room_member_id;

ALTER TABLE game_sessions
	DROP COLUMN IF EXISTS forfeited_by_member_id,
	DROP COLUMN IF EXISTS question_ended_at,
	DROP COLUMN IF EXISTS round_phase;

ALTER TABLE teams
	DROP COLUMN IF EXISTS status,
	DROP COLUMN IF EXISTS remaining_lives,
	DROP COLUMN IF EXISTS order_index,
	DROP COLUMN IF EXISTS color;

ALTER TABLE room_members
	DROP COLUMN IF EXISTS last_seen_at,
	DROP COLUMN IF EXISTS team_id,
	DROP COLUMN IF EXISTS is_ready,
	DROP COLUMN IF EXISTS player_token_hash;

ALTER TABLE rooms
	DROP COLUMN IF EXISTS teams_locked,
	DROP COLUMN IF EXISTS max_players,
	DROP COLUMN IF EXISTS active_session_id,
	DROP COLUMN IF EXISTS mode,
	DROP COLUMN IF EXISTS quiz_id;
