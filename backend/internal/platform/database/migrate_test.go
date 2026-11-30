package database_test

import (
	"context"
	"os"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database"
)

func TestMigrationsUpDownUp(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database migration roundtrip test")
	}

	if err := database.RunMigrations(dsn, "down"); err != nil {
		t.Fatalf("initial clean down migration: %v", err)
	}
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
	pool, err := database.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pool: %v", err)
	}
	defer pool.Close()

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

