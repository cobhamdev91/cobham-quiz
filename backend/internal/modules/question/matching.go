package question

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// MatchingItem represents one item on either the left or right column of a matching question.
type MatchingItem struct {
	ID    string    `json:"id"`
	Text  string    `json:"text"`
	Media *MediaRef `json:"media,omitempty"`
}

// MatchingContent defines the public stem and item columns for matching questions.
type MatchingContent struct {
	Text       string         `json:"text"`
	Media      []MediaRef     `json:"media,omitempty"`
	LeftItems  []MatchingItem `json:"leftItems"`
	RightItems []MatchingItem `json:"rightItems"`
}

type matchingSchema struct {
	Pairs map[string]string `json:"pairs"`
}

type matchingSubmission struct {
	Pairs map[string]string `json:"pairs"`
}

// MatchingHandler validates, projects, canonicalizes, and evaluates matching questions.
type MatchingHandler struct{}

// NewMatchingHandler constructs a handler for contracts.QuestionTypeMatching.
func NewMatchingHandler() *MatchingHandler {
	return &MatchingHandler{}
}

// Type returns contracts.QuestionTypeMatching.
func (h *MatchingHandler) Type() string {
	return contracts.QuestionTypeMatching
}

func validateMatchingItems(items []MatchingItem, field string, minCount int) (map[string]struct{}, error) {
	if len(items) < minCount {
		return nil, invalidQuestion(field, "min_items")
	}
	ids := make(map[string]struct{}, len(items))
	for _, item := range items {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			return nil, invalidQuestion(field+".id", "required")
		}
		if id != item.ID {
			return nil, invalidQuestion(field+".id", "leading_trailing_whitespace")
		}
		if _, dup := ids[id]; dup {
			return nil, invalidQuestion(field+".id", "duplicate")
		}
		if strings.TrimSpace(item.Text) == "" && item.Media == nil {
			return nil, invalidQuestion(field+".text", "required")
		}
		ids[id] = struct{}{}
	}
	return ids, nil
}

// ValidateDefinition ensures valid columns with len(leftItems) <= len(rightItems) and complete non-empty pairs.
func (h *MatchingHandler) ValidateDefinition(contentRaw, answerRaw json.RawMessage) error {
	var content MatchingContent
	if err := decodeJSONStrict(contentRaw, &content, "content"); err != nil {
		return err
	}
	if strings.TrimSpace(content.Text) == "" {
		return invalidQuestion("content.text", "required")
	}
	leftIDs, err := validateMatchingItems(content.LeftItems, "content.leftItems", 2)
	if err != nil {
		return err
	}
	rightIDs, err := validateMatchingItems(content.RightItems, "content.rightItems", len(content.LeftItems))
	if err != nil {
		return err
	}

	var answer matchingSchema
	if err := decodeJSONStrict(answerRaw, &answer, "answerSchema"); err != nil {
		return err
	}
	if len(answer.Pairs) != len(leftIDs) {
		return invalidQuestion("answerSchema.pairs", "mismatch_left_items")
	}

	usedRight := make(map[string]struct{}, len(answer.Pairs))
	for leftID := range leftIDs {
		rightID := strings.TrimSpace(answer.Pairs[leftID])
		if rightID == "" {
			return invalidQuestion("answerSchema.pairs", "missing_pair")
		}
		if _, ok := rightIDs[rightID]; !ok {
			return invalidQuestion("answerSchema.pairs", "unknown_right_item")
		}
		if _, dup := usedRight[rightID]; dup {
			return invalidQuestion("answerSchema.pairs", "duplicate_right_item")
		}
		usedRight[rightID] = struct{}{}
	}
	return nil
}

// BuildPublicPayload validates matching items and shuffles rightItems deterministically.
func (h *MatchingHandler) BuildPublicPayload(contentRaw json.RawMessage, shuffleSeed int64, shuffleOptions bool) (json.RawMessage, error) {
	var content MatchingContent
	if err := decodeJSONStrict(contentRaw, &content, "content"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(content.Text) == "" {
		return nil, invalidQuestion("content.text", "required")
	}
	if _, err := validateMatchingItems(content.LeftItems, "content.leftItems", 2); err != nil {
		return nil, err
	}
	if _, err := validateMatchingItems(content.RightItems, "content.rightItems", len(content.LeftItems)); err != nil {
		return nil, err
	}

	content.RightItems = shuffleCopy(content.RightItems, shuffleSeed, shuffleOptions)
	out, err := json.Marshal(content)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return out, nil
}

func normalizeMatchingPairs(pairs map[string]string) map[string]string {
	normPairs := make(map[string]string, len(pairs))
	for rawLeft, rawRight := range pairs {
		leftID := strings.TrimSpace(rawLeft)
		rightID := strings.TrimSpace(rawRight)
		if leftID == "" {
			continue
		}
		normPairs[leftID] = rightID
	}
	return normPairs
}

func buildMatchingCanonicalKey(normPairs map[string]string) string {
	keys := make([]string, 0, len(normPairs))
	for leftID := range normPairs {
		keys = append(keys, leftID)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, leftID := range keys {
		parts = append(parts, leftID+"="+normPairs[leftID])
	}
	return strings.Join(parts, "|")
}

// Evaluate checks each pair mapping and supports proportional partial credit.
func (h *MatchingHandler) Evaluate(answerRaw json.RawMessage, settings contracts.QuestionSettings, submissionRaw json.RawMessage) (contracts.EvaluationResult, error) {
	var answer matchingSchema
	if err := decodeJSONStrict(answerRaw, &answer, "answerSchema"); err != nil {
		return contracts.EvaluationResult{}, err
	}
	if len(answer.Pairs) == 0 {
		return contracts.EvaluationResult{}, invalidQuestion("answerSchema.pairs", "required")
	}

	var sub matchingSubmission
	if err := decodeJSONStrict(submissionRaw, &sub, "submission"); err != nil {
		return contracts.EvaluationResult{}, err
	}
	normSub := normalizeMatchingPairs(sub.Pairs)
	if len(normSub) == 0 {
		return contracts.EvaluationResult{}, invalidQuestion("submission.pairs", "required")
	}

	correctCount := 0
	for leftID, expectedRight := range answer.Pairs {
		if normSub[strings.TrimSpace(leftID)] == strings.TrimSpace(expectedRight) {
			correctCount++
		}
	}

	total := len(answer.Pairs)
	exact := correctCount == total
	ratio := 0.0
	if exact {
		ratio = 1.0
	} else if settings.PartialCredit {
		ratio = float64(correctCount) / float64(total)
	}

	return contracts.EvaluationResult{
		IsCorrect:        exact,
		CorrectnessRatio: ratio,
		CanonicalKey:     buildMatchingCanonicalKey(normSub),
	}, nil
}

// CanonicalKey produces a deterministic sorted key across submitted pairs.
func (h *MatchingHandler) CanonicalKey(submissionRaw json.RawMessage) (string, error) {
	var sub matchingSubmission
	if err := decodeJSONStrict(submissionRaw, &sub, "submission"); err != nil {
		return "", err
	}
	normSub := normalizeMatchingPairs(sub.Pairs)
	if len(normSub) == 0 {
		return "", invalidQuestion("submission.pairs", "required")
	}
	return buildMatchingCanonicalKey(normSub), nil
}
