package auth

import (
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

// RefreshCookieName is the HttpOnly cookie carrying the opaque refresh token.
const RefreshCookieName = "cobham_refresh"

// Principal aliases the shared authenticated identity attached to request contexts.
type Principal = contracts.Principal

// UserDTO represents sanitized user profile fields returned by auth endpoints.
type UserDTO struct {
	ID           uuid.UUID       `json:"id"`
	Email        string          `json:"email"`
	Username     string          `json:"username"`
	Role         string          `json:"role"`
	Status       string          `json:"status"`
	Capabilities map[string]bool `json:"capabilities"`
	CreatedAt    time.Time       `json:"createdAt"`
}

// RegisterInput contains payload fields for POST /auth/register.
type RegisterInput struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginInput contains payload fields for POST /auth/login.
type LoginInput struct {
	Identifier string `json:"identifier"`
	Email      string `json:"email,omitempty"`
	Password   string `json:"password"`
}

// GuestJoinInput contains payload fields for POST /auth/guest.
type GuestJoinInput struct {
	Nickname string `json:"nickname"`
	RoomCode string `json:"roomCode,omitempty"`
}

// AuthResult contains the tokens and user metadata produced by register, login, or refresh.
type AuthResult struct {
	PendingApproval bool    `json:"pendingApproval,omitempty"`
	AccessToken     string  `json:"accessToken,omitempty"`
	RefreshToken    string  `json:"-"`
	User            UserDTO `json:"user"`
}

// GuestAuthResult contains the guest JWT and ephemeral guest Principal.
type GuestAuthResult struct {
	AccessToken string    `json:"accessToken"`
	Principal   Principal `json:"user"`
}
