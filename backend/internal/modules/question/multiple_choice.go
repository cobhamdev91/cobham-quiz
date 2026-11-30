package question

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

type multipleChoiceAnswer struct {
	CorrectOptionIDs []string `json:"correctOptionIds"`
}

type multipleChoiceSubmission struct {
	SelectedOptionIDs []string `json:"selectedOptionIds"`
}

// MultipleChoiceHandler validates, projects, canonicalizes, and evaluates multiple_choice questions.
type MultipleChoiceHandler struct{}

// NewMultipleChoiceHandler constructs a handler for contracts.QuestionTypeMultipleChoice.
func NewMultipleChoiceHandler() *MultipleChoiceHandler {
	return &MultipleChoiceHandler{}
}

// Type returns contracts.QuestionTypeMultipleChoice.
func (h *MultipleChoiceHandler) Type() string {
	return contracts.QuestionTypeMultipleChoice
}

// ValidateDefinition ensures valid options and at least one non-empty correctOptionIds entry.
func (h *MultipleChoiceHandler) ValidateDefinition(contentRaw, answerRaw json.RawMessage) error {
	var content ChoiceContent
	if err := decodeJSONStrict(contentRaw, &content, "content"); err != nil {
		return err
	}
	optIDs, err := validateChoiceContent(content)
	if err != nil {
		return err
	}

	var answer multipleChoiceAnswer
	if err := decodeJSONStrict(answerRaw, &answer, "answerSchema"); err != nil {
		return err
	}
	if len(answer.CorrectOptionIDs) == 0 {
		return invalidQuestion("answerSchema.correctOptionIds", "min_correct")
	}
	seen := make(map[string]struct{}, len(answer.CorrectOptionIDs))
	for _, rawID := range answer.CorrectOptionIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			return invalidQuestion("answerSchema.correctOptionIds", "empty_option_id")
		}
		if _, ok := optIDs[id]; !ok {
			return invalidQuestion("answerSchema.correctOptionIds", "unknown_option")
		}
		if _, dup := seen[id]; dup {
			return invalidQuestion("answerSchema.correctOptionIds", "duplicate")
		}
		seen[id] = struct{}{}
	}
	return nil
}

// BuildPublicPayload returns sanitized choice content with deterministic seeded option shuffling.
func (h *MultipleChoiceHandler) BuildPublicPayload(contentRaw json.RawMessage, shuffleSeed int64, shuffleOptions bool) (json.RawMessage, error) {
	return buildChoicePublicPayload(contentRaw, shuffleSeed, shuffleOptions)
}

func normalizeOptionIDSet(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Evaluate scores exact sets or proportional partial credit clamped to [0, 1].
func (h *MultipleChoiceHandler) Evaluate(answerRaw json.RawMessage, settings contracts.QuestionSettings, submissionRaw json.RawMessage) (contracts.EvaluationResult, error) {
	var answer multipleChoiceAnswer
	if err := decodeJSONStrict(answerRaw, &answer, "answerSchema"); err != nil {
		return contracts.EvaluationResult{}, err
	}
	normalizedAnswer := normalizeOptionIDSet(answer.CorrectOptionIDs)
	if len(normalizedAnswer) == 0 {
		return contracts.EvaluationResult{}, invalidQuestion("answerSchema.correctOptionIds", "min_correct")
	}

	var sub multipleChoiceSubmission
	if err := decodeJSONStrict(submissionRaw, &sub, "submission"); err != nil {
		return contracts.EvaluationResult{}, err
	}
	selected := normalizeOptionIDSet(sub.SelectedOptionIDs)
	if len(selected) == 0 {
		return contracts.EvaluationResult{}, invalidQuestion("submission.selectedOptionIds", "required")
	}

	answerSet := make(map[string]struct{}, len(normalizedAnswer))
	for _, id := range normalizedAnswer {
		answerSet[id] = struct{}{}
	}

	correctPicked := 0
	wrongPicked := 0
	for _, id := range selected {
		if _, ok := answerSet[id]; ok {
			correctPicked++
		} else {
			wrongPicked++
		}
	}

	exactMatch := correctPicked == len(normalizedAnswer) && wrongPicked == 0
	ratio := 0.0
	if exactMatch {
		ratio = 1.0
	} else if settings.PartialCredit {
		ratio = float64(correctPicked-wrongPicked) / float64(len(normalizedAnswer))
		if ratio < 0 {
			ratio = 0.0
		}
	}

	return contracts.EvaluationResult{
		IsCorrect:        exactMatch,
		CorrectnessRatio: ratio,
		CanonicalKey:     strings.Join(selected, ","),
	}, nil
}

// CanonicalKey deduplicates, sorts, and comma-joins selectedOptionIds for order-independent aggregation.
func (h *MultipleChoiceHandler) CanonicalKey(submissionRaw json.RawMessage) (string, error) {
	var sub multipleChoiceSubmission
	if err := decodeJSONStrict(submissionRaw, &sub, "submission"); err != nil {
		return "", err
	}
	selected := normalizeOptionIDSet(sub.SelectedOptionIDs)
	if len(selected) == 0 {
		return "", invalidQuestion("submission.selectedOptionIds", "required")
	}
	return strings.Join(selected, ","), nil
}
