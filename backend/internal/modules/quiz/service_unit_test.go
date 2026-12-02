package quiz_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/quiz"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

type memQuizRepo struct {
	categories map[uuid.UUID]sqlcgen.QuizCategory
	quizzes    map[uuid.UUID]sqlcgen.GetQuizMetaByIDRow
	topics     map[uuid.UUID]sqlcgen.QuizTopic
	questions  map[uuid.UUID]sqlcgen.Question
}

func newMemQuizRepo() *memQuizRepo {
	catID := uuid.New()
	return &memQuizRepo{
		categories: map[uuid.UUID]sqlcgen.QuizCategory{
			catID: {ID: catID, Slug: "study", Name: "Học tập", IsActive: true},
		},
		quizzes:   make(map[uuid.UUID]sqlcgen.GetQuizMetaByIDRow),
		topics:    make(map[uuid.UUID]sqlcgen.QuizTopic),
		questions: make(map[uuid.UUID]sqlcgen.Question),
	}
}

func (m *memQuizRepo) WithTx(ctx context.Context, fn func(quiz.Repository) error) error {
	return fn(m)
}

func (m *memQuizRepo) CountQuizzesFiltered(context.Context, sqlcgen.CountQuizzesFilteredParams) (int64, error) {
	return int64(len(m.quizzes)), nil
}

func (m *memQuizRepo) ListQuizzesFiltered(context.Context, sqlcgen.ListQuizzesFilteredParams) ([]sqlcgen.ListQuizzesFilteredRow, error) {
	return nil, nil
}

func (m *memQuizRepo) GetQuizCategoryByID(_ context.Context, id uuid.UUID) (sqlcgen.QuizCategory, error) {
	if c, ok := m.categories[id]; ok {
		return c, nil
	}
	return sqlcgen.QuizCategory{}, apperr.NotFound(nil)
}

func (m *memQuizRepo) GetQuizCategoryBySlug(_ context.Context, slug string) (sqlcgen.QuizCategory, error) {
	for _, c := range m.categories {
		if c.Slug == slug {
			return c, nil
		}
	}
	return sqlcgen.QuizCategory{}, apperr.NotFound(nil)
}

func (m *memQuizRepo) CreateQuizWithUniqueSlug(ctx context.Context, arg sqlcgen.CreateQuizParams) (sqlcgen.Quiz, error) {
	return m.CreateQuiz(ctx, arg)
}

func (m *memQuizRepo) CreateQuiz(_ context.Context, arg sqlcgen.CreateQuizParams) (sqlcgen.Quiz, error) {
	cat := m.categories[arg.CategoryID]
	m.quizzes[arg.ID] = sqlcgen.GetQuizMetaByIDRow{
		ID:           arg.ID,
		OwnerID:      arg.OwnerID,
		CategoryID:   arg.CategoryID,
		CategorySlug: cat.Slug,
		CategoryName: cat.Name,
		Slug:         arg.Slug,
		Title:        arg.Title,
		Description:  arg.Description,
		Tags:         arg.Tags,
		Visibility:   arg.Visibility,
		AllowClone:   arg.AllowClone,
		DefaultRules: arg.DefaultRules,
		Status:       arg.Status,
		CreatedAt:    arg.CreatedAt,
		UpdatedAt:    arg.UpdatedAt,
	}
	return sqlcgen.Quiz{ID: arg.ID, Title: arg.Title, Status: arg.Status}, nil
}

func (m *memQuizRepo) GetQuizMetaByID(_ context.Context, id uuid.UUID) (sqlcgen.GetQuizMetaByIDRow, error) {
	q, ok := m.quizzes[id]
	if !ok {
		return sqlcgen.GetQuizMetaByIDRow{}, apperr.NotFound(nil)
	}
	return q, nil
}

func (m *memQuizRepo) UpdateQuiz(_ context.Context, arg sqlcgen.UpdateQuizParams) (sqlcgen.Quiz, error) {
	q := m.quizzes[arg.ID]
	q.Title = arg.Title
	q.Description = arg.Description
	q.Visibility = arg.Visibility
	q.AllowClone = arg.AllowClone
	q.UpdatedAt = arg.UpdatedAt
	m.quizzes[arg.ID] = q
	return sqlcgen.Quiz{ID: arg.ID}, nil
}

func (m *memQuizRepo) SetQuizStatus(_ context.Context, arg sqlcgen.SetQuizStatusParams) (sqlcgen.Quiz, error) {
	q := m.quizzes[arg.ID]
	q.Status = arg.Status
	q.UpdatedAt = arg.UpdatedAt
	m.quizzes[arg.ID] = q
	return sqlcgen.Quiz{ID: arg.ID, Status: q.Status}, nil
}

func (m *memQuizRepo) DeleteQuiz(_ context.Context, id uuid.UUID) (int64, error) {
	delete(m.quizzes, id)
	return 1, nil
}

func (m *memQuizRepo) TouchQuizUpdatedAt(context.Context, sqlcgen.TouchQuizUpdatedAtParams) error {
	return nil
}

func (m *memQuizRepo) ListQuizTopics(_ context.Context, quizID uuid.UUID) ([]sqlcgen.QuizTopic, error) {
	var out []sqlcgen.QuizTopic
	for _, tp := range m.topics {
		if tp.QuizID == quizID {
			out = append(out, tp)
		}
	}
	return out, nil
}

func (m *memQuizRepo) NextTopicOrderIndex(context.Context, uuid.UUID) (int32, error) {
	return int32(len(m.topics)), nil
}

func (m *memQuizRepo) CreateQuizTopic(_ context.Context, arg sqlcgen.CreateQuizTopicParams) (sqlcgen.QuizTopic, error) {
	tp := sqlcgen.QuizTopic{ID: arg.ID, QuizID: arg.QuizID, OrderIndex: arg.OrderIndex, Title: arg.Title, Description: arg.Description, CreatedAt: arg.CreatedAt}
	m.topics[tp.ID] = tp
	return tp, nil
}

func (m *memQuizRepo) GetQuizTopicByID(_ context.Context, arg sqlcgen.GetQuizTopicByIDParams) (sqlcgen.QuizTopic, error) {
	tp, ok := m.topics[arg.ID]
	if !ok || tp.QuizID != arg.QuizID {
		return sqlcgen.QuizTopic{}, apperr.NotFound(nil)
	}
	return tp, nil
}

func (m *memQuizRepo) UpdateQuizTopic(_ context.Context, arg sqlcgen.UpdateQuizTopicParams) (sqlcgen.QuizTopic, error) {
	tp := m.topics[arg.ID]
	tp.Title = arg.Title
	m.topics[arg.ID] = tp
	return tp, nil
}

func (m *memQuizRepo) DeleteQuizTopic(_ context.Context, arg sqlcgen.DeleteQuizTopicParams) (int64, error) {
	delete(m.topics, arg.ID)
	return 1, nil
}

func (m *memQuizRepo) ListActiveQuestionsByQuiz(_ context.Context, quizID uuid.UUID) ([]sqlcgen.Question, error) {
	var out []sqlcgen.Question
	for _, q := range m.questions {
		if q.QuizID == quizID && q.DeletedAt == nil {
			out = append(out, q)
		}
	}
	return out, nil
}

func (m *memQuizRepo) CountActiveQuestionsByQuiz(_ context.Context, quizID uuid.UUID) (int64, error) {
	var count int64
	for _, q := range m.questions {
		if q.QuizID == quizID && q.DeletedAt == nil {
			count++
		}
	}
	return count, nil
}

func (m *memQuizRepo) NextQuestionOrderIndex(_ context.Context, quizID uuid.UUID) (int32, error) {
	c, _ := m.CountActiveQuestionsByQuiz(context.Background(), quizID)
	return int32(c), nil
}

func (m *memQuizRepo) CreateQuestion(_ context.Context, arg sqlcgen.CreateQuestionParams) (sqlcgen.Question, error) {
	q := sqlcgen.Question{ID: arg.ID, QuizID: arg.QuizID, TopicID: arg.TopicID, Type: arg.Type, Content: arg.Content, AnswerSchema: arg.AnswerSchema, Settings: arg.Settings, Explanation: arg.Explanation, OrderIndex: arg.OrderIndex, CreatedAt: arg.CreatedAt, UpdatedAt: arg.UpdatedAt}
	m.questions[q.ID] = q
	return q, nil
}

func (m *memQuizRepo) GetActiveQuestionByID(_ context.Context, arg sqlcgen.GetActiveQuestionByIDParams) (sqlcgen.Question, error) {
	q, ok := m.questions[arg.ID]
	if !ok || q.QuizID != arg.QuizID {
		return sqlcgen.Question{}, apperr.NotFound(nil)
	}
	return q, nil
}

func (m *memQuizRepo) GetActiveQuestionOnlyByID(_ context.Context, id uuid.UUID) (sqlcgen.Question, error) {
	q, ok := m.questions[id]
	if !ok {
		return sqlcgen.Question{}, apperr.NotFound(nil)
	}
	return q, nil
}

func (m *memQuizRepo) UpdateQuestion(_ context.Context, arg sqlcgen.UpdateQuestionParams) (sqlcgen.Question, error) {
	q := m.questions[arg.ID]
	q.Content = arg.Content
	q.AnswerSchema = arg.AnswerSchema
	m.questions[arg.ID] = q
	return q, nil
}

func (m *memQuizRepo) SoftDeleteQuestion(_ context.Context, arg sqlcgen.SoftDeleteQuestionParams) (int64, error) {
	delete(m.questions, arg.ID)
	return 1, nil
}

func (m *memQuizRepo) UpdateQuestionOrderIndex(_ context.Context, arg sqlcgen.UpdateQuestionOrderIndexParams) (int64, error) {
	q := m.questions[arg.ID]
	q.OrderIndex = arg.OrderIndex
	m.questions[arg.ID] = q
	return 1, nil
}

func (m *memQuizRepo) LoadQuizSource(_ context.Context, quizID uuid.UUID, _ *uuid.UUID) (contracts.QuizSource, error) {
	meta := m.quizzes[quizID]
	return contracts.QuizSource{ID: meta.ID, OwnerID: meta.OwnerID, Title: meta.Title, Visibility: meta.Visibility, Status: meta.Status}, nil
}

func TestQuizServiceUnit_PublishGateCloneAndSourceReader(t *testing.T) {
	repo := newMemQuizRepo()
	clk := clock.NewFixed(time.Date(2026, 12, 2, 11, 0, 0, 0, time.UTC))
	svc := quiz.NewServiceWithRepository(repo, question.NewDefaultRegistry(), clk)

	owner := contracts.Principal{
		UserID:       uuid.New(),
		Role:         contracts.RoleCreator,
		Capabilities: map[string]bool{contracts.CapCreateQuiz: true},
	}
	allowClone := false
	created, err := svc.CreateQuiz(context.Background(), owner, quiz.CreateQuizInput{
		CategorySlug: "study",
		Title:        "Unit Deck",
		Visibility:   quiz.VisibilityPrivate,
		AllowClone:   &allowClone,
	})
	if err != nil {
		t.Fatalf("CreateQuiz error: %v", err)
	}

	// Publishing without questions must return ERR_QUIZ_NOT_PUBLISHABLE.
	if _, err := svc.PublishQuiz(context.Background(), owner, created.ID); apperr.FromError(err).Code != apperr.ErrQuizNotPublishable {
		t.Fatalf("expected ERR_QUIZ_NOT_PUBLISHABLE on empty quiz, got %v", err)
	}

	// Non-owner cannot clone private quiz.
	other := contracts.Principal{UserID: uuid.New(), Role: contracts.RoleCreator}
	if _, err := svc.CloneQuiz(context.Background(), other, created.ID); apperr.FromError(err).Code != apperr.ErrForbidden {
		t.Fatalf("expected forbidden clone on private quiz, got %v", err)
	}

	// Adding valid question allows publishing.
	if _, err := svc.CreateQuestion(context.Background(), owner, created.ID, quiz.QuestionInput{
		Type:         contracts.QuestionTypeTrueFalse,
		Content:      json.RawMessage(`{"text":"2+2=4"}`),
		AnswerSchema: json.RawMessage(`{"correctValue":true}`),
	}); err != nil {
		t.Fatalf("CreateQuestion error: %v", err)
	}
	pub, err := svc.PublishQuiz(context.Background(), owner, created.ID)
	if err != nil || pub.Status != quiz.StatusPublished {
		t.Fatalf("expected published status, got %+v err=%v", pub, err)
	}
}
