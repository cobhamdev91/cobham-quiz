package errors_test

import (
	stderrors "errors"
	"net/http"
	"testing"

	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

func TestAppError_ConstructorsAndWrapping(t *testing.T) {
	root := stderrors.New("pg: connection refused")
	wrapped := apperr.Wrap(root, apperr.ErrConflict, http.StatusConflict, map[string]any{"field": "slug"})

	if !apperr.Is(wrapped, root) {
		t.Fatalf("expected wrapped error chain to match root cause")
	}
	var extracted *apperr.AppError
	if !apperr.As(wrapped, &extracted) || extracted.Code != apperr.ErrConflict || extracted.HTTPStatus != http.StatusConflict {
		t.Fatalf("expected AppError extraction, got %+v", extracted)
	}

	fallback := apperr.FromError(root)
	if fallback.Code != apperr.ErrInternal || fallback.HTTPStatus != http.StatusInternalServerError {
		t.Fatalf("expected unmapped error to map to 500 ERR_INTERNAL, got %+v", fallback)
	}

	if err := apperr.Validation(map[string]any{"field": "limit"}); err.HTTPStatus != http.StatusBadRequest || err.Code != apperr.ErrValidation {
		t.Fatalf("unexpected Validation result: %+v", err)
	}
	if err := apperr.Unauthorized(""); err.Code != apperr.ErrUnauthorized || err.HTTPStatus != http.StatusUnauthorized {
		t.Fatalf("unexpected Unauthorized default code: %+v", err)
	}
	if err := apperr.Forbidden("", nil); err.Code != apperr.ErrForbidden || err.HTTPStatus != http.StatusForbidden {
		t.Fatalf("unexpected Forbidden default code: %+v", err)
	}
	if err := apperr.NotFound(nil); err.Code != apperr.ErrNotFound || err.HTTPStatus != http.StatusNotFound {
		t.Fatalf("unexpected NotFound result: %+v", err)
	}
}
