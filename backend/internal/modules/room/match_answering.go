package room

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/quizplay"
)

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
		if err := ensureGuestRoomScope(caller, state.Room); err != nil {
			return nil, err
		}
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}
		currQ, err := validateActiveIndividualQuestionState(state, input.QuestionID, now)
		if err != nil {
			return nil, err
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
			return nil, apperr.Conflict(apperr.ErrPlayerEliminated, nil)
		}
		if strings.TrimSpace(input.IdempotencyKey) == "" {
			return nil, apperr.Validation(map[string]any{"field": "idempotencyKey"})
		}

		for _, a := range state.Answers {
			if a.IdempotencyKey == input.IdempotencyKey || (a.SessionQuestionID == currQ.ID && a.SessionPlayerID != nil && *a.SessionPlayerID == state.Players[pIdx].ID) {
				return &RoomMutationPlan{}, nil
			}
		}

		plan, err := s.gradeIndividualAnswerLocked(state, pIdx, actorMember.ID, currQ, input, now)
		if err != nil {
			return nil, err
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

func validateActiveIndividualQuestionState(state *HotRoomState, qID uuid.UUID, now time.Time) (contracts.SessionQuestionSnapshot, error) {
	if state.Room.Status != RoomStatusPlaying || state.Session == nil {
		return contracts.SessionQuestionSnapshot{}, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "match_not_active"})
	}
	if state.Room.Mode == ModeTeamCoop && state.Room.Config.TeamConfig.TeamAnswerPolicy == TeamPolicyConsensusCoop {
		return contracts.SessionQuestionSnapshot{}, apperr.Validation(map[string]any{"reason": "use_team_draft"})
	}
	if state.Session.RoundPhase != RoundPhaseQuestionActive {
		return contracts.SessionQuestionSnapshot{}, apperr.Conflict(apperr.ErrQuestionExpired, nil)
	}
	if state.Session.QuestionDeadlineAt != nil && !now.Before(*state.Session.QuestionDeadlineAt) {
		return contracts.SessionQuestionSnapshot{}, apperr.Conflict(apperr.ErrQuestionExpired, nil)
	}
	currQ, ok := currentSessionQuestion(state)
	if !ok || currQ.ID != qID {
		return contracts.SessionQuestionSnapshot{}, apperr.Conflict(apperr.ErrQuestionExpired, map[string]any{"reason": "question_mismatch"})
	}
	return currQ, nil
}

func (s *Service) gradeIndividualAnswerLocked(
	state *HotRoomState,
	pIdx int,
	memberID uuid.UUID,
	currQ contracts.SessionQuestionSnapshot,
	input SubmitRoomAnswerInput,
	now time.Time,
) (*RoomMutationPlan, error) {
	eval, err := s.engine.Evaluate(currQ.Type, currQ.AnswerSchema, currQ.Settings, input.Submission)
	if err != nil {
		return nil, err
	}

	windowMs := speedWindowMs(state.Room.Config.Rules, currQ.Settings)
	latencyMs := quizplay.ComputeClampedLatencyMs(state.Session.QuestionStartedAt, now, windowMs)

	scoreOut := s.scorer.Evaluate(quizplay.ScoreInput{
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
		RoomMemberID:      &memberID,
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
	return plan, nil
}

// SubmitTeamDraft records a teammate's consensus draft in Redis and auto-locks on >50% online majority when enabled.
func (s *Service) SubmitTeamDraft(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string, input SubmitTeamDraftInput) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	state, err := s.loadRoomStateFast(ctx, roomID)
	if err != nil {
		return PublicRoomSnapshot{}, err
	}
	if err := ensureGuestRoomScope(caller, state.Room); err != nil {
		return PublicRoomSnapshot{}, err
	}
	if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
		return PublicRoomSnapshot{}, err
	}
	currQ, err := validateActiveConsensusState(&state, input.QuestionID, now)
	if err != nil {
		return PublicRoomSnapshot{}, err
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
		return PublicRoomSnapshot{}, apperr.Conflict(apperr.ErrPlayerEliminated, nil)
	}
	pIdx := findSessionPlayerIndexByMember(state.Players, viewer.ID)
	if pIdx < 0 || state.Players[pIdx].Status == "eliminated" {
		return PublicRoomSnapshot{}, apperr.Conflict(apperr.ErrPlayerEliminated, nil)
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
	if err := ensureGuestRoomScope(caller, state.Room); err != nil {
		return PublicRoomSnapshot{}, err
	}
	if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
		return PublicRoomSnapshot{}, err
	}
	if _, err := validateActiveConsensusState(&state, input.QuestionID, now); err != nil {
		return PublicRoomSnapshot{}, err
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
		return PublicRoomSnapshot{}, apperr.Conflict(apperr.ErrPlayerEliminated, nil)
	}
	pIdx := findSessionPlayerIndexByMember(state.Players, viewer.ID)
	if pIdx < 0 || state.Players[pIdx].Status == "eliminated" {
		return PublicRoomSnapshot{}, apperr.Conflict(apperr.ErrPlayerEliminated, nil)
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

func validateActiveConsensusState(state *HotRoomState, qID uuid.UUID, now time.Time) (contracts.SessionQuestionSnapshot, error) {
	if state.Room.Status != RoomStatusPlaying || state.Session == nil {
		return contracts.SessionQuestionSnapshot{}, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "match_not_active"})
	}
	if state.Room.Mode != ModeTeamCoop || state.Room.Config.TeamConfig.TeamAnswerPolicy != TeamPolicyConsensusCoop {
		return contracts.SessionQuestionSnapshot{}, apperr.Validation(map[string]any{"reason": "requires_consensus_coop"})
	}
	if state.Session.RoundPhase != RoundPhaseQuestionActive {
		return contracts.SessionQuestionSnapshot{}, apperr.Conflict(apperr.ErrQuestionExpired, nil)
	}
	if state.Session.QuestionDeadlineAt != nil && !now.Before(*state.Session.QuestionDeadlineAt) {
		return contracts.SessionQuestionSnapshot{}, apperr.Conflict(apperr.ErrQuestionExpired, nil)
	}
	currQ, ok := currentSessionQuestion(state)
	if !ok || currQ.ID != qID {
		return contracts.SessionQuestionSnapshot{}, apperr.Conflict(apperr.ErrQuestionExpired, nil)
	}
	return currQ, nil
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
			return nil, apperr.Conflict(apperr.ErrQuestionExpired, nil)
		}
		currQ, ok := currentSessionQuestion(state)
		if !ok || currQ.ID != qID {
			if fromAuto {
				return nil, nil
			}
			return nil, apperr.Conflict(apperr.ErrQuestionExpired, nil)
		}
		tIdx := findTeamIndexByID(state.Teams, teamID)
		if tIdx < 0 || state.Teams[tIdx].Status == TeamStatusEliminated {
			return nil, apperr.Conflict(apperr.ErrPlayerEliminated, nil)
		}

		if hasTeamAnsweredQuestion(state.Answers, teamID, currQ.ID) {
			return &RoomMutationPlan{}, nil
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
	currQ contracts.SessionQuestionSnapshot,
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
	latencyMs := quizplay.ComputeClampedLatencyMs(state.Session.QuestionStartedAt, now, windowMs)

	tm := &state.Teams[tIdx]
	scoreOut := s.scorer.Evaluate(quizplay.ScoreInput{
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
		if tm.Status == TeamStatusEliminated || hasTeamAnsweredQuestion(state.Answers, tm.ID, currQ.ID) {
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
		if _, err := s.applyTeamConsensusAnswerLocked(
			state, tIdx, currQ, "deadline:"+currQ.ID.String()+":"+tm.ID.String(), bestSub, "deadline_plurality", now, plan,
		); err != nil {
			s.log.Warn("deadline consensus evaluation failed", "roomId", state.Room.ID, "teamId", tm.ID, "error", err)
		}
	}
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
		if !teamHasActiveMember(state.Players, tm.ID) {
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
			} else if bestKey != captainKey && (st.earliest.Before(best.earliest) || (st.earliest.Equal(best.earliest) && k < bestKey)) {
				bestKey = k
				best = st
			}
		}
	}
	if best == nil {
		return nil
	}
	return best.sub
}
