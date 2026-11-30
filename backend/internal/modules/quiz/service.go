package quiz

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/unicode/norm"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// Service orchestrates quiz catalog queries, editor CRUD, publishing gates, duplication, and preview grading.
type Service struct {
	pool   *pgxpool.Pool
	q      *sqlcgen.Queries
	engine contracts.QuestionEngine
	clock  clock.Clock
}

// NewService constructs a quiz Service backed by pool, q, engine, and clk.
func NewService(pool *pgxpool.Pool, q *sqlcgen.Queries, engine contracts.QuestionEngine, clk clock.Clock) *Service {
	if clk == nil {
		clk = clock.RealClock{}
	}
	return &Service{
		pool:   pool,
		q:      q,
		engine: engine,
		clock:  clk,
	}
}

// ListQuizzes returns filtered quizzes respecting public discovery rules and owner/admin scoping.
func (s *Service) ListQuizzes(ctx context.Context, viewer *contracts.Principal, filter ListQuizzesFilter) (QuizListResult, error) {
	if filter.MineOnly && viewer == nil {
		return QuizListResult{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}

	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	var viewerID *uuid.UUID
	includeAll := false
	ownerFilter := filter.OwnerID

	if filter.MineOnly && viewer != nil {
		uid := viewer.UserID
		viewerID = &uid
		ownerFilter = &uid
	} else if viewer != nil {
		uid := viewer.UserID
		if filter.OwnerID != nil && *filter.OwnerID == uid {
			viewerID = &uid
		}
		if viewer.Role == contracts.RoleAdmin && (filter.Status != "" || filter.Visibility != "" || filter.OwnerID != nil) {
			includeAll = true
		}
	}

	// Unauthenticated or non-privileged discovery stays constrained to public + published quizzes.
	visibility := strings.TrimSpace(filter.Visibility)
	status := strings.TrimSpace(filter.Status)
	if !includeAll && !filter.MineOnly && (viewerID == nil || ownerFilter == nil || *ownerFilter != *viewerID) {
		visibility = VisibilityPublic
		status = StatusPublished
	}

	total, err := s.q.CountQuizzesFiltered(ctx, sqlcgen.CountQuizzesFilteredParams{
		IncludeAll:   includeAll,
		ViewerID:     viewerID,
		OwnerID:      ownerFilter,
		CategorySlug: strings.TrimSpace(filter.CategorySlug),
		Tag:          strings.TrimSpace(filter.Tag),
		Search:       strings.TrimSpace(filter.Search),
		Visibility:   visibility,
		Status:       status,
	})
	if err != nil {
		return QuizListResult{}, apperr.Internal(err)
	}

	rows, err := s.q.ListQuizzesFiltered(ctx, sqlcgen.ListQuizzesFilteredParams{
		IncludeAll:   includeAll,
		ViewerID:     viewerID,
		OwnerID:      ownerFilter,
		CategorySlug: strings.TrimSpace(filter.CategorySlug),
		Tag:          strings.TrimSpace(filter.Tag),
		Search:       strings.TrimSpace(filter.Search),
		Visibility:   visibility,
		Status:       status,
		LimitRows:    limit,
		OffsetRows:   offset,
	})
	if err != nil {
		return QuizListResult{}, apperr.Internal(err)
	}

	out := make([]QuizSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, QuizSummary{
			ID:            r.ID,
			OwnerID:       r.OwnerID,
			OwnerUsername: r.OwnerUsername,
			CategoryID:    r.CategoryID,
			CategorySlug:  r.CategorySlug,
			CategoryName:  r.CategoryName,
			Slug:          r.Slug,
			Title:         r.Title,
			Description:   r.Description,
			Tags:          decodeTags(r.Tags),
			Visibility:    r.Visibility,
			AllowClone:    r.AllowClone,
			DefaultRules:  normalizeJSONObject(r.DefaultRules),
			Status:        r.Status,
			TopicCount:    r.TopicCount,
			QuestionCount: r.QuestionCount,
			CreatedAt:     r.CreatedAt,
			UpdatedAt:     r.UpdatedAt,
		})
	}

	return QuizListResult{
		Quizzes: out,
		Total:   total,
		Limit:   limit,
		Offset:  offset,
	}, nil
}

// GetQuizPublic returns quiz metadata, topics, and answer-stripped public questions for authorized viewers.
func (s *Service) GetQuizPublic(ctx context.Context, viewer *contracts.Principal, quizID uuid.UUID) (PublicQuizDetail, error) {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return PublicQuizDetail{}, err
	}
	if !canViewPublic(viewer, meta.OwnerID, meta.Visibility, meta.Status) {
		return PublicQuizDetail{}, apperr.Forbidden("", nil)
	}

	topics, err := s.listTopics(ctx, s.q, quizID)
	if err != nil {
		return PublicQuizDetail{}, err
	}
	rawQuestions, err := s.q.ListActiveQuestionsByQuiz(ctx, quizID)
	if err != nil {
		return PublicQuizDetail{}, apperr.Internal(err)
	}

	questions := make([]PublicQuestion, 0, len(rawQuestions))
	for _, qrow := range rawQuestions {
		payload, err := s.engine.BuildPublicPayload(qrow.Type, qrow.Content, 0, false)
		if err != nil {
			return PublicQuizDetail{}, err
		}
		questions = append(questions, PublicQuestion{
			ID:         qrow.ID,
			QuizID:     qrow.QuizID,
			TopicID:    qrow.TopicID,
			Type:       qrow.Type,
			Content:    payload,
			Settings:   decodeQuestionSettings(qrow.Settings),
			OrderIndex: qrow.OrderIndex,
		})
	}

	summary := metaToSummary(meta, int64(len(topics)), int64(len(questions)))
	return PublicQuizDetail{
		QuizSummary: summary,
		Topics:      topics,
		Questions:   questions,
	}, nil
}

// GetQuizForEditor returns full editable quiz data including answerSchema and explanations for the owner or an admin.
func (s *Service) GetQuizForEditor(ctx context.Context, actor contracts.Principal, quizID uuid.UUID) (EditorQuizDetail, error) {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return EditorQuizDetail{}, err
	}
	if err := ensureEditorAccess(actor, meta.OwnerID); err != nil {
		return EditorQuizDetail{}, err
	}

	topics, err := s.listTopics(ctx, s.q, quizID)
	if err != nil {
		return EditorQuizDetail{}, err
	}
	rawQuestions, err := s.q.ListActiveQuestionsByQuiz(ctx, quizID)
	if err != nil {
		return EditorQuizDetail{}, apperr.Internal(err)
	}

	questions := make([]EditorQuestion, 0, len(rawQuestions))
	for _, qrow := range rawQuestions {
		questions = append(questions, editorQuestionFromRow(qrow))
	}

	return EditorQuizDetail{
		QuizSummary: metaToSummary(meta, int64(len(topics)), int64(len(questions))),
		Topics:      topics,
		Questions:   questions,
	}, nil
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
	createdRow, err := s.insertQuizWithUniqueSlug(ctx, nil, s.q, sqlcgen.CreateQuizParams{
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

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return QuizSummary{}, apperr.Internal(err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	qtx := s.q.WithTx(tx)
	now := s.clock.Now().UTC()
	ownerID := actor.UserID
	newQuizID := uuid.New()

	if _, err := s.insertQuizWithUniqueSlug(ctx, tx, qtx, sqlcgen.CreateQuizParams{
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
		return QuizSummary{}, err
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
			return QuizSummary{}, apperr.Internal(err)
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
			return QuizSummary{}, apperr.Internal(err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return QuizSummary{}, apperr.Internal(err)
	}
	return s.loadSummaryByID(ctx, newQuizID)
}

// CreateTopic adds a new ordered topic section to a quiz.
func (s *Service) CreateTopic(ctx context.Context, actor contracts.Principal, quizID uuid.UUID, input TopicInput) (QuizTopic, error) {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return QuizTopic{}, err
	}
	if err := ensureEditorAccess(actor, meta.OwnerID); err != nil {
		return QuizTopic{}, err
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return QuizTopic{}, apperr.Validation(map[string]any{"field": "title", "reason": "required"})
	}

	nextOrder, err := s.q.NextTopicOrderIndex(ctx, quizID)
	if err != nil {
		return QuizTopic{}, apperr.Internal(err)
	}
	now := s.clock.Now().UTC()
	row, err := s.q.CreateQuizTopic(ctx, sqlcgen.CreateQuizTopicParams{
		ID:          uuid.New(),
		QuizID:      quizID,
		OrderIndex:  nextOrder,
		Title:       title,
		Description: strings.TrimSpace(input.Description),
		CreatedAt:   now,
	})
	if err != nil {
		return QuizTopic{}, apperr.Internal(err)
	}
	_ = s.q.TouchQuizUpdatedAt(ctx, sqlcgen.TouchQuizUpdatedAtParams{ID: quizID, UpdatedAt: now})
	return topicFromRow(row), nil
}

// UpdateTopic updates a topic title and description within quizID.
func (s *Service) UpdateTopic(ctx context.Context, actor contracts.Principal, quizID, topicID uuid.UUID, input TopicInput) (QuizTopic, error) {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return QuizTopic{}, err
	}
	if err := ensureEditorAccess(actor, meta.OwnerID); err != nil {
		return QuizTopic{}, err
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return QuizTopic{}, apperr.Validation(map[string]any{"field": "title", "reason": "required"})
	}

	row, err := s.q.UpdateQuizTopic(ctx, sqlcgen.UpdateQuizTopicParams{
		ID:          topicID,
		QuizID:      quizID,
		Title:       title,
		Description: strings.TrimSpace(input.Description),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return QuizTopic{}, apperr.NotFound(map[string]any{"resource": "quiz_topic"})
		}
		return QuizTopic{}, apperr.Internal(err)
	}
	_ = s.q.TouchQuizUpdatedAt(ctx, sqlcgen.TouchQuizUpdatedAtParams{ID: quizID, UpdatedAt: s.clock.Now().UTC()})
	return topicFromRow(row), nil
}

// DeleteTopic deletes a topic from quizID, preserving questions with topic_id set to NULL.
func (s *Service) DeleteTopic(ctx context.Context, actor contracts.Principal, quizID, topicID uuid.UUID) error {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return err
	}
	if err := ensureEditorAccess(actor, meta.OwnerID); err != nil {
		return err
	}
	deleted, err := s.q.DeleteQuizTopic(ctx, sqlcgen.DeleteQuizTopicParams{ID: topicID, QuizID: quizID})
	if err != nil {
		return apperr.Internal(err)
	}
	if deleted == 0 {
		return apperr.NotFound(map[string]any{"resource": "quiz_topic"})
	}
	_ = s.q.TouchQuizUpdatedAt(ctx, sqlcgen.TouchQuizUpdatedAtParams{ID: quizID, UpdatedAt: s.clock.Now().UTC()})
	return nil
}

// CreateQuestion validates question content/answerSchema through QuestionEngine and inserts it into quizID.
func (s *Service) CreateQuestion(ctx context.Context, actor contracts.Principal, quizID uuid.UUID, input QuestionInput) (EditorQuestion, error) {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return EditorQuestion{}, err
	}
	if err := ensureEditorAccess(actor, meta.OwnerID); err != nil {
		return EditorQuestion{}, err
	}
	if err := s.validateTopicMembership(ctx, quizID, input.TopicID); err != nil {
		return EditorQuestion{}, err
	}
	if err := s.engine.ValidateDefinition(input.Type, input.Content, input.AnswerSchema); err != nil {
		return EditorQuestion{}, err
	}

	nextOrder, err := s.q.NextQuestionOrderIndex(ctx, quizID)
	if err != nil {
		return EditorQuestion{}, apperr.Internal(err)
	}
	settingsBytes, err := json.Marshal(normalizeQuestionSettings(input.Settings))
	if err != nil {
		return EditorQuestion{}, apperr.Internal(err)
	}
	now := s.clock.Now().UTC()

	row, err := s.q.CreateQuestion(ctx, sqlcgen.CreateQuestionParams{
		ID:           uuid.New(),
		QuizID:       quizID,
		TopicID:      input.TopicID,
		Type:         input.Type,
		Content:      input.Content,
		AnswerSchema: input.AnswerSchema,
		Settings:     settingsBytes,
		Explanation:  strings.TrimSpace(input.Explanation),
		OrderIndex:   nextOrder,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		return EditorQuestion{}, apperr.Internal(err)
	}
	_ = s.q.TouchQuizUpdatedAt(ctx, sqlcgen.TouchQuizUpdatedAtParams{ID: quizID, UpdatedAt: now})
	return editorQuestionFromRow(row), nil
}

// UpdateQuestion validates updated definition via QuestionEngine and saves changes in PostgreSQL.
func (s *Service) UpdateQuestion(ctx context.Context, actor contracts.Principal, quizID, questionID uuid.UUID, input QuestionInput) (EditorQuestion, error) {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return EditorQuestion{}, err
	}
	if err := ensureEditorAccess(actor, meta.OwnerID); err != nil {
		return EditorQuestion{}, err
	}
	if err := s.validateTopicMembership(ctx, quizID, input.TopicID); err != nil {
		return EditorQuestion{}, err
	}
	if err := s.engine.ValidateDefinition(input.Type, input.Content, input.AnswerSchema); err != nil {
		return EditorQuestion{}, err
	}

	settingsBytes, err := json.Marshal(normalizeQuestionSettings(input.Settings))
	if err != nil {
		return EditorQuestion{}, apperr.Internal(err)
	}
	now := s.clock.Now().UTC()

	row, err := s.q.UpdateQuestion(ctx, sqlcgen.UpdateQuestionParams{
		ID:           questionID,
		QuizID:       quizID,
		TopicID:      input.TopicID,
		Type:         input.Type,
		Content:      input.Content,
		AnswerSchema: input.AnswerSchema,
		Settings:     settingsBytes,
		Explanation:  strings.TrimSpace(input.Explanation),
		UpdatedAt:    now,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return EditorQuestion{}, apperr.NotFound(map[string]any{"resource": "question"})
		}
		return EditorQuestion{}, apperr.Internal(err)
	}
	_ = s.q.TouchQuizUpdatedAt(ctx, sqlcgen.TouchQuizUpdatedAtParams{ID: quizID, UpdatedAt: now})
	return editorQuestionFromRow(row), nil
}

// UpdateQuestionByID resolves the parent quiz for questionID and delegates to UpdateQuestion.
func (s *Service) UpdateQuestionByID(ctx context.Context, actor contracts.Principal, questionID uuid.UUID, input QuestionInput) (EditorQuestion, error) {
	row, err := s.q.GetActiveQuestionOnlyByID(ctx, questionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return EditorQuestion{}, apperr.NotFound(map[string]any{"resource": "question"})
		}
		return EditorQuestion{}, apperr.Internal(err)
	}
	return s.UpdateQuestion(ctx, actor, row.QuizID, questionID, input)
}

// DeleteQuestion soft-deletes a question and reverts published quizzes with zero remaining questions back to draft.
func (s *Service) DeleteQuestion(ctx context.Context, actor contracts.Principal, quizID, questionID uuid.UUID) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return apperr.Internal(err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	qtx := s.q.WithTx(tx)
	meta, err := qtx.GetQuizMetaByID(ctx, quizID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound(map[string]any{"resource": "quiz"})
		}
		return apperr.Internal(err)
	}
	if err := ensureEditorAccess(actor, meta.OwnerID); err != nil {
		return err
	}

	now := s.clock.Now().UTC()
	deleted, err := qtx.SoftDeleteQuestion(ctx, sqlcgen.SoftDeleteQuestionParams{
		ID:        questionID,
		QuizID:    quizID,
		DeletedAt: &now,
	})
	if err != nil {
		return apperr.Internal(err)
	}
	if deleted == 0 {
		return apperr.NotFound(map[string]any{"resource": "question"})
	}

	remaining, err := qtx.CountActiveQuestionsByQuiz(ctx, quizID)
	if err != nil {
		return apperr.Internal(err)
	}
	if remaining == 0 && meta.Status == StatusPublished {
		if _, err := qtx.SetQuizStatus(ctx, sqlcgen.SetQuizStatusParams{
			ID:        quizID,
			Status:    StatusDraft,
			UpdatedAt: now,
		}); err != nil {
			return apperr.Internal(err)
		}
	} else {
		if err := qtx.TouchQuizUpdatedAt(ctx, sqlcgen.TouchQuizUpdatedAtParams{ID: quizID, UpdatedAt: now}); err != nil {
			return apperr.Internal(err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// DeleteQuestionByID resolves the parent quiz for questionID and delegates to DeleteQuestion.
func (s *Service) DeleteQuestionByID(ctx context.Context, actor contracts.Principal, questionID uuid.UUID) error {
	row, err := s.q.GetActiveQuestionOnlyByID(ctx, questionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound(map[string]any{"resource": "question"})
		}
		return apperr.Internal(err)
	}
	return s.DeleteQuestion(ctx, actor, row.QuizID, questionID)
}

// ReorderQuestions updates dense order_index positions [0..N-1] for all active questions of quizID.
func (s *Service) ReorderQuestions(ctx context.Context, actor contracts.Principal, quizID uuid.UUID, orderedIDs []uuid.UUID) ([]EditorQuestion, error) {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return nil, err
	}
	if err := ensureEditorAccess(actor, meta.OwnerID); err != nil {
		return nil, err
	}

	active, err := s.q.ListActiveQuestionsByQuiz(ctx, quizID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if len(orderedIDs) != len(active) {
		return nil, apperr.Validation(map[string]any{"field": "questionIds", "reason": "length_mismatch"})
	}

	activeSet := make(map[uuid.UUID]struct{}, len(active))
	for _, qrow := range active {
		activeSet[qrow.ID] = struct{}{}
	}
	seen := make(map[uuid.UUID]struct{}, len(orderedIDs))
	for _, id := range orderedIDs {
		if _, ok := activeSet[id]; !ok {
			return nil, apperr.Validation(map[string]any{"field": "questionIds", "reason": "unknown_question"})
		}
		if _, dup := seen[id]; dup {
			return nil, apperr.Validation(map[string]any{"field": "questionIds", "reason": "duplicate"})
		}
		seen[id] = struct{}{}
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	qtx := s.q.WithTx(tx)
	now := s.clock.Now().UTC()
	for idx, qid := range orderedIDs {
		if _, err := qtx.UpdateQuestionOrderIndex(ctx, sqlcgen.UpdateQuestionOrderIndexParams{
			ID:         qid,
			QuizID:     quizID,
			OrderIndex: int32(idx),
			UpdatedAt:  now,
		}); err != nil {
			return nil, apperr.Internal(err)
		}
	}
	if err := qtx.TouchQuizUpdatedAt(ctx, sqlcgen.TouchQuizUpdatedAtParams{ID: quizID, UpdatedAt: now}); err != nil {
		return nil, apperr.Internal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperr.Internal(err)
	}

	updatedRows, err := s.q.ListActiveQuestionsByQuiz(ctx, quizID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	out := make([]EditorQuestion, 0, len(updatedRows))
	for _, row := range updatedRows {
		out = append(out, editorQuestionFromRow(row))
	}
	return out, nil
}

// EvaluatePreview dry-run evaluates a learner answer for an owner or admin in Quiz Builder preview mode.
func (s *Service) EvaluatePreview(ctx context.Context, actor contracts.Principal, quizID uuid.UUID, input PreviewEvaluationInput) (PreviewEvaluationResult, error) {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return PreviewEvaluationResult{}, err
	}
	if err := ensureEditorAccess(actor, meta.OwnerID); err != nil {
		return PreviewEvaluationResult{}, err
	}

	qrow, err := s.q.GetActiveQuestionByID(ctx, sqlcgen.GetActiveQuestionByIDParams{
		ID:     input.QuestionID,
		QuizID: quizID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PreviewEvaluationResult{}, apperr.NotFound(map[string]any{"resource": "question"})
		}
		return PreviewEvaluationResult{}, apperr.Internal(err)
	}

	settings := decodeQuestionSettings(qrow.Settings)
	evalRes, err := s.engine.Evaluate(qrow.Type, qrow.AnswerSchema, settings, input.Submission)
	if err != nil {
		return PreviewEvaluationResult{}, err
	}

	return PreviewEvaluationResult{
		QuestionID:   qrow.ID,
		Evaluation:   evalRes,
		Explanation:  qrow.Explanation,
		AnswerSchema: qrow.AnswerSchema,
	}, nil
}

func (s *Service) getQuizMeta(ctx context.Context, quizID uuid.UUID) (sqlcgen.GetQuizMetaByIDRow, error) {
	meta, err := s.q.GetQuizMetaByID(ctx, quizID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlcgen.GetQuizMetaByIDRow{}, apperr.NotFound(map[string]any{"resource": "quiz"})
		}
		return sqlcgen.GetQuizMetaByIDRow{}, apperr.Internal(err)
	}
	return meta, nil
}

func (s *Service) loadSummaryByID(ctx context.Context, quizID uuid.UUID) (QuizSummary, error) {
	meta, err := s.getQuizMeta(ctx, quizID)
	if err != nil {
		return QuizSummary{}, err
	}
	topics, err := s.q.ListQuizTopics(ctx, quizID)
	if err != nil {
		return QuizSummary{}, apperr.Internal(err)
	}
	qCount, err := s.q.CountActiveQuestionsByQuiz(ctx, quizID)
	if err != nil {
		return QuizSummary{}, apperr.Internal(err)
	}
	return metaToSummary(meta, int64(len(topics)), qCount), nil
}

func (s *Service) listTopics(ctx context.Context, q *sqlcgen.Queries, quizID uuid.UUID) ([]QuizTopic, error) {
	rows, err := q.ListQuizTopics(ctx, quizID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	out := make([]QuizTopic, 0, len(rows))
	for _, r := range rows {
		out = append(out, topicFromRow(r))
	}
	return out, nil
}

func (s *Service) resolveCategory(ctx context.Context, q *sqlcgen.Queries, catID *uuid.UUID, catSlug string) (sqlcgen.QuizCategory, error) {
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

func (s *Service) validateTopicMembership(ctx context.Context, quizID uuid.UUID, topicID *uuid.UUID) error {
	if topicID == nil {
		return nil
	}
	if _, err := s.q.GetQuizTopicByID(ctx, sqlcgen.GetQuizTopicByIDParams{ID: *topicID, QuizID: quizID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Validation(map[string]any{"field": "topicId", "reason": "not_in_quiz"})
		}
		return apperr.Internal(err)
	}
	return nil
}

func (s *Service) insertQuizWithUniqueSlug(ctx context.Context, tx pgx.Tx, q *sqlcgen.Queries, params sqlcgen.CreateQuizParams) (sqlcgen.Quiz, error) {
	base := strings.TrimRight(slugify(params.Slug), "-")
	if base == "" {
		base = "quiz"
	}
	for attempt := 0; attempt < 6; attempt++ {
		if attempt > 0 {
			params.Slug = fmt.Sprintf("%s-%s", base, randomHexShort())
		}
		if tx == nil {
			row, err := q.CreateQuiz(ctx, params)
			if err == nil {
				return row, nil
			}
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				continue
			}
			return sqlcgen.Quiz{}, apperr.Internal(err)
		}

		// Use a savepoint so a 23505 slug collision never aborts the caller transaction.
		sp, err := tx.Begin(ctx)
		if err != nil {
			return sqlcgen.Quiz{}, apperr.Internal(err)
		}
		row, err := q.WithTx(sp).CreateQuiz(ctx, params)
		if err == nil {
			if commitErr := sp.Commit(ctx); commitErr != nil {
				return sqlcgen.Quiz{}, apperr.Internal(commitErr)
			}
			return row, nil
		}
		_ = sp.Rollback(ctx)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			continue
		}
		return sqlcgen.Quiz{}, apperr.Internal(err)
	}
	return sqlcgen.Quiz{}, apperr.Conflict("", map[string]any{"field": "slug", "reason": "collision"})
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

func normalizeQuestionSettings(s contracts.QuestionSettings) contracts.QuestionSettings {
	switch strings.ToLower(strings.TrimSpace(s.Difficulty)) {
	case "easy", "medium", "hard":
		s.Difficulty = strings.ToLower(strings.TrimSpace(s.Difficulty))
	default:
		s.Difficulty = "medium"
	}
	if s.BasePoints <= 0 {
		s.BasePoints = 100
	}
	if s.TimeLimit <= 0 {
		s.TimeLimit = 30
	}
	return s
}

func decodeQuestionSettings(raw []byte) contracts.QuestionSettings {
	var s contracts.QuestionSettings
	_ = json.Unmarshal(raw, &s)
	return normalizeQuestionSettings(s)
}

func normalizeRulesInput(raw json.RawMessage) ([]byte, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []byte("{}"), nil
	}
	var obj map[string]any
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return nil, apperr.Validation(map[string]any{"field": "defaultRules", "reason": "invalid_json"})
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return out, nil
}

func normalizeJSONObject(raw []byte) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return json.RawMessage(`{}`)
	}
	return json.RawMessage(trimmed)
}

func encodeTags(raw []string) []byte {
	seen := make(map[string]struct{}, len(raw))
	clean := make([]string, 0, len(raw))
	for _, t := range raw {
		trimmed := strings.TrimSpace(t)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		clean = append(clean, trimmed)
	}
	out, _ := json.Marshal(clean)
	return out
}

func decodeTags(raw []byte) []string {
	var out []string
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	if out == nil {
		return []string{}
	}
	return out
}

func metaToSummary(m sqlcgen.GetQuizMetaByIDRow, topicCount, questionCount int64) QuizSummary {
	return QuizSummary{
		ID:            m.ID,
		OwnerID:       m.OwnerID,
		OwnerUsername: m.OwnerUsername,
		CategoryID:    m.CategoryID,
		CategorySlug:  m.CategorySlug,
		CategoryName:  m.CategoryName,
		Slug:          m.Slug,
		Title:         m.Title,
		Description:   m.Description,
		Tags:          decodeTags(m.Tags),
		Visibility:    m.Visibility,
		AllowClone:    m.AllowClone,
		DefaultRules:  normalizeJSONObject(m.DefaultRules),
		Status:        m.Status,
		TopicCount:    topicCount,
		QuestionCount: questionCount,
		CreatedAt:     m.CreatedAt,
		UpdatedAt:     m.UpdatedAt,
	}
}

func topicFromRow(r sqlcgen.QuizTopic) QuizTopic {
	return QuizTopic{
		ID:          r.ID,
		QuizID:      r.QuizID,
		OrderIndex:  r.OrderIndex,
		Title:       r.Title,
		Description: r.Description,
		CreatedAt:   r.CreatedAt,
	}
}

func editorQuestionFromRow(r sqlcgen.Question) EditorQuestion {
	return EditorQuestion{
		ID:           r.ID,
		QuizID:       r.QuizID,
		TopicID:      r.TopicID,
		Type:         r.Type,
		Content:      r.Content,
		AnswerSchema: r.AnswerSchema,
		Settings:     decodeQuestionSettings(r.Settings),
		Explanation:  r.Explanation,
		OrderIndex:   r.OrderIndex,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
	}
}

var vietnameseDReplacer = strings.NewReplacer("đ", "d", "Đ", "d")

func slugify(raw string) string {
	decomposed := norm.NFD.String(vietnameseDReplacer.Replace(strings.TrimSpace(raw)))
	var b strings.Builder
	b.Grow(len(decomposed))
	lastHyphen := false

	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		lower := unicode.ToLower(r)
		if (lower >= 'a' && lower <= 'z') || (lower >= '0' && lower <= '9') {
			b.WriteRune(lower)
			lastHyphen = false
		} else if !lastHyphen && b.Len() > 0 {
			b.WriteByte('-')
			lastHyphen = true
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "quiz-" + randomHexShort()
	}
	if len(res) > 64 {
		res = strings.TrimRight(res[:64], "-")
	}
	return res
}

func randomHexShort() string {
	var buf [3]byte
	_, _ = rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}
