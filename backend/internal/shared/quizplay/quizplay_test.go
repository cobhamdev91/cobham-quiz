package quizplay_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/quizplay"
)

func TestFilterAndShuffleQuestions_Deterministic(t *testing.T) {
	t1 := uuid.New()
	t2 := uuid.New()
	q1, q2, q3 := uuid.New(), uuid.New(), uuid.New()

	questions := []contracts.QuizQuestionSource{
		{ID: q1, TopicID: &t1, TopicTitle: "Net"},
		{ID: q2, TopicID: &t2, TopicTitle: "Algo"},
		{ID: q3, TopicID: &t1, TopicTitle: "Net"},
	}
	progress := map[uuid.UUID]contracts.QuestionProgressEntry{
		q1: {Status: contracts.ProgressStatusWrong, IsFlagged: false},
		q2: {Status: contracts.ProgressStatusMastered, IsFlagged: true},
	}

	filtered := quizplay.FilterQuestions(questions, progress, contracts.SessionRules{
		TopicIDs:     []string{t1.String()},
		ReviewFilter: contracts.ReviewWrongOrFlagged,
	})
	if len(filtered) != 1 || filtered[0].ID != q1 {
		t.Fatalf("expected only q1 after topic+wrong_or_flagged filter, got %+v", filtered)
	}

	copyA := append([]contracts.QuizQuestionSource(nil), questions...)
	copyB := append([]contracts.QuizQuestionSource(nil), questions...)
	quizplay.ShuffleQuestions(copyA, 424242)
	quizplay.ShuffleQuestions(copyB, 424242)
	for i := range copyA {
		if copyA[i].ID != copyB[i].ID {
			t.Fatalf("expected deterministic shuffle for identical seed")
		}
	}
}

func TestComputeClampedLatencyMs_AndClampInt(t *testing.T) {
	start := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	if got := quizplay.ComputeClampedLatencyMs(nil, start, 5000); got != 0 {
		t.Fatalf("expected 0 when startedAt is nil, got %d", got)
	}
	if got := quizplay.ComputeClampedLatencyMs(&start, start.Add(-time.Second), 5000); got != 0 {
		t.Fatalf("expected 0 when now <= startedAt, got %d", got)
	}
	if got := quizplay.ComputeClampedLatencyMs(&start, start.Add(8*time.Second), 5000); got != 5000 {
		t.Fatalf("expected clamped 5000ms, got %d", got)
	}
	if quizplay.ClampInt(-5, 1, 10) != 1 || quizplay.ClampInt(99, 1, 10) != 10 {
		t.Fatalf("ClampInt bounds broken")
	}
}

func TestRankFromAccuracy_AndScoringAndResultScope(t *testing.T) {
	if quizplay.RankFromAccuracy(95, 0) != "D" || quizplay.RankFromAccuracy(90, 1) != "S" || quizplay.RankFromAccuracy(45, 1) != "C" {
		t.Fatalf("unexpected rank mapping")
	}

	engine := question.NewDefaultRegistry()
	sessionID := uuid.New()
	qID := uuid.New()
	snaps, err := quizplay.BuildQuestionSnapshots(engine, sessionID, []contracts.QuizQuestionSource{
		{
			ID:           qID,
			TopicTitle:   "Core",
			Type:         contracts.QuestionTypeTrueFalse,
			Content:      json.RawMessage(`{"text":"1+1=2"}`),
			AnswerSchema: json.RawMessage(`{"correctValue":true}`),
			Settings:     question.DefaultSettings(),
		},
	}, 99, true)
	if err != nil || len(snaps) != 1 {
		t.Fatalf("BuildQuestionSnapshots failed: %v", err)
	}

	pipeline := quizplay.NewDefaultScoringPipeline()
	out := pipeline.Evaluate(quizplay.ScoreInput{
		Settings:      snaps[0].Settings,
		Evaluation:    contracts.EvaluationResult{IsCorrect: true, CorrectnessRatio: 1.0},
		Rules:         contracts.SessionRules{DifficultyMultiplier: true, SpeedBonusEnabled: true, SpeedBonusMax: 50, StreakBonusEnabled: true, StreakStepBonus: 10, StreakMaxCap: 5},
		SpeedWindowMs: 10000,
		LatencyMs:     0,
		CurrentStreak: 1,
	})
	if out.NewStreak != 2 || out.TotalDelta <= 100 {
		t.Fatalf("expected positive scored delta and streak=2, got %+v", out)
	}
}
