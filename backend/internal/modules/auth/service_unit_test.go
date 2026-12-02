package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/auth"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

type memAuthRepo struct {
	usersByID     map[uuid.UUID]sqlcgen.User
	refreshTokens map[string]sqlcgen.RefreshToken
}

func newMemAuthRepo() *memAuthRepo {
	return &memAuthRepo{
		usersByID:     make(map[uuid.UUID]sqlcgen.User),
		refreshTokens: make(map[string]sqlcgen.RefreshToken),
	}
}

func (m *memAuthRepo) CreateUser(_ context.Context, arg sqlcgen.CreateUserParams) (sqlcgen.User, error) {
	u := sqlcgen.User{
		ID:           arg.ID,
		Email:        arg.Email,
		Username:     arg.Username,
		PasswordHash: arg.PasswordHash,
		Role:         arg.Role,
		Status:       arg.Status,
		CreatedAt:    arg.CreatedAt,
		UpdatedAt:    arg.UpdatedAt,
	}
	m.usersByID[u.ID] = u
	return u, nil
}

func (m *memAuthRepo) GetUserByEmailOrUsername(_ context.Context, identifier string) (sqlcgen.User, error) {
	for _, u := range m.usersByID {
		if u.Email == identifier || u.Username == identifier {
			return u, nil
		}
	}
	return sqlcgen.User{}, pgx.ErrNoRows
}

func (m *memAuthRepo) GetUserByID(_ context.Context, id uuid.UUID) (sqlcgen.User, error) {
	u, ok := m.usersByID[id]
	if !ok {
		return sqlcgen.User{}, pgx.ErrNoRows
	}
	return u, nil
}

func (m *memAuthRepo) CreateRefreshToken(_ context.Context, arg sqlcgen.CreateRefreshTokenParams) (sqlcgen.RefreshToken, error) {
	rt := sqlcgen.RefreshToken{
		ID:        arg.ID,
		UserID:    arg.UserID,
		TokenHash: arg.TokenHash,
		ExpiresAt: arg.ExpiresAt,
		CreatedAt: arg.CreatedAt,
	}
	m.refreshTokens[rt.TokenHash] = rt
	return rt, nil
}

func (m *memAuthRepo) GetRefreshTokenByHash(_ context.Context, tokenHash string) (sqlcgen.RefreshToken, error) {
	rt, ok := m.refreshTokens[tokenHash]
	if !ok {
		return sqlcgen.RefreshToken{}, pgx.ErrNoRows
	}
	return rt, nil
}

func (m *memAuthRepo) ConsumeRefreshTokenByHash(_ context.Context, arg sqlcgen.ConsumeRefreshTokenByHashParams) (sqlcgen.RefreshToken, error) {
	rt, ok := m.refreshTokens[arg.TokenHash]
	if !ok || rt.RevokedAt != nil {
		return sqlcgen.RefreshToken{}, pgx.ErrNoRows
	}
	rt.RevokedAt = arg.RevokedAt
	m.refreshTokens[arg.TokenHash] = rt
	return rt, nil
}

func (m *memAuthRepo) RevokeRefreshTokenByHash(_ context.Context, arg sqlcgen.RevokeRefreshTokenByHashParams) error {
	if rt, ok := m.refreshTokens[arg.TokenHash]; ok {
		rt.RevokedAt = arg.RevokedAt
		m.refreshTokens[arg.TokenHash] = rt
	}
	return nil
}

func (m *memAuthRepo) RevokeAllUserRefreshTokens(_ context.Context, arg sqlcgen.RevokeAllUserRefreshTokensParams) error {
	for k, rt := range m.refreshTokens {
		if rt.UserID == arg.UserID && rt.RevokedAt == nil {
			rt.RevokedAt = arg.RevokedAt
			m.refreshTokens[k] = rt
		}
	}
	return nil
}

type unitPolicyProvider struct {
	policy contracts.AccessPolicy
}

func (u unitPolicyProvider) Capabilities(context.Context) (contracts.AccessPolicy, error) {
	return u.policy, nil
}

func TestAuthServiceUnit_RegisterLoginGuestAndRoleReader(t *testing.T) {
	repo := newMemAuthRepo()
	clk := clock.NewFixed(time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC))
	policy := contracts.DefaultAccessPolicy()
	cfg := config.Config{
		JWTSecret:     "unit-test-secret-key-at-least-32-chars",
		JWTAccessTTL:  15 * time.Minute,
		JWTRefreshTTL: 24 * time.Hour,
	}
	svc := auth.NewServiceWithRepository(cfg, clk, repo, nil, unitPolicyProvider{policy: policy})

	// 1. Register + login + userRoleReader roundtrip
	regRes, err := svc.Register(context.Background(), auth.RegisterInput{
		Email:    "learner@cobham.dev",
		Username: "learner01",
		Password: "StrongPassword!123",
	})
	if err != nil {
		t.Fatalf("Register error: %v", err)
	}
	if regRes.AccessToken == "" || regRes.RefreshToken == "" {
		t.Fatalf("expected non-empty tokens on open registration")
	}

	roleReader := auth.NewUserRoleReader(repo)
	role, err := roleReader.GetUserRole(context.Background(), regRes.User.ID)
	if err != nil || role != contracts.RolePlayer {
		t.Fatalf("expected RolePlayer from UserRoleReader, got role=%q err=%v", role, err)
	}

	// 2. Login on nonexistent account must safely return ERR_INVALID_CREDENTIALS
	_, err = svc.Login(context.Background(), auth.LoginInput{
		Identifier: "missing@cobham.dev",
		Password:   "StrongPassword!123",
	})
	if appErr := apperr.FromError(err); appErr == nil || appErr.Code != apperr.ErrInvalidCredentials {
		t.Fatalf("expected ERR_INVALID_CREDENTIALS on missing account, got %v", err)
	}

	// 3. Valid login succeeds
	loginRes, err := svc.Login(context.Background(), auth.LoginInput{
		Identifier: "learner01",
		Password:   "StrongPassword!123",
	})
	if err != nil || loginRes.AccessToken == "" {
		t.Fatalf("expected valid login, got err=%v", err)
	}

	// 4. Guest join returns room-scoped principal when roomCode is supplied
	guestRes, err := svc.GuestJoin(context.Background(), auth.GuestJoinInput{
		Nickname: "Minh Anh",
		RoomCode: "ab12cd",
	})
	if err != nil || guestRes.Principal.RoomCode != "AB12CD" || !guestRes.Principal.IsGuestPrincipal() {
		t.Fatalf("expected room-scoped guest principal, got %+v err=%v", guestRes, err)
	}
}
