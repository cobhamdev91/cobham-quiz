package question

import (
	"encoding/json"
	"strings"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

type singleChoiceAnswer struct {
	CorrectOptionID string `json:"correctOptionId"`
}

type singleChoiceSubmission struct {
	SelectedOptionID string `json:"selectedOptionId"`
}

// SingleChoiceHandler validates, projects, canonicalizes, and evaluates single_choice questions.
type SingleChoiceHandler struct{}

// NewSingleChoiceHandler constructs a handler for contracts.QuestionTypeSingleChoice.
func NewSingleChoiceHandler() *SingleChoiceHandler {
	return &SingleChoiceHandler{}
}

// Type returns contracts.QuestionTypeSingleChoice.
func (h *SingleChoiceHandler) Type() string {
	return contracts.QuestionTypeSingleChoice
}

// ValidateDefinition ensures at least two unique options and a valid correctOptionId reference.
func (h *SingleChoiceHandler) ValidateDefinition(contentRaw, answerRaw json.RawMessage) error {
	var content ChoiceContent
	if err := decodeJSONStrict(contentRaw, &content, "content"); err != nil {
		return err
	}
	optIDs, err := validateChoiceContent(content)
	if err != nil {
		return err
	}

	var answer singleChoiceAnswer
	if err := decodeJSONStrict(answerRaw, &answer, "answerSchema"); err != nil {
		return err
	}
	correctID := strings.TrimSpace(answer.CorrectOptionID)
	if correctID == "" {
		return invalidQuestion("answerSchema.correctOptionId", "required")
	}
	if _, ok := optIDs[correctID]; !ok {
		return invalidQuestion("answerSchema.correctOptionId", "unknown_option")
	}
	return nil
}

// BuildPublicPayload returns sanitized choice content with deterministic seeded option shuffling.
func (h *SingleChoiceHandler) BuildPublicPayload(contentRaw json.RawMessage, shuffleSeed int64, shuffleOptions bool) (json.RawMessage, error) {
	return buildChoicePublicPayload(contentRaw, shuffleSeed, shuffleOptions)
}

// Evaluate checks exact equality between selectedOptionId and correctOptionId.
func (h *SingleChoiceHandler) Evaluate(answerRaw json.RawMessage, _ contracts.QuestionSettings, submissionRaw json.RawMessage) (contracts.EvaluationResult, error) {
	var answer singleChoiceAnswer
	if err := decodeJSONStrict(answerRaw, &answer, "answerSchema"); err != nil {
		return contracts.EvaluationResult{}, err
	}
	key, err := h.CanonicalKey(submissionRaw)
	if err != nil {
		return contracts.EvaluationResult{}, err
	}

	correct := key == strings.TrimSpace(answer.CorrectOptionID)
	ratio := 0.0
	if correct {
		ratio = 1.0
	}
	return contracts.EvaluationResult{
		IsCorrect:        correct,
		CorrectnessRatio: ratio,
		CanonicalKey:     key,
	}, nil
}

// CanonicalKey extracts and trims selectedOptionId as the grouping key.
func (h *SingleChoiceHandler) CanonicalKey(submissionRaw json.RawMessage) (string, error) {
	var sub singleChoiceSubmission
	if err := decodeJSONStrict(submissionRaw, &sub, "submission"); err != nil {
		return "", err
	}
	selected := strings.TrimSpace(sub.SelectedOptionID)
	if selected == "" {
		return "", invalidQuestion("submission.selectedOptionId", "required")
	}
	return selected, nil
}
