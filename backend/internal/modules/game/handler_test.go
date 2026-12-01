package game_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/game"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

type stubAuthMW struct {
	caller *contracts.Principal
}

func (a *stubAuthMW) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.caller == nil {
			httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
			return
		}
		next.ServeHTTP(w, r.WithContext(contracts.ContextWithPrincipal(r.Context(), *a.caller)))
	})
}

func (a *stubAuthMW) OptionalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.caller != nil {
			r = r.WithContext(contracts.ContextWithPrincipal(r.Context(), *a.caller))
		}
		next.ServeHTTP(w, r)
	})
}

func (a *stubAuthMW) RequireRole(...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

func (a *stubAuthMW) RequireCapability(capKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := contracts.PrincipalFromContext(r.Context())
			if !ok || (!p.Capabilities[capKey] && p.Role != contracts.RoleAdmin) {
				httpx.WriteError(w, apperr.Forbidden(apperr.ErrForbidden, nil))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type handlerTestPolicy struct {
	allowAnon bool
}

func (p *handlerTestPolicy) Capabilities(context.Context) (contracts.AccessPolicy, error) {
	return contracts.AccessPolicy{AllowAnonymousSolo: p.allowAnon}, nil
}

type handlerTestRepo struct {
	mu       sync.Mutex
	quizzes  map[uuid.UUID]game.QuizSource
	sessions map[uuid.UUID]game.HotSessionState
	results  map[uuid.UUID]game.PersistedResult
}

func newHandlerTestRepo(quizID uuid.UUID) *handlerTestRepo {
	ownerID := uuid.New()
	return &handlerTestRepo{
		quizzes: map[uuid.UUID]game.QuizSource{
			quizID: {
				ID:         quizID,
				OwnerID:    &ownerID,
				Title:      "Handler Quiz",
				Visibility: "public",
				Status:     "published",
				Questions: []game.QuizQuestionSource{
					{
						ID:           uuid.New(),
						TopicTitle:   "Intro",
						Type:         contracts.QuestionTypeTrueFalse,
						Content:      json.RawMessage(`{"text":"2+2=4?"}`),
						AnswerSchema: json.RawMessage(`{"correctValue":true}`),
						Settings:     contracts.QuestionSettings{BasePoints: 100, TimeLimit: 20},
						Explanation:  "Basic math.",
						OrderIndex:   0,
					},
				},
			},
		},
		sessions: make(map[uuid.UUID]game.HotSessionState),
		results:  make(map[uuid.UUID]game.PersistedResult),
	}
}

func (r *handlerTestRepo) LoadQuizSource(_ context.Context, quizID uuid.UUID, _ *uuid.UUID) (game.QuizSource, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	q, ok := r.quizzes[quizID]
	if !ok {
		return game.QuizSource{}, apperr.NotFound(nil)
	}
	return q, nil
}

func (r *handlerTestRepo) CreateSession(_ context.Context, state game.HotSessionState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions[state.ID] = state
	return nil
}

func (r *handlerTestRepo) GetSession(_ context.Context, sessionID uuid.UUID) (game.HotSessionState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.sessions[sessionID]
	if !ok {
		return game.HotSessionState{}, apperr.NotFound(nil)
	}
	return st, nil
}

func (r *handlerTestRepo) MutateSession(
	ctx context.Context,
	sessionID uuid.UUID,
	fn func(ctx context.Context, state *game.HotSessionState) (game.MutationChanges, error),
) (game.HotSessionState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.sessions[sessionID]
	if !ok {
		return game.HotSessionState{}, apperr.NotFound(nil)
	}
	copySt := st
	copySt.Questions = slices.Clone(st.Questions)
	copySt.Answers = slices.Clone(st.Answers)
	if st.FreeSheetDrafts != nil {
		copySt.FreeSheetDrafts = make(map[string]json.RawMessage, len(st.FreeSheetDrafts))
		for k, v := range st.FreeSheetDrafts {
			copySt.FreeSheetDrafts[k] = slices.Clone(v)
		}
	}
	ch, err := fn(ctx, &copySt)
	if err != nil {
		return game.HotSessionState{}, err
	}
	if ch.StateChanged {
		copySt.Version++
		r.sessions[sessionID] = copySt
	}
	if ch.ResultSummary != nil {
		r.results[sessionID] = game.PersistedResult{Summary: *ch.ResultSummary, TopicBreakdown: ch.TopicBreakdown}
	}
	return copySt, nil
}

func (r *handlerTestRepo) GetResult(_ context.Context, sessionID uuid.UUID) (game.PersistedResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	res, ok := r.results[sessionID]
	if !ok {
		return game.PersistedResult{}, apperr.NotFound(nil)
	}
	return res, nil
}

func (r *handlerTestRepo) ListHistory(context.Context, uuid.UUID, game.GameHistoryFilter) (game.GameHistoryResult, error) {
	return game.GameHistoryResult{}, nil
}

func (r *handlerTestRepo) SetQuestionFlag(context.Context, uuid.UUID, uuid.UUID, bool, time.Time) (bool, error) {
	return true, nil
}

func (r *handlerTestRepo) LoadQuestionPlayableInfo(_ context.Context, _ uuid.UUID) (game.QuizSource, error) {
	return game.QuizSource{Visibility: "public", Status: "published"}, nil
}

func (r *handlerTestRepo) GetUserQuestionFlags(context.Context, uuid.UUID) (map[uuid.UUID]bool, error) {
	return map[uuid.UUID]bool{}, nil
}

func (r *handlerTestRepo) GetQuizProgressSummary(_ context.Context, _, quizID uuid.UUID) (game.QuizProgressSummary, error) {
	return game.QuizProgressSummary{QuizID: quizID}, nil
}

func TestHandlerRoutesAuthAndTokens(t *testing.T) {
	quizID := uuid.New()
	repo := newHandlerTestRepo(quizID)
	svc := game.NewService(
		repo,
		game.NewRedisHotStateCache(nil),
		game.NewDefaultModeRegistry(),
		game.NewDefaultScoringPipeline(),
		question.NewDefaultRegistry(),
		&handlerTestPolicy{allowAnon: true},
		clock.NewFixed(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)),
	)
	authMW := &stubAuthMW{}
	h := game.NewHandler(svc, false)
	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		h.RegisterRoutes(api, authMW)
	})

	// 1. GET /game-modes returns 3 modes cleanly
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/game-modes", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /game-modes status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 2. Bad UUID returns 400 ERR_VALIDATION
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/not-a-uuid", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad uuid expected 400, got %d", rec.Code)
	}

	// 3. Unauthenticated GET /sessions/history -> 401
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/history", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anon history expected 401, got %d", rec.Code)
	}

	// 4. Guest JWT GET /sessions/history -> 403 ERR_FORBIDDEN
	authMW.caller = &contracts.Principal{UserID: uuid.New(), Role: contracts.RoleGuest, IsGuest: true}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/history", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guest history expected 403, got %d", rec.Code)
	}

	// 5. Anonymous POST /sessions sets HttpOnly cobham_solo_token cookie scoped to /api/v1/sessions
	authMW.caller = nil
	body := bytes.NewBufferString(`{"quizId":"` + quizID.String() + `","mode":"classic"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sessions", body)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("anon CreateSession status=%d body=%s", rec.Code, rec.Body.String())
	}
	var createResp game.CreateSessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("decode createResp: %v", err)
	}
	var soloCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "cobham_solo_token" {
			soloCookie = c
			break
		}
	}
	if soloCookie == nil || !soloCookie.HttpOnly || soloCookie.Path != "/api/v1/sessions" || soloCookie.Value == "" {
		t.Fatalf("expected HttpOnly cookie cobham_solo_token scoped to /api/v1/sessions, got %+v", soloCookie)
	}

	// 6. GET /sessions/{id} succeeds via cookie OR X-Session-Player-Token header and rejects missing credentials
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/"+createResp.Session.ID.String(), nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing token expected 403, got %d", rec.Code)
	}

	reqCookie := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/"+createResp.Session.ID.String(), nil)
	reqCookie.AddCookie(soloCookie)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, reqCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("cookie GET session expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	reqHdr := httptest.NewRequest(http.MethodPost, "/api/v1/sessions/"+createResp.Session.ID.String()+"/finish", bytes.NewBufferString(`{}`))
	reqHdr.Header.Set("Content-Type", "application/json")
	reqHdr.Header.Set("X-Session-Player-Token", createResp.PlayerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, reqHdr)
	if rec.Code != http.StatusOK {
		t.Fatalf("header POST finish expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 7. PUT /sessions/{id}/drafts for free_sheet mode via X-Session-Player-Token
	fsReq := httptest.NewRequest(http.MethodPost, "/api/v1/sessions", bytes.NewBufferString(`{"quizId":"`+quizID.String()+`","mode":"time_attack","rules":{"navigationMode":"free_sheet","allowAnswerChange":true,"revealTiming":"on_game_end"}}`))
	fsReq.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, fsReq)
	if rec.Code != http.StatusCreated {
		t.Fatalf("free_sheet CreateSession status=%d body=%s", rec.Code, rec.Body.String())
	}
	var fsResp game.CreateSessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &fsResp); err != nil {
		t.Fatalf("decode fsResp: %v", err)
	}
	draftReq := httptest.NewRequest(http.MethodPut, "/api/v1/sessions/"+fsResp.Session.ID.String()+"/drafts", bytes.NewBufferString(`{"sessionQuestionId":"`+fsResp.Session.Questions[0].ID.String()+`","submission":{"value":true}}`))
	draftReq.Header.Set("Content-Type", "application/json")
	draftReq.Header.Set("X-Session-Player-Token", fsResp.PlayerToken)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, draftReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /drafts expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
}

