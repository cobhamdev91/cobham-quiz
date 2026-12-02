package auth

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

// Handler exposes HTTP endpoints for authentication and session lifecycle.
type Handler struct {
	svc *Service
	mw  *Middleware
}

// NewHandler constructs an auth Handler.
func NewHandler(svc *Service, mw *Middleware) *Handler {
	return &Handler{svc: svc, mw: mw}
}

// RegisterRoutes mounts auth endpoints onto r.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/auth/register", h.Register)
	r.Post("/auth/login", h.Login)
	r.Post("/auth/refresh", h.Refresh)
	r.Post("/auth/logout", h.Logout)
	r.Post("/auth/guest", h.Guest)
	r.With(h.mw.RequireAuth).Get("/auth/me", h.Me)
}

// Register handles POST /auth/register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var in RegisterInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.svc.Register(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if res.RefreshToken != "" {
		h.setRefreshCookie(w, r, res.RefreshToken, h.svc.Config().JWTRefreshTTL)
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

// Login handles POST /auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var in LoginInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.svc.Login(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.setRefreshCookie(w, r, res.RefreshToken, h.svc.Config().JWTRefreshTTL)
	httpx.WriteJSON(w, http.StatusOK, res)
}

// Refresh handles POST /auth/refresh.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	rawToken := readRefreshCookie(r)
	if rawToken == "" && r.ContentLength > 0 {
		var body struct {
			RefreshToken string `json:"refreshToken"`
		}
		if err := httpx.DecodeJSON(r, &body); err != nil {
			httpx.WriteError(w, err)
			return
		}
		rawToken = body.RefreshToken
	}

	res, err := h.svc.Refresh(r.Context(), rawToken)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.setRefreshCookie(w, r, res.RefreshToken, h.svc.Config().JWTRefreshTTL)
	httpx.WriteJSON(w, http.StatusOK, res)
}

// Logout handles POST /auth/logout.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	rawToken := readRefreshCookie(r)
	if err := h.svc.Logout(r.Context(), rawToken); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.clearRefreshCookie(w, r)
	httpx.WriteJSON(w, http.StatusNoContent, nil)
}

// Guest handles POST /auth/guest.
func (h *Handler) Guest(w http.ResponseWriter, r *http.Request) {
	var in GuestJoinInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.svc.GuestJoin(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// Me handles GET /auth/me.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	p, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) cookieSecureForRequest(r *http.Request) bool {
	cfg := h.svc.Config()
	mode := cfg.CookieSecureMode
	if mode == "" {
		if cfg.CookieSecure {
			mode = httpx.CookieSecureTrue
		} else {
			mode = httpx.CookieSecureFalse
		}
	}
	return httpx.ShouldUseSecureCookie(r, mode)
}

func (h *Handler) setRefreshCookie(w http.ResponseWriter, r *http.Request, token string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		Secure:   h.cookieSecureForRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearRefreshCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecureForRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func readRefreshCookie(r *http.Request) string {
	c, err := r.Cookie(RefreshCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}
