package question

import (
	"encoding/json"
	"sort"
	"sync"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

// Registry dispatches question operations by canonical question type and implements contracts.QuestionEngine.
type Registry struct {
	mu       sync.RWMutex
	handlers map[string]QuestionTypeHandler
}

var _ contracts.QuestionEngine = (*Registry)(nil)

// NewRegistry creates an empty QuestionEngine registry.
func NewRegistry() *Registry {
	return &Registry{
		handlers: make(map[string]QuestionTypeHandler),
	}
}

// NewDefaultRegistry returns a Registry preloaded with all supported question type handlers.
func NewDefaultRegistry() *Registry {
	r := NewRegistry()
	r.Register(NewSingleChoiceHandler())
	r.Register(NewMultipleChoiceHandler())
	r.Register(NewTrueFalseHandler())
	r.Register(NewShortAnswerHandler())
	r.Register(NewFillBlankHandler())
	r.Register(NewMatchingHandler())
	return r
}

// Register installs or replaces a QuestionTypeHandler keyed by its Type().
func (r *Registry) Register(h QuestionTypeHandler) {
	if h == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[h.Type()] = h
}

// SupportedTypes returns all registered question type identifiers in sorted order.
func (r *Registry) SupportedTypes() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.handlers))
	for k := range r.handlers {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (r *Registry) handlerFor(qType string) (QuestionTypeHandler, error) {
	r.mu.RLock()
	h, ok := r.handlers[qType]
	r.mu.RUnlock()
	if !ok {
		return nil, invalidQuestion("type", "unsupported")
	}
	return h, nil
}

// ValidateDefinition verifies question content and answerSchema invariants for qType.
func (r *Registry) ValidateDefinition(qType string, content, answerSchema json.RawMessage) error {
	h, err := r.handlerFor(qType)
	if err != nil {
		return err
	}
	return h.ValidateDefinition(content, answerSchema)
}

// BuildPublicPayload projects safe learner content without exposing answer schema fields.
func (r *Registry) BuildPublicPayload(qType string, content json.RawMessage, shuffleSeed int64, shuffleOptions bool) (json.RawMessage, error) {
	h, err := r.handlerFor(qType)
	if err != nil {
		return nil, err
	}
	return h.BuildPublicPayload(content, shuffleSeed, shuffleOptions)
}

// Evaluate deterministically grades a learner submission against answerSchema using settings.
func (r *Registry) Evaluate(qType string, answerSchema json.RawMessage, settings contracts.QuestionSettings, submission json.RawMessage) (contracts.EvaluationResult, error) {
	h, err := r.handlerFor(qType)
	if err != nil {
		return contracts.EvaluationResult{}, err
	}
	return h.Evaluate(answerSchema, settings, submission)
}

// CanonicalKey computes a deterministic normalized grouping key for live answer analytics.
func (r *Registry) CanonicalKey(qType string, submission json.RawMessage) (string, error) {
	h, err := r.handlerFor(qType)
	if err != nil {
		return "", err
	}
	return h.CanonicalKey(submission)
}
