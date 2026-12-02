package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/ratelimit"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
)

func TestIsOriginAllowed_RejectsNonHTTPSchemes(t *testing.T) {
	cfg := config.Config{
		AllowPrivateLANOrigins: true,
		AllowedOrigins:         []string{"https://quiz.cobham.dev"},
	}

	cases := []struct {
		origin string
		want   bool
	}{
		{"javascript://192.168.1.50", false},
		{"file://localhost", false},
		{"data://127.0.0.1", false},
		{"ws://localhost:3000", false},
		{"http://192.168.1.50:3000", true},
		{"https://quiz.local", true},
		{"http://127.0.0.1:5173", true},
		{"https://quiz.cobham.dev", true},
		{"http://8.8.8.8", false},
	}

	for _, tc := range cases {
		if got := isOriginAllowed(tc.origin, cfg); got != tc.want {
			t.Fatalf("isOriginAllowed(%q) = %v, want %v", tc.origin, got, tc.want)
		}
	}
}

func TestCORSAndRateLimitMiddleware(t *testing.T) {
	cfg := config.Config{AllowPrivateLANOrigins: true}
	corsHandler := corsMiddleware(cfg)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	reqBad := httptest.NewRequest(http.MethodGet, "/api/v1/quizzes", nil)
	reqBad.Header.Set("Origin", "javascript://192.168.1.10")
	recBad := httptest.NewRecorder()
	corsHandler.ServeHTTP(recBad, reqBad)
	if recBad.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("expected blocked javascript:// origin to receive no CORS header")
	}

	reqOpt := httptest.NewRequest(http.MethodOptions, "/api/v1/quizzes", nil)
	reqOpt.Header.Set("Origin", "http://192.168.1.25:8080")
	recOpt := httptest.NewRecorder()
	corsHandler.ServeHTTP(recOpt, reqOpt)
	if recOpt.Code != http.StatusNoContent || recOpt.Header().Get("Access-Control-Allow-Origin") != "http://192.168.1.25:8080" {
		t.Fatalf("expected 204 with LAN CORS header, got %d / %q", recOpt.Code, recOpt.Header().Get("Access-Control-Allow-Origin"))
	}

	limiter := ratelimit.NewMemoryLimiter(clock.RealClock{}, config.NetworkModePublic)
	rlHandler := rateLimitMiddleware(limiter, cfg, nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for i := 0; i < 65; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
		req.RemoteAddr = "203.0.113.10:12345"
		rec := httptest.NewRecorder()
		rlHandler.ServeHTTP(rec, req)
		if i == 64 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("expected 429 after exceeding public auth IP limit, got %d", rec.Code)
		}
	}
}
