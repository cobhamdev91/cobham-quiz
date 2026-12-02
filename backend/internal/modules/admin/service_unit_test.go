package admin_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/admin"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

type memAdminRepo struct {
	users      map[uuid.UUID]sqlcgen.User
	auditCount int
	policyRaw  []byte
}

func newMemAdminRepo(adminID, userID uuid.UUID) *memAdminRepo {
	now := time.Now().UTC()
	return &memAdminRepo{
		users: map[uuid.UUID]sqlcgen.User{
			adminID: {ID: adminID, Email: "a@c.dev", Username: "admin", Role: contracts.RoleAdmin, Status: contracts.StatusActive, CreatedAt: now, UpdatedAt: now},
			userID:  {ID: userID, Email: "u@c.dev", Username: "player1", Role: contracts.RolePlayer, Status: contracts.StatusActive, CreatedAt: now, UpdatedAt: now},
		},
	}
}

func (m *memAdminRepo) RunInTx(ctx context.Context, fn func(admin.Repository) error) error {
	return fn(m)
}

func (m *memAdminRepo) GetUserByID(_ context.Context, id uuid.UUID) (sqlcgen.User, error) {
	u, ok := m.users[id]
	if !ok {
		return sqlcgen.User{}, pgx.ErrNoRows
	}
	return u, nil
}

func (m *memAdminRepo) LockActiveAdmins(context.Context) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for _, u := range m.users {
		if u.Role == contracts.RoleAdmin && u.Status == contracts.StatusActive {
			out = append(out, u.ID)
		}
	}
	return out, nil
}

func (m *memAdminRepo) UpdateUserRoleAndStatus(_ context.Context, arg sqlcgen.UpdateUserRoleAndStatusParams) (sqlcgen.User, error) {
	u := m.users[arg.ID]
	u.Role = arg.Role
	u.Status = arg.Status
	u.UpdatedAt = arg.UpdatedAt
	m.users[arg.ID] = u
	return u, nil
}

func (m *memAdminRepo) UpdateUserPassword(_ context.Context, arg sqlcgen.UpdateUserPasswordParams) (sqlcgen.User, error) {
	u := m.users[arg.ID]
	u.PasswordHash = arg.PasswordHash
	u.UpdatedAt = arg.UpdatedAt
	m.users[arg.ID] = u
	return u, nil
}

func (m *memAdminRepo) CreateUser(_ context.Context, arg sqlcgen.CreateUserParams) (sqlcgen.User, error) {
	u := sqlcgen.User{ID: arg.ID, Email: arg.Email, Username: arg.Username, Role: arg.Role, Status: arg.Status, CreatedAt: arg.CreatedAt, UpdatedAt: arg.UpdatedAt}
	m.users[u.ID] = u
	return u, nil
}

func (m *memAdminRepo) ListAdminUsers(context.Context, sqlcgen.ListAdminUsersParams) ([]sqlcgen.ListAdminUsersRow, error) {
	return nil, nil
}

func (m *memAdminRepo) CountAdminUsers(context.Context, sqlcgen.CountAdminUsersParams) (int64, error) {
	return int64(len(m.users)), nil
}

func (m *memAdminRepo) UpsertSystemSetting(_ context.Context, arg sqlcgen.UpsertSystemSettingParams) (sqlcgen.SystemSetting, error) {
	m.policyRaw = arg.Value
	return sqlcgen.SystemSetting{Key: arg.Key, Value: arg.Value}, nil
}

func (m *memAdminRepo) ListAllCategories(context.Context) ([]sqlcgen.QuizCategory, error) {
	return nil, nil
}

func (m *memAdminRepo) CreateCategory(_ context.Context, arg sqlcgen.CreateCategoryParams) (sqlcgen.QuizCategory, error) {
	return sqlcgen.QuizCategory{ID: arg.ID, Slug: arg.Slug, Name: arg.Name}, nil
}

func (m *memAdminRepo) GetCategoryByID(context.Context, uuid.UUID) (sqlcgen.QuizCategory, error) {
	return sqlcgen.QuizCategory{}, pgx.ErrNoRows
}

func (m *memAdminRepo) UpdateCategory(_ context.Context, arg sqlcgen.UpdateCategoryParams) (sqlcgen.QuizCategory, error) {
	return sqlcgen.QuizCategory{ID: arg.ID, Slug: arg.Slug, Name: arg.Name}, nil
}

func (m *memAdminRepo) CountQuizzesByCategory(context.Context, uuid.UUID) (int64, error) {
	return 0, nil
}

func (m *memAdminRepo) DeleteCategory(context.Context, uuid.UUID) error {
	return nil
}

func (m *memAdminRepo) CreateAdminAuditLog(context.Context, sqlcgen.CreateAdminAuditLogParams) (sqlcgen.AdminAuditLog, error) {
	m.auditCount++
	return sqlcgen.AdminAuditLog{}, nil
}

func (m *memAdminRepo) ListAdminAuditLogs(context.Context, sqlcgen.ListAdminAuditLogsParams) ([]sqlcgen.ListAdminAuditLogsRow, error) {
	return nil, nil
}

type fakeHooks struct {
	invalidated bool
	revokedID   uuid.UUID
}

func (f *fakeHooks) Capabilities(context.Context) (contracts.AccessPolicy, error) {
	return contracts.DefaultAccessPolicy(), nil
}
func (f *fakeHooks) InvalidatePolicyCache(context.Context) error {
	f.invalidated = true
	return nil
}
func (f *fakeHooks) RevokeUserSessions(_ context.Context, id uuid.UUID) error {
	f.revokedID = id
	return nil
}

func TestAdminServiceUnit_CannotDemoteLastAdminAndRevokesOnChange(t *testing.T) {
	adminID, userID := uuid.New(), uuid.New()
	repo := newMemAdminRepo(adminID, userID)
	hooks := &fakeHooks{}
	svc := admin.NewServiceWithRepository(repo, hooks, hooks, hooks, clock.NewFixed(time.Unix(1700000000, 0)))

	// Self-demote last admin fails with ERR_CANNOT_DEMOTE_LAST_ADMIN.
	playerRole := contracts.RolePlayer
	_, err := svc.UpdateUser(context.Background(), adminID, adminID, admin.UpdateUserInput{Role: &playerRole})
	if appErr := apperr.FromError(err); appErr == nil || appErr.Code != apperr.ErrCannotDemoteLastAdmin {
		t.Fatalf("expected ERR_CANNOT_DEMOTE_LAST_ADMIN, got %v", err)
	}

	// Promoting normal player triggers session revocation and audit log.
	creatorRole := contracts.RoleCreator
	updated, err := svc.UpdateUser(context.Background(), adminID, userID, admin.UpdateUserInput{Role: &creatorRole})
	if err != nil {
		t.Fatalf("UpdateUser failed: %v", err)
	}
	if updated.Role != contracts.RoleCreator || hooks.revokedID != userID || repo.auditCount != 1 {
		t.Fatalf("expected role upgrade + revocation + audit log, got updated=%+v revoked=%s audit=%d", updated, hooks.revokedID, repo.auditCount)
	}

	// Policy update invalidates cache cleanly.
	if _, err := svc.UpdateAccessPolicy(context.Background(), adminID, contracts.DefaultAccessPolicy()); err != nil || !hooks.invalidated {
		t.Fatalf("expected UpdateAccessPolicy cache invalidation, err=%v invalidated=%v", err, hooks.invalidated)
	}
}
