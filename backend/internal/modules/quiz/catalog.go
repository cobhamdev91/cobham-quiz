package quiz

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/unicode/norm"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// ListQuizzes returns filtered quizzes respecting public discovery rules and owner/admin scoping.
func (s *Service) ListQuizzes(ctx context.Context, viewer *contracts.Principal, filter ListQuizzesFilter) (QuizListResult, error) {
	if filter.MineOnly && viewer == nil {
		return QuizListResult{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}

	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := max(filter.Offset, 0)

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

func (s *Service) listTopics(ctx context.Context, q Repository, quizID uuid.UUID) ([]QuizTopic, error) {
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

func normalizeQuestionSettings(s contracts.QuestionSettings) contracts.QuestionSettings {
	defaults := question.DefaultSettings()
	switch strings.ToLower(strings.TrimSpace(s.Difficulty)) {
	case contracts.DifficultyEasy, contracts.DifficultyMedium, contracts.DifficultyHard:
		s.Difficulty = strings.ToLower(strings.TrimSpace(s.Difficulty))
	default:
		s.Difficulty = defaults.Difficulty
	}
	if s.BasePoints <= 0 {
		s.BasePoints = defaults.BasePoints
	}
	if s.TimeLimit <= 0 {
		s.TimeLimit = defaults.TimeLimit
	}
	return s
}

func decodeQuestionSettings(raw []byte) contracts.QuestionSettings {
	var s contracts.QuestionSettings
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &s); err != nil {
			slog.Warn("quiz question settings decode failed; using defaults", "error", err)
		}
	}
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
		if err := json.Unmarshal(raw, &out); err != nil {
			slog.Warn("quiz tags decode failed", "error", err)
		}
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
