package seeds_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/seeds"
)

type categorySeed struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	OrderIndex  int    `json:"orderIndex"`
}

type tttdqtSeed struct {
	CourseCode   string `json:"courseCode"`
	CourseTitle  string `json:"courseTitle"`
	CategorySlug string `json:"categorySlug"`
	Topics       []struct {
		ID          int    `json:"id"`
		Title       string `json:"title"`
		Description string `json:"description"`
	} `json:"topics"`
	Questions []struct {
		ID      int    `json:"id"`
		TopicID int    `json:"topicId"`
		Type    string `json:"type"`
		Content struct {
			Text    string `json:"text"`
			Options []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"options"`
		} `json:"content"`
		Answer struct {
			CorrectOptionID string `json:"correctOptionId"`
		} `json:"answer"`
	} `json:"questions"`
}

func TestSeedJSONIntegrity(t *testing.T) {
	var cats []categorySeed
	if err := json.Unmarshal(seeds.CategoriesJSON, &cats); err != nil {
		t.Fatalf("unmarshal categories.json: %v", err)
	}
	if len(cats) != 7 {
		t.Fatalf("expected 7 categories, got %d", len(cats))
	}

	seenSlugs := make(map[string]bool, len(cats))
	for _, c := range cats {
		if c.Slug == "" || c.Name == "" {
			t.Fatalf("category missing slug or name: %+v", c)
		}
		if seenSlugs[c.Slug] {
			t.Fatalf("duplicate category slug %q", c.Slug)
		}
		seenSlugs[c.Slug] = true
	}
	if !seenSlugs["study"] {
		t.Fatalf("expected 'study' category slug to exist")
	}

	var bank tttdqtSeed
	if err := json.Unmarshal(seeds.TTTDQTQuestionsJSON, &bank); err != nil {
		t.Fatalf("unmarshal tttdqt_questions.json: %v", err)
	}
	if bank.CourseCode != "FTS702047" {
		t.Fatalf("expected courseCode FTS702047, got %q", bank.CourseCode)
	}
	if bank.CategorySlug != "study" {
		t.Fatalf("expected categorySlug 'study', got %q", bank.CategorySlug)
	}
	if len(bank.Topics) != 5 {
		t.Fatalf("expected 5 topics, got %d", len(bank.Topics))
	}
	if len(bank.Questions) != 120 {
		t.Fatalf("expected 120 questions, got %d", len(bank.Questions))
	}

	topicCounts := make(map[int]int)
	expectedOptionIDs := []string{"a", "b", "c", "d"}
	seenQIDs := make(map[int]bool, len(bank.Questions))
	for _, q := range bank.Questions {
		if seenQIDs[q.ID] {
			t.Fatalf("duplicate question id %d", q.ID)
		}
		seenQIDs[q.ID] = true
		if q.Type != "single_choice" {
			t.Fatalf("question %d expected type single_choice, got %q", q.ID, q.Type)
		}
		if q.Content.Text == "" {
			t.Fatalf("question %d missing prompt text", q.ID)
		}
		if len(q.Content.Options) != 4 {
			t.Fatalf("question %d expected 4 options, got %d", q.ID, len(q.Content.Options))
		}
		var optIDs []string
		for _, opt := range q.Content.Options {
			if opt.Text == "" {
				t.Fatalf("question %d option %q empty text", q.ID, opt.ID)
			}
			optIDs = append(optIDs, opt.ID)
		}
		if !slices.Equal(optIDs, expectedOptionIDs) {
			t.Fatalf("question %d unexpected option IDs %v", q.ID, optIDs)
		}
		if !slices.Contains(expectedOptionIDs, q.Answer.CorrectOptionID) {
			t.Fatalf("question %d invalid correctOptionId %q", q.ID, q.Answer.CorrectOptionID)
		}
		topicCounts[q.TopicID]++
	}

	for _, topic := range bank.Topics {
		if topicCounts[topic.ID] != 24 {
			t.Fatalf("topic %d expected 24 questions, got %d", topic.ID, topicCounts[topic.ID])
		}
	}
}
