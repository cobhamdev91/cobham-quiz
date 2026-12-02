// Package question provides pluggable, deterministic question validation, public projection, and grading handlers.
package question

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// DefaultSettings returns the canonical baseline QuestionSettings used across authoring, importing, and fallback decoding.
func DefaultSettings() contracts.QuestionSettings {
	return contracts.QuestionSettings{
		Difficulty: contracts.DifficultyMedium,
		BasePoints: 100,
		TimeLimit:  30,
	}
}

// QuestionTypeHandler defines type-specific schema validation, public payload projection, and deterministic grading.
type QuestionTypeHandler interface {
	// Type returns the canonical question type string handled by this implementation.
	Type() string
	// ValidateDefinition checks that question content and answerSchema meet type-specific invariants.
	ValidateDefinition(content, answerSchema json.RawMessage) error
	// BuildPublicPayload strips answer fields and optionally applies deterministic option shuffling.
	BuildPublicPayload(content json.RawMessage, shuffleSeed int64, shuffleOptions bool) (json.RawMessage, error)
	// Evaluate grades a learner submission deterministically against answerSchema and settings.
	Evaluate(answerSchema json.RawMessage, settings contracts.QuestionSettings, submission json.RawMessage) (contracts.EvaluationResult, error)
	// CanonicalKey produces a normalized grouping key for live statistics and consensus aggregation.
	CanonicalKey(submission json.RawMessage) (string, error)
}

// MediaRef describes an uploaded media attachment embedded in a question stem or option.
type MediaRef struct {
	MediaID string `json:"mediaId,omitempty"`
	Type    string `json:"type"`
	URL     string `json:"url"`
	Alt     string `json:"alt,omitempty"`
	Caption string `json:"caption,omitempty"`
}

// ChoiceOption represents one selectable choice within single-choice or multiple-choice questions.
type ChoiceOption struct {
	ID    string    `json:"id"`
	Text  string    `json:"text"`
	Media *MediaRef `json:"media,omitempty"`
}

// ChoiceContent defines the content payload for choice-based questions.
type ChoiceContent struct {
	Text    string         `json:"text"`
	Media   []MediaRef     `json:"media,omitempty"`
	Options []ChoiceOption `json:"options"`
}

func invalidQuestion(field, reason string) error {
	return apperr.New(apperr.ErrQuestionInvalid, http.StatusBadRequest, map[string]any{
		"field":  field,
		"reason": reason,
	})
}

func decodeJSONStrict(raw json.RawMessage, dst any, field string) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return invalidQuestion(field, "required")
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return invalidQuestion(field, "invalid_json")
	}
	return nil
}

func validateMediaURL(rawURL, field string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return invalidQuestion(field, "required")
	}
	if strings.HasPrefix(trimmed, "//") || strings.Contains(trimmed, "\\") {
		return invalidQuestion(field, "unsafe_url")
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < 0x20 || trimmed[i] == 0x7f {
			return invalidQuestion(field, "unsafe_url")
		}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return invalidQuestion(field, "unsafe_url")
	}
	if parsed.Scheme == "" && parsed.Host == "" {
		for _, seg := range strings.Split(parsed.Path, "/") {
			if seg == ".." {
				return invalidQuestion(field, "unsafe_url")
			}
		}
		if (strings.HasPrefix(parsed.Path, "/media/") && len(parsed.Path) > len("/media/")) ||
			(strings.HasPrefix(parsed.Path, "/api/v1/media/") && len(parsed.Path) > len("/api/v1/media/")) {
			return nil
		}
		return invalidQuestion(field, "unsafe_url")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme == "https" || scheme == "http") && strings.TrimSpace(parsed.Host) != "" {
		return nil
	}
	return invalidQuestion(field, "unsafe_url")
}

func validateMediaRef(ref MediaRef, field string) error {
	if strings.TrimSpace(ref.Type) == "" {
		return invalidQuestion(field+".type", "required")
	}
	return validateMediaURL(ref.URL, field+".url")
}

func validateMediaRefs(refs []MediaRef, field string) error {
	for idx, ref := range refs {
		if err := validateMediaRef(ref, fmt.Sprintf("%s.%d", field, idx)); err != nil {
			return err
		}
	}
	return nil
}

func validateChoiceContent(content ChoiceContent) (map[string]struct{}, error) {
	if strings.TrimSpace(content.Text) == "" {
		return nil, invalidQuestion("content.text", "required")
	}
	if err := validateMediaRefs(content.Media, "content.media"); err != nil {
		return nil, err
	}
	if len(content.Options) < 2 {
		return nil, invalidQuestion("content.options", "min_options")
	}

	seen := make(map[string]struct{}, len(content.Options))
	for _, opt := range content.Options {
		id := strings.TrimSpace(opt.ID)
		if id == "" {
			return nil, invalidQuestion("content.options.id", "required")
		}
		if _, dup := seen[id]; dup {
			return nil, invalidQuestion("content.options.id", "duplicate")
		}
		if opt.Media != nil {
			if err := validateMediaRef(*opt.Media, "content.options.media"); err != nil {
				return nil, err
			}
		}
		if strings.TrimSpace(opt.Text) == "" && opt.Media == nil {
			return nil, invalidQuestion("content.options.text", "required")
		}
		seen[id] = struct{}{}
	}
	return seen, nil
}

func shuffleCopy[T any](items []T, shuffleSeed int64, shuffleOptions bool) []T {
	copied := make([]T, len(items))
	copy(copied, items)
	if shuffleOptions && len(copied) > 1 {
		// Salt the second PCG stream word with a Weyl constant so low integer seeds still diverge strongly.
		rng := rand.New(rand.NewPCG(uint64(shuffleSeed), uint64(shuffleSeed)^0x9e3779b97f4a7c15))
		rng.Shuffle(len(copied), func(i, j int) {
			copied[i], copied[j] = copied[j], copied[i]
		})
	}
	return copied
}

func buildChoicePublicPayload(raw json.RawMessage, shuffleSeed int64, shuffleOptions bool) (json.RawMessage, error) {
	var content ChoiceContent
	if err := decodeJSONStrict(raw, &content, "content"); err != nil {
		return nil, err
	}
	if _, err := validateChoiceContent(content); err != nil {
		return nil, err
	}

	content.Options = shuffleCopy(content.Options, shuffleSeed, shuffleOptions)
	return marshalPublicPayload(content)
}

func marshalPublicPayload(v any) (json.RawMessage, error) {
	out, err := json.Marshal(v)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return out, nil
}

func buildTextPublicPayload[T any](raw json.RawMessage, textOf func(*T) string) (json.RawMessage, error) {
	var content T
	if err := decodeJSONStrict(raw, &content, "content"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(textOf(&content)) == "" {
		return nil, invalidQuestion("content.text", "required")
	}
	return marshalPublicPayload(content)
}

func buildKeyValueCanonicalKey(pairs map[string]string, normalizeVal bool) string {
	keys := make([]string, 0, len(pairs))
	for k := range pairs {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		val := pairs[k]
		if normalizeVal {
			val = normalizeText(val, true, false)
		}
		parts = append(parts, k+"="+val)
	}
	return strings.Join(parts, "|")
}
