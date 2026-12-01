-- Phase 4: Realtime Multiplayer Rooms, Teams, Consensus Answers & Restart-Safe Round State

ALTER TABLE rooms
	ADD COLUMN IF NOT EXISTS quiz_id UUID REFERENCES quizzes(id) ON DELETE SET NULL,
	ADD COLUMN IF NOT EXISTS mode TEXT NOT NULL DEFAULT 'speed_race',
	ADD COLUMN IF NOT EXISTS active_session_id UUID REFERENCES game_sessions(id) ON DELETE SET NULL,
	ADD COLUMN IF NOT EXISTS max_players INT NOT NULL DEFAULT 50 CHECK (max_players BETWEEN 2 AND 200),
	ADD COLUMN IF NOT EXISTS teams_locked BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE room_members
	ADD COLUMN IF NOT EXISTS player_token_hash TEXT NOT NULL DEFAULT '',
	ADD COLUMN IF NOT EXISTS is_ready BOOLEAN NOT NULL DEFAULT FALSE,
	ADD COLUMN IF NOT EXISTS team_id UUID REFERENCES teams(id) ON DELETE SET NULL,
	ADD COLUMN IF NOT EXISTS last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

ALTER TABLE teams
	ADD COLUMN IF NOT EXISTS color TEXT NOT NULL DEFAULT '#2563EB',
	ADD COLUMN IF NOT EXISTS order_index INT NOT NULL DEFAULT 0,
	ADD COLUMN IF NOT EXISTS remaining_lives INT NOT NULL DEFAULT 0,
	ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'eliminated'));

ALTER TABLE game_sessions
	ADD COLUMN IF NOT EXISTS round_phase TEXT NOT NULL DEFAULT 'waiting'
		CHECK (round_phase IN ('waiting', 'question_active', 'question_ended', 'completed')),
	ADD COLUMN IF NOT EXISTS question_ended_at TIMESTAMPTZ,
	ADD COLUMN IF NOT EXISTS forfeited_by_member_id UUID REFERENCES room_members(id) ON DELETE SET NULL;

ALTER TABLE session_players
	ADD COLUMN IF NOT EXISTS room_member_id UUID REFERENCES room_members(id) ON DELETE SET NULL;

ALTER TABLE player_answers
	ADD COLUMN IF NOT EXISTS team_id UUID REFERENCES teams(id) ON DELETE SET NULL,
	ALTER COLUMN session_player_id DROP NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_player_answers_team_question
	ON player_answers(session_id, team_id, session_question_id)
	WHERE session_player_id IS NULL AND team_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_rooms_status_created
	ON rooms(status, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_room_members_room
	ON room_members(room_id, joined_at);

CREATE INDEX IF NOT EXISTS idx_teams_room
	ON teams(room_id, order_index);

CREATE INDEX IF NOT EXISTS idx_game_sessions_room_created
	ON game_sessions(room_id, created_at DESC)
	WHERE room_id IS NOT NULL;
