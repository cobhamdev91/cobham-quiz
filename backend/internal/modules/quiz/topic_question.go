package quiz

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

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
	s.touchQuizUpdatedAtBestEffort(ctx, quizID, now)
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
	s.touchQuizUpdatedAtBestEffort(ctx, quizID, s.clock.Now().UTC())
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
	s.touchQuizUpdatedAtBestEffort(ctx, quizID, s.clock.Now().UTC())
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
	s.touchQuizUpdatedAtBestEffort(ctx, quizID, now)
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
	s.touchQuizUpdatedAtBestEffort(ctx, quizID, now)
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
	return s.q.WithTx(ctx, func(qtx Repository) error {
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
		return nil
	})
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

	if err := s.q.WithTx(ctx, func(qtx Repository) error {
		now := s.clock.Now().UTC()
		for idx, qid := range orderedIDs {
			if _, err := qtx.UpdateQuestionOrderIndex(ctx, sqlcgen.UpdateQuestionOrderIndexParams{
				ID:         qid,
				QuizID:     quizID,
				OrderIndex: int32(idx),
				UpdatedAt:  now,
			}); err != nil {
				return apperr.Internal(err)
			}
		}
		if err := qtx.TouchQuizUpdatedAt(ctx, sqlcgen.TouchQuizUpdatedAtParams{ID: quizID, UpdatedAt: now}); err != nil {
			return apperr.Internal(err)
		}
		return nil
	}); err != nil {
		return nil, err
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

func (s *Service) touchQuizUpdatedAtBestEffort(ctx context.Context, quizID uuid.UUID, updatedAt time.Time) {
	if err := s.q.TouchQuizUpdatedAt(ctx, sqlcgen.TouchQuizUpdatedAtParams{ID: quizID, UpdatedAt: updatedAt}); err != nil {
		slog.Warn("touch quiz updated_at failed", "quiz_id", quizID.String(), "error", err)
	}
}
