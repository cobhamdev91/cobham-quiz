package question

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// TrueFalseContent defines the content payload for true_false questions.
type TrueFalseContent struct {
	Text  string     `json:"text"`
	Media []MediaRef `json:"media,omitempty"`
}

type trueFalseAnswer struct {
	CorrectValue *bool `json:"correctValue"`
}

type trueFalseSubmission struct {
	Value *bool `json:"value"`
}

// TrueFalseHandler validates, projects, canonicalizes, and evaluates true_false questions.
type TrueFalseHandler struct{}

// NewTrueFalseHandler constructs a handler for contracts.QuestionTypeTrueFalse.
func NewTrueFalseHandler() *TrueFalseHandler {
	return &TrueFalseHandler{}
}

// Type returns contracts.QuestionTypeTrueFalse.
func (h *TrueFalseHandler) Type() string {
	return contracts.QuestionTypeTrueFalse
}

// ValidateDefinition ensures non-empty stem text and an explicit boolean correctValue.
func (h *TrueFalseHandler) ValidateDefinition(contentRaw, answerRaw json.RawMessage) error {
	var content TrueFalseContent
	if err := decodeJSONStrict(contentRaw, &content, "content"); err != nil {
		return err
	}
	if strings.TrimSpace(content.Text) == "" {
		return invalidQuestion("content.text", "required")
	}

	var answer trueFalseAnswer
	if err := decodeJSONStrict(answerRaw, &answer, "answerSchema"); err != nil {
		return err
	}
	if answer.CorrectValue == nil {
		return invalidQuestion("answerSchema.correctValue", "required")
	}
	return nil
}

// BuildPublicPayload validates and serializes the stem without answerSchema fields.
func (h *TrueFalseHandler) BuildPublicPayload(contentRaw json.RawMessage, _ int64, _ bool) (json.RawMessage, error) {
	var content TrueFalseContent
	if err := decodeJSONStrict(contentRaw, &content, "content"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(content.Text) == "" {
		return nil, invalidQuestion("content.text", "required")
	}
	out, err := json.Marshal(content)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return out, nil
}

// Evaluate checks boolean equality between submission value and correctValue.
func (h *TrueFalseHandler) Evaluate(answerRaw json.RawMessage, _ contracts.QuestionSettings, submissionRaw json.RawMessage) (contracts.EvaluationResult, error) {
	var answer trueFalseAnswer
	if err := decodeJSONStrict(answerRaw, &answer, "answerSchema"); err != nil {
		return contracts.EvaluationResult{}, err
	}
	if answer.CorrectValue == nil {
		return contracts.EvaluationResult{}, invalidQuestion("answerSchema.correctValue", "required")
	}

	var sub trueFalseSubmission
	if err := decodeJSONStrict(submissionRaw, &sub, "submission"); err != nil {
		return contracts.EvaluationResult{}, err
	}
	if sub.Value == nil {
		return contracts.EvaluationResult{}, invalidQuestion("submission.value", "required")
	}

	correct := *sub.Value == *answer.CorrectValue
	ratio := 0.0
	if correct {
		ratio = 1.0
	}
	return contracts.EvaluationResult{
		IsCorrect:        correct,
		CorrectnessRatio: ratio,
		CanonicalKey:     strconv.FormatBool(*sub.Value),
	}, nil
}

// CanonicalKey returns "true" or "false" when submission.value is present.
func (h *TrueFalseHandler) CanonicalKey(submissionRaw json.RawMessage) (string, error) {
	var sub trueFalseSubmission
	if err := decodeJSONStrict(submissionRaw, &sub, "submission"); err != nil {
		return "", err
	}
	if sub.Value == nil {
		return "", invalidQuestion("submission.value", "required")
	}
	return strconv.FormatBool(*sub.Value), nil
}
