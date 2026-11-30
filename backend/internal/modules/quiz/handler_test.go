package quiz_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/quiz"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/seed"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/testdb"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

type quizStubAuth struct {
	current *contracts.Principal
}

func (a *quizStubAuth) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.current == nil {
			httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
			return
		}
		next.ServeHTTP(w, r.WithContext(contracts.ContextWithPrincipal(r.Context(), *a.current)))
	})
}

func (a *quizStubAuth) OptionalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.current != nil {
			r = r.WithContext(contracts.ContextWithPrincipal(r.Context(), *a.current))
		}
		next.ServeHTTP(w, r)
	})
}

func (a *quizStubAuth) RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

func (a *quizStubAuth) RequireCapability(capKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := contracts.PrincipalFromContext(r.Context())
			if !ok || (!p.Capabilities[capKey] && p.Role != contracts.RoleAdmin) {
				httpx.WriteError(w, apperr.Forbidden("", nil))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func TestImportQuiz_AtomicRollbackOnInvalidQuestion(t *testing.T) {
	pool, _ := testdb.Setup(t, true)
	q := sqlcgen.New(pool)
	if _, err := seed.Run(context.Background(), q); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}

	svc := quiz.NewService(pool, q, question.NewDefaultRegistry(), clock.RealClock{})
	handler := quiz.NewHandler(svc)
	creator := mustCreateTestUser(t, q, contracts.RoleCreator)
	authMW := &quizStubAuth{current: &creator}

	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		handler.RegisterRoutes(api, authMW)
	})

	var beforeCount int64
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM quizzes`).Scan(&beforeCount); err != nil {
		t.Fatalf("count quizzes before: %v", err)
	}

	invalidBundle := `{
		"schemaVersion": 1,
		"title": "Bộ đề lỗi nguyên tử",
		"categorySlug": "study",
		"topics": [{"title": "Phần 1"}],
		"questions": [
			{
				"topicIndex": 0,
				"type": "single_choice",
				"content": {"text": "Hợp lệ 1?", "options": [{"id": "a", "text": "A"}, {"id": "b", "text": "B"}]},
				"answerSchema": {"correctOptionId": "a"}
			},
			{
				"topicIndex": 0,
				"type": "fill_blank",
				"content": {"template": "Thủ đô là {{blank_1}}."},
				"answerSchema": {"blanks": {"blank_1": {"acceptedAnswers": ["Hà Nội"]}}}
			},
			{
				"topicIndex": 0,
				"type": "matching",
				"content": {
					"text": "Hỏng cột phải",
					"leftItems": [{"id": "l1", "text": "A"}, {"id": "l2", "text": "B"}],
					"rightItems": [{"id": "r1", "text": "Only one"}]
				},
				"answerSchema": {"pairs": {"l1": "r1"}}
			}
		]
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/v1/quizzes/import", bytes.NewBufferString(invalidBundle))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d: %s", rec.Code, rec.Body.String())
	}
	var errResp struct {
		Error apperr.AppError `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("decode error payload: %v", err)
	}
	if errResp.Error.Code != apperr.ErrQuestionInvalid {
		t.Fatalf("expected %s, got %s", apperr.ErrQuestionInvalid, errResp.Error.Code)
	}

	var afterCount int64
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM quizzes`).Scan(&afterCount); err != nil {
		t.Fatalf("count quizzes after: %v", err)
	}
	if afterCount != beforeCount {
		t.Fatalf("atomic rollback failed: quizzes count went from %d to %d", beforeCount, afterCount)
	}
}

func TestImportAndExport_RoundtripAndOwnerOnly(t *testing.T) {
	pool, _ := testdb.Setup(t, true)
	q := sqlcgen.New(pool)
	if _, err := seed.Run(context.Background(), q); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}

	svc := quiz.NewService(pool, q, question.NewDefaultRegistry(), clock.RealClock{})
	handler := quiz.NewHandler(svc)
	owner := mustCreateTestUser(t, q, contracts.RoleCreator)
	other := mustCreateTestUser(t, q, contracts.RoleCreator)
	authMW := &quizStubAuth{current: &owner}

	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		handler.RegisterRoutes(api, authMW)
	})

	// 1. Cobham portable bundle import -> export -> owner-only checks.
	portable := `{
		"schemaVersion": 1,
		"title": "Đề hỗn hợp nhiều dạng",
		"description": "Import test",
		"categorySlug": "study",
		"tags": ["ôn-tập"],
		"visibility": "public",
		"topics": [{"title": "Chương 1"}],
		"questions": [
			{
				"topicIndex": 0,
				"type": "single_choice",
				"content": {"text": "Câu 1", "options": [{"id": "a", "text": "Đúng"}, {"id": "b", "text": "Sai"}]},
				"answer": {"correctOptionId": "a"},
				"explanation": "Giải thích câu 1"
			},
			{
				"topicIndex": 0,
				"type": "short_answer",
				"content": {"text": "Ngôn ngữ backend?"},
				"answerSchema": {"acceptedAnswers": ["Go", "Golang"], "caseSensitive": false, "trimWhitespace": true, "matchMode": "exact"}
			}
		]
	}`
	impReq := httptest.NewRequest(http.MethodPost, "/api/v1/quizzes/import", bytes.NewBufferString(portable))
	impReq.Header.Set("Content-Type", "application/json")
	impRec := httptest.NewRecorder()
	r.ServeHTTP(impRec, impReq)
	if impRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", impRec.Code, impRec.Body.String())
	}

	var impResp struct {
		Quiz quiz.EditorQuizDetail `json:"quiz"`
	}
	if err := json.Unmarshal(impRec.Body.Bytes(), &impResp); err != nil {
		t.Fatalf("decode import resp: %v", err)
	}
	quizID := impResp.Quiz.ID.String()

	// Switch actor to another creator -> 403 on ?view=editor and /export.
	authMW.current = &other
	for _, path := range []string{
		"/api/v1/quizzes/" + quizID + "?view=editor",
		"/api/v1/quizzes/" + quizID + "/export",
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for non-owner on %s, got %d", path, rec.Code)
		}
	}

	// Switch back to owner -> export returns full JSON including answerSchema & explanations.
	authMW.current = &owner
	expRec := httptest.NewRecorder()
	r.ServeHTTP(expRec, httptest.NewRequest(http.MethodGet, "/api/v1/quizzes/"+quizID+"/export", nil))
	if expRec.Code != http.StatusOK {
		t.Fatalf("expected 200 exporting owned quiz, got %d: %s", expRec.Code, expRec.Body.String())
	}
	var exported quiz.PortableQuizPayload
	if err := json.Unmarshal(expRec.Body.Bytes(), &exported); err != nil {
		t.Fatalf("decode exported json: %v", err)
	}
	if len(exported.Questions) != 2 || len(exported.Questions[0].AnswerSchema) == 0 || exported.Questions[0].Explanation == "" {
		t.Fatalf("exported quiz missing full answerSchema/explanation: %+v", exported)
	}

	// 2. Legacy src/data/questions.json compatibility import.
	legacyJSON := `{
		"courseTitle": "Hệ điều hành",
		"courseCode": "CS301",
		"questions": [
			{
				"question": "Tiến trình khác luồng ở điểm nào?",
				"options": ["Không gian địa chỉ riêng", "Cùng stack", "Không có PCB", "Chỉ chạy 1 core"],
				"correctIndex": 0
			}
		]
	}`
	legReq := httptest.NewRequest(http.MethodPost, "/api/v1/quizzes/import", bytes.NewBufferString(legacyJSON))
	legReq.Header.Set("Content-Type", "application/json")
	legRec := httptest.NewRecorder()
	r.ServeHTTP(legRec, legReq)
	if legRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 importing legacy format, got %d: %s", legRec.Code, legRec.Body.String())
	}
}
