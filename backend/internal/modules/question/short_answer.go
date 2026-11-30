package question

import (
	"encoding/json"
	"strings"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// ShortAnswerContent defines the public stem payload for short_answer questions.
type ShortAnswerContent struct {
	Text        string     `json:"text"`
	Media       []MediaRef `json:"media,omitempty"`
	Placeholder string     `json:"placeholder,omitempty"`
}

type shortAnswerSchema struct {
	AcceptedAnswers []string `json:"acceptedAnswers"`
	CaseSensitive   bool     `json:"caseSensitive"`
	TrimWhitespace  *bool    `json:"trimWhitespace,omitempty"`
	MatchMode       string   `json:"matchMode,omitempty"`
}

type shortAnswerSubmission struct {
	Text string `json:"text"`
}

// ShortAnswerHandler validates, projects, canonicalizes, and evaluates short_answer questions.
type ShortAnswerHandler struct{}

// NewShortAnswerHandler constructs a handler for contracts.QuestionTypeShortAnswer.
func NewShortAnswerHandler() *ShortAnswerHandler {
	return &ShortAnswerHandler{}
}

// Type returns contracts.QuestionTypeShortAnswer.
func (h *ShortAnswerHandler) Type() string {
	return contracts.QuestionTypeShortAnswer
}

// ValidateDefinition ensures non-empty stem text, at least one accepted answer, and a valid matchMode.
func (h *ShortAnswerHandler) ValidateDefinition(contentRaw, answerRaw json.RawMessage) error {
	var content ShortAnswerContent
	if err := decodeJSONStrict(contentRaw, &content, "content"); err != nil {
		return err
	}
	if strings.TrimSpace(content.Text) == "" {
		return invalidQuestion("content.text", "required")
	}

	var answer shortAnswerSchema
	if err := decodeJSONStrict(answerRaw, &answer, "answerSchema"); err != nil {
		return err
	}
	if err := validateAcceptedAnswers(answer.AcceptedAnswers, "answerSchema.acceptedAnswers"); err != nil {
		return err
	}
	mode := strings.TrimSpace(answer.MatchMode)
	if mode != "" && mode != matchModeExact && mode != matchModeContains {
		return invalidQuestion("answerSchema.matchMode", "unsupported")
	}
	return nil
}

// BuildPublicPayload returns sanitized stem content without answer fields.
func (h *ShortAnswerHandler) BuildPublicPayload(contentRaw json.RawMessage, _ int64, _ bool) (json.RawMessage, error) {
	var content ShortAnswerContent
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

// Evaluate checks NFC-normalized text equality or containment against acceptedAnswers.
func (h *ShortAnswerHandler) Evaluate(answerRaw json.RawMessage, _ contracts.QuestionSettings, submissionRaw json.RawMessage) (contracts.EvaluationResult, error) {
	var answer shortAnswerSchema
	if err := decodeJSONStrict(answerRaw, &answer, "answerSchema"); err != nil {
		return contracts.EvaluationResult{}, err
	}
	if err := validateAcceptedAnswers(answer.AcceptedAnswers, "answerSchema.acceptedAnswers"); err != nil {
		return contracts.EvaluationResult{}, err
	}

	var sub shortAnswerSubmission
	if err := decodeJSONStrict(submissionRaw, &sub, "submission"); err != nil {
		return contracts.EvaluationResult{}, err
	}
	canonical := normalizeText(sub.Text, true, false)
	if canonical == "" {
		return contracts.EvaluationResult{}, invalidQuestion("submission.text", "required")
	}

	trim := boolOrDefault(answer.TrimWhitespace, true)
	correct := matchesAcceptedText(sub.Text, answer.AcceptedAnswers, trim, answer.CaseSensitive, answer.MatchMode)
	ratio := 0.0
	if correct {
		ratio = 1.0
	}

	return contracts.EvaluationResult{
		IsCorrect:        correct,
		CorrectnessRatio: ratio,
		CanonicalKey:     canonical,
	}, nil
}

// CanonicalKey computes a trimmed, Unicode NFC, lowercased grouping key.
func (h *ShortAnswerHandler) CanonicalKey(submissionRaw json.RawMessage) (string, error) {
	var sub shortAnswerSubmission
	if err := decodeJSONStrict(submissionRaw, &sub, "submission"); err != nil {
		return "", err
	}
	key := normalizeText(sub.Text, true, false)
	if key == "" {
		return "", invalidQuestion("submission.text", "required")
	}
	return key, nil
}
