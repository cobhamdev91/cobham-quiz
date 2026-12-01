package game

import (
	"math"
	"time"

	"github.com/google/uuid"
)

type topicAccumulator struct {
	topicID       *uuid.UUID
	topicTitle    string
	total         int
	answered      int
	resolved      int
	correct       int
	sumRatio      float64
	totalLatency  int64
	pointsEarned  int
}

// ComputeResult deterministically computes final session KPIs and ordered per-topic analytics from settled session records.
func ComputeResult(
	_ string,
	handler ModeHandler,
	rules SessionRules,
	startedAt, endedAt time.Time,
	questions []SessionQuestionSnapshot,
	answers []PlayerAnswerRecord,
	player SessionPlayerRecord,
) (GameResultSummary, []TopicBreakdownItem) {
	requiresTotal := handler != nil && handler.RequiresTotalDenominator()
	return ComputeResultForScope(requiresTotal, rules, startedAt, endedAt, questions, answers, player)
}

// ComputeResultForScope computes KPI summary and per-topic breakdown given an explicit total-denominator toggle.
func ComputeResultForScope(
	requiresTotal bool,
	rules SessionRules,
	startedAt, endedAt time.Time,
	questions []SessionQuestionSnapshot,
	answers []PlayerAnswerRecord,
	player SessionPlayerRecord,
) (GameResultSummary, []TopicBreakdownItem) {
	answerByQ := make(map[uuid.UUID]PlayerAnswerRecord, len(answers))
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
		ratio := clampRatio(ans.CorrectnessRatio)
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
	accuracy := roundAccuracy(sumRatio, denom)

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
	maxPossible := computeMaxPossibleScore(questions[:maxScope], rules)

	summary := GameResultSummary{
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
		Rank:             rankFromAccuracy(accuracy, answeredCount),
		Eliminated:       player.Status == "eliminated",
	}

	breakdown := make([]TopicBreakdownItem, 0, len(topicOrder))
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
		breakdown = append(breakdown, TopicBreakdownItem{
			TopicID:         acc.topicID,
			TopicTitle:      acc.topicTitle,
			TotalQuestions:  acc.total,
			AnsweredCount:   acc.answered,
			CorrectCount:    acc.correct,
			AccuracyPercent: roundAccuracy(acc.sumRatio, tDenom),
			AvgLatencyMs:    tAvg,
			PointsEarned:    acc.pointsEarned,
		})
	}

	return summary, breakdown
}

func computeMaxPossibleScore(questions []SessionQuestionSnapshot, rules SessionRules) int {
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

func clampRatio(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func roundAccuracy(sumRatio float64, denominator int) float64 {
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

func rankFromAccuracy(accuracy float64, answeredCount int) string {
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

