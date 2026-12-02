package system

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

// Handler exposes HTTP endpoints for system capabilities, network info, healthz, and categories.
type Handler struct {
	svc *Service
}

// NewHandler creates a system HTTP handler backed by svc.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mounts public system and catalog routes onto r.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/healthz", h.Healthz)
	r.Get("/system/capabilities", h.Capabilities)
	r.Get("/system/network-info", h.NetworkInfo)
	r.Get("/categories", h.Categories)
}

// Healthz handles GET /healthz.
func (h *Handler) Healthz(w http.ResponseWriter, r *http.Request) {
	status, ok := h.svc.Health(r.Context())
	code := http.StatusOK
	if !ok {
		code = http.StatusServiceUnavailable
	}
	httpx.WriteJSON(w, code, status)
}

// Capabilities handles GET /system/capabilities.
func (h *Handler) Capabilities(w http.ResponseWriter, r *http.Request) {
	policy, err := h.svc.Capabilities(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, policy)
}

// NetworkInfo handles GET /system/network-info.
func (h *Handler) NetworkInfo(w http.ResponseWriter, r *http.Request) {
	isPrivateLAN := true
	if netInfo, ok := httpx.NetInfoFromContext(r.Context()); ok {
		isPrivateLAN = netInfo.IsPrivateLAN
	}
	httpx.WriteJSON(w, http.StatusOK, h.svc.NetworkInfoForClient(isPrivateLAN))
}

// Categories handles GET /categories.
func (h *Handler) Categories(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListCategories(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"categories": items})
}
