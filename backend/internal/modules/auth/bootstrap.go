package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

// EnsureBootstrapAdmin creates an initial active admin account when zero active admins exist.
func EnsureBootstrapAdmin(ctx context.Context, q *sqlcgen.Queries, email, username, password string) error {
	count, err := q.CountActiveAdmins(ctx)
	if err != nil {
		return fmt.Errorf("count active admins: %w", err)
	}
	if count > 0 {
		return nil
	}

	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	cleanUser := strings.TrimSpace(username)
	if cleanEmail == "" || cleanUser == "" || strings.TrimSpace(password) == "" {
		return errors.New("bootstrap admin email, username, and password must not be empty")
	}

	hash, err := HashPassword(password)
	if err != nil {
		return fmt.Errorf("hash bootstrap admin password: %w", err)
	}

	now := time.Now().UTC()
	_, err = q.CreateUser(ctx, sqlcgen.CreateUserParams{
		ID:           uuid.New(),
		Email:        cleanEmail,
		Username:     cleanUser,
		PasswordHash: hash,
		Role:         contracts.RoleAdmin,
		Status:       contracts.StatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		return fmt.Errorf("insert bootstrap admin: %w", err)
	}
	return nil
}
