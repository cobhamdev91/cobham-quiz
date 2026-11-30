package auth

import (
	"net/http"
	"slices"
	"strings"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

// Middleware enforces authentication, role membership, and policy-driven capabilities on HTTP routes.
type Middleware struct {
	svc *Service
}

// NewMiddleware constructs an auth Middleware backed by svc.
func NewMiddleware(svc *Service) *Middleware {
	return &Middleware{svc: svc}
}

// RequireAuth rejects requests without a valid active Bearer JWT or revoked/disabled session.
func (m *Middleware) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := extractBearerToken(r.Header.Get("Authorization"))
		if !ok {
			httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
			return
		}
		principal, err := m.svc.AuthenticateAccessToken(r.Context(), raw)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(contracts.ContextWithPrincipal(r.Context(), principal)))
	})
}

// OptionalAuth attaches Principal when a valid Bearer token is present and proceeds anonymously otherwise.
func (m *Middleware) OptionalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if raw, ok := extractBearerToken(r.Header.Get("Authorization")); ok {
			if principal, err := m.svc.AuthenticateAccessToken(r.Context(), raw); err == nil {
				r = r.WithContext(contracts.ContextWithPrincipal(r.Context(), principal))
			}
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole rejects authenticated principals whose role is not in roles.
func (m *Middleware) RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := contracts.PrincipalFromContext(r.Context())
			if !ok {
				httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
				return
			}
			if !slices.Contains(roles, p.Role) {
				httpx.WriteError(w, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"requiredRoles": roles}))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireCapability rejects principals lacking the named live capability flag.
func (m *Middleware) RequireCapability(capKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := contracts.PrincipalFromContext(r.Context())
			if !ok {
				httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
				return
			}
			if !p.Capabilities[capKey] {
				httpx.WriteError(w, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"requiredCapability": capKey}))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func extractBearerToken(header string) (string, bool) {
	if header == "" {
		return "", false
	}
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	token := strings.TrimSpace(parts[1])
	return token, token != ""
}
