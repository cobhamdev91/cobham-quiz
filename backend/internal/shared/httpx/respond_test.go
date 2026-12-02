package httpx_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

func TestDecodeJSON_ChunkedBodyAndEOF(t *testing.T) {
	t.Run("chunked request body with ContentLength -1 decodes cleanly", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(`{"name":"alpha"}`))
		req.ContentLength = -1

		var dst struct {
			Name string `json:"name"`
		}
		if err := httpx.DecodeJSONBody(req, &dst, false); err != nil {
			t.Fatalf("expected chunked body to decode cleanly, got %v", err)
		}
		if dst.Name != "alpha" {
			t.Fatalf("expected name=alpha, got %q", dst.Name)
		}
	})

	t.Run("chunked empty body fails when allowEmpty is false and succeeds when true", func(t *testing.T) {
		reqStrict := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(""))
		reqStrict.ContentLength = -1
		var dst map[string]any
		err := httpx.DecodeJSONBody(reqStrict, &dst, false)
		appErr := apperr.FromError(err)
		if appErr == nil || appErr.Code != apperr.ErrValidation || appErr.HTTPStatus != http.StatusBadRequest {
			t.Fatalf("expected 400 ERR_VALIDATION on disallowed empty body, got %+v", err)
		}

		reqOptional := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader("   "))
		reqOptional.ContentLength = -1
		if err := httpx.DecodeJSONBody(reqOptional, &dst, true); err != nil {
			t.Fatalf("expected optional empty chunked body to pass, got %v", err)
		}
	})

	t.Run("trailing JSON tokens return 400 validation error", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(`{"name":"a"}{"name":"b"}`))
		var dst map[string]any
		err := httpx.DecodeJSON(req, &dst)
		appErr := apperr.FromError(err)
		if appErr == nil || appErr.Code != apperr.ErrValidation {
			t.Fatalf("expected validation error for trailing tokens, got %+v", err)
		}
	})
}

func TestParsePaginationQuery_InvalidInts(t *testing.T) {
	t.Run("rejects malformed or out-of-range limit and offset", func(t *testing.T) {
		badURLs := []string{
			"/quizzes?limit=abc",
			"/quizzes?limit=0",
			"/quizzes?limit=-5",
			"/quizzes?offset=xyz",
			"/quizzes?offset=-1",
		}
		for _, rawURL := range badURLs {
			req := httptest.NewRequest(http.MethodGet, rawURL, nil)
			_, _, err := httpx.ParsePaginationQuery(req, 20, 100)
			appErr := apperr.FromError(err)
			if appErr == nil || appErr.HTTPStatus != http.StatusBadRequest || appErr.Code != apperr.ErrValidation {
				t.Fatalf("expected 400 ERR_VALIDATION for %q, got %+v", rawURL, err)
			}
		}
	})

	t.Run("uses default limit and clamps to maxLimit", func(t *testing.T) {
		reqDefault := httptest.NewRequest(http.MethodGet, "/quizzes", nil)
		limit, offset, err := httpx.ParsePaginationQuery(reqDefault, 20, 50)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if limit != 20 || offset != 0 {
			t.Fatalf("expected limit=20 offset=0, got %d %d", limit, offset)
		}

		reqMax := httptest.NewRequest(http.MethodGet, "/quizzes?limit=250&offset=15", nil)
		limit, offset, err = httpx.ParsePaginationQuery(reqMax, 20, 50)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if limit != 50 || offset != 15 {
			t.Fatalf("expected clamped limit=50 offset=15, got %d %d", limit, offset)
		}
	})
}

func TestParseUUIDParam_Invalid(t *testing.T) {
	withParam := func(key, val string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/items/"+val, nil)
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add(key, val)
		return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	}

	if _, err := httpx.ParseUUIDParam(withParam("id", "not-a-uuid"), "id", "session"); err == nil {
		t.Fatalf("expected invalid uuid error")
	} else if appErr := apperr.FromError(err); appErr.Code != apperr.ErrValidation || appErr.HTTPStatus != http.StatusBadRequest {
		t.Fatalf("expected 400 ERR_VALIDATION, got %+v", appErr)
	}

	wantID := uuid.New()
	gotID, err := httpx.ParseUUIDParam(withParam("id", wantID.String()), "id", "session")
	if err != nil || gotID != wantID {
		t.Fatalf("expected %s, got %s err=%v", wantID, gotID, err)
	}
}

func TestWriteNoContent_AndWriteError(t *testing.T) {
	rec := httptest.NewRecorder()
	httpx.WriteNoContent(rec)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("expected empty 204 response, got status=%d body=%q", rec.Code, rec.Body.String())
	}

	errRec := httptest.NewRecorder()
	httpx.WriteError(errRec, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "room"}))
	if errRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", errRec.Code)
	}
	var payload map[string]map[string]any
	if err := json.Unmarshal(errRec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode error envelope: %v", err)
	}
	if payload["error"]["code"] != apperr.ErrForbidden {
		t.Fatalf("expected ERR_FORBIDDEN envelope, got %+v", payload)
	}
}
