package auth_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/auth"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

func TestLoginAndRefresh_CookieSecurity(t *testing.T) {
	for _, tc := range []struct {
		name       string
		mode       string
		wantSecure bool
	}{
		{name: "lan omits Secure", mode: config.NetworkModeLAN, wantSecure: false},
		{name: "public sets Secure", mode: config.NetworkModePublic, wantSecure: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, _, _ := newTestAuthService(t, contracts.DefaultAccessPolicy(), tc.mode)
			mw := auth.NewMiddleware(svc)
			handler := auth.NewHandler(svc, mw)

			r := chi.NewRouter()
			handler.RegisterRoutes(r)

			regBody, _ := json.Marshal(map[string]string{
				"email":    "cookie@cobham.local",
				"username": "cookieuser",
				"password": "Password123!",
			})
			regReq := httptest.NewRequest(http.MethodPost, "/auth/register", bytes.NewReader(regBody))
			regRec := httptest.NewRecorder()
			r.ServeHTTP(regRec, regReq)
			if regRec.Code != http.StatusCreated {
				t.Fatalf("expected 201 on register, got %d: %s", regRec.Code, regRec.Body.String())
			}

			loginBody, _ := json.Marshal(map[string]string{
				"identifier": "cookieuser",
				"password":   "Password123!",
			})
			loginReq := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(loginBody))
			loginRec := httptest.NewRecorder()
			r.ServeHTTP(loginRec, loginReq)
			if loginRec.Code != http.StatusOK {
				t.Fatalf("expected 200 on login, got %d: %s", loginRec.Code, loginRec.Body.String())
			}

			setCookie := loginRec.Header().Get("Set-Cookie")
			if setCookie == "" {
				t.Fatalf("expected Set-Cookie header on login")
			}
			if !strings.Contains(setCookie, "HttpOnly") {
				t.Fatalf("expected HttpOnly in Set-Cookie %q", setCookie)
			}
			if !strings.Contains(setCookie, "SameSite=Lax") {
				t.Fatalf("expected SameSite=Lax in Set-Cookie %q", setCookie)
			}
			hasSecure := strings.Contains(setCookie, "Secure")
			if hasSecure != tc.wantSecure {
				t.Fatalf("mode %s expected Secure=%v in Set-Cookie %q", tc.mode, tc.wantSecure, setCookie)
			}

			// Replay cookie on /auth/refresh
			cookies := loginRec.Result().Cookies()
			if len(cookies) == 0 {
				t.Fatalf("expected parsed cookie from login response")
			}
			refreshReq := httptest.NewRequest(http.MethodPost, "/auth/refresh", nil)
			for _, c := range cookies {
				refreshReq.AddCookie(c)
			}
			refreshRec := httptest.NewRecorder()
			r.ServeHTTP(refreshRec, refreshReq)
			if refreshRec.Code != http.StatusOK {
				t.Fatalf("expected 200 on refresh, got %d: %s", refreshRec.Code, refreshRec.Body.String())
			}
			refreshSetCookie := refreshRec.Header().Get("Set-Cookie")
			if strings.Contains(refreshSetCookie, "Secure") != tc.wantSecure {
				t.Fatalf("refresh cookie mode %s expected Secure=%v, got %q", tc.mode, tc.wantSecure, refreshSetCookie)
			}
		})
	}
}
