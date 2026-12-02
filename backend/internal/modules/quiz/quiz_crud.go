package quiz

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// Service orchestrates quiz catalog queries, editor CRUD, publishing gates, duplication, and preview grading.
type Service struct {
	q      Repository
	engine contracts.QuestionEngine
	clock  clock.Clock
}

// NewService constructs a quiz Service backed by pool, q, engine, and clk.
func NewService(pool *pgxpool.Pool, q *sqlcgen.Queries, engine contracts.QuestionEngine, clk clock.Clock) *Service {
	return NewServiceWithRepository(NewPostgresRepository(pool, q), engine, clk)
}

// NewServiceWithRepository constructs a quiz Service backed by an injected Repository port.
func NewServiceWithRepository(repo Repository, engine contracts.QuestionEngine, clk clock.Clock) *Service {
	if clk == nil {
		clk = clock.RealClock{}
	}
	return &Service{
		q:      repo,
		engine: engine,
		clock:  clk,
	}
}

// CreateQuiz validates category and visibility inputs and creates a new draft quiz owned by actor.
func (s *Service) CreateQuiz(ctx context.Context, actor contracts.Principal, input CreateQuizInput) (QuizSummary, error) {
	if err := ensureCanCreate(actor); err != nil {
		return QuizSummary{}, err
	}
	cat, err := s.resolveCategory(ctx, s.q, input.CategoryID, input.CategorySlug)
	if err != nil {
		return QuizSummary{}, err
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return QuizSummary{}, apperr.Validation(map[string]any{"field": "title", "reason": "required"})
	}
	visibility, err := normalizeVisibility(input.Visibility)
	if err != nil {
		return QuizSummary{}, err
	}
	allowClone := true
	if input.AllowClone != nil {
		allowClone = *input.AllowClone
	}
	tagsBytes := encodeTags(input.Tags)
	rulesBytes, err := normalizeRulesInput(input.DefaultRules)
	if err != nil {
		return QuizSummary{}, err
	}

	now := s.clock.Now().UTC()
	ownerID := actor.UserID
	createdRow, err := s.q.CreateQuizWithUniqueSlug(ctx, sqlcgen.CreateQuizParams{
		ID:           uuid.New(),
		OwnerID:      &ownerID,
		CategoryID:   cat.ID,
		Slug:         slugify(title),
		Title:        title,
		Description:  strings.TrimSpace(input.Description),
		Tags:         tagsBytes,
		Visibility:   visibility,
		AllowClone:   allowClone,
		DefaultRules: rulesBytes,
		Status:       StatusDraft,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		return QuizSummary{}, err
	}

	return s.loadSummaryByID(ctx, createdRow.ID)
}

// UpdateQuiz updates editable metadata on an existing quiz owned by actor (or moderated by admin).
func (s *Service) UpdateQuiz(ctx context.Context, actor contracts.Principal, quizID uuid.UUID, input UpdateQuizInput) (QuizSummary, error) {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return QuizSummary{}, err
	}
	if err := ensureEditorAccess(actor, meta.OwnerID); err != nil {
		return QuizSummary{}, err
	}

	catID := meta.CategoryID
	if input.CategoryID != nil || strings.TrimSpace(input.CategorySlug) != "" {
		cat, err := s.resolveCategory(ctx, s.q, input.CategoryID, input.CategorySlug)
		if err != nil {
			return QuizSummary{}, err
		}
		catID = cat.ID
	}

	title := strings.TrimSpace(input.Title)
	if title == "" {
		return QuizSummary{}, apperr.Validation(map[string]any{"field": "title", "reason": "required"})
	}
	visibility := meta.Visibility
	if strings.TrimSpace(input.Visibility) != "" {
		v, err := normalizeVisibility(input.Visibility)
		if err != nil {
			return QuizSummary{}, err
		}
		visibility = v
	}
	allowClone := meta.AllowClone
	if input.AllowClone != nil {
		allowClone = *input.AllowClone
	}
	rulesBytes := normalizeJSONObject(meta.DefaultRules)
	if len(bytes.TrimSpace(input.DefaultRules)) > 0 {
		rulesBytes, err = normalizeRulesInput(input.DefaultRules)
		if err != nil {
			return QuizSummary{}, err
		}
	}

	_, err = s.q.UpdateQuiz(ctx, sqlcgen.UpdateQuizParams{
		ID:           quizID,
		CategoryID:   catID,
		Title:        title,
		Description:  strings.TrimSpace(input.Description),
		Tags:         encodeTags(input.Tags),
		Visibility:   visibility,
		AllowClone:   allowClone,
		DefaultRules: rulesBytes,
		UpdatedAt:    s.clock.Now().UTC(),
	})
	if err != nil {
		return QuizSummary{}, apperr.Internal(err)
	}
	return s.loadSummaryByID(ctx, quizID)
}

// DeleteQuiz permanently removes a quiz owned by actor or moderated by admin.
func (s *Service) DeleteQuiz(ctx context.Context, actor contracts.Principal, quizID uuid.UUID) error {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return err
	}
	if err := ensureEditorAccess(actor, meta.OwnerID); err != nil {
		return err
	}
	deleted, err := s.q.DeleteQuiz(ctx, quizID)
	if err != nil {
		return apperr.Internal(err)
	}
	if deleted == 0 {
		return apperr.NotFound(map[string]any{"resource": "quiz"})
	}
	return nil
}

// PublishQuiz transitions a quiz to published after verifying at least one valid active question exists.
func (s *Service) PublishQuiz(ctx context.Context, actor contracts.Principal, quizID uuid.UUID) (QuizSummary, error) {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return QuizSummary{}, err
	}
	if err := ensureEditorAccess(actor, meta.OwnerID); err != nil {
		return QuizSummary{}, err
	}

	questions, err := s.q.ListActiveQuestionsByQuiz(ctx, quizID)
	if err != nil {
		return QuizSummary{}, apperr.Internal(err)
	}
	if len(questions) == 0 {
		return QuizSummary{}, apperr.New(apperr.ErrQuizNotPublishable, http.StatusBadRequest, map[string]any{
			"reason":        "no_active_questions",
			"questionCount": 0,
		})
	}
	for _, qrow := range questions {
		if err := s.engine.ValidateDefinition(qrow.Type, qrow.Content, qrow.AnswerSchema); err != nil {
			return QuizSummary{}, apperr.Wrap(err, apperr.ErrQuizNotPublishable, http.StatusBadRequest, map[string]any{
				"reason":     "invalid_question",
				"questionId": qrow.ID.String(),
			})
		}
	}

	if _, err := s.q.SetQuizStatus(ctx, sqlcgen.SetQuizStatusParams{
		ID:        quizID,
		Status:    StatusPublished,
		UpdatedAt: s.clock.Now().UTC(),
	}); err != nil {
		return QuizSummary{}, apperr.Internal(err)
	}
	return s.loadSummaryByID(ctx, quizID)
}

// DuplicateQuiz clones a quiz, its topics, and non-deleted questions into a new draft owned by actor.
func (s *Service) DuplicateQuiz(ctx context.Context, actor contracts.Principal, sourceQuizID uuid.UUID) (QuizSummary, error) {
	return s.CloneQuiz(ctx, actor, sourceQuizID)
}

// CloneQuiz aliases DuplicateQuiz to clone an authorized source quiz into a new private draft owned by actor.
func (s *Service) CloneQuiz(ctx context.Context, actor contracts.Principal, sourceQuizID uuid.UUID) (QuizSummary, error) {
	if err := ensureCanCreate(actor); err != nil {
		return QuizSummary{}, err
	}

	sourceMeta, err := s.getQuizMeta(ctx, sourceQuizID)
	if err != nil {
		return QuizSummary{}, err
	}

	isOwner := sourceMeta.OwnerID != nil && *sourceMeta.OwnerID == actor.UserID
	if actor.Role != contracts.RoleAdmin && !isOwner {
		if sourceMeta.Visibility != VisibilityPublic || sourceMeta.Status != StatusPublished {
			return QuizSummary{}, apperr.Forbidden("", nil)
		}
		if !sourceMeta.AllowClone {
			return QuizSummary{}, apperr.Forbidden(apperr.ErrQuizCloneDisabled, nil)
		}
	}

	topics, err := s.q.ListQuizTopics(ctx, sourceQuizID)
	if err != nil {
		return QuizSummary{}, apperr.Internal(err)
	}
	questions, err := s.q.ListActiveQuestionsByQuiz(ctx, sourceQuizID)
	if err != nil {
		return QuizSummary{}, apperr.Internal(err)
	}

	newQuizID := uuid.New()
	if err := s.q.WithTx(ctx, func(qtx Repository) error {
		now := s.clock.Now().UTC()
		ownerID := actor.UserID

		if _, err := qtx.CreateQuizWithUniqueSlug(ctx, sqlcgen.CreateQuizParams{
			ID:           newQuizID,
			OwnerID:      &ownerID,
			CategoryID:   sourceMeta.CategoryID,
			Slug:         slugify(sourceMeta.Slug + "-copy-" + randomHexShort()),
			Title:        sourceMeta.Title + " (Copy)",
			Description:  sourceMeta.Description,
			Tags:         sourceMeta.Tags,
			Visibility:   VisibilityPrivate,
			AllowClone:   sourceMeta.AllowClone,
			DefaultRules: normalizeJSONObject(sourceMeta.DefaultRules),
			Status:       StatusDraft,
			CreatedAt:    now,
			UpdatedAt:    now,
		}); err != nil {
			return err
		}

		topicIDMap := make(map[uuid.UUID]uuid.UUID, len(topics))
		for i, t := range topics {
			newTopicID := uuid.New()
			if _, err := qtx.CreateQuizTopic(ctx, sqlcgen.CreateQuizTopicParams{
				ID:          newTopicID,
				QuizID:      newQuizID,
				OrderIndex:  int32(i),
				Title:       t.Title,
				Description: t.Description,
				CreatedAt:   now,
			}); err != nil {
				return apperr.Internal(err)
			}
			topicIDMap[t.ID] = newTopicID
		}

		for i, qrow := range questions {
			var mappedTopic *uuid.UUID
			if qrow.TopicID != nil {
				if targetID, ok := topicIDMap[*qrow.TopicID]; ok {
					tid := targetID
					mappedTopic = &tid
				}
			}
			if _, err := qtx.CreateQuestion(ctx, sqlcgen.CreateQuestionParams{
				ID:           uuid.New(),
				QuizID:       newQuizID,
				TopicID:      mappedTopic,
				Type:         qrow.Type,
				Content:      qrow.Content,
				AnswerSchema: qrow.AnswerSchema,
				Settings:     normalizeJSONObject(qrow.Settings),
				Explanation:  qrow.Explanation,
				OrderIndex:   int32(i),
				CreatedAt:    now,
				UpdatedAt:    now,
			}); err != nil {
				return apperr.Internal(err)
			}
		}
		return nil
	}); err != nil {
		return QuizSummary{}, err
	}

	return s.loadSummaryByID(ctx, newQuizID)
}

func (s *Service) resolveCategory(ctx context.Context, q Repository, catID *uuid.UUID, catSlug string) (sqlcgen.QuizCategory, error) {
	if catID != nil && *catID != uuid.Nil {
		cat, err := q.GetQuizCategoryByID(ctx, *catID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return sqlcgen.QuizCategory{}, apperr.NotFound(map[string]any{"resource": "quiz_category"})
			}
			return sqlcgen.QuizCategory{}, apperr.Internal(err)
		}
		if !cat.IsActive {
			return sqlcgen.QuizCategory{}, apperr.Validation(map[string]any{"field": "categoryId", "reason": "inactive"})
		}
		return cat, nil
	}
	slug := strings.TrimSpace(catSlug)
	if slug == "" {
		return sqlcgen.QuizCategory{}, apperr.Validation(map[string]any{"field": "categorySlug", "reason": "required"})
	}
	cat, err := q.GetQuizCategoryBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlcgen.QuizCategory{}, apperr.NotFound(map[string]any{"resource": "quiz_category"})
		}
		return sqlcgen.QuizCategory{}, apperr.Internal(err)
	}
	return cat, nil
}

func ensureCanCreate(actor contracts.Principal) error {
	if actor.Role == contracts.RoleAdmin || actor.Capabilities[contracts.CapCreateQuiz] {
		return nil
	}
	return apperr.Forbidden("", nil)
}

func ensureEditorAccess(actor contracts.Principal, ownerID *uuid.UUID) error {
	if actor.Role == contracts.RoleAdmin {
		return nil
	}
	if !actor.Capabilities[contracts.CapCreateQuiz] {
		return apperr.Forbidden("", nil)
	}
	if ownerID != nil && *ownerID == actor.UserID {
		return nil
	}
	return apperr.Forbidden("", nil)
}

func canViewPublic(viewer *contracts.Principal, ownerID *uuid.UUID, visibility, status string) bool {
	if viewer != nil {
		if viewer.Role == contracts.RoleAdmin {
			return true
		}
		if ownerID != nil && *ownerID == viewer.UserID {
			return true
		}
	}
	return status == StatusPublished && (visibility == VisibilityPublic || visibility == VisibilityUnlisted)
}

func normalizeVisibility(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return VisibilityPrivate, nil
	}
	switch v {
	case VisibilityPublic, VisibilityUnlisted, VisibilityPrivate:
		return v, nil
	default:
		return "", apperr.Validation(map[string]any{"field": "visibility", "reason": "unsupported"})
	}
}
