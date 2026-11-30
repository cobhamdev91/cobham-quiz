package admin

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

// Handler exposes HTTP endpoints for admin governance under /admin/*.
type Handler struct {
	svc *Service
}

// NewHandler creates an admin Handler backed by svc.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mounts admin routes protected by authentication and the admin role.
func (h *Handler) RegisterRoutes(r chi.Router, mw contracts.RouteAuth) {
	r.Route("/admin", func(ar chi.Router) {
		ar.Use(mw.RequireAuth)
		ar.Use(mw.RequireRole(contracts.RoleAdmin))

		ar.Get("/settings", h.GetSettings)
		ar.Patch("/settings/access-policy", h.UpdateAccessPolicy)

		ar.Get("/users", h.ListUsers)
		ar.Post("/users", h.CreateUser)
		ar.Patch("/users/{id}", h.UpdateUser)
		ar.Post("/users/{id}/reset-password", h.ResetPassword)
		ar.Delete("/users/{id}/sessions", h.RevokeSessions)

		ar.Get("/categories", h.ListCategories)
		ar.Post("/categories", h.CreateCategory)
		ar.Patch("/categories/{id}", h.UpdateCategory)
		ar.Delete("/categories/{id}", h.DeleteCategory)

		ar.Get("/audit-logs", h.ListAuditLogs)
	})
}

// GetSettings handles GET /admin/settings.
func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.GetSettings(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// UpdateAccessPolicy handles PATCH /admin/settings/access-policy.
func (h *Handler) UpdateAccessPolicy(w http.ResponseWriter, r *http.Request) {
	actor, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	var policy contracts.AccessPolicy
	if err := httpx.DecodeJSON(r, &policy); err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.svc.UpdateAccessPolicy(r.Context(), actor.UserID, policy)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// ListUsers handles GET /admin/users.
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res, err := h.svc.ListUsers(r.Context(), ListUsersFilter{
		Search: q.Get("search"),
		Role:   q.Get("role"),
		Status: q.Get("status"),
		Limit:  parseInt32Query(q.Get("limit"), 50),
		Offset: parseInt32Query(q.Get("offset"), 0),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// CreateUser handles POST /admin/users.
func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	var in CreateUserInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	user, err := h.svc.CreateUser(r.Context(), actor.UserID, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"user": user})
}

// UpdateUser handles PATCH /admin/users/:id.
func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	targetID, err := parseUUIDParam(r, "id")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in UpdateUserInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	user, err := h.svc.UpdateUser(r.Context(), actor.UserID, targetID, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": user})
}

// ResetPassword handles POST /admin/users/:id/reset-password.
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	actor, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	targetID, err := parseUUIDParam(r, "id")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in ResetPasswordInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.ResetUserPassword(r.Context(), actor.UserID, targetID, in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusNoContent, nil)
}

// RevokeSessions handles DELETE /admin/users/:id/sessions.
func (h *Handler) RevokeSessions(w http.ResponseWriter, r *http.Request) {
	actor, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	targetID, err := parseUUIDParam(r, "id")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.RevokeUserSessions(r.Context(), actor.UserID, targetID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusNoContent, nil)
}

// ListCategories handles GET /admin/categories.
func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListCategories(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"categories": items})
}

// CreateCategory handles POST /admin/categories.
func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	actor, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	var in CreateCategoryInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	cat, err := h.svc.CreateCategory(r.Context(), actor.UserID, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"category": cat})
}

// UpdateCategory handles PATCH /admin/categories/:id.
func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	actor, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	catID, err := parseUUIDParam(r, "id")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in UpdateCategoryInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	cat, err := h.svc.UpdateCategory(r.Context(), actor.UserID, catID, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"category": cat})
}

// DeleteCategory handles DELETE /admin/categories/:id.
func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	actor, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	catID, err := parseUUIDParam(r, "id")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.DeleteCategory(r.Context(), actor.UserID, catID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusNoContent, nil)
}

// ListAuditLogs handles GET /admin/audit-logs.
func (h *Handler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := h.svc.ListAuditLogs(
		r.Context(),
		parseInt32Query(q.Get("limit"), 50),
		parseInt32Query(q.Get("offset"), 0),
	)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"logs": items})
}

func parseUUIDParam(r *http.Request, name string) (uuid.UUID, error) {
	raw := chi.URLParam(r, name)
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, apperr.Validation(map[string]any{"param": name, "reason": "invalid_uuid"})
	}
	return id, nil
}

func parseInt32Query(raw string, fallback int32) int32 {
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return fallback
	}
	return int32(v)
}
