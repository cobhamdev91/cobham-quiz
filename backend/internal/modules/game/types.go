// Package game implements the server-authoritative Solo Quiz game engine, pluggable mode and scoring registries, Redis hot-state caching, and post-game analytics.
package game

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

// Canonical game mode identifiers registered by default.
const (
	// ModeClassic runs sequential per-question timed solo quizzes with score and streak tracking.
	ModeClassic = "classic"
	// ModePractice runs untimed solo study sessions supporting topic/progress filtering and explanations.
	ModePractice = "practice"
	// ModeTimeAttack runs a global-budget countdown challenge rewarding speed and streak combos.
	ModeTimeAttack = "time_attack"
	// ModeSurvival runs sequential timed gameplay where wrong answers or timeouts deduct lives until elimination.
	ModeSurvival = "survival"
)

// NavigationMode constants persisted in SessionRules.NavigationMode.
const (
	// NavSequential delivers one question at a time in fixed order until answered/skipped/expired.
	NavSequential = "sequential_locked"
	// NavFreeSheet delivers all secret-stripped questions upfront for free sheet jumping and draft updates.
	NavFreeSheet = "free_sheet"
)

// RevealTiming constants persisted in SessionRules.RevealTiming.
const (
	// RevealImmediate discloses correctness and explanation immediately after settling each question.
	RevealImmediate = "immediate"
	// RevealOnQuestionEnd discloses correctness once a question phase ends.
	RevealOnQuestionEnd = "on_question_end"
	// RevealOnGameEnd defers all answer keys and explanations until the session completes.
	RevealOnGameEnd = "on_game_end"
)

// Lifecycle status constants persisted in game_sessions.status.
const (
	// SessionStatusInProgress indicates an active running session.
	SessionStatusInProgress = "in_progress"
	// SessionStatusPaused indicates a temporarily suspended session awaiting resume.
	SessionStatusPaused = "paused"
	// SessionStatusCompleted indicates a finalized session with generated game_results.
	SessionStatusCompleted = "completed"
	// SessionStatusCancelled indicates an aborted session.
	SessionStatusCancelled = "cancelled"
)

// Practice progress filter modes mapped to user_question_progress.
const (
	// ReviewAll selects all eligible quiz/topic questions.
	ReviewAll = "all"
	// ReviewWrong selects questions currently marked status='wrong' for the user.
	ReviewWrong = "wrong"
	// ReviewFlagged selects questions currently marked is_flagged=true for the user.
	ReviewFlagged = "flagged"
	// ReviewWrongOrFlagged selects questions matching status='wrong' OR is_flagged=true.
	ReviewWrongOrFlagged = "wrong_or_flagged"
)

// Question progress mastery statuses stored in user_question_progress.status.
const (
	// ProgressStatusUnseen records a flagged/bookmarked question with no graded attempt yet.
	ProgressStatusUnseen = "unseen"
	// ProgressStatusWrong records the latest evaluated attempt was not fully correct.
	ProgressStatusWrong = "wrong"
	// ProgressStatusMastered records the latest evaluated attempt was fully correct.
	ProgressStatusMastered = "mastered"
)

// ScoringComponent identifiers recorded in score_events and breakdown payloads.
const (
	// ScoringComponentBase represents base points scaled by correctness ratio.
	ScoringComponentBase = "base"
	// ScoringComponentDifficulty represents bonus points derived from question difficulty.
	ScoringComponentDifficulty = "difficulty"
	// ScoringComponentSpeed represents response-speed bonus points.
	ScoringComponentSpeed = "speed"
	// ScoringComponentStreak represents consecutive-correct streak multiplier bonus points.
	ScoringComponentStreak = "streak"
	// ScoringComponentPenalty represents negative scoring deductions for wrong answers.
	ScoringComponentPenalty = "penalty"
)

// SessionRules defines validated mode configuration overrides persisted in game_sessions.rules.
type SessionRules struct {
	QuestionLimit        int      `json:"questionLimit"`
	TopicIDs             []string `json:"topicIds,omitempty"`
	ReviewFilter         string   `json:"reviewFilter"`
	NavigationMode       string   `json:"navigationMode"`
	AllowAnswerChange    bool     `json:"allowAnswerChange"`
	RevealTiming         string   `json:"revealTiming"`
	MaxLives             int      `json:"maxLives"`
	StopOnLastSurvivor   bool     `json:"stopOnLastSurvivor"`
	ShuffleQuestions     bool     `json:"shuffleQuestions"`
	ShuffleOptions       bool     `json:"shuffleOptions"`
	QuestionTimeLimitSec int      `json:"questionTimeLimitSec"`
	GlobalTimeLimitSec   int      `json:"globalTimeLimitSec"`
	SpeedBonusEnabled    bool     `json:"speedBonusEnabled"`
	SpeedBonusMax        int      `json:"speedBonusMax"`
	StreakBonusEnabled   bool     `json:"streakBonusEnabled"`
	StreakStepBonus      int      `json:"streakStepBonus"`
	StreakMaxCap         int      `json:"streakMaxCap"`
	DifficultyMultiplier bool     `json:"difficultyMultiplier"`
	NegativePenalty      int      `json:"negativePenalty"`
	MinScore             int      `json:"minScore"`
	ImmediateFeedback    bool     `json:"immediateFeedback"`
	AllowPause           bool     `json:"allowPause"`
	AllowSkip            bool     `json:"allowSkip"`
}

// ModeCapabilities declares UI and runtime feature support for a game mode.
type ModeCapabilities struct {
	UsesPerQuestionTimer    bool `json:"usesPerQuestionTimer"`
	UsesGlobalTimer         bool `json:"usesGlobalTimer"`
	SupportsTopicFilter     bool `json:"supportsTopicFilter"`
	SupportsReviewFilter    bool `json:"supportsReviewFilter"`
	SupportsPause           bool `json:"supportsPause"`
	SupportsSkip            bool `json:"supportsSkip"`
	SupportsImmediateReview bool `json:"supportsImmediateReview"`
	SupportsScoring         bool `json:"supportsScoring"`
	SupportsSurvival        bool `json:"supportsSurvival"`
	SupportsFreeSheet       bool `json:"supportsFreeSheet"`
}

// ModeDescriptor advertises a registered game mode and its normalized defaults to clients.
type ModeDescriptor struct {
	ID             string           `json:"id"`
	Group          string           `json:"group"`
	NameKey        string           `json:"nameKey"`
	DescriptionKey string           `json:"descriptionKey"`
	DefaultRules   SessionRules     `json:"defaultRules"`
	Capabilities   ModeCapabilities `json:"capabilities"`
}

// ScoreDelta represents a single itemized score contribution in a turn breakdown ledger.
type ScoreDelta struct {
	Component string `json:"component"`
	Delta     int    `json:"delta"`
}

// SessionQuestionSnapshot holds an immutable, start-time snapshot of a question inside a session.
// AnswerSchema is never serialized into learner-facing PublicQuestionDTO payloads while active.
type SessionQuestionSnapshot struct {
	ID               uuid.UUID                  `json:"id"`
	SessionID        uuid.UUID                  `json:"sessionId"`
	SourceQuestionID *uuid.UUID                 `json:"sourceQuestionId,omitempty"`
	TopicID          *uuid.UUID                 `json:"topicId,omitempty"`
	TopicTitle       string                     `json:"topicTitle"`
	OrderIndex       int                        `json:"orderIndex"`
	Type             string                     `json:"type"`
	PublicContent    json.RawMessage            `json:"publicContent"`
	AnswerSchema     json.RawMessage            `json:"answerSchema"`
	Settings         contracts.QuestionSettings `json:"settings"`
	Explanation      string                     `json:"explanation"`
}

// PublicQuestionDTO exposes learner-safe question content without AnswerSchema or explanation.
type PublicQuestionDTO struct {
	ID               uuid.UUID                  `json:"id"`
	SourceQuestionID *uuid.UUID                 `json:"sourceQuestionId,omitempty"`
	TopicID          *uuid.UUID                 `json:"topicId,omitempty"`
	TopicTitle       string                     `json:"topicTitle"`
	OrderIndex       int                        `json:"orderIndex"`
	Type             string                     `json:"type"`
	Content          json.RawMessage            `json:"content"`
	Settings         contracts.QuestionSettings `json:"settings"`
	IsFlagged        bool                       `json:"isFlagged"`
}

// SessionPlayerRecord tracks participant progress, ownership binding, and cumulative score metrics.
type SessionPlayerRecord struct {
	ID              uuid.UUID  `json:"id"`
	SessionID       uuid.UUID  `json:"sessionId"`
	UserID          *uuid.UUID `json:"userId,omitempty"`
	GuestID         *uuid.UUID `json:"guestId,omitempty"`
	DisplayName     string     `json:"displayName"`
	PlayerTokenHash string     `json:"playerTokenHash,omitempty"`
	RemainingLives  int        `json:"remainingLives"`
	Status          string     `json:"status"`
	Score           int        `json:"score"`
	Streak          int        `json:"streak"`
	BestStreak      int        `json:"bestStreak"`
	CorrectCount    int        `json:"correctCount"`
	AnsweredCount   int        `json:"answeredCount"`
	TotalLatencyMs  int64      `json:"totalLatencyMs"`
	JoinedAt        time.Time  `json:"joinedAt"`
}

// PlayerAnswerRecord stores a single immutable idempotent answer, skip, or timeout outcome.
type PlayerAnswerRecord struct {
	ID                uuid.UUID       `json:"id"`
	SessionID         uuid.UUID       `json:"sessionId"`
	SessionQuestionID uuid.UUID       `json:"sessionQuestionId"`
	SessionPlayerID   uuid.UUID       `json:"sessionPlayerId"`
	IdempotencyKey    string          `json:"idempotencyKey"`
	Submission        json.RawMessage `json:"submission"`
	IsCorrect         bool            `json:"isCorrect"`
	CorrectnessRatio  float64         `json:"correctnessRatio"`
	LatencyMs         int             `json:"latencyMs"`
	PointsAwarded     int             `json:"pointsAwarded"`
	ScoreBreakdown    []ScoreDelta    `json:"scoreBreakdown"`
	TimedOut          bool            `json:"timedOut"`
	Skipped           bool            `json:"skipped"`
	AnsweredAt        time.Time       `json:"answeredAt"`
}

// HotSessionState stores the complete active session state inside Redis cache.
// It is internal-only and must be projected through PublicSessionSnapshot before HTTP serialization.
type HotSessionState struct {
	ID                   uuid.UUID                  `json:"id"`
	QuizID               *uuid.UUID                 `json:"quizId,omitempty"`
	QuizTitle            string                     `json:"quizTitle"`
	HostUserID           *uuid.UUID                 `json:"hostUserId,omitempty"`
	Mode                 string                     `json:"mode"`
	Rules                SessionRules               `json:"rules"`
	Status               string                     `json:"status"`
	Version              int64                      `json:"version"`
	CurrentQuestionIndex int                        `json:"currentQuestionIndex"`
	TotalQuestions       int                        `json:"totalQuestions"`
	ShuffleSeed          int64                      `json:"shuffleSeed"`
	StartedAt            *time.Time                 `json:"startedAt,omitempty"`
	EndedAt              *time.Time                 `json:"endedAt,omitempty"`
	QuestionStartedAt    *time.Time                 `json:"questionStartedAt,omitempty"`
	QuestionDeadlineAt   *time.Time                 `json:"questionDeadlineAt,omitempty"`
	SessionDeadlineAt    *time.Time                 `json:"sessionDeadlineAt,omitempty"`
	PausedRemainingMs    int                        `json:"pausedRemainingMs"`
	CreatedAt            time.Time                  `json:"createdAt"`
	Player               SessionPlayerRecord        `json:"player"`
	Questions            []SessionQuestionSnapshot  `json:"questions"`
	Answers              []PlayerAnswerRecord       `json:"answers"`
	FreeSheetDrafts      map[string]json.RawMessage `json:"freeSheetDrafts,omitempty"`
}

// AnsweredSummaryItem summarizes previously resolved questions inside an active session view.
type AnsweredSummaryItem struct {
	SessionQuestionID uuid.UUID `json:"sessionQuestionId"`
	OrderIndex        int       `json:"orderIndex"`
	Skipped           bool      `json:"skipped"`
	TimedOut          bool      `json:"timedOut"`
	IsCorrect         bool      `json:"isCorrect"`
	CorrectnessRatio  float64   `json:"correctnessRatio"`
	PointsAwarded     int       `json:"pointsAwarded"`
}

// CurrentQuestionFeedback exposes settled grading details ONLY for an already-submitted current question when ImmediateFeedback is enabled.
type CurrentQuestionFeedback struct {
	SessionQuestionID uuid.UUID                  `json:"sessionQuestionId"`
	Evaluation        contracts.EvaluationResult `json:"evaluation"`
	PointsAwarded     int                        `json:"pointsAwarded"`
	ScoreBreakdown    []ScoreDelta               `json:"scoreBreakdown"`
	AnswerSchema      json.RawMessage            `json:"answerSchema,omitempty"`
	Explanation       string                     `json:"explanation,omitempty"`
}

// PublicSessionSnapshot represents the safe HTTP response describing live session progress.
type PublicSessionSnapshot struct {
	ID                      uuid.UUID                          `json:"id"`
	QuizID                  *uuid.UUID                         `json:"quizId,omitempty"`
	QuizTitle               string                             `json:"quizTitle"`
	Mode                    string                             `json:"mode"`
	Rules                   SessionRules                       `json:"rules"`
	Capabilities            ModeCapabilities                   `json:"capabilities"`
	Status                  string                             `json:"status"`
	Version                 int64                              `json:"version"`
	CurrentQuestionIndex    int                                `json:"currentQuestionIndex"`
	TotalQuestions          int                                `json:"totalQuestions"`
	AwaitingNext            bool                               `json:"awaitingNext"`
	HasMoreQuestions        bool                               `json:"hasMoreQuestions"`
	ServerNow               time.Time                          `json:"serverNow"`
	StartedAt               *time.Time                         `json:"startedAt,omitempty"`
	EndedAt                 *time.Time                         `json:"endedAt,omitempty"`
	QuestionStartedAt       *time.Time                         `json:"questionStartedAt,omitempty"`
	QuestionDeadlineAt      *time.Time                         `json:"questionDeadlineAt,omitempty"`
	SessionDeadlineAt       *time.Time                         `json:"sessionDeadlineAt,omitempty"`
	PausedRemainingMs       int                                `json:"pausedRemainingMs"`
	Player                  PublicPlayerState                  `json:"player"`
	CurrentQuestion         *PublicQuestionDTO                 `json:"currentQuestion,omitempty"`
	CurrentQuestionFeedback *CurrentQuestionFeedback           `json:"currentQuestionFeedback,omitempty"`
	Questions               []PublicQuestionDTO                `json:"questions,omitempty"`
	Drafts                  map[string]json.RawMessage         `json:"drafts,omitempty"`
	CheckedFeedback         map[string]CurrentQuestionFeedback `json:"checkedFeedback,omitempty"`
	AnsweredHistory         []AnsweredSummaryItem              `json:"answeredHistory"`
}

// PutDraftInput saves or updates a free-sheet draft submission without finalizing or revealing answers.
type PutDraftInput struct {
	SessionQuestionID uuid.UUID       `json:"sessionQuestionId"`
	Submission        json.RawMessage `json:"submission"`
}

// PublicPlayerState contains learner-safe scoring and streak telemetry without token hashes.
type PublicPlayerState struct {
	ID             uuid.UUID `json:"id"`
	DisplayName    string    `json:"displayName"`
	Status         string    `json:"status"`
	RemainingLives int       `json:"remainingLives"`
	Score          int       `json:"score"`
	Streak         int       `json:"streak"`
	BestStreak     int       `json:"bestStreak"`
	CorrectCount   int       `json:"correctCount"`
	AnsweredCount  int       `json:"answeredCount"`
	TotalLatencyMs int64     `json:"totalLatencyMs"`
}

// SubmitAnswerInput carries the client answer payload and idempotency key.
type SubmitAnswerInput struct {
	SessionQuestionID uuid.UUID       `json:"sessionQuestionId"`
	IdempotencyKey    string          `json:"idempotencyKey"`
	Submission        json.RawMessage `json:"submission"`
}

// SubmitAnswerOutcome summarizes grading results and the refreshed session state after submitting an answer.
type SubmitAnswerOutcome struct {
	IdempotentReplay  bool                        `json:"idempotentReplay"`
	SessionQuestionID uuid.UUID                   `json:"sessionQuestionId"`
	PointsAwarded     int                         `json:"pointsAwarded"`
	ScoreBreakdown    []ScoreDelta                `json:"scoreBreakdown"`
	Evaluation        *contracts.EvaluationResult `json:"evaluation,omitempty"`
	AnswerSchema      json.RawMessage             `json:"answerSchema,omitempty"`
	Explanation       string                      `json:"explanation,omitempty"`
	Session           PublicSessionSnapshot       `json:"session"`
}

// CreateSessionInput requests creation of a new solo quiz session.
type CreateSessionInput struct {
	QuizID      uuid.UUID       `json:"quizId"`
	Mode        string          `json:"mode"`
	DisplayName string          `json:"displayName,omitempty"`
	Rules       json.RawMessage `json:"rules,omitempty"`
}

// CreateSessionResponse returns the initial session snapshot and optional anonymous solo token.
type CreateSessionResponse struct {
	Session     PublicSessionSnapshot `json:"session"`
	PlayerToken string                `json:"playerToken,omitempty"`
}

// GameResultSummary stores aggregated post-game KPIs in game_results.summary.
type GameResultSummary struct {
	TotalQuestions   int     `json:"totalQuestions"`
	AnsweredCount    int     `json:"answeredCount"`
	CorrectCount     int     `json:"correctCount"`
	PartialCount     int     `json:"partialCount"`
	IncorrectCount   int     `json:"incorrectCount"`
	SkippedCount     int     `json:"skippedCount"`
	TimedOutCount    int     `json:"timedOutCount"`
	UnansweredCount  int     `json:"unansweredCount"`
	Score            int     `json:"score"`
	MaxPossibleScore int     `json:"maxPossibleScore"`
	AccuracyPercent  float64 `json:"accuracyPercent"`
	BestStreak       int     `json:"bestStreak"`
	TotalLatencyMs   int64   `json:"totalLatencyMs"`
	AvgLatencyMs     int     `json:"avgLatencyMs"`
	DurationSec      int     `json:"durationSec"`
	Rank             string  `json:"rank"`
	Eliminated       bool    `json:"eliminated"`
}

// TopicBreakdownItem summarizes accuracy and latency metrics for a single quiz topic.
type TopicBreakdownItem struct {
	TopicID         *uuid.UUID `json:"topicId,omitempty"`
	TopicTitle      string     `json:"topicTitle"`
	TotalQuestions  int        `json:"totalQuestions"`
	AnsweredCount   int        `json:"answeredCount"`
	CorrectCount    int        `json:"correctCount"`
	AccuracyPercent float64    `json:"accuracyPercent"`
	AvgLatencyMs    int        `json:"avgLatencyMs"`
	PointsEarned    int        `json:"pointsEarned"`
}

// QuestionReviewItem exposes complete question, submission, answer key, and explanation after session completion.
type QuestionReviewItem struct {
	SessionQuestionID uuid.UUID                  `json:"sessionQuestionId"`
	SourceQuestionID  *uuid.UUID                 `json:"sourceQuestionId,omitempty"`
	OrderIndex        int                        `json:"orderIndex"`
	TopicID           *uuid.UUID                 `json:"topicId,omitempty"`
	TopicTitle        string                     `json:"topicTitle"`
	Type              string                     `json:"type"`
	Content           json.RawMessage            `json:"content"`
	AnswerSchema      json.RawMessage            `json:"answerSchema"`
	Settings          contracts.QuestionSettings `json:"settings"`
	Explanation       string                     `json:"explanation"`
	Answered          bool                       `json:"answered"`
	Skipped           bool                       `json:"skipped"`
	TimedOut          bool                       `json:"timedOut"`
	Submission        json.RawMessage            `json:"submission,omitempty"`
	IsCorrect         bool                       `json:"isCorrect"`
	CorrectnessRatio  float64                    `json:"correctnessRatio"`
	LatencyMs         int                        `json:"latencyMs"`
	PointsAwarded     int                        `json:"pointsAwarded"`
	IsFlagged         bool                       `json:"isFlagged"`
	ScoreBreakdown    []ScoreDelta               `json:"scoreBreakdown,omitempty"`
}

// GameResultDetail returns finalized summary, topic analytics, and full question review items for a completed session.
type GameResultDetail struct {
	SessionID       uuid.UUID            `json:"sessionId"`
	QuizID          *uuid.UUID           `json:"quizId,omitempty"`
	QuizTitle       string               `json:"quizTitle"`
	Mode            string               `json:"mode"`
	Rules           SessionRules         `json:"rules"`
	Status          string               `json:"status"`
	StartedAt       *time.Time           `json:"startedAt,omitempty"`
	EndedAt         *time.Time           `json:"endedAt,omitempty"`
	Summary         GameResultSummary    `json:"summary"`
	TopicBreakdown  []TopicBreakdownItem `json:"topicBreakdown"`
	QuestionReviews []QuestionReviewItem `json:"questionReviews"`
}

// GameHistoryItem summarizes one historical solo run owned by the authenticated user.
type GameHistoryItem struct {
	SessionID       uuid.UUID  `json:"sessionId"`
	QuizID          *uuid.UUID `json:"quizId,omitempty"`
	QuizTitle       string     `json:"quizTitle"`
	Mode            string     `json:"mode"`
	Status          string     `json:"status"`
	Score           int        `json:"score"`
	AccuracyPercent float64    `json:"accuracyPercent"`
	CorrectCount    int        `json:"correctCount"`
	AnsweredCount   int        `json:"answeredCount"`
	TotalQuestions  int        `json:"totalQuestions"`
	Rank            string     `json:"rank,omitempty"`
	StartedAt       *time.Time `json:"startedAt,omitempty"`
	EndedAt         *time.Time `json:"endedAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
}

// GameHistoryFilter constrains user history pagination and optional mode/status filters.
type GameHistoryFilter struct {
	Mode   string
	Status string
	Limit  int
	Offset int
}

// GameHistoryResult bundles paginated session history records.
type GameHistoryResult struct {
	Items []GameHistoryItem `json:"items"`
	Total int64             `json:"total"`
}

// QuizProgressSummary reports authenticated user mastery counts for a quiz prior to Practice configuration.
type QuizProgressSummary struct {
	QuizID              uuid.UUID `json:"quizId"`
	WrongCount          int       `json:"wrongCount"`
	FlaggedCount        int       `json:"flaggedCount"`
	WrongOrFlaggedCount int       `json:"wrongOrFlaggedCount"`
	MasteredCount       int       `json:"masteredCount"`
}
