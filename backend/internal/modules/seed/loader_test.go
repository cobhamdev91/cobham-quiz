package seed_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/seed"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

func TestSeedRun_Idempotent(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping seed DB test")
	}

	if err := database.RunMigrations(dsn, "up"); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	ctx := context.Background()
	pool, err := database.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, "TRUNCATE TABLE questions, quiz_topics, quizzes, quiz_categories, system_settings CASCADE"); err != nil {
		t.Fatalf("truncate seed tables: %v", err)
	}

	q := database.NewQueries(pool)

	r1, err := seed.Run(ctx, q)
	if err != nil {
		t.Fatalf("first seed.Run failed: %v", err)
	}
	r2, err := seed.Run(ctx, q)
	if err != nil {
		t.Fatalf("second seed.Run failed: %v", err)
	}

	for i, rep := range []seed.Report{r1, r2} {
		if rep.CategoriesCount != 7 {
			t.Fatalf("run %d expected 7 categories, got %d", i+1, rep.CategoriesCount)
		}
		if rep.TopicsCount != 5 {
			t.Fatalf("run %d expected 5 topics, got %d", i+1, rep.TopicsCount)
		}
		if rep.QuestionsCount != 120 {
			t.Fatalf("run %d expected 120 questions, got %d", i+1, rep.QuestionsCount)
		}
	}

	catCount, err := q.CountCategories(ctx)
	if err != nil {
		t.Fatalf("count categories: %v", err)
	}
	if catCount != 7 {
		t.Fatalf("expected 7 DB categories, got %d", catCount)
	}

	topicCount, err := q.CountTopicsByQuiz(ctx, r2.QuizID)
	if err != nil {
		t.Fatalf("count topics: %v", err)
	}
	if topicCount != 5 {
		t.Fatalf("expected 5 DB topics, got %d", topicCount)
	}

	questionCount, err := q.CountQuestionsByQuiz(ctx, r2.QuizID)
	if err != nil {
		t.Fatalf("count questions: %v", err)
	}
	if questionCount != 120 {
		t.Fatalf("expected 120 DB questions, got %d", questionCount)
	}

	var quizCount int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM quizzes WHERE slug = 'tttdqt-fts702047'").Scan(&quizCount); err != nil {
		t.Fatalf("count seeded quiz: %v", err)
	}
	if quizCount != 1 {
		t.Fatalf("expected 1 seeded FTS702047 quiz, got %d", quizCount)
	}

	setting, err := q.GetSystemSetting(ctx, contracts.SystemSettingAccessPolicyKey)
	if err != nil {
		t.Fatalf("get access_policy setting: %v", err)
	}
	var policy contracts.AccessPolicy
	if err := json.Unmarshal(setting.Value, &policy); err != nil {
		t.Fatalf("unmarshal access_policy: %v", err)
	}
	if policy.RegistrationMode != contracts.RegistrationOpen {
		t.Fatalf("expected registration_mode 'open', got %q", policy.RegistrationMode)
	}
	if policy.DefaultRegisteredRole != contracts.RolePlayer {
		t.Fatalf("expected default_registered_role 'player', got %q", policy.DefaultRegisteredRole)
	}
	if !policy.AllowGuestJoin || !policy.AllowAnonymousSolo {
		t.Fatalf("expected allow_guest_join and allow_anonymous_solo true, got %+v", policy)
	}
	if !policy.RoleCapabilities.Player.CanHostRoom || policy.RoleCapabilities.Player.CanCreateQuiz {
		t.Fatalf("unexpected player role_capabilities: %+v", policy.RoleCapabilities.Player)
	}
}
