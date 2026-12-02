package room

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/security"
)

// JoinRoom validates access policy, capacity, passcode, and late-join rules, issuing a scoped memberToken.
func (s *Service) JoinRoom(ctx context.Context, caller *contracts.Principal, input JoinRoomInput) (RoomAuthResponse, error) {
	code := strings.TrimSpace(input.Code)
	if code == "" {
		return RoomAuthResponse{}, apperr.Validation(map[string]any{"field": "code"})
	}

	isGuestOrAnon := caller == nil || caller.IsGuestPrincipal() || caller.UserID == uuid.Nil
	if isGuestOrAnon {
		policy, err := s.sys.Capabilities(ctx)
		if err != nil {
			return RoomAuthResponse{}, err
		}
		if !policy.AllowGuestJoin {
			return RoomAuthResponse{}, apperr.Forbidden(apperr.ErrGuestJoinDisabled, nil)
		}
	}

	roomID, err := s.repo.ResolveRoomIDByCode(ctx, code)
	if err != nil {
		return RoomAuthResponse{}, err
	}

	now := s.clock.Now().UTC()
	callerIsLAN := CallerIsPrivateLAN(ctx)
	var (
		joinedMember  RoomMemberRecord
		issuedToken   string
		wasReconnect  bool
		newTeamMember bool
	)

	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if err := ensureGuestRoomScope(caller, state.Room); err != nil {
			return nil, err
		}
		if state.Room.Status == RoomStatusClosed {
			return nil, apperr.New(apperr.ErrRoomNotFound, http.StatusNotFound, nil)
		}
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}

		if existingIdx := findMemberIndexForPrincipalOrToken(state.Members, caller, input.MemberToken); existingIdx >= 0 {
			m := state.Members[existingIdx]
			if m.Status == MemberStatusKicked {
				return nil, apperr.Forbidden(apperr.ErrMemberKicked, nil)
			}
			if m.Status == MemberStatusActive || m.Status == MemberStatusLeft {
				plan, tok, reconnectedMember, lateAdded, err := s.reconnectMemberLocked(state, existingIdx, input, callerIsLAN, now)
				if err != nil {
					return nil, err
				}
				joinedMember = reconnectedMember
				issuedToken = tok
				wasReconnect = true
				newTeamMember = lateAdded
				return plan, nil
			}
		}

		plan, tok, admittedMember, lateAdded, err := s.admitNewMemberLocked(state, caller, input, isGuestOrAnon, callerIsLAN, now)
		if err != nil {
			return nil, err
		}
		joinedMember = admittedMember
		issuedToken = tok
		newTeamMember = lateAdded
		return plan, nil
	})
	if err != nil {
		return RoomAuthResponse{}, err
	}

	joinedMember.LastSeenFromLAN = &callerIsLAN
	for i := range newState.Members {
		if newState.Members[i].ID == joinedMember.ID {
			newState.Members[i].LastSeenFromLAN = &callerIsLAN
			break
		}
	}
	s.syncAndBroadcastState(ctx, newState, &joinedMember)
	if !wasReconnect || newTeamMember {
		s.broker.Publish(ctx, WSEnvelope{
			Event:      EventMemberJoined,
			Version:    sessionVersionOrOne(newState.Session),
			RoomID:     newState.Room.ID,
			SessionID:  newState.Room.ActiveSessionID,
			ServerTime: now,
			Payload:    joinedMember,
		})
	}

	return RoomAuthResponse{
		Room:        s.buildPublicSnapshot(ctx, newState, &joinedMember),
		Member:      joinedMember,
		MemberToken: issuedToken,
	}, nil
}

func (s *Service) reconnectMemberLocked(
	state *HotRoomState,
	memberIdx int,
	input JoinRoomInput,
	callerIsLAN bool,
	now time.Time,
) (*RoomMutationPlan, string, RoomMemberRecord, bool, error) {
	m := state.Members[memberIdx]
	if m.Status == MemberStatusLeft {
		if state.Room.IsLocked {
			return nil, "", RoomMemberRecord{}, false, apperr.Forbidden(apperr.ErrRoomLocked, nil)
		}
		if state.Room.HasPasscode && !security.VerifyPassword(input.Passcode, state.Room.PasscodeHash) {
			return nil, "", RoomMemberRecord{}, false, apperr.Forbidden(apperr.ErrRoomPasscodeInvalid, nil)
		}
	}
	tok, tokHash, err := security.GenerateSecretToken()
	if err != nil {
		return nil, "", RoomMemberRecord{}, false, apperr.Internal(err)
	}
	m.PlayerTokenHash = tokHash
	m.Status = MemberStatusActive
	m.LastSeenAt = now
	if trimmedNick := strings.TrimSpace(input.Nickname); trimmedNick != "" && state.Room.Status == RoomStatusWaiting {
		m.DisplayName = truncateName(trimmedNick, 50)
	}
	m.LastSeenFromLAN = &callerIsLAN
	state.Members[memberIdx] = m

	plan := &RoomMutationPlan{UpsertMembers: []RoomMemberRecord{m}}
	lateAdded := false
	if state.Room.Status == RoomStatusPlaying && state.Session != nil &&
		!(m.Role == MemberRoleHost && !state.Room.HostParticipates) &&
		findSessionPlayerIndexByMember(state.Players, m.ID) < 0 {
		if !state.Room.AllowLateJoin {
			return nil, "", RoomMemberRecord{}, false, apperr.Forbidden(apperr.ErrLateJoinDisabled, nil)
		}
		sp := createLateSessionPlayer(state, &m, now)
		plan.UpsertSessionPlayers = []RoomSessionPlayerRecord{sp}
		lateAdded = true
	}
	s.broker.SetMemberNetworkClass(state.Room.ID, m.ID, callerIsLAN, now)
	return plan, tok, m, lateAdded, nil
}

func (s *Service) admitNewMemberLocked(
	state *HotRoomState,
	caller *contracts.Principal,
	input JoinRoomInput,
	isGuestOrAnon bool,
	callerIsLAN bool,
	now time.Time,
) (*RoomMutationPlan, string, RoomMemberRecord, bool, error) {
	if state.Room.IsLocked {
		return nil, "", RoomMemberRecord{}, false, apperr.Forbidden(apperr.ErrRoomLocked, nil)
	}
	if state.Room.Status == RoomStatusPlaying && !state.Room.AllowLateJoin {
		return nil, "", RoomMemberRecord{}, false, apperr.Forbidden(apperr.ErrLateJoinDisabled, nil)
	}
	if state.Room.Status == RoomStatusCompleted {
		return nil, "", RoomMemberRecord{}, false, apperr.Conflict(apperr.ErrSessionCompleted, map[string]any{"roomStatus": state.Room.Status})
	}
	if countContestantMembers(state.Room, state.Members) >= state.Room.MaxPlayers {
		return nil, "", RoomMemberRecord{}, false, apperr.Conflict(apperr.ErrRoomFull, map[string]any{"maxPlayers": state.Room.MaxPlayers})
	}
	if state.Room.HasPasscode && !security.VerifyPassword(input.Passcode, state.Room.PasscodeHash) {
		return nil, "", RoomMemberRecord{}, false, apperr.Forbidden(apperr.ErrRoomPasscodeInvalid, nil)
	}
	if isGuestOrAnon && strings.TrimSpace(input.Nickname) == "" {
		return nil, "", RoomMemberRecord{}, false, apperr.Validation(map[string]any{"field": "nickname", "reason": "required"})
	}

	tok, tokHash, err := security.GenerateSecretToken()
	if err != nil {
		return nil, "", RoomMemberRecord{}, false, apperr.Internal(err)
	}

	var guestID *uuid.UUID
	if caller != nil && caller.IsGuestPrincipal() && caller.UserID != uuid.Nil {
		gid := caller.UserID
		guestID = &gid
	}
	memberID := uuid.New()
	var assignedTeamID *uuid.UUID
	var upsertedTeams []RoomTeamRecord
	if state.Room.Mode == ModeTeamCoop && len(state.Teams) > 0 {
		bestIdx := pickSmallestTeamIndex(state.Teams, state.Members)
		tid := state.Teams[bestIdx].ID
		assignedTeamID = &tid
		if state.Teams[bestIdx].CaptainMemberID == nil {
			newCaptain := memberID
			state.Teams[bestIdx].CaptainMemberID = &newCaptain
			upsertedTeams = []RoomTeamRecord{state.Teams[bestIdx]}
		}
	}

	member := RoomMemberRecord{
		ID:              memberID,
		RoomID:          state.Room.ID,
		UserID:          caller.RegisteredUUID(),
		GuestID:         guestID,
		DisplayName:     resolveMemberDisplayName(caller, input.Nickname),
		Role:            MemberRolePlayer,
		Status:          MemberStatusActive,
		TeamID:          assignedTeamID,
		PlayerTokenHash: tokHash,
		Online:          true,
		LastSeenAt:      now,
		LastSeenFromLAN: &callerIsLAN,
		JoinedAt:        now,
	}
	state.Members = append(state.Members, member)

	plan := &RoomMutationPlan{
		UpsertMembers: []RoomMemberRecord{member},
		UpsertTeams:   upsertedTeams,
	}
	lateAdded := false
	if state.Room.Status == RoomStatusPlaying && state.Session != nil {
		sp := createLateSessionPlayer(state, &member, now)
		plan.UpsertSessionPlayers = []RoomSessionPlayerRecord{sp}
		lateAdded = true
	}
	s.broker.SetMemberNetworkClass(state.Room.ID, member.ID, callerIsLAN, now)
	return plan, tok, member, lateAdded, nil
}

// KickMember revokes a participant's access from the room and closes their WebSocket session.
func (s *Service) KickMember(ctx context.Context, caller *contracts.Principal, roomID, targetMemberID uuid.UUID) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	var kickedMember RoomMemberRecord
	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if err := ensureGuestRoomScope(caller, state.Room); err != nil {
			return nil, err
		}
		if !isHostOrAdmin(state.Room, caller) {
			return nil, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "room"})
		}
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}
		idx := findMemberIndexByID(state.Members, targetMemberID)
		if idx < 0 {
			return nil, apperr.NotFound(map[string]any{"resource": "room_member"})
		}
		if state.Members[idx].Role == MemberRoleHost {
			return nil, apperr.Validation(map[string]any{"reason": "cannot_kick_host"})
		}
		state.Members[idx].Status = MemberStatusKicked
		state.Members[idx].LastSeenAt = now
		kickedMember = state.Members[idx]

		plan := &RoomMutationPlan{UpsertMembers: []RoomMemberRecord{kickedMember}}
		if kickedMember.TeamID != nil {
			if promoted := reassignCaptainIfNeeded(state.Teams, state.Members, *kickedMember.TeamID, kickedMember.ID); promoted != nil {
				plan.UpsertTeams = []RoomTeamRecord{*promoted}
			}
		}
		if state.Room.Status == RoomStatusPlaying && state.Session != nil {
			if pIdx := findSessionPlayerIndexByMember(state.Players, kickedMember.ID); pIdx >= 0 && state.Players[pIdx].Status == "active" {
				state.Players[pIdx].Status = "eliminated"
				plan.UpsertSessionPlayers = []RoomSessionPlayerRecord{state.Players[pIdx]}
			}
		}
		return plan, nil
	})
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	s.broker.Publish(ctx, WSEnvelope{
		Event:          EventRoomKicked,
		Version:        sessionVersionOrOne(newState.Session),
		RoomID:         newState.Room.ID,
		SessionID:      newState.Room.ActiveSessionID,
		ServerTime:     now,
		Payload:        map[string]any{"memberId": targetMemberID},
		TargetMemberID: &targetMemberID,
	})
	s.syncAndBroadcastState(ctx, newState, nil)
	viewer := findViewerMember(newState.Members, caller, "")
	return s.buildPublicSnapshot(ctx, newState, viewer), nil
}

// LeaveRoom removes the caller cleanly, transferring Host or Captain when eligible or closing/forfeiting.
func (s *Service) LeaveRoom(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string) error {
	now := s.clock.Now().UTC()
	preState, err := s.repo.GetRoomState(ctx, roomID)
	if err != nil {
		return err
	}
	if err := ensureGuestRoomScope(caller, preState.Room); err != nil {
		return err
	}
	if err := ensureRoomLANAccess(ctx, preState.Room); err != nil {
		return err
	}
	eligibleHosts := s.collectEligibleHostUserIDs(ctx, preState.Members)

	var (
		leftMember    RoomMemberRecord
		finishedMatch bool
		revealPayload *RoomResultDetail
	)

	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if err := ensureGuestRoomScope(caller, state.Room); err != nil {
			return nil, err
		}
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}
		idx := findMemberIndexForPrincipalOrToken(state.Members, caller, memberToken)
		if idx < 0 || state.Members[idx].Status != MemberStatusActive {
			return nil, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "room_member"})
		}

		state.Members[idx].Status = MemberStatusLeft
		state.Members[idx].LastSeenAt = now
		leftMember = state.Members[idx]

		plan := &RoomMutationPlan{UpsertMembers: []RoomMemberRecord{leftMember}}
		if leftMember.TeamID != nil {
			if promoted := reassignCaptainIfNeeded(state.Teams, state.Members, *leftMember.TeamID, leftMember.ID); promoted != nil {
				plan.UpsertTeams = append(plan.UpsertTeams, *promoted)
			}
		}

		if leftMember.Role == MemberRoleHost {
			state.Members[idx].Role = MemberRolePlayer
			leftMember.Role = MemberRolePlayer
			plan.UpsertMembers[0] = state.Members[idx]
			if res, finished := s.handleHostDepartureLocked(state, leftMember.ID, eligibleHosts, now, plan); finished {
				revealPayload = res
				finishedMatch = true
				return plan, nil
			}
		}

		if state.Room.Status == RoomStatusPlaying && state.Session != nil && state.Room.Mode == ModeOneVsOne {
			if pIdx := findSessionPlayerIndexByMember(state.Players, leftMember.ID); pIdx >= 0 {
				forfeitID := leftMember.ID
				state.Session.ForfeitedByMemberID = &forfeitID
				res := s.finalizeMatchInPlace(state, now, plan)
				revealPayload = &res
				finishedMatch = true
			}
		}

		return plan, nil
	})
	if err != nil {
		return err
	}

	if s.hub != nil {
		s.hub.CloseMember(roomID, leftMember.ID)
	}
	s.broker.MarkDisconnected(roomID, leftMember.ID, now)
	s.broker.Publish(ctx, WSEnvelope{
		Event:      EventMemberLeft,
		Version:    sessionVersionOrOne(newState.Session),
		RoomID:     roomID,
		SessionID:  newState.Room.ActiveSessionID,
		ServerTime: now,
		Payload:    map[string]any{"memberId": leftMember.ID, "displayName": leftMember.DisplayName},
	})
	if finishedMatch && revealPayload != nil {
		s.broadcastFinish(ctx, newState, *revealPayload, now)
	}
	s.syncAndBroadcastState(ctx, newState, nil)
	return nil
}

func (s *Service) collectEligibleHostUserIDs(ctx context.Context, members []RoomMemberRecord) map[uuid.UUID]bool {
	eligible := make(map[uuid.UUID]bool)
	if s.roleReader == nil || s.sys == nil {
		return eligible
	}
	policy, err := s.sys.Capabilities(ctx)
	if err != nil {
		s.log.Warn("load capabilities for host successor failed", "error", err)
		return eligible
	}
	for _, m := range members {
		if m.Status == MemberStatusActive && m.UserID != nil && *m.UserID != uuid.Nil {
			role, rErr := s.roleReader.GetUserRole(ctx, *m.UserID)
			if rErr != nil {
				continue
			}
			if role == contracts.RoleAdmin || policy.EffectiveCapabilities(role)[contracts.CapHostRoom] {
				eligible[*m.UserID] = true
			}
		}
	}
	return eligible
}

func (s *Service) handleHostDepartureLocked(
	state *HotRoomState,
	leavingHostID uuid.UUID,
	eligibleHosts map[uuid.UUID]bool,
	now time.Time,
	plan *RoomMutationPlan,
) (*RoomResultDetail, bool) {
	if successorIdx := findEligibleHostSuccessor(state.Members, eligibleHosts); successorIdx >= 0 {
		state.Members[successorIdx].Role = MemberRoleHost
		newHostUserID := *state.Members[successorIdx].UserID
		state.Room.HostUserID = &newHostUserID
		state.Room.UpdatedAt = now
		plan.UpsertMembers = append(plan.UpsertMembers, state.Members[successorIdx])
		plan.UpdateRoom = true
		return nil, false
	}

	state.Room.HostUserID = nil
	state.Room.UpdatedAt = now
	plan.UpdateRoom = true
	if state.Room.Status == RoomStatusWaiting {
		state.Room.Status = RoomStatusClosed
		return nil, false
	}
	if state.Room.Status == RoomStatusPlaying && state.Session != nil {
		if state.Room.Mode == ModeOneVsOne && findSessionPlayerIndexByMember(state.Players, leavingHostID) >= 0 {
			forfeitID := leavingHostID
			state.Session.ForfeitedByMemberID = &forfeitID
		}
		res := s.finalizeMatchInPlace(state, now, plan)
		return &res, true
	}
	return nil, false
}

// ManageTeams handles team creation, voluntary team switching, round-robin auto-assignment, and captain promotion.
func (s *Service) ManageTeams(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string, input ManageTeamsInput) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	var updatedMemberTeam *struct {
		MemberID uuid.UUID
		TeamID   *uuid.UUID
	}
	var bulkReassigned []RoomMemberRecord

	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if err := ensureGuestRoomScope(caller, state.Room); err != nil {
			return nil, err
		}
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}
		if state.Room.Status != RoomStatusWaiting {
			return nil, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "teams_frozen_after_start"})
		}

		isHost := isHostOrAdmin(state.Room, caller)
		actor := findViewerMember(state.Members, caller, memberToken)
		plan := &RoomMutationPlan{}

		switch input.Action {
		case "create":
			if !isHost {
				return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
			}
			if err := createTeamLocked(state, input, now, plan); err != nil {
				return nil, err
			}
		case "join":
			upd, err := joinTeamLocked(state, actor, isHost, input.TeamID, plan)
			if err != nil {
				return nil, err
			}
			updatedMemberTeam = upd
		case "auto_assign":
			if !isHost {
				return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
			}
			bulkReassigned = autoAssignTeamsLocked(state, input.Count, now, plan)
		case "set_captain":
			if !isHost {
				return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
			}
			upd, err := setTeamCaptainLocked(state, input.TeamID, input.MemberID, plan)
			if err != nil {
				return nil, err
			}
			updatedMemberTeam = upd
		default:
			return nil, apperr.Validation(map[string]any{"field": "action"})
		}

		return plan, nil
	})
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	if s.hub != nil {
		if updatedMemberTeam != nil {
			s.hub.UpdateMemberTeam(roomID, updatedMemberTeam.MemberID, updatedMemberTeam.TeamID)
		}
		for _, m := range bulkReassigned {
			s.hub.UpdateMemberTeam(roomID, m.ID, m.TeamID)
		}
	}

	memberTeams := make(map[string]string, len(newState.Members))
	for _, m := range newState.Members {
		if m.Status == MemberStatusActive {
			if m.TeamID != nil {
				memberTeams[m.ID.String()] = m.TeamID.String()
			} else {
				memberTeams[m.ID.String()] = ""
			}
		}
	}

	s.broker.Publish(ctx, WSEnvelope{
		Event:      EventTeamUpdate,
		Version:    sessionVersionOrOne(newState.Session),
		RoomID:     roomID,
		SessionID:  newState.Room.ActiveSessionID,
		ServerTime: now,
		Payload:    map[string]any{"teams": newState.Teams, "memberTeams": memberTeams},
	})
	s.syncAndBroadcastState(ctx, newState, nil)
	viewer := findViewerMember(newState.Members, caller, memberToken)
	return s.buildPublicSnapshot(ctx, newState, viewer), nil
}

func createTeamLocked(state *HotRoomState, input ManageTeamsInput, now time.Time, plan *RoomMutationPlan) error {
	if len(state.Teams) >= 8 {
		return apperr.Validation(map[string]any{"reason": "max_teams_reached"})
	}
	presetName, presetColor := defaultTeamPreset(len(state.Teams))
	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = presetName
	}
	color := strings.TrimSpace(input.Color)
	if color == "" {
		color = presetColor
	}
	tm := RoomTeamRecord{
		ID:         uuid.New(),
		RoomID:     state.Room.ID,
		Name:       truncateName(name, 40),
		Color:      color,
		OrderIndex: len(state.Teams),
		Status:     TeamStatusActive,
		CreatedAt:  now,
	}
	state.Teams = append(state.Teams, tm)
	plan.UpsertTeams = []RoomTeamRecord{tm}
	return nil
}

func joinTeamLocked(
	state *HotRoomState,
	actor *RoomMemberRecord,
	isHost bool,
	targetTeamID *uuid.UUID,
	plan *RoomMutationPlan,
) (*struct {
	MemberID uuid.UUID
	TeamID   *uuid.UUID
}, error) {
	if actor == nil || actor.Status != MemberStatusActive {
		return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
	}
	if state.Room.TeamsLocked && !isHost {
		return nil, apperr.Forbidden(apperr.ErrRoomLocked, map[string]any{"reason": "teams_locked"})
	}
	if targetTeamID == nil {
		return nil, apperr.Validation(map[string]any{"field": "teamId"})
	}
	tIdx := findTeamIndexByID(state.Teams, *targetTeamID)
	if tIdx < 0 {
		return nil, apperr.NotFound(map[string]any{"resource": "team"})
	}
	mIdx := findMemberIndexByID(state.Members, actor.ID)
	prevTeamID := state.Members[mIdx].TeamID
	tid := state.Teams[tIdx].ID
	state.Members[mIdx].TeamID = &tid
	plan.UpsertMembers = []RoomMemberRecord{state.Members[mIdx]}
	if prevTeamID != nil && *prevTeamID != tid {
		if p := reassignCaptainIfNeeded(state.Teams, state.Members, *prevTeamID, actor.ID); p != nil {
			plan.UpsertTeams = append(plan.UpsertTeams, *p)
		}
	}
	if state.Teams[tIdx].CaptainMemberID == nil {
		cid := actor.ID
		state.Teams[tIdx].CaptainMemberID = &cid
		plan.UpsertTeams = append(plan.UpsertTeams, state.Teams[tIdx])
	}
	return &struct {
		MemberID uuid.UUID
		TeamID   *uuid.UUID
	}{MemberID: actor.ID, TeamID: &tid}, nil
}

func autoAssignTeamsLocked(state *HotRoomState, requestedCount int, now time.Time, plan *RoomMutationPlan) []RoomMemberRecord {
	targetCount := requestedCount
	if targetCount <= 0 {
		targetCount = len(state.Teams)
	}
	if targetCount < 2 {
		targetCount = 2
	}
	if targetCount > 4 {
		targetCount = 4
	}
	for len(state.Teams) < targetCount {
		idx := len(state.Teams)
		name, color := defaultTeamPreset(idx)
		state.Teams = append(state.Teams, RoomTeamRecord{
			ID:         uuid.New(),
			RoomID:     state.Room.ID,
			Name:       name,
			Color:      color,
			OrderIndex: idx,
			Status:     TeamStatusActive,
			CreatedAt:  now,
		})
	}
	for tIdx := range state.Teams {
		state.Teams[tIdx].CaptainMemberID = nil
	}

	var reassigned []RoomMemberRecord
	assignPos := 0
	for mIdx := range state.Members {
		m := &state.Members[mIdx]
		if m.Status != MemberStatusActive {
			continue
		}
		if m.Role == MemberRoleHost && !state.Room.HostParticipates {
			m.TeamID = nil
			plan.UpsertMembers = append(plan.UpsertMembers, *m)
			reassigned = append(reassigned, *m)
			continue
		}
		tIdx := assignPos % targetCount
		tid := state.Teams[tIdx].ID
		m.TeamID = &tid
		if state.Teams[tIdx].CaptainMemberID == nil {
			cid := m.ID
			state.Teams[tIdx].CaptainMemberID = &cid
		}
		assignPos++
		plan.UpsertMembers = append(plan.UpsertMembers, *m)
		reassigned = append(reassigned, *m)
	}
	plan.UpsertTeams = state.Teams[:targetCount]
	return reassigned
}

func setTeamCaptainLocked(
	state *HotRoomState,
	teamID *uuid.UUID,
	memberID *uuid.UUID,
	plan *RoomMutationPlan,
) (*struct {
	MemberID uuid.UUID
	TeamID   *uuid.UUID
}, error) {
	if teamID == nil || memberID == nil {
		return nil, apperr.Validation(map[string]any{"field": "teamId/memberId"})
	}
	tIdx := findTeamIndexByID(state.Teams, *teamID)
	if tIdx < 0 {
		return nil, apperr.NotFound(map[string]any{"resource": "team"})
	}
	mIdx := findMemberIndexByID(state.Members, *memberID)
	if mIdx < 0 || state.Members[mIdx].Status != MemberStatusActive {
		return nil, apperr.NotFound(map[string]any{"resource": "room_member"})
	}
	tid := state.Teams[tIdx].ID
	cid := state.Members[mIdx].ID
	state.Members[mIdx].TeamID = &tid
	state.Teams[tIdx].CaptainMemberID = &cid
	plan.UpsertMembers = []RoomMemberRecord{state.Members[mIdx]}
	plan.UpsertTeams = []RoomTeamRecord{state.Teams[tIdx]}
	return &struct {
		MemberID uuid.UUID
		TeamID   *uuid.UUID
	}{MemberID: cid, TeamID: &tid}, nil
}

// SendTeamSignal normalizes signal (canonical signal_* or legacy localized alias) and broadcasts it to teammates.
func (s *Service) SendTeamSignal(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken, signal string) error {
	canonicalSignal, ok := contracts.NormalizeTeamSignal(signal)
	if !ok {
		return apperr.Validation(map[string]any{"field": "signal"})
	}
	state, err := s.loadRoomStateFast(ctx, roomID)
	if err != nil {
		return err
	}
	if err := ensureGuestRoomScope(caller, state.Room); err != nil {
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
			"signal":      canonicalSignal,
		},
		TargetTeamID: &tid,
		IncludeHost:  false,
	})
	return nil
}

func findMemberIndexForPrincipalOrToken(members []RoomMemberRecord, caller *contracts.Principal, token string) int {
	if trimmed := strings.TrimSpace(token); trimmed != "" {
		tokHash := security.HashToken(trimmed)
		for i, m := range members {
			if m.PlayerTokenHash != "" && m.PlayerTokenHash == tokHash {
				return i
			}
		}
	}
	if caller != nil && !caller.IsGuestPrincipal() && caller.UserID != uuid.Nil {
		for i, m := range members {
			if m.UserID != nil && *m.UserID == caller.UserID {
				return i
			}
		}
	}
	return -1
}

func findViewerMember(members []RoomMemberRecord, caller *contracts.Principal, token string) *RoomMemberRecord {
	idx := findMemberIndexForPrincipalOrToken(members, caller, token)
	if idx < 0 || members[idx].Status != MemberStatusActive {
		return nil
	}
	m := members[idx]
	return &m
}

func findMemberIndexByID(members []RoomMemberRecord, id uuid.UUID) int {
	for i, m := range members {
		if m.ID == id {
			return i
		}
	}
	return -1
}

func findTeamIndexByID(teams []RoomTeamRecord, id uuid.UUID) int {
	for i, t := range teams {
		if t.ID == id {
			return i
		}
	}
	return -1
}

func findSessionPlayerIndexByMember(players []RoomSessionPlayerRecord, memberID uuid.UUID) int {
	for i, p := range players {
		if p.RoomMemberID != nil && *p.RoomMemberID == memberID {
			return i
		}
	}
	return -1
}

func countActiveMembers(members []RoomMemberRecord) int {
	cnt := 0
	for _, m := range members {
		if m.Status == MemberStatusActive {
			cnt++
		}
	}
	return cnt
}

func countContestantMembers(r RoomRecord, members []RoomMemberRecord) int {
	cnt := 0
	for _, m := range members {
		if m.Status != MemberStatusActive {
			continue
		}
		if !r.HostParticipates && m.Role == MemberRoleHost {
			continue
		}
		cnt++
	}
	return cnt
}

func findEligibleHostSuccessor(members []RoomMemberRecord, eligibleHosts map[uuid.UUID]bool) int {
	for i, m := range members {
		if m.Status == MemberStatusActive && m.UserID != nil && *m.UserID != uuid.Nil && eligibleHosts[*m.UserID] {
			return i
		}
	}
	return -1
}

func pickSmallestTeamIndex(teams []RoomTeamRecord, members []RoomMemberRecord) int {
	counts := make([]int, len(teams))
	for _, m := range members {
		if m.Status != MemberStatusActive || m.TeamID == nil {
			continue
		}
		if tIdx := findTeamIndexByID(teams, *m.TeamID); tIdx >= 0 {
			counts[tIdx]++
		}
	}
	best := -1
	for i := range teams {
		if teams[i].Status == TeamStatusEliminated {
			continue
		}
		if best < 0 || counts[i] < counts[best] {
			best = i
		}
	}
	if best >= 0 {
		return best
	}
	best = 0
	for i := 1; i < len(teams); i++ {
		if counts[i] < counts[best] {
			best = i
		}
	}
	return best
}

func reassignCaptainIfNeeded(teams []RoomTeamRecord, members []RoomMemberRecord, teamID, leavingMemberID uuid.UUID) *RoomTeamRecord {
	tIdx := findTeamIndexByID(teams, teamID)
	if tIdx < 0 || teams[tIdx].CaptainMemberID == nil || *teams[tIdx].CaptainMemberID != leavingMemberID {
		return nil
	}
	var nextCaptain *uuid.UUID
	for _, m := range members {
		if m.Status == MemberStatusActive && m.TeamID != nil && *m.TeamID == teamID && m.ID != leavingMemberID {
			cid := m.ID
			nextCaptain = &cid
			break
		}
	}
	teams[tIdx].CaptainMemberID = nextCaptain
	copied := teams[tIdx]
	return &copied
}

func createLateSessionPlayer(state *HotRoomState, m *RoomMemberRecord, now time.Time) RoomSessionPlayerRecord {
	sp := RoomSessionPlayerRecord{
		ID:             uuid.New(),
		SessionID:      state.Session.ID,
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
	return sp
}
