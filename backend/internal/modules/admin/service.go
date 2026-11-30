package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/security"
)

var (
	usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)
	slugPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)
)

// Service coordinates admin governance mutations, audit logging, and cache/session invalidation.
type Service struct {
	pool              *pgxpool.Pool
	q                 *sqlcgen.Queries
	policyProvider    contracts.PolicyProvider
	policyInvalidator contracts.PolicyInvalidator
	sessionRevoker    contracts.SessionRevoker
	clk               clock.Clock
}

// NewService constructs an admin Service with transactional persistence and decoupled invalidators.
func NewService(
	pool *pgxpool.Pool,
	q *sqlcgen.Queries,
	policyProvider contracts.PolicyProvider,
	policyInvalidator contracts.PolicyInvalidator,
	sessionRevoker contracts.SessionRevoker,
	clk clock.Clock,
) *Service {
	if clk == nil {
		clk = clock.RealClock{}
	}
	return &Service{
		pool:              pool,
		q:                 q,
		policyProvider:    policyProvider,
		policyInvalidator: policyInvalidator,
		sessionRevoker:    sessionRevoker,
		clk:               clk,
	}
}

// GetSettings returns the active AccessPolicy configuration.
func (s *Service) GetSettings(ctx context.Context) (SettingsResponse, error) {
	policy, err := s.policyProvider.Capabilities(ctx)
	if err != nil {
		return SettingsResponse{}, err
	}
	return SettingsResponse{AccessPolicy: policy}, nil
}

// UpdateAccessPolicy validates and persists AccessPolicy changes inside an audited transaction, then invalidates cache.
func (s *Service) UpdateAccessPolicy(ctx context.Context, actorID uuid.UUID, policy contracts.AccessPolicy) (SettingsResponse, error) {
	if err := validateAccessPolicy(policy); err != nil {
		return SettingsResponse{}, err
	}

	raw, err := json.Marshal(policy)
	if err != nil {
		return SettingsResponse{}, apperr.Internal(err)
	}

	now := s.clk.Now()
	if err := s.runInAuditTx(ctx, actorID, "access_policy.updated", contracts.SystemSettingAccessPolicyKey, policy, func(qtx *sqlcgen.Queries) error {
		actorPtr := actorID
		_, err := qtx.UpsertSystemSetting(ctx, sqlcgen.UpsertSystemSettingParams{
			Key:       contracts.SystemSettingAccessPolicyKey,
			Value:     raw,
			UpdatedAt: now,
			UpdatedBy: &actorPtr,
		})
		return mapDBError(err, "access_policy")
	}); err != nil {
		return SettingsResponse{}, err
	}

	if s.policyInvalidator != nil {
		if err := s.policyInvalidator.InvalidatePolicyCache(ctx); err != nil {
			return SettingsResponse{}, err
		}
	}
	return SettingsResponse{AccessPolicy: policy}, nil
}

// ListUsers returns paginated accounts filtered by search, role, and status with activity metrics.
func (s *Service) ListUsers(ctx context.Context, filter ListUsersFilter) (ListUsersResult, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := max(filter.Offset, 0)

	searchParam := nullableText(filter.Search)
	roleParam := nullableText(filter.Role)
	statusParam := nullableText(filter.Status)

	total, err := s.q.CountAdminUsers(ctx, sqlcgen.CountAdminUsersParams{
		Search: searchParam,
		Role:   roleParam,
		Status: statusParam,
	})
	if err != nil {
		return ListUsersResult{}, apperr.Internal(err)
	}

	rows, err := s.q.ListAdminUsers(ctx, sqlcgen.ListAdminUsersParams{
		Limit:  limit,
		Offset: offset,
		Search: searchParam,
		Role:   roleParam,
		Status: statusParam,
	})
	if err != nil {
		return ListUsersResult{}, apperr.Internal(err)
	}

	users := make([]AdminUserDTO, 0, len(rows))
	for _, r := range rows {
		users = append(users, AdminUserDTO{
			ID:             r.ID,
			Email:          r.Email,
			Username:       r.Username,
			Role:           r.Role,
			Status:         r.Status,
			QuizzesOwned:   r.QuizzesOwned,
			SessionsPlayed: r.SessionsPlayed,
			CreatedAt:      r.CreatedAt,
			UpdatedAt:      r.UpdatedAt,
		})
	}
	return ListUsersResult{Users: users, Total: total}, nil
}

// CreateUser manually creates an account on behalf of an administrator and records an audit entry.
func (s *Service) CreateUser(ctx context.Context, actorID uuid.UUID, in CreateUserInput) (AdminUserDTO, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	addr, err := mail.ParseAddress(email)
	if email == "" || err != nil || addr.Address != email || !strings.Contains(email, "@") {
		return AdminUserDTO{}, apperr.Validation(map[string]any{"field": "email", "reason": "invalid_format"})
	}
	username := strings.TrimSpace(in.Username)
	if !usernamePattern.MatchString(username) {
		return AdminUserDTO{}, apperr.Validation(map[string]any{"field": "username", "reason": "invalid_format"})
	}
	if len(in.Password) < 8 || len(in.Password) > 128 {
		return AdminUserDTO{}, apperr.Validation(map[string]any{"field": "password", "minLength": 8})
	}

	role := strings.TrimSpace(in.Role)
	if role == "" {
		role = contracts.RolePlayer
	}
	if !isValidAccountRole(role) {
		return AdminUserDTO{}, apperr.Validation(map[string]any{"field": "role"})
	}

	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = contracts.StatusActive
	}
	if !isValidAccountStatus(status) {
		return AdminUserDTO{}, apperr.Validation(map[string]any{"field": "status"})
	}

	hash, err := security.HashPassword(in.Password)
	if err != nil {
		return AdminUserDTO{}, apperr.Internal(err)
	}

	now := s.clk.Now()
	userID := uuid.New()
	var created sqlcgen.User
	auditPayload := map[string]any{"email": email, "username": username, "role": role, "status": status}

	if err := s.runInAuditTx(ctx, actorID, "user.created", userID.String(), auditPayload, func(qtx *sqlcgen.Queries) error {
		var txErr error
		created, txErr = qtx.CreateUser(ctx, sqlcgen.CreateUserParams{
			ID:           userID,
			Email:        email,
			Username:     username,
			PasswordHash: hash,
			Role:         role,
			Status:       status,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
		return mapDBError(txErr, "account")
	}); err != nil {
		return AdminUserDTO{}, err
	}

	return AdminUserDTO{
		ID:        created.ID,
		Email:     created.Email,
		Username:  created.Username,
		Role:      created.Role,
		Status:    created.Status,
		CreatedAt: created.CreatedAt,
		UpdatedAt: created.UpdatedAt,
	}, nil
}

// UpdateUser updates a user's role/status with last-admin protection and revokes sessions if disabled or demoted.
func (s *Service) UpdateUser(ctx context.Context, actorID uuid.UUID, targetID uuid.UUID, in UpdateUserInput) (AdminUserDTO, error) {
	if in.Role == nil && in.Status == nil {
		return AdminUserDTO{}, apperr.Validation(map[string]any{"reason": "empty_update"})
	}

	var updated sqlcgen.User
	var shouldRevoke bool

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AdminUserDTO{}, apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.q.WithTx(tx)
	target, err := qtx.GetUserByID(ctx, targetID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AdminUserDTO{}, apperr.NotFound(map[string]any{"resource": "user"})
		}
		return AdminUserDTO{}, apperr.Internal(err)
	}

	newRole := target.Role
	if in.Role != nil {
		newRole = strings.TrimSpace(*in.Role)
		if !isValidAccountRole(newRole) {
			return AdminUserDTO{}, apperr.Validation(map[string]any{"field": "role"})
		}
	}

	newStatus := target.Status
	if in.Status != nil {
		newStatus = strings.TrimSpace(*in.Status)
		if !isValidAccountStatus(newStatus) {
			return AdminUserDTO{}, apperr.Validation(map[string]any{"field": "status"})
		}
	}

	demotingOrDisablingAdmin := target.Role == contracts.RoleAdmin &&
		target.Status == contracts.StatusActive &&
		(newRole != contracts.RoleAdmin || newStatus != contracts.StatusActive)

	if actorID == targetID && (newRole != contracts.RoleAdmin || newStatus != contracts.StatusActive) {
		return AdminUserDTO{}, apperr.Conflict(apperr.ErrCannotDemoteLastAdmin, nil)
	}

	if demotingOrDisablingAdmin {
		activeAdmins, err := qtx.LockActiveAdmins(ctx)
		if err != nil {
			return AdminUserDTO{}, apperr.Internal(err)
		}
		if len(activeAdmins) <= 1 {
			return AdminUserDTO{}, apperr.Conflict(apperr.ErrCannotDemoteLastAdmin, nil)
		}
	}

	now := s.clk.Now()
	updated, err = qtx.UpdateUserRoleAndStatus(ctx, sqlcgen.UpdateUserRoleAndStatusParams{
		ID:        targetID,
		Role:      newRole,
		Status:    newStatus,
		UpdatedAt: now,
	})
	if err != nil {
		return AdminUserDTO{}, apperr.Internal(err)
	}

	if err := recordAuditLog(ctx, qtx, actorID, "user.updated", targetID.String(), map[string]any{
		"prevRole":   target.Role,
		"role":       newRole,
		"prevStatus": target.Status,
		"status":     newStatus,
	}, now); err != nil {
		return AdminUserDTO{}, apperr.Internal(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return AdminUserDTO{}, apperr.Internal(err)
	}

	shouldRevoke = newStatus != contracts.StatusActive || newRole != target.Role
	if shouldRevoke && s.sessionRevoker != nil {
		if err := s.sessionRevoker.RevokeUserSessions(ctx, targetID); err != nil {
			return AdminUserDTO{}, err
		}
	}

	return AdminUserDTO{
		ID:        updated.ID,
		Email:     updated.Email,
		Username:  updated.Username,
		Role:      updated.Role,
		Status:    updated.Status,
		CreatedAt: updated.CreatedAt,
		UpdatedAt: updated.UpdatedAt,
	}, nil
}

// ResetUserPassword overwrites a user's password hash, records an audit log, and revokes active sessions.
func (s *Service) ResetUserPassword(ctx context.Context, actorID uuid.UUID, targetID uuid.UUID, in ResetPasswordInput) error {
	if len(in.Password) < 8 || len(in.Password) > 128 {
		return apperr.Validation(map[string]any{"field": "password", "minLength": 8})
	}
	hash, err := security.HashPassword(in.Password)
	if err != nil {
		return apperr.Internal(err)
	}

	now := s.clk.Now()
	if err := s.runInAuditTx(ctx, actorID, "user.password_reset", targetID.String(), map[string]any{"targetUserId": targetID.String()}, func(qtx *sqlcgen.Queries) error {
		if _, err := qtx.GetUserByID(ctx, targetID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.NotFound(map[string]any{"resource": "user"})
			}
			return apperr.Internal(err)
		}
		_, err := qtx.UpdateUserPassword(ctx, sqlcgen.UpdateUserPasswordParams{
			ID:           targetID,
			PasswordHash: hash,
			UpdatedAt:    now,
		})
		return mapDBError(err, "user")
	}); err != nil {
		return err
	}

	if s.sessionRevoker != nil {
		return s.sessionRevoker.RevokeUserSessions(ctx, targetID)
	}
	return nil
}

// RevokeUserSessions revokes all active tokens for targetID and records an audit entry.
func (s *Service) RevokeUserSessions(ctx context.Context, actorID uuid.UUID, targetID uuid.UUID) error {
	if err := s.runInAuditTx(ctx, actorID, "user.sessions_revoked", targetID.String(), map[string]any{"targetUserId": targetID.String()}, func(qtx *sqlcgen.Queries) error {
		if _, err := qtx.GetUserByID(ctx, targetID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.NotFound(map[string]any{"resource": "user"})
			}
			return apperr.Internal(err)
		}
		return nil
	}); err != nil {
		return err
	}

	if s.sessionRevoker != nil {
		return s.sessionRevoker.RevokeUserSessions(ctx, targetID)
	}
	return nil
}

// ListCategories returns all quiz categories (both active and retired) for admin management.
func (s *Service) ListCategories(ctx context.Context) ([]CategoryDTO, error) {
	rows, err := s.q.ListAllCategories(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	out := make([]CategoryDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, categoryToDTO(r))
	}
	return out, nil
}

// CreateCategory inserts a new quiz category and logs the action.
func (s *Service) CreateCategory(ctx context.Context, actorID uuid.UUID, in CreateCategoryInput) (CategoryDTO, error) {
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	if !slugPattern.MatchString(slug) {
		return CategoryDTO{}, apperr.Validation(map[string]any{"field": "slug", "reason": "invalid_format"})
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return CategoryDTO{}, apperr.Validation(map[string]any{"field": "name", "reason": "required"})
	}

	now := s.clk.Now()
	catID := uuid.New()
	var created sqlcgen.QuizCategory

	if err := s.runInAuditTx(ctx, actorID, "category.created", catID.String(), map[string]any{"slug": slug, "name": name}, func(qtx *sqlcgen.Queries) error {
		var txErr error
		created, txErr = qtx.CreateCategory(ctx, sqlcgen.CreateCategoryParams{
			ID:          catID,
			Slug:        slug,
			Name:        name,
			Description: strings.TrimSpace(in.Description),
			OrderIndex:  in.OrderIndex,
			IsActive:    in.IsActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
		return mapDBError(txErr, "slug")
	}); err != nil {
		return CategoryDTO{}, err
	}

	return categoryToDTO(created), nil
}

// UpdateCategory updates an existing quiz category and records an audit entry.
func (s *Service) UpdateCategory(ctx context.Context, actorID uuid.UUID, catID uuid.UUID, in UpdateCategoryInput) (CategoryDTO, error) {
	now := s.clk.Now()
	var updated sqlcgen.QuizCategory

	if err := s.runInAuditTx(ctx, actorID, "category.updated", catID.String(), in, func(qtx *sqlcgen.Queries) error {
		existing, err := qtx.GetCategoryByID(ctx, catID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.NotFound(map[string]any{"resource": "category"})
			}
			return apperr.Internal(err)
		}

		slug := existing.Slug
		if in.Slug != nil {
			slug = strings.ToLower(strings.TrimSpace(*in.Slug))
			if !slugPattern.MatchString(slug) {
				return apperr.Validation(map[string]any{"field": "slug", "reason": "invalid_format"})
			}
		}

		name := existing.Name
		if in.Name != nil {
			name = strings.TrimSpace(*in.Name)
			if name == "" {
				return apperr.Validation(map[string]any{"field": "name", "reason": "required"})
			}
		}

		desc := existing.Description
		if in.Description != nil {
			desc = strings.TrimSpace(*in.Description)
		}

		orderIdx := existing.OrderIndex
		if in.OrderIndex != nil {
			orderIdx = *in.OrderIndex
		}

		isActive := existing.IsActive
		if in.IsActive != nil {
			isActive = *in.IsActive
		}

		updated, err = qtx.UpdateCategory(ctx, sqlcgen.UpdateCategoryParams{
			ID:          catID,
			Slug:        slug,
			Name:        name,
			Description: desc,
			OrderIndex:  orderIdx,
			IsActive:    isActive,
			UpdatedAt:   now,
		})
		return mapDBError(err, "slug")
	}); err != nil {
		return CategoryDTO{}, err
	}

	return categoryToDTO(updated), nil
}

// DeleteCategory removes an unused quiz category and logs the action, rejecting deletion when quizzes reference it.
func (s *Service) DeleteCategory(ctx context.Context, actorID uuid.UUID, catID uuid.UUID) error {
	return s.runInAuditTx(ctx, actorID, "category.deleted", catID.String(), map[string]any{"categoryId": catID.String()}, func(qtx *sqlcgen.Queries) error {
		if _, err := qtx.GetCategoryByID(ctx, catID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.NotFound(map[string]any{"resource": "category"})
			}
			return apperr.Internal(err)
		}
		quizCount, err := qtx.CountQuizzesByCategory(ctx, catID)
		if err != nil {
			return apperr.Internal(err)
		}
		if quizCount > 0 {
			return apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "category_in_use", "quizzes": quizCount})
		}
		return mapDBError(qtx.DeleteCategory(ctx, catID), "category")
	})
}

// ListAuditLogs returns paginated admin governance audit events ordered newest-first.
func (s *Service) ListAuditLogs(ctx context.Context, limit, offset int32) ([]AuditLogDTO, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.q.ListAdminAuditLogs(ctx, sqlcgen.ListAdminAuditLogsParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, apperr.Internal(err)
	}
	out := make([]AuditLogDTO, 0, len(rows))
	for _, r := range rows {
		payload := json.RawMessage(r.Payload)
		if len(payload) == 0 {
			payload = json.RawMessage(`{}`)
		}
		out = append(out, AuditLogDTO{
			ID:            r.ID,
			ActorID:       r.ActorID,
			ActorUsername: r.ActorUsername,
			ActorEmail:    r.ActorEmail,
			Action:        r.Action,
			TargetID:      r.TargetID,
			Payload:       payload,
			CreatedAt:     r.CreatedAt,
		})
	}
	return out, nil
}

func (s *Service) runInAuditTx(
	ctx context.Context,
	actorID uuid.UUID,
	action string,
	targetID string,
	payload any,
	fn func(qtx *sqlcgen.Queries) error,
) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.q.WithTx(tx)
	if err := fn(qtx); err != nil {
		return err
	}
	if err := recordAuditLog(ctx, qtx, actorID, action, targetID, payload, s.clk.Now()); err != nil {
		return apperr.Internal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

func recordAuditLog(
	ctx context.Context,
	q *sqlcgen.Queries,
	actorID uuid.UUID,
	action string,
	targetID string,
	payload any,
	now time.Time,
) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal audit payload: %w", err)
	}
	var actorPtr *uuid.UUID
	if actorID != uuid.Nil {
		idCopy := actorID
		actorPtr = &idCopy
	}
	_, err = q.CreateAdminAuditLog(ctx, sqlcgen.CreateAdminAuditLogParams{
		ID:        uuid.New(),
		ActorID:   actorPtr,
		Action:    action,
		TargetID:  targetID,
		Payload:   encoded,
		CreatedAt: now,
	})
	return err
}

func validateAccessPolicy(p contracts.AccessPolicy) error {
	switch p.RegistrationMode {
	case contracts.RegistrationOpen, contracts.RegistrationClosed, contracts.RegistrationApproval:
	default:
		return apperr.Validation(map[string]any{"field": "registration_mode"})
	}
	switch p.DefaultRegisteredRole {
	case contracts.RolePlayer, contracts.RoleCreator:
	default:
		return apperr.Validation(map[string]any{"field": "default_registered_role"})
	}
	return nil
}

func nullableText(raw string) pgtype.Text {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: trimmed, Valid: true}
}

func isValidAccountRole(role string) bool {
	switch role {
	case contracts.RolePlayer, contracts.RoleCreator, contracts.RoleAdmin:
		return true
	default:
		return false
	}
}

func isValidAccountStatus(status string) bool {
	switch status {
	case contracts.StatusActive, contracts.StatusPending, contracts.StatusDisabled:
		return true
	default:
		return false
	}
}

func categoryToDTO(c sqlcgen.QuizCategory) CategoryDTO {
	return CategoryDTO{
		ID:          c.ID,
		Slug:        c.Slug,
		Name:        c.Name,
		Description: c.Description,
		OrderIndex:  c.OrderIndex,
		IsActive:    c.IsActive,
		CreatedAt:   c.CreatedAt,
		UpdatedAt:   c.UpdatedAt,
	}
}

func mapDBError(err error, defaultField string) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		field := defaultField
		if strings.Contains(pgErr.ConstraintName, "email") {
			field = "email"
		} else if strings.Contains(pgErr.ConstraintName, "username") {
			field = "username"
		} else if strings.Contains(pgErr.ConstraintName, "slug") {
			field = "slug"
		}
		return apperr.Conflict(apperr.ErrConflict, map[string]any{"field": field})
	}
	return apperr.Internal(err)
}
