package room_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/room"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

type memQuizLoader struct {
	quizzes map[uuid.UUID]contracts.QuizSource
}

func (m *memQuizLoader) LoadQuizSource(_ context.Context, quizID uuid.UUID, _ *uuid.UUID) (contracts.QuizSource, error) {
	q, ok := m.quizzes[quizID]
	if !ok {
		return contracts.QuizSource{}, apperr.NotFound(map[string]any{"resource": "quiz"})
	}
	return q, nil
}

type stubSystemProvider struct {
	mu     sync.RWMutex
	policy contracts.AccessPolicy
	net    contracts.NetworkInfo
}

func (s *stubSystemProvider) Capabilities(context.Context) (contracts.AccessPolicy, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.policy, nil
}

func (s *stubSystemProvider) NetworkInfo() contracts.NetworkInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.net
}

type memRoomRepo struct {
	mu      sync.Mutex
	rooms   map[uuid.UUID]room.HotRoomState
	results map[uuid.UUID]room.LoadedRoomResult
	roles   map[uuid.UUID]string
}

func newMemRoomRepo() *memRoomRepo {
	return &memRoomRepo{
		rooms:   make(map[uuid.UUID]room.HotRoomState),
		results: make(map[uuid.UUID]room.LoadedRoomResult),
		roles:   make(map[uuid.UUID]string),
	}
}

func cloneHotState(st room.HotRoomState) room.HotRoomState {
	raw, _ := json.Marshal(st)
	var out room.HotRoomState
	_ = json.Unmarshal(raw, &out)
	out.Room.PasscodeHash = st.Room.PasscodeHash
	for i := range st.Members {
		if i < len(out.Members) {
			out.Members[i].PlayerTokenHash = st.Members[i].PlayerTokenHash
		}
	}
	return out
}

func (r *memRoomRepo) ListOpenRooms(_ context.Context, callerUserID *uuid.UUID, filter room.RoomDirectoryFilter) (room.RoomDirectoryResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wanOnly := filter.PrivateLANOnly != nil && !*filter.PrivateLANOnly
	var items []room.RoomDirectoryItem
	for _, st := range r.rooms {
		if st.Room.Status != room.RoomStatusWaiting && st.Room.Status != room.RoomStatusPlaying {
			continue
		}
		if wanOnly && st.Room.NetworkMode != room.NetworkModePublic {
			continue
		}
		if st.Room.IsLocked || (st.Room.Status == room.RoomStatusPlaying && !st.Room.AllowLateJoin) {
			memberMatch := false
			if callerUserID != nil {
				for _, m := range st.Members {
					if m.UserID != nil && *m.UserID == *callerUserID && m.Status == room.MemberStatusActive {
						memberMatch = true
					}
				}
			}
			if !memberMatch {
				continue
			}
		}
		cnt := 0
		hostName := ""
		for _, m := range st.Members {
			if m.Status == room.MemberStatusActive {
				cnt++
				if m.Role == room.MemberRoleHost {
					hostName = m.DisplayName
				}
			}
		}
		items = append(items, room.RoomDirectoryItem{
			ID:            st.Room.ID,
			Code:          st.Room.Code,
			QuizID:        st.Room.QuizID,
			QuizTitle:     st.Room.QuizTitle,
			Mode:          st.Room.Mode,
			NetworkMode:   st.Room.NetworkMode,
			HostName:      hostName,
			Status:        st.Room.Status,
			MemberCount:   cnt,
			MaxPlayers:    st.Room.MaxPlayers,
			HasPasscode:   st.Room.HasPasscode,
			AllowLateJoin: st.Room.AllowLateJoin,
			CreatedAt:     st.Room.CreatedAt,
		})
	}
	return room.RoomDirectoryResult{Items: items, Total: int64(len(items)), Limit: 20}, nil
}

func (r *memRoomRepo) ListActivePlayingRoomIDs(context.Context) ([]uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []uuid.UUID
	for id, st := range r.rooms {
		if st.Room.Status == room.RoomStatusPlaying {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (r *memRoomRepo) CreateRoom(_ context.Context, rm room.RoomRecord, host room.RoomMemberRecord, teams []room.RoomTeamRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rm.HostUserID != nil {
		if _, ok := r.roles[*rm.HostUserID]; !ok {
			r.roles[*rm.HostUserID] = contracts.RoleCreator
		}
	}
	r.rooms[rm.ID] = cloneHotState(room.HotRoomState{
		Room:    rm,
		Members: []room.RoomMemberRecord{host},
		Teams:   teams,
	})
	return nil
}

func (r *memRoomRepo) ResolveRoomIDByCode(_ context.Context, code string) (uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if uid, err := uuid.Parse(strings.TrimSpace(code)); err == nil {
		if _, ok := r.rooms[uid]; ok {
			return uid, nil
		}
	}
	for id, st := range r.rooms {
		if strings.EqualFold(st.Room.Code, strings.TrimSpace(code)) {
			return id, nil
		}
	}
	return uuid.Nil, apperr.New(apperr.ErrRoomNotFound, 404, nil)
}

func (r *memRoomRepo) GetRoomState(_ context.Context, roomID uuid.UUID) (room.HotRoomState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.rooms[roomID]
	if !ok {
		return room.HotRoomState{}, apperr.New(apperr.ErrRoomNotFound, 404, nil)
	}
	return cloneHotState(st), nil
}

func (r *memRoomRepo) MutateRoom(_ context.Context, roomID uuid.UUID, fn func(state *room.HotRoomState) (*room.RoomMutationPlan, error)) (room.HotRoomState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.rooms[roomID]
	if !ok {
		return room.HotRoomState{}, apperr.New(apperr.ErrRoomNotFound, 404, nil)
	}
	working := cloneHotState(st)
	plan, err := fn(&working)
	if err != nil {
		return room.HotRoomState{}, err
	}
	if plan != nil && working.Session != nil && (plan.SaveResult != nil || plan.CreateSession != nil || plan.UpdateSession) {
		var tb []contracts.TopicBreakdownItem
		if plan.SaveResult != nil {
			tb = plan.SaveResult.TopicBreakdown
		}
		r.results[working.Session.ID] = cloneLoadedResult(room.LoadedRoomResult{
			Room:           working.Room,
			Session:        *working.Session,
			Members:        working.Members,
			Teams:          working.Teams,
			Players:        working.Players,
			Questions:      working.Questions,
			Answers:        working.Answers,
			TopicBreakdown: tb,
		})
	}
	r.rooms[roomID] = cloneHotState(working)
	return cloneHotState(working), nil
}

func cloneLoadedResult(in room.LoadedRoomResult) room.LoadedRoomResult {
	raw, _ := json.Marshal(in)
	var out room.LoadedRoomResult
	_ = json.Unmarshal(raw, &out)
	out.Room.PasscodeHash = in.Room.PasscodeHash
	for i := range in.Members {
		if i < len(out.Members) {
			out.Members[i].PlayerTokenHash = in.Members[i].PlayerTokenHash
		}
	}
	return out
}

func (r *memRoomRepo) LoadSessionResult(_ context.Context, roomID uuid.UUID, sessionID *uuid.UUID) (room.LoadedRoomResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if sessionID != nil {
		res, ok := r.results[*sessionID]
		if !ok || res.Room.ID != roomID {
			return room.LoadedRoomResult{}, apperr.NotFound(nil)
		}
		return cloneLoadedResult(res), nil
	}
	st, ok := r.rooms[roomID]
	if ok && st.Room.ActiveSessionID != nil {
		if res, found := r.results[*st.Room.ActiveSessionID]; found {
			return cloneLoadedResult(res), nil
		}
	}
	return room.LoadedRoomResult{}, apperr.NotFound(nil)
}

func (r *memRoomRepo) ListRoomHistory(context.Context, uuid.UUID, room.RoomHistoryFilter) (room.RoomHistoryResult, error) {
	return room.RoomHistoryResult{}, nil
}

func (r *memRoomRepo) GetUserRole(_ context.Context, userID uuid.UUID) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if role, ok := r.roles[userID]; ok {
		return role, nil
	}
	return contracts.RolePlayer, nil
}

func newTestRoomEnv(t *testing.T) (*room.Service, *memRoomRepo, *stubSystemProvider, *clock.FixedClock, *room.RealtimeBroker, uuid.UUID, *contracts.Principal) {
	t.Helper()
	svc, repo, sys, clk, broker, _, quizID, host := newTestRoomEnvWithHub(t)
	return svc, repo, sys, clk, broker, quizID, host
}

func newTestRoomEnvWithHub(t *testing.T) (*room.Service, *memRoomRepo, *stubSystemProvider, *clock.FixedClock, *room.RealtimeBroker, *room.WSHub, uuid.UUID, *contracts.Principal) {
	t.Helper()
	hostUserID := uuid.New()
	quizID := uuid.New()
	q1ID := uuid.New()
	q2ID := uuid.New()

	loader := &memQuizLoader{
		quizzes: map[uuid.UUID]contracts.QuizSource{
			quizID: {
				ID:         quizID,
				OwnerID:    &hostUserID,
				Title:      "Arena Battle Quiz",
				Visibility: "public",
				Status:     "published",
				Questions: []contracts.QuizQuestionSource{
					{
						ID:           q1ID,
						TopicTitle:   "History",
						OrderIndex:   0,
						Type:         contracts.QuestionTypeSingleChoice,
						Content:      json.RawMessage(`{"text":"Capital of VN?","options":[{"id":"hn","text":"Hà Nội"},{"id":"hcm","text":"TP.HCM"}]}`),
						AnswerSchema: json.RawMessage(`{"correctOptionId":"hn"}`),
						Settings:     contracts.QuestionSettings{Difficulty: "easy", BasePoints: 100, TimeLimit: 20},
						Explanation:  "Hà Nội là thủ đô.",
					},
					{
						ID:           q2ID,
						TopicTitle:   "Math",
						OrderIndex:   1,
						Type:         contracts.QuestionTypeSingleChoice,
						Content:      json.RawMessage(`{"text":"2+2=?","options":[{"id":"a","text":"3"},{"id":"b","text":"4"}]}`),
						AnswerSchema: json.RawMessage(`{"correctOptionId":"b"}`),
						Settings:     contracts.QuestionSettings{Difficulty: "medium", BasePoints: 100, TimeLimit: 20},
						Explanation:  "4",
					},
				},
			},
		},
	}

	sys := &stubSystemProvider{
		policy: contracts.DefaultAccessPolicy(),
		net:    contracts.NetworkInfo{NetworkMode: "lan", JoinBaseURL: "http://192.168.1.50", NeedsHostIPConfirmation: false},
	}
	clk := clock.NewFixed(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))
	hub := room.NewWSHub(nil)
	broker := room.NewRealtimeBroker(nil, hub, nil)
	repo := newMemRoomRepo()
	repo.roles[hostUserID] = contracts.RoleCreator
	svc := room.NewService(repo, loader, question.NewDefaultRegistry(), sys, broker, hub, clk)

	hostPrincipal := &contracts.Principal{
		UserID:   hostUserID,
		Username: "hostmaster",
		Role:     contracts.RoleCreator,
	}
	return svc, repo, sys, clk, broker, hub, quizID, hostPrincipal
}

func TestRoomService_SpeedRaceReplayAndPreservedHistory(t *testing.T) {
	svc, _, sys, clk, _, quizID, host := newTestRoomEnv(t)
	ctx := context.Background()

	created, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID: quizID,
		Mode:   room.ModeSpeedRace,
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	roomID := created.Room.Room.ID

	// Disabling guest join cleanly rejects guest admission.
	sys.policy.AllowGuestJoin = false
	if _, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: created.Room.Room.Code, Nickname: "Anon"}); err == nil {
		t.Fatal("expected AllowGuestJoin=false to block anonymous join")
	} else {
		var ae *apperr.AppError
		if !errors.As(err, &ae) || ae.Code != apperr.ErrGuestJoinDisabled {
			t.Fatalf("expected ErrGuestJoinDisabled, got %v", err)
		}
	}
	sys.policy.AllowGuestJoin = true

	p2, err := svc.JoinRoom(ctx, &contracts.Principal{UserID: uuid.New(), Username: "p2", Role: contracts.RolePlayer}, room.JoinRoomInput{
		Code:     created.Room.Room.Code,
		Nickname: "Player Two",
	})
	if err != nil {
		t.Fatalf("JoinRoom p2: %v", err)
	}

	// Non-member preview must NEVER leak CurrentQuestion or members.
	started, err := svc.StartMatch(ctx, host, roomID, created.MemberToken)
	if err != nil {
		t.Fatalf("StartMatch: %v", err)
	}
	if started.CurrentQuestion == nil || started.Room.Status != room.RoomStatusPlaying {
		t.Fatalf("expected active question on start")
	}
	preview, err := svc.GetRoom(ctx, &contracts.Principal{UserID: uuid.New(), Username: "outsider", Role: contracts.RolePlayer}, created.Room.Room.Code, "")
	if err != nil || preview.CurrentQuestion != nil || len(preview.Members) != 0 {
		t.Fatalf("SECURITY VIOLATION: outsider preview exposed match state: %+v err=%v", preview, err)
	}

	// Competitive participating host cannot reveal early before question timeout!
	if _, err := svc.RevealQuestion(ctx, host, roomID, created.MemberToken); err == nil {
		t.Fatal("expected participating host in speed_race to be blocked from premature reveal")
	}

	// Host answers wrong; Player Two answers right -> auto-reveal triggers immediately because EarlyCloseOnAllSubmit=true.
	clk.Advance(time.Second)
	if _, err := svc.SubmitAnswer(ctx, host, roomID, created.MemberToken, room.SubmitRoomAnswerInput{
		QuestionID:     started.CurrentQuestion.ID,
		IdempotencyKey: "q1-host",
		Submission:     json.RawMessage(`{"selectedOptionId":"hcm"}`),
	}); err != nil {
		t.Fatalf("host submit: %v", err)
	}
	afterAll, err := svc.SubmitAnswer(ctx, nil, roomID, p2.MemberToken, room.SubmitRoomAnswerInput{
		QuestionID:     started.CurrentQuestion.ID,
		IdempotencyKey: "q1-p2",
		Submission:     json.RawMessage(`{"selectedOptionId":"hn"}`),
	})
	if err != nil {
		t.Fatalf("p2 submit: %v", err)
	}
	if afterAll.Session.RoundPhase != room.RoundPhaseQuestionEnded {
		t.Fatalf("expected early close auto-reveal -> question_ended, got %s", afterAll.Session.RoundPhase)
	}

	// Advance 3s -> TickDeadlines advances to Question 2.
	clk.Advance(3100 * time.Millisecond)
	if err := svc.TickDeadlines(ctx); err != nil {
		t.Fatalf("TickDeadlines advance Q2: %v", err)
	}
	snapQ2, err := svc.GetRoom(ctx, host, roomID.String(), created.MemberToken)
	if err != nil || snapQ2.Session.CurrentQuestionIndex != 1 {
		t.Fatalf("expected QuestionIndex=1 after 3s auto-advance, got idx=%d err=%v", snapQ2.Session.CurrentQuestionIndex, err)
	}

	// Finish early -> Result -> ResetRoom -> verify first sessionId result remains readable!
	finished, err := svc.FinishMatch(ctx, host, roomID, created.MemberToken)
	if err != nil || finished.Room.Status != room.RoomStatusCompleted {
		t.Fatalf("FinishMatch failed: %+v err=%v", finished.Room, err)
	}
	firstSessionID := finished.Session.ID

	if _, err := svc.ResetRoom(ctx, host, roomID, created.MemberToken); err != nil {
		t.Fatalf("ResetRoom: %v", err)
	}
	reloadedOld, err := svc.GetResult(ctx, host, roomID, created.MemberToken, &firstSessionID)
	if err != nil || reloadedOld.SessionID != firstSessionID || len(reloadedOld.Rankings) != 2 || reloadedOld.Rankings[0].MemberID != p2.Member.ID {
		t.Fatalf("expected preserved historical session result, got %+v err=%v", reloadedOld, err)
	}
}

func TestRoomService_ConsensusCoopMajorityDisconnectFailoverAndCaptainLock(t *testing.T) {
	svc, _, _, clk, broker, quizID, host := newTestRoomEnv(t)
	ctx := context.Background()

	// Create Captain-Lock / Majority-Vote team room with 1 survival life.
	created, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID: quizID,
		Mode:   room.ModeTeamCoop,
		Config: json.RawMessage(`{
			"rules":{"maxLives":1,"stopOnLastSurvivor":true,"questionTimeLimitSec":20},
			"teamConfig":{"teamAnswerPolicy":"consensus_coop","consensusRule":"majority_vote","coopTargetScore":100}
		}`),
	})
	if err != nil {
		t.Fatalf("CreateRoom team_coop: %v", err)
	}
	roomID := created.Room.Room.ID

	// Add 2 more players onto Đội Đỏ (total 3 on Red), 1 player on Đội Xanh.
	redTeamID := created.Room.Teams[0].ID
	blueTeamID := created.Room.Teams[1].ID

	p2Resp, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: created.Room.Room.Code, Nickname: "RedMate2"})
	if err != nil {
		t.Fatalf("join p2: %v", err)
	}
	if _, err := svc.ManageTeams(ctx, nil, roomID, p2Resp.MemberToken, room.ManageTeamsInput{Action: "join", TeamID: &redTeamID}); err != nil {
		t.Fatalf("p2 join red: %v", err)
	}
	p3Resp, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: created.Room.Room.Code, Nickname: "RedMate3"})
	if err != nil {
		t.Fatalf("join p3: %v", err)
	}
	if _, err := svc.ManageTeams(ctx, nil, roomID, p3Resp.MemberToken, room.ManageTeamsInput{Action: "join", TeamID: &redTeamID}); err != nil {
		t.Fatalf("p3 join red: %v", err)
	}
	p4Resp, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: created.Room.Room.Code, Nickname: "BlueSolo"})
	if err != nil {
		t.Fatalf("join p4: %v", err)
	}
	if _, err := svc.ManageTeams(ctx, nil, roomID, p4Resp.MemberToken, room.ManageTeamsInput{Action: "join", TeamID: &blueTeamID}); err != nil {
		t.Fatalf("p4 join blue: %v", err)
	}

	started, err := svc.StartMatch(ctx, host, roomID, created.MemberToken)
	if err != nil {
		t.Fatalf("StartMatch team_coop: %v", err)
	}
	q1ID := started.CurrentQuestion.ID

	// Host (Red Captain) drafts "hn" (1/3 = 33%, no majority).
	if _, err := svc.SubmitTeamDraft(ctx, host, roomID, created.MemberToken, room.SubmitTeamDraftInput{
		QuestionID: q1ID,
		Submission: json.RawMessage(`{"selectedOptionId":"hn"}`),
	}); err != nil {
		t.Fatalf("host draft: %v", err)
	}

	// Host (Captain) disconnects > 10s -> remaining Red teammates = 2 online!
	// Wait: also check P2 drafts "hn" (now 1 online draft out of 2 online players... wait let's see: Host disconnected so RedMate2 promotes to Acting Captain AND only P2+P3 online -> if P3 also offline or P2 drafts "hn", check acting captain promotion!).
	dropTS := clk.Now().UTC().Add(-12 * time.Second)
	broker.SetPresence(roomID, created.Member.ID, false, &dropTS, dropTS)
	if err := svc.TickDeadlines(ctx); err != nil {
		t.Fatalf("TickDeadlines captain failover: %v", err)
	}
	afterFailover, err := svc.GetRoom(ctx, nil, created.Room.Room.Code, p2Resp.MemberToken)
	if err != nil {
		t.Fatalf("GetRoom p2: %v", err)
	}
	if afterFailover.Teams[0].CaptainMemberID == nil || *afterFailover.Teams[0].CaptainMemberID != p2Resp.Member.ID {
		t.Fatalf("expected P2 to promote to acting captain after Captain offline >10s, got %+v", afterFailover.Teams[0].CaptainMemberID)
	}

	// BlueSolo picks WRONG answer (100% majority of 1 -> locks immediately) while P2 locks RIGHT answer via Acting Captain!
	if _, err := svc.LockTeamAnswer(ctx, nil, roomID, p2Resp.MemberToken, room.LockTeamAnswerInput{
		QuestionID: q1ID,
		Submission: json.RawMessage(`{"selectedOptionId":"hn"}`),
	}); err != nil {
		t.Fatalf("acting captain lock Red: %v", err)
	}
	afterBlue, err := svc.SubmitTeamDraft(ctx, nil, roomID, p4Resp.MemberToken, room.SubmitTeamDraftInput{
		QuestionID: q1ID,
		Submission: json.RawMessage(`{"selectedOptionId":"hcm"}`),
	})
	if err != nil {
		t.Fatalf("blue draft wrong: %v", err)
	}
	// Both teams locked -> early close triggers reveal -> Blue team had maxLives=1 -> Blue eliminated!
	if afterBlue.Session.RoundPhase != room.RoundPhaseQuestionEnded {
		t.Fatalf("expected both consensus teams locking to trigger reveal, got %s", afterBlue.Session.RoundPhase)
	}
	if afterBlue.Teams[1].Status != room.TeamStatusEliminated || afterBlue.Teams[1].RemainingLives != 0 {
		t.Fatalf("expected Blue team eliminated cleanly on wrong consensus answer, got %+v", afterBlue.Teams[1])
	}
	if afterBlue.Teams[0].Score <= 0 || afterBlue.Teams[0].Status != room.TeamStatusActive {
		t.Fatalf("expected Red team points and active status, got %+v", afterBlue.Teams[0])
	}
}

func TestRoomService_OneVsOneDisconnectForfeitAndLiveQuizUntimed(t *testing.T) {
	svc, _, _, clk, broker, quizID, host := newTestRoomEnv(t)
	ctx := context.Background()

	// 1. Test 1v1 Disconnect Forfeit even when trailer was behind on score!
	oneVsOne, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID: quizID,
		Mode:   room.ModeOneVsOne,
	})
	if err != nil {
		t.Fatalf("CreateRoom 1v1: %v", err)
	}
	rID := oneVsOne.Room.Room.ID
	opp, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: oneVsOne.Room.Room.Code, Nickname: "Challenger"})
	if err != nil {
		t.Fatalf("join 1v1 opponent: %v", err)
	}
	// 3rd player MUST receive ERR_ROOM_FULL.
	if _, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: oneVsOne.Room.Room.Code, Nickname: "Spectator"}); err == nil {
		t.Fatal("expected 3rd player rejected from 1v1 room")
	}

	started, err := svc.StartMatch(ctx, host, rID, oneVsOne.MemberToken)
	if err != nil {
		t.Fatalf("start 1v1: %v", err)
	}
	// Host leads by submitting Q1 correctly; Opponent didn't submit yet.
	if _, err := svc.SubmitAnswer(ctx, host, rID, oneVsOne.MemberToken, room.SubmitRoomAnswerInput{
		QuestionID:     started.CurrentQuestion.ID,
		IdempotencyKey: "1v1-host",
		Submission:     json.RawMessage(`{"selectedOptionId":"hn"}`),
	}); err != nil {
		t.Fatalf("host answer: %v", err)
	}
	// Now HOST disconnects for > 10s! Connected Opponent wins by forfeit even with 0 points!
	dropAt := clk.Now().UTC().Add(-11 * time.Second)
	broker.SetPresence(rID, oneVsOne.Member.ID, false, &dropAt, dropAt)
	if err := svc.TickDeadlines(ctx); err != nil {
		t.Fatalf("TickDeadlines 1v1 forfeit: %v", err)
	}
	res1v1, err := svc.GetResult(ctx, nil, rID, opp.MemberToken, nil)
	if err != nil {
		t.Fatalf("GetResult 1v1 forfeit: %v", err)
	}
	if res1v1.ForfeitedByMemberID == nil || *res1v1.ForfeitedByMemberID != oneVsOne.Member.ID {
		t.Fatalf("expected forfeitedByMemberId=%s, got %+v", oneVsOne.Member.ID, res1v1.ForfeitedByMemberID)
	}
	if res1v1.Rankings[0].MemberID != opp.Member.ID {
		t.Fatalf("expected connected opponent %s #1 by forfeit despite lower score, got %+v", opp.Member.ID, res1v1.Rankings)
	}

	// 2. Test Live Quiz untimed presenter + non-playing Host GetResult!
	liveCreated, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID: quizID,
		Mode:   room.ModeLiveQuiz,
		Config: json.RawMessage(`{"rules":{"questionTimeLimitSec":0}}`),
	})
	if err != nil {
		t.Fatalf("CreateRoom live_quiz: %v", err)
	}
	lID := liveCreated.Room.Room.ID
	student, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: liveCreated.Room.Room.Code, Nickname: "Student1"})
	if err != nil {
		t.Fatalf("join live_quiz: %v", err)
	}
	liveStart, err := svc.StartMatch(ctx, host, lID, liveCreated.MemberToken)
	if err != nil {
		t.Fatalf("StartMatch live_quiz: %v", err)
	}
	if liveStart.Session.QuestionDeadlineAt != nil {
		t.Fatalf("expected untimed live_quiz QuestionDeadlineAt=nil, got %v", liveStart.Session.QuestionDeadlineAt)
	}
	if _, err := svc.SubmitAnswer(ctx, nil, lID, student.MemberToken, room.SubmitRoomAnswerInput{
		QuestionID:     liveStart.CurrentQuestion.ID,
		IdempotencyKey: "lq-1",
		Submission:     json.RawMessage(`{"selectedOptionId":"hn"}`),
	}); err != nil {
		t.Fatalf("student answer: %v", err)
	}
	revealed, err := svc.RevealQuestion(ctx, host, lID, liveCreated.MemberToken)
	if err != nil || revealed.Session.RoundPhase != room.RoundPhaseQuestionEnded {
		t.Fatalf("RevealQuestion failed: %+v err=%v", revealed.Session, err)
	}
	// Passing 10s in live_quiz should NOT auto-advance because Host is connected!
	clk.Advance(10 * time.Second)
	if err := svc.TickDeadlines(ctx); err != nil {
		t.Fatalf("TickDeadlines live_quiz: %v", err)
	}
	stillEnded, _ := svc.GetRoom(ctx, host, lID.String(), liveCreated.MemberToken)
	if stillEnded.Session.CurrentQuestionIndex != 0 || stillEnded.Session.RoundPhase != room.RoundPhaseQuestionEnded {
		t.Fatalf("expected connected live_quiz host to gate advancement, got idx=%d phase=%s", stillEnded.Session.CurrentQuestionIndex, stillEnded.Session.RoundPhase)
	}
	if _, err := svc.FinishMatch(ctx, host, lID, liveCreated.MemberToken); err != nil {
		t.Fatalf("FinishMatch live_quiz: %v", err)
	}
	hostRes, err := svc.GetResult(ctx, host, lID, liveCreated.MemberToken, nil)
	if err != nil || hostRes.HostParticipates || len(hostRes.QuestionReviews[0].OptionCounts) == 0 {
		t.Fatalf("expected non-playing host result & option histogram cleanly, got %+v err=%v", hostRes, err)
	}
}

func TestRoomService_AggregateBattleAvgDenominatorAndCaptainLockNoAutoLock(t *testing.T) {
	svc, _, _, _, _, quizID, host := newTestRoomEnv(t)
	ctx := context.Background()

	// 1. aggregate_battle + avg divides over ALL non-eliminated team members (missing = 0).
	agg, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID: quizID,
		Mode:   room.ModeTeamCoop,
		Config: json.RawMessage(`{"teamConfig":{"teamAnswerPolicy":"aggregate_battle","teamAggregation":"avg"}}`),
	})
	if err != nil {
		t.Fatalf("CreateRoom aggregate_battle: %v", err)
	}
	rID := agg.Room.Room.ID
	redID := agg.Room.Teams[0].ID
	p2, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: agg.Room.Room.Code, Nickname: "RedMissing"})
	if err != nil {
		t.Fatalf("join p2: %v", err)
	}
	if _, err := svc.ManageTeams(ctx, nil, rID, p2.MemberToken, room.ManageTeamsInput{Action: "join", TeamID: &redID}); err != nil {
		t.Fatalf("p2 join red: %v", err)
	}
	started, err := svc.StartMatch(ctx, host, rID, agg.MemberToken)
	if err != nil {
		t.Fatalf("start aggregate_battle: %v", err)
	}
	// Host gets >=100 pts on Q1; p2 does NOT answer (missing = 0), force reveal by non-early question / finish or submit host only + host is participating -> use FinishMatch or timeout!
	if _, err := svc.SubmitAnswer(ctx, host, rID, agg.MemberToken, room.SubmitRoomAnswerInput{
		QuestionID:     started.CurrentQuestion.ID,
		IdempotencyKey: "agg-host-1",
		Submission:     json.RawMessage(`{"selectedOptionId":"hn"}`),
	}); err != nil {
		t.Fatalf("host submit: %v", err)
	}
	// Submit empty wrong/timeout via Reveal? Wait: hostParticipates=true forbids early reveal, so simulate p2 submitting wrong answer (0 pts): Host=150, p2=0 -> avg MUST be 75 (not 150!).
	afterP2, err := svc.SubmitAnswer(ctx, nil, rID, p2.MemberToken, room.SubmitRoomAnswerInput{
		QuestionID:     started.CurrentQuestion.ID,
		IdempotencyKey: "agg-p2-1",
		Submission:     json.RawMessage(`{"selectedOptionId":"hcm"}`),
	})
	if err != nil {
		t.Fatalf("p2 wrong submit: %v", err)
	}
	if len(afterP2.TeamLeaderboard) == 0 || len(afterP2.Leaderboard) == 0 || afterP2.Leaderboard[0].Score <= 0 ||
		(afterP2.Teams[0].Score != afterP2.Leaderboard[0].Score/2 && afterP2.Teams[0].Score != (afterP2.Leaderboard[0].Score+1)/2) {
		t.Fatalf("expected avg team score to divide across both active members, teamScore=%d hostScore=%d", afterP2.Teams[0].Score, afterP2.Leaderboard[0].Score)
	}

	// 2. captain_lock MUST NOT auto-lock even at 100% draft consensus!
	capRoom, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID: quizID,
		Mode:   room.ModeTeamCoop,
		Config: json.RawMessage(`{"teamConfig":{"teamAnswerPolicy":"consensus_coop","consensusRule":"captain_lock"}}`),
	})
	if err != nil {
		t.Fatalf("CreateRoom captain_lock: %v", err)
	}
	cID := capRoom.Room.Room.ID
	blueID := capRoom.Room.Teams[1].ID
	mate, _ := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: capRoom.Room.Room.Code, Nickname: "Blue1"})
	_, _ = svc.ManageTeams(ctx, nil, cID, mate.MemberToken, room.ManageTeamsInput{Action: "join", TeamID: &blueID})
	cStart, err := svc.StartMatch(ctx, host, cID, capRoom.MemberToken)
	if err != nil {
		t.Fatalf("StartMatch captain_lock: %v", err)
	}
	// Non-captain teammate reaches 100% of online team drafts -> MUST remain question_active until Captain locks!
	afterDraft, err := svc.SubmitTeamDraft(ctx, nil, cID, mate.MemberToken, room.SubmitTeamDraftInput{
		QuestionID: cStart.CurrentQuestion.ID,
		Submission: json.RawMessage(`{"selectedOptionId":"hn"}`),
	})
	if err != nil || afterDraft.Session.RoundPhase != room.RoundPhaseQuestionActive {
		t.Fatalf("captain_lock must disable >50%% auto-lock, got phase=%v err=%v", afterDraft.Session.RoundPhase, err)
	}
	// Host (Red Captain) draft + lock; Blue Captain (`mate`) lock -> question ends cleanly!
	if _, err := svc.LockTeamAnswer(ctx, host, cID, capRoom.MemberToken, room.LockTeamAnswerInput{
		QuestionID: cStart.CurrentQuestion.ID,
		Submission: json.RawMessage(`{"selectedOptionId":"hn"}`),
	}); err != nil {
		t.Fatalf("host lock red: %v", err)
	}
	afterCapLock, err := svc.LockTeamAnswer(ctx, nil, cID, mate.MemberToken, room.LockTeamAnswerInput{
		QuestionID: cStart.CurrentQuestion.ID,
	})
	if err != nil || afterCapLock.Session.RoundPhase != room.RoundPhaseQuestionEnded {
		t.Fatalf("expected captain_lock to resolve once captains lock, got %+v err=%v", afterCapLock.Session, err)
	}
}

func TestRoomService_AuditRegressions_ResultGuard_LiveQuiz30sPacing_1v1Referee_ConsensusFilter_OnGameEnd(t *testing.T) {
	svc, _, _, clk, broker, quizID, host := newTestRoomEnv(t)
	ctx := context.Background()

	// 1. Mid-match GET /result MUST fail cleanly (never leak answerSchema/explanation).
	live, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID: quizID,
		Mode:   room.ModeLiveQuiz,
		Config: json.RawMessage(`{"rules":{"questionTimeLimitSec":0,"revealTiming":"on_game_end"}}`),
	})
	if err != nil {
		t.Fatalf("CreateRoom live_quiz: %v", err)
	}
	lID := live.Room.Room.ID
	student, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: live.Room.Room.Code, Nickname: "Pupil"})
	if err != nil {
		t.Fatalf("join live_quiz: %v", err)
	}
	if _, err := svc.StartMatch(ctx, host, lID, live.MemberToken); err != nil {
		t.Fatalf("StartMatch live_quiz: %v", err)
	}
	if _, err := svc.GetResult(ctx, nil, lID, student.MemberToken, nil); err == nil {
		t.Fatal("SECURITY VIOLATION: mid-match GetResult must fail cleanly instead of returning answer keys")
	}

	// Reveal Q1 with on_game_end: AnswerSchema & Explanation MUST be withheld during match!
	revSnap, err := svc.RevealQuestion(ctx, host, lID, live.MemberToken)
	if err != nil || revSnap.LastReveal == nil {
		t.Fatalf("RevealQuestion on_game_end: %v", err)
	}
	if len(revSnap.LastReveal.AnswerSchema) > 0 || revSnap.LastReveal.Explanation != "" {
		t.Fatalf("SECURITY VIOLATION: on_game_end leaked answer key mid-match: %+v", revSnap.LastReveal)
	}
	// Reset QuestionEndedAt cleanly to active Q2 and simulate Host offline > 30s -> must NOT blitz Q2 immediately!
	if _, err := svc.NextQuestion(ctx, host, lID, live.MemberToken); err != nil {
		t.Fatalf("NextQuestion to Q2: %v", err)
	}
	// Host dropped 40s ago, whereas Q2 JUST started at clk.Now() -> must wait full 30s on Q2 before auto-reveal!
	dropAt := clk.Now().UTC().Add(-40 * time.Second)
	broker.SetPresence(lID, live.Member.ID, false, &dropAt, dropAt)
	if err := svc.TickDeadlines(ctx); err != nil {
		t.Fatalf("TickDeadlines Q2 immediate: %v", err)
	}
	q2Check, _ := svc.GetRoom(ctx, nil, live.Room.Room.Code, student.MemberToken)
	if q2Check.Session.RoundPhase != room.RoundPhaseQuestionActive || q2Check.Session.CurrentQuestionIndex != 1 {
		t.Fatalf("live_quiz offline host blitzed Q2 immediately, got phase=%s idx=%d", q2Check.Session.RoundPhase, q2Check.Session.CurrentQuestionIndex)
	}
	clk.Advance(31 * time.Second)
	if err := svc.TickDeadlines(ctx); err != nil {
		t.Fatalf("TickDeadlines Q2 after 31s: %v", err)
	}
	q2Rev, _ := svc.GetRoom(ctx, nil, live.Room.Room.Code, student.MemberToken)
	if q2Rev.Session.RoundPhase != room.RoundPhaseQuestionEnded || q2Rev.Session.CurrentQuestionIndex != 1 {
		t.Fatalf("expected Q2 auto-reveal after 30s offline stall, got phase=%s idx=%d", q2Rev.Session.RoundPhase, q2Rev.Session.CurrentQuestionIndex)
	}
	// Immediately 1s later during Q2 reveal, must still pause full 30s before advancing!
	clk.Advance(2 * time.Second)
	_ = svc.TickDeadlines(ctx)
	q2Pause, _ := svc.GetRoom(ctx, nil, live.Room.Room.Code, student.MemberToken)
	if q2Pause.Session.RoundPhase != room.RoundPhaseQuestionEnded {
		t.Fatalf("expected Q2 reveal pause not to advance early, got %+v", q2Pause.Session)
	}

	// 2. Non-playing Host in 1v1 (hostParticipates: false) MUST allow 2 contestants to join & start!
	hpFalse := false
	duel, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID:           quizID,
		Mode:             room.ModeOneVsOne,
		HostParticipates: &hpFalse,
	})
	if err != nil {
		t.Fatalf("CreateRoom 1v1 referee: %v", err)
	}
	c1, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: duel.Room.Room.Code, Nickname: "FighterA"})
	if err != nil {
		t.Fatalf("1v1 contestant 1 failed: %v", err)
	}
	c2, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: duel.Room.Room.Code, Nickname: "FighterB"})
	if err != nil {
		t.Fatalf("1v1 contestant 2 failed with non-playing host: %v", err)
	}
	if _, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: duel.Room.Room.Code, Nickname: "Extra"}); err == nil {
		t.Fatal("expected 3rd contestant blocked in 1v1 referee room")
	}
	if _, err := svc.StartMatch(ctx, host, duel.Room.Room.ID, duel.MemberToken); err != nil {
		t.Fatalf("StartMatch 1v1 referee failed: %v", err)
	}
	_ = c1
	_ = c2

	// 3. Consensus offline stale draft MUST NOT inflate numerator of >50% majority after teammate drops >10s!
	cons, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID: quizID,
		Mode:   room.ModeTeamCoop,
		Config: json.RawMessage(`{"rules":{"questionTimeLimitSec":20},"teamConfig":{"teamAnswerPolicy":"consensus_coop","consensusRule":"majority_vote"}}`),
	})
	if err != nil {
		t.Fatalf("CreateRoom consensus filter: %v", err)
	}
	cRoomID := cons.Room.Room.ID
	redID := cons.Room.Teams[0].ID
	blueID := cons.Room.Teams[1].ID
	r2, _ := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: cons.Room.Room.Code, Nickname: "Red2"})
	_, _ = svc.ManageTeams(ctx, nil, cRoomID, r2.MemberToken, room.ManageTeamsInput{Action: "join", TeamID: &redID})
	r3, _ := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: cons.Room.Room.Code, Nickname: "Red3"})
	_, _ = svc.ManageTeams(ctx, nil, cRoomID, r3.MemberToken, room.ManageTeamsInput{Action: "join", TeamID: &redID})
	b1, _ := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: cons.Room.Room.Code, Nickname: "Blue1"})
	_, _ = svc.ManageTeams(ctx, nil, cRoomID, b1.MemberToken, room.ManageTeamsInput{Action: "join", TeamID: &blueID})

	cStarted, err := svc.StartMatch(ctx, host, cRoomID, cons.MemberToken)
	if err != nil {
		t.Fatalf("StartMatch consensus filter: %v", err)
	}
	// r2 drafts "hcm" (1/3 online), then r2 disconnects >10s! r2's stale draft MUST NOT count!
	if _, err := svc.SubmitTeamDraft(ctx, nil, cRoomID, r2.MemberToken, room.SubmitTeamDraftInput{
		QuestionID: cStarted.CurrentQuestion.ID,
		Submission: json.RawMessage(`{"selectedOptionId":"hcm"}`),
	}); err != nil {
		t.Fatalf("r2 draft: %v", err)
	}
	r2Drop := clk.Now().UTC().Add(-15 * time.Second)
	broker.SetPresence(cRoomID, r2.Member.ID, false, &r2Drop, r2Drop)
	// Host drafts "hn" (1/2 online); r3 has not voted yet -> must NOT auto-lock "hcm" from r2!
	if _, err := svc.SubmitTeamDraft(ctx, host, cRoomID, cons.MemberToken, room.SubmitTeamDraftInput{
		QuestionID: cStarted.CurrentQuestion.ID,
		Submission: json.RawMessage(`{"selectedOptionId":"hn"}`),
	}); err != nil {
		t.Fatalf("host draft: %v", err)
	}
	// Run TickDeadlines -> shrunk online denominator (Host + r3 = 2): r2's offline draft is excluded so "hcm" count=0!
	if err := svc.TickDeadlines(ctx); err != nil {
		t.Fatalf("TickDeadlines consensus filter: %v", err)
	}
	snapAfterFilter, _ := svc.GetRoom(ctx, host, cons.Room.Room.Code, cons.MemberToken)
	if snapAfterFilter.Teams[0].Score != 0 {
		t.Fatalf("offline teammate's stale draft falsely scored/locked team answer: %+v", snapAfterFilter.Teams[0])
	}
}

func TestHybridLANWANGates_AndDowngradeGuard(t *testing.T) {
	svc, _, sys, _, _, hub, quizID, host := newTestRoomEnvWithHub(t)
	sys.net = contracts.NetworkInfo{
		NetworkMode:   config.NetworkModeHybrid,
		JoinBaseURL:   "https://quiz.cobham.dev",
		WANEnabled:    true,
		LANBaseURL:    "http://192.168.1.50",
		PublicBaseURL: "https://quiz.cobham.dev",
		HostIP:        "192.168.1.50",
		Port:          80,
	}
	lanCtx := httpx.ContextWithNetInfo(context.Background(), httpx.RequestNetInfo{ClientIP: "192.168.1.50", IsPrivateLAN: true})
	wanCtx := httpx.ContextWithNetInfo(context.Background(), httpx.RequestNetInfo{ClientIP: "203.0.113.5", IsPrivateLAN: false})

	assertCode := func(err error, wantCode string) {
		t.Helper()
		var ae *apperr.AppError
		if !errors.As(err, &ae) || ae.Code != wantCode {
			t.Fatalf("expected error %s, got %v", wantCode, err)
		}
	}

	// 1. Default in hybrid is LAN-only; WAN host cannot create LAN-only room.
	if _, err := svc.CreateRoom(wanCtx, host, room.CreateRoomInput{QuizID: quizID, Mode: room.ModeSpeedRace}); err == nil {
		t.Fatal("expected WAN host creating LAN-only room to fail")
	} else {
		assertCode(err, apperr.ErrRoomLANOnly)
	}

	lanRoom, err := svc.CreateRoom(lanCtx, host, room.CreateRoomInput{QuizID: quizID, Mode: room.ModeSpeedRace})
	if err != nil {
		t.Fatalf("CreateRoom lan in hybrid: %v", err)
	}
	if lanRoom.Room.Room.NetworkMode != room.NetworkModeLAN || lanRoom.Room.NetworkInfo.LANJoinURL != "http://192.168.1.50/rooms/"+lanRoom.Room.Room.Code {
		t.Fatalf("unexpected lan room network info: %+v", lanRoom.Room.NetworkInfo)
	}

	// WAN clients cannot preview, join, list, or leave LAN room.
	if _, err := svc.GetRoom(wanCtx, nil, lanRoom.Room.Room.Code, ""); err == nil {
		t.Fatal("expected WAN GetRoom blocked on LAN room")
	} else {
		assertCode(err, apperr.ErrRoomLANOnly)
	}
	if _, err := svc.JoinRoom(wanCtx, nil, room.JoinRoomInput{Code: lanRoom.Room.Room.Code, Nickname: "WanSpy"}); err == nil {
		t.Fatal("expected WAN JoinRoom blocked on LAN room")
	} else {
		assertCode(err, apperr.ErrRoomLANOnly)
	}

	// 2. Host toggles waiting room to public (WAN+LAN enabled), WAN guest joins, 1b blocks downgrade until kicked!
	pubMode := room.NetworkModePublic
	updated, err := svc.UpdateRoom(lanCtx, host, lanRoom.Room.Room.ID, room.UpdateRoomInput{NetworkMode: &pubMode})
	if err != nil {
		t.Fatalf("UpdateRoom lan -> public failed: %v", err)
	}
	if updated.NetworkInfo.PublicJoinURL != "https://quiz.cobham.dev/rooms/"+lanRoom.Room.Room.Code ||
		updated.NetworkInfo.LANJoinURL != "http://192.168.1.50/rooms/"+lanRoom.Room.Room.Code {
		t.Fatalf("expected dual WAN/LAN QR URLs on public room, got %+v", updated.NetworkInfo)
	}

	wanGuest, err := svc.JoinRoom(wanCtx, nil, room.JoinRoomInput{Code: lanRoom.Room.Room.Code, Nickname: "WanGuest"})
	if err != nil {
		t.Fatalf("WAN JoinRoom on public room failed: %v", err)
	}
	lanMode := room.NetworkModeLAN
	if _, err := svc.UpdateRoom(lanCtx, host, lanRoom.Room.Room.ID, room.UpdateRoomInput{NetworkMode: &lanMode}); err == nil {
		t.Fatal("expected 1b conflict when downgrading public -> lan with active WAN member")
	} else {
		assertCode(err, apperr.ErrRoomHasWANMembers)
	}

	// Once WAN member is kicked (and no non-LAN sockets in hub), downgrade succeeds!
	if _, err := svc.KickMember(lanCtx, host, lanRoom.Room.Room.ID, wanGuest.Member.ID); err != nil {
		t.Fatalf("KickMember failed: %v", err)
	}
	if hub.HasNonLANClient(lanRoom.Room.Room.ID) {
		t.Fatal("expected zero non-LAN sockets after member removal")
	}
	if downgraded, err := svc.UpdateRoom(lanCtx, host, lanRoom.Room.Room.ID, room.UpdateRoomInput{NetworkMode: &lanMode}); err != nil || downgraded.Room.NetworkMode != room.NetworkModeLAN {
		t.Fatalf("expected downgrade public -> lan to succeed after kicking WAN member, err=%v", err)
	}

	// 3. Strict public mode rejects networkMode="lan".
	sys.net = contracts.NetworkInfo{
		NetworkMode:   config.NetworkModePublic,
		JoinBaseURL:   "https://quiz.cobham.dev",
		WANEnabled:    true,
		PublicBaseURL: "https://quiz.cobham.dev",
	}
	if _, err := svc.CreateRoom(lanCtx, host, room.CreateRoomInput{
		QuizID:      quizID,
		Mode:        room.ModeSpeedRace,
		NetworkMode: room.NetworkModeLAN,
	}); err == nil {
		t.Fatal("expected strict public runtime to reject networkMode=lan")
	} else {
		assertCode(err, apperr.ErrValidation)
	}
}

func TestAdminAllowWanToggle_CreateGateOnly(t *testing.T) {
	svc, _, sys, _, _, _, quizID, host := newTestRoomEnvWithHub(t)
	sys.net = contracts.NetworkInfo{
		NetworkMode:   config.NetworkModeHybrid,
		JoinBaseURL:   "https://quiz.cobham.dev",
		WANEnabled:    true,
		LANBaseURL:    "http://192.168.1.50",
		PublicBaseURL: "https://quiz.cobham.dev",
	}
	lanCtx := httpx.ContextWithNetInfo(context.Background(), httpx.RequestNetInfo{ClientIP: "192.168.1.50", IsPrivateLAN: true})
	wanCtx := httpx.ContextWithNetInfo(context.Background(), httpx.RequestNetInfo{ClientIP: "203.0.113.5", IsPrivateLAN: false})

	assertCode := func(err error, wantCode string) {
		t.Helper()
		var ae *apperr.AppError
		if !errors.As(err, &ae) || ae.Code != wantCode {
			t.Fatalf("expected %s, got %v", wantCode, err)
		}
	}

	// Open a public room BEFORE admin turns off allow_wan_rooms.
	pubCreated, err := svc.CreateRoom(lanCtx, host, room.CreateRoomInput{
		QuizID:      quizID,
		Mode:        room.ModeSpeedRace,
		NetworkMode: room.NetworkModePublic,
	})
	if err != nil {
		t.Fatalf("CreateRoom public before toggle failed: %v", err)
	}
	lanCreated, err := svc.CreateRoom(lanCtx, host, room.CreateRoomInput{
		QuizID:      quizID,
		Mode:        room.ModeSpeedRace,
		NetworkMode: room.NetworkModeLAN,
	})
	if err != nil {
		t.Fatalf("CreateRoom lan failed: %v", err)
	}

	// Admin flips allow_wan_rooms = false: blocks NEW public rooms and lan -> public upgrade, while pre-existing public room still works!
	sys.policy.AllowWanRooms = false
	if _, err := svc.CreateRoom(lanCtx, host, room.CreateRoomInput{
		QuizID:      quizID,
		Mode:        room.ModeSpeedRace,
		NetworkMode: room.NetworkModePublic,
	}); err == nil {
		t.Fatal("expected new public room rejected when AllowWanRooms=false")
	} else {
		assertCode(err, apperr.ErrRoomWANDisabled)
	}

	pubMode := room.NetworkModePublic
	if _, err := svc.UpdateRoom(lanCtx, host, lanCreated.Room.Room.ID, room.UpdateRoomInput{NetworkMode: &pubMode}); err == nil {
		t.Fatal("expected lan -> public upgrade rejected when AllowWanRooms=false")
	} else {
		assertCode(err, apperr.ErrRoomWANDisabled)
	}

	dir, err := svc.ListOpenRooms(wanCtx, nil, room.RoomDirectoryFilter{Limit: 10})
	if err != nil || len(dir.Items) != 1 || dir.Items[0].Code != pubCreated.Room.Room.Code {
		t.Fatalf("expected existing public room still visible on WAN when AllowWanRooms=false, got err=%v dir=%+v", err, dir)
	}
	if _, err := svc.JoinRoom(wanCtx, nil, room.JoinRoomInput{Code: pubCreated.Room.Room.Code, Nickname: "LateWan"}); err != nil {
		t.Fatalf("expected existing public room still joinable from WAN when AllowWanRooms=false: %v", err)
	}
}

type postCommitCheckRepo struct {
	*memRoomRepo
	onMutateDone func(roomID uuid.UUID, st room.HotRoomState)
}

func (r *postCommitCheckRepo) MutateRoom(ctx context.Context, roomID uuid.UUID, fn func(state *room.HotRoomState) (*room.RoomMutationPlan, error)) (room.HotRoomState, error) {
	st, err := r.memRoomRepo.MutateRoom(ctx, roomID, fn)
	if err == nil && r.onMutateDone != nil {
		r.onMutateDone(roomID, st)
	}
	return st, err
}

func TestJoinRoom_SetsNetworkClassBeforeMutateRoomReturns(t *testing.T) {
	hostUserID := uuid.New()
	quizID := uuid.New()
	loader := &memQuizLoader{quizzes: map[uuid.UUID]contracts.QuizSource{
		quizID: {
			ID:         quizID,
			OwnerID:    &hostUserID,
			Title:      "Race Quiz",
			Visibility: "public",
			Status:     "published",
			Questions: []contracts.QuizQuestionSource{{
				ID:           uuid.New(),
				TopicTitle:   "H",
				Type:         contracts.QuestionTypeSingleChoice,
				Content:      json.RawMessage(`{"text":"Q","options":[{"id":"a","text":"A"},{"id":"b","text":"B"}]}`),
				AnswerSchema: json.RawMessage(`{"correctOptionId":"a"}`),
				Settings:     contracts.QuestionSettings{Difficulty: "easy", BasePoints: 100, TimeLimit: 20},
			}},
		},
	}}
	innerRepo := newMemRoomRepo()
	innerRepo.roles[hostUserID] = contracts.RoleCreator
	hub := room.NewWSHub(nil)
	broker := room.NewRealtimeBroker(nil, hub, nil)
	sys := &stubSystemProvider{
		policy: contracts.DefaultAccessPolicy(),
		net: contracts.NetworkInfo{
			NetworkMode:   config.NetworkModeHybrid,
			JoinBaseURL:   "https://quiz.cobham.dev",
			WANEnabled:    true,
			LANBaseURL:    "http://192.168.1.50",
			PublicBaseURL: "https://quiz.cobham.dev",
		},
	}
	clk := clock.NewFixed(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))

	var wanCheckedOnJoinCommit bool
	repo := &postCommitCheckRepo{
		memRoomRepo: innerRepo,
		onMutateDone: func(roomID uuid.UUID, st room.HotRoomState) {
			if len(st.Members) >= 2 {
				broker.EnrichMembers(roomID, st.Members)
				for _, m := range st.Members {
					if m.Status == room.MemberStatusActive && m.DisplayName == "RaceWAN" {
						wanCheckedOnJoinCommit = true
						if m.IsPrivateLAN() {
							t.Fatalf("expected WAN member's IsPrivateLAN()=false immediately upon MutateRoom commit")
						}
					}
				}
			}
		},
	}
	svc := room.NewService(repo, loader, question.NewDefaultRegistry(), sys, broker, hub, clk)
	host := &contracts.Principal{UserID: hostUserID, Username: "hostmaster", Role: contracts.RoleCreator}
	lanCtx := httpx.ContextWithNetInfo(context.Background(), httpx.RequestNetInfo{ClientIP: "192.168.1.50", IsPrivateLAN: true})
	wanCtx := httpx.ContextWithNetInfo(context.Background(), httpx.RequestNetInfo{ClientIP: "203.0.113.7", IsPrivateLAN: false})

	created, err := svc.CreateRoom(lanCtx, host, room.CreateRoomInput{QuizID: quizID, Mode: room.ModeSpeedRace, NetworkMode: room.NetworkModePublic})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	if _, err := svc.JoinRoom(wanCtx, nil, room.JoinRoomInput{Code: created.Room.Room.Code, Nickname: "RaceWAN"}); err != nil {
		t.Fatalf("JoinRoom WAN: %v", err)
	}
	if !wanCheckedOnJoinCommit {
		t.Fatal("expected MutateRoom hook to inspect committed RaceWAN member")
	}
}

func TestRoomSessionSnapshot_NeverLeaksShuffleSeed(t *testing.T) {
	svc, _, _, _, _, quizID, host := newTestRoomEnv(t)
	ctx := context.Background()

	created, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID: quizID,
		Mode:   room.ModeSpeedRace,
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	if _, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: created.Room.Room.Code, Nickname: "P2"}); err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}
	started, err := svc.StartMatch(ctx, host, created.Room.Room.ID, created.MemberToken)
	if err != nil {
		t.Fatalf("StartMatch: %v", err)
	}
	raw, err := json.Marshal(started)
	if err != nil {
		t.Fatalf("Marshal snapshot: %v", err)
	}
	if strings.Contains(string(raw), "shuffleSeed") {
		t.Fatalf("SECURITY VIOLATION: RoomSessionRecord leaked shuffleSeed in snapshot JSON: %s", string(raw))
	}
}

func TestAnswerEndpoints_Return409OnExpiredAndEliminated(t *testing.T) {
	svc, _, _, clk, _, quizID, host := newTestRoomEnv(t)
	ctx := context.Background()

	// 1. Expired deadline on speed_race SubmitAnswer -> 409 ERR_QUESTION_EXPIRED.
	cfgRaw, _ := json.Marshal(map[string]any{"rules": map[string]any{"questionTimeLimitSec": 10}})
	race, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID: quizID,
		Mode:   room.ModeSpeedRace,
		Config: cfgRaw,
	})
	if err != nil {
		t.Fatalf("CreateRoom race: %v", err)
	}
	p2, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: race.Room.Room.Code, Nickname: "Slow"})
	if err != nil {
		t.Fatalf("JoinRoom slow: %v", err)
	}
	started, err := svc.StartMatch(ctx, host, race.Room.Room.ID, race.MemberToken)
	if err != nil {
		t.Fatalf("StartMatch race: %v", err)
	}
	clk.Advance(11 * time.Second)
	_, ansErr := svc.SubmitAnswer(ctx, nil, race.Room.Room.ID, p2.MemberToken, room.SubmitRoomAnswerInput{
		QuestionID:     started.CurrentQuestion.ID,
		IdempotencyKey: "late-1",
		Submission:     json.RawMessage(`{"selectedOptionId":"hn"}`),
	})
	if appErr := apperr.FromError(ansErr); appErr == nil || appErr.Code != apperr.ErrQuestionExpired || appErr.HTTPStatus != http.StatusConflict {
		t.Fatalf("expected 409 ERR_QUESTION_EXPIRED on expired SubmitAnswer, got %+v", appErr)
	}

	// 2. team_coop expired deadline + eliminated team both return 409 on team-draft and team-lock.
	teamCfg, _ := json.Marshal(map[string]any{
		"rules": map[string]any{
			"maxLives":             1,
			"questionTimeLimitSec": 10,
		},
		"teamConfig": map[string]any{
			"teamAnswerPolicy": room.TeamPolicyConsensusCoop,
			"consensusRule":    room.ConsensusCaptainLock,
		},
	})
	coop, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID: quizID,
		Mode:   room.ModeTeamCoop,
		Config: teamCfg,
	})
	if err != nil {
		t.Fatalf("CreateRoom team_coop: %v", err)
	}
	cID := coop.Room.Room.ID
	rID := coop.Room.Teams[0].ID
	bID := coop.Room.Teams[1].ID
	if _, err := svc.ManageTeams(ctx, host, cID, coop.MemberToken, room.ManageTeamsInput{Action: "join", TeamID: &rID}); err != nil {
		t.Fatalf("host select Red: %v", err)
	}
	bluePlayer, err := svc.JoinRoom(ctx, nil, room.JoinRoomInput{Code: coop.Room.Room.Code, Nickname: "Blue1"})
	if err != nil {
		t.Fatalf("join Blue1: %v", err)
	}
	if _, err := svc.ManageTeams(ctx, nil, cID, bluePlayer.MemberToken, room.ManageTeamsInput{Action: "join", TeamID: &bID}); err != nil {
		t.Fatalf("Blue1 select Blue: %v", err)
	}
	coopStarted, err := svc.StartMatch(ctx, host, cID, coop.MemberToken)
	if err != nil {
		t.Fatalf("StartMatch coop: %v", err)
	}

	// Blue eliminates on Q1, advances to Q2 via 3s TickDeadlines, then eliminated Blue gets 409 ERR_PLAYER_ELIMINATED on draft & lock!
	if _, err := svc.LockTeamAnswer(ctx, nil, cID, bluePlayer.MemberToken, room.LockTeamAnswerInput{
		QuestionID: coopStarted.CurrentQuestion.ID,
		Submission: json.RawMessage(`{"selectedOptionId":"hcm"}`),
	}); err != nil {
		t.Fatalf("Blue lock wrong: %v", err)
	}
	if _, err := svc.LockTeamAnswer(ctx, host, cID, coop.MemberToken, room.LockTeamAnswerInput{
		QuestionID: coopStarted.CurrentQuestion.ID,
		Submission: json.RawMessage(`{"selectedOptionId":"hn"}`),
	}); err != nil {
		t.Fatalf("Red lock right: %v", err)
	}
	clk.Advance(3100 * time.Millisecond)
	if err := svc.TickDeadlines(ctx); err != nil {
		t.Fatalf("TickDeadlines advance Q2: %v", err)
	}
	q2Snap, err := svc.GetRoom(ctx, host, cID.String(), coop.MemberToken)
	if err != nil || q2Snap.CurrentQuestion == nil {
		t.Fatalf("GetRoom Q2: err=%v snap=%+v", err, q2Snap)
	}
	_, draftElimErr := svc.SubmitTeamDraft(ctx, nil, cID, bluePlayer.MemberToken, room.SubmitTeamDraftInput{
		QuestionID: q2Snap.CurrentQuestion.ID,
		Submission: json.RawMessage(`{"selectedOptionId":"b"}`),
	})
	if appErr := apperr.FromError(draftElimErr); appErr == nil || appErr.Code != apperr.ErrPlayerEliminated || appErr.HTTPStatus != http.StatusConflict {
		t.Fatalf("expected 409 ERR_PLAYER_ELIMINATED on SubmitTeamDraft, got %+v", appErr)
	}
	_, lockElimErr := svc.LockTeamAnswer(ctx, nil, cID, bluePlayer.MemberToken, room.LockTeamAnswerInput{
		QuestionID: q2Snap.CurrentQuestion.ID,
		Submission: json.RawMessage(`{"selectedOptionId":"b"}`),
	})
	if appErr := apperr.FromError(lockElimErr); appErr == nil || appErr.Code != apperr.ErrPlayerEliminated || appErr.HTTPStatus != http.StatusConflict {
		t.Fatalf("expected 409 ERR_PLAYER_ELIMINATED on LockTeamAnswer, got %+v", appErr)
	}

	// Active Red after Q2 expiration gets 409 ERR_QUESTION_EXPIRED on draft and lock.
	clk.Advance(11 * time.Second)
	_, draftExpErr := svc.SubmitTeamDraft(ctx, host, cID, coop.MemberToken, room.SubmitTeamDraftInput{
		QuestionID: q2Snap.CurrentQuestion.ID,
		Submission: json.RawMessage(`{"selectedOptionId":"b"}`),
	})
	if appErr := apperr.FromError(draftExpErr); appErr == nil || appErr.Code != apperr.ErrQuestionExpired || appErr.HTTPStatus != http.StatusConflict {
		t.Fatalf("expected 409 ERR_QUESTION_EXPIRED on SubmitTeamDraft, got %+v", appErr)
	}
	_, lockExpErr := svc.LockTeamAnswer(ctx, host, cID, coop.MemberToken, room.LockTeamAnswerInput{
		QuestionID: q2Snap.CurrentQuestion.ID,
		Submission: json.RawMessage(`{"selectedOptionId":"b"}`),
	})
	if appErr := apperr.FromError(lockExpErr); appErr == nil || appErr.Code != apperr.ErrQuestionExpired || appErr.HTTPStatus != http.StatusConflict {
		t.Fatalf("expected 409 ERR_QUESTION_EXPIRED on LockTeamAnswer, got %+v", appErr)
	}
}

func TestSendTeamSignal_NormalizesLegacyAndCanonical(t *testing.T) {
	svc, _, _, _, _, hub, quizID, host := newTestRoomEnvWithHub(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	coop, err := svc.CreateRoom(ctx, host, room.CreateRoomInput{
		QuizID: quizID,
		Mode:   room.ModeTeamCoop,
	})
	if err != nil {
		t.Fatalf("CreateRoom coop: %v", err)
	}
	cID := coop.Room.Room.ID
	rID := coop.Room.Teams[0].ID
	if _, err := svc.ManageTeams(ctx, host, cID, coop.MemberToken, room.ManageTeamsInput{Action: "join", TeamID: &rID}); err != nil {
		t.Fatalf("SelectTeam: %v", err)
	}

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, upErr := upgrader.Upgrade(w, r, nil)
		if upErr != nil {
			return
		}
		client := hub.Register(conn, cID, coop.Member.ID, &rID, room.MemberRoleHost)
		client.RunPumps(ctx, nil, nil, nil)
	}))
	defer srv.Close()

	wsConn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	defer func() { _ = wsConn.Close() }()

	if err := svc.SendTeamSignal(ctx, host, cID, coop.MemberToken, contracts.TeamSignalSure); err != nil {
		t.Fatalf("expected canonical TeamSignalSure to succeed, got %v", err)
	}
	if err := svc.SendTeamSignal(ctx, host, cID, coop.MemberToken, "Chắc chắn"); err != nil {
		t.Fatalf("expected legacy Vietnamese signal alias to normalize and succeed, got %v", err)
	}

	readSignal := func() string {
		_ = wsConn.SetReadDeadline(time.Now().Add(2 * time.Second))
		for {
			_, msg, rErr := wsConn.ReadMessage()
			if rErr != nil {
				t.Fatalf("read ws signal failed: %v", rErr)
			}
			var env struct {
				Event   string            `json:"event"`
				Payload map[string]string `json:"payload"`
			}
			if json.Unmarshal(msg, &env) == nil && env.Event == room.EventTeamSignal {
				return env.Payload["signal"]
			}
		}
	}
	if sig1 := readSignal(); sig1 != contracts.TeamSignalSure {
		t.Fatalf("expected canonical %q, got %q", contracts.TeamSignalSure, sig1)
	}
	if sig2 := readSignal(); sig2 != contracts.TeamSignalSure {
		t.Fatalf("expected legacy alias broadcast as canonical %q, got %q", contracts.TeamSignalSure, sig2)
	}

	if err := svc.SendTeamSignal(ctx, host, cID, coop.MemberToken, "invalid_signal"); err == nil {
		t.Fatalf("expected invalid signal to fail validation")
	} else if appErr := apperr.FromError(err); appErr.Code != apperr.ErrValidation {
		t.Fatalf("expected ERR_VALIDATION, got %+v", appErr)
	}
}

func TestRealtimeBroker_EvictExpiredCleansMemoryAfterTTL(t *testing.T) {
	hub := room.NewWSHub(nil)
	broker := room.NewRealtimeBroker(nil, hub, nil)
	ctx := context.Background()
	roomID := uuid.New()
	sessID := uuid.New()
	qID := uuid.New()
	mID := uuid.New()

	broker.SetState(ctx, room.HotRoomState{
		Room: room.RoomRecord{ID: roomID, Code: "EVICT1", Mode: room.ModeSpeedRace, Status: room.RoomStatusWaiting},
	})
	broker.SetTeamDraft(ctx, roomID, sessID, qID, room.TeamDraftEntry{
		MemberID: mID, TeamID: uuid.New(), DisplayName: "P1", CanonicalKey: "a",
	})
	broker.SaveReveal(roomID, sessID, 0, room.QuestionRevealPayload{QuestionID: qID})
	_ = broker.NextSequence(ctx, roomID)

	oldTime := time.Now().UTC().Add(-3 * time.Hour)
	broker.SetPresence(roomID, mID, false, &oldTime, oldTime)

	// Evict past the 2-hour TTL -> in-memory caches and disconnected presence vanish cleanly.
	broker.EvictExpired(time.Now().UTC().Add(3 * time.Hour))

	if _, ok := broker.GetState(ctx, roomID); ok {
		t.Fatal("expected expired hot room state to be evicted")
	}
	if drafts := broker.ListTeamDrafts(ctx, roomID, sessID, qID, uuid.Nil); len(drafts) != 0 {
		t.Fatalf("expected expired team drafts evicted, got %d", len(drafts))
	}
	if _, ok := broker.GetReveal(roomID, sessID, 0); ok {
		t.Fatal("expected expired reveal payload to be evicted")
	}
	members := []room.RoomMemberRecord{{ID: mID, Status: room.MemberStatusLeft}}
	broker.EnrichMembers(roomID, members)
	if members[0].DisconnectedAt != nil {
		t.Fatalf("expected stale disconnected presence evicted, got %+v", members[0].DisconnectedAt)
	}
}
