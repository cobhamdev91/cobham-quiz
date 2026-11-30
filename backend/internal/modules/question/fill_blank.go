package question

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

var blankPlaceholderRE = regexp.MustCompile(`\{\{([a-zA-Z0-9_-]+)\}\}`)

// FillBlankSegment represents one parsed text or placeholder token in a fill_blank question.
type FillBlankSegment struct {
	Type    string `json:"type"`
	Value   string `json:"value,omitempty"`
	BlankID string `json:"blankId,omitempty"`
}

// FillBlankMeta exposes blank metadata to learners without acceptedAnswers.
type FillBlankMeta struct {
	ID string `json:"id"`
}

// FillBlankContent defines the authored template payload for fill_blank questions.
type FillBlankContent struct {
	Template string     `json:"template"`
	Text     string     `json:"text,omitempty"`
	Media    []MediaRef `json:"media,omitempty"`
}

// FillBlankPublicPayload defines the learner-facing segmented payload for fill_blank questions.
type FillBlankPublicPayload struct {
	Template string             `json:"template"`
	Text     string             `json:"text,omitempty"`
	Media    []MediaRef         `json:"media,omitempty"`
	Segments []FillBlankSegment `json:"segments"`
	Blanks   []FillBlankMeta    `json:"blanks"`
}

type fillBlankAnswerEntry struct {
	AcceptedAnswers []string `json:"acceptedAnswers"`
	CaseSensitive   bool     `json:"caseSensitive"`
	TrimWhitespace  *bool    `json:"trimWhitespace,omitempty"`
}

type fillBlankSchema struct {
	Blanks map[string]fillBlankAnswerEntry `json:"blanks"`
}

type fillBlankSubmission struct {
	Blanks map[string]string `json:"blanks"`
}

// FillBlankHandler validates, projects, canonicalizes, and evaluates fill_blank questions.
type FillBlankHandler struct{}

// NewFillBlankHandler constructs a handler for contracts.QuestionTypeFillBlank.
func NewFillBlankHandler() *FillBlankHandler {
	return &FillBlankHandler{}
}

// Type returns contracts.QuestionTypeFillBlank.
func (h *FillBlankHandler) Type() string {
	return contracts.QuestionTypeFillBlank
}

func parseFillBlankTemplate(tmpl string) ([]FillBlankSegment, []FillBlankMeta, error) {
	if strings.TrimSpace(tmpl) == "" {
		return nil, nil, invalidQuestion("content.template", "required")
	}

	matches := blankPlaceholderRE.FindAllStringSubmatchIndex(tmpl, -1)
	if len(matches) == 0 {
		return nil, nil, invalidQuestion("content.template", "missing_placeholders")
	}

	segments := make([]FillBlankSegment, 0, len(matches)*2+1)
	blanks := make([]FillBlankMeta, 0, len(matches))
	seen := make(map[string]struct{}, len(matches))

	cursor := 0
	for _, loc := range matches {
		if loc[0] > cursor {
			segments = append(segments, FillBlankSegment{
				Type:  "text",
				Value: tmpl[cursor:loc[0]],
			})
		}
		blankID := tmpl[loc[2]:loc[3]]
		if _, dup := seen[blankID]; dup {
			return nil, nil, invalidQuestion("content.template", "duplicate_blank_id")
		}
		seen[blankID] = struct{}{}
		segments = append(segments, FillBlankSegment{
			Type:    "blank",
			BlankID: blankID,
		})
		blanks = append(blanks, FillBlankMeta{ID: blankID})
		cursor = loc[1]
	}
	if cursor < len(tmpl) {
		segments = append(segments, FillBlankSegment{
			Type:  "text",
			Value: tmpl[cursor:],
		})
	}
	return segments, blanks, nil
}

// ValidateDefinition verifies template placeholders match answerSchema.blanks 1-to-1 with valid accepted answers.
func (h *FillBlankHandler) ValidateDefinition(contentRaw, answerRaw json.RawMessage) error {
	var content FillBlankContent
	if err := decodeJSONStrict(contentRaw, &content, "content"); err != nil {
		return err
	}
	_, blanks, err := parseFillBlankTemplate(content.Template)
	if err != nil {
		return err
	}

	var answer fillBlankSchema
	if err := decodeJSONStrict(answerRaw, &answer, "answerSchema"); err != nil {
		return err
	}
	if len(answer.Blanks) != len(blanks) {
		return invalidQuestion("answerSchema.blanks", "mismatch_placeholders")
	}
	for _, b := range blanks {
		entry, ok := answer.Blanks[b.ID]
		if !ok {
			return invalidQuestion("answerSchema.blanks", "missing_blank")
		}
		if err := validateAcceptedAnswers(entry.AcceptedAnswers, "answerSchema.blanks."+b.ID); err != nil {
			return err
		}
	}
	return nil
}

// BuildPublicPayload parses template segments and blank metadata without leaking accepted answers.
func (h *FillBlankHandler) BuildPublicPayload(contentRaw json.RawMessage, _ int64, _ bool) (json.RawMessage, error) {
	var content FillBlankContent
	if err := decodeJSONStrict(contentRaw, &content, "content"); err != nil {
		return nil, err
	}
	segments, blanks, err := parseFillBlankTemplate(content.Template)
	if err != nil {
		return nil, err
	}

	payload := FillBlankPublicPayload{
		Template: content.Template,
		Text:     content.Text,
		Media:    content.Media,
		Segments: segments,
		Blanks:   blanks,
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return out, nil
}

func buildFillBlankCanonicalKey(blanks map[string]string) string {
	keys := make([]string, 0, len(blanks))
	for id := range blanks {
		keys = append(keys, id)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, id := range keys {
		parts = append(parts, id+"="+normalizeText(blanks[id], true, false))
	}
	return strings.Join(parts, "|")
}

// Evaluate checks all blanks using NFC normalization and optional partial credit.
func (h *FillBlankHandler) Evaluate(answerRaw json.RawMessage, settings contracts.QuestionSettings, submissionRaw json.RawMessage) (contracts.EvaluationResult, error) {
	var answer fillBlankSchema
	if err := decodeJSONStrict(answerRaw, &answer, "answerSchema"); err != nil {
		return contracts.EvaluationResult{}, err
	}
	if len(answer.Blanks) == 0 {
		return contracts.EvaluationResult{}, invalidQuestion("answerSchema.blanks", "required")
	}

	var sub fillBlankSubmission
	if err := decodeJSONStrict(submissionRaw, &sub, "submission"); err != nil {
		return contracts.EvaluationResult{}, err
	}
	if len(sub.Blanks) == 0 {
		return contracts.EvaluationResult{}, invalidQuestion("submission.blanks", "required")
	}

	correctCount := 0
	for blankID, entry := range answer.Blanks {
		trim := boolOrDefault(entry.TrimWhitespace, true)
		if matchesAcceptedText(sub.Blanks[blankID], entry.AcceptedAnswers, trim, entry.CaseSensitive, matchModeExact) {
			correctCount++
		}
	}

	total := len(answer.Blanks)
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
		CanonicalKey:     buildFillBlankCanonicalKey(sub.Blanks),
	}, nil
}

// CanonicalKey produces a deterministic sorted key across submitted blanks.
func (h *FillBlankHandler) CanonicalKey(submissionRaw json.RawMessage) (string, error) {
	var sub fillBlankSubmission
	if err := decodeJSONStrict(submissionRaw, &sub, "submission"); err != nil {
		return "", err
	}
	if len(sub.Blanks) == 0 {
		return "", invalidQuestion("submission.blanks", "required")
	}
	return buildFillBlankCanonicalKey(sub.Blanks), nil
}
