package game

import "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/quizplay"

// ScoreInput aliases quizplay.ScoreInput.
type ScoreInput = quizplay.ScoreInput

// ScoringOutcome aliases quizplay.ScoringOutcome.
type ScoringOutcome = quizplay.ScoringOutcome

// ScoringContext aliases quizplay.ScoringContext.
type ScoringContext = quizplay.ScoringContext

// ScoringStrategy aliases quizplay.ScoringStrategy.
type ScoringStrategy = quizplay.ScoringStrategy

// ScoringPipeline aliases quizplay.ScoringPipeline.
type ScoringPipeline = quizplay.ScoringPipeline

// NewScoringPipeline creates a ScoringPipeline executing strategies in order.
var NewScoringPipeline = quizplay.NewScoringPipeline

// NewDefaultScoringPipeline constructs the standard ordered scoring pipeline.
var NewDefaultScoringPipeline = quizplay.NewDefaultScoringPipeline
