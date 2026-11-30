package media

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

const multipartOverheadBytes int64 = 1 << 20 // 1 MiB allowance for multipart boundary and headers

// Handler exposes HTTP upload and streaming endpoints for quiz media assets.
type Handler struct {
	svc *Service
}

// NewHandler constructs a media HTTP Handler backed by svc.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mounts POST /media/upload on api (capability-gated) and GET /media/{id} on both api and root.
func (h *Handler) RegisterRoutes(api chi.Router, root chi.Router, mw contracts.RouteAuth) {
	api.Group(func(ar chi.Router) {
		ar.Use(mw.RequireAuth)
		ar.Use(mw.RequireCapability(contracts.CapCreateQuiz))
		ar.Post("/media/upload", h.Upload)
	})
	api.Get("/media/{id}", h.StreamMedia)
	if root != nil {
		root.Get("/media/{id}", h.StreamMedia)
	}
}

// Upload handles POST /api/v1/media/upload for authenticated creators/admins.
func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	actor, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes+multipartOverheadBytes)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			httpx.WriteError(w, apperr.New(apperr.ErrMediaTooLarge, http.StatusRequestEntityTooLarge, map[string]any{
				"maxBytes": MaxUploadBytes,
			}))
			return
		}
		httpx.WriteError(w, apperr.Validation(map[string]any{"field": "file", "reason": "invalid_multipart"}))
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, apperr.Validation(map[string]any{"field": "file", "reason": "required"}))
		return
	}
	defer file.Close()

	asset, err := h.svc.Upload(r.Context(), actor.UserID, header.Filename, file)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, UploadResponse{Asset: asset})
}

// StreamMedia handles GET /media/{id} and GET /api/v1/media/{id} with hardened MIME headers.
func (h *Handler) StreamMedia(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, apperr.NotFound(map[string]any{"resource": "media_asset"}))
		return
	}

	rc, asset, err := h.svc.Open(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer rc.Close()

	w.Header().Set("Content-Type", asset.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(asset.SizeBytes, 10))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}
