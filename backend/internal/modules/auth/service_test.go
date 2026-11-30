package auth_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/auth"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/testdb"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

type stubPolicyProvider struct {
	policy contracts.AccessPolicy
}

func (s *stubPolicyProvider) Capabilities(_ context.Context) (contracts.AccessPolicy, error) {
	return s.policy, nil
}

func newTestAuthService(t *testing.T, policy contracts.AccessPolicy, networkMode string) (*auth.Service, *sqlcgen.Queries, *stubPolicyProvider, *clock.FixedClock) {
	t.Helper()
	pool, _ := testdb.Setup(t, true)
	q := database.NewQueries(pool)
	clk := clock.NewFixed(time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC))
	pp := &stubPolicyProvider{policy: policy}
	cfg := config.Config{
		NetworkMode:   networkMode,
		JWTSecret:     "test-jwt-secret-key-at-least-32-bytes-long",
		JWTAccessTTL:  15 * time.Minute,
		JWTRefreshTTL: 7 * 24 * time.Hour,
		CookieSecure:  networkMode == config.NetworkModePublic,
	}
	svc := auth.NewService(cfg, clk, q, nil, pp)
	return svc, q, pp, clk
}

func assertAppErrorCode(t *testing.T, err error, wantStatus int, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %s (%d), got nil", wantCode, wantStatus)
	}
	var appErr *apperr.AppError
	if !apperr.As(err, &appErr) {
		t.Fatalf("expected *AppError, got %T: %v", err, err)
	}
	if appErr.HTTPStatus != wantStatus {
		t.Fatalf("expected HTTP status %d, got %d (code=%s)", wantStatus, appErr.HTTPStatus, appErr.Code)
	}
	if appErr.Code != wantCode {
		t.Fatalf("expected error code %q, got %q", wantCode, appErr.Code)
	}
}

func TestRegister_Policies(t *testing.T) {
	ctx := context.Background()

	t.Run("closed registration returns 403 ERR_REGISTRATION_DISABLED", func(t *testing.T) {
		policy := contracts.DefaultAccessPolicy()
		policy.RegistrationMode = contracts.RegistrationClosed
		svc, _, _, _ := newTestAuthService(t, policy, config.NetworkModeLAN)

		_, err := svc.Register(ctx, auth.RegisterInput{
			Email:    "closed@cobham.local",
			Username: "closeduser",
			Password: "Password123!",
		})
		assertAppErrorCode(t, err, http.StatusForbidden, apperr.ErrRegistrationDisabled)
	})

	t.Run("approval mode creates pending user and blocks login with ERR_ACCOUNT_PENDING_APPROVAL", func(t *testing.T) {
		policy := contracts.DefaultAccessPolicy()
		policy.RegistrationMode = contracts.RegistrationApproval
		svc, _, _, _ := newTestAuthService(t, policy, config.NetworkModeLAN)

		res, err := svc.Register(ctx, auth.RegisterInput{
			Email:    "pending@cobham.local",
			Username: "pendinguser",
			Password: "Password123!",
		})
		if err != nil {
			t.Fatalf("register in approval mode failed: %v", err)
		}
		if !res.PendingApproval || res.User.Status != contracts.StatusPending {
			t.Fatalf("expected pendingApproval=true and status=pending, got %+v", res)
		}
		if res.AccessToken != "" || res.RefreshToken != "" {
			t.Fatalf("expected no tokens issued for pending account")
		}

		_, err = svc.Login(ctx, auth.LoginInput{
			Identifier: "pendinguser",
			Password:   "Password123!",
		})
		assertAppErrorCode(t, err, http.StatusForbidden, apperr.ErrAccountPendingApproval)
	})

	t.Run("open mode creates active user with default_registered_role", func(t *testing.T) {
		policy := contracts.DefaultAccessPolicy()
		policy.RegistrationMode = contracts.RegistrationOpen
		policy.DefaultRegisteredRole = contracts.RoleCreator
		svc, _, _, _ := newTestAuthService(t, policy, config.NetworkModeLAN)

		res, err := svc.Register(ctx, auth.RegisterInput{
			Email:    "open@cobham.local",
			Username: "openuser",
			Password: "Password123!",
		})
		if err != nil {
			t.Fatalf("register in open mode failed: %v", err)
		}
		if res.PendingApproval || res.User.Status != contracts.StatusActive {
			t.Fatalf("expected active user, got %+v", res)
		}
		if res.User.Role != contracts.RoleCreator {
			t.Fatalf("expected role %q, got %q", contracts.RoleCreator, res.User.Role)
		}
		if res.AccessToken == "" || res.RefreshToken == "" {
			t.Fatalf("expected access and refresh tokens issued in open mode")
		}
	})
}

func TestRefresh_DisabledUserRejected(t *testing.T) {
	ctx := context.Background()
	policy := contracts.DefaultAccessPolicy()
	svc, q, _, clk := newTestAuthService(t, policy, config.NetworkModeLAN)

	reg, err := svc.Register(ctx, auth.RegisterInput{
		Email:    "disableme@cobham.local",
		Username: "disableme",
		Password: "Password123!",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}

	userID, err := uuid.Parse(reg.User.ID.String())
	if err != nil {
		t.Fatalf("parse user ID: %v", err)
	}

	_, err = q.UpdateUserRoleAndStatus(ctx, sqlcgen.UpdateUserRoleAndStatusParams{
		ID:        userID,
		Role:      contracts.RolePlayer,
		Status:    contracts.StatusDisabled,
		UpdatedAt: clk.Now(),
	})
	if err != nil {
		t.Fatalf("disable user in DB: %v", err)
	}

	_, err = svc.Refresh(ctx, reg.RefreshToken)
	assertAppErrorCode(t, err, http.StatusForbidden, apperr.ErrAccountDisabled)
}

func TestGuestJoin_RespectsPolicy(t *testing.T) {
	ctx := context.Background()
	policy := contracts.DefaultAccessPolicy()
	policy.AllowGuestJoin = false
	svc, _, pp, _ := newTestAuthService(t, policy, config.NetworkModeLAN)

	_, err := svc.GuestJoin(ctx, auth.GuestJoinInput{
		Nickname: "Minh Anh",
		RoomCode: "ABCD12",
	})
	assertAppErrorCode(t, err, http.StatusForbidden, apperr.ErrGuestJoinDisabled)

	pp.policy.AllowGuestJoin = true
	res, err := svc.GuestJoin(ctx, auth.GuestJoinInput{
		Nickname: "Minh Anh",
		RoomCode: "ABCD12",
	})
	if err != nil {
		t.Fatalf("guest join when enabled failed: %v", err)
	}
	if res.AccessToken == "" || !res.Principal.IsGuest || res.Principal.Role != contracts.RoleGuest {
		t.Fatalf("expected valid guest principal and JWT, got %+v", res)
	}

	// Ensure Principal JSON serialization includes expected fields without panic.
	if _, err := json.Marshal(res.Principal); err != nil {
		t.Fatalf("marshal guest principal: %v", err)
	}
}

func TestRefresh_ConcurrentRotationSingleUse(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newTestAuthService(t, contracts.DefaultAccessPolicy(), config.NetworkModeLAN)

	reg, err := svc.Register(ctx, auth.RegisterInput{
		Email:    "race@cobham.local",
		Username: "raceuser",
		Password: "Password123!",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}

	const workers = 6
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan error, workers)

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := svc.Refresh(ctx, reg.RefreshToken)
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	successCount := 0
	for err := range results {
		if err == nil {
			successCount++
		} else {
			assertAppErrorCode(t, err, http.StatusUnauthorized, apperr.ErrUnauthorized)
		}
	}
	if successCount != 1 {
		t.Fatalf("expected exactly 1 refresh rotation to succeed, got %d", successCount)
	}
}

func TestRegister_CaseInsensitiveUsernameConflict(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newTestAuthService(t, contracts.DefaultAccessPolicy(), config.NetworkModeLAN)

	if _, err := svc.Register(ctx, auth.RegisterInput{
		Email:    "first@cobham.local",
		Username: "MinhAnh",
		Password: "Password123!",
	}); err != nil {
		t.Fatalf("first register failed: %v", err)
	}

	_, err := svc.Register(ctx, auth.RegisterInput{
		Email:    "second@cobham.local",
		Username: "minhanh",
		Password: "Password123!",
	})
	assertAppErrorCode(t, err, http.StatusConflict, apperr.ErrConflict)
}
