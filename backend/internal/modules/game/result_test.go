package game

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

func TestComputeResultClassicComplete(t *testing.T) {
	reg := NewDefaultModeRegistry()
	classic, _ := reg.Get(ModeClassic)
	rules := classic.Descriptor().DefaultRules

	t1 := uuid.New()
	t2 := uuid.New()
	q1, q2, q3, q4 := uuid.New(), uuid.New(), uuid.New(), uuid.New()

	questions := []SessionQuestionSnapshot{
		{ID: q1, TopicID: &t1, TopicTitle: "Tỷ giá", OrderIndex: 0, Settings: contracts.QuestionSettings{BasePoints: 100, Difficulty: "easy"}},
		{ID: q2, TopicID: &t1, TopicTitle: "Tỷ giá", OrderIndex: 1, Settings: contracts.QuestionSettings{BasePoints: 100, Difficulty: "medium"}},
		{ID: q3, TopicID: &t2, TopicTitle: "Thanh toán", OrderIndex: 2, Settings: contracts.QuestionSettings{BasePoints: 100, Difficulty: "hard"}},
		{ID: q4, TopicID: &t2, TopicTitle: "Thanh toán", OrderIndex: 3, Settings: contracts.QuestionSettings{BasePoints: 100, Difficulty: "easy"}},
	}

	answers := []PlayerAnswerRecord{
		{SessionQuestionID: q1, IsCorrect: true, CorrectnessRatio: 1.0, LatencyMs: 2000, PointsAwarded: 140},
		{SessionQuestionID: q2, IsCorrect: false, CorrectnessRatio: 0.5, LatencyMs: 4000, PointsAwarded: 80},
		{SessionQuestionID: q3, IsCorrect: false, CorrectnessRatio: 0.0, LatencyMs: 0, PointsAwarded: 0, Skipped: true},
		{SessionQuestionID: q4, IsCorrect: false, CorrectnessRatio: 0.0, LatencyMs: 0, PointsAwarded: 0, TimedOut: true},
	}

	started := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ended := started.Add(42 * time.Second)
	player := SessionPlayerRecord{Score: 220, BestStreak: 1}

	summary, topics := ComputeResult(ModeClassic, classic, rules, started, ended, questions, answers, player)

	if summary.TotalQuestions != 4 || summary.AnsweredCount != 2 || summary.CorrectCount != 1 || summary.PartialCount != 1 || summary.IncorrectCount != 0 || summary.SkippedCount != 1 || summary.TimedOutCount != 1 || summary.UnansweredCount != 0 {
		t.Fatalf("unexpected classic counts: %+v", summary)
	}
	// (1.0 + 0.5) / 4 = 37.5% => Rank D
	if summary.AccuracyPercent != 37.5 || summary.Rank != "D" {
		t.Fatalf("AccuracyPercent=%v Rank=%s, want 37.5 / D", summary.AccuracyPercent, summary.Rank)
	}
	if summary.AvgLatencyMs != 3000 || summary.DurationSec != 42 || summary.Score != 220 {
		t.Fatalf("unexpected timing/score summary: %+v", summary)
	}
	// q1: 100 + 50 + 0 = 150
	// q2: 125 + 50 + 10 = 185
	// q3: 150 + 50 + 20 = 220
	// q4: 100 + 50 + 30 = 180 => sum = 735
	if summary.MaxPossibleScore != 735 {
		t.Fatalf("MaxPossibleScore = %d, want 735", summary.MaxPossibleScore)
	}

	if len(topics) != 2 {
		t.Fatalf("expected 2 topic breakdowns, got %d", len(topics))
	}
	if topics[0].TopicTitle != "Tỷ giá" || topics[0].AccuracyPercent != 75.0 || topics[0].PointsEarned != 220 || topics[0].AvgLatencyMs != 3000 {
		t.Fatalf("unexpected topic 0 breakdown: %+v", topics[0])
	}
	if topics[1].TopicTitle != "Thanh toán" || topics[1].AccuracyPercent != 0.0 || topics[1].AnsweredCount != 0 {
		t.Fatalf("unexpected topic 1 breakdown: %+v", topics[1])
	}
}

func TestComputeResultTimeAttackPartialRun(t *testing.T) {
	reg := NewDefaultModeRegistry()
	ta, _ := reg.Get(ModeTimeAttack)
	rules := ta.Descriptor().DefaultRules

	questions := make([]SessionQuestionSnapshot, 120)
	answers := make([]PlayerAnswerRecord, 4)
	for i := range questions {
		questions[i] = SessionQuestionSnapshot{
			ID:         uuid.New(),
			OrderIndex: i,
			Settings:   contracts.QuestionSettings{BasePoints: 100, Difficulty: "easy"},
		}
		if i < 4 {
			answers[i] = PlayerAnswerRecord{
				SessionQuestionID: questions[i].ID,
				IsCorrect:         true,
				CorrectnessRatio:  1.0,
				LatencyMs:         3000,
				PointsAwarded:     140,
			}
		}
	}

	started := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ended := started.Add(180 * time.Second)
	player := SessionPlayerRecord{Score: 560, BestStreak: 4}

	summary, _ := ComputeResult(ModeTimeAttack, ta, rules, started, ended, questions, answers, player)
	if summary.AccuracyPercent != 100.0 || summary.Rank != "S" || summary.UnansweredCount != 116 {
		t.Fatalf("unexpected time_attack summary: %+v", summary)
	}
	// MaxPossibleScore over 4 attempted questions: (100+50+0) + (100+50+10) + (100+50+20) + (100+50+30) = 660
	if summary.MaxPossibleScore != 660 {
		t.Fatalf("time_attack MaxPossibleScore = %d, want 660", summary.MaxPossibleScore)
	}
}

func TestComputeResultEmptyOrSkipped(t *testing.T) {
	reg := NewDefaultModeRegistry()
	practice, _ := reg.Get(ModePractice)
	rules := practice.Descriptor().DefaultRules

	questions := []SessionQuestionSnapshot{
		{ID: uuid.New(), OrderIndex: 0, Settings: contracts.QuestionSettings{BasePoints: 100}},
	}
	answers := []PlayerAnswerRecord{
		{SessionQuestionID: questions[0].ID, Skipped: true},
	}

	started := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ended := started.Add(5 * time.Second)
	summary, topics := ComputeResult(ModePractice, practice, rules, started, ended, questions, answers, SessionPlayerRecord{})

	if summary.AccuracyPercent != 0 || summary.Rank != "D" || summary.SkippedCount != 1 || summary.AnsweredCount != 0 {
		t.Fatalf("unexpected skipped summary: %+v", summary)
	}
	if len(topics) != 1 || topics[0].AccuracyPercent != 0 {
		t.Fatalf("unexpected topic summary: %+v", topics)
	}

	// Rank threshold verification
	if rankFromAccuracy(90.0, 1) != "S" || rankFromAccuracy(75.0, 1) != "A" || rankFromAccuracy(60.0, 1) != "B" || rankFromAccuracy(40.0, 1) != "C" || rankFromAccuracy(39.9, 1) != "D" || rankFromAccuracy(100, 0) != "D" {
		t.Fatalf("unexpected rank thresholds")
	}

	// Survival eliminated flag propagates from player status
	surv, _ := reg.Get(ModeSurvival)
	survSum, _ := ComputeResult(ModeSurvival, surv, surv.Descriptor().DefaultRules, started, ended, questions, answers, SessionPlayerRecord{Status: "eliminated", RemainingLives: 0})
	if !survSum.Eliminated {
		t.Fatalf("expected Eliminated=true when player status is eliminated")
	}
}

