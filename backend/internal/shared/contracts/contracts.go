// Package contracts defines Single-Source-of-Truth shared domain contracts, roles, capabilities, and cross-module interfaces.
package contracts

import (
	"context"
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
	RoleCapabilities      RoleCapabilities `json:"role_capabilities"`
}

// DefaultAccessPolicy returns the canonical initial platform access policy.
func DefaultAccessPolicy() AccessPolicy {
	return AccessPolicy{
		RegistrationMode:      RegistrationOpen,
		DefaultRegisteredRole: RolePlayer,
		AllowGuestJoin:        true,
		AllowAnonymousSolo:    true,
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

// RouteAuth protects HTTP routes with authentication and role checks without coupling feature modules.
type RouteAuth interface {
	// RequireAuth verifies the caller's Bearer JWT and active account status.
	RequireAuth(next http.Handler) http.Handler
	// RequireRole restricts route access to principals holding one of roles.
	RequireRole(roles ...string) func(http.Handler) http.Handler
}
