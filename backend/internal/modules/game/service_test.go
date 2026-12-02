package game

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

type stubPolicyProvider struct {
	policy contracts.AccessPolicy
}

func (s *stubPolicyProvider) Capabilities(context.Context) (contracts.AccessPolicy, error) {
	return s.policy, nil
}

type memHotCache struct {
	mu        sync.Mutex
	entries   map[uuid.UUID]HotSessionState
	userFlags map[uuid.UUID]map[uuid.UUID]bool
	gets      int
	hits      int
	sets      int
}

func newMemHotCache() *memHotCache {
	return &memHotCache{
		entries:   make(map[uuid.UUID]HotSessionState),
		userFlags: make(map[uuid.UUID]map[uuid.UUID]bool),
	}
}

func (m *memHotCache) Get(_ context.Context, id uuid.UUID) (HotSessionState, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gets++
	st, ok := m.entries[id]
	if ok {
		m.hits++
	}
	return cloneHotState(st), ok, nil
}

func (m *memHotCache) Set(_ context.Context, state HotSessionState) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sets++
	m.entries[state.ID] = cloneHotState(state)
	return nil
}

func (m *memHotCache) Delete(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.entries, id)
	return nil
}

func (m *memHotCache) GetUserFlags(_ context.Context, userID uuid.UUID) (map[uuid.UUID]bool, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fm, ok := m.userFlags[userID]
	if !ok {
		return nil, false, nil
	}
	out := make(map[uuid.UUID]bool, len(fm))
	for k, v := range fm {
		out[k] = v
	}
	return out, true, nil
}

func (m *memHotCache) SetUserFlags(_ context.Context, userID uuid.UUID, flags map[uuid.UUID]bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[uuid.UUID]bool, len(flags))
	for k, v := range flags {
		out[k] = v
	}
	m.userFlags[userID] = out
	return nil
}

func (m *memHotCache) SetUserFlag(_ context.Context, userID, questionID uuid.UUID, flagged bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.userFlags[userID] == nil {
		m.userFlags[userID] = make(map[uuid.UUID]bool)
	}
	m.userFlags[userID][questionID] = flagged
	return nil
}

type memGameRepo struct {
	mu              sync.Mutex
	quizzes         map[uuid.UUID]QuizSource
	sessions        map[uuid.UUID]HotSessionState
	results         map[uuid.UUID]PersistedResult
	progress        map[uuid.UUID]map[uuid.UUID]QuestionProgressEntry // userID -> questionID -> entry
	getSessionCalls int
}

func newMemGameRepo() *memGameRepo {
	return &memGameRepo{
		quizzes:  make(map[uuid.UUID]QuizSource),
		sessions: make(map[uuid.UUID]HotSessionState),
		results:  make(map[uuid.UUID]PersistedResult),
		progress: make(map[uuid.UUID]map[uuid.UUID]QuestionProgressEntry),
	}
}

func (r *memGameRepo) LoadQuizSource(_ context.Context, quizID uuid.UUID, userID *uuid.UUID) (QuizSource, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	q, ok := r.quizzes[quizID]
	if !ok {
		return QuizSource{}, apperr.NotFound(map[string]any{"resource": "quiz"})
	}
	out := q
	out.Questions = slices.Clone(q.Questions)
	out.Progress = make(map[uuid.UUID]QuestionProgressEntry)
	if userID != nil {
		if pm, has := r.progress[*userID]; has {
			for k, v := range pm {
				out.Progress[k] = v
			}
		}
	}
	return out, nil
}

func (r *memGameRepo) CreateSession(_ context.Context, state HotSessionState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions[state.ID] = cloneHotState(state)
	return nil
}

func (r *memGameRepo) GetSession(_ context.Context, sessionID uuid.UUID) (HotSessionState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.getSessionCalls++
	st, ok := r.sessions[sessionID]
	if !ok {
		return HotSessionState{}, apperr.NotFound(map[string]any{"resource": "session"})
	}
	return cloneHotState(st), nil
}

func (r *memGameRepo) MutateSession(
	ctx context.Context,
	sessionID uuid.UUID,
	fn func(ctx context.Context, state *HotSessionState) (MutationChanges, error),
) (HotSessionState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.sessions[sessionID]
	if !ok {
		return HotSessionState{}, apperr.NotFound(map[string]any{"resource": "session"})
	}
	working := cloneHotState(st)
	changes, err := fn(ctx, &working)
	if err != nil {
		return HotSessionState{}, err
	}
	if changes.StateChanged {
		working.Version++
		r.sessions[sessionID] = cloneHotState(working)
	}
	if changes.ProgressUserID != nil && changes.ProgressQuestionID != nil && changes.ProgressStatus != "" {
		pm := r.progress[*changes.ProgressUserID]
		if pm == nil {
			pm = make(map[uuid.UUID]QuestionProgressEntry)
			r.progress[*changes.ProgressUserID] = pm
		}
		cur := pm[*changes.ProgressQuestionID]
		cur.Status = changes.ProgressStatus
		pm[*changes.ProgressQuestionID] = cur
	}
	for _, pu := range changes.ProgressUpdates {
		pm := r.progress[pu.UserID]
		if pm == nil {
			pm = make(map[uuid.UUID]QuestionProgressEntry)
			r.progress[pu.UserID] = pm
		}
		cur := pm[pu.QuestionID]
		cur.Status = pu.Status
		pm[pu.QuestionID] = cur
	}
	if changes.ResultSummary != nil {
		r.results[sessionID] = PersistedResult{
			Summary:        *changes.ResultSummary,
			TopicBreakdown: slices.Clone(changes.TopicBreakdown),
		}
	}
	return cloneHotState(working), nil
}

func (r *memGameRepo) GetResult(_ context.Context, sessionID uuid.UUID) (PersistedResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	res, ok := r.results[sessionID]
	if !ok {
		return PersistedResult{}, apperr.NotFound(map[string]any{"resource": "game_result"})
	}
	return res, nil
}

func (r *memGameRepo) ListHistory(_ context.Context, userID uuid.UUID, filter GameHistoryFilter) (GameHistoryResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var items []GameHistoryItem
	for _, st := range r.sessions {
		if st.HostUserID == nil || *st.HostUserID != userID {
			continue
		}
		if filter.Mode != "" && st.Mode != filter.Mode {
			continue
		}
		if filter.Status != "" && st.Status != filter.Status {
			continue
		}
		item := GameHistoryItem{
			SessionID:      st.ID,
			QuizID:         st.QuizID,
			QuizTitle:      st.QuizTitle,
			Mode:           st.Mode,
			Status:         st.Status,
			Score:          st.Player.Score,
			CorrectCount:   st.Player.CorrectCount,
			AnsweredCount:  st.Player.AnsweredCount,
			TotalQuestions: st.TotalQuestions,
			StartedAt:      st.StartedAt,
			EndedAt:        st.EndedAt,
			CreatedAt:      st.CreatedAt,
		}
		if res, ok := r.results[st.ID]; ok {
			item.AccuracyPercent = res.Summary.AccuracyPercent
			item.Rank = res.Summary.Rank
		}
		items = append(items, item)
	}
	return GameHistoryResult{Items: items, Total: int64(len(items))}, nil
}

func (r *memGameRepo) SetQuestionFlag(_ context.Context, userID, questionID uuid.UUID, flagged bool, _ time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var (
		foundQuiz *QuizSource
		found     bool
	)
	for _, qz := range r.quizzes {
		for _, qu := range qz.Questions {
			if qu.ID == questionID {
				qCopy := qz
				foundQuiz = &qCopy
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		return false, apperr.NotFound(map[string]any{"resource": "question"})
	}
	_ = foundQuiz
	pm := r.progress[userID]
	if pm == nil {
		pm = make(map[uuid.UUID]QuestionProgressEntry)
		r.progress[userID] = pm
	}
	entry := pm[questionID]
	if entry.Status == "" {
		entry.Status = ProgressStatusUnseen
	}
	entry.IsFlagged = flagged
	pm[questionID] = entry
	return flagged, nil
}

func (r *memGameRepo) LoadQuestionPlayableInfo(_ context.Context, questionID uuid.UUID) (QuizSource, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, qz := range r.quizzes {
		for _, qu := range qz.Questions {
			if qu.ID == questionID {
				return qz, nil
			}
		}
	}
	return QuizSource{}, apperr.NotFound(map[string]any{"resource": "question"})
}

func (r *memGameRepo) GetUserQuestionFlags(_ context.Context, userID uuid.UUID) (map[uuid.UUID]bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[uuid.UUID]bool)
	for qID, e := range r.progress[userID] {
		if e.IsFlagged {
			out[qID] = true
		}
	}
	return out, nil
}

func (r *memGameRepo) GetQuizProgressSummary(_ context.Context, userID, quizID uuid.UUID) (QuizProgressSummary, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	q, ok := r.quizzes[quizID]
	if !ok {
		return QuizProgressSummary{QuizID: quizID}, nil
	}
	sum := QuizProgressSummary{QuizID: quizID}
	pm := r.progress[userID]
	for _, qu := range q.Questions {
		e, has := pm[qu.ID]
		if !has {
			continue
		}
		if e.Status == ProgressStatusWrong {
			sum.WrongCount++
		} else if e.Status == ProgressStatusMastered {
			sum.MasteredCount++
		}
		if e.IsFlagged {
			sum.FlaggedCount++
		}
		if e.Status == ProgressStatusWrong || e.IsFlagged {
			sum.WrongOrFlaggedCount++
		}
	}
	return sum, nil
}

func cloneHotState(st HotSessionState) HotSessionState {
	out := st
	out.Questions = slices.Clone(st.Questions)
	out.Answers = slices.Clone(st.Answers)
	if st.FreeSheetDrafts != nil {
		out.FreeSheetDrafts = make(map[string]json.RawMessage, len(st.FreeSheetDrafts))
		for k, v := range st.FreeSheetDrafts {
			out.FreeSheetDrafts[k] = slices.Clone(v)
		}
	}
	return out
}

func seedTestQuiz(repo *memGameRepo, ownerID uuid.UUID, visibility, status string) (uuid.UUID, uuid.UUID, uuid.UUID) {
	quizID := uuid.New()
	t1 := uuid.New()
	t2 := uuid.New()
	q1ID := uuid.New()
	q2ID := uuid.New()
	q3ID := uuid.New()

	repo.quizzes[quizID] = QuizSource{
		ID:         quizID,
		OwnerID:    &ownerID,
		Title:      "FX & Payments",
		Visibility: visibility,
		Status:     status,
		Questions: []QuizQuestionSource{
			{
				ID:           q1ID,
				TopicID:      &t1,
				TopicTitle:   "Tỷ giá",
				Type:         contracts.QuestionTypeTrueFalse,
				Content:      json.RawMessage(`{"text":"PPP compares purchasing power?"}`),
				AnswerSchema: json.RawMessage(`{"correctValue":true}`),
				Settings:     contracts.QuestionSettings{Difficulty: "easy", BasePoints: 100, TimeLimit: 20},
				Explanation:  "PPP balances purchasing power.",
				OrderIndex:   0,
			},
			{
				ID:           q2ID,
				TopicID:      &t1,
				TopicTitle:   "Tỷ giá",
				Type:         contracts.QuestionTypeSingleChoice,
				Content:      json.RawMessage(`{"text":"Swift code length?","options":[{"id":"a","text":"8-11"},{"id":"b","text":"4"}]}`),
				AnswerSchema: json.RawMessage(`{"correctOptionId":"a"}`),
				Settings:     contracts.QuestionSettings{Difficulty: "medium", BasePoints: 100, TimeLimit: 30},
				Explanation:  "BIC/SWIFT is 8 or 11 characters.",
				OrderIndex:   1,
			},
			{
				ID:           q3ID,
				TopicID:      &t2,
				TopicTitle:   "L/C",
				Type:         contracts.QuestionTypeShortAnswer,
				Content:      json.RawMessage(`{"text":"Letter of Credit abbreviation?"}`),
				AnswerSchema: json.RawMessage(`{"acceptedAnswers":["L/C"],"caseSensitive":false,"trimWhitespace":true}`),
				Settings:     contracts.QuestionSettings{Difficulty: "hard", BasePoints: 100, TimeLimit: 25},
				Explanation:  "Commonly written as L/C.",
				OrderIndex:   2,
			},
		},
	}
	return quizID, t1, t2
}

func newTestGameService(allowAnon bool) (*Service, *memGameRepo, *memHotCache, *clock.FixedClock) {
	repo := newMemGameRepo()
	cache := newMemHotCache()
	clk := clock.NewFixed(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))
	policy := &stubPolicyProvider{policy: contracts.AccessPolicy{AllowAnonymousSolo: allowAnon}}
	svc := NewService(repo, cache, NewDefaultModeRegistry(), NewDefaultScoringPipeline(), question.NewDefaultRegistry(), policy, clk)
	return svc, repo, cache, clk
}

func TestCreateSessionAccessAndQuizGates(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, _ := newTestGameService(false)
	ownerID := uuid.New()
	otherPlayer := &contracts.Principal{
		UserID:       uuid.New(),
		Username:     "player1",
		Role:         contracts.RolePlayer,
		Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true},
	}
	deniedPlayer := &contracts.Principal{
		UserID:       uuid.New(),
		Username:     "player2",
		Role:         contracts.RolePlayer,
		Capabilities: map[string]bool{contracts.CapPlayPublicSolo: false},
	}
	guestCaller := &contracts.Principal{
		UserID:       uuid.New(),
		Role:         contracts.RoleGuest,
		IsGuest:      true,
		GuestName:    "Guest Hero",
		Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true},
	}

	pubQuizID, _, _ := seedTestQuiz(repo, ownerID, "unlisted", "published")
	draftQuizID, _, _ := seedTestQuiz(repo, ownerID, "private", "draft")
	archivedQuizID, _, _ := seedTestQuiz(repo, ownerID, "public", "archived")

	// Signed-in allowed player can start unlisted published quiz
	created, err := svc.CreateSession(ctx, otherPlayer, CreateSessionInput{QuizID: pubQuizID, Mode: ModeClassic})
	if err != nil {
		t.Fatalf("player start published unlisted: %v", err)
	}
	if created.PlayerToken != "" || created.Session.TotalQuestions != 3 {
		t.Fatalf("unexpected registered create response: %+v", created)
	}

	// Player missing can_play_public_solo gets 403 ERR_FORBIDDEN
	if _, err := svc.CreateSession(ctx, deniedPlayer, CreateSessionInput{QuizID: pubQuizID, Mode: ModeClassic}); err == nil {
		t.Fatalf("expected deniedPlayer to receive error")
	} else if apperr.FromError(err).Code != apperr.ErrForbidden {
		t.Fatalf("expected ERR_FORBIDDEN, got %s", apperr.FromError(err).Code)
	}

	// Anonymous & Guest blocked when AllowAnonymousSolo == false
	for _, c := range []*contracts.Principal{nil, guestCaller} {
		if _, err := svc.CreateSession(ctx, c, CreateSessionInput{QuizID: pubQuizID, Mode: ModeClassic}); err == nil {
			t.Fatalf("expected anonymous/guest blocked when AllowAnonymousSolo=false")
		} else if apperr.FromError(err).Code != apperr.ErrAnonymousSoloDisabled {
			t.Fatalf("expected ERR_ANONYMOUS_SOLO_DISABLED, got %s", apperr.FromError(err).Code)
		}
	}

	// Enable AllowAnonymousSolo: guest JWT creates session bound by playerToken & guest_id without user_id
	svcAnon, repoAnon, _, _ := newTestGameService(true)
	repoAnon.quizzes[pubQuizID] = repo.quizzes[pubQuizID]
	anonCreated, err := svcAnon.CreateSession(ctx, guestCaller, CreateSessionInput{QuizID: pubQuizID, Mode: ModeClassic})
	if err != nil {
		t.Fatalf("guest start session with allow_anonymous_solo=true: %v", err)
	}
	if anonCreated.PlayerToken == "" || anonCreated.Session.Player.DisplayName != "Guest Hero" {
		t.Fatalf("expected playerToken and Guest Hero name, got %+v", anonCreated)
	}
	persisted := repoAnon.sessions[anonCreated.Session.ID]
	if persisted.HostUserID != nil || persisted.Player.UserID != nil || persisted.Player.GuestID == nil {
		t.Fatalf("expected host_user_id=nil, user_id=nil, guest_id!=nil for guest session: %+v", persisted)
	}

	// Draft playable by owner, forbidden for other player; archived blocked for owner too
	ownerPrincipal := &contracts.Principal{UserID: ownerID, Username: "owner", Role: contracts.RoleCreator, Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true}}
	if _, err := svc.CreateSession(ctx, ownerPrincipal, CreateSessionInput{QuizID: draftQuizID, Mode: ModeClassic}); err != nil {
		t.Fatalf("owner draft playtest failed: %v", err)
	}
	if _, err := svc.CreateSession(ctx, otherPlayer, CreateSessionInput{QuizID: draftQuizID, Mode: ModeClassic}); apperr.FromError(err).Code != apperr.ErrForbidden {
		t.Fatalf("expected ERR_FORBIDDEN for other player on draft")
	}
	if _, err := svc.CreateSession(ctx, ownerPrincipal, CreateSessionInput{QuizID: archivedQuizID, Mode: ModeClassic}); apperr.FromError(err).Code != apperr.ErrForbidden {
		t.Fatalf("expected ERR_FORBIDDEN on archived quiz")
	}
}

func TestGetSessionRedisHotHitZeroDBReads(t *testing.T) {
	ctx := context.Background()
	svc, repo, cache, _ := newTestGameService(true)
	ownerID := uuid.New()
	player := &contracts.Principal{UserID: uuid.New(), Username: "p", Role: contracts.RolePlayer, Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true}}
	quizID, _, _ := seedTestQuiz(repo, ownerID, "public", "published")

	created, err := svc.CreateSession(ctx, player, CreateSessionInput{QuizID: quizID, Mode: ModeClassic})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	snap, err := svc.GetSession(ctx, player, created.Session.ID, "")
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if repo.getSessionCalls != 0 || cache.hits == 0 {
		t.Fatalf("expected warm Redis hit with 0 DB loads, got repoCalls=%d cacheHits=%d", repo.getSessionCalls, cache.hits)
	}
	// Anti-leak check: JSON serialization of snap must never contain answerSchema strings
	raw, _ := json.Marshal(snap)
	if containsAny(string(raw), "correctValue", "correctOptionId", "PPP balances") {
		t.Fatalf("secret leaked in active PublicSessionSnapshot: %s", string(raw))
	}
}

func TestClassicLifecycleTimeoutAndIdempotency(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, clk := newTestGameService(true)
	ownerID := uuid.New()
	player := &contracts.Principal{UserID: uuid.New(), Username: "p", Role: contracts.RolePlayer, Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true}}
	quizID, _, _ := seedTestQuiz(repo, ownerID, "public", "published")

	created, err := svc.CreateSession(ctx, player, CreateSessionInput{QuizID: quizID, Mode: ModeClassic})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	sid := created.Session.ID
	q1 := created.Session.CurrentQuestion.ID

	// Pause at +5s, advance clock 10m while paused, then Resume -> remaining 15s intact!
	clk.Advance(5 * time.Second)
	paused, err := svc.PauseSession(ctx, player, sid, "")
	if err != nil || paused.Status != SessionStatusPaused || paused.PausedRemainingMs != 15000 {
		t.Fatalf("PauseSession = (%+v, %v), want PausedRemainingMs=15000", paused, err)
	}
	clk.Advance(10 * time.Minute)
	resumed, err := svc.ResumeSession(ctx, player, sid, "")
	if err != nil || resumed.Status != SessionStatusInProgress || resumed.QuestionDeadlineAt == nil {
		t.Fatalf("ResumeSession = (%+v, %v)", resumed, err)
	}

	// Answer q1 right at +3s after resume with idempotency key
	clk.Advance(3 * time.Second)
	ans1, err := svc.SubmitAnswer(ctx, player, sid, "", SubmitAnswerInput{
		SessionQuestionID: q1,
		IdempotencyKey:    "k1",
		Submission:        json.RawMessage(`{"value":true}`),
	})
	if err != nil {
		t.Fatalf("SubmitAnswer q1: %v", err)
	}
	score1 := ans1.Session.Player.Score
	if score1 <= 0 || !ans1.Session.AwaitingNext {
		t.Fatalf("expected positive score and AwaitingNext in classic immediate mode: %+v", ans1)
	}

	// Idempotent duplicate submission returns exact same response with no double points
	replay, err := svc.SubmitAnswer(ctx, player, sid, "", SubmitAnswerInput{
		SessionQuestionID: q1,
		IdempotencyKey:    "k1",
		Submission:        json.RawMessage(`{"value":true}`),
	})
	if err != nil || !replay.IdempotentReplay || replay.Session.Player.Score != score1 {
		t.Fatalf("expected idempotent replay with score %d, got %+v (err=%v)", score1, replay, err)
	}

	// Different key for already-answered current question rejected cleanly without double-scoring
	if _, err := svc.SubmitAnswer(ctx, player, sid, "", SubmitAnswerInput{
		SessionQuestionID: q1,
		IdempotencyKey:    "k1-different",
		Submission:        json.RawMessage(`{"value":true}`),
	}); apperr.FromError(err).Code != apperr.ErrQuestionExpired {
		t.Fatalf("expected ERR_QUESTION_EXPIRED on duplicate distinct key, got %v", err)
	}

	// Advance to q2 (timeLimit 30s), let deadline expire past grace -> late SubmitAnswer settles timeout & returns 409 ERR_QUESTION_EXPIRED!
	nextSnap, err := svc.NextOrSkip(ctx, player, sid, "", false)
	if err != nil || nextSnap.CurrentQuestionIndex != 1 {
		t.Fatalf("NextOrSkip to q2: (%+v, %v)", nextSnap, err)
	}
	q2 := nextSnap.CurrentQuestion.ID
	clk.Advance(32 * time.Second)
	if _, err := svc.SubmitAnswer(ctx, player, sid, "", SubmitAnswerInput{
		SessionQuestionID: q2,
		IdempotencyKey:    "k2-late",
		Submission:        json.RawMessage(`{"selectedOptionId":"a"}`),
	}); apperr.FromError(err).Code != apperr.ErrQuestionExpired {
		t.Fatalf("expected 409 ERR_QUESTION_EXPIRED on late submit, got %v", err)
	}

	// Confirm GetSession now stands on q3 cleanly and streak was reset to 0 by timeout!
	afterTimeout, err := svc.GetSession(ctx, player, sid, "")
	if err != nil || afterTimeout.CurrentQuestionIndex != 2 || afterTimeout.Player.Streak != 0 {
		t.Fatalf("expected index=2 & streak=0 after timeout, got %+v (err=%v)", afterTimeout, err)
	}

	// Let q3 expire lazily via GetSession -> completes entire session!
	clk.Advance(27 * time.Second)
	completedSnap, err := svc.GetSession(ctx, player, sid, "")
	if err != nil || completedSnap.Status != SessionStatusCompleted {
		t.Fatalf("expected completed on lazy timeout via GetSession, got status=%s (err=%v)", completedSnap.Status, err)
	}
	res, err := svc.GetResult(ctx, player, sid, "")
	if err != nil || res.Summary.TimedOutCount != 2 || res.Summary.CorrectCount != 1 {
		t.Fatalf("unexpected result summary after timeouts: %+v (err=%v)", res, err)
	}
}

func TestPracticeFilterImmediateRevealAndFlag(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, _ := newTestGameService(true)
	ownerID := uuid.New()
	user := &contracts.Principal{UserID: uuid.New(), Username: "learner", Role: contracts.RolePlayer, Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true}}
	guest := &contracts.Principal{UserID: uuid.New(), Role: contracts.RoleGuest, IsGuest: true}
	quizID, _, t2 := seedTestQuiz(repo, ownerID, "public", "published")

	qIDs := []uuid.UUID{repo.quizzes[quizID].Questions[0].ID, repo.quizzes[quizID].Questions[1].ID, repo.quizzes[quizID].Questions[2].ID}

	// Guest rejected on Flag endpoint
	if _, err := svc.SetQuestionFlag(ctx, guest, qIDs[0], true); apperr.FromError(err).Code != apperr.ErrForbidden {
		t.Fatalf("expected guest SetQuestionFlag to return ERR_FORBIDDEN, got %v", err)
	}
	if flagged, err := svc.SetQuestionFlag(ctx, user, qIDs[2], true); err != nil || !flagged {
		t.Fatalf("expected SetQuestionFlag=true, got (%v, %v)", flagged, err)
	}

	// Start Practice filtered by Topic 2 & Flagged -> matches ONLY q3!
	rulesJSON, _ := json.Marshal(map[string]any{
		"topicIds":     []string{t2.String()},
		"reviewFilter": ReviewWrongOrFlagged,
	})
	created, err := svc.CreateSession(ctx, user, CreateSessionInput{QuizID: quizID, Mode: ModePractice, Rules: rulesJSON})
	if err != nil || created.Session.TotalQuestions != 1 {
		t.Fatalf("expected 1 filtered practice question, got %+v (err=%v)", created, err)
	}

	// Answer final question -> ImmediateFeedback stays in_progress with AwaitingNext=true and reveals AnswerSchema!
	subRes, err := svc.SubmitAnswer(ctx, user, created.Session.ID, "", SubmitAnswerInput{
		SessionQuestionID: created.Session.CurrentQuestion.ID,
		IdempotencyKey:    "p1",
		Submission:        json.RawMessage(`{"text":"L/C"}`),
	})
	if err != nil {
		t.Fatalf("SubmitAnswer practice: %v", err)
	}
	if len(subRes.AnswerSchema) == 0 || subRes.Explanation == "" || subRes.Session.Status != SessionStatusInProgress || !subRes.Session.AwaitingNext || subRes.Session.HasMoreQuestions {
		t.Fatalf("expected revealed schema/explanation and awaitingNext on final question: %+v", subRes)
	}

	// Final Next advances to completed
	doneSnap, err := svc.NextOrSkip(ctx, user, created.Session.ID, "", false)
	if err != nil || doneSnap.Status != SessionStatusCompleted {
		t.Fatalf("expected Next on final question to complete session: %+v (err=%v)", doneSnap, err)
	}

	// Verify permanent skip on Practice/Classic resets streak, avoids negative penalty, and leaves user_question_progress untouched
	skipCreated, err := svc.CreateSession(ctx, user, CreateSessionInput{
		QuizID: quizID,
		Mode:   ModeClassic,
		Rules:  json.RawMessage(`{"negativePenalty":25,"shuffleOptions":false}`),
	})
	if err != nil {
		t.Fatalf("create skip session: %v", err)
	}
	if _, err := svc.SubmitAnswer(ctx, user, skipCreated.Session.ID, "", SubmitAnswerInput{
		SessionQuestionID: skipCreated.Session.CurrentQuestion.ID,
		IdempotencyKey:    "sk-ans1",
		Submission:        json.RawMessage(`{"value":true}`),
	}); err != nil {
		t.Fatalf("answer q1 before skip: %v", err)
	}
	s2, err := svc.NextOrSkip(ctx, user, skipCreated.Session.ID, "", false)
	if err != nil {
		t.Fatalf("advance to q2 before skip: %v", err)
	}
	q2SourceID := *s2.CurrentQuestion.SourceQuestionID
	delete(repo.progress[user.UserID], q2SourceID)

	afterSkip, err := svc.NextOrSkip(ctx, user, skipCreated.Session.ID, "", true)
	if err != nil {
		t.Fatalf("skip q2: %v", err)
	}
	if afterSkip.Player.Streak != 0 || afterSkip.CurrentQuestionIndex != 2 || afterSkip.Player.Score <= 0 {
		t.Fatalf("expected streak=0, index=2, no penalty loss after skip: %+v", afterSkip)
	}
	if _, polluted := repo.progress[user.UserID][q2SourceID]; polluted {
		t.Fatalf("expected skipped question not to pollute user_question_progress")
	}
}

func TestTimeAttackGlobalExpiryAndOwnership(t *testing.T) {
	ctx := context.Background()
	svc, repo, cache, clk := newTestGameService(true)
	ownerID := uuid.New()
	quizID, _, _ := seedTestQuiz(repo, ownerID, "public", "published")

	// Anonymous solo session
	created, err := svc.CreateSession(ctx, nil, CreateSessionInput{
		QuizID:      quizID,
		Mode:        ModeTimeAttack,
		DisplayName: "Speedy",
		Rules:       json.RawMessage(`{"globalTimeLimitSec":60}`),
	})
	if err != nil {
		t.Fatalf("anon time_attack CreateSession: %v", err)
	}
	sid := created.Session.ID
	tok := created.PlayerToken

	// Wrong token rejected with 403 ERR_FORBIDDEN
	if _, err := svc.GetSession(ctx, nil, sid, "wrong-token"); apperr.FromError(err).Code != apperr.ErrForbidden {
		t.Fatalf("expected ERR_FORBIDDEN on wrong playerToken, got %v", err)
	}

	// Answer Q1 after 3s (SpeedWindowMs > 0 in time_attack => speed bonus granted!)
	clk.Advance(3 * time.Second)
	q1 := created.Session.CurrentQuestion
	ansPayload := `{"value":true}`
	switch q1.Type {
	case contracts.QuestionTypeSingleChoice:
		ansPayload = `{"selectedOptionId":"a"}`
	case contracts.QuestionTypeShortAnswer:
		ansPayload = `{"text":"L/C"}`
	}
	res1, err := svc.SubmitAnswer(ctx, nil, sid, tok, SubmitAnswerInput{
		SessionQuestionID: q1.ID,
		IdempotencyKey:    "ta1",
		Submission:        json.RawMessage(ansPayload),
	})
	if err != nil {
		t.Fatalf("time_attack SubmitAnswer 1: %v", err)
	}
	if res1.PointsAwarded <= 100 {
		t.Fatalf("expected time_attack speed/difficulty bonus above 100, got %d (breakdown=%+v)", res1.PointsAwarded, res1.ScoreBreakdown)
	}
	// time_attack has ImmediateFeedback=false => evaluation omitted in response and index advanced cleanly
	if res1.Evaluation != nil || len(res1.AnswerSchema) != 0 || res1.Session.CurrentQuestionIndex != 1 {
		t.Fatalf("expected immediate advance & hidden schema in time_attack, got %+v", res1)
	}

	// Flush hot cache (cold-cache fallback test) and expire global budget
	_ = cache.Delete(ctx, sid)
	clk.Advance(65 * time.Second)
	_, err = svc.SubmitAnswer(ctx, nil, sid, tok, SubmitAnswerInput{
		SessionQuestionID: res1.Session.CurrentQuestion.ID,
		IdempotencyKey:    "ta2-expired",
		Submission:        json.RawMessage(`{"value":true}`),
	})
	if apperr.FromError(err).Code != apperr.ErrSessionCompleted {
		t.Fatalf("expected ERR_SESSION_COMPLETED after global expiry, got %v", err)
	}

	finalRes, err := svc.GetResult(ctx, nil, sid, tok)
	if err != nil || finalRes.Status != SessionStatusCompleted || finalRes.Summary.AccuracyPercent != 100.0 || finalRes.Summary.Rank != "S" {
		t.Fatalf("unexpected time_attack completed result: %+v (err=%v)", finalRes, err)
	}
}

func TestSessionOwnershipEnforcement(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, _ := newTestGameService(true)
	ownerID := uuid.New()
	alice := &contracts.Principal{UserID: uuid.New(), Username: "alice", Role: contracts.RolePlayer, Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true}}
	bob := &contracts.Principal{UserID: uuid.New(), Username: "bob", Role: contracts.RolePlayer, Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true}}
	quizID, _, _ := seedTestQuiz(repo, ownerID, "public", "published")

	aliceSess, err := svc.CreateSession(ctx, alice, CreateSessionInput{QuizID: quizID, Mode: ModeClassic})
	if err != nil {
		t.Fatalf("alice CreateSession: %v", err)
	}
	sid := aliceSess.Session.ID
	qID := aliceSess.Session.CurrentQuestion.ID

	if _, err := svc.GetSession(ctx, bob, sid, ""); apperr.FromError(err).Code != apperr.ErrForbidden {
		t.Fatalf("expected bob GetSession forbidden, got %v", err)
	}
	if _, err := svc.SubmitAnswer(ctx, bob, sid, "", SubmitAnswerInput{SessionQuestionID: qID, Submission: json.RawMessage(`{"value":true}`)}); apperr.FromError(err).Code != apperr.ErrForbidden {
		t.Fatalf("expected bob SubmitAnswer forbidden, got %v", err)
	}
	if _, err := svc.GetResult(ctx, bob, sid, ""); apperr.FromError(err).Code != apperr.ErrForbidden {
		t.Fatalf("expected bob GetResult forbidden, got %v", err)
	}

	anonSess, err := svc.CreateSession(ctx, nil, CreateSessionInput{QuizID: quizID, Mode: ModeClassic})
	if err != nil {
		t.Fatalf("anon CreateSession: %v", err)
	}
	if _, err := svc.GetSession(ctx, nil, anonSess.Session.ID, ""); apperr.FromError(err).Code != apperr.ErrForbidden {
		t.Fatalf("expected missing playerToken GetSession forbidden, got %v", err)
	}
	if _, err := svc.SubmitAnswer(ctx, nil, anonSess.Session.ID, "wrong", SubmitAnswerInput{SessionQuestionID: anonSess.Session.CurrentQuestion.ID, Submission: json.RawMessage(`{"value":true}`)}); apperr.FromError(err).Code != apperr.ErrForbidden {
		t.Fatalf("expected wrong playerToken SubmitAnswer forbidden, got %v", err)
	}
}

func TestFlagUnseenStatusHydrationUnionCountAndIdempMismatch(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, _ := newTestGameService(true)
	ownerID := uuid.New()
	user := &contracts.Principal{
		UserID:       uuid.New(),
		Username:     "flagger",
		Role:         contracts.RolePlayer,
		Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true},
	}
	quizID, _, _ := seedTestQuiz(repo, ownerID, "public", "published")
	privateDraftID, _, _ := seedTestQuiz(repo, ownerID, "private", "draft")
	q1SrcID := repo.quizzes[quizID].Questions[0].ID
	privateQID := repo.quizzes[privateDraftID].Questions[0].ID

	// 1. Flagging private/draft question by non-owner is rejected with 403 ERR_FORBIDDEN
	if _, err := svc.SetQuestionFlag(ctx, user, privateQID, true); apperr.FromError(err).Code != apperr.ErrForbidden {
		t.Fatalf("expected 403 flagging private/draft question, got %v", err)
	}

	// 2. Flagging unanswered question uses ProgressStatusUnseen (never 'wrong') and wrongOrFlaggedCount doesn't double-count
	if flagged, err := svc.SetQuestionFlag(ctx, user, q1SrcID, true); err != nil || !flagged {
		t.Fatalf("SetQuestionFlag: (%v, %v)", flagged, err)
	}
	if gotStatus := repo.progress[user.UserID][q1SrcID].Status; gotStatus != ProgressStatusUnseen {
		t.Fatalf("expected new flagged row status=%s, got %s", ProgressStatusUnseen, gotStatus)
	}
	sum, err := svc.GetQuizProgressSummary(ctx, user, quizID)
	if err != nil || sum.WrongCount != 0 || sum.FlaggedCount != 1 || sum.WrongOrFlaggedCount != 1 {
		t.Fatalf("unexpected union progress summary after flag only: %+v (err=%v)", sum, err)
	}

	// Mark wrong too -> overlap counted ONCE in WrongOrFlaggedCount!
	e := repo.progress[user.UserID][q1SrcID]
	e.Status = ProgressStatusWrong
	repo.progress[user.UserID][q1SrcID] = e
	sumOverlap, _ := svc.GetQuizProgressSummary(ctx, user, quizID)
	if sumOverlap.WrongCount != 1 || sumOverlap.FlaggedCount != 1 || sumOverlap.WrongOrFlaggedCount != 1 {
		t.Fatalf("expected overlapping wrong+flagged count=1, got %+v", sumOverlap)
	}

	// 3. Flag hydrates onto CurrentQuestion.IsFlagged & QuestionReviews cleanly on reload
	created, err := svc.CreateSession(ctx, user, CreateSessionInput{QuizID: quizID, Mode: ModeClassic})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if !created.Session.CurrentQuestion.IsFlagged {
		t.Fatalf("expected CurrentQuestion.IsFlagged=true from persisted flag")
	}

	// Answer Q1 with idempotency key k-shared, advance to Q2, then reuse k-shared on Q2 -> rejected with 409 ERR_CONFLICT
	if _, err := svc.SubmitAnswer(ctx, user, created.Session.ID, "", SubmitAnswerInput{
		SessionQuestionID: created.Session.CurrentQuestion.ID,
		IdempotencyKey:    "k-shared",
		Submission:        json.RawMessage(`{"value":true}`),
	}); err != nil {
		t.Fatalf("SubmitAnswer q1: %v", err)
	}
	s2, err := svc.NextOrSkip(ctx, user, created.Session.ID, "", false)
	if err != nil {
		t.Fatalf("NextOrSkip to q2: %v", err)
	}
	if _, err := svc.SubmitAnswer(ctx, user, created.Session.ID, "", SubmitAnswerInput{
		SessionQuestionID: s2.CurrentQuestion.ID,
		IdempotencyKey:    "k-shared",
		Submission:        json.RawMessage(`{"selectedOptionId":"a"}`),
	}); apperr.FromError(err).Code != apperr.ErrConflict {
		t.Fatalf("expected ERR_CONFLICT reusing idempotencyKey across different questions, got %v", err)
	}

	// Unflag Q1 mid-session -> GetSession sees Q2 IsFlagged=true immediately with 0 PG GetSession calls
	repo.getSessionCalls = 0
	q2SrcID := *s2.CurrentQuestion.SourceQuestionID
	if _, err := svc.SetQuestionFlag(ctx, user, q2SrcID, true); err != nil {
		t.Fatalf("flag q2 mid-session: %v", err)
	}
	reloaded, err := svc.GetSession(ctx, user, created.Session.ID, "")
	if err != nil || !reloaded.CurrentQuestion.IsFlagged || repo.getSessionCalls != 0 {
		t.Fatalf("expected hydrated q2 flag with 0 DB session reads, got isFlagged=%v calls=%d err=%v", reloaded.CurrentQuestion.IsFlagged, repo.getSessionCalls, err)
	}

	// Finish & inspect Result QuestionReviews preserves flagged states!
	if _, err := svc.FinishSession(ctx, user, created.Session.ID, ""); err != nil {
		t.Fatalf("FinishSession: %v", err)
	}
	res, err := svc.GetResult(ctx, user, created.Session.ID, "")
	if err != nil || !res.QuestionReviews[0].IsFlagged || !res.QuestionReviews[1].IsFlagged {
		t.Fatalf("expected QuestionReviews[0..1].IsFlagged=true, got %+v (err=%v)", res.QuestionReviews, err)
	}
}

func TestSurvivalLivesEliminationAndTimeout(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, clk := newTestGameService(true)
	ownerID := uuid.New()
	user := &contracts.Principal{
		UserID:       uuid.New(),
		Username:     "survivor",
		Role:         contracts.RolePlayer,
		Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true},
	}
	quizID, _, _ := seedTestQuiz(repo, ownerID, "public", "published")

	// Start Survival with 2 lives & deterministic question order
	created, err := svc.CreateSession(ctx, user, CreateSessionInput{
		QuizID: quizID,
		Mode:   ModeSurvival,
		Rules:  json.RawMessage(`{"maxLives":2,"shuffleQuestions":false}`),
	})
	if err != nil {
		t.Fatalf("CreateSession survival: %v", err)
	}
	if created.Session.Player.RemainingLives != 2 || created.Session.Player.Status != "active" {
		t.Fatalf("expected 2 initial lives active, got %+v", created.Session.Player)
	}

	// Wrong answer on Q1 deducts 1 life -> 1 remaining, still active awaiting Next
	q1ID := created.Session.CurrentQuestion.ID
	out1, err := svc.SubmitAnswer(ctx, user, created.Session.ID, "", SubmitAnswerInput{
		SessionQuestionID: q1ID,
		IdempotencyKey:    "surv-q1",
		Submission:        json.RawMessage(`{"value":false}`),
	})
	if err != nil {
		t.Fatalf("SubmitAnswer surv-q1: %v", err)
	}
	if out1.Session.Player.RemainingLives != 1 || out1.Session.Status != SessionStatusInProgress {
		t.Fatalf("expected 1 life left in_progress, got lives=%d status=%s", out1.Session.Player.RemainingLives, out1.Session.Status)
	}

	s2, err := svc.NextOrSkip(ctx, user, created.Session.ID, "", false)
	if err != nil {
		t.Fatalf("NextOrSkip to Q2: %v", err)
	}

	// Timer expiration past 20s + 1s grace on Q2 deducts final life -> player eliminated & session completed!
	clk.Advance(22 * time.Second)
	expiredSnap, err := svc.GetSession(ctx, user, created.Session.ID, "")
	if err != nil {
		t.Fatalf("GetSession timeout elimination: %v", err)
	}
	if expiredSnap.Player.RemainingLives != 0 || expiredSnap.Player.Status != "eliminated" || expiredSnap.Status != SessionStatusCompleted {
		t.Fatalf("expected eliminated & completed on Q2 timeout, got player=%+v status=%s", expiredSnap.Player, expiredSnap.Status)
	}
	res, err := svc.GetResult(ctx, user, created.Session.ID, "")
	if err != nil || !res.Summary.Eliminated {
		t.Fatalf("expected GetResult Summary.Eliminated=true, got %+v (err=%v)", res.Summary, err)
	}

	// Submitting another answer after elimination -> 409 ERR_PLAYER_ELIMINATED
	if _, err := svc.SubmitAnswer(ctx, user, created.Session.ID, "", SubmitAnswerInput{
		SessionQuestionID: s2.CurrentQuestion.ID,
		IdempotencyKey:    "surv-q2-late",
		Submission:        json.RawMessage(`{"selectedOptionId":"a"}`),
	}); apperr.FromError(err).Code != apperr.ErrPlayerEliminated {
		t.Fatalf("expected ERR_PLAYER_ELIMINATED, got %v", err)
	}

	// Also verify classic with maxLives=1 eliminates on wrong answer & preserves idempotent replay!
	classicSurv, err := svc.CreateSession(ctx, user, CreateSessionInput{
		QuizID: quizID,
		Mode:   ModeClassic,
		Rules:  json.RawMessage(`{"maxLives":1}`),
	})
	if err != nil {
		t.Fatalf("CreateSession classic survival: %v", err)
	}
	killOut, err := svc.SubmitAnswer(ctx, user, classicSurv.Session.ID, "", SubmitAnswerInput{
		SessionQuestionID: classicSurv.Session.CurrentQuestion.ID,
		IdempotencyKey:    "kill-key",
		Submission:        json.RawMessage(`{"value":false}`),
	})
	if err != nil {
		t.Fatalf("killing answer: %v", err)
	}
	if killOut.Session.Player.Status != "eliminated" || killOut.Session.Status != SessionStatusCompleted {
		t.Fatalf("expected classic survival elimination on 1 wrong answer, got %+v", killOut.Session)
	}
	replayKill, err := svc.SubmitAnswer(ctx, user, classicSurv.Session.ID, "", SubmitAnswerInput{
		SessionQuestionID: classicSurv.Session.CurrentQuestion.ID,
		IdempotencyKey:    "kill-key",
		Submission:        json.RawMessage(`{"value":false}`),
	})
	if err != nil || !replayKill.IdempotentReplay {
		t.Fatalf("expected idempotent replay on killing key, got err=%v replay=%v", err, replayKill.IdempotentReplay)
	}
}

func TestFreeSheetDraftsBatchFinishPracticeLockAndTimeout(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, clk := newTestGameService(true)
	ownerID := uuid.New()
	user := &contracts.Principal{
		UserID:       uuid.New(),
		Username:     "examtaker",
		Role:         contracts.RolePlayer,
		Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true},
	}
	quizID, _, _ := seedTestQuiz(repo, ownerID, "public", "published")

	// 1. Exam free_sheet mode (time_attack + free_sheet + allowAnswerChange + revealTiming=on_game_end)
	examResp, err := svc.CreateSession(ctx, user, CreateSessionInput{
		QuizID: quizID,
		Mode:   ModeTimeAttack,
		Rules: json.RawMessage(`{
			"navigationMode": "free_sheet",
			"allowAnswerChange": true,
			"revealTiming": "on_game_end",
			"globalTimeLimitSec": 300,
			"shuffleQuestions": false,
			"shuffleOptions": false
		}`),
	})
	if err != nil {
		t.Fatalf("CreateSession free_sheet exam: %v", err)
	}
	if len(examResp.Session.Questions) != 3 {
		t.Fatalf("expected 3 upfront public questions in free_sheet, got %d", len(examResp.Session.Questions))
	}
	rawSnap, _ := json.Marshal(examResp.Session)
	if strings.Contains(string(rawSnap), "correctValue") || strings.Contains(string(rawSnap), "correctOptionIds") {
		t.Fatalf("free_sheet snapshot leaked answer_schema keys: %s", string(rawSnap))
	}

	q1ID := examResp.Session.Questions[0].ID
	q3ID := examResp.Session.Questions[2].ID
	// Answer Q3 first, then overwrite Q3 wrong -> correct, then Q1 correct, leaving Q2 blank!
	if _, err := svc.PutDraft(ctx, user, examResp.Session.ID, "", PutDraftInput{
		SessionQuestionID: q3ID,
		Submission:        json.RawMessage(`{"text":"TT"}`),
	}); err != nil {
		t.Fatalf("PutDraft q3 initial: %v", err)
	}
	if _, err := svc.PutDraft(ctx, user, examResp.Session.ID, "", PutDraftInput{
		SessionQuestionID: q3ID,
		Submission:        json.RawMessage(`{"text":"L/C"}`),
	}); err != nil {
		t.Fatalf("PutDraft q3 overwrite: %v", err)
	}
	snapWithDrafts, err := svc.PutDraft(ctx, user, examResp.Session.ID, "", PutDraftInput{
		SessionQuestionID: q1ID,
		Submission:        json.RawMessage(`{"value":true}`),
	})
	if err != nil {
		t.Fatalf("PutDraft q1: %v", err)
	}
	if len(snapWithDrafts.Drafts) != 2 {
		t.Fatalf("expected 2 saved drafts, got %+v", snapWithDrafts.Drafts)
	}

	// Finish grades drafted Q1 & Q3 deterministically, leaves Q2 unanswered, updates user progress!
	finishedSnap, err := svc.FinishSession(ctx, user, examResp.Session.ID, "")
	if err != nil {
		t.Fatalf("FinishSession free_sheet: %v", err)
	}
	if finishedSnap.Status != SessionStatusCompleted || finishedSnap.Player.AnsweredCount != 2 || finishedSnap.Player.CorrectCount != 2 {
		t.Fatalf("expected 2/2 answered correct on FinishSession, got player=%+v status=%s", finishedSnap.Player, finishedSnap.Status)
	}
	res, err := svc.GetResult(ctx, user, examResp.Session.ID, "")
	if err != nil || res.Summary.AnsweredCount != 2 || res.Summary.UnansweredCount != 1 {
		t.Fatalf("unexpected free_sheet exam result: %+v (err=%v)", res.Summary, err)
	}
	q1SrcID := repo.quizzes[quizID].Questions[0].ID
	if repo.progress[user.UserID][q1SrcID].Status != ProgressStatusMastered {
		t.Fatalf("expected Q1 progress mastered after free_sheet batch finish")
	}

	// 2. Practice free_sheet single-question immediate check locks ONLY that question
	pracResp, err := svc.CreateSession(ctx, user, CreateSessionInput{
		QuizID: quizID,
		Mode:   ModePractice,
		Rules:  json.RawMessage(`{"navigationMode":"free_sheet"}`),
	})
	if err != nil {
		t.Fatalf("CreateSession practice free_sheet: %v", err)
	}
	pq2ID := pracResp.Session.Questions[1].ID
	checkOut, err := svc.SubmitAnswer(ctx, user, pracResp.Session.ID, "", SubmitAnswerInput{
		SessionQuestionID: pq2ID,
		IdempotencyKey:    "check-q2",
		Submission:        json.RawMessage(`{"selectedOptionId":"a"}`),
	})
	if err != nil {
		t.Fatalf("Practice check Q2: %v", err)
	}
	if checkOut.Session.Status != SessionStatusInProgress || len(checkOut.Session.CheckedFeedback) != 1 {
		t.Fatalf("expected practice session still active with 1 CheckedFeedback, got status=%s fb=%+v", checkOut.Session.Status, checkOut.Session.CheckedFeedback)
	}
	if _, err := svc.PutDraft(ctx, user, pracResp.Session.ID, "", PutDraftInput{
		SessionQuestionID: pq2ID,
		Submission:        json.RawMessage(`{"selectedOptionId":"b"}`),
	}); apperr.FromError(err).Code != apperr.ErrConflict {
		t.Fatalf("expected PutDraft after immediate check locked to fail 409 ERR_CONFLICT, got %v", err)
	}

	// 3. Global deadline expiry on free_sheet grades saved drafts automatically cleanly
	timedExam, err := svc.CreateSession(ctx, user, CreateSessionInput{
		QuizID: quizID,
		Mode:   ModeTimeAttack,
		Rules:  json.RawMessage(`{"navigationMode":"free_sheet","allowAnswerChange":true,"revealTiming":"on_game_end","globalTimeLimitSec":60,"shuffleQuestions":false}`),
	})
	if err != nil {
		t.Fatalf("CreateSession timedExam: %v", err)
	}
	if _, err := svc.PutDraft(ctx, user, timedExam.Session.ID, "", PutDraftInput{
		SessionQuestionID: timedExam.Session.Questions[0].ID,
		Submission:        json.RawMessage(`{"value":true}`),
	}); err != nil {
		t.Fatalf("PutDraft timedExam: %v", err)
	}
	clk.Advance(65 * time.Second)
	reconciled, err := svc.GetSession(ctx, user, timedExam.Session.ID, "")
	if err != nil || reconciled.Status != SessionStatusCompleted || reconciled.Player.CorrectCount != 1 {
		t.Fatalf("expected global expiry to grade drafts & complete, got status=%s player=%+v err=%v", reconciled.Status, reconciled.Player, err)
	}

	// 4. Custom global-timer + pause mode: Pause & Resume with zero remaining global time finalizes cleanly
	svc.modes.Register(pausableGlobalMode{})
	zeroPaused, err := svc.CreateSession(ctx, user, CreateSessionInput{
		QuizID: quizID,
		Mode:   "custom_pausable_exam",
		Rules:  json.RawMessage(`{"navigationMode":"free_sheet","allowAnswerChange":true,"revealTiming":"on_game_end","allowPause":true,"globalTimeLimitSec":30}`),
	})
	if err != nil {
		t.Fatalf("CreateSession pausable exam: %v", err)
	}
	clk.Advance(31 * time.Second)
	if _, err := svc.PauseSession(ctx, user, zeroPaused.Session.ID, ""); err != nil {
		t.Fatalf("PauseSession at zero remaining: %v", err)
	}
	resumedDone, err := svc.ResumeSession(ctx, user, zeroPaused.Session.ID, "")
	if err != nil || resumedDone.Status != SessionStatusCompleted {
		t.Fatalf("expected ResumeSession with 0 remainingMs to complete cleanly, got status=%s err=%v", resumedDone.Status, err)
	}
}

type pausableGlobalMode struct{}

func (pausableGlobalMode) Descriptor() ModeDescriptor {
	d := timeAttackModeHandler{}.Descriptor()
	d.ID = "custom_pausable_exam"
	d.Capabilities.SupportsPause = true
	return d
}
func (p pausableGlobalMode) NormalizeRules(raw json.RawMessage, caller *contracts.Principal) (SessionRules, error) {
	desc := p.Descriptor()
	return mergeAndClampRules(desc.DefaultRules, raw, desc.Capabilities, caller)
}
func (pausableGlobalMode) QuestionDuration(SessionRules, contracts.QuestionSettings) time.Duration {
	return 0
}
func (pausableGlobalMode) SpeedWindow(SessionRules, contracts.QuestionSettings) time.Duration {
	return 0
}
func (pausableGlobalMode) SessionDuration(rules SessionRules) time.Duration {
	return time.Duration(rules.GlobalTimeLimitSec) * time.Second
}
func (pausableGlobalMode) RequiresTotalDenominator() bool { return false }

func containsAny(haystack string, needles ...string) bool {
	for _, n := range needles {
		if n != "" && strings.Contains(haystack, n) {
			return true
		}
	}
	return false
}

func TestGuestWithRoomCode_BlockedFromSoloGame(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, _ := newTestGameService(true)
	pubQuizID, _, _ := seedTestQuiz(repo, uuid.New(), "public", "published")

	unscopedGuest := &contracts.Principal{
		UserID:       uuid.New(),
		Role:         contracts.RoleGuest,
		IsGuest:      true,
		GuestName:    "SoloGuest",
		RoomCode:     "",
		Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true},
	}
	created, err := svc.CreateSession(ctx, unscopedGuest, CreateSessionInput{QuizID: pubQuizID, Mode: ModeClassic})
	if err != nil {
		t.Fatalf("expected unscoped solo guest to start session, got %v", err)
	}

	roomScopedGuest := &contracts.Principal{
		UserID:       uuid.New(),
		Role:         contracts.RoleGuest,
		IsGuest:      true,
		GuestName:    "RoomGuest",
		RoomCode:     "ROOM42",
		Capabilities: map[string]bool{contracts.CapPlayPublicSolo: true},
	}
	if _, err := svc.CreateSession(ctx, roomScopedGuest, CreateSessionInput{QuizID: pubQuizID, Mode: ModeClassic}); err == nil {
		t.Fatalf("expected room-scoped guest to be blocked from starting solo game")
	} else if appErr := apperr.FromError(err); appErr.Code != apperr.ErrForbidden {
		t.Fatalf("expected 403 ERR_FORBIDDEN, got %+v", appErr)
	}

	if _, err := svc.GetSession(ctx, roomScopedGuest, created.Session.ID, created.PlayerToken); err == nil {
		t.Fatalf("expected room-scoped guest to be blocked from GetSession")
	} else if appErr := apperr.FromError(err); appErr.Code != apperr.ErrForbidden {
		t.Fatalf("expected 403 ERR_FORBIDDEN on GetSession, got %+v", appErr)
	}
}
