package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	goredis "github.com/redis/go-redis/v9"

	server "github.com/cobhamdev91/cobham-quiz/backend/cmd/server"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/auth"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/seed"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/logger"
	platformredis "github.com/cobhamdev91/cobham-quiz/backend/internal/platform/redis"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/storage"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/testdb"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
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

func doJSONRequestFrom(
	t *testing.T,
	handler http.Handler,
	remoteAddr string,
	headers map[string]string,
	method, path string,
	body any,
	bearer string,
	cookies ...*http.Cookie,
) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if remoteAddr != "" {
		req.RemoteAddr = remoteAddr
	} else {
		req.RemoteAddr = "127.0.0.1:12345"
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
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

func doJSONRequest(t *testing.T, handler http.Handler, method, path string, body any, bearer string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	return doJSONRequestFrom(t, handler, "127.0.0.1:12345", nil, method, path, body, bearer, cookies...)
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

type testMemObjectStore struct {
	mu      sync.Mutex
	objects map[string]struct {
		contentType string
		data        []byte
	}
}

func newTestMemObjectStore() *testMemObjectStore {
	return &testMemObjectStore{
		objects: make(map[string]struct {
			contentType string
			data        []byte
		}),
	}
}

func (m *testMemObjectStore) EnsureBucket(_ context.Context, _ string) error { return nil }

func (m *testMemObjectStore) PutObject(_ context.Context, bucket, key, contentType string, r io.Reader, _ int64) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[bucket+"/"+key] = struct {
		contentType string
		data        []byte
	}{contentType: contentType, data: b}
	return nil
}

func (m *testMemObjectStore) GetObject(_ context.Context, bucket, key string) (io.ReadCloser, storage.ObjectInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	obj, ok := m.objects[bucket+"/"+key]
	if !ok {
		return nil, storage.ObjectInfo{}, apperr.NotFound(nil)
	}
	return io.NopCloser(bytes.NewReader(obj.data)), storage.ObjectInfo{
		Key:         key,
		ContentType: obj.contentType,
		Size:        int64(len(obj.data)),
	}, nil
}

func (m *testMemObjectStore) DeleteObject(_ context.Context, bucket, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, bucket+"/"+key)
	return nil
}

func TestQuizRoutes_CapabilityPolicyLiveEnforcement(t *testing.T) {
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
		t.Cleanup(func() { _ = rdb.Close() })
	}

	clk := clock.NewFixed(time.Date(2026, 11, 30, 15, 30, 0, 0, time.UTC))
	cfg := config.Config{
		NetworkMode:            config.NetworkModeLAN,
		JWTSecret:              "integration-test-secret-at-least-32-bytes",
		JWTAccessTTL:           15 * time.Minute,
		JWTRefreshTTL:          7 * 24 * time.Hour,
		CookieSecure:           false,
		AllowPrivateLANOrigins: true,
		MinIOBucket:            "cobham-media",
		ProxyPort:              80,
		LogLevel:               "error",
	}
	handler := server.NewRouterWithStorage(cfg, logger.New(cfg.LogLevel), pool, rdb, clk, newTestMemObjectStore())

	regRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "player1@cobham.local",
		"username": "player1",
		"password": "Password123!",
	}, "")
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register failed (%d): %s", regRec.Code, regRec.Body.String())
	}
	playerToken, _, _ := loginAs(t, handler, "player1", "Password123!")

	// Default player policy has can_create_quiz = false -> 403 ERR_FORBIDDEN.
	denyRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/quizzes", map[string]any{
		"categorySlug": "study",
		"title":        "Không được phép",
	}, playerToken)
	if denyRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 before policy grant, got %d: %s", denyRec.Code, denyRec.Body.String())
	}

	// Admin updates policy live granting role_capabilities.player.can_create_quiz = true.
	adminToken, _, _ := loginAs(t, handler, "admin@cobham.local", "AdminPass123!")
	updatedPolicy := contracts.DefaultAccessPolicy()
	updatedPolicy.RoleCapabilities.Player.CanCreateQuiz = true
	polRec := doJSONRequest(t, handler, http.MethodPatch, "/api/v1/admin/settings/access-policy", updatedPolicy, adminToken)
	if polRec.Code != http.StatusOK {
		t.Fatalf("update access policy failed (%d): %s", polRec.Code, polRec.Body.String())
	}

	// Player now immediately creates a quiz, adds a question, publishes, previews evaluation, and uploads/streams media.
	createRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/quizzes", map[string]any{
		"categorySlug": "study",
		"title":        "Đề thi của Player 1",
		"visibility":   "public",
	}, playerToken)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 after policy grant, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		Quiz struct {
			ID string `json:"id"`
		} `json:"quiz"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("decode created quiz: %v", err)
	}
	quizID := createResp.Quiz.ID

	addQRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/quizzes/"+quizID+"/questions", map[string]any{
		"type": contracts.QuestionTypeSingleChoice,
		"content": map[string]any{
			"text": "1 + 1 = ?",
			"options": []map[string]any{
				{"id": "a", "text": "2"},
				{"id": "b", "text": "3"},
			},
		},
		"answerSchema": map[string]any{"correctOptionId": "a"},
		"settings":     map[string]any{"difficulty": "easy", "basePoints": 100, "timeLimit": 30},
		"explanation":  "Tổng bằng 2.",
	}, playerToken)
	if addQRec.Code != http.StatusCreated {
		t.Fatalf("add question failed (%d): %s", addQRec.Code, addQRec.Body.String())
	}
	var addQResp struct {
		Question struct {
			ID string `json:"id"`
		} `json:"question"`
	}
	if err := json.Unmarshal(addQRec.Body.Bytes(), &addQResp); err != nil {
		t.Fatalf("decode added question: %v", err)
	}

	pubRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/quizzes/"+quizID+"/publish", nil, playerToken)
	if pubRec.Code != http.StatusOK {
		t.Fatalf("publish failed (%d): %s", pubRec.Code, pubRec.Body.String())
	}

	prevRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/quizzes/"+quizID+"/preview-evaluate", map[string]any{
		"questionId": addQResp.Question.ID,
		"submission": map[string]any{"selectedOptionId": "a"},
	}, playerToken)
	if prevRec.Code != http.StatusOK {
		t.Fatalf("preview-evaluate failed (%d): %s", prevRec.Code, prevRec.Body.String())
	}
	var prevResp struct {
		Evaluation contracts.EvaluationResult `json:"evaluation"`
	}
	if err := json.Unmarshal(prevRec.Body.Bytes(), &prevResp); err != nil {
		t.Fatalf("decode preview eval: %v", err)
	}
	if !prevResp.Evaluation.IsCorrect {
		t.Fatalf("expected preview evaluation IsCorrect=true, got %+v", prevResp)
	}

	// Upload PNG via multipart and verify streaming at /media/{id}.
	var mb bytes.Buffer
	mw := multipart.NewWriter(&mb)
	fw, err := mw.CreateFormFile("file", "sample.png")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	pngBytes := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDRlivee2e")
	if _, err := fw.Write(pngBytes); err != nil {
		t.Fatalf("fw.Write: %v", err)
	}
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/media/upload", &mb)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("Authorization", "Bearer "+playerToken)
	upRec := httptest.NewRecorder()
	handler.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("media upload failed (%d): %s", upRec.Code, upRec.Body.String())
	}
	var upResp struct {
		Asset struct {
			URL string `json:"url"`
		} `json:"asset"`
	}
	if err := json.Unmarshal(upRec.Body.Bytes(), &upResp); err != nil {
		t.Fatalf("decode upload resp: %v", err)
	}

	streamRec := httptest.NewRecorder()
	handler.ServeHTTP(streamRec, httptest.NewRequest(http.MethodGet, upResp.Asset.URL, nil))
	if streamRec.Code != http.StatusOK || !bytes.Equal(streamRec.Body.Bytes(), pngBytes) {
		t.Fatalf("media stream mismatch status=%d len=%d", streamRec.Code, streamRec.Body.Len())
	}

	// Revoking player's can_create_quiz immediately blocks all authoring edit/publish/topic/question mutations.
	updatedPolicy.RoleCapabilities.Player.CanCreateQuiz = false
	revPolRec := doJSONRequest(t, handler, http.MethodPatch, "/api/v1/admin/settings/access-policy", updatedPolicy, adminToken)
	if revPolRec.Code != http.StatusOK {
		t.Fatalf("revoke policy failed (%d): %s", revPolRec.Code, revPolRec.Body.String())
	}
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPatch, "/api/v1/quizzes/" + quizID, map[string]any{"categorySlug": "study", "title": "After Revoke"}},
		{http.MethodPost, "/api/v1/quizzes/" + quizID + "/topics", map[string]any{"title": "Revoked Topic"}},
		{http.MethodPost, "/api/v1/quizzes/" + quizID + "/publish", nil},
		{http.MethodGet, "/api/v1/quizzes/" + quizID + "?view=editor", nil},
	} {
		rec := doJSONRequest(t, handler, tc.method, tc.path, tc.body, playerToken)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s expected 403 after can_create_quiz revocation, got %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}

func TestPhase3SoloGameEngineEndToEnd(t *testing.T) {
	handler, rdb, clk := setupIntegrationServer(t)
	ctx := context.Background()

	adminToken, _, _ := loginAs(t, handler, "admin@cobham.local", "AdminPass123!")

	// Register a regular learner account
	regRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "soloplayer@cobham.local",
		"username": "soloplayer",
		"password": "Password123!",
	}, "")
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register soloplayer failed (%d): %s", regRec.Code, regRec.Body.String())
	}
	playerToken, _, _ := loginAs(t, handler, "soloplayer", "Password123!")

	// Admin creates a quiz containing topics and all 6 question types
	quizRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/quizzes", map[string]any{
		"categorySlug": "study",
		"title":        "Bộ đề E2E 6 loại câu hỏi",
		"visibility":   "public",
	}, adminToken)
	if quizRec.Code != http.StatusCreated {
		t.Fatalf("create quiz (%d): %s", quizRec.Code, quizRec.Body.String())
	}
	var qzResp struct {
		Quiz struct {
			ID string `json:"id"`
		} `json:"quiz"`
	}
	if err := json.Unmarshal(quizRec.Body.Bytes(), &qzResp); err != nil {
		t.Fatalf("decode quiz: %v", err)
	}
	quizID := qzResp.Quiz.ID

	topRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/quizzes/"+quizID+"/topics", map[string]any{
		"title": "Chuyên đề Tổng hợp",
	}, adminToken)
	if topRec.Code != http.StatusCreated {
		t.Fatalf("create topic (%d): %s", topRec.Code, topRec.Body.String())
	}
	var topResp struct {
		Topic struct {
			ID string `json:"id"`
		} `json:"topic"`
	}
	_ = json.Unmarshal(topRec.Body.Bytes(), &topResp)
	topicID := topResp.Topic.ID

	questionsSpec := []map[string]any{
		{
			"topicId": topicID,
			"type":    contracts.QuestionTypeSingleChoice,
			"content": map[string]any{
				"text":    "Thủ đô Việt Nam?",
				"options": []map[string]any{{"id": "a", "text": "Hà Nội"}, {"id": "b", "text": "Huế"}},
			},
			"answerSchema": map[string]any{"correctOptionId": "a"},
			"settings":     map[string]any{"difficulty": "easy", "basePoints": 100, "timeLimit": 20},
			"explanation":  "Hà Nội là thủ đô.",
		},
		{
			"topicId": topicID,
			"type":    contracts.QuestionTypeMultipleChoice,
			"content": map[string]any{
				"text":    "Chọn các số chẵn",
				"options": []map[string]any{{"id": "a", "text": "2"}, {"id": "b", "text": "3"}, {"id": "c", "text": "4"}},
			},
			"answerSchema": map[string]any{"correctOptionIds": []string{"a", "c"}},
			"settings":     map[string]any{"difficulty": "medium", "basePoints": 100, "timeLimit": 25, "partialCredit": true},
			"explanation":  "2 và 4 là số chẵn.",
		},
		{
			"topicId":      topicID,
			"type":         contracts.QuestionTypeTrueFalse,
			"content":      map[string]any{"text": "Nước sôi ở 100 độ C?"},
			"answerSchema": map[string]any{"correctValue": true},
			"settings":     map[string]any{"difficulty": "easy", "basePoints": 100, "timeLimit": 20},
		},
		{
			"topicId":      topicID,
			"type":         contracts.QuestionTypeShortAnswer,
			"content":      map[string]any{"text": "Đơn vị tiền tệ Nhật Bản?"},
			"answerSchema": map[string]any{"acceptedAnswers": []string{"JPY", "Yen"}, "caseSensitive": false, "trimWhitespace": true},
			"settings":     map[string]any{"difficulty": "easy", "basePoints": 100, "timeLimit": 20},
		},
		{
			"topicId":      topicID,
			"type":         contracts.QuestionTypeFillBlank,
			"content":      map[string]any{"template": "Việt Nam thuộc khu vực {{b1}}."},
			"answerSchema": map[string]any{"blanks": map[string]any{"b1": map[string]any{"acceptedAnswers": []string{"Đông Nam Á"}, "caseSensitive": false, "trimWhitespace": true}}},
			"settings":     map[string]any{"difficulty": "medium", "basePoints": 100, "timeLimit": 25},
		},
		{
			"topicId": topicID,
			"type":    contracts.QuestionTypeMatching,
			"content": map[string]any{
				"text":       "Ghép quốc gia và mã ISO",
				"leftItems":  []map[string]any{{"id": "l1", "text": "Việt Nam"}, {"id": "l2", "text": "Nhật Bản"}},
				"rightItems": []map[string]any{{"id": "r1", "text": "VN"}, {"id": "r2", "text": "JP"}},
			},
			"answerSchema": map[string]any{"pairs": map[string]any{"l1": "r1", "l2": "r2"}},
			"settings":     map[string]any{"difficulty": "hard", "basePoints": 100, "timeLimit": 30},
		},
	}

	submissionsByType := map[string]any{
		contracts.QuestionTypeSingleChoice:   map[string]any{"selectedOptionId": "a"},
		contracts.QuestionTypeMultipleChoice: map[string]any{"selectedOptionIds": []string{"a", "c"}},
		contracts.QuestionTypeTrueFalse:      map[string]any{"value": true},
		contracts.QuestionTypeShortAnswer:    map[string]any{"text": "jpy"},
		contracts.QuestionTypeFillBlank:      map[string]any{"blanks": map[string]any{"b1": "Đông Nam Á"}},
		contracts.QuestionTypeMatching:       map[string]any{"pairs": map[string]any{"l1": "r1", "l2": "r2"}},
	}

	var firstQuestionID string
	for idx, spec := range questionsSpec {
		addRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/quizzes/"+quizID+"/questions", spec, adminToken)
		if addRec.Code != http.StatusCreated {
			t.Fatalf("add q %d (%d): %s", idx, addRec.Code, addRec.Body.String())
		}
		if idx == 0 {
			var qResp struct {
				Question struct {
					ID string `json:"id"`
				} `json:"question"`
			}
			_ = json.Unmarshal(addRec.Body.Bytes(), &qResp)
			firstQuestionID = qResp.Question.ID
		}
	}

	pubRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/quizzes/"+quizID+"/publish", nil, adminToken)
	if pubRec.Code != http.StatusOK {
		t.Fatalf("publish quiz (%d): %s", pubRec.Code, pubRec.Body.String())
	}

	// Verify game modes listing
	modesRec := doJSONRequest(t, handler, http.MethodGet, "/api/v1/game-modes", nil, "")
	if modesRec.Code != http.StatusOK {
		t.Fatalf("GET /game-modes (%d): %s", modesRec.Code, modesRec.Body.String())
	}

	// Player starts a classic session
	startRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/sessions", map[string]any{
		"quizId": quizID,
		"mode":   "classic",
		"rules":  map[string]any{"shuffleQuestions": false, "shuffleOptions": false},
	}, playerToken)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("POST /sessions (%d): %s", startRec.Code, startRec.Body.String())
	}
	var startResp struct {
		Session struct {
			ID              string `json:"id"`
			Status          string `json:"status"`
			TotalQuestions  int    `json:"totalQuestions"`
			CurrentQuestion *struct {
				ID   string `json:"id"`
				Type string `json:"type"`
			} `json:"currentQuestion"`
		} `json:"session"`
	}
	if err := json.Unmarshal(startRec.Body.Bytes(), &startResp); err != nil {
		t.Fatalf("decode startResp: %v", err)
	}
	sessionID := startResp.Session.ID

	// Anti-leak: active GET /sessions/{id} must not expose answerSchema
	getRec := doJSONRequest(t, handler, http.MethodGet, "/api/v1/sessions/"+sessionID, nil, playerToken)
	if getRec.Code != http.StatusOK || bytes.Contains(getRec.Body.Bytes(), []byte("correctOptionId")) {
		t.Fatalf("GET session failed or leaked answerSchema: (%d) %s", getRec.Code, getRec.Body.String())
	}

	// Pause & Resume
	clk.Advance(2 * time.Second)
	pauseRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/sessions/"+sessionID+"/pause", map[string]any{}, playerToken)
	if pauseRec.Code != http.StatusOK {
		t.Fatalf("pause failed (%d): %s", pauseRec.Code, pauseRec.Body.String())
	}
	clk.Advance(5 * time.Minute)
	resRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/sessions/"+sessionID+"/resume", map[string]any{}, playerToken)
	if resRec.Code != http.StatusOK {
		t.Fatalf("resume failed (%d): %s", resRec.Code, resRec.Body.String())
	}

	// Answer all 6 question types sequentially (testing idempotent retry on Q0)
	currQ := startResp.Session.CurrentQuestion
	for step := 0; step < 6; step++ {
		if currQ == nil {
			t.Fatalf("nil currentQuestion at step %d", step)
		}
		clk.Advance(2 * time.Second)
		payload := map[string]any{
			"sessionQuestionId": currQ.ID,
			"idempotencyKey":    fmt.Sprintf("step-%d", step),
			"submission":        submissionsByType[currQ.Type],
		}
		ansRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/sessions/"+sessionID+"/answers", payload, playerToken)
		if ansRec.Code != http.StatusOK {
			t.Fatalf("submit answer step %d (%s) failed (%d): %s", step, currQ.Type, ansRec.Code, ansRec.Body.String())
		}
		if step == 0 {
			replayRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/sessions/"+sessionID+"/answers", payload, playerToken)
			if replayRec.Code != http.StatusOK || !bytes.Contains(replayRec.Body.Bytes(), []byte(`"idempotentReplay":true`)) {
				t.Fatalf("expected idempotentReplay=true (%d): %s", replayRec.Code, replayRec.Body.String())
			}
		}

		nextRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/sessions/"+sessionID+"/next", map[string]any{}, playerToken)
		if nextRec.Code != http.StatusOK {
			t.Fatalf("next step %d failed (%d): %s", step, nextRec.Code, nextRec.Body.String())
		}
		var nextEnv struct {
			Session struct {
				Status          string `json:"status"`
				CurrentQuestion *struct {
					ID   string `json:"id"`
					Type string `json:"type"`
				} `json:"currentQuestion"`
			} `json:"session"`
		}
		_ = json.Unmarshal(nextRec.Body.Bytes(), &nextEnv)
		currQ = nextEnv.Session.CurrentQuestion
		if step == 5 && nextEnv.Session.Status != "completed" {
			t.Fatalf("expected completed after final /next, got %s", nextEnv.Session.Status)
		}
	}

	// Flush Redis hot cache cleanly to prove durable PostgreSQL cold-cache fallback on GET /result & /history
	if rdb != nil {
		_ = rdb.Del(ctx, "game:session:"+sessionID).Err()
	}

	resultRec := doJSONRequest(t, handler, http.MethodGet, "/api/v1/sessions/"+sessionID+"/result", nil, playerToken)
	if resultRec.Code != http.StatusOK {
		t.Fatalf("GET /result (%d): %s", resultRec.Code, resultRec.Body.String())
	}
	var resultEnv struct {
		Result struct {
			Summary struct {
				CorrectCount    int     `json:"correctCount"`
				AccuracyPercent float64 `json:"accuracyPercent"`
				Rank            string  `json:"rank"`
			} `json:"summary"`
			TopicBreakdown []any `json:"topicBreakdown"`
		} `json:"result"`
	}
	_ = json.Unmarshal(resultRec.Body.Bytes(), &resultEnv)
	if resultEnv.Result.Summary.CorrectCount != 6 || resultEnv.Result.Summary.Rank != "S" || len(resultEnv.Result.TopicBreakdown) != 1 {
		t.Fatalf("unexpected E2E result: %+v", resultEnv)
	}

	histRec := doJSONRequest(t, handler, http.MethodGet, "/api/v1/sessions/history", nil, playerToken)
	if histRec.Code != http.StatusOK || !bytes.Contains(histRec.Body.Bytes(), []byte(sessionID)) {
		t.Fatalf("GET /sessions/history missing session (%d): %s", histRec.Code, histRec.Body.String())
	}

	// Practice flag + progress summary + targeted flagged replay
	flagRec := doJSONRequest(t, handler, http.MethodPost, "/api/v1/progress/questions/"+firstQuestionID+"/flag", map[string]any{"flagged": true}, playerToken)
	if flagRec.Code != http.StatusOK {
		t.Fatalf("POST flag failed (%d): %s", flagRec.Code, flagRec.Body.String())
	}
	progRec := doJSONRequest(t, handler, http.MethodGet, "/api/v1/quizzes/"+quizID+"/progress-summary", nil, playerToken)
	if progRec.Code != http.StatusOK || !bytes.Contains(progRec.Body.Bytes(), []byte(`"flaggedCount":1`)) || !bytes.Contains(progRec.Body.Bytes(), []byte(`"wrongOrFlaggedCount":1`)) {
		t.Fatalf("progress summary mismatch (%d): %s", progRec.Code, progRec.Body.String())
	}

	// Anonymous solo with HttpOnly cookie + rogue unauthorized request rejected (403)
	anonStart := doJSONRequest(t, handler, http.MethodPost, "/api/v1/sessions", map[string]any{
		"quizId":      quizID,
		"mode":        "time_attack",
		"displayName": "Khach E2E",
	}, "")
	if anonStart.Code != http.StatusCreated {
		t.Fatalf("anon CreateSession (%d): %s", anonStart.Code, anonStart.Body.String())
	}
	var anonStartEnv struct {
		Session struct {
			ID string `json:"id"`
		} `json:"session"`
	}
	_ = json.Unmarshal(anonStart.Body.Bytes(), &anonStartEnv)
	anonCookies := anonStart.Result().Cookies()

	rogueGet := doJSONRequest(t, handler, http.MethodGet, "/api/v1/sessions/"+anonStartEnv.Session.ID, nil, playerToken)
	if rogueGet.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for rogue caller on anon session, got %d", rogueGet.Code)
	}
	cookieGet := doJSONRequest(t, handler, http.MethodGet, "/api/v1/sessions/"+anonStartEnv.Session.ID, nil, "", anonCookies...)
	if cookieGet.Code != http.StatusOK {
		t.Fatalf("expected 200 with cobham_solo_token cookie, got %d: %s", cookieGet.Code, cookieGet.Body.String())
	}

	// Survival PG+Redis E2E: wrong answer deducts life -> elimination completes cleanly
	survStart := doJSONRequest(t, handler, http.MethodPost, "/api/v1/sessions", map[string]any{
		"quizId": quizID,
		"mode":   "survival",
		"rules":  map[string]any{"maxLives": 1, "shuffleQuestions": false},
	}, playerToken)
	if survStart.Code != http.StatusCreated {
		t.Fatalf("survival CreateSession (%d): %s", survStart.Code, survStart.Body.String())
	}
	var survEnv struct {
		Session struct {
			ID              string `json:"id"`
			CurrentQuestion *struct {
				ID   string `json:"id"`
				Type string `json:"type"`
			} `json:"currentQuestion"`
		} `json:"session"`
	}
	_ = json.Unmarshal(survStart.Body.Bytes(), &survEnv)
	wrongSub := map[string]any{"value": false}
	if survEnv.Session.CurrentQuestion != nil {
		switch survEnv.Session.CurrentQuestion.Type {
		case contracts.QuestionTypeSingleChoice:
			wrongSub = map[string]any{"selectedOptionId": "wrong_id"}
		case contracts.QuestionTypeMultipleChoice:
			wrongSub = map[string]any{"selectedOptionIds": []string{"wrong_id"}}
		case contracts.QuestionTypeShortAnswer:
			wrongSub = map[string]any{"text": "__wrong__"}
		case contracts.QuestionTypeFillBlank:
			wrongSub = map[string]any{"answers": map[string]string{"b1": "__wrong__"}}
		case contracts.QuestionTypeMatching:
			wrongSub = map[string]any{"pairs": map[string]string{}}
		}
	}
	killResp := doJSONRequest(t, handler, http.MethodPost, "/api/v1/sessions/"+survEnv.Session.ID+"/answers", map[string]any{
		"sessionQuestionId": survEnv.Session.CurrentQuestion.ID,
		"idempotencyKey":    "surv-e2e-kill",
		"submission":        wrongSub,
	}, playerToken)
	if killResp.Code != http.StatusOK || !bytes.Contains(killResp.Body.Bytes(), []byte(`"status":"eliminated"`)) {
		t.Fatalf("expected survival elimination in PG+Redis E2E (%d): %s", killResp.Code, killResp.Body.String())
	}

	// Free-sheet PG+Redis E2E: PUT /drafts survives cold DB load + Finish grades deterministically
	fsStart := doJSONRequest(t, handler, http.MethodPost, "/api/v1/sessions", map[string]any{
		"quizId": quizID,
		"mode":   "time_attack",
		"rules":  map[string]any{"navigationMode": "free_sheet", "allowAnswerChange": true, "revealTiming": "on_game_end", "shuffleQuestions": false},
	}, playerToken)
	if fsStart.Code != http.StatusCreated {
		t.Fatalf("free_sheet CreateSession (%d): %s", fsStart.Code, fsStart.Body.String())
	}
	var fsEnv struct {
		Session struct {
			ID        string `json:"id"`
			Questions []struct {
				ID   string `json:"id"`
				Type string `json:"type"`
			} `json:"questions"`
		} `json:"session"`
	}
	_ = json.Unmarshal(fsStart.Body.Bytes(), &fsEnv)
	if len(fsEnv.Session.Questions) != 6 {
		t.Fatalf("expected 6 upfront free_sheet questions, got %d", len(fsEnv.Session.Questions))
	}
	firstFS := fsEnv.Session.Questions[0]
	putDraft := doJSONRequest(t, handler, http.MethodPut, "/api/v1/sessions/"+fsEnv.Session.ID+"/drafts", map[string]any{
		"sessionQuestionId": firstFS.ID,
		"submission":        submissionsByType[firstFS.Type],
	}, playerToken)
	if putDraft.Code != http.StatusOK {
		t.Fatalf("PUT /drafts (%d): %s", putDraft.Code, putDraft.Body.String())
	}
	if rdb != nil {
		_ = rdb.Del(ctx, "game:session:"+fsEnv.Session.ID).Err()
	}
	fsFinish := doJSONRequest(t, handler, http.MethodPost, "/api/v1/sessions/"+fsEnv.Session.ID+"/finish", map[string]any{}, playerToken)
	if fsFinish.Code != http.StatusOK || !bytes.Contains(fsFinish.Body.Bytes(), []byte(`"correctCount":1`)) {
		t.Fatalf("expected cold PG free_sheet finish to grade 1 draft correct (%d): %s", fsFinish.Code, fsFinish.Body.String())
	}
}

func TestPhase4MultiplayerRoomsAndRealWebSocketE2E(t *testing.T) {
	pool, _ := testdb.Setup(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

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
		t.Cleanup(func() { _ = rdb.Close() })
	}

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
	clk := clock.RealClock{}
	router, _ := server.NewRuntimeWithStorage(ctx, cfg, logger.New(cfg.LogLevel), pool, rdb, clk, newTestMemObjectStore(), true)
	srv := httptest.NewServer(router)
	defer srv.Close()

	// Admin logs in + creates a published single_choice quiz for multiplayer.
	adminToken, _, _ := loginAs(t, router, "admin", "AdminPass123!")
	quizRec := doJSONRequest(t, router, http.MethodPost, "/api/v1/quizzes", map[string]any{
		"categorySlug": "study",
		"title":        "Phase 4 WS E2E Quiz",
		"visibility":   "public",
	}, adminToken)
	if quizRec.Code != http.StatusCreated {
		t.Fatalf("create quiz (%d): %s", quizRec.Code, quizRec.Body.String())
	}
	var qzResp struct {
		Quiz struct {
			ID string `json:"id"`
		} `json:"quiz"`
	}
	_ = json.Unmarshal(quizRec.Body.Bytes(), &qzResp)
	addQ := doJSONRequest(t, router, http.MethodPost, "/api/v1/quizzes/"+qzResp.Quiz.ID+"/questions", map[string]any{
		"type": contracts.QuestionTypeSingleChoice,
		"content": map[string]any{
			"text":    "Capital of Japan?",
			"options": []map[string]any{{"id": "tk", "text": "Tokyo"}, {"id": "os", "text": "Osaka"}},
		},
		"answerSchema": map[string]any{"correctOptionId": "tk"},
		"settings":     map[string]any{"difficulty": "easy", "basePoints": 100, "timeLimit": 20},
	}, adminToken)
	if addQ.Code != http.StatusCreated {
		t.Fatalf("add question (%d): %s", addQ.Code, addQ.Body.String())
	}
	if pub := doJSONRequest(t, router, http.MethodPost, "/api/v1/quizzes/"+qzResp.Quiz.ID+"/publish", nil, adminToken); pub.Code != http.StatusOK {
		t.Fatalf("publish (%d): %s", pub.Code, pub.Body.String())
	}

	// Host creates speed_race room.
	crRec := doJSONRequest(t, router, http.MethodPost, "/api/v1/rooms", map[string]any{
		"quizId": qzResp.Quiz.ID,
		"mode":   "speed_race",
	}, adminToken)
	if crRec.Code != http.StatusCreated {
		t.Fatalf("create room (%d): %s", crRec.Code, crRec.Body.String())
	}
	var crEnv struct {
		Room struct {
			Room struct {
				ID   string `json:"id"`
				Code string `json:"code"`
			} `json:"room"`
		} `json:"room"`
		MemberToken string `json:"memberToken"`
	}
	_ = json.Unmarshal(crRec.Body.Bytes(), &crEnv)

	// Directory lists the open waiting room cleanly.
	dirRec := doJSONRequest(t, router, http.MethodGet, "/api/v1/rooms?status=waiting", nil, "")
	if dirRec.Code != http.StatusOK || !bytes.Contains(dirRec.Body.Bytes(), []byte(crEnv.Room.Room.Code)) {
		t.Fatalf("expected room %s in directory (%d): %s", crEnv.Room.Room.Code, dirRec.Code, dirRec.Body.String())
	}

	// Guest joins room by invite code.
	joinRec := doJSONRequest(t, router, http.MethodPost, "/api/v1/rooms/join", map[string]any{
		"code":     crEnv.Room.Room.Code,
		"nickname": "GuestWSE2E",
	}, "")
	if joinRec.Code != http.StatusOK {
		t.Fatalf("join room (%d): %s", joinRec.Code, joinRec.Body.String())
	}
	var jEnv struct {
		MemberToken string `json:"memberToken"`
	}
	_ = json.Unmarshal(joinRec.Body.Bytes(), &jEnv)

	// Dial live HTTP server over real /ws through middleware stack (Hijacker test!).
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?roomId=" + crEnv.Room.Room.ID
	hostWS, _, err := (&websocket.Dialer{Subprotocols: []string{"cobham-ws", "bearer." + adminToken}}).Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("host dial real /ws through chi middleware: %v", err)
	}
	defer func() { _ = hostWS.Close() }()

	guestWS, _, err := (&websocket.Dialer{Subprotocols: []string{"cobham-ws", "member." + jEnv.MemberToken}}).Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("guest dial real /ws through chi middleware: %v", err)
	}
	defer func() { _ = guestWS.Close() }()

	// Start match via REST -> read question:show over guestWS -> submit via WS -> host submits via REST -> auto-reveal -> finish -> reset!
	startRec := doJSONRequest(t, router, http.MethodPost, "/api/v1/rooms/"+crEnv.Room.Room.ID+"/start", map[string]any{}, adminToken)
	if startRec.Code != http.StatusOK {
		t.Fatalf("start room (%d): %s", startRec.Code, startRec.Body.String())
	}

	var questionID string
	_ = guestWS.SetReadDeadline(time.Now().Add(3 * time.Second))
	for i := 0; i < 8; i++ {
		_, raw, err := guestWS.ReadMessage()
		if err != nil {
			t.Fatalf("guest read WS frame failed: %v", err)
		}
		var env struct {
			Event   string          `json:"event"`
			Payload json.RawMessage `json:"payload"`
		}
		if json.Unmarshal(raw, &env) == nil && env.Event == "question:show" {
			var qShow struct {
				Question struct {
					ID string `json:"id"`
				} `json:"question"`
			}
			_ = json.Unmarshal(env.Payload, &qShow)
			questionID = qShow.Question.ID
			break
		}
	}
	if questionID == "" {
		t.Fatal("guest did not receive question:show over real /ws")
	}

	// Guest submits right answer via WebSocket!
	_ = guestWS.WriteJSON(map[string]any{
		"action": "answer:submit",
		"payload": map[string]any{
			"questionId":     questionID,
			"idempotencyKey": "ws-guest-q1",
			"submission":     map[string]any{"selectedOptionId": "tk"},
		},
	})
	// Host submits wrong answer via REST -> early close triggers answer:result -> Guest finishes #1!
	hostAns := doJSONRequest(t, router, http.MethodPost, "/api/v1/rooms/"+crEnv.Room.Room.ID+"/answers", map[string]any{
		"questionId":     questionID,
		"idempotencyKey": "rest-host-q1",
		"submission":     map[string]any{"selectedOptionId": "os"},
	}, adminToken)
	if hostAns.Code != http.StatusOK {
		t.Fatalf("host submit answer (%d): %s", hostAns.Code, hostAns.Body.String())
	}

	finRec := doJSONRequest(t, router, http.MethodPost, "/api/v1/rooms/"+crEnv.Room.Room.ID+"/finish", map[string]any{}, adminToken)
	if finRec.Code != http.StatusOK {
		t.Fatalf("finish room (%d): %s", finRec.Code, finRec.Body.String())
	}
	resRec := doJSONRequest(t, router, http.MethodGet, "/api/v1/rooms/"+crEnv.Room.Room.ID+"/result", nil, adminToken)
	if resRec.Code != http.StatusOK || !bytes.Contains(resRec.Body.Bytes(), []byte(`"GuestWSE2E"`)) {
		t.Fatalf("expected room result containing GuestWSE2E (%d): %s", resRec.Code, resRec.Body.String())
	}

	// Verify /rooms/history contains this room match AND Solo /sessions/history excludes it!
	rhRec := doJSONRequest(t, router, http.MethodGet, "/api/v1/rooms/history", nil, adminToken)
	if rhRec.Code != http.StatusOK || !bytes.Contains(rhRec.Body.Bytes(), []byte(crEnv.Room.Room.Code)) {
		t.Fatalf("expected room history to contain %s (%d): %s", crEnv.Room.Room.Code, rhRec.Code, rhRec.Body.String())
	}
	soloHist := doJSONRequest(t, router, http.MethodGet, "/api/v1/sessions/history", nil, adminToken)
	if soloHist.Code != http.StatusOK || bytes.Contains(soloHist.Body.Bytes(), []byte("Phase 4 WS E2E Quiz")) {
		t.Fatalf("SECURITY/ISOLATION VIOLATION: room match leaked into solo history (%d): %s", soloHist.Code, soloHist.Body.String())
	}

	// Reset room back to waiting lobby.
	rstRec := doJSONRequest(t, router, http.MethodPost, "/api/v1/rooms/"+crEnv.Room.Room.ID+"/reset", map[string]any{}, adminToken)
	if rstRec.Code != http.StatusOK || !bytes.Contains(rstRec.Body.Bytes(), []byte(`"status":"waiting"`)) {
		t.Fatalf("reset room failed (%d): %s", rstRec.Code, rstRec.Body.String())
	}
}

func TestHybridModeEndToEnd_IPGatesAndDynamicCookies(t *testing.T) {
	pool, _ := testdb.Setup(t, true)
	ctx := context.Background()
	q := database.NewQueries(pool)
	if _, err := seed.Run(ctx, q); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}
	if err := auth.EnsureBootstrapAdmin(ctx, q, "admin@cobham.local", "admin", "AdminPass123!"); err != nil {
		t.Fatalf("EnsureBootstrapAdmin: %v", err)
	}

	cfg := config.Config{
		NetworkMode:            config.NetworkModeHybrid,
		JWTSecret:              "hybrid-integration-secret-at-least-32-bytes",
		JWTAccessTTL:           15 * time.Minute,
		JWTRefreshTTL:          7 * 24 * time.Hour,
		CookieSecure:           false,
		CookieSecureMode:       config.CookieSecureAuto,
		AllowPrivateLANOrigins: true,
		TrustedProxies:         httpx.DefaultTrustedProxyPrefixes(),
		LANHostIP:              "192.168.1.252",
		ProxyPort:              80,
		PublicBaseURL:          "https://quiz.cobham.dev",
		AllowedOrigins:         []string{"https://quiz.cobham.dev"},
		LogLevel:               "error",
	}
	router := server.NewRouter(cfg, logger.New("error"), pool, nil, clock.RealClock{})

	// 1. Dynamic Secure cookies: HTTPS WAN through Docker bridge sets Secure; HTTP LAN omits Secure!
	httpsLogin := doJSONRequestFrom(t, router, "172.18.0.2:443", map[string]string{
		"X-Forwarded-For":   "203.0.113.10",
		"X-Forwarded-Proto": "https",
	}, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"identifier": "admin",
		"password":   "AdminPass123!",
	}, "")
	if httpsLogin.Code != http.StatusOK || !strings.Contains(httpsLogin.Header().Get("Set-Cookie"), "Secure") {
		t.Fatalf("expected Secure cookie for trusted X-Forwarded-Proto=https in hybrid, code=%d cookie=%q", httpsLogin.Code, httpsLogin.Header().Get("Set-Cookie"))
	}

	httpLanLogin := doJSONRequestFrom(t, router, "172.18.0.2:80", map[string]string{
		"X-Forwarded-For":   "192.168.1.50",
		"X-Forwarded-Proto": "http",
	}, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"identifier": "admin",
		"password":   "AdminPass123!",
	}, "")
	if httpLanLogin.Code != http.StatusOK || strings.Contains(httpLanLogin.Header().Get("Set-Cookie"), "Secure") {
		t.Fatalf("expected non-Secure cookie for plain HTTP LAN in hybrid, code=%d cookie=%q", httpLanLogin.Code, httpLanLogin.Header().Get("Set-Cookie"))
	}
	var adminAuth struct {
		AccessToken string `json:"accessToken"`
	}
	_ = json.Unmarshal(httpLanLogin.Body.Bytes(), &adminAuth)

	// Publish one quiz cleanly
	qzRec := doJSONRequestFrom(t, router, "192.168.1.50:5000", nil, http.MethodPost, "/api/v1/quizzes", map[string]any{
		"categorySlug": "study",
		"title":        "Hybrid Gate Quiz",
		"visibility":   "public",
	}, adminAuth.AccessToken)
	if qzRec.Code != http.StatusCreated {
		t.Fatalf("create quiz failed (%d): %s", qzRec.Code, qzRec.Body.String())
	}
	var qzEnv struct {
		Quiz struct {
			ID string `json:"id"`
		} `json:"quiz"`
	}
	_ = json.Unmarshal(qzRec.Body.Bytes(), &qzEnv)
	qAddRec := doJSONRequestFrom(t, router, "192.168.1.50:5000", nil, http.MethodPost, "/api/v1/quizzes/"+qzEnv.Quiz.ID+"/questions", map[string]any{
		"type":         contracts.QuestionTypeTrueFalse,
		"content":      map[string]any{"text": "1+1=2?"},
		"answerSchema": map[string]any{"correctValue": true},
		"settings":     map[string]any{"difficulty": "easy", "basePoints": 100},
	}, adminAuth.AccessToken)
	if qAddRec.Code != http.StatusCreated {
		t.Fatalf("add question failed (%d): %s", qAddRec.Code, qAddRec.Body.String())
	}
	pubRec := doJSONRequestFrom(t, router, "192.168.1.50:5000", nil, http.MethodPost, "/api/v1/quizzes/"+qzEnv.Quiz.ID+"/publish", nil, adminAuth.AccessToken)
	if pubRec.Code != http.StatusOK {
		t.Fatalf("publish quiz failed (%d): %s", pubRec.Code, pubRec.Body.String())
	}

	// Create 1 LAN-only room and 1 WAN-enabled room from LAN Host
	lanRoomRec := doJSONRequestFrom(t, router, "192.168.1.50:5000", nil, http.MethodPost, "/api/v1/rooms", map[string]any{
		"quizId":      qzEnv.Quiz.ID,
		"mode":        "speed_race",
		"networkMode": "lan",
	}, adminAuth.AccessToken)
	if lanRoomRec.Code != http.StatusCreated {
		t.Fatalf("create LAN room failed (%d): %s", lanRoomRec.Code, lanRoomRec.Body.String())
	}
	wanRoomRec := doJSONRequestFrom(t, router, "192.168.1.50:5000", nil, http.MethodPost, "/api/v1/rooms", map[string]any{
		"quizId":      qzEnv.Quiz.ID,
		"mode":        "speed_race",
		"networkMode": "public",
	}, adminAuth.AccessToken)
	if wanRoomRec.Code != http.StatusCreated {
		t.Fatalf("create WAN room failed (%d): %s", wanRoomRec.Code, wanRoomRec.Body.String())
	}
	var lanCodeEnv, wanCodeEnv struct {
		Room struct {
			Room struct {
				Code string `json:"code"`
			} `json:"room"`
		} `json:"room"`
	}
	_ = json.Unmarshal(lanRoomRec.Body.Bytes(), &lanCodeEnv)
	_ = json.Unmarshal(wanRoomRec.Body.Bytes(), &wanCodeEnv)

	// Spoofed WAN request via trusted bridge (192.168.1.99, 203.0.113.55) sees ONLY WAN room in GET /rooms and gets 403 ERR_ROOM_LAN_ONLY on LAN room!
	wanDir := doJSONRequestFrom(t, router, "172.18.0.2:80", map[string]string{
		"X-Forwarded-For": "192.168.1.99, 203.0.113.55",
	}, http.MethodGet, "/api/v1/rooms", nil, "")
	if wanDir.Code != http.StatusOK || bytes.Contains(wanDir.Body.Bytes(), []byte(lanCodeEnv.Room.Room.Code)) || !bytes.Contains(wanDir.Body.Bytes(), []byte(wanCodeEnv.Room.Room.Code)) {
		t.Fatalf("WAN directory mismatch (%d): %s", wanDir.Code, wanDir.Body.String())
	}
	wanLanJoin := doJSONRequestFrom(t, router, "172.18.0.2:80", map[string]string{
		"X-Forwarded-For": "192.168.1.99, 203.0.113.55",
	}, http.MethodPost, "/api/v1/rooms/join", map[string]string{
		"code":     lanCodeEnv.Room.Room.Code,
		"nickname": "Spoofer",
	}, "")
	if wanLanJoin.Code != http.StatusForbidden || !bytes.Contains(wanLanJoin.Body.Bytes(), []byte(apperr.ErrRoomLANOnly)) {
		t.Fatalf("expected 403 ERR_ROOM_LAN_ONLY on spoofed WAN join, got %d: %s", wanLanJoin.Code, wanLanJoin.Body.String())
	}

	// Real LAN client joins LAN room cleanly!
	lanJoin := doJSONRequestFrom(t, router, "172.18.0.2:80", map[string]string{
		"X-Forwarded-For": "192.168.1.77",
	}, http.MethodPost, "/api/v1/rooms/join", map[string]string{
		"code":     lanCodeEnv.Room.Room.Code,
		"nickname": "LanStudent",
	}, "")
	if lanJoin.Code != http.StatusOK {
		t.Fatalf("expected real LAN client to join LAN room, got %d: %s", lanJoin.Code, lanJoin.Body.String())
	}
}
