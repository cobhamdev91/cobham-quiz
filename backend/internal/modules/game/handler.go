package game

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

const (
	soloTokenCookieName = "cobham_solo_token"
	soloTokenHeaderName = "X-Session-Player-Token"
	soloCookieMaxAgeSec = 7200
)

// Handler exposes HTTP REST endpoints for Game Modes, Solo Sessions, Progress Flagging, and History.
type Handler struct {
	svc              *Service
	cookieSecure     bool
	cookieSecureMode string
}

// NewHandler constructs a game HTTP Handler backed by svc.
func NewHandler(svc *Service, cookieSecure bool) *Handler {
	mode := httpx.CookieSecureFalse
	if cookieSecure {
		mode = httpx.CookieSecureTrue
	}
	return NewHandlerWithCookieMode(svc, mode)
}

// NewHandlerWithCookieMode constructs a game HTTP Handler with an explicit cookie security mode ("auto" | "true" | "false").
func NewHandlerWithCookieMode(svc *Service, cookieSecureMode string) *Handler {
	return &Handler{
		svc:              svc,
		cookieSecure:     cookieSecureMode == httpx.CookieSecureTrue,
		cookieSecureMode: cookieSecureMode,
	}
}

// RegisterRoutes mounts all Phase 3 Game Engine endpoints onto api using mw.
func (h *Handler) RegisterRoutes(api chi.Router, mw contracts.RouteAuth) {
	api.Group(func(pr chi.Router) {
		pr.Use(mw.OptionalAuth)
		pr.Get("/game-modes", h.ListModes)
		pr.Post("/sessions", h.CreateSession)
		pr.Get("/sessions/{id}", h.GetSession)
		pr.Put("/sessions/{id}/drafts", h.PutDraft)
		pr.Post("/sessions/{id}/answers", h.SubmitAnswer)
		pr.Post("/sessions/{id}/next", h.NextOrSkip)
		pr.Post("/sessions/{id}/pause", h.PauseSession)
		pr.Post("/sessions/{id}/resume", h.ResumeSession)
		pr.Post("/sessions/{id}/finish", h.FinishSession)
		pr.Get("/sessions/{id}/result", h.GetResult)
	})

	api.Group(func(ar chi.Router) {
		ar.Use(mw.RequireAuth)
		ar.Get("/sessions/history", h.ListHistory)
		ar.Post("/progress/questions/{questionId}/flag", h.SetQuestionFlag)
		ar.Get("/quizzes/{id}/progress-summary", h.GetQuizProgressSummary)
	})
}

// ListModes handles GET /game-modes.
func (h *Handler) ListModes(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"modes": h.svc.ListModes(),
	})
}

// CreateSession handles POST /sessions.
func (h *Handler) CreateSession(w http.ResponseWriter, r *http.Request) {
	var input CreateSessionInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}

	caller := optionalPrincipal(r)
	res, err := h.svc.CreateSession(r.Context(), caller, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	if res.PlayerToken != "" {
		http.SetCookie(w, &http.Cookie{
			Name:     soloTokenCookieName,
			Value:    res.PlayerToken,
			Path:     "/api/v1/sessions",
			MaxAge:   soloCookieMaxAgeSec,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   httpx.ShouldUseSecureCookie(r, h.cookieSecureMode),
		})
	}

	httpx.WriteJSON(w, http.StatusCreated, res)
}

// GetSession handles GET /sessions/{id}.
func (h *Handler) GetSession(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := parseUUIDParam(w, r, "id", "session")
	if !ok {
		return
	}
	snap, err := h.svc.GetSession(r.Context(), optionalPrincipal(r), sessionID, extractPlayerToken(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"session": snap})
}

// PutDraft handles PUT /sessions/{id}/drafts.
func (h *Handler) PutDraft(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := parseUUIDParam(w, r, "id", "session")
	if !ok {
		return
	}
	var input PutDraftInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	snap, err := h.svc.PutDraft(r.Context(), optionalPrincipal(r), sessionID, extractPlayerToken(r), input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"session": snap})
}

// SubmitAnswer handles POST /sessions/{id}/answers.
func (h *Handler) SubmitAnswer(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := parseUUIDParam(w, r, "id", "session")
	if !ok {
		return
	}
	var input SubmitAnswerInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	outcome, err := h.svc.SubmitAnswer(r.Context(), optionalPrincipal(r), sessionID, extractPlayerToken(r), input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, outcome)
}

type nextRequest struct {
	Skip bool `json:"skip"`
}

// NextOrSkip handles POST /sessions/{id}/next.
func (h *Handler) NextOrSkip(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := parseUUIDParam(w, r, "id", "session")
	if !ok {
		return
	}
	var req nextRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &req); err != nil {
			// Treat truly empty EOF body gracefully while rejecting malformed JSON.
			if !strings.Contains(err.Error(), io.EOF.Error()) {
				httpx.WriteError(w, err)
				return
			}
		}
	}
	snap, err := h.svc.NextOrSkip(r.Context(), optionalPrincipal(r), sessionID, extractPlayerToken(r), req.Skip)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"session": snap})
}

// PauseSession handles POST /sessions/{id}/pause.
func (h *Handler) PauseSession(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := parseUUIDParam(w, r, "id", "session")
	if !ok {
		return
	}
	snap, err := h.svc.PauseSession(r.Context(), optionalPrincipal(r), sessionID, extractPlayerToken(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"session": snap})
}

// ResumeSession handles POST /sessions/{id}/resume.
func (h *Handler) ResumeSession(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := parseUUIDParam(w, r, "id", "session")
	if !ok {
		return
	}
	snap, err := h.svc.ResumeSession(r.Context(), optionalPrincipal(r), sessionID, extractPlayerToken(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"session": snap})
}

// FinishSession handles POST /sessions/{id}/finish.
func (h *Handler) FinishSession(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := parseUUIDParam(w, r, "id", "session")
	if !ok {
		return
	}
	snap, err := h.svc.FinishSession(r.Context(), optionalPrincipal(r), sessionID, extractPlayerToken(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"session": snap})
}

// GetResult handles GET /sessions/{id}/result.
func (h *Handler) GetResult(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := parseUUIDParam(w, r, "id", "session")
	if !ok {
		return
	}
	detail, err := h.svc.GetResult(r.Context(), optionalPrincipal(r), sessionID, extractPlayerToken(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"result": detail})
}

// ListHistory handles GET /sessions/history.
func (h *Handler) ListHistory(w http.ResponseWriter, r *http.Request) {
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	q := r.URL.Query()
	limit := 20
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v <= 0 {
			httpx.WriteError(w, apperr.Validation(map[string]any{"field": "limit", "reason": "invalid_integer"}))
			return
		}
		limit = v
	}
	offset := 0
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			httpx.WriteError(w, apperr.Validation(map[string]any{"field": "offset", "reason": "invalid_integer"}))
			return
		}
		offset = v
	}

	res, err := h.svc.ListHistory(r.Context(), caller, GameHistoryFilter{
		Mode:   q.Get("mode"),
		Status: q.Get("status"),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

type flagQuestionRequest struct {
	Flagged bool `json:"flagged"`
}

// SetQuestionFlag handles POST /progress/questions/{questionId}/flag.
func (h *Handler) SetQuestionFlag(w http.ResponseWriter, r *http.Request) {
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	qID, ok := parseUUIDParam(w, r, "questionId", "questionId")
	if !ok {
		return
	}
	var req flagQuestionRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	flagged, err := h.svc.SetQuestionFlag(r.Context(), &caller, qID, req.Flagged)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"questionId": qID,
		"flagged":    flagged,
	})
}

// GetQuizProgressSummary handles GET /quizzes/{id}/progress-summary.
func (h *Handler) GetQuizProgressSummary(w http.ResponseWriter, r *http.Request) {
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	quizID, ok := parseUUIDParam(w, r, "id", "quizId")
	if !ok {
		return
	}
	summary, err := h.svc.GetQuizProgressSummary(r.Context(), &caller, quizID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"summary": summary})
}

func optionalPrincipal(r *http.Request) *contracts.Principal {
	if p, ok := contracts.PrincipalFromContext(r.Context()); ok {
		return &p
	}
	return nil
}

func extractPlayerToken(r *http.Request) string {
	if tok := strings.TrimSpace(r.Header.Get(soloTokenHeaderName)); tok != "" {
		return tok
	}
	if cookie, err := r.Cookie(soloTokenCookieName); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

func parseUUIDParam(w http.ResponseWriter, r *http.Request, param, field string) (uuid.UUID, bool) {
	raw := strings.TrimSpace(chi.URLParam(r, param))
	parsed, err := uuid.Parse(raw)
	if err != nil || parsed == uuid.Nil {
		httpx.WriteError(w, apperr.Validation(map[string]any{"field": field, "reason": "invalid_uuid"}))
		return uuid.Nil, false
	}
	return parsed, true
}

