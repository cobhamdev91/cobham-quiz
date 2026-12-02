// Package httpx provides shared JSON request decoding and structured error response helpers.
package httpx

import (
	"encoding/json"
	stderrors "errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

type errorEnvelope struct {
	Error *apperr.AppError `json:"error"`
}

// WriteJSON serializes data as JSON with the given HTTP status code.
func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if data == nil || status == http.StatusNoContent {
		return
	}
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Warn("httpx write json failed", "status", status, "err", err)
	}
}

// WriteNoContent sends an empty 204 No Content response.
func WriteNoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

// WriteError maps an error to a structured JSON error payload with its HTTP status code.
func WriteError(w http.ResponseWriter, err error) {
	appErr := apperr.FromError(err)
	if appErr == nil {
		appErr = apperr.New(apperr.ErrInternal, http.StatusInternalServerError, nil)
	}
	WriteJSON(w, appErr.HTTPStatus, errorEnvelope{Error: appErr})
}

// DecodeJSON decodes a bounded non-empty JSON request body into dst, returning a structured validation error on failure.
func DecodeJSON(r *http.Request, dst any) error {
	return DecodeJSONBody(r, dst, false)
}

// DecodeJSONOptional decodes a bounded optional JSON request body into dst, treating an empty body as a no-op.
func DecodeJSONOptional(r *http.Request, dst any) error {
	return DecodeJSONBody(r, dst, true)
}

// DecodeJSONBody decodes a bounded JSON request body (including chunked bodies without Content-Length) into dst.
// When allowEmpty is true, nil or empty EOF bodies return nil without mutating dst.
func DecodeJSONBody(r *http.Request, dst any, allowEmpty bool) error {
	if r.Body == nil {
		if allowEmpty {
			return nil
		}
		return apperr.Validation(map[string]any{"reason": "empty_body"})
	}
	limited := io.LimitReader(r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(limited)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if stderrors.Is(err, io.EOF) {
			if allowEmpty {
				return nil
			}
			return apperr.Validation(map[string]any{"reason": "empty_body"})
		}
		return apperr.Wrap(err, apperr.ErrValidation, http.StatusBadRequest, map[string]any{"reason": "invalid_json"})
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return apperr.Validation(map[string]any{"reason": "trailing_data"})
	}
	return nil
}

// ParseUUIDParam extracts and validates a UUID route parameter named key from r.
// An optional field label overrides key inside the returned validation error payload.
func ParseUUIDParam(r *http.Request, key string, field ...string) (uuid.UUID, error) {
	fieldName := key
	if len(field) > 0 && strings.TrimSpace(field[0]) != "" {
		fieldName = strings.TrimSpace(field[0])
	}
	raw := strings.TrimSpace(chi.URLParam(r, key))
	parsed, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, apperr.Validation(map[string]any{"field": fieldName, "reason": "invalid_uuid"})
	}
	return parsed, nil
}

// ParsePaginationQuery parses optional positive integer "limit" and non-negative integer "offset" query parameters.
// Invalid integer syntax or out-of-range values return a 400 ERR_VALIDATION error.
func ParsePaginationQuery(r *http.Request, defaultLimit, maxLimit int) (int, int, error) {
	if defaultLimit <= 0 {
		defaultLimit = 20
	}
	limit := defaultLimit
	offset := 0
	q := r.URL.Query()

	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			return 0, 0, apperr.Validation(map[string]any{"field": "limit", "reason": "invalid_integer"})
		}
		if maxLimit > 0 && parsed > maxLimit {
			parsed = maxLimit
		}
		limit = parsed
	}
	if rawOffset := strings.TrimSpace(q.Get("offset")); rawOffset != "" {
		parsed, err := strconv.Atoi(rawOffset)
		if err != nil || parsed < 0 {
			return 0, 0, apperr.Validation(map[string]any{"field": "offset", "reason": "invalid_integer"})
		}
		offset = parsed
	}
	return limit, offset, nil
}
