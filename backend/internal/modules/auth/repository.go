package auth

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// Repository defines the narrow persistence operations required by auth.Service.
type Repository interface {
	// CreateUser persists a newly registered user account.
	CreateUser(ctx context.Context, arg sqlcgen.CreateUserParams) (sqlcgen.User, error)
	// GetUserByEmailOrUsername looks up an account matching email or username.
	GetUserByEmailOrUsername(ctx context.Context, identifier string) (sqlcgen.User, error)
	// GetUserByID fetches a user record by UUID.
	GetUserByID(ctx context.Context, id uuid.UUID) (sqlcgen.User, error)
	// CreateRefreshToken inserts a hashed refresh token record.
	CreateRefreshToken(ctx context.Context, arg sqlcgen.CreateRefreshTokenParams) (sqlcgen.RefreshToken, error)
	// GetRefreshTokenByHash looks up a refresh token record by its SHA-256 hex hash.
	GetRefreshTokenByHash(ctx context.Context, tokenHash string) (sqlcgen.RefreshToken, error)
	// ConsumeRefreshTokenByHash atomically revokes a single active refresh token upon rotation.
	ConsumeRefreshTokenByHash(ctx context.Context, arg sqlcgen.ConsumeRefreshTokenByHashParams) (sqlcgen.RefreshToken, error)
	// RevokeRefreshTokenByHash marks an explicit refresh token revoked during logout.
	RevokeRefreshTokenByHash(ctx context.Context, arg sqlcgen.RevokeRefreshTokenByHashParams) error
	// RevokeAllUserRefreshTokens revokes all outstanding refresh tokens owned by a user.
	RevokeAllUserRefreshTokens(ctx context.Context, arg sqlcgen.RevokeAllUserRefreshTokensParams) error
}

// UserRoleLookup defines the minimal query needed to satisfy contracts.UserRoleReader.
type UserRoleLookup interface {
	// GetUserByID fetches a user record by UUID.
	GetUserByID(ctx context.Context, id uuid.UUID) (sqlcgen.User, error)
}

type userRoleReader struct {
	repo UserRoleLookup
}

// NewUserRoleReader adapts auth persistence to contracts.UserRoleReader without leaking raw user SQL to sibling modules.
func NewUserRoleReader(repo UserRoleLookup) contracts.UserRoleReader {
	return &userRoleReader{repo: repo}
}

func (r *userRoleReader) GetUserRole(ctx context.Context, userID uuid.UUID) (string, error) {
	if r == nil || r.repo == nil {
		return "", apperr.Internal(errors.New("user role reader not initialized"))
	}
	u, err := r.repo.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", apperr.NotFound(map[string]any{"resource": "user"})
		}
		return "", apperr.Internal(err)
	}
	return u.Role, nil
}
