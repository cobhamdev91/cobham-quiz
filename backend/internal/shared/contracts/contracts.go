// Package contracts defines Single-Source-of-Truth shared domain contracts, roles, capabilities, and cross-module interfaces.
package contracts

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
)

// System settings keys stored in system_settings.
const (
	// SystemSettingAccessPolicyKey is the JSONB key storing the live AccessPolicy configuration.
	SystemSettingAccessPolicyKey = "access_policy"
)

// User and session roles.
const (
	RoleGuest   = "guest"
	RolePlayer  = "player"
	RoleCreator = "creator"
	RoleAdmin   = "admin"
)

// Account lifecycle statuses.
const (
	StatusActive   = "active"
	StatusPending  = "pending"
	StatusDisabled = "disabled"
)

// Registration modes governed by AccessPolicy.
const (
	RegistrationOpen     = "open"
	RegistrationClosed   = "closed"
	RegistrationApproval = "approval"
)

// Capability keys evaluated by authorization middleware.
const (
	CapCreateQuiz     = "can_create_quiz"
	CapHostRoom       = "can_host_room"
	CapPlayPublicSolo = "can_play_public_solo"
)

// RolePermissions defines configurable capabilities for a single registered role.
type RolePermissions struct {
	CanCreateQuiz     bool `json:"can_create_quiz"`
	CanHostRoom       bool `json:"can_host_room"`
	CanPlayPublicSolo bool `json:"can_play_public_solo"`
}

// RoleCapabilities maps non-admin registered roles to their permission sets.
type RoleCapabilities struct {
	Player  RolePermissions `json:"player"`
	Creator RolePermissions `json:"creator"`
}

// AccessPolicy defines admin-configurable registration, guest, solo, and role capability rules.
type AccessPolicy struct {
	RegistrationMode      string           `json:"registration_mode"`
	DefaultRegisteredRole string           `json:"default_registered_role"`
	AllowGuestJoin        bool             `json:"allow_guest_join"`
	AllowAnonymousSolo    bool             `json:"allow_anonymous_solo"`
	AllowWanRooms         bool             `json:"allow_wan_rooms"`
	RoleCapabilities      RoleCapabilities `json:"role_capabilities"`
}

// UnmarshalJSON decodes AccessPolicy while keeping AllowWanRooms enabled for legacy JSON rows omitting the field.
func (p *AccessPolicy) UnmarshalJSON(data []byte) error {
	type accessPolicyWire struct {
		RegistrationMode      string           `json:"registration_mode"`
		DefaultRegisteredRole string           `json:"default_registered_role"`
		AllowGuestJoin        bool             `json:"allow_guest_join"`
		AllowAnonymousSolo    bool             `json:"allow_anonymous_solo"`
		AllowWanRooms         *bool            `json:"allow_wan_rooms"`
		RoleCapabilities      RoleCapabilities `json:"role_capabilities"`
	}
	var raw accessPolicyWire
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	allowWan := true
	if raw.AllowWanRooms != nil {
		allowWan = *raw.AllowWanRooms
	}
	*p = AccessPolicy{
		RegistrationMode:      raw.RegistrationMode,
		DefaultRegisteredRole: raw.DefaultRegisteredRole,
		AllowGuestJoin:        raw.AllowGuestJoin,
		AllowAnonymousSolo:    raw.AllowAnonymousSolo,
		AllowWanRooms:         allowWan,
		RoleCapabilities:      raw.RoleCapabilities,
	}
	return nil
}

// DefaultAccessPolicy returns the canonical initial platform access policy.
func DefaultAccessPolicy() AccessPolicy {
	return AccessPolicy{
		RegistrationMode:      RegistrationOpen,
		DefaultRegisteredRole: RolePlayer,
		AllowGuestJoin:        true,
		AllowAnonymousSolo:    true,
		AllowWanRooms:         true,
		RoleCapabilities: RoleCapabilities{
			Player: RolePermissions{
				CanCreateQuiz:     false,
				CanHostRoom:       true,
				CanPlayPublicSolo: true,
			},
			Creator: RolePermissions{
				CanCreateQuiz:     true,
				CanHostRoom:       true,
				CanPlayPublicSolo: true,
			},
		},
	}
}

// EffectiveCapabilities computes the capability map for a role under the current policy.
func (p AccessPolicy) EffectiveCapabilities(role string) map[string]bool {
	switch role {
	case RoleAdmin:
		return map[string]bool{
			CapCreateQuiz:     true,
			CapHostRoom:       true,
			CapPlayPublicSolo: true,
		}
	case RoleCreator:
		return map[string]bool{
			CapCreateQuiz:     p.RoleCapabilities.Creator.CanCreateQuiz,
			CapHostRoom:       p.RoleCapabilities.Creator.CanHostRoom,
			CapPlayPublicSolo: p.RoleCapabilities.Creator.CanPlayPublicSolo,
		}
	case RolePlayer:
		return map[string]bool{
			CapCreateQuiz:     p.RoleCapabilities.Player.CanCreateQuiz,
			CapHostRoom:       p.RoleCapabilities.Player.CanHostRoom,
			CapPlayPublicSolo: p.RoleCapabilities.Player.CanPlayPublicSolo,
		}
	case RoleGuest:
		return map[string]bool{
			CapCreateQuiz:     false,
			CapHostRoom:       false,
			CapPlayPublicSolo: p.AllowAnonymousSolo,
		}
	default:
		return map[string]bool{}
	}
}

// Principal represents the authenticated account or guest identity attached to a request context.
type Principal struct {
	UserID       uuid.UUID       `json:"user_id"`
	Email        string          `json:"email,omitempty"`
	Username     string          `json:"username,omitempty"`
	Role         string          `json:"role"`
	Status       string          `json:"status,omitempty"`
	IsGuest      bool            `json:"is_guest"`
	GuestName    string          `json:"guest_name,omitempty"`
	RoomCode     string          `json:"room_code,omitempty"`
	Capabilities map[string]bool `json:"capabilities"`
}

type principalContextKey struct{}

// ContextWithPrincipal stores principal inside ctx.
func ContextWithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, p)
}

// PrincipalFromContext retrieves the authenticated Principal from ctx, if present.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalContextKey{}).(Principal)
	return p, ok
}

// PolicyProvider supplies the active AccessPolicy to decoupled modules.
type PolicyProvider interface {
	// Capabilities returns the current live AccessPolicy.
	Capabilities(ctx context.Context) (AccessPolicy, error)
}

// PolicyInvalidator clears cached AccessPolicy entries after admin updates.
type PolicyInvalidator interface {
	// InvalidatePolicyCache invalidates any cached AccessPolicy representation.
	InvalidatePolicyCache(ctx context.Context) error
}

// SessionRevoker revokes active user sessions immediately across database and cache stores.
type SessionRevoker interface {
	// RevokeUserSessions revokes all active refresh tokens and marks user access revoked immediately.
	RevokeUserSessions(ctx context.Context, userID uuid.UUID) error
}

// RouteAuth protects HTTP routes with authentication, optional authentication, and permission checks without coupling feature modules.
type RouteAuth interface {
	// RequireAuth verifies the caller's Bearer JWT and active account status.
	RequireAuth(next http.Handler) http.Handler
	// OptionalAuth attaches Principal when a valid Bearer JWT is present and proceeds anonymously otherwise.
	OptionalAuth(next http.Handler) http.Handler
	// RequireRole restricts route access to principals holding one of roles.
	RequireRole(roles ...string) func(http.Handler) http.Handler
	// RequireCapability restricts route access to principals holding the named live capability flag.
	RequireCapability(capKey string) func(http.Handler) http.Handler
}

// Supported MVP question types evaluated by QuestionEngine.
const (
	// QuestionTypeSingleChoice represents a multiple-option single-answer question.
	QuestionTypeSingleChoice = "single_choice"
	// QuestionTypeMultipleChoice represents a multi-select question supporting optional partial credit.
	QuestionTypeMultipleChoice = "multiple_choice"
	// QuestionTypeTrueFalse represents a binary boolean question.
	QuestionTypeTrueFalse = "true_false"
	// QuestionTypeShortAnswer represents a text answer checked against accepted canonical variants.
	QuestionTypeShortAnswer = "short_answer"
	// QuestionTypeFillBlank represents an inline-blank text completion question supporting partial credit.
	QuestionTypeFillBlank = "fill_blank"
	// QuestionTypeMatching represents a left-right pair matching question supporting partial credit.
	QuestionTypeMatching = "matching"
)

// QuestionSettings configures difficulty, scoring, timing, and partial-credit rules for a question.
type QuestionSettings struct {
	Difficulty    string `json:"difficulty"`
	BasePoints    int    `json:"basePoints"`
	TimeLimit     int    `json:"timeLimit"`
	PartialCredit bool   `json:"partialCredit"`
}

// EvaluationResult holds the deterministic grading output for a single learner submission.
type EvaluationResult struct {
	IsCorrect        bool           `json:"isCorrect"`
	CorrectnessRatio float64        `json:"correctnessRatio"`
	CanonicalKey     string         `json:"canonicalKey"`
	Feedback         map[string]any `json:"feedback,omitempty"`
}

// QuestionEngine defines the cross-module contract for validating, projecting, canonicalizing, and scoring questions.
type QuestionEngine interface {
	// ValidateDefinition verifies question content and answer schema invariants for qType.
	ValidateDefinition(qType string, content, answerSchema json.RawMessage) error
	// BuildPublicPayload projects safe question content for learners without exposing answer schema fields.
	BuildPublicPayload(qType string, content json.RawMessage, shuffleSeed int64, shuffleOptions bool) (json.RawMessage, error)
	// Evaluate deterministically grades a learner submission against answerSchema using question settings.
	Evaluate(qType string, answerSchema json.RawMessage, settings QuestionSettings, submission json.RawMessage) (EvaluationResult, error)
	// CanonicalKey computes a deterministic normalized grouping key for live answer analytics.
	CanonicalKey(qType string, submission json.RawMessage) (string, error)
}
