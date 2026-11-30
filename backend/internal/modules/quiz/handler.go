package quiz

import (
	"fmt"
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

const maxImportBodyBytes int64 = 4 << 20 // 4 MiB for bulk quiz JSON imports

// Handler exposes HTTP REST endpoints for quiz catalog discovery, authoring, preview, and import/export.
type Handler struct {
	svc *Service
}

// NewHandler constructs a quiz HTTP Handler backed by svc.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mounts quiz and question authoring endpoints onto r using mw for auth and capability gating.
func (h *Handler) RegisterRoutes(r chi.Router, mw contracts.RouteAuth) {
	r.Group(func(pr chi.Router) {
		pr.Use(mw.OptionalAuth)
		pr.Get("/quizzes", h.ListQuizzes)
		pr.Get("/quizzes/{id}", h.GetQuiz)
	})

	r.Group(func(ar chi.Router) {
		ar.Use(mw.RequireAuth)

		ar.Group(func(cr chi.Router) {
			cr.Use(mw.RequireCapability(contracts.CapCreateQuiz))
			cr.Post("/quizzes", h.CreateQuiz)
			cr.Post("/quizzes/import", h.ImportQuiz)
			cr.Post("/quizzes/{id}/duplicate", h.DuplicateQuiz)

			cr.Patch("/quizzes/{id}", h.UpdateQuiz)
			cr.Delete("/quizzes/{id}", h.DeleteQuiz)
			cr.Post("/quizzes/{id}/publish", h.PublishQuiz)
			cr.Post("/quizzes/{id}/preview-evaluate", h.EvaluatePreview)

			cr.Post("/quizzes/{id}/topics", h.CreateTopic)
			cr.Patch("/quizzes/{id}/topics/{topicId}", h.UpdateTopic)
			cr.Delete("/quizzes/{id}/topics/{topicId}", h.DeleteTopic)

			cr.Post("/quizzes/{id}/questions", h.CreateQuestion)
			cr.Put("/quizzes/{id}/questions/reorder", h.ReorderQuestions)
			cr.Patch("/questions/{id}", h.UpdateQuestion)
			cr.Delete("/questions/{id}", h.DeleteQuestion)
		})

		ar.Get("/quizzes/{id}/export", h.ExportQuiz)
	})
}

// ListQuizzes handles GET /quizzes with category, tag, search, ownership, visibility, and pagination filters.
func (h *Handler) ListQuizzes(w http.ResponseWriter, r *http.Request) {
	var viewer *contracts.Principal
	if p, ok := contracts.PrincipalFromContext(r.Context()); ok {
		viewer = &p
	}

	q := r.URL.Query()
	var ownerPtr *uuid.UUID
	if rawOwner := strings.TrimSpace(q.Get("ownerId")); rawOwner != "" {
		parsed, err := uuid.Parse(rawOwner)
		if err != nil {
			httpx.WriteError(w, apperr.Validation(map[string]any{"field": "ownerId", "reason": "invalid_uuid"}))
			return
		}
		ownerPtr = &parsed
	}

	limit := int32(20)
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n <= 0 {
			httpx.WriteError(w, apperr.Validation(map[string]any{"field": "limit", "reason": "invalid_integer"}))
			return
		}
		limit = int32(n)
	}
	offset := int32(0)
	if rawOffset := strings.TrimSpace(q.Get("offset")); rawOffset != "" {
		n, err := strconv.Atoi(rawOffset)
		if err != nil || n < 0 {
			httpx.WriteError(w, apperr.Validation(map[string]any{"field": "offset", "reason": "invalid_integer"}))
			return
		}
		offset = int32(n)
	}

	mineOnly := strings.EqualFold(strings.TrimSpace(q.Get("mine")), "true") || strings.TrimSpace(q.Get("mine")) == "1"

	res, err := h.svc.ListQuizzes(r.Context(), viewer, ListQuizzesFilter{
		CategorySlug: q.Get("category"),
		Tag:          q.Get("tag"),
		Search:       q.Get("search"),
		OwnerID:      ownerPtr,
		MineOnly:     mineOnly,
		Visibility:   q.Get("visibility"),
		Status:       q.Get("status"),
		Limit:        limit,
		Offset:       offset,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// GetQuiz handles GET /quizzes/{id}, switching between sanitized public view and owner-only editor view.
func (h *Handler) GetQuiz(w http.ResponseWriter, r *http.Request) {
	quizID, ok := parseUUIDParam(w, r, "id", "quiz")
	if !ok {
		return
	}

	var viewer *contracts.Principal
	if p, has := contracts.PrincipalFromContext(r.Context()); has {
		viewer = &p
	}

	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("view")), "editor") {
		if viewer == nil {
			httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
			return
		}
		detail, err := h.svc.GetQuizForEditor(r.Context(), *viewer, quizID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"quiz": detail})
		return
	}

	detail, err := h.svc.GetQuizPublic(r.Context(), viewer, quizID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"quiz": detail})
}

// CreateQuiz handles POST /quizzes.
func (h *Handler) CreateQuiz(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var input CreateQuizInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	created, err := h.svc.CreateQuiz(r.Context(), actor, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"quiz": created})
}

// UpdateQuiz handles PATCH /quizzes/{id}.
func (h *Handler) UpdateQuiz(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	quizID, ok := parseUUIDParam(w, r, "id", "quiz")
	if !ok {
		return
	}
	var input UpdateQuizInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	updated, err := h.svc.UpdateQuiz(r.Context(), actor, quizID, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"quiz": updated})
}

// DeleteQuiz handles DELETE /quizzes/{id}.
func (h *Handler) DeleteQuiz(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	quizID, ok := parseUUIDParam(w, r, "id", "quiz")
	if !ok {
		return
	}
	if err := h.svc.DeleteQuiz(r.Context(), actor, quizID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PublishQuiz handles POST /quizzes/{id}/publish.
func (h *Handler) PublishQuiz(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	quizID, ok := parseUUIDParam(w, r, "id", "quiz")
	if !ok {
		return
	}
	published, err := h.svc.PublishQuiz(r.Context(), actor, quizID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"quiz": published})
}

// DuplicateQuiz handles POST /quizzes/{id}/duplicate.
func (h *Handler) DuplicateQuiz(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	quizID, ok := parseUUIDParam(w, r, "id", "quiz")
	if !ok {
		return
	}
	cloned, err := h.svc.DuplicateQuiz(r.Context(), actor, quizID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"quiz": cloned})
}

// ImportQuiz handles POST /quizzes/import for bounded atomic JSON quiz imports.
func (h *Handler) ImportQuiz(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if r.Body == nil {
		httpx.WriteError(w, apperr.Validation(map[string]any{"reason": "empty_body"}))
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxImportBodyBytes+1))
	if err != nil {
		httpx.WriteError(w, apperr.Wrap(err, apperr.ErrValidation, http.StatusBadRequest, map[string]any{"reason": "read_failed"}))
		return
	}
	if int64(len(raw)) > maxImportBodyBytes {
		httpx.WriteError(w, apperr.Validation(map[string]any{"reason": "payload_too_large"}))
		return
	}
	imported, err := h.svc.ImportJSON(r.Context(), actor, raw)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"quiz": imported})
}

// ExportQuiz handles GET /quizzes/{id}/export for quiz owners and admins.
func (h *Handler) ExportQuiz(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	quizID, ok := parseUUIDParam(w, r, "id", "quiz")
	if !ok {
		return
	}
	payload, err := h.svc.ExportJSON(r.Context(), actor, quizID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if strings.TrimSpace(r.URL.Query().Get("download")) == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.json"`, slugify(payload.Title)))
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}

// EvaluatePreview handles POST /quizzes/{id}/preview-evaluate.
func (h *Handler) EvaluatePreview(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	quizID, ok := parseUUIDParam(w, r, "id", "quiz")
	if !ok {
		return
	}
	var input PreviewEvaluationInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.svc.EvaluatePreview(r.Context(), actor, quizID, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// CreateTopic handles POST /quizzes/{id}/topics.
func (h *Handler) CreateTopic(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	quizID, ok := parseUUIDParam(w, r, "id", "quiz")
	if !ok {
		return
	}
	var input TopicInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	topic, err := h.svc.CreateTopic(r.Context(), actor, quizID, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"topic": topic})
}

// UpdateTopic handles PATCH /quizzes/{id}/topics/{topicId}.
func (h *Handler) UpdateTopic(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	quizID, ok := parseUUIDParam(w, r, "id", "quiz")
	if !ok {
		return
	}
	topicID, ok := parseUUIDParam(w, r, "topicId", "quiz_topic")
	if !ok {
		return
	}
	var input TopicInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	topic, err := h.svc.UpdateTopic(r.Context(), actor, quizID, topicID, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"topic": topic})
}

// DeleteTopic handles DELETE /quizzes/{id}/topics/{topicId}.
func (h *Handler) DeleteTopic(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	quizID, ok := parseUUIDParam(w, r, "id", "quiz")
	if !ok {
		return
	}
	topicID, ok := parseUUIDParam(w, r, "topicId", "quiz_topic")
	if !ok {
		return
	}
	if err := h.svc.DeleteTopic(r.Context(), actor, quizID, topicID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// CreateQuestion handles POST /quizzes/{id}/questions.
func (h *Handler) CreateQuestion(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	quizID, ok := parseUUIDParam(w, r, "id", "quiz")
	if !ok {
		return
	}
	var input QuestionInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	created, err := h.svc.CreateQuestion(r.Context(), actor, quizID, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"question": created})
}

// UpdateQuestion handles PATCH /questions/{id}.
func (h *Handler) UpdateQuestion(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	questionID, ok := parseUUIDParam(w, r, "id", "question")
	if !ok {
		return
	}
	var input QuestionInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	updated, err := h.svc.UpdateQuestionByID(r.Context(), actor, questionID, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"question": updated})
}

// DeleteQuestion handles DELETE /questions/{id}.
func (h *Handler) DeleteQuestion(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	questionID, ok := parseUUIDParam(w, r, "id", "question")
	if !ok {
		return
	}
	if err := h.svc.DeleteQuestionByID(r.Context(), actor, questionID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type reorderQuestionsRequest struct {
	QuestionIDs []uuid.UUID `json:"questionIds"`
}

// ReorderQuestions handles PUT /quizzes/{id}/questions/reorder.
func (h *Handler) ReorderQuestions(w http.ResponseWriter, r *http.Request) {
	actor, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	quizID, ok := parseUUIDParam(w, r, "id", "quiz")
	if !ok {
		return
	}
	var body reorderQuestionsRequest
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	reordered, err := h.svc.ReorderQuestions(r.Context(), actor, quizID, body.QuestionIDs)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"questions": reordered})
}

func requirePrincipal(w http.ResponseWriter, r *http.Request) (contracts.Principal, bool) {
	actor, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return contracts.Principal{}, false
	}
	return actor, true
}

func parseUUIDParam(w http.ResponseWriter, r *http.Request, param, resource string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, param))
	if err != nil {
		httpx.WriteError(w, apperr.NotFound(map[string]any{"resource": resource}))
		return uuid.Nil, false
	}
	return id, true
}
