// Package seed idempotently loads initial platform categories, access policy, and the TTTDQT quiz bank.
package seed

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	"github.com/cobhamdev91/cobham-quiz/backend/seeds"
)

var seedNamespace = uuid.MustParse("9b22d8d3-3d69-4e14-a92a-76f5ef52e701")

// Report summarizes the entities ensured by Run.
type Report struct {
	CategoriesCount int
	QuizID          uuid.UUID
	TopicsCount     int
	QuestionsCount  int
}

type categorySeedItem struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	OrderIndex  int32  `json:"orderIndex"`
}

type tttdqtSeedBank struct {
	CourseCode   string   `json:"courseCode"`
	CourseTitle  string   `json:"courseTitle"`
	Slug         string   `json:"slug"`
	Description  string   `json:"description"`
	CategorySlug string   `json:"categorySlug"`
	Tags         []string `json:"tags"`
	Topics       []struct {
		ID          int32  `json:"id"`
		Title       string `json:"title"`
		Description string `json:"description"`
	} `json:"topics"`
	Questions []struct {
		ID       int32           `json:"id"`
		TopicID  int32           `json:"topicId"`
		Type     string          `json:"type"`
		Content  json.RawMessage `json:"content"`
		Answer   json.RawMessage `json:"answer"`
		Settings json.RawMessage `json:"settings"`
	} `json:"questions"`
}

// Run idempotently seeds default quiz categories, default access_policy, and the FTS702047 TTTDQT quiz bank.
func Run(ctx context.Context, q *sqlcgen.Queries) (Report, error) {
	return RunWithClock(ctx, q, clock.RealClock{})
}

// RunWithClock idempotently seeds default categories, access_policy, and the FTS702047 quiz bank using clk.
func RunWithClock(ctx context.Context, q *sqlcgen.Queries, clk clock.Clock) (Report, error) {
	if clk == nil {
		clk = clock.RealClock{}
	}
	now := clk.Now().UTC()

	var categories []categorySeedItem
	if err := json.Unmarshal(seeds.CategoriesJSON, &categories); err != nil {
		return Report{}, fmt.Errorf("unmarshal categories seed: %w", err)
	}

	categoryIDs := make(map[string]uuid.UUID, len(categories))
	for _, c := range categories {
		catID := uuid.NewSHA1(seedNamespace, []byte("category:"+c.Slug))
		row, err := q.UpsertQuizCategory(ctx, sqlcgen.UpsertQuizCategoryParams{
			ID:          catID,
			Slug:        c.Slug,
			Name:        c.Name,
			Description: c.Description,
			OrderIndex:  c.OrderIndex,
			IsActive:    true,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
		if err != nil {
			return Report{}, fmt.Errorf("upsert category %q: %w", c.Slug, err)
		}
		categoryIDs[c.Slug] = row.ID
	}

	var bank tttdqtSeedBank
	if err := json.Unmarshal(seeds.TTTDQTQuestionsJSON, &bank); err != nil {
		return Report{}, fmt.Errorf("unmarshal tttdqt seed: %w", err)
	}

	catID, ok := categoryIDs[bank.CategorySlug]
	if !ok {
		return Report{}, fmt.Errorf("category slug %q not found in seed categories", bank.CategorySlug)
	}

	tagsJSON, err := json.Marshal(bank.Tags)
	if err != nil {
		return Report{}, fmt.Errorf("marshal quiz tags: %w", err)
	}
	defaultRulesJSON := []byte(`{"navigationMode":"free_sheet","allowAnswerChange":true,"timerScope":"none","revealTiming":"immediate"}`)

	quizID := uuid.NewSHA1(seedNamespace, []byte("quiz:"+bank.Slug))
	quizRow, err := q.UpsertQuiz(ctx, sqlcgen.UpsertQuizParams{
		ID:           quizID,
		OwnerID:      nil,
		CategoryID:   catID,
		Slug:         bank.Slug,
		Title:        fmt.Sprintf("%s (%s)", bank.CourseTitle, bank.CourseCode),
		Description:  bank.Description,
		Tags:         tagsJSON,
		Visibility:   "public",
		AllowClone:   true,
		DefaultRules: defaultRulesJSON,
		Status:       "published",
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		return Report{}, fmt.Errorf("upsert quiz %q: %w", bank.Slug, err)
	}

	topicIDByOrder := make(map[int32]uuid.UUID, len(bank.Topics))
	for _, topic := range bank.Topics {
		topicUUID := uuid.NewSHA1(seedNamespace, []byte(fmt.Sprintf("quiz:%s:topic:%d", bank.Slug, topic.ID)))
		topicRow, err := q.UpsertQuizTopic(ctx, sqlcgen.UpsertQuizTopicParams{
			ID:          topicUUID,
			QuizID:      quizRow.ID,
			OrderIndex:  topic.ID,
			Title:       topic.Title,
			Description: topic.Description,
			CreatedAt:   now,
		})
		if err != nil {
			return Report{}, fmt.Errorf("upsert topic %d: %w", topic.ID, err)
		}
		topicIDByOrder[topic.ID] = topicRow.ID
	}

	for _, question := range bank.Questions {
		topicUUID, ok := topicIDByOrder[question.TopicID]
		if !ok {
			return Report{}, fmt.Errorf("question %d references missing topicId %d", question.ID, question.TopicID)
		}
		var topicPtr *uuid.UUID
		idCopy := topicUUID
		topicPtr = &idCopy

		questionUUID := uuid.NewSHA1(seedNamespace, []byte(fmt.Sprintf("quiz:%s:question:%d", bank.Slug, question.ID)))
		settings := question.Settings
		if len(settings) == 0 {
			settings = []byte(`{}`)
		}
		_, err := q.UpsertQuestion(ctx, sqlcgen.UpsertQuestionParams{
			ID:           questionUUID,
			QuizID:       quizRow.ID,
			TopicID:      topicPtr,
			Type:         question.Type,
			Content:      question.Content,
			AnswerSchema: question.Answer,
			Settings:     settings,
			Explanation:  "",
			OrderIndex:   question.ID,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
		if err != nil {
			return Report{}, fmt.Errorf("upsert question %d: %w", question.ID, err)
		}
	}

	defaultPolicyBytes, err := json.Marshal(contracts.DefaultAccessPolicy())
	if err != nil {
		return Report{}, fmt.Errorf("marshal default access policy: %w", err)
	}
	if err := q.InsertDefaultSystemSettingIfAbsent(ctx, sqlcgen.InsertDefaultSystemSettingIfAbsentParams{
		Key:       contracts.SystemSettingAccessPolicyKey,
		Value:     defaultPolicyBytes,
		UpdatedAt: now,
	}); err != nil {
		return Report{}, fmt.Errorf("insert default access_policy: %w", err)
	}

	return Report{
		CategoriesCount: len(categories),
		QuizID:          quizRow.ID,
		TopicsCount:     len(bank.Topics),
		QuestionsCount:  len(bank.Questions),
	}, nil
}
