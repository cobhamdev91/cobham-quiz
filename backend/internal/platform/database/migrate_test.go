package database_test

import (
	"context"
	"strings"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/testdb"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/migrations"
)

func TestMigrationsUpDownUp(t *testing.T) {
	pool, dsn := testdb.Setup(t, false)

	if err := database.RunMigrations(dsn, "up"); err != nil {
		t.Fatalf("first up migration: %v", err)
	}
	if err := database.RunMigrations(dsn, "down"); err != nil {
		t.Fatalf("down migration: %v", err)
	}
	if err := database.RunMigrations(dsn, "up"); err != nil {
		t.Fatalf("second up migration: %v", err)
	}

	ctx := context.Background()
	expectedTables := []string{
		"users",
		"refresh_tokens",
		"system_settings",
		"admin_audit_logs",
		"quiz_categories",
		"quizzes",
		"quiz_topics",
		"questions",
		"media_assets",
		"user_question_progress",
		"rooms",
		"room_members",
		"teams",
		"team_members",
		"game_sessions",
		"session_questions",
		"session_players",
		"player_answers",
		"score_events",
		"game_results",
	}

	for _, table := range expectedTables {
		var exists bool
		err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = 'public' AND table_name = $1
			)
		`, table).Scan(&exists)
		if err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}
		if !exists {
			t.Fatalf("expected table %q to exist after up->down->up migration", table)
		}
	}
}

func TestMigrationsIncludePhase3GameEngine(t *testing.T) {
	if apperr.ErrGameModeNotFound != "ERR_GAME_MODE_NOT_FOUND" ||
		apperr.ErrSessionCompleted != "ERR_SESSION_COMPLETED" ||
		apperr.ErrSessionPaused != "ERR_SESSION_PAUSED" ||
		apperr.ErrSessionNotPaused != "ERR_SESSION_NOT_PAUSED" ||
		apperr.ErrQuestionExpired != "ERR_QUESTION_EXPIRED" ||
		apperr.ErrNoMatchingQuestions != "ERR_NO_MATCHING_QUESTIONS" {
		t.Fatalf("unexpected Phase 3 error code constants")
	}

	upBytes, err := migrations.Files.ReadFile("000003_game_engine_sessions.up.sql")
	if err != nil {
		t.Fatalf("read 000003 up migration: %v", err)
	}
	downBytes, err := migrations.Files.ReadFile("000003_game_engine_sessions.down.sql")
	if err != nil {
		t.Fatalf("read 000003 down migration: %v", err)
	}

	upSQL := string(upBytes)
	for _, needle := range []string{
		"quiz_title",
		"version BIGINT",
		"player_token_hash",
		"score_breakdown",
		"skipped BOOLEAN",
		"timed_out BOOLEAN",
		"idx_game_sessions_host_created",
		"idx_user_question_progress_user_filter",
		"user_question_progress_status_check",
		"'unseen'",
	} {
		if !strings.Contains(upSQL, needle) {
			t.Fatalf("expected %q in 000003 up migration", needle)
		}
	}

	if !strings.Contains(string(downBytes), "DROP INDEX IF EXISTS idx_game_sessions_host_created") {
		t.Fatalf("expected index drop in 000003 down migration")
	}

	if apperr.ErrPlayerEliminated != "ERR_PLAYER_ELIMINATED" {
		t.Fatalf("unexpected ErrPlayerEliminated constant: %s", apperr.ErrPlayerEliminated)
	}
	up4Bytes, err := migrations.Files.ReadFile("000004_phase3_survival_freesheet.up.sql")
	if err != nil {
		t.Fatalf("read 000004 up migration: %v", err)
	}
	down4Bytes, err := migrations.Files.ReadFile("000004_phase3_survival_freesheet.down.sql")
	if err != nil {
		t.Fatalf("read 000004 down migration: %v", err)
	}
	if !strings.Contains(string(up4Bytes), "free_sheet_drafts JSONB") {
		t.Fatalf("expected free_sheet_drafts in 000004 up migration")
	}
	if !strings.Contains(string(down4Bytes), "DROP COLUMN IF EXISTS free_sheet_drafts") {
		t.Fatalf("expected DROP COLUMN free_sheet_drafts in 000004 down migration")
	}

	if apperr.ErrRoomNotFound != "ERR_ROOM_NOT_FOUND" ||
		apperr.ErrRoomLocked != "ERR_ROOM_LOCKED" ||
		apperr.ErrRoomFull != "ERR_ROOM_FULL" ||
		apperr.ErrRoomPasscodeInvalid != "ERR_ROOM_PASSCODE_INVALID" ||
		apperr.ErrLateJoinDisabled != "ERR_LATE_JOIN_DISABLED" ||
		apperr.ErrMemberKicked != "ERR_MEMBER_KICKED" {
		t.Fatalf("unexpected Phase 4 room error constants")
	}
	up5Bytes, err := migrations.Files.ReadFile("000005_phase4_multiplayer_rooms.up.sql")
	if err != nil {
		t.Fatalf("read 000005 up migration: %v", err)
	}
	down5Bytes, err := migrations.Files.ReadFile("000005_phase4_multiplayer_rooms.down.sql")
	if err != nil {
		t.Fatalf("read 000005 down migration: %v", err)
	}
	for _, needle := range []string{
		"active_session_id",
		"player_token_hash",
		"round_phase",
		"question_ended_at",
		"forfeited_by_member_id",
		"idx_player_answers_team_question",
		"room_member_id",
	} {
		if !strings.Contains(string(up5Bytes), needle) {
			t.Fatalf("expected %q in 000005 up migration", needle)
		}
	}
	if !strings.Contains(string(down5Bytes), "DROP INDEX IF EXISTS idx_player_answers_team_question") {
		t.Fatalf("expected unique partial index drop in 000005 down migration")
	}
}
