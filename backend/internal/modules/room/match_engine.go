package room

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/game"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// StartMatch snapshots quiz questions and transitions a waiting room into an active synchronized match.
func (s *Service) StartMatch(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string) (PublicRoomSnapshot, error) {
	regUserID := game.RegisteredUserID(caller)
	if regUserID == nil || caller == nil {
		return PublicRoomSnapshot{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}

	preState, err := s.repo.GetRoomState(ctx, roomID)
	if err != nil {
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

	src, err := s.quizLoader.LoadQuizSource(ctx, *preState.Room.QuizID, regUserID)
	if err != nil {
		return PublicRoomSnapshot{}, err
	}
	if err := game.EnsureQuizPlayable(src, caller, regUserID); err != nil {
		return PublicRoomSnapshot{}, err
	}

	rules := preState.Room.Config.Rules.ToSessionRules()
	candidates := game.FilterQuizQuestions(src.Questions, nil, rules)
	if len(candidates) == 0 {
		return PublicRoomSnapshot{}, apperr.New(apperr.ErrNoMatchingQuestions, http.StatusBadRequest, nil)
	}
	seed := game.CryptoSeed()
	if rules.ShuffleQuestions && len(candidates) > 1 {
		game.ShuffleQuestions(candidates, seed)
	}
	if rules.QuestionLimit > 0 && rules.QuestionLimit < len(candidates) {
		candidates = candidates[:rules.QuestionLimit]
	}

	sessionID := uuid.New()
	snapshots, err := game.BuildQuestionSnapshots(s.engine, sessionID, candidates, seed, rules.ShuffleOptions)
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	now := s.clock.Now().UTC()
	var (
		reassignedMembers []RoomMemberRecord
	)

	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}
		if !isHostOrAdmin(state.Room, caller) {
			return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
		}
		if state.Room.Status != RoomStatusWaiting {
			return nil, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "room_already_started"})
		}

		// Collect contestants (exclude host when hostParticipates=false).
		contestantIndices := make([]int, 0, len(state.Members))
		for i, m := range state.Members {
			if m.Status != MemberStatusActive {
				continue
			}
			if m.Role == MemberRoleHost && !state.Room.HostParticipates {
				continue
			}
			contestantIndices = append(contestantIndices, i)
		}

		if len(contestantIndices) == 0 {
			return nil, apperr.Validation(map[string]any{"reason": "no_active_contestants"})
		}
		if state.Room.Mode == ModeOneVsOne && len(contestantIndices) != 2 {
			return nil, apperr.Validation(map[string]any{"reason": "one_vs_one_requires_two_players", "count": len(contestantIndices)})
		}

		plan := &RoomMutationPlan{UpdateRoom: true}

		if state.Room.Mode == ModeTeamCoop {
			if len(state.Teams) == 0 {
				for i := 0; i < 2; i++ {
					state.Teams = append(state.Teams, RoomTeamRecord{
						ID:         uuid.New(),
						RoomID:     roomID,
						Name:       defaultTeamPresets[i].Name,
						Color:      defaultTeamPresets[i].Color,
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
			assignPos := 0
			for _, mIdx := range contestantIndices {
				m := &state.Members[mIdx]
				if m.TeamID == nil || findTeamIndexByID(state.Teams, *m.TeamID) < 0 {
					tIdx := assignPos % len(state.Teams)
					tid := state.Teams[tIdx].ID
					m.TeamID = &tid
					plan.UpsertMembers = append(plan.UpsertMembers, *m)
					reassignedMembers = append(reassignedMembers, *m)
					assignPos++
				}
				tIdx := findTeamIndexByID(state.Teams, *m.TeamID)
				if tIdx >= 0 && state.Teams[tIdx].CaptainMemberID == nil {
					cid := m.ID
					state.Teams[tIdx].CaptainMemberID = &cid
				}
			}
			plan.UpsertTeams = state.Teams
		}

		qStart := now
		var qDead *time.Time
		if dur := questionDuration(state.Room.Config.Rules, snapshots[0].Settings); dur > 0 {
			d := now.Add(dur)
			qDead = &d
		}

		sess := RoomSessionRecord{
			ID:                   sessionID,
			RoomID:               roomID,
			QuizID:               state.Room.QuizID,
			QuizTitle:            src.Title,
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
			sp := RoomSessionPlayerRecord{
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
			}
			state.Players = append(state.Players, sp)
		}

		state.Room.QuizTitle = src.Title
		state.Room.Status = RoomStatusPlaying
		state.Room.ActiveSessionID = &sessionID
		state.Room.UpdatedAt = now

		plan.CreateSession = &sess
		plan.SessionQuestions = snapshots
		plan.UpsertSessionPlayers = state.Players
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

// SubmitAnswer grades an individual participant submission, broadcasts opponent status (1v1), and auto-reveals if all submitted.
func (s *Service) SubmitAnswer(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string, input SubmitRoomAnswerInput) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	var (
		actorMember    RoomMemberRecord
		opponentStatus bool
		revealPayload  *QuestionRevealPayload
		matchResult    *RoomResultDetail
		eliminatedEv   []uuid.UUID
	)

	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}
		if state.Room.Status != RoomStatusPlaying || state.Session == nil {
			return nil, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "match_not_active"})
		}
		if state.Room.Mode == ModeTeamCoop && state.Room.Config.TeamConfig.TeamAnswerPolicy == TeamPolicyConsensusCoop {
			return nil, apperr.Validation(map[string]any{"reason": "use_team_draft"})
		}
		if state.Session.RoundPhase != RoundPhaseQuestionActive {
			return nil, apperr.New(apperr.ErrQuestionExpired, http.StatusBadRequest, nil)
		}
		if state.Session.QuestionDeadlineAt != nil && !now.Before(*state.Session.QuestionDeadlineAt) {
			return nil, apperr.New(apperr.ErrQuestionExpired, http.StatusBadRequest, nil)
		}
		currQ, ok := currentSessionQuestion(state)
		if !ok || currQ.ID != input.QuestionID {
			return nil, apperr.New(apperr.ErrQuestionExpired, http.StatusBadRequest, map[string]any{"reason": "question_mismatch"})
		}

		viewer := findViewerMember(state.Members, caller, memberToken)
		if viewer == nil {
			return nil, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "room_member"})
		}
		actorMember = *viewer
		pIdx := findSessionPlayerIndexByMember(state.Players, viewer.ID)
		if pIdx < 0 {
			return nil, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"reason": "spectator_cannot_submit"})
		}
		if state.Players[pIdx].Status == "eliminated" {
			return nil, apperr.New(apperr.ErrPlayerEliminated, http.StatusBadRequest, nil)
		}

		if strings.TrimSpace(input.IdempotencyKey) == "" {
			return nil, apperr.Validation(map[string]any{"field": "idempotencyKey"})
		}

		// Idempotent replay check by key or existing submission on active question.
		for _, a := range state.Answers {
			if a.IdempotencyKey == input.IdempotencyKey || (a.SessionQuestionID == currQ.ID && a.SessionPlayerID != nil && *a.SessionPlayerID == state.Players[pIdx].ID) {
				return &RoomMutationPlan{}, nil
			}
		}

		eval, err := s.engine.Evaluate(currQ.Type, currQ.AnswerSchema, currQ.Settings, input.Submission)
		if err != nil {
			return nil, err
		}

		windowMs := speedWindowMs(state.Room.Config.Rules, currQ.Settings)
		latencyMs := computeClampedLatencyMs(state.Session.QuestionStartedAt, now, windowMs)

		scoreOut := s.scorer.Evaluate(game.ScoreInput{
			Settings:      currQ.Settings,
			Evaluation:    eval,
			Rules:         state.Room.Config.Rules.ToSessionRules(),
			SpeedWindowMs: windowMs,
			LatencyMs:     latencyMs,
			CurrentScore:  state.Players[pIdx].Score,
			CurrentStreak: state.Players[pIdx].Streak,
		})

		state.Players[pIdx].Score += scoreOut.TotalDelta
		state.Players[pIdx].Streak = scoreOut.NewStreak
		if scoreOut.NewStreak > state.Players[pIdx].BestStreak {
			state.Players[pIdx].BestStreak = scoreOut.NewStreak
		}
		state.Players[pIdx].AnsweredCount++
		if eval.IsCorrect {
			state.Players[pIdx].CorrectCount++
		}
		state.Players[pIdx].TotalLatencyMs += latencyMs

		spID := state.Players[pIdx].ID
		ans := RoomAnswerRecord{
			ID:                uuid.New(),
			SessionID:         state.Session.ID,
			SessionQuestionID: currQ.ID,
			SessionPlayerID:   &spID,
			TeamID:            state.Players[pIdx].TeamID,
			RoomMemberID:      &actorMember.ID,
			IdempotencyKey:    input.IdempotencyKey,
			Submission:        input.Submission,
			CanonicalKey:      eval.CanonicalKey,
			IsCorrect:         eval.IsCorrect,
			CorrectnessRatio:  eval.CorrectnessRatio,
			LatencyMs:         int(latencyMs),
			PointsAwarded:     scoreOut.TotalDelta,
			ScoreBreakdown:    scoreOut.Breakdown,
			AnsweredAt:        now,
		}
		state.Answers = append(state.Answers, ans)
		state.Session.Version++

		plan := &RoomMutationPlan{
			UpdateSession:        true,
			UpsertSessionPlayers: []RoomSessionPlayerRecord{state.Players[pIdx]},
			UpsertAnswers:        []RoomAnswerRecord{ans},
		}
		if scoreOut.TotalDelta != 0 {
			plan.InsertScoreEvents = []ScoreEventRecord{{
				ID:                uuid.New(),
				SessionID:         state.Session.ID,
				SessionPlayerID:   &spID,
				TeamID:            state.Players[pIdx].TeamID,
				SessionQuestionID: &currQ.ID,
				PointsDelta:       scoreOut.TotalDelta,
				Reason:            "answer_graded",
				CreatedAt:         now,
			}}
		}

		opponentStatus = state.Room.Mode == ModeOneVsOne

		if state.Room.Config.Rules.EarlyCloseOnAllSubmit && allActivePlayersSubmitted(state, currQ.ID) {
			rev, elimPlayers, _, res := s.resolveActiveQuestionInPlace(state, now, plan)
			revealPayload = &rev
			eliminatedEv = elimPlayers
			matchResult = res
		}

		return plan, nil
	})
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	s.broker.Publish(ctx, WSEnvelope{
		Event:          EventAnswerAccepted,
		Version:        sessionVersionOrOne(newState.Session),
		RoomID:         roomID,
		SessionID:      newState.Room.ActiveSessionID,
		ServerTime:     now,
		Payload:        map[string]any{"questionId": input.QuestionID, "memberId": actorMember.ID},
		TargetMemberID: &actorMember.ID,
	})
	if opponentStatus {
		s.broker.Publish(ctx, WSEnvelope{
			Event:      EventOpponentStatus,
			Version:    sessionVersionOrOne(newState.Session),
			RoomID:     roomID,
			SessionID:  newState.Room.ActiveSessionID,
			ServerTime: now,
			Payload:    map[string]any{"memberId": actorMember.ID, "submitted": true},
		})
	}
	if revealPayload != nil {
		s.publishRevealAndLeaderboard(ctx, newState, *revealPayload, eliminatedEv, nil, matchResult, now)
	}
	s.syncAndBroadcastState(ctx, newState, nil)

	viewer := findViewerMember(newState.Members, caller, memberToken)
	return s.buildPublicSnapshot(ctx, newState, viewer), nil
}

// SubmitTeamDraft records a teammate's consensus draft in Redis and auto-locks on >50% online majority when enabled.
func (s *Service) SubmitTeamDraft(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string, input SubmitTeamDraftInput) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	state, err := s.loadRoomStateFast(ctx, roomID)
	if err != nil {
		return PublicRoomSnapshot{}, err
	}
	if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
		return PublicRoomSnapshot{}, err
	}
	if state.Room.Status != RoomStatusPlaying || state.Session == nil {
		return PublicRoomSnapshot{}, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "match_not_active"})
	}
	if state.Room.Mode != ModeTeamCoop || state.Room.Config.TeamConfig.TeamAnswerPolicy != TeamPolicyConsensusCoop {
		return PublicRoomSnapshot{}, apperr.Validation(map[string]any{"reason": "requires_consensus_coop"})
	}
	if state.Session.RoundPhase != RoundPhaseQuestionActive {
		return PublicRoomSnapshot{}, apperr.New(apperr.ErrQuestionExpired, http.StatusBadRequest, nil)
	}
	if state.Session.QuestionDeadlineAt != nil && !now.Before(*state.Session.QuestionDeadlineAt) {
		return PublicRoomSnapshot{}, apperr.New(apperr.ErrQuestionExpired, http.StatusBadRequest, nil)
	}
	currQ, ok := currentSessionQuestion(&state)
	if !ok || currQ.ID != input.QuestionID {
		return PublicRoomSnapshot{}, apperr.New(apperr.ErrQuestionExpired, http.StatusBadRequest, nil)
	}

	viewer := findViewerMember(state.Members, caller, memberToken)
	if viewer == nil || viewer.TeamID == nil {
		return PublicRoomSnapshot{}, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"reason": "requires_team_member"})
	}
	if hasTeamAnsweredQuestion(state.Answers, *viewer.TeamID, currQ.ID) {
		return PublicRoomSnapshot{}, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "team_already_locked"})
	}
	tIdx := findTeamIndexByID(state.Teams, *viewer.TeamID)
	if tIdx < 0 || state.Teams[tIdx].Status == TeamStatusEliminated {
		return PublicRoomSnapshot{}, apperr.New(apperr.ErrPlayerEliminated, http.StatusBadRequest, nil)
	}
	pIdx := findSessionPlayerIndexByMember(state.Players, viewer.ID)
	if pIdx < 0 || state.Players[pIdx].Status == "eliminated" {
		return PublicRoomSnapshot{}, apperr.New(apperr.ErrPlayerEliminated, http.StatusBadRequest, nil)
	}

	canon, err := s.engine.CanonicalKey(currQ.Type, input.Submission)
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	draft := TeamDraftEntry{
		MemberID:     viewer.ID,
		DisplayName:  viewer.DisplayName,
		TeamID:       *viewer.TeamID,
		Submission:   input.Submission,
		CanonicalKey: canon,
		UpdatedAt:    now,
	}
	drafts := s.broker.SetTeamDraft(ctx, roomID, state.Session.ID, currQ.ID, draft)

	tid := *viewer.TeamID
	s.broker.Publish(ctx, WSEnvelope{
		Event:        EventTeamDraftUpdate,
		Version:      sessionVersionOrOne(state.Session),
		RoomID:       roomID,
		SessionID:    &state.Session.ID,
		ServerTime:   now,
		Payload:      map[string]any{"teamId": tid, "questionId": currQ.ID, "drafts": drafts},
		TargetTeamID: &tid,
		IncludeHost:  false,
	})

	// Evaluate >50% majority auto-lock strictly across currently reachable online non-eliminated teammates.
	if state.Room.Config.TeamConfig.ConsensusRule == ConsensusMajorityVote && canon != "" {
		s.broker.EnrichMembers(roomID, state.Members)
		eligibleDrafts := filterEligibleTeamDrafts(state, tid, drafts, now)
		onlineCount := countOnlineTeamPlayers(state, tid, now)
		if onlineCount > 0 {
			sameKeyCount := 0
			for _, d := range eligibleDrafts {
				if d.CanonicalKey == canon {
					sameKeyCount++
				}
			}
			if sameKeyCount*2 > onlineCount {
				return s.commitTeamConsensusAnswer(ctx, roomID, tid, currQ.ID, "consensus:"+currQ.ID.String()+":"+tid.String(), input.Submission, "majority_vote", viewer.ID, true)
			}
		}
	}

	return s.buildPublicSnapshot(ctx, state, viewer), nil
}

// LockTeamAnswer lets the team Captain lock the unified team submission for consensus_coop.
func (s *Service) LockTeamAnswer(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string, input LockTeamAnswerInput) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	state, err := s.loadRoomStateFast(ctx, roomID)
	if err != nil {
		return PublicRoomSnapshot{}, err
	}
	if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
		return PublicRoomSnapshot{}, err
	}
	if state.Room.Status != RoomStatusPlaying || state.Session == nil {
		return PublicRoomSnapshot{}, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "match_not_active"})
	}
	if state.Room.Mode != ModeTeamCoop || state.Room.Config.TeamConfig.TeamAnswerPolicy != TeamPolicyConsensusCoop {
		return PublicRoomSnapshot{}, apperr.Validation(map[string]any{"reason": "requires_consensus_coop"})
	}
	if state.Session.RoundPhase != RoundPhaseQuestionActive {
		return PublicRoomSnapshot{}, apperr.New(apperr.ErrQuestionExpired, http.StatusBadRequest, nil)
	}
	if state.Session.QuestionDeadlineAt != nil && !now.Before(*state.Session.QuestionDeadlineAt) {
		return PublicRoomSnapshot{}, apperr.New(apperr.ErrQuestionExpired, http.StatusBadRequest, nil)
	}

	viewer := findViewerMember(state.Members, caller, memberToken)
	if viewer == nil || viewer.TeamID == nil {
		return PublicRoomSnapshot{}, apperr.Forbidden(apperr.ErrForbidden, nil)
	}
	tIdx := findTeamIndexByID(state.Teams, *viewer.TeamID)
	if tIdx < 0 || state.Teams[tIdx].CaptainMemberID == nil || *state.Teams[tIdx].CaptainMemberID != viewer.ID {
		return PublicRoomSnapshot{}, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"reason": "captain_only"})
	}
	if state.Teams[tIdx].Status == TeamStatusEliminated {
		return PublicRoomSnapshot{}, apperr.New(apperr.ErrPlayerEliminated, http.StatusBadRequest, nil)
	}
	pIdx := findSessionPlayerIndexByMember(state.Players, viewer.ID)
	if pIdx < 0 || state.Players[pIdx].Status == "eliminated" {
		return PublicRoomSnapshot{}, apperr.New(apperr.ErrPlayerEliminated, http.StatusBadRequest, nil)
	}

	sub := input.Submission
	if len(sub) == 0 || string(sub) == "null" {
		drafts := s.broker.ListTeamDrafts(ctx, roomID, state.Session.ID, input.QuestionID, *viewer.TeamID)
		for _, d := range drafts {
			if d.MemberID == viewer.ID {
				sub = d.Submission
				break
			}
		}
		if len(sub) == 0 && len(drafts) > 0 {
			sub = drafts[0].Submission
		}
	}
	if len(sub) == 0 || string(sub) == "null" {
		return PublicRoomSnapshot{}, apperr.Validation(map[string]any{"field": "submission", "reason": "no_draft_or_submission"})
	}

	idemKey := strings.TrimSpace(input.IdempotencyKey)
	if idemKey == "" {
		idemKey = "captain:" + input.QuestionID.String() + ":" + viewer.TeamID.String()
	}
	return s.commitTeamConsensusAnswer(ctx, roomID, *viewer.TeamID, input.QuestionID, idemKey, sub, "captain_lock", viewer.ID, false)
}

// SendTeamSignal broadcasts a quick pre-approved status signal strictly to caller's teammates.
func (s *Service) SendTeamSignal(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken, signal string) error {
	trimmed := strings.TrimSpace(signal)
	if _, ok := ValidTeamSignals[trimmed]; !ok {
		return apperr.Validation(map[string]any{"field": "signal"})
	}
	state, err := s.loadRoomStateFast(ctx, roomID)
	if err != nil {
		return err
	}
	if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
		return err
	}
	viewer := findViewerMember(state.Members, caller, memberToken)
	if viewer == nil || viewer.TeamID == nil {
		return apperr.Forbidden(apperr.ErrForbidden, nil)
	}
	tid := *viewer.TeamID
	s.broker.Publish(ctx, WSEnvelope{
		Event:      EventTeamSignal,
		Version:    sessionVersionOrOne(state.Session),
		RoomID:     roomID,
		SessionID:  state.Room.ActiveSessionID,
		ServerTime: s.clock.Now().UTC(),
		Payload: map[string]any{
			"teamId":      tid,
			"memberId":    viewer.ID,
			"displayName": viewer.DisplayName,
			"signal":      trimmed,
		},
		TargetTeamID: &tid,
		IncludeHost:  false,
	})
	return nil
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
		// Resolve plural drafts if consensus_coop didn't lock yet.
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
	now := s.clock.Now().UTC()
	return s.advanceOrCompleteRoom(ctx, roomID, caller, memberToken, now, false)
}

// FinishMatch ends an active match immediately and persists game_results + completed status (Host/Admin only).
func (s *Service) FinishMatch(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	var matchResult RoomResultDetail
	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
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
	if err != nil || state.Room.Status != RoomStatusPlaying || state.Session == nil {
		return
	}
	s.broker.EnrichMembers(roomID, state.Members)

	// 1. Check 1v1 >10s disconnect forfeit.
	if state.Room.Mode == ModeOneVsOne && len(state.Players) == 2 {
		dropperID, shouldForfeit := detectOneVsOneDisconnectForfeit(state, now)
		if shouldForfeit {
			var matchResult RoomResultDetail
			transitioned := false
			newState, err := s.repo.MutateRoom(ctx, roomID, func(st *HotRoomState) (*RoomMutationPlan, error) {
				if st.Room.Status != RoomStatusPlaying || st.Session == nil {
					return nil, nil
				}
				st.Session.ForfeitedByMemberID = dropperID
				plan := &RoomMutationPlan{UpdateRoom: true, UpdateSession: true}
				matchResult = s.finalizeMatchInPlace(st, now, plan)
				transitioned = true
				return plan, nil
			})
			if err == nil && transitioned && newState.Room.Status == RoomStatusCompleted {
				s.broadcastFinish(ctx, newState, matchResult, now)
				s.syncAndBroadcastState(ctx, newState, nil)
			}
			return
		}
	}

	// 2. Consensus captain disconnect >10s failover & shrunk-denominator auto-lock.
	if state.Room.Mode == ModeTeamCoop && state.Room.Config.TeamConfig.TeamAnswerPolicy == TeamPolicyConsensusCoop && state.Session.RoundPhase == RoundPhaseQuestionActive {
		s.checkConsensusDisconnectFailover(ctx, state, now)
	}

	// 3. Reconcile active question timeout or live_quiz 30s offline-host fallback.
	if state.Session.RoundPhase == RoundPhaseQuestionActive {
		timedOut := state.Session.QuestionDeadlineAt != nil && !now.Before(*state.Session.QuestionDeadlineAt)
		offlineHostStall := state.Room.Mode == ModeLiveQuiz &&
			elapsedHostOfflineSince(state, state.Session.QuestionStartedAt, now) >= LiveQuizOfflineHostFallback
		if timedOut || offlineHostStall {
			var (
				rev         *QuestionRevealPayload
				elimPlayers []uuid.UUID
				elimTeams   []uuid.UUID
				matchRes    *RoomResultDetail
			)
			newState, err := s.repo.MutateRoom(ctx, roomID, func(st *HotRoomState) (*RoomMutationPlan, error) {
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
			if err == nil && rev != nil {
				s.publishRevealAndLeaderboard(ctx, newState, *rev, elimPlayers, elimTeams, matchRes, now)
				s.syncAndBroadcastState(ctx, newState, nil)
			}
			return
		}
	}

	// 4. Advance question_ended after 3s pause (or after 30s host-offline stall on live_quiz).
	if state.Session.RoundPhase == RoundPhaseQuestionEnded && state.Session.QuestionEndedAt != nil {
		autoReady := state.Room.Mode != ModeLiveQuiz && now.Sub(*state.Session.QuestionEndedAt) >= QuestionRevealDelayMs*time.Millisecond
		liveFallback := state.Room.Mode == ModeLiveQuiz &&
			elapsedHostOfflineSince(state, state.Session.QuestionEndedAt, now) >= LiveQuizOfflineHostFallback
		if autoReady || liveFallback {
			_, _ = s.advanceOrCompleteRoom(ctx, roomID, nil, "", now, true)
		}
	}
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

func (s *Service) commitTeamConsensusAnswer(
	ctx context.Context,
	roomID, teamID, qID uuid.UUID,
	idemKey string,
	sub json.RawMessage,
	lockedBy string,
	actorMemberID uuid.UUID,
	fromAuto bool,
) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	var (
		teamOutcome   *TeamQuestionOutcome
		revealPayload *QuestionRevealPayload
		elimPlayers   []uuid.UUID
		elimTeams     []uuid.UUID
		matchResult   *RoomResultDetail
	)

	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if state.Room.Status != RoomStatusPlaying || state.Session == nil || state.Session.RoundPhase != RoundPhaseQuestionActive {
			if fromAuto {
				return nil, nil
			}
			return nil, apperr.New(apperr.ErrQuestionExpired, http.StatusBadRequest, nil)
		}
		currQ, ok := currentSessionQuestion(state)
		if !ok || currQ.ID != qID {
			if fromAuto {
				return nil, nil
			}
			return nil, apperr.New(apperr.ErrQuestionExpired, http.StatusBadRequest, nil)
		}
		tIdx := findTeamIndexByID(state.Teams, teamID)
		if tIdx < 0 || state.Teams[tIdx].Status == TeamStatusEliminated {
			return nil, apperr.New(apperr.ErrPlayerEliminated, http.StatusBadRequest, nil)
		}

		// Idempotent: if this team already locked an answer for currQ.ID, do not double-score.
		for _, a := range state.Answers {
			if a.SessionQuestionID == currQ.ID && a.SessionPlayerID == nil && a.TeamID != nil && *a.TeamID == teamID {
				return &RoomMutationPlan{}, nil
			}
		}

		plan := &RoomMutationPlan{UpdateSession: true}
		out, err := s.applyTeamConsensusAnswerLocked(state, tIdx, currQ, idemKey, sub, lockedBy, now, plan)
		if err != nil {
			return nil, err
		}
		teamOutcome = &out

		if state.Room.Config.Rules.EarlyCloseOnAllSubmit && allActiveTeamsLocked(state, currQ.ID) {
			rev, ep, et, res := s.resolveActiveQuestionInPlace(state, now, plan)
			revealPayload = &rev
			elimPlayers = ep
			elimTeams = et
			matchResult = res
		}
		return plan, nil
	})
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	if teamOutcome != nil {
		s.broker.Publish(ctx, WSEnvelope{
			Event:        EventAnswerAccepted,
			Version:      sessionVersionOrOne(newState.Session),
			RoomID:       roomID,
			SessionID:    newState.Room.ActiveSessionID,
			ServerTime:   now,
			Payload:      map[string]any{"questionId": qID, "teamId": teamID, "lockedBy": lockedBy},
			TargetTeamID: &teamID,
			IncludeHost:  false,
		})
	}
	if revealPayload != nil {
		s.publishRevealAndLeaderboard(ctx, newState, *revealPayload, elimPlayers, elimTeams, matchResult, now)
	}
	s.syncAndBroadcastState(ctx, newState, nil)

	viewer := findViewerMember(newState.Members, nil, "")
	if actorMemberID != uuid.Nil {
		if mIdx := findMemberIndexByID(newState.Members, actorMemberID); mIdx >= 0 {
			m := newState.Members[mIdx]
			viewer = &m
		}
	}
	return s.buildPublicSnapshot(ctx, newState, viewer), nil
}

func (s *Service) applyTeamConsensusAnswerLocked(
	state *HotRoomState,
	tIdx int,
	currQ game.SessionQuestionSnapshot,
	idemKey string,
	sub json.RawMessage,
	lockedBy string,
	now time.Time,
	plan *RoomMutationPlan,
) (TeamQuestionOutcome, error) {
	eval, err := s.engine.Evaluate(currQ.Type, currQ.AnswerSchema, currQ.Settings, sub)
	if err != nil {
		return TeamQuestionOutcome{}, err
	}
	windowMs := speedWindowMs(state.Room.Config.Rules, currQ.Settings)
	latencyMs := computeClampedLatencyMs(state.Session.QuestionStartedAt, now, windowMs)

	tm := &state.Teams[tIdx]
	scoreOut := s.scorer.Evaluate(game.ScoreInput{
		Settings:      currQ.Settings,
		Evaluation:    eval,
		Rules:         state.Room.Config.Rules.ToSessionRules(),
		SpeedWindowMs: windowMs,
		LatencyMs:     latencyMs,
		CurrentScore:  tm.Score,
		CurrentStreak: tm.Streak,
	})

	tm.Score += scoreOut.TotalDelta
	tm.Streak = scoreOut.NewStreak

	tid := tm.ID
	ans := RoomAnswerRecord{
		ID:                uuid.New(),
		SessionID:         state.Session.ID,
		SessionQuestionID: currQ.ID,
		SessionPlayerID:   nil, // consensus unified team row!
		TeamID:            &tid,
		IdempotencyKey:    idemKey,
		Submission:        sub,
		CanonicalKey:      eval.CanonicalKey,
		IsCorrect:         eval.IsCorrect,
		CorrectnessRatio:  eval.CorrectnessRatio,
		LatencyMs:         int(latencyMs),
		PointsAwarded:     scoreOut.TotalDelta,
		ScoreBreakdown:    scoreOut.Breakdown,
		AnsweredAt:        now,
	}
	state.Answers = append(state.Answers, ans)
	state.Session.Version++

	plan.UpsertTeams = append(plan.UpsertTeams, *tm)
	plan.UpsertAnswers = append(plan.UpsertAnswers, ans)

	// Mirror consensus points & accuracy onto every non-eliminated member on that team.
	for pIdx := range state.Players {
		p := &state.Players[pIdx]
		if p.TeamID != nil && *p.TeamID == tid && p.Status != "eliminated" {
			p.Score += scoreOut.TotalDelta
			p.Streak = scoreOut.NewStreak
			if scoreOut.NewStreak > p.BestStreak {
				p.BestStreak = scoreOut.NewStreak
			}
			p.AnsweredCount++
			if eval.IsCorrect {
				p.CorrectCount++
			}
			p.TotalLatencyMs += latencyMs
			plan.UpsertSessionPlayers = append(plan.UpsertSessionPlayers, *p)
		}
	}
	if scoreOut.TotalDelta != 0 {
		plan.InsertScoreEvents = append(plan.InsertScoreEvents, ScoreEventRecord{
			ID:                uuid.New(),
			SessionID:         state.Session.ID,
			TeamID:            &tid,
			SessionQuestionID: &currQ.ID,
			PointsDelta:       scoreOut.TotalDelta,
			Reason:            lockedBy,
			CreatedAt:         now,
		})
	}

	return TeamQuestionOutcome{
		TeamID:           tid,
		LockedBy:         lockedBy,
		Submission:       sub,
		IsCorrect:        eval.IsCorrect,
		CorrectnessRatio: eval.CorrectnessRatio,
		PointsDelta:      scoreOut.TotalDelta,
		ScoreBreakdown:   scoreOut.Breakdown,
		NewScore:         tm.Score,
		NewStreak:        tm.Streak,
		RemainingLives:   tm.RemainingLives,
	}, nil
}

func (s *Service) finalizeConsensusDraftsAtRevealLocked(ctx context.Context, state *HotRoomState, now time.Time, plan *RoomMutationPlan) {
	if state.Room.Mode != ModeTeamCoop || state.Room.Config.TeamConfig.TeamAnswerPolicy != TeamPolicyConsensusCoop || state.Session == nil {
		return
	}
	currQ, ok := currentSessionQuestion(state)
	if !ok {
		return
	}
	for tIdx := range state.Teams {
		tm := state.Teams[tIdx]
		if tm.Status == TeamStatusEliminated {
			continue
		}
		if hasTeamAnsweredQuestion(state.Answers, tm.ID, currQ.ID) {
			continue
		}
		drafts := filterEligibleTeamDrafts(
			*state,
			tm.ID,
			s.broker.ListTeamDrafts(ctx, state.Room.ID, state.Session.ID, currQ.ID, tm.ID),
			now,
		)
		if len(drafts) == 0 {
			continue
		}
		bestSub := selectPluralityDraft(drafts, tm.CaptainMemberID)
		if len(bestSub) == 0 {
			continue
		}
		_, _ = s.applyTeamConsensusAnswerLocked(
			state, tIdx, currQ, "deadline:"+currQ.ID.String()+":"+tm.ID.String(), bestSub, "deadline_plurality", now, plan,
		)
	}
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
		for tIdx := range state.Teams {
			tm := &state.Teams[tIdx]
			if tm.Status == TeamStatusEliminated {
				continue
			}
			teamPlayerCount := 0
			for _, p := range state.Players {
				if p.TeamID != nil && *p.TeamID == tm.ID && p.Status != "eliminated" {
					teamPlayerCount++
				}
			}
			if teamPlayerCount == 0 {
				continue
			}
			var teamAns *RoomAnswerRecord
			for i := range state.Answers {
				if state.Answers[i].SessionQuestionID == currQ.ID && state.Answers[i].SessionPlayerID == nil &&
					state.Answers[i].TeamID != nil && *state.Answers[i].TeamID == tm.ID {
					teamAns = &state.Answers[i]
					break
				}
			}
			wrongOrTimeout := false
			if teamAns == nil {
				wrongOrTimeout = true
				tm.Streak = 0
				tid := tm.ID
				tAns := RoomAnswerRecord{
					ID:                uuid.New(),
					SessionID:         state.Session.ID,
					SessionQuestionID: currQ.ID,
					SessionPlayerID:   nil,
					TeamID:            &tid,
					IdempotencyKey:    "timeout:" + currQ.ID.String() + ":" + tid.String(),
					Submission:        json.RawMessage(`{}`),
					TimedOut:          true,
					AnsweredAt:        now,
				}
				state.Answers = append(state.Answers, tAns)
				plan.UpsertAnswers = append(plan.UpsertAnswers, tAns)
				for pIdx := range state.Players {
					p := &state.Players[pIdx]
					if p.TeamID != nil && *p.TeamID == tid && p.Status != "eliminated" {
						p.Streak = 0
						plan.UpsertSessionPlayers = append(plan.UpsertSessionPlayers, *p)
					}
				}
			} else if !teamAns.IsCorrect {
				wrongOrTimeout = true
			}

			if hasLives && wrongOrTimeout && tm.RemainingLives > 0 {
				tm.RemainingLives--
				if tm.RemainingLives <= 0 {
					tm.RemainingLives = 0
					tm.Status = TeamStatusEliminated
					elimTeams = append(elimTeams, tm.ID)
				}
				for pIdx := range state.Players {
					if state.Players[pIdx].TeamID != nil && *state.Players[pIdx].TeamID == tm.ID && state.Players[pIdx].Status != "eliminated" {
						state.Players[pIdx].RemainingLives = tm.RemainingLives
						if tm.RemainingLives <= 0 {
							state.Players[pIdx].Status = "eliminated"
							if state.Players[pIdx].RoomMemberID != nil {
								elimPlayers = append(elimPlayers, *state.Players[pIdx].RoomMemberID)
							}
						}
						plan.UpsertSessionPlayers = append(plan.UpsertSessionPlayers, state.Players[pIdx])
					}
				}
			}
			plan.UpsertTeams = append(plan.UpsertTeams, *tm)
		}
	} else {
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
		if checkSurvival && totalMembers > 0 && alive == 0 {
			if tm.Status != TeamStatusEliminated {
				tm.Status = TeamStatusEliminated
				elimTeams = append(elimTeams, tm.ID)
			}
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

func (s *Service) publishQuestionShow(ctx context.Context, state HotRoomState, now time.Time) {
	if state.Session == nil || state.Session.CurrentQuestionIndex < 0 || state.Session.CurrentQuestionIndex >= len(state.Questions) {
		return
	}
	currQ := state.Questions[state.Session.CurrentQuestionIndex]
	dto := game.BuildPublicQuestionDTO(currQ, nil)
	s.broker.Publish(ctx, WSEnvelope{
		Event:      EventQuestionShow,
		Version:    sessionVersionOrOne(state.Session),
		RoomID:     state.Room.ID,
		SessionID:  &state.Session.ID,
		ServerTime: now,
		Payload: map[string]any{
			"questionIndex":      state.Session.CurrentQuestionIndex,
			"totalQuestions":     state.Session.TotalQuestions,
			"questionStartedAt":  state.Session.QuestionStartedAt,
			"questionDeadlineAt": state.Session.QuestionDeadlineAt,
			"question":           dto,
		},
	})
}

func (s *Service) publishRevealAndLeaderboard(
	ctx context.Context,
	state HotRoomState,
	reveal QuestionRevealPayload,
	elimPlayers []uuid.UUID,
	elimTeams []uuid.UUID,
	matchResult *RoomResultDetail,
	now time.Time,
) {
	for _, mid := range elimPlayers {
		s.broker.Publish(ctx, WSEnvelope{
			Event:      EventPlayerEliminated,
			Version:    sessionVersionOrOne(state.Session),
			RoomID:     state.Room.ID,
			SessionID:  state.Room.ActiveSessionID,
			ServerTime: now,
			Payload:    map[string]any{"memberId": mid},
		})
	}
	for _, tid := range elimTeams {
		s.broker.Publish(ctx, WSEnvelope{
			Event:      EventTeamEliminated,
			Version:    sessionVersionOrOne(state.Session),
			RoomID:     state.Room.ID,
			SessionID:  state.Room.ActiveSessionID,
			ServerTime: now,
			Payload:    map[string]any{"teamId": tid},
		})
	}

	// Emit private personalized answer:result per active participant/observer.
	for _, m := range state.Members {
		if m.Status != MemberStatusActive {
			continue
		}
		personalized := personalizeRevealForMember(reveal, state, m.ID)
		mid := m.ID
		s.broker.Publish(ctx, WSEnvelope{
			Event:          EventAnswerResult,
			Version:        sessionVersionOrOne(state.Session),
			RoomID:         state.Room.ID,
			SessionID:      state.Room.ActiveSessionID,
			ServerTime:     now,
			Payload:        personalized,
			TargetMemberID: &mid,
		})
	}

	lb, tlb := buildLeaderboards(state, nil)
	s.broker.Publish(ctx, WSEnvelope{
		Event:      EventLeaderboardUpdate,
		Version:    sessionVersionOrOne(state.Session),
		RoomID:     state.Room.ID,
		SessionID:  state.Room.ActiveSessionID,
		ServerTime: now,
		Payload: map[string]any{
			"leaderboard":     lb,
			"teamLeaderboard": tlb,
		},
	})

	if matchResult != nil {
		s.broadcastFinish(ctx, state, *matchResult, now)
	}
}

func (s *Service) broadcastFinish(ctx context.Context, state HotRoomState, result RoomResultDetail, now time.Time) {
	s.broker.Publish(ctx, WSEnvelope{
		Event:      EventGameFinish,
		Version:    sessionVersionOrOne(state.Session),
		RoomID:     state.Room.ID,
		SessionID:  &result.SessionID,
		ServerTime: now,
		Payload:    result,
	})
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
		// Find oldest connected non-eliminated teammate for acting captain promotion.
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
		if newCaptainID != nil {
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
	}

	// Also check if shrunk online denominator causes an existing consensus_coop draft to pass >50%!
	if state.Room.Config.TeamConfig.ConsensusRule == ConsensusMajorityVote {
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
					_, _ = s.commitTeamConsensusAnswer(
						ctx, state.Room.ID, tm.ID, currQ.ID, "consensus:"+currQ.ID.String()+":"+tm.ID.String(),
						d.Submission, "majority_vote", d.MemberID, true,
					)
					break
				}
			}
		}
	}
}

func (s *Service) buildResultDetail(loaded LoadedRoomResult, viewer *RoomMemberRecord) RoomResultDetail {
	lb, tlb := buildLeaderboardsFromSlices(loaded.Room, loaded.Players, loaded.Teams, loaded.Session.ForfeitedByMemberID, nil)

	// Viewer scope for personal accuracy/topic breakdown (falls back cleanly to top player or empty when non-playing host).
	var viewerPlayer game.SessionPlayerRecord
	var viewerAnswers []game.PlayerAnswerRecord
	var targetPlayerID *uuid.UUID
	var targetTeamID *uuid.UUID
	if viewer != nil {
		if pIdx := findSessionPlayerIndexByMember(loaded.Players, viewer.ID); pIdx >= 0 {
			p := loaded.Players[pIdx]
			pid := p.ID
			targetPlayerID = &pid
			targetTeamID = p.TeamID
			viewerPlayer = game.SessionPlayerRecord{
				ID:             p.ID,
				SessionID:      p.SessionID,
				DisplayName:    p.DisplayName,
				RemainingLives: p.RemainingLives,
				Status:         p.Status,
				Score:          p.Score,
				Streak:         p.Streak,
				BestStreak:     p.BestStreak,
				CorrectCount:   p.CorrectCount,
				AnsweredCount:  p.AnsweredCount,
				TotalLatencyMs: p.TotalLatencyMs,
				JoinedAt:       p.JoinedAt,
			}
		}
	} else if len(loaded.Players) > 0 {
		// Server-wide persisted summary represents session totals / top performer cleanly.
		p := loaded.Players[0]
		pid := p.ID
		targetPlayerID = &pid
		targetTeamID = p.TeamID
		viewerPlayer = game.SessionPlayerRecord{
			ID:             p.ID,
			SessionID:      p.SessionID,
			DisplayName:    p.DisplayName,
			Score:          p.Score,
			BestStreak:     p.BestStreak,
			CorrectCount:   p.CorrectCount,
			AnsweredCount:  p.AnsweredCount,
			TotalLatencyMs: p.TotalLatencyMs,
		}
	}

	isConsensus := loaded.Room.Mode == ModeTeamCoop && loaded.Room.Config.TeamConfig.TeamAnswerPolicy == TeamPolicyConsensusCoop
	ansByQ := make(map[uuid.UUID]RoomAnswerRecord, len(loaded.Questions))
	for _, a := range loaded.Answers {
		matched := false
		if isConsensus && targetTeamID != nil && a.SessionPlayerID == nil && a.TeamID != nil && *a.TeamID == *targetTeamID {
			matched = true
		} else if !isConsensus && targetPlayerID != nil && a.SessionPlayerID != nil && *a.SessionPlayerID == *targetPlayerID {
			matched = true
		}
		if matched {
			ansByQ[a.SessionQuestionID] = a
			viewerAnswers = append(viewerAnswers, game.PlayerAnswerRecord{
				ID:                a.ID,
				SessionID:         a.SessionID,
				SessionQuestionID: a.SessionQuestionID,
				Submission:        a.Submission,
				IsCorrect:         a.IsCorrect,
				CorrectnessRatio:  a.CorrectnessRatio,
				LatencyMs:         a.LatencyMs,
				PointsAwarded:     a.PointsAwarded,
				ScoreBreakdown:    a.ScoreBreakdown,
				TimedOut:          a.TimedOut,
				AnsweredAt:        a.AnsweredAt,
			})
		}
	}

	started := loaded.Session.CreatedAt
	if loaded.Session.StartedAt != nil {
		started = *loaded.Session.StartedAt
	}
	ended := s.clock.Now().UTC()
	if loaded.Session.EndedAt != nil {
		ended = *loaded.Session.EndedAt
	}

	summary, breakdown := game.ComputeResultForScope(
		true, loaded.Room.Config.Rules.ToSessionRules(), started, ended, loaded.Questions, viewerAnswers, viewerPlayer,
	)
	if len(loaded.TopicBreakdown) > 0 && viewer == nil {
		breakdown = loaded.TopicBreakdown
	}

	var coopMet *bool
	if loaded.Room.Mode == ModeTeamCoop && (loaded.Room.Config.TeamConfig.CoopTargetScore > 0 || loaded.Room.Config.TeamConfig.CoopTargetAccuracy > 0) {
		metScore := loaded.Room.Config.TeamConfig.CoopTargetScore == 0
		if !metScore && len(tlb) > 0 && tlb[0].Score >= loaded.Room.Config.TeamConfig.CoopTargetScore {
			metScore = true
		}
		metAcc := loaded.Room.Config.TeamConfig.CoopTargetAccuracy == 0 || summary.AccuracyPercent >= float64(loaded.Room.Config.TeamConfig.CoopTargetAccuracy)
		resBool := metScore && metAcc
		coopMet = &resBool
	}

	reviews := make([]RoomQuestionReviewItem, 0, len(loaded.Questions))
	for _, q := range loaded.Questions {
		item := RoomQuestionReviewItem{
			QuestionID:   q.ID,
			OrderIndex:   q.OrderIndex,
			Type:         q.Type,
			TopicTitle:   q.TopicTitle,
			Content:      q.PublicContent,
			AnswerSchema: q.AnswerSchema,
			Explanation:  q.Explanation,
			OptionCounts: computeQuestionHistogram(loaded.Answers, q.ID),
		}
		if a, ok := ansByQ[q.ID]; ok {
			ic := a.IsCorrect
			cr := a.CorrectnessRatio
			item.YourSubmission = a.Submission
			item.IsCorrect = &ic
			item.CorrectnessRatio = &cr
			item.PointsAwarded = a.PointsAwarded
			item.LatencyMs = a.LatencyMs
			item.TimedOut = a.TimedOut
		}
		reviews = append(reviews, item)
	}

	return RoomResultDetail{
		RoomID:              loaded.Room.ID,
		RoomCode:            loaded.Room.Code,
		SessionID:           loaded.Session.ID,
		QuizTitle:           loaded.Session.QuizTitle,
		Mode:                loaded.Room.Mode,
		HostParticipates:    loaded.Room.HostParticipates,
		CompletedAt:         ended,
		ForfeitedByMemberID: loaded.Session.ForfeitedByMemberID,
		CoopTargetMet:       coopMet,
		Summary:             summary,
		Rankings:            lb,
		TeamRankings:        tlb,
		TopicBreakdown:      breakdown,
		QuestionReviews:     reviews,
	}
}

func currentSessionQuestion(state *HotRoomState) (game.SessionQuestionSnapshot, bool) {
	if state.Session == nil || state.Session.CurrentQuestionIndex < 0 || state.Session.CurrentQuestionIndex >= len(state.Questions) {
		return game.SessionQuestionSnapshot{}, false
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

func computeClampedLatencyMs(startedAt *time.Time, now time.Time, maxWindowMs int64) int64 {
	if startedAt == nil || !now.After(*startedAt) {
		return 0
	}
	ms := now.Sub(*startedAt).Milliseconds()
	if maxWindowMs > 0 && ms > maxWindowMs {
		return maxWindowMs
	}
	return ms
}

func allActivePlayersSubmitted(state *HotRoomState, qID uuid.UUID) bool {
	for _, p := range state.Players {
		if p.Status == "eliminated" {
			continue
		}
		found := false
		for _, a := range state.Answers {
			if a.SessionQuestionID == qID && a.SessionPlayerID != nil && *a.SessionPlayerID == p.ID {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return len(state.Players) > 0
}

func allActiveTeamsLocked(state *HotRoomState, qID uuid.UUID) bool {
	for _, tm := range state.Teams {
		if tm.Status == TeamStatusEliminated {
			continue
		}
		// Only teams with at least one active non-eliminated member block completion.
		hasAlive := false
		for _, p := range state.Players {
			if p.TeamID != nil && *p.TeamID == tm.ID && p.Status != "eliminated" {
				hasAlive = true
				break
			}
		}
		if !hasAlive {
			continue
		}
		if !hasTeamAnsweredQuestion(state.Answers, tm.ID, qID) {
			return false
		}
	}
	return true
}

func hasTeamAnsweredQuestion(answers []RoomAnswerRecord, teamID, qID uuid.UUID) bool {
	for _, a := range answers {
		if a.SessionQuestionID == qID && a.SessionPlayerID == nil && a.TeamID != nil && *a.TeamID == teamID {
			return true
		}
	}
	return false
}

func countOnlineTeamPlayers(state HotRoomState, teamID uuid.UUID, now time.Time) int {
	cnt := 0
	for _, p := range state.Players {
		if p.TeamID == nil || *p.TeamID != teamID || p.Status == "eliminated" || p.RoomMemberID == nil {
			continue
		}
		mIdx := findMemberIndexByID(state.Members, *p.RoomMemberID)
		if mIdx < 0 || state.Members[mIdx].Status != MemberStatusActive {
			continue
		}
		if !isMemberDisconnectedPast(state.Members[mIdx], now, DisconnectGraceWindow) {
			cnt++
		}
	}
	return cnt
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
		if mIdx < 0 {
			dropped = append(dropped, *p.RoomMemberID)
			continue
		}
		if isMemberDisconnectedPast(state.Members[mIdx], now, DisconnectGraceWindow) {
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
	// Both disconnected > 10s: terminate match without awarding unfair forfeit to either side.
	return nil, true
}

func filterEligibleTeamDrafts(state HotRoomState, teamID uuid.UUID, drafts []TeamDraftEntry, now time.Time) []TeamDraftEntry {
	out := make([]TeamDraftEntry, 0, len(drafts))
	for _, d := range drafts {
		if d.TeamID != teamID {
			continue
		}
		mIdx := findMemberIndexByID(state.Members, d.MemberID)
		if mIdx < 0 || state.Members[mIdx].Status != MemberStatusActive {
			continue
		}
		if state.Members[mIdx].TeamID == nil || *state.Members[mIdx].TeamID != teamID {
			continue
		}
		if isMemberDisconnectedPast(state.Members[mIdx], now, DisconnectGraceWindow) {
			continue
		}
		pIdx := findSessionPlayerIndexByMember(state.Players, d.MemberID)
		if pIdx < 0 || state.Players[pIdx].Status == "eliminated" {
			continue
		}
		out = append(out, d)
	}
	return out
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

func selectPluralityDraft(drafts []TeamDraftEntry, captainID *uuid.UUID) json.RawMessage {
	if len(drafts) == 0 {
		return nil
	}
	type keyStats struct {
		count    int
		earliest time.Time
		sub      json.RawMessage
	}
	stats := make(map[string]*keyStats, len(drafts))
	captainKey := ""
	for _, d := range drafts {
		if d.CanonicalKey == "" {
			continue
		}
		st, exists := stats[d.CanonicalKey]
		if !exists {
			stats[d.CanonicalKey] = &keyStats{
				count:    1,
				earliest: d.UpdatedAt,
				sub:      d.Submission,
			}
		} else {
			st.count++
			if d.UpdatedAt.Before(st.earliest) {
				st.earliest = d.UpdatedAt
				st.sub = d.Submission
			}
		}
		if captainID != nil && d.MemberID == *captainID {
			captainKey = d.CanonicalKey
		}
	}
	bestKey := ""
	var best *keyStats
	for k, st := range stats {
		if best == nil || st.count > best.count {
			bestKey = k
			best = st
			continue
		}
		if st.count == best.count {
			if k == captainKey {
				bestKey = k
				best = st
			} else if bestKey != captainKey {
				if st.earliest.Before(best.earliest) || (st.earliest.Equal(best.earliest) && k < bestKey) {
					bestKey = k
					best = st
				}
			}
		}
	}
	if best == nil {
		return nil
	}
	return best.sub
}

func computeQuestionHistogram(answers []RoomAnswerRecord, qID uuid.UUID) []OptionHistogramItem {
	counts := make(map[string]int)
	for _, a := range answers {
		if a.SessionQuestionID != qID || a.TimedOut || a.CanonicalKey == "" {
			continue
		}
		counts[a.CanonicalKey]++
	}
	if len(counts) == 0 {
		return nil
	}
	out := make([]OptionHistogramItem, 0, len(counts))
	for k, c := range counts {
		out = append(out, OptionHistogramItem{Key: k, Count: c})
	}
	slices.SortFunc(out, func(a, b OptionHistogramItem) int {
		if a.Count != b.Count {
			if a.Count > b.Count {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Key, b.Key)
	})
	return out
}

func personalizeRevealForMember(rev QuestionRevealPayload, state HotRoomState, memberID uuid.UUID) QuestionRevealPayload {
	out := rev
	if state.Session == nil || rev.QuestionIndex < 0 || rev.QuestionIndex >= len(state.Questions) {
		return out
	}
	currQ := state.Questions[rev.QuestionIndex]
	pIdx := findSessionPlayerIndexByMember(state.Players, memberID)
	if pIdx < 0 {
		return out
	}
	p := state.Players[pIdx]

	if state.Room.Mode == ModeTeamCoop && state.Room.Config.TeamConfig.TeamAnswerPolicy == TeamPolicyConsensusCoop && p.TeamID != nil {
		if tIdx := findTeamIndexByID(state.Teams, *p.TeamID); tIdx >= 0 {
			tm := state.Teams[tIdx]
			for _, a := range state.Answers {
				if a.SessionQuestionID == currQ.ID && a.SessionPlayerID == nil && a.TeamID != nil && *a.TeamID == tm.ID {
					out.TeamOutcome = &TeamQuestionOutcome{
						TeamID:           tm.ID,
						LockedBy:         consensusLockedByLabel(a.IdempotencyKey),
						Submission:       a.Submission,
						IsCorrect:        a.IsCorrect,
						CorrectnessRatio: a.CorrectnessRatio,
						PointsDelta:      a.PointsAwarded,
						ScoreBreakdown:   a.ScoreBreakdown,
						NewScore:         tm.Score,
						NewStreak:        tm.Streak,
						RemainingLives:   tm.RemainingLives,
						Eliminated:       tm.Status == TeamStatusEliminated,
					}
					out.YourResult = &MemberQuestionOutcome{
						MemberID:         memberID,
						IsCorrect:        a.IsCorrect,
						CorrectnessRatio: a.CorrectnessRatio,
						PointsDelta:      a.PointsAwarded,
						ScoreBreakdown:   a.ScoreBreakdown,
						NewScore:         p.Score,
						NewStreak:        p.Streak,
						RemainingLives:   p.RemainingLives,
						Eliminated:       p.Status == "eliminated",
						TimedOut:         a.TimedOut,
					}
					return out
				}
			}
		}
	}

	for _, a := range state.Answers {
		if a.SessionQuestionID == currQ.ID && a.SessionPlayerID != nil && *a.SessionPlayerID == p.ID {
			out.YourResult = &MemberQuestionOutcome{
				MemberID:         memberID,
				IsCorrect:        a.IsCorrect,
				CorrectnessRatio: a.CorrectnessRatio,
				PointsDelta:      a.PointsAwarded,
				ScoreBreakdown:   a.ScoreBreakdown,
				NewScore:         p.Score,
				NewStreak:        p.Streak,
				RemainingLives:   p.RemainingLives,
				Eliminated:       p.Status == "eliminated",
				TimedOut:         a.TimedOut,
			}
			return out
		}
	}
	return out
}

func buildLeaderboards(state HotRoomState, submitted map[uuid.UUID]bool) ([]PublicLeaderboardEntry, []PublicTeamLeaderboardEntry) {
	var forfeited *uuid.UUID
	if state.Session != nil {
		forfeited = state.Session.ForfeitedByMemberID
	}
	return buildLeaderboardsFromSlices(state.Room, state.Players, state.Teams, forfeited, submitted)
}

func buildLeaderboardsFromSlices(
	rm RoomRecord, players []RoomSessionPlayerRecord, teams []RoomTeamRecord, forfeitedBy *uuid.UUID, submitted map[uuid.UUID]bool,
) ([]PublicLeaderboardEntry, []PublicTeamLeaderboardEntry) {
	lb := make([]PublicLeaderboardEntry, 0, len(players))
	for _, p := range players {
		mid := uuid.Nil
		if p.RoomMemberID != nil {
			mid = *p.RoomMemberID
		}
		lb = append(lb, PublicLeaderboardEntry{
			MemberID:       mid,
			DisplayName:    p.DisplayName,
			TeamID:         p.TeamID,
			Score:          p.Score,
			Streak:         p.Streak,
			BestStreak:     p.BestStreak,
			RemainingLives: p.RemainingLives,
			Status:         p.Status,
			CorrectCount:   p.CorrectCount,
			AnsweredCount:  p.AnsweredCount,
			TotalLatencyMs: p.TotalLatencyMs,
			HasSubmitted:   submitted != nil && submitted[p.ID],
		})
	}
	SortLeaderboardEntries(lb, forfeitedBy)

	var tlb []PublicTeamLeaderboardEntry
	if rm.Mode == ModeTeamCoop && len(teams) > 0 {
		tlb = make([]PublicTeamLeaderboardEntry, 0, len(teams))
		for _, tm := range teams {
			mCnt := 0
			subCnt := 0
			for _, p := range players {
				if p.TeamID != nil && *p.TeamID == tm.ID {
					mCnt++
					if submitted != nil && submitted[p.ID] {
						subCnt++
					}
				}
			}
			tlb = append(tlb, PublicTeamLeaderboardEntry{
				TeamID:         tm.ID,
				Name:           tm.Name,
				Color:          tm.Color,
				Score:          tm.Score,
				Streak:         tm.Streak,
				RemainingLives: tm.RemainingLives,
				Status:         tm.Status,
				MemberCount:    mCnt,
				SubmittedCount: subCnt,
			})
		}
		SortTeamLeaderboardEntries(tlb)
	}
	return lb, tlb
}

func consensusLockedByLabel(idemKey string) string {
	if strings.HasPrefix(idemKey, "consensus:") {
		return "majority_vote"
	}
	if strings.HasPrefix(idemKey, "deadline:") {
		return "deadline_plurality"
	}
	return "captain_lock"
}
