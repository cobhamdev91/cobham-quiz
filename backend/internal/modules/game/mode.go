package game

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

const (
	defaultFallbackTimeSec = 20
	minGlobalTimeSec       = 30
	maxGlobalTimeSec       = 1800
	minQuestionTimeSec     = 5
	maxQuestionTimeSec     = 600
	maxQuestionLimit       = 200
	maxBonusCap            = 500
	maxStreakStep          = 200
	maxStreakCap           = 20
	defaultSurvivalLives   = 3
	maxLivesCap            = 10
)

// ModeHandler defines pluggable behavior, validation rules, timing semantics, and result denomination for a game mode.
type ModeHandler interface {
	// Descriptor returns client-discoverable capabilities and default rules for the mode.
	Descriptor() ModeDescriptor
	// NormalizeRules merges caller JSON overrides onto defaults, enforces numeric bounds, and validates caller eligibility.
	NormalizeRules(raw json.RawMessage, caller *contracts.Principal) (SessionRules, error)
	// QuestionDuration computes hard per-question deadline duration (0 means no per-question hard expiry).
	QuestionDuration(rules SessionRules, qSettings contracts.QuestionSettings) time.Duration
	// SpeedWindow computes the speed-bonus reference window duration (independent of hard question expiry).
	SpeedWindow(rules SessionRules, qSettings contracts.QuestionSettings) time.Duration
	// SessionDuration computes global session deadline duration (0 means no global session timer).
	SessionDuration(rules SessionRules) time.Duration
	// RequiresTotalDenominator reports whether accuracy divides across total session questions rather than attempted items.
	RequiresTotalDenominator() bool
}

// ModeRegistry maintains a thread-safe registry of ModeHandler plugins keyed by mode ID.
type ModeRegistry struct {
	mu       sync.RWMutex
	order    []string
	handlers map[string]ModeHandler
}

// NewModeRegistry creates an empty ModeRegistry.
func NewModeRegistry() *ModeRegistry {
	return &ModeRegistry{
		handlers: make(map[string]ModeHandler),
	}
}

// NewDefaultModeRegistry initializes a ModeRegistry preloaded with Classic, Practice, Time Attack, and Survival handlers.
func NewDefaultModeRegistry() *ModeRegistry {
	r := NewModeRegistry()
	r.Register(classicModeHandler{})
	r.Register(practiceModeHandler{})
	r.Register(timeAttackModeHandler{})
	r.Register(survivalModeHandler{})
	return r
}

// Register installs or replaces handler by its Descriptor ID in deterministic registration order.
func (r *ModeRegistry) Register(handler ModeHandler) {
	if handler == nil {
		return
	}
	id := strings.TrimSpace(handler.Descriptor().ID)
	if id == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.handlers[id]; !exists {
		r.order = append(r.order, id)
	}
	r.handlers[id] = handler
}

// Get retrieves the registered ModeHandler for id.
func (r *ModeRegistry) Get(id string) (ModeHandler, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	h, ok := r.handlers[strings.TrimSpace(id)]
	return h, ok
}

// List returns all registered ModeDescriptor values in deterministic registration order.
func (r *ModeRegistry) List() []ModeDescriptor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ModeDescriptor, 0, len(r.order))
	for _, id := range r.order {
		if h, ok := r.handlers[id]; ok {
			out = append(out, h.Descriptor())
		}
	}
	return out
}

func mergeAndClampRules(defaults SessionRules, raw json.RawMessage, caps ModeCapabilities, caller *contracts.Principal) (SessionRules, error) {
	rules := defaults
	rawKeys := map[string]json.RawMessage{}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		if err := json.Unmarshal(trimmed, &rawKeys); err != nil {
			return SessionRules{}, apperr.Validation(map[string]any{"field": "rules", "reason": "invalid_json"})
		}
		if err := json.Unmarshal(trimmed, &rules); err != nil {
			return SessionRules{}, apperr.Validation(map[string]any{"field": "rules", "reason": "invalid_json"})
		}
	}

	rules.NavigationMode = strings.TrimSpace(rules.NavigationMode)
	if rules.NavigationMode == "" {
		rules.NavigationMode = NavSequential
	}
	switch rules.NavigationMode {
	case NavSequential, NavFreeSheet:
	default:
		return SessionRules{}, apperr.Validation(map[string]any{"field": "rules.navigationMode", "reason": "invalid_value"})
	}
	if rules.NavigationMode == NavFreeSheet && !caps.SupportsFreeSheet {
		return SessionRules{}, apperr.Validation(map[string]any{"field": "rules.navigationMode", "reason": "unsupported_for_mode"})
	}

	rules.MaxLives = clampInt(rules.MaxLives, 0, maxLivesCap)
	if rules.MaxLives > 0 && !caps.SupportsSurvival {
		return SessionRules{}, apperr.Validation(map[string]any{"field": "rules.maxLives", "reason": "unsupported_for_mode"})
	}
	if rules.NavigationMode == NavFreeSheet && rules.MaxLives > 0 {
		return SessionRules{}, apperr.Validation(map[string]any{"field": "rules.maxLives", "reason": "survival_requires_sequential"})
	}

	rules.ReviewFilter = strings.TrimSpace(rules.ReviewFilter)
	if rules.ReviewFilter == "" {
		rules.ReviewFilter = ReviewAll
	}
	switch rules.ReviewFilter {
	case ReviewAll, ReviewWrong, ReviewFlagged, ReviewWrongOrFlagged:
	default:
		return SessionRules{}, apperr.Validation(map[string]any{"field": "rules.reviewFilter", "reason": "invalid_value"})
	}

	if rules.ReviewFilter != ReviewAll {
		if !caps.SupportsReviewFilter {
			return SessionRules{}, apperr.Validation(map[string]any{"field": "rules.reviewFilter", "reason": "unsupported_for_mode"})
		}
		if caller == nil {
			return SessionRules{}, apperr.Unauthorized(apperr.ErrUnauthorized)
		}
		if caller.IsGuest || caller.Role == contracts.RoleGuest {
			return SessionRules{}, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"feature": "practice_review_filter"})
		}
	}

	if !caps.SupportsTopicFilter {
		rules.TopicIDs = nil
	} else if len(rules.TopicIDs) > 0 {
		dedup := make([]string, 0, len(rules.TopicIDs))
		for _, id := range rules.TopicIDs {
			clean := strings.TrimSpace(id)
			if clean != "" && !slices.Contains(dedup, clean) {
				dedup = append(dedup, clean)
			}
		}
		rules.TopicIDs = dedup
	}

	rules.QuestionLimit = clampInt(rules.QuestionLimit, 0, maxQuestionLimit)
	rules.QuestionTimeLimitSec = clampInt(rules.QuestionTimeLimitSec, 0, maxQuestionTimeSec)
	if rules.QuestionTimeLimitSec > 0 && rules.QuestionTimeLimitSec < minQuestionTimeSec {
		rules.QuestionTimeLimitSec = minQuestionTimeSec
	}
	if rules.NavigationMode == NavFreeSheet {
		if _, hasExplicit := rawKeys["questionTimeLimitSec"]; hasExplicit && rules.QuestionTimeLimitSec > 0 {
			return SessionRules{}, apperr.Validation(map[string]any{"field": "rules.questionTimeLimitSec", "reason": "free_sheet_disallows_per_question_timer"})
		}
		rules.QuestionTimeLimitSec = 0
		if !caps.UsesGlobalTimer {
			rules.SpeedBonusEnabled = false
		}
	}

	rules.SpeedBonusMax = clampInt(rules.SpeedBonusMax, 0, maxBonusCap)
	rules.StreakStepBonus = clampInt(rules.StreakStepBonus, 0, maxStreakStep)
	rules.StreakMaxCap = clampInt(rules.StreakMaxCap, 1, maxStreakCap)
	rules.NegativePenalty = clampInt(rules.NegativePenalty, 0, maxBonusCap)
	if rules.MinScore < 0 {
		rules.MinScore = 0
	}

	if caps.UsesGlobalTimer {
		if rules.GlobalTimeLimitSec <= 0 {
			rules.GlobalTimeLimitSec = defaults.GlobalTimeLimitSec
		}
		rules.GlobalTimeLimitSec = clampInt(rules.GlobalTimeLimitSec, minGlobalTimeSec, maxGlobalTimeSec)
	} else {
		rules.GlobalTimeLimitSec = 0
	}

	_, hasRevealTiming := rawKeys["revealTiming"]
	_, hasImmediateFeedback := rawKeys["immediateFeedback"]
	switch {
	case hasRevealTiming:
		rules.RevealTiming = strings.TrimSpace(rules.RevealTiming)
		switch rules.RevealTiming {
		case RevealImmediate, RevealOnQuestionEnd, RevealOnGameEnd:
		default:
			return SessionRules{}, apperr.Validation(map[string]any{"field": "rules.revealTiming", "reason": "invalid_value"})
		}
		rules.ImmediateFeedback = rules.RevealTiming == RevealImmediate
	case hasImmediateFeedback:
		if rules.ImmediateFeedback {
			rules.RevealTiming = RevealImmediate
		} else {
			rules.RevealTiming = RevealOnGameEnd
		}
	default:
		rules.RevealTiming = defaults.RevealTiming
		if rules.RevealTiming == "" {
			if rules.ImmediateFeedback {
				rules.RevealTiming = RevealImmediate
			} else {
				rules.RevealTiming = RevealOnGameEnd
			}
		}
		rules.ImmediateFeedback = rules.RevealTiming == RevealImmediate
	}

	if !caps.SupportsPause {
		rules.AllowPause = false
	}
	if !caps.SupportsSkip {
		rules.AllowSkip = false
	}
	if !caps.SupportsImmediateReview {
		rules.ImmediateFeedback = false
		if rules.RevealTiming == RevealImmediate {
			rules.RevealTiming = RevealOnGameEnd
		}
	}
	if rules.AllowAnswerChange {
		if rules.NavigationMode != NavFreeSheet {
			return SessionRules{}, apperr.Validation(map[string]any{"field": "rules.allowAnswerChange", "reason": "requires_free_sheet"})
		}
		if rules.RevealTiming == RevealImmediate {
			return SessionRules{}, apperr.Validation(map[string]any{"field": "rules.allowAnswerChange", "reason": "answer_change_requires_deferred_reveal"})
		}
	}

	return rules, nil
}

func resolvePerQuestionSeconds(rules SessionRules, qSettings contracts.QuestionSettings) int {
	if rules.QuestionTimeLimitSec > 0 {
		return rules.QuestionTimeLimitSec
	}
	if qSettings.TimeLimit > 0 {
		return clampInt(qSettings.TimeLimit, minQuestionTimeSec, maxQuestionTimeSec)
	}
	return defaultFallbackTimeSec
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// classicModeHandler implements standard sequential timed gameplay with streak/speed scoring.
type classicModeHandler struct{}

func (classicModeHandler) Descriptor() ModeDescriptor {
	return ModeDescriptor{
		ID:             ModeClassic,
		Group:          "solo",
		NameKey:        "game.mode.classic.name",
		DescriptionKey: "game.mode.classic.desc",
		Capabilities: ModeCapabilities{
			UsesPerQuestionTimer:    true,
			UsesGlobalTimer:         false,
			SupportsTopicFilter:     true,
			SupportsReviewFilter:    false,
			SupportsPause:           true,
			SupportsSkip:            true,
			SupportsImmediateReview: true,
			SupportsScoring:         true,
			SupportsSurvival:        true,
			SupportsFreeSheet:       true,
		},
		DefaultRules: SessionRules{
			QuestionLimit:        0,
			ReviewFilter:         ReviewAll,
			NavigationMode:       NavSequential,
			AllowAnswerChange:    false,
			RevealTiming:         RevealImmediate,
			MaxLives:             0,
			ShuffleQuestions:     false,
			ShuffleOptions:       true,
			QuestionTimeLimitSec: 0,
			GlobalTimeLimitSec:   0,
			SpeedBonusEnabled:    true,
			SpeedBonusMax:        50,
			StreakBonusEnabled:   true,
			StreakStepBonus:      10,
			StreakMaxCap:         5,
			DifficultyMultiplier: true,
			NegativePenalty:      0,
			MinScore:             0,
			ImmediateFeedback:    true,
			AllowPause:           true,
			AllowSkip:            true,
		},
	}
}

func (h classicModeHandler) NormalizeRules(raw json.RawMessage, caller *contracts.Principal) (SessionRules, error) {
	desc := h.Descriptor()
	return mergeAndClampRules(desc.DefaultRules, raw, desc.Capabilities, caller)
}

func (classicModeHandler) QuestionDuration(rules SessionRules, qSettings contracts.QuestionSettings) time.Duration {
	if rules.NavigationMode == NavFreeSheet {
		return 0
	}
	return time.Duration(resolvePerQuestionSeconds(rules, qSettings)) * time.Second
}

func (classicModeHandler) SpeedWindow(rules SessionRules, qSettings contracts.QuestionSettings) time.Duration {
	if rules.NavigationMode == NavFreeSheet {
		return 0
	}
	return time.Duration(resolvePerQuestionSeconds(rules, qSettings)) * time.Second
}

func (classicModeHandler) SessionDuration(SessionRules) time.Duration {
	return 0
}

func (classicModeHandler) RequiresTotalDenominator() bool {
	return true
}

// practiceModeHandler implements untimed solo study and weak-area remediation sessions.
type practiceModeHandler struct{}

func (practiceModeHandler) Descriptor() ModeDescriptor {
	return ModeDescriptor{
		ID:             ModePractice,
		Group:          "solo",
		NameKey:        "game.mode.practice.name",
		DescriptionKey: "game.mode.practice.desc",
		Capabilities: ModeCapabilities{
			UsesPerQuestionTimer:    false,
			UsesGlobalTimer:         false,
			SupportsTopicFilter:     true,
			SupportsReviewFilter:    true,
			SupportsPause:           true,
			SupportsSkip:            true,
			SupportsImmediateReview: true,
			SupportsScoring:         false,
			SupportsSurvival:        false,
			SupportsFreeSheet:       true,
		},
		DefaultRules: SessionRules{
			QuestionLimit:        0,
			ReviewFilter:         ReviewAll,
			NavigationMode:       NavSequential,
			AllowAnswerChange:    false,
			RevealTiming:         RevealImmediate,
			MaxLives:             0,
			ShuffleQuestions:     false,
			ShuffleOptions:       false,
			QuestionTimeLimitSec: 0,
			GlobalTimeLimitSec:   0,
			SpeedBonusEnabled:    false,
			SpeedBonusMax:        0,
			StreakBonusEnabled:   false,
			StreakStepBonus:      0,
			StreakMaxCap:         1,
			DifficultyMultiplier: false,
			NegativePenalty:      0,
			MinScore:             0,
			ImmediateFeedback:    true,
			AllowPause:           true,
			AllowSkip:            true,
		},
	}
}

func (h practiceModeHandler) NormalizeRules(raw json.RawMessage, caller *contracts.Principal) (SessionRules, error) {
	desc := h.Descriptor()
	rules, err := mergeAndClampRules(desc.DefaultRules, raw, desc.Capabilities, caller)
	if err != nil {
		return SessionRules{}, err
	}
	// Practice always guarantees immediate feedback & explanation visibility cleanly (locks checked answers).
	rules.ImmediateFeedback = true
	rules.RevealTiming = RevealImmediate
	rules.AllowAnswerChange = false
	return rules, nil
}

func (practiceModeHandler) QuestionDuration(SessionRules, contracts.QuestionSettings) time.Duration {
	return 0
}

func (practiceModeHandler) SpeedWindow(SessionRules, contracts.QuestionSettings) time.Duration {
	return 0
}

func (practiceModeHandler) SessionDuration(SessionRules) time.Duration {
	return 0
}

func (practiceModeHandler) RequiresTotalDenominator() bool {
	return false
}

// timeAttackModeHandler implements fast global-clock solo challenges with soft per-question speed windows.
type timeAttackModeHandler struct{}

func (timeAttackModeHandler) Descriptor() ModeDescriptor {
	return ModeDescriptor{
		ID:             ModeTimeAttack,
		Group:          "solo",
		NameKey:        "game.mode.time_attack.name",
		DescriptionKey: "game.mode.time_attack.desc",
		Capabilities: ModeCapabilities{
			UsesPerQuestionTimer:    false,
			UsesGlobalTimer:         true,
			SupportsTopicFilter:     true,
			SupportsReviewFilter:    false,
			SupportsPause:           false,
			SupportsSkip:            true,
			SupportsImmediateReview: false,
			SupportsScoring:         true,
			SupportsSurvival:        false,
			SupportsFreeSheet:       true,
		},
		DefaultRules: SessionRules{
			QuestionLimit:        0,
			ReviewFilter:         ReviewAll,
			NavigationMode:       NavSequential,
			AllowAnswerChange:    false,
			RevealTiming:         RevealOnGameEnd,
			MaxLives:             0,
			ShuffleQuestions:     true,
			ShuffleOptions:       true,
			QuestionTimeLimitSec: 0,
			GlobalTimeLimitSec:   180,
			SpeedBonusEnabled:    true,
			SpeedBonusMax:        50,
			StreakBonusEnabled:   true,
			StreakStepBonus:      10,
			StreakMaxCap:         5,
			DifficultyMultiplier: true,
			NegativePenalty:      0,
			MinScore:             0,
			ImmediateFeedback:    false,
			AllowPause:           false,
			AllowSkip:            true,
		},
	}
}

func (h timeAttackModeHandler) NormalizeRules(raw json.RawMessage, caller *contracts.Principal) (SessionRules, error) {
	desc := h.Descriptor()
	return mergeAndClampRules(desc.DefaultRules, raw, desc.Capabilities, caller)
}

func (timeAttackModeHandler) QuestionDuration(SessionRules, contracts.QuestionSettings) time.Duration {
	return 0
}

func (timeAttackModeHandler) SpeedWindow(rules SessionRules, qSettings contracts.QuestionSettings) time.Duration {
	if rules.NavigationMode == NavFreeSheet {
		return 0
	}
	return time.Duration(resolvePerQuestionSeconds(rules, qSettings)) * time.Second
}

func (timeAttackModeHandler) SessionDuration(rules SessionRules) time.Duration {
	sec := rules.GlobalTimeLimitSec
	if sec <= 0 {
		sec = 180
	}
	return time.Duration(sec) * time.Second
}

func (timeAttackModeHandler) RequiresTotalDenominator() bool {
	return false
}

// survivalModeHandler implements limited-lives sequential gameplay where errors or timeouts deduct lives until elimination.
type survivalModeHandler struct{}

func (survivalModeHandler) Descriptor() ModeDescriptor {
	return ModeDescriptor{
		ID:             ModeSurvival,
		Group:          "solo",
		NameKey:        "game.mode.survival.name",
		DescriptionKey: "game.mode.survival.desc",
		Capabilities: ModeCapabilities{
			UsesPerQuestionTimer:    true,
			UsesGlobalTimer:         false,
			SupportsTopicFilter:     true,
			SupportsReviewFilter:    false,
			SupportsPause:           true,
			SupportsSkip:            false,
			SupportsImmediateReview: true,
			SupportsScoring:         true,
			SupportsSurvival:        true,
			SupportsFreeSheet:       false,
		},
		DefaultRules: SessionRules{
			QuestionLimit:        0,
			ReviewFilter:         ReviewAll,
			NavigationMode:       NavSequential,
			AllowAnswerChange:    false,
			RevealTiming:         RevealImmediate,
			MaxLives:             defaultSurvivalLives,
			ShuffleQuestions:     true,
			ShuffleOptions:       true,
			QuestionTimeLimitSec: defaultFallbackTimeSec,
			GlobalTimeLimitSec:   0,
			SpeedBonusEnabled:    true,
			SpeedBonusMax:        50,
			StreakBonusEnabled:   true,
			StreakStepBonus:      10,
			StreakMaxCap:         5,
			DifficultyMultiplier: true,
			NegativePenalty:      0,
			MinScore:             0,
			ImmediateFeedback:    true,
			AllowPause:           true,
			AllowSkip:            false,
		},
	}
}

func (h survivalModeHandler) NormalizeRules(raw json.RawMessage, caller *contracts.Principal) (SessionRules, error) {
	desc := h.Descriptor()
	rules, err := mergeAndClampRules(desc.DefaultRules, raw, desc.Capabilities, caller)
	if err != nil {
		return SessionRules{}, err
	}
	if rules.MaxLives <= 0 {
		rules.MaxLives = 1
	}
	return rules, nil
}

func (survivalModeHandler) QuestionDuration(rules SessionRules, qSettings contracts.QuestionSettings) time.Duration {
	return time.Duration(resolvePerQuestionSeconds(rules, qSettings)) * time.Second
}

func (survivalModeHandler) SpeedWindow(rules SessionRules, qSettings contracts.QuestionSettings) time.Duration {
	return time.Duration(resolvePerQuestionSeconds(rules, qSettings)) * time.Second
}

func (survivalModeHandler) SessionDuration(SessionRules) time.Duration {
	return 0
}

func (survivalModeHandler) RequiresTotalDenominator() bool {
	return false
}

