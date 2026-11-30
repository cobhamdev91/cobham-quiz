// Package httpx provides shared JSON request decoding and structured error response helpers.
package httpx

import (
	"encoding/json"
	"io"
	"net/http"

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
	_ = json.NewEncoder(w).Encode(data)
}

// WriteError maps an error to a structured JSON error payload with its HTTP status code.
func WriteError(w http.ResponseWriter, err error) {
	appErr := apperr.FromError(err)
	if appErr == nil {
		appErr = apperr.New(apperr.ErrInternal, http.StatusInternalServerError, nil)
	}
	WriteJSON(w, appErr.HTTPStatus, errorEnvelope{Error: appErr})
}

// DecodeJSON decodes a bounded JSON request body into dst, returning a structured validation error on failure.
func DecodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return apperr.Validation(map[string]any{"reason": "empty_body"})
	}
	limited := io.LimitReader(r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(limited)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return apperr.Wrap(err, apperr.ErrValidation, http.StatusBadRequest, map[string]any{"reason": "invalid_json"})
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return apperr.Validation(map[string]any{"reason": "trailing_data"})
	}
	return nil
}
