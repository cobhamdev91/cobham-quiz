package admin_test

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/admin"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/auth"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/seed"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/system"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	platformredis "github.com/cobhamdev91/cobham-quiz/backend/internal/platform/redis"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/testdb"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

func setupAdminTestEnv(t *testing.T) (
	*admin.Service,
	*auth.Service,
	*system.Service,
	*sqlcgen.Queries,
	*goredis.Client,
	*clock.FixedClock,
	uuid.UUID,
) {
	t.Helper()
	pool, _ := testdb.Setup(t, true)
	ctx := context.Background()
	q := database.NewQueries(pool)

	if _, err := seed.Run(ctx, q); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}
	if err := auth.EnsureBootstrapAdmin(ctx, q, "admin@cobham.local", "admin", "AdminPass123!"); err != nil {
		t.Fatalf("EnsureBootstrapAdmin: %v", err)
	}

	adminUser, err := q.GetUserByEmail(ctx, "admin@cobham.local")
	if err != nil {
		t.Fatalf("get bootstrap admin: %v", err)
	}

	var rdb *goredis.Client
	if redisURL := os.Getenv("TEST_REDIS_URL"); redisURL != "" {
		var err error
		rdb, err = platformredis.NewClient(redisURL)
		if err != nil {
			t.Fatalf("connect TEST_REDIS_URL: %v", err)
		}
		_ = rdb.Del(ctx, "system:access_policy").Err()
		t.Cleanup(func() {
			_ = rdb.Close()
		})
	}

	clk := clock.NewFixed(time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC))
	cfg := config.Config{
		NetworkMode:   config.NetworkModeLAN,
		JWTSecret:     "test-jwt-secret-key-at-least-32-bytes-long",
		JWTAccessTTL:  15 * time.Minute,
		JWTRefreshTTL: 7 * 24 * time.Hour,
		CookieSecure:  false,
	}

	sysSvc := system.NewService(cfg, q, pool, rdb, nil)
	authSvc := auth.NewService(cfg, clk, q, rdb, sysSvc)
	adminSvc := admin.NewService(pool, q, sysSvc, sysSvc, authSvc, clk)

	return adminSvc, authSvc, sysSvc, q, rdb, clk, adminUser.ID
}

func assertAppErr(t *testing.T, err error, wantStatus int, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %s (%d), got nil", wantCode, wantStatus)
	}
	var appErr *apperr.AppError
	if !apperr.As(err, &appErr) {
		t.Fatalf("expected *AppError, got %T: %v", err, err)
	}
	if appErr.HTTPStatus != wantStatus || appErr.Code != wantCode {
		t.Fatalf("expected (%d, %s), got (%d, %s): %v", wantStatus, wantCode, appErr.HTTPStatus, appErr.Code, err)
	}
}

func TestUpdateUser_LastAdminProtection(t *testing.T) {
	adminSvc, _, _, _, _, _, adminID := setupAdminTestEnv(t)
	ctx := context.Background()

	// Attempt to demote sole active admin (also self-demote)
	demoteRole := contracts.RolePlayer
	_, err := adminSvc.UpdateUser(ctx, adminID, adminID, admin.UpdateUserInput{
		Role: &demoteRole,
	})
	assertAppErr(t, err, http.StatusConflict, apperr.ErrCannotDemoteLastAdmin)

	// Attempt to disable sole active admin
	disableStatus := contracts.StatusDisabled
	_, err = adminSvc.UpdateUser(ctx, adminID, adminID, admin.UpdateUserInput{
		Status: &disableStatus,
	})
	assertAppErr(t, err, http.StatusConflict, apperr.ErrCannotDemoteLastAdmin)
}

func TestAdminCategoryCRUD(t *testing.T) {
	adminSvc, _, _, q, _, _, adminID := setupAdminTestEnv(t)
	ctx := context.Background()

	created, err := adminSvc.CreateCategory(ctx, adminID, admin.CreateCategoryInput{
		Slug:        "history",
		Name:        "Lịch sử",
		Description: "Câu hỏi lịch sử Việt Nam và thế giới",
		OrderIndex:  8,
		IsActive:    true,
	})
	if err != nil {
		t.Fatalf("CreateCategory failed: %v", err)
	}
	if created.Slug != "history" {
		t.Fatalf("expected slug 'history', got %q", created.Slug)
	}

	newName := "Lịch sử & Địa lý"
	updated, err := adminSvc.UpdateCategory(ctx, adminID, created.ID, admin.UpdateCategoryInput{
		Name: &newName,
	})
	if err != nil {
		t.Fatalf("UpdateCategory failed: %v", err)
	}
	if updated.Name != newName {
		t.Fatalf("expected updated name %q, got %q", newName, updated.Name)
	}

	if err := adminSvc.DeleteCategory(ctx, adminID, created.ID); err != nil {
		t.Fatalf("DeleteCategory failed: %v", err)
	}

	logs, err := q.ListAdminAuditLogs(ctx, sqlcgen.ListAdminAuditLogsParams{Limit: 10, Offset: 0})
	if err != nil {
		t.Fatalf("ListAdminAuditLogs: %v", err)
	}
	if len(logs) < 3 {
		t.Fatalf("expected at least 3 audit logs for category CRUD, got %d", len(logs))
	}
}
