package quiz

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

type importEnvelope struct {
	SchemaVersion int               `json:"schemaVersion"`
	Title         string            `json:"title"`
	Description   string            `json:"description"`
	CategorySlug  string            `json:"categorySlug"`
	CourseCode    string            `json:"courseCode"`
	CourseTitle   string            `json:"courseTitle"`
	Tags          []string          `json:"tags"`
	Visibility    string            `json:"visibility"`
	AllowClone    *bool             `json:"allowClone"`
	DefaultRules  json.RawMessage   `json:"defaultRules"`
	Topics        []importTopicRaw  `json:"topics"`
	Questions     []json.RawMessage `json:"questions"`
}

type importTopicRaw struct {
	ID          json.RawMessage `json:"id"`
	Title       string          `json:"title"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
}

type importPortableQuestionRaw struct {
	TopicID      json.RawMessage            `json:"topicId"`
	TopicIndex   *int                       `json:"topicIndex"`
	TopicTitle   string                     `json:"topicTitle"`
	Type         string                     `json:"type"`
	Content      json.RawMessage            `json:"content"`
	AnswerSchema json.RawMessage            `json:"answerSchema"`
	Answer       json.RawMessage            `json:"answer"`
	Settings     contracts.QuestionSettings `json:"settings"`
	Explanation  string                     `json:"explanation"`
}

type importLegacyQuestionRaw struct {
	TopicID      json.RawMessage `json:"topicId"`
	Question     string          `json:"question"`
	Options      []string        `json:"options"`
	CorrectIndex *int            `json:"correctIndex"`
	Explanation  string          `json:"explanation"`
}

type normalizedImportQuestion struct {
	TopicIndex   *int
	TopicTitle   string
	Type         string
	Content      json.RawMessage
	AnswerSchema json.RawMessage
	Settings     contracts.QuestionSettings
	Explanation  string
}

// ImportJSON atomically validates and imports either a Cobham Portable v1 JSON quiz or legacy questions.json quiz.
func (s *Service) ImportJSON(ctx context.Context, actor contracts.Principal, raw []byte) (EditorQuizDetail, error) {
	if err := ensureCanCreate(actor); err != nil {
		return EditorQuizDetail{}, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return EditorQuizDetail{}, apperr.Validation(map[string]any{"reason": "empty_body"})
	}

	var env importEnvelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return EditorQuizDetail{}, apperr.Wrap(err, apperr.ErrValidation, http.StatusBadRequest, map[string]any{"reason": "invalid_json"})
	}
	if env.SchemaVersion > 1 {
		return EditorQuizDetail{}, apperr.Validation(map[string]any{"field": "schemaVersion", "reason": "unsupported"})
	}

	title := strings.TrimSpace(env.Title)
	if title == "" {
		title = strings.TrimSpace(env.CourseTitle)
	}
	if title == "" {
		return EditorQuizDetail{}, apperr.Validation(map[string]any{"field": "title", "reason": "required"})
	}

	catSlug := strings.TrimSpace(env.CategorySlug)
	if catSlug == "" {
		if strings.TrimSpace(env.CourseTitle) != "" || strings.TrimSpace(env.CourseCode) != "" {
			catSlug = "study"
		} else {
			catSlug = "other"
		}
	}
	cat, err := s.resolveCategory(ctx, s.q, nil, catSlug)
	if err != nil {
		return EditorQuizDetail{}, err
	}

	visibility, err := normalizeVisibility(env.Visibility)
	if err != nil {
		return EditorQuizDetail{}, err
	}
	allowClone := true
	if env.AllowClone != nil {
		allowClone = *env.AllowClone
	}
	rulesBytes, err := normalizeRulesInput(env.DefaultRules)
	if err != nil {
		return EditorQuizDetail{}, err
	}

	tags := append([]string(nil), env.Tags...)
	if code := strings.TrimSpace(env.CourseCode); code != "" {
		tags = append(tags, code)
	}

	topics := make([]PortableTopic, 0, len(env.Topics))
	legacyTopicIDToIdx := make(map[string]int, len(env.Topics))
	for i, tr := range env.Topics {
		tTitle := strings.TrimSpace(tr.Title)
		if tTitle == "" {
			tTitle = strings.TrimSpace(tr.Name)
		}
		if tTitle == "" {
			return EditorQuizDetail{}, apperr.Validation(map[string]any{"field": "topics.title", "reason": "required", "index": i})
		}
		topics = append(topics, PortableTopic{
			Title:       tTitle,
			Description: strings.TrimSpace(tr.Description),
		})
		if rawID := cleanJSONScalar(tr.ID); rawID != "" {
			legacyTopicIDToIdx[rawID] = i
		}
	}

	if len(env.Questions) == 0 {
		return EditorQuizDetail{}, apperr.Validation(map[string]any{"field": "questions", "reason": "min_questions"})
	}

	normalizedQuestions := make([]normalizedImportQuestion, 0, len(env.Questions))
	for idx, rawQ := range env.Questions {
		nq, err := parseImportQuestion(rawQ, idx, legacyTopicIDToIdx)
		if err != nil {
			return EditorQuizDetail{}, err
		}
		if nq.TopicIndex != nil && (*nq.TopicIndex < 0 || *nq.TopicIndex >= len(topics)) {
			return EditorQuizDetail{}, apperr.Validation(map[string]any{
				"field":  "questions.topicIndex",
				"reason": "out_of_range",
				"index":  idx,
			})
		}
		if err := s.engine.ValidateDefinition(nq.Type, nq.Content, nq.AnswerSchema); err != nil {
			return EditorQuizDetail{}, err
		}
		normalizedQuestions = append(normalizedQuestions, nq)
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return EditorQuizDetail{}, apperr.Internal(err)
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
		CategoryID:   cat.ID,
		Slug:         slugify(title),
		Title:        title,
		Description:  strings.TrimSpace(env.Description),
		Tags:         encodeTags(tags),
		Visibility:   visibility,
		AllowClone:   allowClone,
		DefaultRules: rulesBytes,
		Status:       StatusDraft,
		CreatedAt:    now,
		UpdatedAt:    now,
	}); err != nil {
		return EditorQuizDetail{}, err
	}

	topicIDs := make([]uuid.UUID, 0, len(topics))
	topicByTitle := make(map[string]uuid.UUID, len(topics))
	for i, pt := range topics {
		tid := uuid.New()
		if _, err := qtx.CreateQuizTopic(ctx, sqlcgen.CreateQuizTopicParams{
			ID:          tid,
			QuizID:      newQuizID,
			OrderIndex:  int32(i),
			Title:       pt.Title,
			Description: pt.Description,
			CreatedAt:   now,
		}); err != nil {
			return EditorQuizDetail{}, apperr.Internal(err)
		}
		topicIDs = append(topicIDs, tid)
		topicByTitle[pt.Title] = tid
	}

	for idx, nq := range normalizedQuestions {
		var resolvedTopicID *uuid.UUID
		if nq.TopicIndex != nil {
			ti := *nq.TopicIndex
			if ti < 0 || ti >= len(topicIDs) {
				return EditorQuizDetail{}, apperr.Validation(map[string]any{"field": "questions.topicIndex", "reason": "out_of_range", "index": idx})
			}
			tid := topicIDs[ti]
			resolvedTopicID = &tid
		} else if nq.TopicTitle != "" {
			tid, exists := topicByTitle[nq.TopicTitle]
			if !exists {
				tid = uuid.New()
				if _, err := qtx.CreateQuizTopic(ctx, sqlcgen.CreateQuizTopicParams{
					ID:         tid,
					QuizID:     newQuizID,
					OrderIndex: int32(len(topicIDs)),
					Title:      nq.TopicTitle,
					CreatedAt:  now,
				}); err != nil {
					return EditorQuizDetail{}, apperr.Internal(err)
				}
				topicIDs = append(topicIDs, tid)
				topicByTitle[nq.TopicTitle] = tid
			}
			tCopy := tid
			resolvedTopicID = &tCopy
		}

		settingsBytes, err := json.Marshal(normalizeQuestionSettings(nq.Settings))
		if err != nil {
			return EditorQuizDetail{}, apperr.Internal(err)
		}
		if _, err := qtx.CreateQuestion(ctx, sqlcgen.CreateQuestionParams{
			ID:           uuid.New(),
			QuizID:       newQuizID,
			TopicID:      resolvedTopicID,
			Type:         nq.Type,
			Content:      nq.Content,
			AnswerSchema: nq.AnswerSchema,
			Settings:     settingsBytes,
			Explanation:  nq.Explanation,
			OrderIndex:   int32(idx),
			CreatedAt:    now,
			UpdatedAt:    now,
		}); err != nil {
			return EditorQuizDetail{}, apperr.Internal(err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return EditorQuizDetail{}, apperr.Internal(err)
	}
	return s.GetQuizForEditor(ctx, actor, newQuizID)
}

// ExportJSON exports full editable quiz definitions including topics, answer schemas, and explanations to the owner or an admin.
func (s *Service) ExportJSON(ctx context.Context, actor contracts.Principal, quizID uuid.UUID) (PortableQuizPayload, error) {
	detail, err := s.GetQuizForEditor(ctx, actor, quizID)
	if err != nil {
		return PortableQuizPayload{}, err
	}

	topicIdxByID := make(map[uuid.UUID]int, len(detail.Topics))
	topicTitleByID := make(map[uuid.UUID]string, len(detail.Topics))
	topics := make([]PortableTopic, 0, len(detail.Topics))
	for i, t := range detail.Topics {
		topicIdxByID[t.ID] = i
		topicTitleByID[t.ID] = t.Title
		topics = append(topics, PortableTopic{
			Title:       t.Title,
			Description: t.Description,
		})
	}

	questions := make([]PortableQuestion, 0, len(detail.Questions))
	for _, qitem := range detail.Questions {
		pq := PortableQuestion{
			Type:         qitem.Type,
			Content:      qitem.Content,
			AnswerSchema: qitem.AnswerSchema,
			Settings:     qitem.Settings,
			Explanation:  qitem.Explanation,
		}
		if qitem.TopicID != nil {
			if idx, ok := topicIdxByID[*qitem.TopicID]; ok {
				idxCopy := idx
				pq.TopicIndex = &idxCopy
				pq.TopicTitle = topicTitleByID[*qitem.TopicID]
			}
		}
		questions = append(questions, pq)
	}

	allowClone := detail.AllowClone
	return PortableQuizPayload{
		SchemaVersion: 1,
		Title:         detail.Title,
		Description:   detail.Description,
		CategorySlug:  detail.CategorySlug,
		Tags:          detail.Tags,
		Visibility:    detail.Visibility,
		AllowClone:    &allowClone,
		DefaultRules:  detail.DefaultRules,
		Topics:        topics,
		Questions:     questions,
	}, nil
}

func parseImportQuestion(raw json.RawMessage, idx int, legacyTopicIDToIdx map[string]int) (normalizedImportQuestion, error) {
	var pq importPortableQuestionRaw
	if err := json.Unmarshal(raw, &pq); err == nil && strings.TrimSpace(pq.Type) != "" {
		ans := pq.AnswerSchema
		if len(bytes.TrimSpace(ans)) == 0 {
			ans = pq.Answer
		}
		tIdx := pq.TopicIndex
		if tIdx == nil {
			if tidKey := cleanJSONScalar(pq.TopicID); tidKey != "" {
				if mapped, ok := legacyTopicIDToIdx[tidKey]; ok {
					tIdx = &mapped
				}
			}
		}
		return normalizedImportQuestion{
			TopicIndex:   tIdx,
			TopicTitle:   strings.TrimSpace(pq.TopicTitle),
			Type:         strings.TrimSpace(pq.Type),
			Content:      pq.Content,
			AnswerSchema: ans,
			Settings:     pq.Settings,
			Explanation:  strings.TrimSpace(pq.Explanation),
		}, nil
	}

	// Fallback to legacy src/data/questions.json shape: {question, options: string[], correctIndex}.
	var legacy importLegacyQuestionRaw
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return normalizedImportQuestion{}, apperr.New(apperr.ErrQuestionInvalid, http.StatusBadRequest, map[string]any{
			"index":  idx,
			"reason": "invalid_json",
		})
	}
	if strings.TrimSpace(legacy.Question) == "" && len(legacy.Options) == 0 && legacy.CorrectIndex == nil {
		return normalizedImportQuestion{}, apperr.New(apperr.ErrQuestionInvalid, http.StatusBadRequest, map[string]any{
			"index":  idx,
			"reason": "unsupported_format",
		})
	}

	type legacyOpt struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	opts := make([]legacyOpt, 0, len(legacy.Options))
	for oi, optText := range legacy.Options {
		opts = append(opts, legacyOpt{
			ID:   optionLabelForIndex(oi),
			Text: optText,
		})
	}
	correctID := ""
	if legacy.CorrectIndex != nil && *legacy.CorrectIndex >= 0 && *legacy.CorrectIndex < len(opts) {
		correctID = opts[*legacy.CorrectIndex].ID
	}

	contentBytes, _ := json.Marshal(map[string]any{
		"text":    legacy.Question,
		"options": opts,
	})
	answerBytes, _ := json.Marshal(map[string]any{
		"correctOptionId": correctID,
	})

	var tIdx *int
	if tidKey := cleanJSONScalar(legacy.TopicID); tidKey != "" {
		if mapped, ok := legacyTopicIDToIdx[tidKey]; ok {
			tIdx = &mapped
		}
	}

	return normalizedImportQuestion{
		TopicIndex:   tIdx,
		Type:         contracts.QuestionTypeSingleChoice,
		Content:      contentBytes,
		AnswerSchema: answerBytes,
		Settings:     contracts.QuestionSettings{Difficulty: "medium", BasePoints: 100, TimeLimit: 30},
		Explanation:  strings.TrimSpace(legacy.Explanation),
	}, nil
}

func optionLabelForIndex(idx int) string {
	if idx >= 0 && idx < 26 {
		return string(rune('a' + idx))
	}
	return fmt.Sprintf("opt_%d", idx+1)
}

func cleanJSONScalar(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	return strings.Trim(trimmed, `"`)
}
