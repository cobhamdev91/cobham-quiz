package game

import (
	"time"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/quizplay"
)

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
	return quizplay.ComputeResultForScope(requiresTotal, rules, startedAt, endedAt, questions, answers, player)
}

// ComputeResultForScope computes KPI summary and per-topic breakdown given an explicit total-denominator toggle.
var ComputeResultForScope = quizplay.ComputeResultForScope

var rankFromAccuracy = quizplay.RankFromAccuracy
var roundAccuracy = quizplay.RoundAccuracy
var clampRatio = quizplay.ClampRatio
var computeMaxPossibleScore = quizplay.ComputeMaxPossibleScore
