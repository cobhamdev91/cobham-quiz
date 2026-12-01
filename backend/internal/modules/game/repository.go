package game

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

// QuizQuestionSource carries an active question loaded from PostgreSQL when constructing a game session snapshot.
type QuizQuestionSource struct {
	ID           uuid.UUID
	TopicID      *uuid.UUID
	TopicTitle   string
	Type         string
	Content      json.RawMessage
	AnswerSchema json.RawMessage
	Settings     contracts.QuestionSettings
	Explanation  string
	OrderIndex   int
}

// QuestionProgressEntry records persisted user mastery and bookmark flags for one source question.
type QuestionProgressEntry struct {
	Status    string
	IsFlagged bool
}

// QuizSource aggregates immutable quiz header metadata and active questions for session initialization.
type QuizSource struct {
	ID         uuid.UUID
	OwnerID    *uuid.UUID
	Title      string
	Visibility string
	Status     string
	Questions  []QuizQuestionSource
	Progress   map[uuid.UUID]QuestionProgressEntry
}

// ProgressMutation records a user question mastery update emitted within MutateSession.
type ProgressMutation struct {
	UserID     uuid.UUID
	QuestionID uuid.UUID
	Status     string
	AnsweredAt time.Time
}

// MutationChanges describes atomic database updates produced inside a MutateSession callback.
type MutationChanges struct {
	StateChanged       bool
	NewAnswer          *PlayerAnswerRecord
	NewAnswers         []PlayerAnswerRecord
	ProgressUserID     *uuid.UUID
	ProgressQuestionID *uuid.UUID
	ProgressStatus     string
	ProgressUpdates    []ProgressMutation
	ResultSummary      *GameResultSummary
	TopicBreakdown     []TopicBreakdownItem
	EndedAt            *time.Time
}

// PersistedResult holds raw game_results columns fetched from storage alongside session state.
type PersistedResult struct {
	Summary        GameResultSummary
	TopicBreakdown []TopicBreakdownItem
}

// Repository defines the storage boundary for game session persistence, progress flags, and history queries.
type Repository interface {
	// LoadQuizSource retrieves playable quiz metadata, active questions, and optional user progress entries.
	LoadQuizSource(ctx context.Context, quizID uuid.UUID, userID *uuid.UUID) (QuizSource, error)
	// CreateSession persists game_sessions, initial session_players, and immutable session_questions in one TX.
	CreateSession(ctx context.Context, state HotSessionState) error
	// GetSession loads complete durable session state from PostgreSQL (used on cache miss or cold start).
	GetSession(ctx context.Context, sessionID uuid.UUID) (HotSessionState, error)
	// MutateSession executes fn inside an atomic row-locked transaction and persists returned changes.
	MutateSession(ctx context.Context, sessionID uuid.UUID, fn func(ctx context.Context, state *HotSessionState) (MutationChanges, error)) (HotSessionState, error)
	// GetResult fetches persisted game_results summary and topic breakdown for sessionID.
	GetResult(ctx context.Context, sessionID uuid.UUID) (PersistedResult, error)
	// ListHistory returns paginated historical solo sessions owned by userID.
	ListHistory(ctx context.Context, userID uuid.UUID, filter GameHistoryFilter) (GameHistoryResult, error)
	// SetQuestionFlag upserts is_flagged on user_question_progress for an active quiz question.
	SetQuestionFlag(ctx context.Context, userID, questionID uuid.UUID, flagged bool, now time.Time) (bool, error)
	// LoadQuestionPlayableInfo fetches parent quiz visibility/status metadata for question authorization checks.
	LoadQuestionPlayableInfo(ctx context.Context, questionID uuid.UUID) (QuizSource, error)
	// GetUserQuestionFlags retrieves all flagged source question IDs for userID.
	GetUserQuestionFlags(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]bool, error)
	// GetQuizProgressSummary aggregates wrong, flagged, wrong-or-flagged union, and mastered question counts for userID on quizID.
	GetQuizProgressSummary(ctx context.Context, userID, quizID uuid.UUID) (QuizProgressSummary, error)
}

// HotStateStore defines an optional low-latency cache layer for active HotSessionState and flag snapshots.
type HotStateStore interface {
	// Get retrieves cached HotSessionState for sessionID. Returns (zero, false, nil) on cache miss or disabled store.
	Get(ctx context.Context, sessionID uuid.UUID) (HotSessionState, bool, error)
	// Set writes state with sliding expiration into the hot cache.
	Set(ctx context.Context, state HotSessionState) error
	// Delete removes sessionID from the hot cache.
	Delete(ctx context.Context, sessionID uuid.UUID) error
	// GetUserFlags retrieves cached per-user flagged source question IDs. Returns (nil, false, nil) on miss.
	GetUserFlags(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]bool, bool, error)
	// SetUserFlags populates cached per-user flagged question IDs with sliding TTL.
	SetUserFlags(ctx context.Context, userID uuid.UUID, flags map[uuid.UUID]bool) error
	// SetUserFlag updates one question flag entry inside the user's cached flag map when present.
	SetUserFlag(ctx context.Context, userID, questionID uuid.UUID, flagged bool) error
}

