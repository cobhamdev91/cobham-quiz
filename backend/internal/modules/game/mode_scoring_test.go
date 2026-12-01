package game

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

func TestModeRegistryNormalizeRules(t *testing.T) {
	reg := NewDefaultModeRegistry()

	if _, ok := reg.Get("unknown_mode"); ok {
		t.Fatalf("expected unknown_mode lookup to fail")
	}

	modes := reg.List()
	if len(modes) != 4 {
		t.Fatalf("expected 4 registered modes, got %d", len(modes))
	}

	regUser := &contracts.Principal{UserID: uuid.New(), Role: contracts.RolePlayer}
	guestUser := &contracts.Principal{UserID: uuid.New(), Role: contracts.RoleGuest, IsGuest: true}

	// Numeric bounds clamping & preserving mode defaults when omitted
	ta, ok := reg.Get(ModeTimeAttack)
	if !ok {
		t.Fatalf("expected time_attack mode")
	}
	rules, err := ta.NormalizeRules(json.RawMessage(`{"globalTimeLimitSec": 5, "speedBonusMax": 9999, "negativePenalty": 9999, "questionLimit": 999}`), regUser)
	if err != nil {
		t.Fatalf("normalize time_attack clamped rules: %v", err)
	}
	if rules.GlobalTimeLimitSec != 30 {
		t.Fatalf("expected globalTimeLimitSec clamped to 30, got %d", rules.GlobalTimeLimitSec)
	}
	if rules.SpeedBonusMax != 500 || rules.NegativePenalty != 500 || rules.QuestionLimit != 200 {
		t.Fatalf("expected clamps 500/500/200, got %+v", rules)
	}
	if !rules.StreakBonusEnabled || rules.ImmediateFeedback {
		t.Fatalf("expected time_attack defaults preserved (streak=true, immediate=false), got %+v", rules)
	}

	rulesMax, err := ta.NormalizeRules(json.RawMessage(`{"globalTimeLimitSec": 9999}`), regUser)
	if err != nil {
		t.Fatalf("normalize upper bound: %v", err)
	}
	if rulesMax.GlobalTimeLimitSec != 1800 {
		t.Fatalf("expected globalTimeLimitSec clamped to 1800, got %d", rulesMax.GlobalTimeLimitSec)
	}

	// Classic rejects non-"all" reviewFilter
	classic, _ := reg.Get(ModeClassic)
	if _, err := classic.NormalizeRules(json.RawMessage(`{"reviewFilter":"wrong"}`), regUser); err == nil {
		t.Fatalf("expected classic to reject wrong reviewFilter")
	} else if appErr := apperr.FromError(err); appErr.Code != apperr.ErrValidation {
		t.Fatalf("expected ERR_VALIDATION, got %s", appErr.Code)
	}

	// Practice reviewFilter auth gates
	practice, _ := reg.Get(ModePractice)
	if _, err := practice.NormalizeRules(json.RawMessage(`{"reviewFilter":"wrong_or_flagged"}`), nil); err == nil {
		t.Fatalf("expected anonymous caller to be rejected on practice wrong_or_flagged")
	} else if appErr := apperr.FromError(err); appErr.Code != apperr.ErrUnauthorized {
		t.Fatalf("expected ERR_UNAUTHORIZED for nil caller, got %s", appErr.Code)
	}

	if _, err := practice.NormalizeRules(json.RawMessage(`{"reviewFilter":"flagged"}`), guestUser); err == nil {
		t.Fatalf("expected guest caller to be rejected on practice flagged")
	} else if appErr := apperr.FromError(err); appErr.Code != apperr.ErrForbidden {
		t.Fatalf("expected ERR_FORBIDDEN for guest caller, got %s", appErr.Code)
	}

	prules, err := practice.NormalizeRules(json.RawMessage(`{"reviewFilter":"wrong_or_flagged"}`), regUser)
	if err != nil {
		t.Fatalf("expected registered caller to allow wrong_or_flagged: %v", err)
	}
	if prules.ReviewFilter != ReviewWrongOrFlagged || !prules.ImmediateFeedback {
		t.Fatalf("unexpected practice rules: %+v", prules)
	}

	// SupportsScoring capabilities check
	if practice.Descriptor().Capabilities.SupportsScoring {
		t.Fatalf("expected practice mode SupportsScoring=false")
	}
	if !classic.Descriptor().Capabilities.SupportsScoring || !ta.Descriptor().Capabilities.SupportsScoring {
		t.Fatalf("expected classic and time_attack SupportsScoring=true")
	}

	// Survival mode & rule invariants
	surv, ok := reg.Get(ModeSurvival)
	if !ok {
		t.Fatalf("expected survival mode registered")
	}
	if !surv.Descriptor().Capabilities.SupportsSurvival || !surv.Descriptor().Capabilities.SupportsScoring {
		t.Fatalf("expected survival mode capabilities enabled")
	}
	if surv.Descriptor().Capabilities.SupportsFreeSheet {
		t.Fatalf("expected survival mode SupportsFreeSheet=false")
	}
	srules, err := surv.NormalizeRules(json.RawMessage(`{"maxLives": 99}`), regUser)
	if err != nil {
		t.Fatalf("normalize survival: %v", err)
	}
	if srules.MaxLives != 10 || srules.NavigationMode != NavSequential || srules.AllowSkip {
		t.Fatalf("unexpected survival clamped rules: %+v", srules)
	}

	// Free-sheet invariants across classic, practice, time_attack
	if _, err := classic.NormalizeRules(json.RawMessage(`{"navigationMode":"free_sheet","allowAnswerChange":true,"revealTiming":"immediate"}`), regUser); err == nil {
		t.Fatalf("expected free_sheet + allowAnswerChange + immediate reveal to be rejected")
	}
	if _, err := classic.NormalizeRules(json.RawMessage(`{"navigationMode":"free_sheet","maxLives":2}`), regUser); err == nil {
		t.Fatalf("expected free_sheet + maxLives > 0 to be rejected")
	}
	if _, err := classic.NormalizeRules(json.RawMessage(`{"navigationMode":"free_sheet","questionTimeLimitSec":30}`), regUser); err == nil {
		t.Fatalf("expected free_sheet + questionTimeLimitSec > 0 to be rejected")
	}

	examRules, err := ta.NormalizeRules(json.RawMessage(`{"navigationMode":"free_sheet","allowAnswerChange":true,"revealTiming":"on_game_end","globalTimeLimitSec":900}`), regUser)
	if err != nil {
		t.Fatalf("expected valid time_attack free_sheet exam rules: %v", err)
	}
	if examRules.NavigationMode != NavFreeSheet || !examRules.AllowAnswerChange || examRules.ImmediateFeedback || examRules.RevealTiming != RevealOnGameEnd {
		t.Fatalf("unexpected examRules: %+v", examRules)
	}

	// Legacy immediateFeedback:false without explicit revealTiming derives on_game_end cleanly
	legacyClassic, err := classic.NormalizeRules(json.RawMessage(`{"immediateFeedback":false}`), regUser)
	if err != nil {
		t.Fatalf("legacy immediateFeedback=false: %v", err)
	}
	if legacyClassic.ImmediateFeedback || legacyClassic.RevealTiming != RevealOnGameEnd {
		t.Fatalf("expected legacy immediateFeedback=false -> RevealOnGameEnd, got %+v", legacyClassic)
	}
}

func TestModeRegistryTimings(t *testing.T) {
	reg := NewDefaultModeRegistry()
	qSettings := contracts.QuestionSettings{TimeLimit: 30, BasePoints: 100}
	zeroSettings := contracts.QuestionSettings{TimeLimit: 0, BasePoints: 100}

	classic, _ := reg.Get(ModeClassic)
	cr := classic.Descriptor().DefaultRules
	if d := classic.QuestionDuration(cr, qSettings); d != 30*time.Second {
		t.Fatalf("classic QuestionDuration = %v, want 30s", d)
	}
	if w := classic.SpeedWindow(cr, zeroSettings); w != 20*time.Second {
		t.Fatalf("classic SpeedWindow fallback = %v, want 20s", w)
	}
	if classic.SessionDuration(cr) != 0 || !classic.RequiresTotalDenominator() {
		t.Fatalf("unexpected classic session duration or denominator flag")
	}

	practice, _ := reg.Get(ModePractice)
	pr := practice.Descriptor().DefaultRules
	if practice.QuestionDuration(pr, qSettings) != 0 || practice.SpeedWindow(pr, qSettings) != 0 || practice.RequiresTotalDenominator() {
		t.Fatalf("expected practice timers and total denominator to be zero/false")
	}

	ta, _ := reg.Get(ModeTimeAttack)
	tr := ta.Descriptor().DefaultRules
	if ta.QuestionDuration(tr, qSettings) != 0 {
		t.Fatalf("expected time_attack QuestionDuration = 0")
	}
	if sw := ta.SpeedWindow(tr, zeroSettings); sw != 20*time.Second {
		t.Fatalf("expected time_attack soft SpeedWindow fallback 20s, got %v", sw)
	}
	if ta.SessionDuration(tr) != 180*time.Second || ta.RequiresTotalDenominator() {
		t.Fatalf("expected time_attack SessionDuration 180s and attempted denominator")
	}
}

func TestScoringPipelineComponents(t *testing.T) {
	pipeline := NewDefaultScoringPipeline()
	rules := SessionRules{
		SpeedBonusEnabled:    true,
		SpeedBonusMax:        50,
		StreakBonusEnabled:   true,
		StreakStepBonus:      10,
		StreakMaxCap:         5,
		DifficultyMultiplier: true,
		NegativePenalty:      25,
		MinScore:             0,
	}

	// Full correct on medium question in 5s out of 20s with streak=2 -> newStreak=3
	res := pipeline.Evaluate(ScoreInput{
		Settings: contracts.QuestionSettings{
			BasePoints: 100,
			Difficulty: "medium",
		},
		Evaluation: contracts.EvaluationResult{
			IsCorrect:        true,
			CorrectnessRatio: 1.0,
		},
		Rules:         rules,
		SpeedWindowMs: 20_000,
		LatencyMs:     5_000,
		CurrentScore:  200,
		CurrentStreak: 2,
	})

	// base=100, diff=+25, speed=round(50*0.75)=38, streak=min(3-1,5)*10=20 => total=183
	if res.NewStreak != 3 {
		t.Fatalf("NewStreak = %d, want 3", res.NewStreak)
	}
	if res.TotalDelta != 183 {
		t.Fatalf("TotalDelta = %d, want 183 (breakdown=%+v)", res.TotalDelta, res.Breakdown)
	}

	// Partial credit (0.5): keeps streak unchanged (stays 2), awards half base + half speed
	partial := pipeline.Evaluate(ScoreInput{
		Settings: contracts.QuestionSettings{
			BasePoints: 100,
			Difficulty: "easy",
		},
		Evaluation: contracts.EvaluationResult{
			IsCorrect:        false,
			CorrectnessRatio: 0.5,
		},
		Rules:         rules,
		SpeedWindowMs: 20_000,
		LatencyMs:     10_000,
		CurrentScore:  200,
		CurrentStreak: 2,
	})
	if partial.NewStreak != 2 {
		t.Fatalf("partial NewStreak = %d, want preserved 2", partial.NewStreak)
	}
	// base=50, diff=0, speed=round(50 * 0.5 * 0.5)=13 => 63
	if partial.TotalDelta != 63 {
		t.Fatalf("partial TotalDelta = %d, want 63 (breakdown=%+v)", partial.TotalDelta, partial.Breakdown)
	}

	// Wrong answer near score floor: 10 - 25 clamped to 0 (-10 delta)
	wrong := pipeline.Evaluate(ScoreInput{
		Settings: contracts.QuestionSettings{BasePoints: 100},
		Evaluation: contracts.EvaluationResult{
			IsCorrect:        false,
			CorrectnessRatio: 0,
		},
		Rules:         rules,
		CurrentScore:  10,
		CurrentStreak: 4,
	})
	if wrong.NewStreak != 0 || wrong.TotalDelta != -10 {
		t.Fatalf("wrong = %+v, want NewStreak=0 TotalDelta=-10", wrong)
	}

	// Skip or Timeout unconditionally yield 0 points and reset streak to 0 (no penalty)
	skipped := pipeline.Evaluate(ScoreInput{
		Settings:      contracts.QuestionSettings{BasePoints: 100},
		Rules:         rules,
		CurrentScore:  100,
		CurrentStreak: 4,
		IsSkip:        true,
	})
	if skipped.NewStreak != 0 || skipped.TotalDelta != 0 || len(skipped.Breakdown) != 0 {
		t.Fatalf("skip = %+v, want zeroed delta/streak", skipped)
	}
}

func BenchmarkScoringPipeline(b *testing.B) {
	pipeline := NewDefaultScoringPipeline()
	in := ScoreInput{
		Settings: contracts.QuestionSettings{BasePoints: 100, Difficulty: "medium"},
		Evaluation: contracts.EvaluationResult{
			IsCorrect:        true,
			CorrectnessRatio: 1.0,
		},
		Rules: SessionRules{
			SpeedBonusEnabled:    true,
			SpeedBonusMax:        50,
			StreakBonusEnabled:   true,
			StreakStepBonus:      10,
			StreakMaxCap:         5,
			DifficultyMultiplier: true,
			NegativePenalty:      25,
		},
		SpeedWindowMs: 20_000,
		LatencyMs:     4_000,
		CurrentScore:  500,
		CurrentStreak: 3,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = pipeline.Evaluate(in)
	}
}

