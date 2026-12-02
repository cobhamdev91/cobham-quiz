package quiz

import (
	"context"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

// Repository defines transactional persistence and source-loading ports required by quiz workflows.
type Repository interface {
	contracts.QuizSourceReader
	// WithTx executes fn within an atomic database transaction scoped to a transaction-bound Repository.
	WithTx(ctx context.Context, fn func(Repository) error) error
	// CreateQuizWithUniqueSlug inserts a quiz while handling unique slug collisions transparently.
	CreateQuizWithUniqueSlug(ctx context.Context, params sqlcgen.CreateQuizParams) (sqlcgen.Quiz, error)
	// CountQuizzesFiltered returns the total number of quizzes matching the catalog filter.
	CountQuizzesFiltered(ctx context.Context, arg sqlcgen.CountQuizzesFilteredParams) (int64, error)
	// ListQuizzesFiltered returns paginated catalog quiz rows.
	ListQuizzesFiltered(ctx context.Context, arg sqlcgen.ListQuizzesFilteredParams) ([]sqlcgen.ListQuizzesFilteredRow, error)
	// GetQuizCategoryByID fetches a quiz category by UUID.
	GetQuizCategoryByID(ctx context.Context, id uuid.UUID) (sqlcgen.QuizCategory, error)
	// GetQuizCategoryBySlug fetches an active quiz category by slug.
	GetQuizCategoryBySlug(ctx context.Context, slug string) (sqlcgen.QuizCategory, error)
	// GetQuizMetaByID loads quiz header metadata with owner username and category details.
	GetQuizMetaByID(ctx context.Context, id uuid.UUID) (sqlcgen.GetQuizMetaByIDRow, error)
	// UpdateQuiz persists quiz header updates.
	UpdateQuiz(ctx context.Context, arg sqlcgen.UpdateQuizParams) (sqlcgen.Quiz, error)
	// SetQuizStatus updates a quiz's lifecycle status.
	SetQuizStatus(ctx context.Context, arg sqlcgen.SetQuizStatusParams) (sqlcgen.Quiz, error)
	// DeleteQuiz permanently deletes a quiz row and returns affected row count.
	DeleteQuiz(ctx context.Context, id uuid.UUID) (int64, error)
	// TouchQuizUpdatedAt updates a quiz's updated_at timestamp.
	TouchQuizUpdatedAt(ctx context.Context, arg sqlcgen.TouchQuizUpdatedAtParams) error
	// ListQuizTopics returns ordered topics belonging to quizID.
	ListQuizTopics(ctx context.Context, quizID uuid.UUID) ([]sqlcgen.QuizTopic, error)
	// NextTopicOrderIndex computes the next append order index for topics in quizID.
	NextTopicOrderIndex(ctx context.Context, quizID uuid.UUID) (int32, error)
	// CreateQuizTopic inserts a new topic under quizID.
	CreateQuizTopic(ctx context.Context, arg sqlcgen.CreateQuizTopicParams) (sqlcgen.QuizTopic, error)
	// GetQuizTopicByID loads a topic scoped to a parent quiz.
	GetQuizTopicByID(ctx context.Context, arg sqlcgen.GetQuizTopicByIDParams) (sqlcgen.QuizTopic, error)
	// UpdateQuizTopic updates a topic title and description.
	UpdateQuizTopic(ctx context.Context, arg sqlcgen.UpdateQuizTopicParams) (sqlcgen.QuizTopic, error)
	// DeleteQuizTopic removes a topic scoped to quizID.
	DeleteQuizTopic(ctx context.Context, arg sqlcgen.DeleteQuizTopicParams) (int64, error)
	// ListActiveQuestionsByQuiz returns ordered non-deleted questions belonging to quizID.
	ListActiveQuestionsByQuiz(ctx context.Context, quizID uuid.UUID) ([]sqlcgen.Question, error)
	// CountActiveQuestionsByQuiz counts non-deleted questions belonging to quizID.
	CountActiveQuestionsByQuiz(ctx context.Context, quizID uuid.UUID) (int64, error)
	// NextQuestionOrderIndex computes the next append order index for questions in quizID.
	NextQuestionOrderIndex(ctx context.Context, quizID uuid.UUID) (int32, error)
	// CreateQuestion inserts a new question row.
	CreateQuestion(ctx context.Context, arg sqlcgen.CreateQuestionParams) (sqlcgen.Question, error)
	// GetActiveQuestionByID loads a non-deleted question scoped to quizID.
	GetActiveQuestionByID(ctx context.Context, arg sqlcgen.GetActiveQuestionByIDParams) (sqlcgen.Question, error)
	// GetActiveQuestionOnlyByID loads a non-deleted question by ID.
	GetActiveQuestionOnlyByID(ctx context.Context, id uuid.UUID) (sqlcgen.Question, error)
	// UpdateQuestion updates a question's editable fields.
	UpdateQuestion(ctx context.Context, arg sqlcgen.UpdateQuestionParams) (sqlcgen.Question, error)
	// SoftDeleteQuestion marks a question soft-deleted.
	SoftDeleteQuestion(ctx context.Context, arg sqlcgen.SoftDeleteQuestionParams) (int64, error)
	// UpdateQuestionOrderIndex updates dense sort position for one question.
	UpdateQuestionOrderIndex(ctx context.Context, arg sqlcgen.UpdateQuestionOrderIndexParams) (int64, error)
}
