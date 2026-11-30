// Package admin implements governance operations for access policies, user accounts, categories, and audit logs.
package admin

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

// SettingsResponse wraps the platform AccessPolicy returned to admin clients.
type SettingsResponse struct {
	AccessPolicy contracts.AccessPolicy `json:"access_policy"`
}

// AdminUserDTO summarizes an account and its platform activity counts for governance views.
type AdminUserDTO struct {
	ID             uuid.UUID `json:"id"`
	Email          string    `json:"email"`
	Username       string    `json:"username"`
	Role           string    `json:"role"`
	Status         string    `json:"status"`
	QuizzesOwned   int64     `json:"quizzesOwned"`
	SessionsPlayed int64     `json:"sessionsPlayed"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// ListUsersFilter specifies search, role, status, and pagination options for user queries.
type ListUsersFilter struct {
	Search string
	Role   string
	Status string
	Limit  int32
	Offset int32
}

// ListUsersResult contains a page of AdminUserDTO items and the total matching count.
type ListUsersResult struct {
	Users []AdminUserDTO `json:"users"`
	Total int64          `json:"total"`
}

// CreateUserInput defines payload fields for POST /admin/users.
type CreateUserInput struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
	Status   string `json:"status"`
}

// UpdateUserInput defines optional role and status updates for PATCH /admin/users/:id.
type UpdateUserInput struct {
	Role   *string `json:"role,omitempty"`
	Status *string `json:"status,omitempty"`
}

// ResetPasswordInput defines payload fields for POST /admin/users/:id/reset-password.
type ResetPasswordInput struct {
	Password string `json:"password"`
}

// CategoryDTO represents a quiz category managed from the Admin Dashboard.
type CategoryDTO struct {
	ID          uuid.UUID `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	OrderIndex  int32     `json:"orderIndex"`
	IsActive    bool      `json:"isActive"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// CreateCategoryInput defines payload fields for POST /admin/categories.
type CreateCategoryInput struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	OrderIndex  int32  `json:"orderIndex"`
	IsActive    bool   `json:"isActive"`
}

// UpdateCategoryInput defines partial updates for PATCH /admin/categories/:id.
type UpdateCategoryInput struct {
	Slug        *string `json:"slug,omitempty"`
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	OrderIndex  *int32  `json:"orderIndex,omitempty"`
	IsActive    *bool   `json:"isActive,omitempty"`
}

// AuditLogDTO represents a single immutable admin governance event.
type AuditLogDTO struct {
	ID            uuid.UUID       `json:"id"`
	ActorID       *uuid.UUID      `json:"actorId,omitempty"`
	ActorUsername string          `json:"actorUsername"`
	ActorEmail    string          `json:"actorEmail"`
	Action        string          `json:"action"`
	TargetID      string          `json:"targetId"`
	Payload       json.RawMessage `json:"payload"`
	CreatedAt     time.Time       `json:"createdAt"`
}
