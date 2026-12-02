// Package quizplay provides stateless, domain-neutral quiz preparation, filtering, shuffling, scoring, and analytics helpers.
package quizplay

import (
	"crypto/rand"
	"math"
	"math/big"
	mrand "math/rand/v2"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

const defaultBasePoints = 100

// EnsureQuizPlayable enforces playability and ownership rules before initializing a solo run or multiplayer room.
func EnsureQuizPlayable(src contracts.QuizSource, caller *contracts.Principal, regUserID *uuid.UUID) error {
	if src.Status == "archived" {
		return apperr.Forbidden(apperr.ErrForbidden, map[string]any{"reason": "quiz_archived"})
	}
	isOwnerOrAdmin := false
	if caller != nil && caller.Role == contracts.RoleAdmin {
		isOwnerOrAdmin = true
	} else if regUserID != nil && src.OwnerID != nil && *src.OwnerID == *regUserID {
		isOwnerOrAdmin = true
	}
	if isOwnerOrAdmin {
		return nil
	}
	if src.Status != "published" || (src.Visibility != "public" && src.Visibility != "unlisted") {
		return apperr.Forbidden(apperr.ErrForbidden, map[string]any{"reason": "quiz_not_playable"})
	}
	return nil
}

// FilterQuestions applies topic and practice review-status filters to candidate quiz questions.
func FilterQuestions(questions []contracts.QuizQuestionSource, progress map[uuid.UUID]contracts.QuestionProgressEntry, rules contracts.SessionRules) []contracts.QuizQuestionSource {
	topicSet := make(map[string]struct{}, len(rules.TopicIDs))
	for _, tid := range rules.TopicIDs {
		topicSet[tid] = struct{}{}
	}
	out := make([]contracts.QuizQuestionSource, 0, len(questions))
	for _, q := range questions {
		if len(topicSet) > 0 {
			if q.TopicID == nil {
				continue
			}
			if _, ok := topicSet[q.TopicID.String()]; !ok {
				continue
			}
		}
		if rules.ReviewFilter != "" && rules.ReviewFilter != contracts.ReviewAll {
			entry, has := progress[q.ID]
			switch rules.ReviewFilter {
			case contracts.ReviewWrong:
				if !has || entry.Status != contracts.ProgressStatusWrong {
					continue
				}
			case contracts.ReviewFlagged:
				if !has || !entry.IsFlagged {
					continue
				}
			case contracts.ReviewWrongOrFlagged:
				if !has || (entry.Status != contracts.ProgressStatusWrong && !entry.IsFlagged) {
					continue
				}
			}
		}
		out = append(out, q)
	}
	return out
}

// ShuffleQuestions deterministically shuffles candidate quiz questions in place using seed.
func ShuffleQuestions(items []contracts.QuizQuestionSource, seed int64) {
	rng := mrand.New(mrand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15))
	rng.Shuffle(len(items), func(i, j int) {
		items[i], items[j] = items[j], items[i]
	})
}

// BuildQuestionSnapshots transforms authored source questions into secret-stripped immutable session snapshots.
func BuildQuestionSnapshots(
	engine contracts.QuestionEngine,
	sessionID uuid.UUID,
	candidates []contracts.QuizQuestionSource,
	seed int64,
	shuffleOptions bool,
) ([]contracts.SessionQuestionSnapshot, error) {
	snapshots := make([]contracts.SessionQuestionSnapshot, 0, len(candidates))
	for idx, q := range candidates {
		pubContent, err := engine.BuildPublicPayload(q.Type, q.Content, seed+int64(idx+1), shuffleOptions)
		if err != nil {
			return nil, err
		}
		sourceID := q.ID
		snapshots = append(snapshots, contracts.SessionQuestionSnapshot{
			ID:               uuid.New(),
			SessionID:        sessionID,
			SourceQuestionID: &sourceID,
			TopicID:          q.TopicID,
			TopicTitle:       q.TopicTitle,
			OrderIndex:       idx,
			Type:             q.Type,
			PublicContent:    pubContent,
			AnswerSchema:     q.AnswerSchema,
			Settings:         q.Settings,
			Explanation:      q.Explanation,
		})
	}
	return snapshots, nil
}

// BuildPublicQuestionDTO projects a session question snapshot into a learner-safe DTO.
func BuildPublicQuestionDTO(q contracts.SessionQuestionSnapshot, userFlags map[uuid.UUID]bool) contracts.PublicQuestionDTO {
	isFlagged := false
	if q.SourceQuestionID != nil && userFlags != nil {
		isFlagged = userFlags[*q.SourceQuestionID]
	}
	return contracts.PublicQuestionDTO{
		ID:               q.ID,
		SourceQuestionID: q.SourceQuestionID,
		TopicID:          q.TopicID,
		TopicTitle:       q.TopicTitle,
		OrderIndex:       q.OrderIndex,
		Type:             q.Type,
		Content:          q.PublicContent,
		Settings:         q.Settings,
		IsFlagged:        isFlagged,
	}
}

// CryptoSeed generates a cryptographically positive int64 shuffle seed.
func CryptoSeed() int64 {
	n, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return time.Now().UnixNano()
	}
	return n.Int64()
}

// ComputeClampedLatencyMs returns server-measured answer latency in milliseconds clamped to [0, maxWindowMs].
func ComputeClampedLatencyMs(startedAt *time.Time, now time.Time, maxWindowMs int64) int64 {
	if startedAt == nil || !now.After(*startedAt) {
		return 0
	}
	ms := now.Sub(*startedAt).Milliseconds()
	if maxWindowMs > 0 && ms > maxWindowMs {
		return maxWindowMs
	}
	return ms
}

// ClampInt constrains v within the inclusive range [lo, hi].
func ClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ClampRatio constrains an evaluation correctness ratio into [0, 1].
func ClampRatio(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// RoundAccuracy rounds weighted correctness ratio sum / denominator to a 1-decimal percentage in [0, 100].
func RoundAccuracy(sumRatio float64, denominator int) float64 {
	if denominator <= 0 || sumRatio <= 0 {
		return 0
	}
	pct := math.Round((sumRatio/float64(denominator))*1000.0) / 10.0
	if pct > 100.0 {
		return 100.0
	}
	if pct < 0 {
		return 0
	}
	return pct
}

// RankFromAccuracy maps accuracy percentage and answered count to an arcade rank badge (S, A, B, C, or D).
func RankFromAccuracy(accuracy float64, answeredCount int) string {
	if answeredCount <= 0 {
		return "D"
	}
	switch {
	case accuracy >= 90.0:
		return "S"
	case accuracy >= 75.0:
		return "A"
	case accuracy >= 60.0:
		return "B"
	case accuracy >= 40.0:
		return "C"
	default:
		return "D"
	}
}

// ComputeMaxPossibleScore estimates the theoretical ceiling score for snapshots under rules.
func ComputeMaxPossibleScore(questions []contracts.SessionQuestionSnapshot, rules contracts.SessionRules) int {
	total := 0
	for i, q := range questions {
		base := resolveEffectiveBasePoints(q.Settings)
		qTotal := base
		if rules.DifficultyMultiplier {
			factor := difficultyFactor(q.Settings.Difficulty)
			if factor > 1.0 {
				qTotal += int(math.Round(float64(base) * (factor - 1.0)))
			}
		}
		if rules.SpeedBonusEnabled && rules.SpeedBonusMax > 0 {
			qTotal += rules.SpeedBonusMax
		}
		if rules.StreakBonusEnabled && rules.StreakStepBonus > 0 && i >= 1 {
			capSteps := rules.StreakMaxCap
			if capSteps < 1 {
				capSteps = 1
			}
			steps := i
			if steps > capSteps {
				steps = capSteps
			}
			qTotal += steps * rules.StreakStepBonus
		}
		total += qTotal
	}
	return total
}

type topicAccumulator struct {
	topicID      *uuid.UUID
	topicTitle   string
	total        int
	answered     int
	resolved     int
	correct      int
	sumRatio     float64
	totalLatency int64
	pointsEarned int
}

// ComputeResultForScope computes deterministic KPI summary and per-topic breakdown records.
func ComputeResultForScope(
	requiresTotal bool,
	rules contracts.SessionRules,
	startedAt, endedAt time.Time,
	questions []contracts.SessionQuestionSnapshot,
	answers []contracts.PlayerAnswerRecord,
	player contracts.SessionPlayerRecord,
) (contracts.GameResultSummary, []contracts.TopicBreakdownItem) {
	answerByQ := make(map[uuid.UUID]contracts.PlayerAnswerRecord, len(answers))
	for _, a := range answers {
		answerByQ[a.SessionQuestionID] = a
	}

	topicOrder := make([]string, 0, 8)
	topicMap := make(map[string]*topicAccumulator, 8)

	var (
		answeredCount  int
		correctCount   int
		partialCount   int
		incorrectCount int
		skippedCount   int
		timedOutCount  int
		sumRatio       float64
		totalLatencyMs int64
	)

	for _, q := range questions {
		tKey := ""
		if q.TopicID != nil {
			tKey = q.TopicID.String()
		}
		acc, exists := topicMap[tKey]
		if !exists {
			acc = &topicAccumulator{
				topicID:    q.TopicID,
				topicTitle: q.TopicTitle,
			}
			topicMap[tKey] = acc
			topicOrder = append(topicOrder, tKey)
		}
		acc.total++

		ans, hasAns := answerByQ[q.ID]
		if !hasAns {
			continue
		}

		acc.resolved++
		if ans.Skipped {
			skippedCount++
			continue
		}
		if ans.TimedOut {
			timedOutCount++
			continue
		}

		answeredCount++
		acc.answered++
		ratio := ClampRatio(ans.CorrectnessRatio)
		sumRatio += ratio
		acc.sumRatio += ratio
		if ans.LatencyMs > 0 {
			totalLatencyMs += int64(ans.LatencyMs)
			acc.totalLatency += int64(ans.LatencyMs)
		}
		acc.pointsEarned += ans.PointsAwarded

		if ans.IsCorrect {
			correctCount++
			acc.correct++
		} else if ratio > 0 {
			partialCount++
		} else {
			incorrectCount++
		}
	}

	totalQ := len(questions)
	unansweredCount := totalQ - answeredCount - skippedCount - timedOutCount
	if unansweredCount < 0 {
		unansweredCount = 0
	}

	denom := answeredCount + skippedCount + timedOutCount
	if requiresTotal {
		denom = totalQ
	}
	accuracy := RoundAccuracy(sumRatio, denom)

	avgLatency := 0
	if answeredCount > 0 {
		avgLatency = int(math.Round(float64(totalLatencyMs) / float64(answeredCount)))
	}

	durationSec := 0
	if !startedAt.IsZero() && !endedAt.IsZero() && endedAt.After(startedAt) {
		durationSec = int(math.Round(endedAt.Sub(startedAt).Seconds()))
	}

	maxScope := denom
	if maxScope > totalQ {
		maxScope = totalQ
	}
	maxPossible := ComputeMaxPossibleScore(questions[:maxScope], rules)

	summary := contracts.GameResultSummary{
		TotalQuestions:   totalQ,
		AnsweredCount:    answeredCount,
		CorrectCount:     correctCount,
		PartialCount:     partialCount,
		IncorrectCount:   incorrectCount,
		SkippedCount:     skippedCount,
		TimedOutCount:    timedOutCount,
		UnansweredCount:  unansweredCount,
		Score:            player.Score,
		MaxPossibleScore: maxPossible,
		AccuracyPercent:  accuracy,
		BestStreak:       player.BestStreak,
		TotalLatencyMs:   totalLatencyMs,
		AvgLatencyMs:     avgLatency,
		DurationSec:      durationSec,
		Rank:             RankFromAccuracy(accuracy, answeredCount),
		Eliminated:       player.Status == "eliminated",
	}

	breakdown := make([]contracts.TopicBreakdownItem, 0, len(topicOrder))
	for _, key := range topicOrder {
		acc := topicMap[key]
		tDenom := acc.resolved
		if requiresTotal {
			tDenom = acc.total
		}
		tAvg := 0
		if acc.answered > 0 {
			tAvg = int(math.Round(float64(acc.totalLatency) / float64(acc.answered)))
		}
		breakdown = append(breakdown, contracts.TopicBreakdownItem{
			TopicID:         acc.topicID,
			TopicTitle:      acc.topicTitle,
			TotalQuestions:  acc.total,
			AnsweredCount:   acc.answered,
			CorrectCount:    acc.correct,
			AccuracyPercent: RoundAccuracy(acc.sumRatio, tDenom),
			AvgLatencyMs:    tAvg,
			PointsEarned:    acc.pointsEarned,
		})
	}

	return summary, breakdown
}

// ScoreInput carries immutable per-turn telemetry supplied to ScoringPipeline.
type ScoreInput struct {
	Settings      contracts.QuestionSettings
	Evaluation    contracts.EvaluationResult
	Rules         contracts.SessionRules
	SpeedWindowMs int64
	LatencyMs     int64
	CurrentScore  int
	CurrentStreak int
	IsSkip        bool
	IsTimeout     bool
}

// ScoringOutcome aggregates points delta, next streak counter, and itemized breakdown deltas.
type ScoringOutcome struct {
	TotalDelta int
	NewStreak  int
	Breakdown  []contracts.ScoreDelta
}

// ScoringContext accumulates intermediate totals across pluggable ScoringStrategy steps.
type ScoringContext struct {
	Input        ScoreInput
	BaseDelta    int
	RunningTotal int
	NewStreak    int
}

// ScoringStrategy computes one bounded scoring component delta for a single turn.
type ScoringStrategy interface {
	// Name returns the stable contracts.ScoringComponent constant identifier.
	Name() string
	// Compute returns this strategy's additive point delta based on ctx.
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

	breakdown := make([]contracts.ScoreDelta, 0, len(p.strategies))
	for _, strat := range p.strategies {
		delta := strat.Compute(ctx)
		if strat.Name() == contracts.ScoringComponentBase {
			ctx.BaseDelta = delta
		}
		if delta == 0 {
			continue
		}
		ctx.RunningTotal += delta
		breakdown = append(breakdown, contracts.ScoreDelta{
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
	case contracts.DifficultyMedium:
		return 1.25
	case contracts.DifficultyHard:
		return 1.5
	default:
		return 1.0
	}
}

type basePointsStrategy struct{}

func (basePointsStrategy) Name() string { return contracts.ScoringComponentBase }

func (basePointsStrategy) Compute(ctx *ScoringContext) int {
	ratio := ClampRatio(ctx.Input.Evaluation.CorrectnessRatio)
	if ratio <= 0 {
		return 0
	}
	base := resolveEffectiveBasePoints(ctx.Input.Settings)
	return int(math.Round(float64(base) * ratio))
}

type difficultyMultiplierStrategy struct{}

func (difficultyMultiplierStrategy) Name() string { return contracts.ScoringComponentDifficulty }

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

func (speedBonusStrategy) Name() string { return contracts.ScoringComponentSpeed }

func (speedBonusStrategy) Compute(ctx *ScoringContext) int {
	rules := ctx.Input.Rules
	ratio := ClampRatio(ctx.Input.Evaluation.CorrectnessRatio)
	if !rules.SpeedBonusEnabled || rules.SpeedBonusMax <= 0 || ratio <= 0 || ctx.Input.SpeedWindowMs <= 0 {
		return 0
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

func (streakBonusStrategy) Name() string { return contracts.ScoringComponentStreak }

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

func (negativePenaltyStrategy) Name() string { return contracts.ScoringComponentPenalty }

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
