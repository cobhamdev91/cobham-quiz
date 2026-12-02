package room

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/quizplay"
)

// GetResult builds rankings, team rankings, co-op KPI target outcomes, breakdown, and reviews.
func (s *Service) GetResult(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string, sessionID *uuid.UUID) (RoomResultDetail, error) {
	loaded, err := s.repo.LoadSessionResult(ctx, roomID, sessionID)
	if err != nil {
		return RoomResultDetail{}, err
	}
	if err := ensureGuestRoomScope(caller, loaded.Room); err != nil {
		return RoomResultDetail{}, err
	}
	if err := ensureRoomLANAccess(ctx, loaded.Room); err != nil {
		return RoomResultDetail{}, err
	}

	viewer := findViewerMember(loaded.Members, caller, memberToken)
	isAdmin := caller != nil && caller.Role == contracts.RoleAdmin
	if viewer == nil && !isAdmin {
		return RoomResultDetail{}, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "room_result"})
	}
	if viewer != nil && viewer.Status == MemberStatusKicked {
		return RoomResultDetail{}, apperr.Forbidden(apperr.ErrMemberKicked, nil)
	}
	if loaded.Session.Status != "completed" {
		return RoomResultDetail{}, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "match_not_completed", "roomId": roomID})
	}

	return s.buildResultDetail(loaded, viewer), nil
}

func (s *Service) loadRoomStateFast(ctx context.Context, roomID uuid.UUID) (HotRoomState, error) {
	if cached, ok := s.broker.GetState(ctx, roomID); ok {
		return cached, nil
	}
	fresh, err := s.repo.GetRoomState(ctx, roomID)
	if err != nil {
		return HotRoomState{}, err
	}
	s.broker.SetState(ctx, fresh)
	return fresh, nil
}

func (s *Service) syncAndBroadcastState(ctx context.Context, state HotRoomState, _ *RoomMemberRecord) {
	state.Members = append([]RoomMemberRecord(nil), state.Members...)
	s.broker.EnrichMembers(state.Room.ID, state.Members)
	s.broker.SetState(ctx, state)

	// Deliver targeted sanitized snapshots to active room members without cross-leaking team drafts.
	for i := range state.Members {
		m := state.Members[i]
		if m.Status != MemberStatusActive {
			continue
		}
		snap := s.buildPublicSnapshot(ctx, state, &m)
		memberID := m.ID
		s.broker.Publish(ctx, WSEnvelope{
			Event:          EventRoomState,
			Version:        sessionVersionOrOne(state.Session),
			RoomID:         state.Room.ID,
			SessionID:      state.Room.ActiveSessionID,
			ServerTime:     s.clock.Now().UTC(),
			Payload:        snap,
			TargetMemberID: &memberID,
		})
	}
}

func (s *Service) buildPublicPreview(state HotRoomState) PublicRoomSnapshot {
	return PublicRoomSnapshot{
		ServerTime:        s.clock.Now().UTC(),
		Room:              state.Room,
		Members:           []RoomMemberRecord{},
		Teams:             []RoomTeamRecord{},
		RequiresPasscode:  state.Room.HasPasscode,
		ActivePlayerCount: countActiveMembers(state.Members),
		NetworkInfo:       s.buildNetworkInfo(state.Room),
	}
}

func (s *Service) buildPublicSnapshot(ctx context.Context, state HotRoomState, viewer *RoomMemberRecord) PublicRoomSnapshot {
	membersCopy := append([]RoomMemberRecord(nil), state.Members...)
	teamsCopy := append([]RoomTeamRecord(nil), state.Teams...)
	s.broker.EnrichMembers(state.Room.ID, membersCopy)
	var viewerCopy *RoomMemberRecord
	if viewer != nil {
		vc := *viewer
		for _, mm := range membersCopy {
			if mm.ID == vc.ID {
				vc = mm
				break
			}
		}
		viewerCopy = &vc
	}

	snap := PublicRoomSnapshot{
		ServerTime:        s.clock.Now().UTC(),
		Room:              state.Room,
		Members:           membersCopy,
		Teams:             teamsCopy,
		CurrentMember:     viewerCopy,
		Session:           state.Session,
		ActivePlayerCount: len(state.Players),
		NetworkInfo:       s.buildNetworkInfo(state.Room),
	}
	if state.Session == nil {
		snap.ActivePlayerCount = countActiveMembers(state.Members)
		return snap
	}

	var currQ *contracts.SessionQuestionSnapshot
	if state.Session.CurrentQuestionIndex >= 0 && state.Session.CurrentQuestionIndex < len(state.Questions) {
		q := state.Questions[state.Session.CurrentQuestionIndex]
		currQ = &q
		if state.Session.Status == "in_progress" {
			dto := quizplay.BuildPublicQuestionDTO(q, nil)
			snap.CurrentQuestion = &dto
		}
	}

	submittedSet := collectSubmittedPlayers(state, currQ)
	snap.SubmittedCount = len(submittedSet)
	snap.Leaderboard, snap.TeamLeaderboard = buildLeaderboards(state, submittedSet)

	if viewer != nil {
		if pIdx := findSessionPlayerIndexByMember(state.Players, viewer.ID); pIdx >= 0 {
			snap.MySubmitted = submittedSet[state.Players[pIdx].ID]
		}
		if state.Room.Mode == ModeTeamCoop && state.Room.Config.TeamConfig.TeamAnswerPolicy == TeamPolicyConsensusCoop && viewer.TeamID != nil && currQ != nil {
			snap.TeamDrafts = s.broker.ListTeamDrafts(ctx, state.Room.ID, state.Session.ID, currQ.ID, *viewer.TeamID)
		}
		if state.Session.RoundPhase == RoundPhaseQuestionEnded {
			if rev, ok := s.broker.GetReveal(state.Room.ID, state.Session.ID, state.Session.CurrentQuestionIndex); ok {
				personalized := personalizeRevealForMember(rev, state, viewer.ID)
				snap.LastReveal = &personalized
			}
		}
	}

	return snap
}

func collectSubmittedPlayers(state HotRoomState, currQ *contracts.SessionQuestionSnapshot) map[uuid.UUID]bool {
	submittedSet := make(map[uuid.UUID]bool, len(state.Players))
	if currQ == nil {
		return submittedSet
	}
	for _, a := range state.Answers {
		if a.SessionQuestionID != currQ.ID {
			continue
		}
		if a.SessionPlayerID != nil {
			submittedSet[*a.SessionPlayerID] = true
		} else if a.TeamID != nil {
			for _, p := range state.Players {
				if p.TeamID != nil && *p.TeamID == *a.TeamID && p.Status != "eliminated" {
					submittedSet[p.ID] = true
				}
			}
		}
	}
	return submittedSet
}

func (s *Service) publishQuestionShow(ctx context.Context, state HotRoomState, now time.Time) {
	if state.Session == nil || state.Session.CurrentQuestionIndex < 0 || state.Session.CurrentQuestionIndex >= len(state.Questions) {
		return
	}
	currQ := state.Questions[state.Session.CurrentQuestionIndex]
	dto := quizplay.BuildPublicQuestionDTO(currQ, nil)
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

func (s *Service) buildResultDetail(loaded LoadedRoomResult, viewer *RoomMemberRecord) RoomResultDetail {
	lb, tlb := buildLeaderboardsFromSlices(loaded.Room, loaded.Players, loaded.Teams, loaded.Session.ForfeitedByMemberID, nil)

	viewerPlayer, targetPlayerID, targetTeamID := resolveResultViewerScope(loaded.Players, viewer)
	isConsensus := loaded.Room.Mode == ModeTeamCoop && loaded.Room.Config.TeamConfig.TeamAnswerPolicy == TeamPolicyConsensusCoop

	ansByQ := make(map[uuid.UUID]RoomAnswerRecord, len(loaded.Questions))
	var viewerAnswers []contracts.PlayerAnswerRecord
	for _, a := range loaded.Answers {
		matched := false
		if isConsensus && targetTeamID != nil && a.SessionPlayerID == nil && a.TeamID != nil && *a.TeamID == *targetTeamID {
			matched = true
		} else if !isConsensus && targetPlayerID != nil && a.SessionPlayerID != nil && *a.SessionPlayerID == *targetPlayerID {
			matched = true
		}
		if matched {
			ansByQ[a.SessionQuestionID] = a
			viewerAnswers = append(viewerAnswers, contracts.PlayerAnswerRecord{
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

	summary, breakdown := quizplay.ComputeResultForScope(
		true, loaded.Room.Config.Rules.ToSessionRules(), started, ended, loaded.Questions, viewerAnswers, viewerPlayer,
	)
	if len(loaded.TopicBreakdown) > 0 && viewer == nil {
		breakdown = loaded.TopicBreakdown
	}

	coopMet := evaluateCoopTargets(loaded.Room, tlb, summary)
	reviews := buildRoomQuestionReviews(loaded.Questions, loaded.Answers, ansByQ)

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

func resolveResultViewerScope(players []RoomSessionPlayerRecord, viewer *RoomMemberRecord) (contracts.SessionPlayerRecord, *uuid.UUID, *uuid.UUID) {
	if viewer != nil {
		if pIdx := findSessionPlayerIndexByMember(players, viewer.ID); pIdx >= 0 {
			p := players[pIdx]
			pid := p.ID
			return toContractSessionPlayer(p), &pid, p.TeamID
		}
		return contracts.SessionPlayerRecord{}, nil, nil
	}
	if len(players) > 0 {
		p := players[0]
		pid := p.ID
		return toContractSessionPlayer(p), &pid, p.TeamID
	}
	return contracts.SessionPlayerRecord{}, nil, nil
}

func toContractSessionPlayer(p RoomSessionPlayerRecord) contracts.SessionPlayerRecord {
	return contracts.SessionPlayerRecord{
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

func evaluateCoopTargets(rm RoomRecord, tlb []PublicTeamLeaderboardEntry, summary contracts.GameResultSummary) *bool {
	if rm.Mode != ModeTeamCoop || (rm.Config.TeamConfig.CoopTargetScore <= 0 && rm.Config.TeamConfig.CoopTargetAccuracy <= 0) {
		return nil
	}
	metScore := rm.Config.TeamConfig.CoopTargetScore == 0
	if !metScore && len(tlb) > 0 && tlb[0].Score >= rm.Config.TeamConfig.CoopTargetScore {
		metScore = true
	}
	metAcc := rm.Config.TeamConfig.CoopTargetAccuracy == 0 || summary.AccuracyPercent >= float64(rm.Config.TeamConfig.CoopTargetAccuracy)
	resBool := metScore && metAcc
	return &resBool
}

func buildRoomQuestionReviews(
	questions []contracts.SessionQuestionSnapshot,
	allAnswers []RoomAnswerRecord,
	ansByQ map[uuid.UUID]RoomAnswerRecord,
) []RoomQuestionReviewItem {
	reviews := make([]RoomQuestionReviewItem, 0, len(questions))
	for _, q := range questions {
		item := RoomQuestionReviewItem{
			QuestionID:   q.ID,
			OrderIndex:   q.OrderIndex,
			Type:         q.Type,
			TopicTitle:   q.TopicTitle,
			Content:      q.PublicContent,
			AnswerSchema: q.AnswerSchema,
			Explanation:  q.Explanation,
			OptionCounts: computeQuestionHistogram(allAnswers, q.ID),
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
	return reviews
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
			if a := findTeamAnswer(state.Answers, currQ.ID, tm.ID); a != nil {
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

func sessionVersionOrOne(sess *RoomSessionRecord) int64 {
	if sess == nil || sess.Version <= 0 {
		return 1
	}
	return sess.Version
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
