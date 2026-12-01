package game

import (
	"math"
	"strings"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

const defaultBasePoints = 100

// ScoreInput carries immutable per-turn telemetry supplied to ScoringPipeline.
type ScoreInput struct {
	Settings      contracts.QuestionSettings
	Evaluation    contracts.EvaluationResult
	Rules         SessionRules
	SpeedWindowMs int64
	LatencyMs     int64
	CurrentScore  int
	CurrentStreak int
	IsSkip        bool
	IsTimeout     bool
}

// ScoringOutcome aggregates final points change, next streak counter, and itemized component ledger.
type ScoringOutcome struct {
	TotalDelta int
	NewStreak  int
	Breakdown  []ScoreDelta
}

// ScoringContext accumulates intermediate values sequentially across pluggable ScoringStrategy steps.
type ScoringContext struct {
	Input        ScoreInput
	BaseDelta    int
	RunningTotal int
	NewStreak    int
}

// ScoringStrategy computes one bounded scoring component delta for a turn.
type ScoringStrategy interface {
	// Name returns the stable ScoringComponent constant identifier.
	Name() string
	// Compute returns this strategy's additive point delta (positive or negative) based on ctx.
	Compute(ctx *ScoringContext) int
}

// ScoringPipeline executes an ordered slice of ScoringStrategy steps deterministically.
type ScoringPipeline struct {
	strategies []ScoringStrategy
}

// NewScoringPipeline creates a ScoringPipeline executing strategies in order.
func NewScoringPipeline(strategies ...ScoringStrategy) *ScoringPipeline {
	list := make([]ScoringStrategy, 0, len(strategies))
	for _, s := range strategies {
		if s != nil {
			list = append(list, s)
		}
	}
	return &ScoringPipeline{strategies: list}
}

// NewDefaultScoringPipeline constructs the standard ordered scoring pipeline (base -> difficulty -> speed -> streak -> penalty).
func NewDefaultScoringPipeline() *ScoringPipeline {
	return NewScoringPipeline(
		basePointsStrategy{},
		difficultyMultiplierStrategy{},
		speedBonusStrategy{},
		streakBonusStrategy{},
		negativePenaltyStrategy{},
	)
}

// Evaluate computes streak transitions and additive score deltas across all registered strategies.
func (p *ScoringPipeline) Evaluate(in ScoreInput) ScoringOutcome {
	if in.IsSkip || in.IsTimeout {
		return ScoringOutcome{
			TotalDelta: 0,
			NewStreak:  0,
			Breakdown:  nil,
		}
	}

	nextStreak := computeNextStreak(in.CurrentStreak, in.Evaluation)
	ctx := &ScoringContext{
		Input:     in,
		NewStreak: nextStreak,
	}

	breakdown := make([]ScoreDelta, 0, len(p.strategies))
	for _, strat := range p.strategies {
		delta := strat.Compute(ctx)
		if strat.Name() == ScoringComponentBase {
			ctx.BaseDelta = delta
		}
		if delta == 0 {
			continue
		}
		ctx.RunningTotal += delta
		breakdown = append(breakdown, ScoreDelta{
			Component: strat.Name(),
			Delta:     delta,
		})
	}

	return ScoringOutcome{
		TotalDelta: ctx.RunningTotal,
		NewStreak:  nextStreak,
		Breakdown:  breakdown,
	}
}

func computeNextStreak(current int, eval contracts.EvaluationResult) int {
	if eval.IsCorrect {
		return current + 1
	}
	if eval.CorrectnessRatio > 0 {
		return current
	}
	return 0
}

func resolveEffectiveBasePoints(settings contracts.QuestionSettings) int {
	if settings.BasePoints > 0 {
		return settings.BasePoints
	}
	return defaultBasePoints
}

func difficultyFactor(difficulty string) float64 {
	switch strings.ToLower(strings.TrimSpace(difficulty)) {
	case "medium":
		return 1.25
	case "hard":
		return 1.5
	default:
		return 1.0
	}
}

type basePointsStrategy struct{}

func (basePointsStrategy) Name() string { return ScoringComponentBase }

func (basePointsStrategy) Compute(ctx *ScoringContext) int {
	ratio := ctx.Input.Evaluation.CorrectnessRatio
	if ratio <= 0 {
		return 0
	}
	if ratio > 1 {
		ratio = 1
	}
	base := resolveEffectiveBasePoints(ctx.Input.Settings)
	return int(math.Round(float64(base) * ratio))
}

type difficultyMultiplierStrategy struct{}

func (difficultyMultiplierStrategy) Name() string { return ScoringComponentDifficulty }

func (difficultyMultiplierStrategy) Compute(ctx *ScoringContext) int {
	if !ctx.Input.Rules.DifficultyMultiplier || ctx.BaseDelta <= 0 {
		return 0
	}
	factor := difficultyFactor(ctx.Input.Settings.Difficulty)
	if factor <= 1.0 {
		return 0
	}
	return int(math.Round(float64(ctx.BaseDelta) * (factor - 1.0)))
}

type speedBonusStrategy struct{}

func (speedBonusStrategy) Name() string { return ScoringComponentSpeed }

func (speedBonusStrategy) Compute(ctx *ScoringContext) int {
	rules := ctx.Input.Rules
	ratio := ctx.Input.Evaluation.CorrectnessRatio
	if !rules.SpeedBonusEnabled || rules.SpeedBonusMax <= 0 || ratio <= 0 || ctx.Input.SpeedWindowMs <= 0 {
		return 0
	}
	if ratio > 1 {
		ratio = 1
	}
	elapsed := ctx.Input.LatencyMs
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed >= ctx.Input.SpeedWindowMs {
		return 0
	}
	remainingFraction := float64(ctx.Input.SpeedWindowMs-elapsed) / float64(ctx.Input.SpeedWindowMs)
	return int(math.Round(float64(rules.SpeedBonusMax) * remainingFraction * ratio))
}

type streakBonusStrategy struct{}

func (streakBonusStrategy) Name() string { return ScoringComponentStreak }

func (streakBonusStrategy) Compute(ctx *ScoringContext) int {
	rules := ctx.Input.Rules
	if !rules.StreakBonusEnabled || rules.StreakStepBonus <= 0 || !ctx.Input.Evaluation.IsCorrect || ctx.NewStreak < 2 {
		return 0
	}
	capSteps := rules.StreakMaxCap
	if capSteps < 1 {
		capSteps = 1
	}
	steps := ctx.NewStreak - 1
	if steps > capSteps {
		steps = capSteps
	}
	return steps * rules.StreakStepBonus
}

type negativePenaltyStrategy struct{}

func (negativePenaltyStrategy) Name() string { return ScoringComponentPenalty }

func (negativePenaltyStrategy) Compute(ctx *ScoringContext) int {
	rules := ctx.Input.Rules
	if rules.NegativePenalty <= 0 || ctx.Input.Evaluation.CorrectnessRatio > 0 {
		return 0
	}
	projected := ctx.Input.CurrentScore + ctx.RunningTotal - rules.NegativePenalty
	if projected >= rules.MinScore {
		return -rules.NegativePenalty
	}
	allowedDrop := (ctx.Input.CurrentScore + ctx.RunningTotal) - rules.MinScore
	if allowedDrop <= 0 {
		return 0
	}
	return -allowedDrop
}

