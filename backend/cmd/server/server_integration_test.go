package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	server "github.com/cobhamdev91/cobham-quiz/backend/cmd/server"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/auth"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/seed"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/logger"
	platformredis "github.com/cobhamdev91/cobham-quiz/backend/internal/platform/redis"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/testdb"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

func setupIntegrationServer(t *testing.T) (http.Handler, *goredis.Client, *clock.FixedClock) {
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

	clk := clock.NewFixed(time.Date(2026, 11, 30, 15, 30, 0, 0, time.UTC))
	cfg := config.Config{
		NetworkMode:            config.NetworkModeLAN,
		JWTSecret:              "integration-test-secret-at-least-32-bytes",
		JWTAccessTTL:           15 * time.Minute,
		JWTRefreshTTL:          7 * 24 * time.Hour,
		CookieSecure:           false,
		AllowPrivateLANOrigins: true,
		ProxyPort:              80,
		LogLevel:               "error",
	}

	router := server.NewRouter(cfg, logger.New(cfg.LogLevel), pool, rdb, clk)
	return router, rdb, clk
}

func doJSONRequest(t *testing.T, handler http.Handler, method, path string, body any, bearer string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func loginAs(t *testing.T, handler http.Handler, identifier, password string) (string, []*http.Cookie, string) {
	t.Helper()
	rec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"identifier": identifier,
		"password":   password,
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed (%d): %s", identifier, rec.Code, rec.Body.String())
	}
	var payload struct {
		AccessToken string `json:"accessToken"`
		User        struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	return payload.AccessToken, rec.Result().Cookies(), payload.User.ID
}

func TestDisableUser_RevokesSessionsImmediately(t *testing.T) {
	handler, rdb, _ := setupIntegrationServer(t)

	// Register a player and obtain active token + refresh cookie.
	regRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "player1@cobham.local",
		"username": "player1",
		"password": "Password123!",
	}, "")
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register failed (%d): %s", regRec.Code, regRec.Body.String())
	}
	playerToken, playerCookies, playerID := loginAs(t, handler, "player1", "Password123!")

	adminToken, _, _ := loginAs(t, handler, "admin@cobham.local", "AdminPass123!")

	// Admin disables player1 via PATCH /api/v1/admin/users/:id.
	patchRec := doJSONRequest(t, handler, http.MethodPatch, "/api/v1/admin/users/"+playerID, map[string]string{
		"status": contracts.StatusDisabled,
	}, adminToken)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("admin disable failed (%d): %s", patchRec.Code, patchRec.Body.String())
	}

	if rdb != nil {
		val, err := rdb.Get(context.Background(), "auth:revoked:"+playerID).Result()
		if err != nil || val == "" {
			t.Fatalf("expected Redis revocation key auth:revoked:%s to be set, err=%v", playerID, err)
		}
	}

	// Player's existing access token MUST fail immediately on protected endpoints.
	meRec := doJSONRequest(t, handler, http.MethodGet, "/api/v1/auth/me", nil, playerToken)
	if meRec.Code != http.StatusUnauthorized && meRec.Code != http.StatusForbidden {
		t.Fatalf("expected 401/403 for disabled user's active access token, got %d: %s", meRec.Code, meRec.Body.String())
	}

	// Player's refresh cookie MUST also fail immediately without issuing an access token.
	refreshRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/refresh", nil, "", playerCookies...)
	if refreshRec.Code != http.StatusUnauthorized && refreshRec.Code != http.StatusForbidden {
		t.Fatalf("expected 401/403 on refresh for disabled user, got %d: %s", refreshRec.Code, refreshRec.Body.String())
	}
}

func TestUpdateAccessPolicy_LiveEnforcement(t *testing.T) {
	handler, _, _ := setupIntegrationServer(t)
	adminToken, _, _ := loginAs(t, handler, "admin@cobham.local", "AdminPass123!")

	updatedPolicy := contracts.DefaultAccessPolicy()
	updatedPolicy.RegistrationMode = contracts.RegistrationClosed

	patchRec := doJSONRequest(t, handler, http.MethodPatch, "/api/v1/admin/settings/access-policy", updatedPolicy, adminToken)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("update access-policy failed (%d): %s", patchRec.Code, patchRec.Body.String())
	}

	// GET /api/v1/system/capabilities must reflect "closed" immediately.
	capRec := doJSONRequest(t, handler, http.MethodGet, "/api/v1/system/capabilities", nil, "")
	if capRec.Code != http.StatusOK {
		t.Fatalf("get capabilities failed (%d): %s", capRec.Code, capRec.Body.String())
	}
	var gotPolicy contracts.AccessPolicy
	if err := json.Unmarshal(capRec.Body.Bytes(), &gotPolicy); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if gotPolicy.RegistrationMode != contracts.RegistrationClosed {
		t.Fatalf("expected registration_mode 'closed', got %q", gotPolicy.RegistrationMode)
	}

	// POST /api/v1/auth/register must fail with 403 ERR_REGISTRATION_DISABLED.
	regRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "blocked@cobham.local",
		"username": "blocked",
		"password": "Password123!",
	}, "")
	if regRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on closed register, got %d: %s", regRec.Code, regRec.Body.String())
	}
	var errPayload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(regRec.Body.Bytes(), &errPayload); err != nil {
		t.Fatalf("decode register error: %v", err)
	}
	if errPayload.Error.Code != apperr.ErrRegistrationDisabled {
		t.Fatalf("expected %s, got %q", apperr.ErrRegistrationDisabled, errPayload.Error.Code)
	}

	// Audit log must contain the policy change.
	auditRec := doJSONRequest(t, handler, http.MethodGet, "/api/v1/admin/audit-logs", nil, adminToken)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("get audit logs failed (%d): %s", auditRec.Code, auditRec.Body.String())
	}
	var auditPayload struct {
		Logs []struct {
			Action   string `json:"action"`
			TargetID string `json:"targetId"`
		} `json:"logs"`
	}
	if err := json.Unmarshal(auditRec.Body.Bytes(), &auditPayload); err != nil {
		t.Fatalf("decode audit logs: %v", err)
	}
	if len(auditPayload.Logs) == 0 || auditPayload.Logs[0].TargetID != contracts.SystemSettingAccessPolicyKey {
		t.Fatalf("expected latest audit log targeting access_policy, got %+v", auditPayload.Logs)
	}
}

func TestRateLimitMiddleware_LANClassroomNATAndPublicXFF(t *testing.T) {
	handler, _, _ := setupIntegrationServer(t)

	// 20 distinct unauthenticated login attempts behind the same classroom LAN NAT IP must NOT hit 429.
	for i := range 20 {
		body, _ := json.Marshal(map[string]string{
			"identifier": fmt.Sprintf("student-%d", i),
			"password":   "WrongPass123!",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "192.168.1.55:43210"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("classroom LAN NAT attempt %d was falsely rate-limited with 429", i)
		}
	}

	// Forged random Bearer headers must NOT bypass IP cap or get treated as distinct subjects.
	pool, _ := testdb.Setup(t, true)
	clk := clock.NewFixed(time.Date(2026, 11, 30, 16, 0, 0, 0, time.UTC))
	pubCfg := config.Config{
		NetworkMode:            config.NetworkModePublic,
		JWTSecret:              "public-test-secret-key-at-least-32-bytes-long",
		JWTAccessTTL:           15 * time.Minute,
		JWTRefreshTTL:          7 * 24 * time.Hour,
		CookieSecure:           true,
		AllowPrivateLANOrigins: false,
		PublicBaseURL:          "https://quiz.cobham.dev",
		AllowedOrigins:         []string{"https://quiz.cobham.dev"},
		LogLevel:               "error",
	}
	pubRouter := server.NewRouter(pubCfg, logger.New("error"), pool, nil, clk)

	// Spoofing X-Forwarded-For from an untrusted external RemoteAddr must NOT bypass public IP threshold (60/min).
	hit429 := false
	for i := range 65 {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader([]byte(`{"identifier":"x","password":"y"}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i+1))
		req.Header.Set("Authorization", fmt.Sprintf("Bearer forged-%d", i))
		req.RemoteAddr = "203.0.113.99:55555"
		rec := httptest.NewRecorder()
		pubRouter.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			hit429 = true
			break
		}
	}
	if !hit429 {
		t.Fatalf("expected public rate limit to enforce per real RemoteAddr despite rotating spoofed XFF/Bearer headers")
	}
}

func TestAdminAuthorizationAndSessionLifecycle(t *testing.T) {
	handler, _, clk := setupIntegrationServer(t)

	regRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "member@cobham.local",
		"username": "member1",
		"password": "Password123!",
	}, "")
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register failed (%d): %s", regRec.Code, regRec.Body.String())
	}
	memberToken, memberCookies, memberID := loginAs(t, handler, "member1", "Password123!")

	// Non-admin must receive 403 ERR_FORBIDDEN on /admin/*
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/admin/settings"},
		{http.MethodGet, "/api/v1/admin/users"},
		{http.MethodGet, "/api/v1/admin/audit-logs"},
	} {
		rec := doJSONRequest(t, handler, tc.method, tc.path, nil, memberToken)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s expected 403 for non-admin, got %d", tc.method, tc.path, rec.Code)
		}
	}

	adminToken, _, _ := loginAs(t, handler, "admin@cobham.local", "AdminPass123!")

	// Admin revokes member sessions -> active access & refresh fail immediately.
	revRec := doJSONRequest(t, handler, http.MethodDelete, "/api/v1/admin/users/"+memberID+"/sessions", nil, adminToken)
	if revRec.Code != http.StatusNoContent {
		t.Fatalf("revoke sessions failed (%d): %s", revRec.Code, revRec.Body.String())
	}
	meRec := doJSONRequest(t, handler, http.MethodGet, "/api/v1/auth/me", nil, memberToken)
	if meRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after session revoke, got %d", meRec.Code)
	}
	refRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/refresh", nil, "", memberCookies...)
	if refRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on refresh after session revoke, got %d", refRec.Code)
	}

	// Admin resets password; advance clock 1ms so new login is issued after revocation watermark.
	clk.Advance(time.Millisecond)
	resetRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/admin/users/"+memberID+"/reset-password", map[string]string{
		"password": "NewPassword456!",
	}, adminToken)
	if resetRec.Code != http.StatusNoContent {
		t.Fatalf("reset password failed (%d): %s", resetRec.Code, resetRec.Body.String())
	}

	_, newCookies, _ := loginAs(t, handler, "member1", "NewPassword456!")
	logoutRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/logout", nil, "", newCookies...)
	if logoutRec.Code != http.StatusNoContent {
		t.Fatalf("logout failed (%d): %s", logoutRec.Code, logoutRec.Body.String())
	}
	postLogoutRefresh := doJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/refresh", nil, "", newCookies...)
	if postLogoutRefresh.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on refresh after logout, got %d", postLogoutRefresh.Code)
	}
}
