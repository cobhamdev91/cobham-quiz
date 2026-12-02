package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	goredis "github.com/redis/go-redis/v9"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/security"
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)

// Service orchestrates registration, credential login, refresh rotation, guest tokens, and session revocation.
type Service struct {
	cfg    config.Config
	clk    clock.Clock
	q      Repository
	rdb    *goredis.Client
	policy contracts.PolicyProvider
	jwt    *tokenManager
}

// NewService constructs an auth Service backed by *sqlcgen.Queries or any Repository implementation.
func NewService(
	cfg config.Config,
	clk clock.Clock,
	q Repository,
	rdb *goredis.Client,
	policy contracts.PolicyProvider,
) *Service {
	return NewServiceWithRepository(cfg, clk, q, rdb, policy)
}

// NewServiceWithRepository constructs an auth Service using an injected Repository port.
func NewServiceWithRepository(
	cfg config.Config,
	clk clock.Clock,
	repo Repository,
	rdb *goredis.Client,
	policy contracts.PolicyProvider,
) *Service {
	if clk == nil {
		clk = clock.RealClock{}
	}
	if cfg.JWTRefreshTTL <= 0 {
		cfg.JWTRefreshTTL = 7 * 24 * time.Hour
	}
	return &Service{
		cfg:    cfg,
		clk:    clk,
		q:      repo,
		rdb:    rdb,
		policy: policy,
		jwt:    newTokenManager(cfg.JWTSecret, cfg.JWTAccessTTL, clk),
	}
}

// Config returns the active runtime config used by HTTP handlers for cookie attributes.
func (s *Service) Config() config.Config {
	return s.cfg
}

// VerifiedSubjectFromAuthHeader returns a stable subject key only when header carries a valid signed JWT.
func (s *Service) VerifiedSubjectFromAuthHeader(header string) string {
	raw, ok := extractBearerToken(header)
	if !ok {
		return ""
	}
	_, uid, err := s.jwt.parseAccessToken(raw)
	if err != nil {
		return ""
	}
	return "user:" + uid.String()
}

// Register creates a new user account subject to the live AccessPolicy registration_mode.
func (s *Service) Register(ctx context.Context, in RegisterInput) (AuthResult, error) {
	policy, err := s.currentPolicy(ctx)
	if err != nil {
		return AuthResult{}, err
	}
	if policy.RegistrationMode == contracts.RegistrationClosed {
		return AuthResult{}, apperr.Forbidden(apperr.ErrRegistrationDisabled, nil)
	}

	email, err := normalizeAndValidateEmail(in.Email)
	if err != nil {
		return AuthResult{}, err
	}
	username := strings.TrimSpace(in.Username)
	if !usernamePattern.MatchString(username) {
		return AuthResult{}, apperr.Validation(map[string]any{"field": "username", "reason": "invalid_format"})
	}
	if len(in.Password) < 8 || len(in.Password) > 128 {
		return AuthResult{}, apperr.Validation(map[string]any{"field": "password", "minLength": 8})
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return AuthResult{}, apperr.Internal(err)
	}

	status := contracts.StatusActive
	if policy.RegistrationMode == contracts.RegistrationApproval {
		status = contracts.StatusPending
	}

	role := policy.DefaultRegisteredRole
	if role != contracts.RolePlayer && role != contracts.RoleCreator {
		role = contracts.RolePlayer
	}

	now := s.clk.Now()
	user, err := s.q.CreateUser(ctx, sqlcgen.CreateUserParams{
		ID:           uuid.New(),
		Email:        email,
		Username:     username,
		PasswordHash: hash,
		Role:         role,
		Status:       status,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		return AuthResult{}, mapUserConflictError(err)
	}

	dto := buildUserDTO(user, policy)
	if status == contracts.StatusPending {
		return AuthResult{
			PendingApproval: true,
			User:            dto,
		}, nil
	}

	accessToken, refreshToken, err := s.issueTokenPair(ctx, user, policy)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{
		PendingApproval: false,
		AccessToken:     accessToken,
		RefreshToken:    refreshToken,
		User:            dto,
	}, nil
}

// Login authenticates an existing user by email or username and issues an access/refresh token pair.
func (s *Service) Login(ctx context.Context, in LoginInput) (AuthResult, error) {
	identifier := strings.TrimSpace(in.Identifier)
	if identifier == "" {
		identifier = strings.TrimSpace(in.Email)
	}
	if identifier == "" || in.Password == "" {
		return AuthResult{}, apperr.Validation(map[string]any{"reason": "missing_credentials"})
	}

	user, err := s.q.GetUserByEmailOrUsername(ctx, identifier)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			security.DummyVerifyPassword()
			return AuthResult{}, apperr.Unauthorized(apperr.ErrInvalidCredentials)
		}
		return AuthResult{}, apperr.Internal(err)
	}

	if !VerifyPassword(in.Password, user.PasswordHash) {
		return AuthResult{}, apperr.Unauthorized(apperr.ErrInvalidCredentials)
	}

	if err := ensureActiveUserStatus(user.Status); err != nil {
		return AuthResult{}, err
	}

	policy, err := s.currentPolicy(ctx)
	if err != nil {
		return AuthResult{}, err
	}

	accessToken, refreshToken, err := s.issueTokenPair(ctx, user, policy)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		User:         buildUserDTO(user, policy),
	}, nil
}

// Refresh rotates a valid refresh token and issues a fresh access JWT after verifying live user status.
func (s *Service) Refresh(ctx context.Context, rawRefreshToken string) (AuthResult, error) {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return AuthResult{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}

	tokenHash := security.HashToken(rawRefreshToken)
	rt, err := s.q.GetRefreshTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, apperr.Unauthorized(apperr.ErrUnauthorized)
		}
		return AuthResult{}, apperr.Internal(err)
	}

	now := s.clk.Now()
	if rt.RevokedAt != nil || !rt.ExpiresAt.After(now) {
		return AuthResult{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}

	user, err := s.q.GetUserByID(ctx, rt.UserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, apperr.Unauthorized(apperr.ErrUnauthorized)
		}
		return AuthResult{}, apperr.Internal(err)
	}

	if err := ensureActiveUserStatus(user.Status); err != nil {
		return AuthResult{}, err
	}

	if revoked, err := s.isIssuedBeforeRevocation(ctx, user.ID, rt.CreatedAt.UnixNano()); err != nil {
		return AuthResult{}, err
	} else if revoked {
		return AuthResult{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}

	if _, err := s.q.ConsumeRefreshTokenByHash(ctx, sqlcgen.ConsumeRefreshTokenByHashParams{
		TokenHash: tokenHash,
		RevokedAt: &now,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, apperr.Unauthorized(apperr.ErrUnauthorized)
		}
		return AuthResult{}, apperr.Internal(err)
	}

	policy, err := s.currentPolicy(ctx)
	if err != nil {
		return AuthResult{}, err
	}

	accessToken, newRefreshToken, err := s.issueTokenPair(ctx, user, policy)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{
		AccessToken:  accessToken,
		RefreshToken: newRefreshToken,
		User:         buildUserDTO(user, policy),
	}, nil
}

// Logout revokes the supplied refresh token if present.
func (s *Service) Logout(ctx context.Context, rawRefreshToken string) error {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return nil
	}
	now := s.clk.Now()
	if err := s.q.RevokeRefreshTokenByHash(ctx, sqlcgen.RevokeRefreshTokenByHashParams{
		TokenHash: security.HashToken(rawRefreshToken),
		RevokedAt: &now,
	}); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// GuestJoin issues a short-lived guest JWT when allow_guest_join is enabled by policy.
func (s *Service) GuestJoin(ctx context.Context, in GuestJoinInput) (GuestAuthResult, error) {
	policy, err := s.currentPolicy(ctx)
	if err != nil {
		return GuestAuthResult{}, err
	}
	if !policy.AllowGuestJoin {
		return GuestAuthResult{}, apperr.Forbidden(apperr.ErrGuestJoinDisabled, nil)
	}

	nickname := strings.TrimSpace(in.Nickname)
	if len([]rune(nickname)) < 2 || len([]rune(nickname)) > 32 {
		return GuestAuthResult{}, apperr.Validation(map[string]any{"field": "nickname", "minLength": 2, "maxLength": 32})
	}

	principal := Principal{
		UserID:       uuid.New(),
		Role:         contracts.RoleGuest,
		IsGuest:      true,
		GuestName:    nickname,
		RoomCode:     strings.ToUpper(strings.TrimSpace(in.RoomCode)),
		Capabilities: policy.EffectiveCapabilities(contracts.RoleGuest),
	}

	token, err := s.jwt.issueAccessToken(principal)
	if err != nil {
		return GuestAuthResult{}, apperr.Internal(err)
	}
	return GuestAuthResult{
		AccessToken: token,
		Principal:   principal,
	}, nil
}

// RevokeUserSessions revokes all active DB refresh tokens and records an immediate Redis revocation watermark.
func (s *Service) RevokeUserSessions(ctx context.Context, userID uuid.UUID) error {
	now := s.clk.Now()
	if err := s.q.RevokeAllUserRefreshTokens(ctx, sqlcgen.RevokeAllUserRefreshTokensParams{
		UserID:    userID,
		RevokedAt: &now,
	}); err != nil {
		return apperr.Internal(err)
	}

	if s.rdb != nil {
		ttl := s.cfg.JWTAccessTTL + time.Minute
		if s.cfg.JWTRefreshTTL > ttl {
			ttl = s.cfg.JWTRefreshTTL
		}
		key := revocationRedisKey(userID)
		if err := s.rdb.Set(ctx, key, strconv.FormatInt(now.UnixNano(), 10), ttl).Err(); err != nil {
			return apperr.Internal(fmt.Errorf("set redis revocation watermark: %w", err))
		}
	}
	return nil
}

// AuthenticateAccessToken validates an access JWT, checks revocation and live user status, and constructs Principal.
func (s *Service) AuthenticateAccessToken(ctx context.Context, rawToken string) (Principal, error) {
	claims, userID, err := s.jwt.parseAccessToken(rawToken)
	if err != nil {
		return Principal{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}

	policy, err := s.currentPolicy(ctx)
	if err != nil {
		return Principal{}, err
	}

	if claims.IsGuest || claims.Role == contracts.RoleGuest {
		if !policy.AllowGuestJoin {
			return Principal{}, apperr.Forbidden(apperr.ErrGuestJoinDisabled, nil)
		}
		return Principal{
			UserID:       userID,
			Role:         contracts.RoleGuest,
			IsGuest:      true,
			GuestName:    claims.GuestName,
			RoomCode:     claims.RoomCode,
			Capabilities: policy.EffectiveCapabilities(contracts.RoleGuest),
		}, nil
	}

	if revoked, err := s.isIssuedBeforeRevocation(ctx, userID, claims.IssuedAtNano); err != nil {
		return Principal{}, err
	} else if revoked {
		return Principal{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}

	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Principal{}, apperr.Unauthorized(apperr.ErrUnauthorized)
		}
		return Principal{}, apperr.Internal(err)
	}

	if err := ensureActiveUserStatus(user.Status); err != nil {
		return Principal{}, err
	}

	return Principal{
		UserID:       user.ID,
		Email:        user.Email,
		Username:     user.Username,
		Role:         user.Role,
		Status:       user.Status,
		IsGuest:      false,
		Capabilities: policy.EffectiveCapabilities(user.Role),
	}, nil
}

func (s *Service) issueTokenPair(ctx context.Context, user sqlcgen.User, policy contracts.AccessPolicy) (string, string, error) {
	principal := Principal{
		UserID:       user.ID,
		Email:        user.Email,
		Username:     user.Username,
		Role:         user.Role,
		Status:       user.Status,
		IsGuest:      false,
		Capabilities: policy.EffectiveCapabilities(user.Role),
	}

	accessToken, err := s.jwt.issueAccessToken(principal)
	if err != nil {
		return "", "", apperr.Internal(err)
	}

	rawRefresh, refreshHash, err := security.GenerateSecretToken()
	if err != nil {
		return "", "", apperr.Internal(err)
	}

	now := s.clk.Now()
	_, err = s.q.CreateRefreshToken(ctx, sqlcgen.CreateRefreshTokenParams{
		ID:        uuid.New(),
		UserID:    user.ID,
		TokenHash: refreshHash,
		ExpiresAt: now.Add(s.cfg.JWTRefreshTTL),
		CreatedAt: now,
	})
	if err != nil {
		return "", "", apperr.Internal(err)
	}
	return accessToken, rawRefresh, nil
}

func (s *Service) currentPolicy(ctx context.Context) (contracts.AccessPolicy, error) {
	if s.policy == nil {
		return contracts.DefaultAccessPolicy(), nil
	}
	p, err := s.policy.Capabilities(ctx)
	if err != nil {
		return contracts.AccessPolicy{}, err
	}
	return p, nil
}

func (s *Service) isIssuedBeforeRevocation(ctx context.Context, userID uuid.UUID, issuedAtNano int64) (bool, error) {
	if s.rdb == nil {
		return false, nil
	}
	raw, err := s.rdb.Get(ctx, revocationRedisKey(userID)).Result()
	if errors.Is(err, goredis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, apperr.Internal(fmt.Errorf("check redis revocation: %w", err))
	}
	revokedNano, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return false, nil
	}
	return issuedAtNano <= revokedNano, nil
}

func revocationRedisKey(userID uuid.UUID) string {
	return "auth:revoked:" + userID.String()
}

func ensureActiveUserStatus(status string) error {
	switch status {
	case contracts.StatusActive:
		return nil
	case contracts.StatusPending:
		return apperr.Forbidden(apperr.ErrAccountPendingApproval, nil)
	case contracts.StatusDisabled:
		return apperr.Forbidden(apperr.ErrAccountDisabled, nil)
	default:
		return apperr.Forbidden(apperr.ErrForbidden, nil)
	}
}

func buildUserDTO(u sqlcgen.User, policy contracts.AccessPolicy) UserDTO {
	return UserDTO{
		ID:           u.ID,
		Email:        u.Email,
		Username:     u.Username,
		Role:         u.Role,
		Status:       u.Status,
		Capabilities: policy.EffectiveCapabilities(u.Role),
		CreatedAt:    u.CreatedAt,
	}
}

func normalizeAndValidateEmail(raw string) (string, error) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	if clean == "" {
		return "", apperr.Validation(map[string]any{"field": "email", "reason": "required"})
	}
	addr, err := mail.ParseAddress(clean)
	if err != nil || addr.Address != clean || !strings.Contains(clean, "@") {
		return "", apperr.Validation(map[string]any{"field": "email", "reason": "invalid_format"})
	}
	return clean, nil
}

func mapUserConflictError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		field := "account"
		if strings.Contains(pgErr.ConstraintName, "email") {
			field = "email"
		} else if strings.Contains(pgErr.ConstraintName, "username") {
			field = "username"
		}
		return apperr.Conflict(apperr.ErrConflict, map[string]any{"field": field})
	}
	return apperr.Internal(err)
}
