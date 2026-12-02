package admin

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// Repository defines transactional persistence ports required by admin.Service.
type Repository interface {
	// RunInTx executes fn inside an atomic database transaction scoped to a transaction-bound Repository.
	RunInTx(ctx context.Context, fn func(Repository) error) error
	// GetUserByID fetches a registered account by UUID.
	GetUserByID(ctx context.Context, id uuid.UUID) (sqlcgen.User, error)
	// LockActiveAdmins locks and lists active administrator IDs to prevent demoting or disabling the last admin.
	LockActiveAdmins(ctx context.Context) ([]uuid.UUID, error)
	// UpdateUserRoleAndStatus updates a user's role and status atomically.
	UpdateUserRoleAndStatus(ctx context.Context, arg sqlcgen.UpdateUserRoleAndStatusParams) (sqlcgen.User, error)
	// UpdateUserPassword replaces a user's password hash.
	UpdateUserPassword(ctx context.Context, arg sqlcgen.UpdateUserPasswordParams) (sqlcgen.User, error)
	// CreateUser creates a new registered account.
	CreateUser(ctx context.Context, arg sqlcgen.CreateUserParams) (sqlcgen.User, error)
	// ListAdminUsers returns filtered paginated accounts along with owned-quiz and played-session counters.
	ListAdminUsers(ctx context.Context, arg sqlcgen.ListAdminUsersParams) ([]sqlcgen.ListAdminUsersRow, error)
	// CountAdminUsers counts accounts matching the user filter.
	CountAdminUsers(ctx context.Context, arg sqlcgen.CountAdminUsersParams) (int64, error)
	// UpsertSystemSetting persists a JSONB system setting entry.
	UpsertSystemSetting(ctx context.Context, arg sqlcgen.UpsertSystemSettingParams) (sqlcgen.SystemSetting, error)
	// ListAllCategories lists both active and retired quiz categories.
	ListAllCategories(ctx context.Context) ([]sqlcgen.QuizCategory, error)
	// CreateCategory inserts a new quiz category.
	CreateCategory(ctx context.Context, arg sqlcgen.CreateCategoryParams) (sqlcgen.QuizCategory, error)
	// GetCategoryByID loads a quiz category by UUID.
	GetCategoryByID(ctx context.Context, id uuid.UUID) (sqlcgen.QuizCategory, error)
	// UpdateCategory updates an existing quiz category.
	UpdateCategory(ctx context.Context, arg sqlcgen.UpdateCategoryParams) (sqlcgen.QuizCategory, error)
	// CountQuizzesByCategory counts quizzes referencing categoryID prior to deletion.
	CountQuizzesByCategory(ctx context.Context, categoryID uuid.UUID) (int64, error)
	// DeleteCategory deletes a quiz category by UUID.
	DeleteCategory(ctx context.Context, id uuid.UUID) error
	// CreateAdminAuditLog appends an immutable governance audit log record.
	CreateAdminAuditLog(ctx context.Context, arg sqlcgen.CreateAdminAuditLogParams) (sqlcgen.AdminAuditLog, error)
	// ListAdminAuditLogs lists paginated governance audit log rows.
	ListAdminAuditLogs(ctx context.Context, arg sqlcgen.ListAdminAuditLogsParams) ([]sqlcgen.ListAdminAuditLogsRow, error)
}

type pgRepository struct {
	pool *pgxpool.Pool
	*sqlcgen.Queries
}

// NewPostgresRepository adapts *pgxpool.Pool and *sqlcgen.Queries to admin.Repository.
func NewPostgresRepository(pool *pgxpool.Pool, q *sqlcgen.Queries) Repository {
	return &pgRepository{pool: pool, Queries: q}
}

func (r *pgRepository) RunInTx(ctx context.Context, fn func(Repository) error) error {
	if r.pool == nil {
		return fn(r)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	txRepo := &pgRepository{pool: nil, Queries: r.Queries.WithTx(tx)}
	if err := fn(txRepo); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal(err)
	}
	return nil
}
