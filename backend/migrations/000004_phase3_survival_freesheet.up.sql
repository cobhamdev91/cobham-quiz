ALTER TABLE game_sessions
    ADD COLUMN IF NOT EXISTS free_sheet_drafts JSONB NOT NULL DEFAULT '{}'::jsonb;
