package room

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/quizplay"
)

// StartMatch snapshots quiz questions and transitions a waiting room into an active synchronized match.
func (s *Service) StartMatch(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string) (PublicRoomSnapshot, error) {
	regUserID := caller.RegisteredUUID()
	if regUserID == nil || caller == nil {
		return PublicRoomSnapshot{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}

	preState, err := s.repo.GetRoomState(ctx, roomID)
	if err != nil {
		return PublicRoomSnapshot{}, err
	}
	if err := ensureGuestRoomScope(caller, preState.Room); err != nil {
		return PublicRoomSnapshot{}, err
	}
	if err := ensureRoomLANAccess(ctx, preState.Room); err != nil {
		return PublicRoomSnapshot{}, err
	}
	if !isHostOrAdmin(preState.Room, caller) {
		return PublicRoomSnapshot{}, apperr.Forbidden(apperr.ErrForbidden, nil)
	}
	if preState.Room.QuizID == nil || *preState.Room.QuizID == uuid.Nil {
		return PublicRoomSnapshot{}, apperr.Validation(map[string]any{"field": "quizId"})
	}

	sessionID := uuid.New()
	srcTitle, seed, snapshots, err := s.loadAndBuildMatchQuestions(ctx, *preState.Room.QuizID, preState.Room.Config.Rules, caller, regUserID, sessionID)
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	now := s.clock.Now().UTC()
	var reassignedMembers []RoomMemberRecord

	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if err := ensureGuestRoomScope(caller, state.Room); err != nil {
			return nil, err
		}
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}
		if !isHostOrAdmin(state.Room, caller) {
			return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
		}
		if state.Room.Status != RoomStatusWaiting {
			return nil, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "room_already_started"})
		}

		contestantIndices := collectContestantIndices(state.Room, state.Members)
		if len(contestantIndices) == 0 {
			return nil, apperr.Validation(map[string]any{"reason": "no_active_contestants"})
		}
		if state.Room.Mode == ModeOneVsOne && len(contestantIndices) != 2 {
			return nil, apperr.Validation(map[string]any{"reason": "one_vs_one_requires_two_players", "count": len(contestantIndices)})
		}

		plan := &RoomMutationPlan{UpdateRoom: true}
		if state.Room.Mode == ModeTeamCoop {
			reassignedMembers = initializeTeamsForMatchLocked(state, contestantIndices, now, plan)
		}
		initializeMatchSessionLocked(state, sessionID, srcTitle, seed, snapshots, contestantIndices, now, plan)
		return plan, nil
	})
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	if s.hub != nil {
		for _, m := range reassignedMembers {
			s.hub.UpdateMemberTeam(roomID, m.ID, m.TeamID)
		}
	}

	s.broker.ClearQuestionDrafts(ctx, roomID, sessionID, snapshots[0].ID)
	s.broker.Publish(ctx, WSEnvelope{
		Event:      EventGameStart,
		Version:    sessionVersionOrOne(newState.Session),
		RoomID:     roomID,
		SessionID:  &sessionID,
		ServerTime: now,
		Payload: map[string]any{
			"sessionId":      sessionID,
			"mode":           newState.Room.Mode,
			"totalQuestions": len(snapshots),
		},
	})
	s.publishQuestionShow(ctx, newState, now)
	s.syncAndBroadcastState(ctx, newState, nil)

	viewer := findViewerMember(newState.Members, caller, memberToken)
	return s.buildPublicSnapshot(ctx, newState, viewer), nil
}

func (s *Service) loadAndBuildMatchQuestions(
	ctx context.Context,
	quizID uuid.UUID,
	roomRules RoomRules,
	caller *contracts.Principal,
	regUserID *uuid.UUID,
	sessionID uuid.UUID,
) (string, int64, []contracts.SessionQuestionSnapshot, error) {
	src, err := s.quizLoader.LoadQuizSource(ctx, quizID, regUserID)
	if err != nil {
		return "", 0, nil, err
	}
	if err := quizplay.EnsureQuizPlayable(src, caller, regUserID); err != nil {
		return "", 0, nil, err
	}

	rules := roomRules.ToSessionRules()
	candidates := quizplay.FilterQuestions(src.Questions, nil, rules)
	if len(candidates) == 0 {
		return "", 0, nil, apperr.New(apperr.ErrNoMatchingQuestions, http.StatusBadRequest, nil)
	}
	seed := quizplay.CryptoSeed()
	if rules.ShuffleQuestions && len(candidates) > 1 {
		quizplay.ShuffleQuestions(candidates, seed)
	}
	if rules.QuestionLimit > 0 && rules.QuestionLimit < len(candidates) {
		candidates = candidates[:rules.QuestionLimit]
	}

	snapshots, err := quizplay.BuildQuestionSnapshots(s.engine, sessionID, candidates, seed, rules.ShuffleOptions)
	if err != nil {
		return "", 0, nil, err
	}
	return src.Title, seed, snapshots, nil
}

func collectContestantIndices(rm RoomRecord, members []RoomMemberRecord) []int {
	indices := make([]int, 0, len(members))
	for i, m := range members {
		if m.Status != MemberStatusActive {
			continue
		}
		if m.Role == MemberRoleHost && !rm.HostParticipates {
			continue
		}
		indices = append(indices, i)
	}
	return indices
}

func initializeTeamsForMatchLocked(
	state *HotRoomState,
	contestantIndices []int,
	now time.Time,
	plan *RoomMutationPlan,
) []RoomMemberRecord {
	if len(state.Teams) == 0 {
		for i := 0; i < 2; i++ {
			name, color := defaultTeamPreset(i)
			state.Teams = append(state.Teams, RoomTeamRecord{
				ID:         uuid.New(),
				RoomID:     state.Room.ID,
				Name:       name,
				Color:      color,
				OrderIndex: i,
				Status:     TeamStatusActive,
				CreatedAt:  now,
			})
		}
	}
	for tIdx := range state.Teams {
		state.Teams[tIdx].Score = 0
		state.Teams[tIdx].Streak = 0
		state.Teams[tIdx].RemainingLives = state.Room.Config.Rules.MaxLives
		state.Teams[tIdx].Status = TeamStatusActive
	}

	var reassigned []RoomMemberRecord
	assignPos := 0
	for _, mIdx := range contestantIndices {
		m := &state.Members[mIdx]
		if m.TeamID == nil || findTeamIndexByID(state.Teams, *m.TeamID) < 0 {
			tIdx := assignPos % len(state.Teams)
			tid := state.Teams[tIdx].ID
			m.TeamID = &tid
			plan.UpsertMembers = append(plan.UpsertMembers, *m)
			reassigned = append(reassigned, *m)
			assignPos++
		}
		tIdx := findTeamIndexByID(state.Teams, *m.TeamID)
		if tIdx >= 0 && state.Teams[tIdx].CaptainMemberID == nil {
			cid := m.ID
			state.Teams[tIdx].CaptainMemberID = &cid
		}
	}
	plan.UpsertTeams = state.Teams
	return reassigned
}

func initializeMatchSessionLocked(
	state *HotRoomState,
	sessionID uuid.UUID,
	quizTitle string,
	seed int64,
	snapshots []contracts.SessionQuestionSnapshot,
	contestantIndices []int,
	now time.Time,
	plan *RoomMutationPlan,
) {
	qStart := now
	var qDead *time.Time
	if dur := questionDuration(state.Room.Config.Rules, snapshots[0].Settings); dur > 0 {
		d := now.Add(dur)
		qDead = &d
	}

	sess := RoomSessionRecord{
		ID:                   sessionID,
		RoomID:               state.Room.ID,
		QuizID:               state.Room.QuizID,
		QuizTitle:            quizTitle,
		HostUserID:           state.Room.HostUserID,
		Mode:                 state.Room.Mode,
		Rules:                state.Room.Config,
		Status:               "in_progress",
		RoundPhase:           RoundPhaseQuestionActive,
		Version:              1,
		CurrentQuestionIndex: 0,
		TotalQuestions:       len(snapshots),
		ShuffleSeed:          seed,
		StartedAt:            &now,
		QuestionStartedAt:    &qStart,
		QuestionDeadlineAt:   qDead,
		CreatedAt:            now,
	}
	state.Session = &sess
	state.Questions = snapshots
	state.Answers = nil
	state.Players = make([]RoomSessionPlayerRecord, 0, len(contestantIndices))
	for _, mIdx := range contestantIndices {
		m := state.Members[mIdx]
		state.Players = append(state.Players, RoomSessionPlayerRecord{
			ID:             uuid.New(),
			SessionID:      sessionID,
			RoomMemberID:   &m.ID,
			UserID:         m.UserID,
			GuestID:        m.GuestID,
			TeamID:         m.TeamID,
			DisplayName:    m.DisplayName,
			RemainingLives: state.Room.Config.Rules.MaxLives,
			Status:         "active",
			JoinedAt:       now,
		})
	}

	state.Room.QuizTitle = quizTitle
	state.Room.Status = RoomStatusPlaying
	state.Room.ActiveSessionID = &sessionID
	state.Room.UpdatedAt = now

	plan.CreateSession = &sess
	plan.SessionQuestions = snapshots
	plan.UpsertSessionPlayers = state.Players
}

// RevealQuestion transitions question_active -> question_ended and emits authoritative reveal + leaderboard.
func (s *Service) RevealQuestion(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	var (
		revealPayload *QuestionRevealPayload
		elimPlayers   []uuid.UUID
		elimTeams     []uuid.UUID
		matchResult   *RoomResultDetail
	)

	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if err := ensureGuestRoomScope(caller, state.Room); err != nil {
			return nil, err
		}
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}
		if !isHostOrAdmin(state.Room, caller) {
			return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
		}
		if state.Room.Status != RoomStatusPlaying || state.Session == nil {
			return nil, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "match_not_active"})
		}
		if state.Session.RoundPhase != RoundPhaseQuestionActive {
			return nil, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "question_not_active"})
		}
		if state.Room.HostParticipates && state.Room.Mode != ModeLiveQuiz &&
			state.Session.QuestionDeadlineAt != nil && now.Before(*state.Session.QuestionDeadlineAt) {
			return nil, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"reason": "participating_host_cannot_reveal_early"})
		}

		plan := &RoomMutationPlan{UpdateSession: true}
		s.finalizeConsensusDraftsAtRevealLocked(ctx, state, now, plan)
		rev, ep, et, res := s.resolveActiveQuestionInPlace(state, now, plan)
		revealPayload = &rev
		elimPlayers = ep
		elimTeams = et
		matchResult = res
		return plan, nil
	})
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	if revealPayload != nil {
		s.publishRevealAndLeaderboard(ctx, newState, *revealPayload, elimPlayers, elimTeams, matchResult, now)
	}
	s.syncAndBroadcastState(ctx, newState, nil)
	viewer := findViewerMember(newState.Members, caller, memberToken)
	return s.buildPublicSnapshot(ctx, newState, viewer), nil
}

// NextQuestion advances question_ended -> next question:show OR finalizes match if complete / last survivor reached.
func (s *Service) NextQuestion(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string) (PublicRoomSnapshot, error) {
	return s.advanceOrCompleteRoom(ctx, roomID, caller, memberToken, s.clock.Now().UTC(), false)
}

// FinishMatch ends an active match immediately and persists game_results + completed status (Host/Admin only).
func (s *Service) FinishMatch(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	var matchResult RoomResultDetail
	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if err := ensureGuestRoomScope(caller, state.Room); err != nil {
			return nil, err
		}
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}
		if !isHostOrAdmin(state.Room, caller) {
			return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
		}
		if state.Room.Status != RoomStatusPlaying || state.Session == nil {
			return nil, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "match_not_active"})
		}
		plan := &RoomMutationPlan{UpdateRoom: true, UpdateSession: true}
		matchResult = s.finalizeMatchInPlace(state, now, plan)
		return plan, nil
	})
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	s.broadcastFinish(ctx, newState, matchResult, now)
	s.syncAndBroadcastState(ctx, newState, nil)
	viewer := findViewerMember(newState.Members, caller, memberToken)
	return s.buildPublicSnapshot(ctx, newState, viewer), nil
}

// ResetRoom returns a completed room back to waiting lobby while keeping previous game_sessions & game_results intact.
func (s *Service) ResetRoom(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if err := ensureGuestRoomScope(caller, state.Room); err != nil {
			return nil, err
		}
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}
		if !isHostOrAdmin(state.Room, caller) {
			return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
		}
		if state.Room.Status != RoomStatusCompleted {
			return nil, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "room_not_completed"})
		}
		state.Room.Status = RoomStatusWaiting
		state.Room.ActiveSessionID = nil
		state.Room.UpdatedAt = now
		state.Session = nil
		state.Players = nil
		state.Questions = nil
		state.Answers = nil

		plan := &RoomMutationPlan{UpdateRoom: true}
		for i := range state.Members {
			if state.Members[i].Status == MemberStatusActive {
				state.Members[i].IsReady = false
				plan.UpsertMembers = append(plan.UpsertMembers, state.Members[i])
			}
		}
		for i := range state.Teams {
			state.Teams[i].Score = 0
			state.Teams[i].Streak = 0
			state.Teams[i].RemainingLives = 0
			state.Teams[i].Status = TeamStatusActive
			plan.UpsertTeams = append(plan.UpsertTeams, state.Teams[i])
		}
		return plan, nil
	})
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	s.syncAndBroadcastState(ctx, newState, nil)
	viewer := findViewerMember(newState.Members, caller, memberToken)
	return s.buildPublicSnapshot(ctx, newState, viewer), nil
}

// TickDeadlines reconciles expired question timers, 3s auto-advances, 10s disconnect forfeits/failovers, and 30s offline-host stalls.
func (s *Service) TickDeadlines(ctx context.Context) error {
	roomIDs, err := s.repo.ListActivePlayingRoomIDs(ctx)
	if err != nil {
		return err
	}
	now := s.clock.Now().UTC()
	for _, roomID := range roomIDs {
		s.reconcileRoomDeadline(ctx, roomID, now)
	}
	return nil
}

func (s *Service) reconcileRoomDeadline(ctx context.Context, roomID uuid.UUID, now time.Time) {
	state, err := s.loadRoomStateFast(ctx, roomID)
	if err != nil {
		s.log.Warn("load room state during deadline tick failed", "roomId", roomID, "error", err)
		return
	}
	if state.Room.Status != RoomStatusPlaying || state.Session == nil {
		return
	}
	s.broker.EnrichMembers(roomID, state.Members)

	if s.reconcileOneVsOneForfeit(ctx, state, now) {
		return
	}

	if state.Room.Mode == ModeTeamCoop && state.Room.Config.TeamConfig.TeamAnswerPolicy == TeamPolicyConsensusCoop && state.Session.RoundPhase == RoundPhaseQuestionActive {
		s.checkConsensusDisconnectFailover(ctx, state, now)
	}

	if s.reconcileExpiredOrOfflineQuestion(ctx, state, now) {
		return
	}

	if state.Session.RoundPhase == RoundPhaseQuestionEnded && state.Session.QuestionEndedAt != nil {
		autoReady := state.Room.Mode != ModeLiveQuiz && now.Sub(*state.Session.QuestionEndedAt) >= QuestionRevealDelayMs*time.Millisecond
		liveFallback := state.Room.Mode == ModeLiveQuiz &&
			elapsedHostOfflineSince(state, state.Session.QuestionEndedAt, now) >= LiveQuizOfflineHostFallback
		if autoReady || liveFallback {
			if _, err := s.advanceOrCompleteRoom(ctx, roomID, nil, "", now, true); err != nil {
				s.log.Warn("auto advance room failed", "roomId", roomID, "error", err)
			}
		}
	}
}

func (s *Service) reconcileOneVsOneForfeit(ctx context.Context, state HotRoomState, now time.Time) bool {
	if state.Room.Mode != ModeOneVsOne || len(state.Players) != 2 {
		return false
	}
	dropperID, shouldForfeit := detectOneVsOneDisconnectForfeit(state, now)
	if !shouldForfeit {
		return false
	}
	var matchResult RoomResultDetail
	transitioned := false
	newState, err := s.repo.MutateRoom(ctx, state.Room.ID, func(st *HotRoomState) (*RoomMutationPlan, error) {
		if st.Room.Status != RoomStatusPlaying || st.Session == nil {
			return nil, nil
		}
		st.Session.ForfeitedByMemberID = dropperID
		plan := &RoomMutationPlan{UpdateRoom: true, UpdateSession: true}
		matchResult = s.finalizeMatchInPlace(st, now, plan)
		transitioned = true
		return plan, nil
	})
	if err != nil {
		s.log.Warn("1v1 forfeit mutation failed", "roomId", state.Room.ID, "error", err)
		return true
	}
	if transitioned && newState.Room.Status == RoomStatusCompleted {
		s.broadcastFinish(ctx, newState, matchResult, now)
		s.syncAndBroadcastState(ctx, newState, nil)
	}
	return true
}

func (s *Service) reconcileExpiredOrOfflineQuestion(ctx context.Context, state HotRoomState, now time.Time) bool {
	if state.Session.RoundPhase != RoundPhaseQuestionActive {
		return false
	}
	timedOut := state.Session.QuestionDeadlineAt != nil && !now.Before(*state.Session.QuestionDeadlineAt)
	offlineHostStall := state.Room.Mode == ModeLiveQuiz &&
		elapsedHostOfflineSince(state, state.Session.QuestionStartedAt, now) >= LiveQuizOfflineHostFallback
	if !timedOut && !offlineHostStall {
		return false
	}

	var (
		rev         *QuestionRevealPayload
		elimPlayers []uuid.UUID
		elimTeams   []uuid.UUID
		matchRes    *RoomResultDetail
	)
	newState, err := s.repo.MutateRoom(ctx, state.Room.ID, func(st *HotRoomState) (*RoomMutationPlan, error) {
		if st.Room.Status != RoomStatusPlaying || st.Session == nil || st.Session.RoundPhase != RoundPhaseQuestionActive {
			return nil, nil
		}
		plan := &RoomMutationPlan{UpdateSession: true}
		s.finalizeConsensusDraftsAtRevealLocked(ctx, st, now, plan)
		r, ep, et, mr := s.resolveActiveQuestionInPlace(st, now, plan)
		rev = &r
		elimPlayers = ep
		elimTeams = et
		matchRes = mr
		return plan, nil
	})
	if err != nil {
		s.log.Warn("resolve expired room question failed", "roomId", state.Room.ID, "error", err)
		return true
	}
	if rev != nil {
		s.publishRevealAndLeaderboard(ctx, newState, *rev, elimPlayers, elimTeams, matchRes, now)
		s.syncAndBroadcastState(ctx, newState, nil)
	}
	return true
}

func (s *Service) advanceOrCompleteRoom(
	ctx context.Context, roomID uuid.UUID, caller *contracts.Principal, memberToken string, now time.Time, systemTriggered bool,
) (PublicRoomSnapshot, error) {
	var (
		advancedNext bool
		matchResult  *RoomResultDetail
	)
	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if !systemTriggered {
			if err := ensureGuestRoomScope(caller, state.Room); err != nil {
				return nil, err
			}
			if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
				return nil, err
			}
			if !isHostOrAdmin(state.Room, caller) {
				return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
			}
		}
		if state.Room.Status != RoomStatusPlaying || state.Session == nil {
			if systemTriggered {
				return nil, nil
			}
			return nil, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "match_not_active"})
		}
		if state.Session.RoundPhase != RoundPhaseQuestionEnded {
			if systemTriggered {
				return nil, nil
			}
			return nil, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "question_not_revealed"})
		}

		plan := &RoomMutationPlan{UpdateSession: true}
		if isSurvivorStopReached(*state) || state.Session.CurrentQuestionIndex+1 >= len(state.Questions) {
			plan.UpdateRoom = true
			res := s.finalizeMatchInPlace(state, now, plan)
			matchResult = &res
			return plan, nil
		}

		nextIdx := state.Session.CurrentQuestionIndex + 1
		state.Session.CurrentQuestionIndex = nextIdx
		state.Session.RoundPhase = RoundPhaseQuestionActive
		state.Session.Version++
		qStart := now
		state.Session.QuestionStartedAt = &qStart
		state.Session.QuestionEndedAt = nil
		if dur := questionDuration(state.Room.Config.Rules, state.Questions[nextIdx].Settings); dur > 0 {
			d := now.Add(dur)
			state.Session.QuestionDeadlineAt = &d
		} else {
			state.Session.QuestionDeadlineAt = nil
		}
		advancedNext = true
		return plan, nil
	})
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	if advancedNext && newState.Session != nil && newState.Session.CurrentQuestionIndex < len(newState.Questions) {
		qID := newState.Questions[newState.Session.CurrentQuestionIndex].ID
		s.broker.ClearQuestionDrafts(ctx, roomID, newState.Session.ID, qID)
		s.publishQuestionShow(ctx, newState, now)
		s.syncAndBroadcastState(ctx, newState, nil)
	} else if matchResult != nil {
		s.broadcastFinish(ctx, newState, *matchResult, now)
		s.syncAndBroadcastState(ctx, newState, nil)
	}

	viewer := findViewerMember(newState.Members, caller, memberToken)
	return s.buildPublicSnapshot(ctx, newState, viewer), nil
}

func (s *Service) resolveActiveQuestionInPlace(
	state *HotRoomState, now time.Time, plan *RoomMutationPlan,
) (QuestionRevealPayload, []uuid.UUID, []uuid.UUID, *RoomResultDetail) {
	currQ, _ := currentSessionQuestion(state)
	state.Session.RoundPhase = RoundPhaseQuestionEnded
	endedTS := now
	state.Session.QuestionEndedAt = &endedTS
	state.Session.Version++

	var (
		elimPlayers []uuid.UUID
		elimTeams   []uuid.UUID
	)
	isConsensus := state.Room.Mode == ModeTeamCoop && state.Room.Config.TeamConfig.TeamAnswerPolicy == TeamPolicyConsensusCoop
	hasLives := state.Room.Config.Rules.MaxLives > 0

	if isConsensus {
		elimPlayers, elimTeams = resolveConsensusQuestionLocked(state, currQ, hasLives, now, plan)
	} else {
		elimPlayers, elimTeams = resolveIndividualQuestionLocked(state, currQ, hasLives, now, plan)
	}

	optCounts := computeQuestionHistogram(state.Answers, currQ.ID)
	var nextAt *time.Time
	if state.Room.Mode != ModeLiveQuiz {
		n := now.Add(QuestionRevealDelayMs * time.Millisecond)
		nextAt = &n
	}

	reveal := QuestionRevealPayload{
		QuestionIndex:  state.Session.CurrentQuestionIndex,
		QuestionID:     currQ.ID,
		OptionCounts:   optCounts,
		NextQuestionAt: nextAt,
	}
	if state.Room.Config.Rules.RevealTiming != "on_game_end" {
		reveal.Explanation = currQ.Explanation
		reveal.AnswerSchema = currQ.AnswerSchema
	}
	s.broker.SaveReveal(state.Room.ID, state.Session.ID, state.Session.CurrentQuestionIndex, reveal)
	return reveal, elimPlayers, elimTeams, nil
}

func resolveConsensusQuestionLocked(
	state *HotRoomState,
	currQ contracts.SessionQuestionSnapshot,
	hasLives bool,
	now time.Time,
	plan *RoomMutationPlan,
) ([]uuid.UUID, []uuid.UUID) {
	var elimPlayers, elimTeams []uuid.UUID
	for tIdx := range state.Teams {
		tm := &state.Teams[tIdx]
		if tm.Status == TeamStatusEliminated {
			continue
		}
		if !teamHasActiveMember(state.Players, tm.ID) {
			continue
		}
		teamAns := findTeamAnswer(state.Answers, currQ.ID, tm.ID)
		wrongOrTimeout := teamAns == nil || !teamAns.IsCorrect
		if teamAns == nil {
			tm.Streak = 0
			tid := tm.ID
			tAns := RoomAnswerRecord{
				ID:                uuid.New(),
				SessionID:         state.Session.ID,
				SessionQuestionID: currQ.ID,
				TeamID:            &tid,
				IdempotencyKey:    "timeout:" + currQ.ID.String() + ":" + tid.String(),
				Submission:        json.RawMessage(`{}`),
				TimedOut:          true,
				AnsweredAt:        now,
			}
			state.Answers = append(state.Answers, tAns)
			plan.UpsertAnswers = append(plan.UpsertAnswers, tAns)
			resetTeamPlayersStreakLocked(state, tid, plan)
		}

		if hasLives && wrongOrTimeout && tm.RemainingLives > 0 {
			tm.RemainingLives--
			if tm.RemainingLives <= 0 {
				tm.RemainingLives = 0
				tm.Status = TeamStatusEliminated
				elimTeams = append(elimTeams, tm.ID)
			}
			syncTeamMemberLivesLocked(state, tm, &elimPlayers, plan)
		}
		plan.UpsertTeams = append(plan.UpsertTeams, *tm)
	}
	return elimPlayers, elimTeams
}

func teamHasActiveMember(players []RoomSessionPlayerRecord, teamID uuid.UUID) bool {
	for _, p := range players {
		if p.TeamID != nil && *p.TeamID == teamID && p.Status != "eliminated" {
			return true
		}
	}
	return false
}

func findTeamAnswer(answers []RoomAnswerRecord, qID, teamID uuid.UUID) *RoomAnswerRecord {
	for i := range answers {
		if answers[i].SessionQuestionID == qID && answers[i].SessionPlayerID == nil &&
			answers[i].TeamID != nil && *answers[i].TeamID == teamID {
			return &answers[i]
		}
	}
	return nil
}

func resetTeamPlayersStreakLocked(state *HotRoomState, teamID uuid.UUID, plan *RoomMutationPlan) {
	for pIdx := range state.Players {
		p := &state.Players[pIdx]
		if p.TeamID != nil && *p.TeamID == teamID && p.Status != "eliminated" {
			p.Streak = 0
			plan.UpsertSessionPlayers = append(plan.UpsertSessionPlayers, *p)
		}
	}
}

func syncTeamMemberLivesLocked(state *HotRoomState, tm *RoomTeamRecord, elimPlayers *[]uuid.UUID, plan *RoomMutationPlan) {
	for pIdx := range state.Players {
		p := &state.Players[pIdx]
		if p.TeamID != nil && *p.TeamID == tm.ID && p.Status != "eliminated" {
			p.RemainingLives = tm.RemainingLives
			if tm.RemainingLives <= 0 {
				p.Status = "eliminated"
				if p.RoomMemberID != nil {
					*elimPlayers = append(*elimPlayers, *p.RoomMemberID)
				}
			}
			plan.UpsertSessionPlayers = append(plan.UpsertSessionPlayers, *p)
		}
	}
}

func resolveIndividualQuestionLocked(
	state *HotRoomState,
	currQ contracts.SessionQuestionSnapshot,
	hasLives bool,
	now time.Time,
	plan *RoomMutationPlan,
) ([]uuid.UUID, []uuid.UUID) {
	var elimPlayers, elimTeams []uuid.UUID
	for pIdx := range state.Players {
		p := &state.Players[pIdx]
		if p.Status == "eliminated" {
			continue
		}
		var pAns *RoomAnswerRecord
		for i := range state.Answers {
			if state.Answers[i].SessionQuestionID == currQ.ID && state.Answers[i].SessionPlayerID != nil && *state.Answers[i].SessionPlayerID == p.ID {
				pAns = &state.Answers[i]
				break
			}
		}
		wrongOrTimeout := false
		if pAns == nil {
			wrongOrTimeout = true
			p.Streak = 0
			spID := p.ID
			tAns := RoomAnswerRecord{
				ID:                uuid.New(),
				SessionID:         state.Session.ID,
				SessionQuestionID: currQ.ID,
				SessionPlayerID:   &spID,
				TeamID:            p.TeamID,
				RoomMemberID:      p.RoomMemberID,
				IdempotencyKey:    "timeout:" + currQ.ID.String() + ":" + spID.String(),
				Submission:        json.RawMessage(`{}`),
				TimedOut:          true,
				AnsweredAt:        now,
			}
			state.Answers = append(state.Answers, tAns)
			plan.UpsertAnswers = append(plan.UpsertAnswers, tAns)
		} else if !pAns.IsCorrect {
			wrongOrTimeout = true
		}

		if hasLives && wrongOrTimeout && p.RemainingLives > 0 {
			p.RemainingLives--
			if p.RemainingLives <= 0 {
				p.RemainingLives = 0
				p.Status = "eliminated"
				if p.RoomMemberID != nil {
					elimPlayers = append(elimPlayers, *p.RoomMemberID)
				}
			}
		}
		plan.UpsertSessionPlayers = append(plan.UpsertSessionPlayers, *p)
	}

	if state.Room.Mode == ModeTeamCoop {
		elimTeams = append(elimTeams, recomputeAggregateBattleTeamsInPlace(state, hasLives, true, plan)...)
	}
	return elimPlayers, elimTeams
}

func recomputeAggregateBattleTeamsInPlace(
	state *HotRoomState, checkSurvival, resetStreak bool, plan *RoomMutationPlan,
) []uuid.UUID {
	var elimTeams []uuid.UUID
	for tIdx := range state.Teams {
		tm := &state.Teams[tIdx]
		sum := 0
		alive := 0
		totalMembers := 0
		for _, p := range state.Players {
			if p.TeamID != nil && *p.TeamID == tm.ID {
				totalMembers++
				if p.Status != "eliminated" {
					alive++
					sum += p.Score
				}
			}
		}
		if checkSurvival && totalMembers > 0 && alive == 0 && tm.Status != TeamStatusEliminated {
			tm.Status = TeamStatusEliminated
			elimTeams = append(elimTeams, tm.ID)
		}
		if state.Room.Config.TeamConfig.TeamAggregation == TeamAggregationAvg && alive > 0 {
			tm.Score = int(math.Round(float64(sum) / float64(alive)))
		} else {
			tm.Score = sum
		}
		if resetStreak {
			tm.Streak = 0
		}
		if plan != nil {
			plan.UpsertTeams = append(plan.UpsertTeams, *tm)
		}
	}
	return elimTeams
}

func (s *Service) finalizeMatchInPlace(state *HotRoomState, now time.Time, plan *RoomMutationPlan) RoomResultDetail {
	if state.Room.Mode == ModeTeamCoop && state.Room.Config.TeamConfig.TeamAnswerPolicy == TeamPolicyAggregateBattle {
		hasLives := state.Room.Config.Rules.MaxLives > 0
		recomputeAggregateBattleTeamsInPlace(state, hasLives, false, plan)
	}

	state.Session.Status = "completed"
	state.Session.RoundPhase = RoundPhaseCompleted
	state.Session.EndedAt = &now
	state.Session.Version++

	state.Room.Status = RoomStatusCompleted
	state.Room.UpdatedAt = now
	plan.UpdateRoom = true
	plan.UpdateSession = true

	loaded := LoadedRoomResult{
		Room:      state.Room,
		Session:   *state.Session,
		Members:   state.Members,
		Teams:     state.Teams,
		Players:   state.Players,
		Questions: state.Questions,
		Answers:   state.Answers,
	}
	res := s.buildResultDetail(loaded, nil)
	plan.SaveResult = &GameResultRecord{
		SessionID:      state.Session.ID,
		Summary:        res.Summary,
		TopicBreakdown: res.TopicBreakdown,
		CreatedAt:      now,
	}
	return res
}

func (s *Service) checkConsensusDisconnectFailover(ctx context.Context, state HotRoomState, now time.Time) {
	currQ, ok := currentSessionQuestion(&state)
	if !ok {
		return
	}
	for _, tm := range state.Teams {
		if tm.Status == TeamStatusEliminated || tm.CaptainMemberID == nil {
			continue
		}
		cIdx := findMemberIndexByID(state.Members, *tm.CaptainMemberID)
		if cIdx < 0 || !isMemberDisconnectedPast(state.Members[cIdx], now, DisconnectGraceWindow) {
			continue
		}
		var newCaptainID *uuid.UUID
		for _, m := range state.Members {
			if m.Status == MemberStatusActive && m.TeamID != nil && *m.TeamID == tm.ID && m.Online && m.ID != *tm.CaptainMemberID {
				pIdx := findSessionPlayerIndexByMember(state.Players, m.ID)
				if pIdx >= 0 && state.Players[pIdx].Status != "eliminated" {
					cid := m.ID
					newCaptainID = &cid
					break
				}
			}
		}
		if newCaptainID == nil {
			continue
		}
		updatedState, err := s.repo.MutateRoom(ctx, state.Room.ID, func(st *HotRoomState) (*RoomMutationPlan, error) {
			tIdx := findTeamIndexByID(st.Teams, tm.ID)
			if tIdx < 0 {
				return nil, nil
			}
			st.Teams[tIdx].CaptainMemberID = newCaptainID
			return &RoomMutationPlan{UpsertTeams: []RoomTeamRecord{st.Teams[tIdx]}}, nil
		})
		if err == nil && updatedState.Session != nil {
			s.broker.Publish(ctx, WSEnvelope{
				Event:      EventTeamUpdate,
				Version:    sessionVersionOrOne(updatedState.Session),
				RoomID:     state.Room.ID,
				SessionID:  updatedState.Room.ActiveSessionID,
				ServerTime: now,
				Payload:    map[string]any{"teams": updatedState.Teams},
			})
			s.syncAndBroadcastState(ctx, updatedState, nil)
			state = updatedState
		}
	}

	if state.Room.Config.TeamConfig.ConsensusRule != ConsensusMajorityVote {
		return
	}
	for _, tm := range state.Teams {
		if tm.Status == TeamStatusEliminated || hasTeamAnsweredQuestion(state.Answers, tm.ID, currQ.ID) {
			continue
		}
		onlineCount := countOnlineTeamPlayers(state, tm.ID, now)
		if onlineCount <= 0 {
			continue
		}
		drafts := filterEligibleTeamDrafts(
			state,
			tm.ID,
			s.broker.ListTeamDrafts(ctx, state.Room.ID, state.Session.ID, currQ.ID, tm.ID),
			now,
		)
		keyCounts := make(map[string]int)
		for _, d := range drafts {
			if d.CanonicalKey == "" {
				continue
			}
			keyCounts[d.CanonicalKey]++
			if keyCounts[d.CanonicalKey]*2 > onlineCount {
				if _, err := s.commitTeamConsensusAnswer(
					ctx, state.Room.ID, tm.ID, currQ.ID, "consensus:"+currQ.ID.String()+":"+tm.ID.String(),
					d.Submission, "majority_vote", d.MemberID, true,
				); err != nil {
					s.log.Warn("majority vote auto-lock after disconnect failed", "roomId", state.Room.ID, "teamId", tm.ID, "error", err)
				}
				break
			}
		}
	}
}

func currentSessionQuestion(state *HotRoomState) (contracts.SessionQuestionSnapshot, bool) {
	if state.Session == nil || state.Session.CurrentQuestionIndex < 0 || state.Session.CurrentQuestionIndex >= len(state.Questions) {
		return contracts.SessionQuestionSnapshot{}, false
	}
	return state.Questions[state.Session.CurrentQuestionIndex], true
}

func questionDuration(rules RoomRules, settings contracts.QuestionSettings) time.Duration {
	sec := rules.QuestionTimeLimitSec
	if sec == 0 && settings.TimeLimit > 0 {
		// Untimed live_quiz strictly keeps sec == 0.
		return 0
	}
	if sec <= 0 {
		return 0
	}
	return time.Duration(sec) * time.Second
}

func speedWindowMs(rules RoomRules, settings contracts.QuestionSettings) int64 {
	if !rules.SpeedBonusEnabled {
		return 0
	}
	sec := rules.QuestionTimeLimitSec
	if sec <= 0 {
		sec = settings.TimeLimit
	}
	if sec <= 0 {
		return 0
	}
	return int64(sec) * 1000
}

func isMemberDisconnectedPast(m RoomMemberRecord, now time.Time, grace time.Duration) bool {
	if m.Online || m.DisconnectedAt == nil {
		return false
	}
	return now.Sub(*m.DisconnectedAt) >= grace
}

func detectOneVsOneDisconnectForfeit(state HotRoomState, now time.Time) (*uuid.UUID, bool) {
	if len(state.Players) != 2 {
		return nil, false
	}
	dropped := make([]uuid.UUID, 0, 2)
	for _, p := range state.Players {
		if p.RoomMemberID == nil {
			continue
		}
		mIdx := findMemberIndexByID(state.Members, *p.RoomMemberID)
		if mIdx < 0 || isMemberDisconnectedPast(state.Members[mIdx], now, DisconnectGraceWindow) {
			dropped = append(dropped, *p.RoomMemberID)
		}
	}
	if len(dropped) == 0 {
		return nil, false
	}
	if len(dropped) == 1 {
		id := dropped[0]
		return &id, true
	}
	return nil, true
}

func elapsedHostOfflineSince(state HotRoomState, phaseStart *time.Time, now time.Time) time.Duration {
	var hostDisconn *time.Time
	hasActiveHost := false
	for _, m := range state.Members {
		if m.Role == MemberRoleHost && m.Status == MemberStatusActive {
			hasActiveHost = true
			if m.Online || m.DisconnectedAt == nil {
				return 0
			}
			hostDisconn = m.DisconnectedAt
			break
		}
	}
	effectiveStart := phaseStart
	if hasActiveHost && hostDisconn != nil {
		if effectiveStart == nil || hostDisconn.After(*effectiveStart) {
			effectiveStart = hostDisconn
		}
	}
	if effectiveStart == nil || !now.After(*effectiveStart) {
		return 0
	}
	return now.Sub(*effectiveStart)
}

func isSurvivorStopReached(state HotRoomState) bool {
	if state.Room.Config.Rules.MaxLives <= 0 || !state.Room.Config.Rules.StopOnLastSurvivor {
		return false
	}
	if state.Room.Mode == ModeTeamCoop {
		populatedTeams := 0
		aliveTeams := 0
		for _, tm := range state.Teams {
			hasMember := false
			hasAlive := false
			for _, p := range state.Players {
				if p.TeamID != nil && *p.TeamID == tm.ID {
					hasMember = true
					if p.Status != "eliminated" {
						hasAlive = true
						break
					}
				}
			}
			if !hasMember {
				continue
			}
			populatedTeams++
			if tm.Status == TeamStatusActive && hasAlive {
				aliveTeams++
			}
		}
		if populatedTeams >= 2 {
			return aliveTeams <= 1
		}
		return aliveTeams == 0
	}
	alivePlayers := 0
	for _, p := range state.Players {
		if p.Status != "eliminated" {
			alivePlayers++
		}
	}
	if len(state.Players) >= 2 {
		return alivePlayers <= 1
	}
	return alivePlayers == 0
}
