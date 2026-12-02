// Package quiz implements quiz catalog, topic/question authoring, publishing, duplication, preview, and import/export workflows.
package quiz

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

// Visibility policies controlling catalog discovery and link access.
const (
	// VisibilityPublic makes published quizzes browsable across the public catalog.
	VisibilityPublic = "public"
	// VisibilityUnlisted hides quizzes from public listings while allowing access via direct ID or room link.
	VisibilityUnlisted = "unlisted"
	// VisibilityPrivate restricts quiz viewing, cloning, and launching strictly to the owner and admins.
	VisibilityPrivate = "private"
)

// Lifecycle statuses for a quiz.
const (
	// StatusDraft indicates an editable work-in-progress quiz hidden from non-owner gameplay.
	StatusDraft = "draft"
	// StatusPublished indicates a validated quiz eligible for solo play and multiplayer hosting.
	StatusPublished = "published"
	// StatusArchived indicates a soft-archived quiz excluded from active launches.
	StatusArchived = "archived"
)

// QuizSummary represents quiz metadata surfaced in catalog listings and headers.
type QuizSummary struct {
	ID            uuid.UUID       `json:"id"`
	OwnerID       *uuid.UUID      `json:"ownerId,omitempty"`
	OwnerUsername string          `json:"ownerUsername,omitempty"`
	CategoryID    uuid.UUID       `json:"categoryId"`
	CategorySlug  string          `json:"categorySlug"`
	CategoryName  string          `json:"categoryName"`
	Slug          string          `json:"slug"`
	Title         string          `json:"title"`
	Description   string          `json:"description"`
	Tags          []string        `json:"tags"`
	Visibility    string          `json:"visibility"`
	AllowClone    bool            `json:"allowClone"`
	DefaultRules  json.RawMessage `json:"defaultRules"`
	Status        string          `json:"status"`
	TopicCount    int64           `json:"topicCount"`
	QuestionCount int64           `json:"questionCount"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

// QuizTopic defines an ordered section grouping questions within a quiz.
type QuizTopic struct {
	ID          uuid.UUID `json:"id"`
	QuizID      uuid.UUID `json:"quizId"`
	OrderIndex  int32     `json:"orderIndex"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
}

// PublicQuestion represents sanitized learner-facing question data with zero answer schema or explanation leakage.
type PublicQuestion struct {
	ID         uuid.UUID                  `json:"id"`
	QuizID     uuid.UUID                  `json:"quizId"`
	TopicID    *uuid.UUID                 `json:"topicId,omitempty"`
	Type       string                     `json:"type"`
	Content    json.RawMessage            `json:"content"`
	Settings   contracts.QuestionSettings `json:"settings"`
	OrderIndex int32                      `json:"orderIndex"`
}

// EditorQuestion represents full author-only question data including answerSchema and explanation.
type EditorQuestion struct {
	ID           uuid.UUID                  `json:"id"`
	QuizID       uuid.UUID                  `json:"quizId"`
	TopicID      *uuid.UUID                 `json:"topicId,omitempty"`
	Type         string                     `json:"type"`
	Content      json.RawMessage            `json:"content"`
	AnswerSchema json.RawMessage            `json:"answerSchema"`
	Settings     contracts.QuestionSettings `json:"settings"`
	Explanation  string                     `json:"explanation"`
	OrderIndex   int32                      `json:"orderIndex"`
	CreatedAt    time.Time                  `json:"createdAt"`
	UpdatedAt    time.Time                  `json:"updatedAt"`
}

// PublicQuizDetail bundles public quiz metadata, topics, and answer-stripped questions.
type PublicQuizDetail struct {
	QuizSummary
	Topics    []QuizTopic      `json:"topics"`
	Questions []PublicQuestion `json:"questions"`
}

// EditorQuizDetail bundles full editable quiz metadata, topics, and questions.
type EditorQuizDetail struct {
	QuizSummary
	Topics    []QuizTopic      `json:"topics"`
	Questions []EditorQuestion `json:"questions"`
}

// ListQuizzesFilter specifies catalog query filters and pagination bounds.
type ListQuizzesFilter struct {
	CategorySlug string
	Tag          string
	Search       string
	OwnerID      *uuid.UUID
	MineOnly     bool
	Visibility   string
	Status       string
	Limit        int32
	Offset       int32
}

// QuizListResult wraps paginated QuizSummary records.
type QuizListResult struct {
	Quizzes []QuizSummary `json:"quizzes"`
	Total   int64         `json:"total"`
	Limit   int32         `json:"limit"`
	Offset  int32         `json:"offset"`
}

// CreateQuizInput specifies parameters for creating a draft quiz.
type CreateQuizInput struct {
	CategoryID   *uuid.UUID      `json:"categoryId,omitempty"`
	CategorySlug string          `json:"categorySlug,omitempty"`
	Title        string          `json:"title"`
	Description  string          `json:"description"`
	Tags         []string        `json:"tags"`
	Visibility   string          `json:"visibility"`
	AllowClone   *bool           `json:"allowClone,omitempty"`
	DefaultRules json.RawMessage `json:"defaultRules,omitempty"`
}

// UpdateQuizInput specifies editable quiz metadata fields.
type UpdateQuizInput = CreateQuizInput

// TopicInput specifies fields for creating or updating a quiz topic.
type TopicInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// QuestionInput specifies fields for creating or updating a question validated by QuestionEngine.
type QuestionInput struct {
	TopicID      *uuid.UUID                 `json:"topicId,omitempty"`
	Type         string                     `json:"type"`
	Content      json.RawMessage            `json:"content"`
	AnswerSchema json.RawMessage            `json:"answerSchema"`
	Settings     contracts.QuestionSettings `json:"settings"`
	Explanation  string                     `json:"explanation"`
}

// PreviewEvaluationInput submits one learner answer during authoring dry-run preview.
type PreviewEvaluationInput struct {
	QuestionID uuid.UUID       `json:"questionId"`
	Submission json.RawMessage `json:"submission"`
}

// PreviewEvaluationResult returns grading output and explanation for an authoring preview submission.
type PreviewEvaluationResult struct {
	QuestionID   uuid.UUID                  `json:"questionId"`
	Evaluation   contracts.EvaluationResult `json:"evaluation"`
	Explanation  string                     `json:"explanation"`
	AnswerSchema json.RawMessage            `json:"answerSchema"`
}

// PortableQuestion describes one question inside the canonical quiz JSON import/export envelope.
type PortableQuestion struct {
	TopicIndex   *int                       `json:"topicIndex,omitempty"`
	TopicTitle   string                     `json:"topicTitle,omitempty"`
	Type         string                     `json:"type"`
	Content      json.RawMessage            `json:"content"`
	AnswerSchema json.RawMessage            `json:"answerSchema"`
	Settings     contracts.QuestionSettings `json:"settings"`
	Explanation  string                     `json:"explanation,omitempty"`
}

// PortableTopic describes one topic inside the canonical quiz JSON import/export envelope.
type PortableTopic struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

// PortableQuizPayload defines the versioned JSON import/export schema.
type PortableQuizPayload struct {
	SchemaVersion int                `json:"schemaVersion"`
	Title         string             `json:"title"`
	Description   string             `json:"description,omitempty"`
	CategorySlug  string             `json:"categorySlug"`
	Tags          []string           `json:"tags,omitempty"`
	Visibility    string             `json:"visibility,omitempty"`
	AllowClone    *bool              `json:"allowClone,omitempty"`
	DefaultRules  json.RawMessage    `json:"defaultRules,omitempty"`
	Topics        []PortableTopic    `json:"topics,omitempty"`
	Questions     []PortableQuestion `json:"questions"`
}
