package room

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/game"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/security"
)

const inviteCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

var defaultTeamPresets = []struct {
	Name  string
	Color string
}{
	{Name: "Đội Đỏ", Color: "#DC2626"},
	{Name: "Đội Xanh", Color: "#2563EB"},
	{Name: "Đội Vàng", Color: "#D97706"},
	{Name: "Đội Lục", Color: "#16A34A"},
}

// Service implements server-authoritative multiplayer rooms, lobby orchestration, and match execution.
type Service struct {
	repo       Repository
	quizLoader QuizSourceLoader
	engine     contracts.QuestionEngine
	sys        SystemProvider
	broker     *RealtimeBroker
	hub        *WSHub
	clock      clock.Clock
	scorer     *game.ScoringPipeline
}

// NewService constructs a multiplayer room Service with all required dependencies.
func NewService(
	repo Repository,
	quizLoader QuizSourceLoader,
	engine contracts.QuestionEngine,
	sys SystemProvider,
	broker *RealtimeBroker,
	hub *WSHub,
	clk clock.Clock,
) *Service {
	if clk == nil {
		clk = clock.RealClock{}
	}
	return &Service{
		repo:       repo,
		quizLoader: quizLoader,
		engine:     engine,
		sys:        sys,
		broker:     broker,
		hub:        hub,
		clock:      clk,
		scorer:     game.NewDefaultScoringPipeline(),
	}
}

// ListModes returns normalized multiplayer room preset definitions.
func (s *Service) ListModes() []RoomModeDescriptor {
	return ListRoomModes()
}

// ListOpenRooms returns browsable waiting and late-joinable rooms filtered by caller network class.
func (s *Service) ListOpenRooms(ctx context.Context, caller *contracts.Principal, filter RoomDirectoryFilter) (RoomDirectoryResult, error) {
	if filter.PrivateLANOnly == nil && !CallerIsPrivateLAN(ctx) {
		v := false
		filter.PrivateLANOnly = &v
	}
	return s.repo.ListOpenRooms(ctx, game.RegisteredUserID(caller), filter)
}

// CreateRoom provisions a new room, optional passcode hash, initial host member, and default teams for team_coop.
func (s *Service) CreateRoom(ctx context.Context, caller *contracts.Principal, input CreateRoomInput) (RoomAuthResponse, error) {
	regUserID := game.RegisteredUserID(caller)
	if regUserID == nil || caller == nil {
		return RoomAuthResponse{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}
	if input.QuizID == uuid.Nil {
		return RoomAuthResponse{}, apperr.Validation(map[string]any{"field": "quizId"})
	}

	policy, err := s.sys.Capabilities(ctx)
	if err != nil {
		return RoomAuthResponse{}, err
	}
	if caller.Role != contracts.RoleAdmin && !policy.EffectiveCapabilities(caller.Role)[contracts.CapHostRoom] {
		return RoomAuthResponse{}, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"capability": contracts.CapHostRoom})
	}

	src, err := s.quizLoader.LoadQuizSource(ctx, input.QuizID, regUserID)
	if err != nil {
		return RoomAuthResponse{}, err
	}
	if err := game.EnsureQuizPlayable(src, caller, regUserID); err != nil {
		return RoomAuthResponse{}, err
	}

	cfg, hostParticipates, allowLateJoin, maxPlayers, err := NormalizeRoomConfig(
		input.Mode, input.Config, input.HostParticipates, input.AllowLateJoin, input.MaxPlayers,
	)
	if err != nil {
		return RoomAuthResponse{}, err
	}

	candidates := game.FilterQuizQuestions(src.Questions, nil, cfg.Rules.ToSessionRules())
	if len(candidates) == 0 {
		return RoomAuthResponse{}, apperr.New(apperr.ErrNoMatchingQuestions, http.StatusBadRequest, nil)
	}

	sysInfo := s.sys.NetworkInfo()
	netMode := strings.TrimSpace(input.NetworkMode)
	if netMode == "" {
		if sysInfo.NetworkMode == NetworkModePublic {
			netMode = NetworkModePublic
		} else {
			netMode = NetworkModeLAN
		}
	}
	if netMode != NetworkModeLAN && netMode != NetworkModePublic {
		return RoomAuthResponse{}, apperr.Validation(map[string]any{"field": "networkMode"})
	}
	if sysInfo.NetworkMode == NetworkModePublic && netMode == NetworkModeLAN {
		return RoomAuthResponse{}, apperr.Validation(map[string]any{"field": "networkMode"})
	}
	if netMode == NetworkModePublic {
		if !policy.AllowWanRooms || !sysInfo.WANEnabled {
			return RoomAuthResponse{}, apperr.Forbidden(apperr.ErrRoomWANDisabled, nil)
		}
	} else if !CallerIsPrivateLAN(ctx) {
		return RoomAuthResponse{}, apperr.Forbidden(apperr.ErrRoomLANOnly, nil)
	}

	passcodeHash := ""
	passcodeTrimmed := strings.TrimSpace(input.Passcode)
	if passcodeTrimmed != "" {
		if len(passcodeTrimmed) < 2 || len(passcodeTrimmed) > 32 {
			return RoomAuthResponse{}, apperr.Validation(map[string]any{"field": "passcode"})
		}
		h, err := security.HashPassword(passcodeTrimmed)
		if err != nil {
			return RoomAuthResponse{}, apperr.Internal(err)
		}
		passcodeHash = h
	}

	memberToken, memberTokenHash, err := game.GenerateSecretToken()
	if err != nil {
		return RoomAuthResponse{}, apperr.Internal(err)
	}

	now := s.clock.Now().UTC()
	roomID := uuid.New()
	hostMemberID := uuid.New()
	displayName := resolveMemberDisplayName(caller, input.DisplayName)

	var initialTeams []RoomTeamRecord
	var hostTeamID *uuid.UUID
	if input.Mode == ModeTeamCoop {
		for i := 0; i < 2; i++ {
			tid := uuid.New()
			tm := RoomTeamRecord{
				ID:         tid,
				RoomID:     roomID,
				Name:       defaultTeamPresets[i].Name,
				Color:      defaultTeamPresets[i].Color,
				OrderIndex: i,
				Status:     TeamStatusActive,
				CreatedAt:  now,
			}
			if i == 0 && hostParticipates {
				hmID := hostMemberID
				tm.CaptainMemberID = &hmID
				hostTeamID = &tid
			}
			initialTeams = append(initialTeams, tm)
		}
	}

	code, err := generateUniqueRoomCode(ctx, s.repo)
	if err != nil {
		return RoomAuthResponse{}, err
	}

	rm := RoomRecord{
		ID:               roomID,
		Code:             code,
		QuizID:           &src.ID,
		QuizTitle:        src.Title,
		PasscodeHash:     passcodeHash,
		HasPasscode:      passcodeHash != "",
		NetworkMode:      netMode,
		HostUserID:       regUserID,
		HostParticipates: hostParticipates,
		AllowLateJoin:    allowLateJoin,
		MaxPlayers:       maxPlayers,
		Mode:             input.Mode,
		Status:           RoomStatusWaiting,
		Config:           cfg,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	callerIsLAN := CallerIsPrivateLAN(ctx)
	hostMember := RoomMemberRecord{
		ID:              hostMemberID,
		RoomID:          roomID,
		UserID:          regUserID,
		DisplayName:     displayName,
		Role:            MemberRoleHost,
		Status:          MemberStatusActive,
		TeamID:          hostTeamID,
		PlayerTokenHash: memberTokenHash,
		LastSeenFromLAN: &callerIsLAN,
		Online:          true,
		LastSeenAt:      now,
		JoinedAt:        now,
	}

	if err := s.repo.CreateRoom(ctx, rm, hostMember, initialTeams); err != nil {
		return RoomAuthResponse{}, err
	}

	s.broker.SetMemberNetworkClass(roomID, hostMemberID, callerIsLAN, now)
	state := HotRoomState{
		Room:    rm,
		Members: []RoomMemberRecord{hostMember},
		Teams:   initialTeams,
		Drafts:  make(map[string][]TeamDraftEntry),
	}
	s.broker.SetState(ctx, state)

	return RoomAuthResponse{
		Room:        s.buildPublicSnapshot(ctx, state, &hostMember),
		Member:      hostMember,
		MemberToken: memberToken,
	}, nil
}

// JoinRoom validates access policy, capacity, passcode, and late-join rules, issuing a scoped memberToken.
func (s *Service) JoinRoom(ctx context.Context, caller *contracts.Principal, input JoinRoomInput) (RoomAuthResponse, error) {
	code := strings.TrimSpace(input.Code)
	if code == "" {
		return RoomAuthResponse{}, apperr.Validation(map[string]any{"field": "code"})
	}

	isGuestOrAnon := caller == nil || caller.IsGuest || caller.Role == contracts.RoleGuest || caller.UserID == uuid.Nil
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
		if state.Room.Status == RoomStatusClosed {
			return nil, apperr.New(apperr.ErrRoomNotFound, http.StatusNotFound, nil)
		}
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}

		// Reconnect check via userID or existing memberToken BEFORE gate checks so dropped players always recover.
		existingIdx := findMemberIndexForPrincipalOrToken(state.Members, caller, input.MemberToken)
		if existingIdx >= 0 {
			m := state.Members[existingIdx]
			if m.Status == MemberStatusKicked {
				return nil, apperr.Forbidden(apperr.ErrMemberKicked, nil)
			}
			if m.Status == MemberStatusActive || m.Status == MemberStatusLeft {
				if m.Status == MemberStatusLeft {
					if state.Room.IsLocked {
						return nil, apperr.Forbidden(apperr.ErrRoomLocked, nil)
					}
					if state.Room.HasPasscode && !security.VerifyPassword(input.Passcode, state.Room.PasscodeHash) {
						return nil, apperr.Forbidden(apperr.ErrRoomPasscodeInvalid, nil)
					}
				}
				tok, tokHash, err := game.GenerateSecretToken()
				if err != nil {
					return nil, apperr.Internal(err)
				}
				issuedToken = tok
				m.PlayerTokenHash = tokHash
				m.Status = MemberStatusActive
				m.LastSeenAt = now
				if trimmedNick := strings.TrimSpace(input.Nickname); trimmedNick != "" && state.Room.Status == RoomStatusWaiting {
					m.DisplayName = truncateName(trimmedNick, 50)
				}
				m.LastSeenFromLAN = &callerIsLAN
				state.Members[existingIdx] = m
				joinedMember = m
				wasReconnect = true

				plan := &RoomMutationPlan{UpsertMembers: []RoomMemberRecord{m}}
				if state.Room.Status == RoomStatusPlaying && state.Session != nil &&
					!(m.Role == MemberRoleHost && !state.Room.HostParticipates) &&
					findSessionPlayerIndexByMember(state.Players, m.ID) < 0 {
					if !state.Room.AllowLateJoin {
						return nil, apperr.Forbidden(apperr.ErrLateJoinDisabled, nil)
					}
					sp := createLateSessionPlayer(state, &m, now)
					plan.UpsertSessionPlayers = []RoomSessionPlayerRecord{sp}
					newTeamMember = true
				}
				s.broker.SetMemberNetworkClass(state.Room.ID, joinedMember.ID, callerIsLAN, now)
				return plan, nil
			}
		}

		// New room join gate checks.
		if state.Room.IsLocked {
			return nil, apperr.Forbidden(apperr.ErrRoomLocked, nil)
		}
		if state.Room.Status == RoomStatusPlaying && !state.Room.AllowLateJoin {
			return nil, apperr.Forbidden(apperr.ErrLateJoinDisabled, nil)
		}
		if state.Room.Status == RoomStatusCompleted {
			return nil, apperr.Conflict(apperr.ErrSessionCompleted, map[string]any{"roomStatus": state.Room.Status})
		}

		activeCount := countContestantMembers(state.Room, state.Members)
		if activeCount >= state.Room.MaxPlayers {
			return nil, apperr.Conflict(apperr.ErrRoomFull, map[string]any{"maxPlayers": state.Room.MaxPlayers})
		}

		if state.Room.HasPasscode && !security.VerifyPassword(input.Passcode, state.Room.PasscodeHash) {
			return nil, apperr.Forbidden(apperr.ErrRoomPasscodeInvalid, nil)
		}

		displayName := resolveMemberDisplayName(caller, input.Nickname)
		if isGuestOrAnon && strings.TrimSpace(input.Nickname) == "" {
			return nil, apperr.Validation(map[string]any{"field": "nickname", "reason": "required"})
		}

		tok, tokHash, err := game.GenerateSecretToken()
		if err != nil {
			return nil, apperr.Internal(err)
		}
		issuedToken = tok

		var guestID *uuid.UUID
		if caller != nil && caller.IsGuest && caller.UserID != uuid.Nil {
			gid := caller.UserID
			guestID = &gid
		}
		var assignedTeamID *uuid.UUID
		var upsertedTeams []RoomTeamRecord
		if state.Room.Mode == ModeTeamCoop && len(state.Teams) > 0 {
			bestIdx := pickSmallestTeamIndex(state.Teams, state.Members)
			tid := state.Teams[bestIdx].ID
			assignedTeamID = &tid
			if state.Teams[bestIdx].CaptainMemberID == nil {
				newCaptain := uuid.New()
				joinedMember.ID = newCaptain
				state.Teams[bestIdx].CaptainMemberID = &newCaptain
				upsertedTeams = []RoomTeamRecord{state.Teams[bestIdx]}
			}
		}

		if joinedMember.ID == uuid.Nil {
			joinedMember.ID = uuid.New()
		}
		joinedMember = RoomMemberRecord{
			ID:              joinedMember.ID,
			RoomID:          state.Room.ID,
			UserID:          game.RegisteredUserID(caller),
			GuestID:         guestID,
			DisplayName:     displayName,
			Role:            MemberRolePlayer,
			Status:          MemberStatusActive,
			TeamID:          assignedTeamID,
			PlayerTokenHash: tokHash,
			Online:          true,
			LastSeenAt:      now,
			LastSeenFromLAN: &callerIsLAN,
			JoinedAt:        now,
		}
		state.Members = append(state.Members, joinedMember)

		plan := &RoomMutationPlan{
			UpsertMembers: []RoomMemberRecord{joinedMember},
			UpsertTeams:   upsertedTeams,
		}
		if state.Room.Status == RoomStatusPlaying && state.Session != nil {
			sp := createLateSessionPlayer(state, &joinedMember, now)
			plan.UpsertSessionPlayers = []RoomSessionPlayerRecord{sp}
			newTeamMember = true
		}
		s.broker.SetMemberNetworkClass(state.Room.ID, joinedMember.ID, callerIsLAN, now)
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

// GetRoom resolves idOrCode and returns a safe PublicRoomSnapshot scoped cleanly to the caller's membership.
func (s *Service) GetRoom(ctx context.Context, caller *contracts.Principal, idOrCode, memberToken string) (PublicRoomSnapshot, error) {
	roomID, err := s.repo.ResolveRoomIDByCode(ctx, idOrCode)
	if err != nil {
		return PublicRoomSnapshot{}, err
	}
	state, err := s.loadRoomStateFast(ctx, roomID)
	if err != nil {
		return PublicRoomSnapshot{}, err
	}
	if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
		return PublicRoomSnapshot{}, err
	}

	var viewer *RoomMemberRecord
	if idx := findMemberIndexForPrincipalOrToken(state.Members, caller, memberToken); idx >= 0 {
		m := state.Members[idx]
		if m.Status == MemberStatusKicked {
			return PublicRoomSnapshot{}, apperr.Forbidden(apperr.ErrMemberKicked, nil)
		}
		if m.Status == MemberStatusActive {
			viewer = &m
		}
	}

	if viewer == nil {
		// Unjoined visitors get safe preview metadata ONLY (zero member tokens, drafts, or active quiz questions).
		preview := s.buildPublicPreview(state)
		return preview, nil
	}

	return s.buildPublicSnapshot(ctx, state, viewer), nil
}

// UpdateRoom updates waiting room quiz, mode, rules, passcode, or gate settings (Host/Admin only).
func (s *Service) UpdateRoom(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, input UpdateRoomInput) (PublicRoomSnapshot, error) {
	regUserID := game.RegisteredUserID(caller)
	if regUserID == nil || caller == nil {
		return PublicRoomSnapshot{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}

	now := s.clock.Now().UTC()
	sysInfo := s.sys.NetworkInfo()
	var policy contracts.AccessPolicy
	if input.NetworkMode != nil {
		var err error
		policy, err = s.sys.Capabilities(ctx)
		if err != nil {
			return PublicRoomSnapshot{}, err
		}
	}
	var loadedQuiz *game.QuizSource
	if input.QuizID != nil && *input.QuizID != uuid.Nil {
		src, err := s.quizLoader.LoadQuizSource(ctx, *input.QuizID, regUserID)
		if err != nil {
			return PublicRoomSnapshot{}, err
		}
		if err := game.EnsureQuizPlayable(src, caller, regUserID); err != nil {
			return PublicRoomSnapshot{}, err
		}
		loadedQuiz = &src
	}

	var downgradedActiveIDs map[uuid.UUID]bool
	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if !isHostOrAdmin(state.Room, caller) {
			return nil, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "room"})
		}
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}
		if state.Room.Status != RoomStatusWaiting {
			return nil, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "room_not_waiting"})
		}

		nextMode := state.Room.Mode
		if input.Mode != nil {
			nextMode = *input.Mode
		}
		rawCfg := input.Config
		if len(rawCfg) == 0 && nextMode == state.Room.Mode {
			encoded, _ := json.Marshal(state.Room.Config)
			rawCfg = encoded
		}
		hpPtr := input.HostParticipates
		if hpPtr == nil && nextMode == state.Room.Mode {
			v := state.Room.HostParticipates
			hpPtr = &v
		}
		ljPtr := input.AllowLateJoin
		if ljPtr == nil && nextMode == state.Room.Mode {
			v := state.Room.AllowLateJoin
			ljPtr = &v
		}
		maxP := state.Room.MaxPlayers
		if input.MaxPlayers != nil {
			maxP = *input.MaxPlayers
		}

		cfg, hp, lateJoin, clampedMax, err := NormalizeRoomConfig(nextMode, rawCfg, hpPtr, ljPtr, maxP)
		if err != nil {
			return nil, err
		}
		if activeCnt := countContestantMembers(state.Room, state.Members); activeCnt > clampedMax {
			return nil, apperr.Conflict(apperr.ErrRoomFull, map[string]any{"activeMembers": activeCnt, "maxPlayers": clampedMax})
		}

		state.Room.Mode = nextMode
		state.Room.Config = cfg
		state.Room.HostParticipates = hp
		state.Room.AllowLateJoin = lateJoin
		state.Room.MaxPlayers = clampedMax
		if loadedQuiz != nil {
			state.Room.QuizID = &loadedQuiz.ID
			state.Room.QuizTitle = loadedQuiz.Title
		}
		if input.NetworkMode != nil {
			nm := strings.TrimSpace(*input.NetworkMode)
			if nm != NetworkModeLAN && nm != NetworkModePublic {
				return nil, apperr.Validation(map[string]any{"field": "networkMode"})
			}
			if sysInfo.NetworkMode == NetworkModePublic && nm == NetworkModeLAN {
				return nil, apperr.Validation(map[string]any{"field": "networkMode"})
			}
			if nm != state.Room.NetworkMode {
				if nm == NetworkModePublic {
					if !policy.AllowWanRooms || !sysInfo.WANEnabled {
						return nil, apperr.Forbidden(apperr.ErrRoomWANDisabled, nil)
					}
				} else {
					if !CallerIsPrivateLAN(ctx) {
						return nil, apperr.Forbidden(apperr.ErrRoomLANOnly, nil)
					}
					enriched := slices.Clone(state.Members)
					if s.broker != nil {
						s.broker.EnrichMembers(state.Room.ID, enriched)
					}
					activeIDs := make(map[uuid.UUID]bool, len(enriched))
					for _, m := range enriched {
						if m.Status == MemberStatusActive {
							activeIDs[m.ID] = true
							if !m.IsPrivateLAN() {
								return nil, apperr.Conflict(apperr.ErrRoomHasWANMembers, nil)
							}
						}
					}
					if s.hub != nil && s.hub.HasActiveNonLANClient(state.Room.ID, activeIDs) {
						return nil, apperr.Conflict(apperr.ErrRoomHasWANMembers, nil)
					}
					downgradedActiveIDs = activeIDs
				}
				state.Room.NetworkMode = nm
			}
		}
		if input.ClearPasscode {
			state.Room.PasscodeHash = ""
			state.Room.HasPasscode = false
		} else if input.Passcode != nil && strings.TrimSpace(*input.Passcode) != "" {
			trimmedPass := strings.TrimSpace(*input.Passcode)
			if len([]rune(trimmedPass)) < 2 || len([]rune(trimmedPass)) > 32 {
				return nil, apperr.Validation(map[string]any{"field": "passcode"})
			}
			h, err := security.HashPassword(trimmedPass)
			if err != nil {
				return nil, apperr.Internal(err)
			}
			state.Room.PasscodeHash = h
			state.Room.HasPasscode = true
		}

		plan := &RoomMutationPlan{UpdateRoom: true}
		if nextMode == ModeTeamCoop && len(state.Teams) == 0 {
			for i := 0; i < 2; i++ {
				state.Teams = append(state.Teams, RoomTeamRecord{
					ID:         uuid.New(),
					RoomID:     state.Room.ID,
					Name:       defaultTeamPresets[i].Name,
					Color:      defaultTeamPresets[i].Color,
					OrderIndex: i,
					Status:     TeamStatusActive,
					CreatedAt:  now,
				})
			}
			plan.UpsertTeams = state.Teams
		}
		state.Room.UpdatedAt = now
		return plan, nil
	})
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	if downgradedActiveIDs != nil && s.hub != nil {
		s.hub.CloseNonActiveMembers(newState.Room.ID, downgradedActiveIDs)
	}
	s.syncAndBroadcastState(ctx, newState, nil)
	viewer := findViewerMember(newState.Members, caller, "")
	return s.buildPublicSnapshot(ctx, newState, viewer), nil
}

// LockRoom updates isLocked, allowLateJoin, and teamsLocked lobby gates (Host/Admin only).
func (s *Service) LockRoom(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, input LockRoomInput) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
		if !isHostOrAdmin(state.Room, caller) {
			return nil, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "room"})
		}
		if err := ensureRoomLANAccess(ctx, state.Room); err != nil {
			return nil, err
		}
		if input.IsLocked != nil {
			state.Room.IsLocked = *input.IsLocked
		}
		if input.AllowLateJoin != nil {
			if state.Room.Mode == ModeOneVsOne {
				state.Room.AllowLateJoin = false
			} else {
				state.Room.AllowLateJoin = *input.AllowLateJoin
			}
		}
		if input.TeamsLocked != nil {
			state.Room.TeamsLocked = *input.TeamsLocked
		}
		state.Room.UpdatedAt = now
		return &RoomMutationPlan{UpdateRoom: true}, nil
	})
	if err != nil {
		return PublicRoomSnapshot{}, err
	}

	s.syncAndBroadcastState(ctx, newState, nil)
	viewer := findViewerMember(newState.Members, caller, "")
	return s.buildPublicSnapshot(ctx, newState, viewer), nil
}

// KickMember revokes a participant's access from the room and closes their WebSocket session.
func (s *Service) KickMember(ctx context.Context, caller *contracts.Principal, roomID, targetMemberID uuid.UUID) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	var kickedMember RoomMemberRecord
	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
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

		plan := &RoomMutationPlan{
			UpsertMembers: []RoomMemberRecord{kickedMember},
		}
		// Transfer team captaincy if kicked member held captaincy.
		if kickedMember.TeamID != nil {
			if promoted := reassignCaptainIfNeeded(state.Teams, state.Members, *kickedMember.TeamID, kickedMember.ID); promoted != nil {
				plan.UpsertTeams = []RoomTeamRecord{*promoted}
			}
		}
		// Mark session player eliminated cleanly if match active.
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
	if err := ensureRoomLANAccess(ctx, preState.Room); err != nil {
		return err
	}
	eligibleHosts := make(map[uuid.UUID]bool)
	if policy, err := s.sys.Capabilities(ctx); err == nil {
		for _, m := range preState.Members {
			if m.Status == MemberStatusActive && m.UserID != nil && *m.UserID != uuid.Nil {
				if role, rErr := s.repo.GetUserRole(ctx, *m.UserID); rErr == nil {
					if role == contracts.RoleAdmin || policy.EffectiveCapabilities(role)[contracts.CapHostRoom] {
						eligibleHosts[*m.UserID] = true
					}
				}
			}
		}
	}

	var (
		leftMember    RoomMemberRecord
		finishedMatch bool
		revealPayload *RoomResultDetail
	)

	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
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

		plan := &RoomMutationPlan{
			UpsertMembers: []RoomMemberRecord{leftMember},
		}

		if leftMember.TeamID != nil {
			if promoted := reassignCaptainIfNeeded(state.Teams, state.Members, *leftMember.TeamID, leftMember.ID); promoted != nil {
				plan.UpsertTeams = append(plan.UpsertTeams, *promoted)
			}
		}

		// Handle Host departure strictly to registered host-capable users, else close/finalize cleanly.
		if leftMember.Role == MemberRoleHost {
			state.Members[idx].Role = MemberRolePlayer
			leftMember.Role = MemberRolePlayer
			plan.UpsertMembers[0] = state.Members[idx]
			successorIdx := findEligibleHostSuccessor(state.Members, eligibleHosts)
			if successorIdx >= 0 {
				state.Members[successorIdx].Role = MemberRoleHost
				newHostUserID := *state.Members[successorIdx].UserID
				state.Room.HostUserID = &newHostUserID
				state.Room.UpdatedAt = now
				plan.UpsertMembers = append(plan.UpsertMembers, state.Members[successorIdx])
				plan.UpdateRoom = true
			} else {
				state.Room.HostUserID = nil
				state.Room.UpdatedAt = now
				plan.UpdateRoom = true
				if state.Room.Status == RoomStatusWaiting {
					state.Room.Status = RoomStatusClosed
				} else if state.Room.Status == RoomStatusPlaying && state.Session != nil {
					if state.Room.Mode == ModeOneVsOne && findSessionPlayerIndexByMember(state.Players, leftMember.ID) >= 0 {
						forfeitID := leftMember.ID
						state.Session.ForfeitedByMemberID = &forfeitID
					}
					res := s.finalizeMatchInPlace(state, now, plan)
					revealPayload = &res
					finishedMatch = true
					return plan, nil
				}
			}
		}

		// Check 1v1 forfeit when any contestant leaves mid-match.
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

// ManageTeams handles team creation, voluntary team switching, round-robin auto-assignment, and captain promotion.
func (s *Service) ManageTeams(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string, input ManageTeamsInput) (PublicRoomSnapshot, error) {
	now := s.clock.Now().UTC()
	var updatedMemberTeam *struct {
		MemberID uuid.UUID
		TeamID   *uuid.UUID
	}
	var bulkReassigned []RoomMemberRecord

	newState, err := s.repo.MutateRoom(ctx, roomID, func(state *HotRoomState) (*RoomMutationPlan, error) {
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
			if len(state.Teams) >= 8 {
				return nil, apperr.Validation(map[string]any{"reason": "max_teams_reached"})
			}
			name := strings.TrimSpace(input.Name)
			if name == "" {
				preset := defaultTeamPresets[len(state.Teams)%len(defaultTeamPresets)]
				name = preset.Name
			}
			color := strings.TrimSpace(input.Color)
			if color == "" {
				color = defaultTeamPresets[len(state.Teams)%len(defaultTeamPresets)].Color
			}
			tm := RoomTeamRecord{
				ID:         uuid.New(),
				RoomID:     roomID,
				Name:       truncateName(name, 40),
				Color:      color,
				OrderIndex: len(state.Teams),
				Status:     TeamStatusActive,
				CreatedAt:  now,
			}
			state.Teams = append(state.Teams, tm)
			plan.UpsertTeams = []RoomTeamRecord{tm}

		case "join":
			if actor == nil || actor.Status != MemberStatusActive {
				return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
			}
			if state.Room.TeamsLocked && !isHost {
				return nil, apperr.Forbidden(apperr.ErrRoomLocked, map[string]any{"reason": "teams_locked"})
			}
			if input.TeamID == nil {
				return nil, apperr.Validation(map[string]any{"field": "teamId"})
			}
			tIdx := findTeamIndexByID(state.Teams, *input.TeamID)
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
			updatedMemberTeam = &struct {
				MemberID uuid.UUID
				TeamID   *uuid.UUID
			}{MemberID: actor.ID, TeamID: &tid}

		case "auto_assign":
			if !isHost {
				return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
			}
			targetCount := input.Count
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
				state.Teams = append(state.Teams, RoomTeamRecord{
					ID:         uuid.New(),
					RoomID:     roomID,
					Name:       defaultTeamPresets[idx%len(defaultTeamPresets)].Name,
					Color:      defaultTeamPresets[idx%len(defaultTeamPresets)].Color,
					OrderIndex: idx,
					Status:     TeamStatusActive,
					CreatedAt:  now,
				})
			}
			for tIdx := range state.Teams {
				state.Teams[tIdx].CaptainMemberID = nil
			}
			assignPos := 0
			for mIdx := range state.Members {
				m := &state.Members[mIdx]
				if m.Status != MemberStatusActive {
					continue
				}
				if m.Role == MemberRoleHost && !state.Room.HostParticipates {
					m.TeamID = nil
					plan.UpsertMembers = append(plan.UpsertMembers, *m)
					bulkReassigned = append(bulkReassigned, *m)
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
				bulkReassigned = append(bulkReassigned, *m)
			}
			plan.UpsertTeams = state.Teams[:targetCount]

		case "set_captain":
			if !isHost {
				return nil, apperr.Forbidden(apperr.ErrForbidden, nil)
			}
			if input.TeamID == nil || input.MemberID == nil {
				return nil, apperr.Validation(map[string]any{"field": "teamId/memberId"})
			}
			tIdx := findTeamIndexByID(state.Teams, *input.TeamID)
			if tIdx < 0 {
				return nil, apperr.NotFound(map[string]any{"resource": "team"})
			}
			mIdx := findMemberIndexByID(state.Members, *input.MemberID)
			if mIdx < 0 || state.Members[mIdx].Status != MemberStatusActive {
				return nil, apperr.NotFound(map[string]any{"resource": "room_member"})
			}
			tid := state.Teams[tIdx].ID
			cid := state.Members[mIdx].ID
			state.Members[mIdx].TeamID = &tid
			state.Teams[tIdx].CaptainMemberID = &cid
			plan.UpsertMembers = []RoomMemberRecord{state.Members[mIdx]}
			plan.UpsertTeams = []RoomTeamRecord{state.Teams[tIdx]}
			updatedMemberTeam = &struct {
				MemberID uuid.UUID
				TeamID   *uuid.UUID
			}{MemberID: cid, TeamID: &tid}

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

// GetResult builds rankings, team rankings, co-op KPI target outcomes, breakdown, and reviews.
func (s *Service) GetResult(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, memberToken string, sessionID *uuid.UUID) (RoomResultDetail, error) {
	loaded, err := s.repo.LoadSessionResult(ctx, roomID, sessionID)
	if err != nil {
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
		return RoomResultDetail{}, apperr.Conflict("match_not_completed", map[string]any{"roomId": roomID})
	}

	return s.buildResultDetail(loaded, viewer), nil
}

// ListRoomHistory returns paginated completed multiplayer matches attended by caller.
func (s *Service) ListRoomHistory(ctx context.Context, caller *contracts.Principal, filter RoomHistoryFilter) (RoomHistoryResult, error) {
	regID := game.RegisteredUserID(caller)
	if regID == nil {
		return RoomHistoryResult{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}
	return s.repo.ListRoomHistory(ctx, *regID, filter)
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

func (s *Service) syncAndBroadcastState(ctx context.Context, state HotRoomState, viewer *RoomMemberRecord) {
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
	netInfo := s.buildNetworkInfo(state.Room)
	return PublicRoomSnapshot{
		ServerTime:        s.clock.Now().UTC(),
		Room:              state.Room,
		Members:           []RoomMemberRecord{},
		Teams:             []RoomTeamRecord{},
		RequiresPasscode:  state.Room.HasPasscode,
		ActivePlayerCount: countActiveMembers(state.Members),
		NetworkInfo:       netInfo,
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
	netInfo := s.buildNetworkInfo(state.Room)
	snap := PublicRoomSnapshot{
		ServerTime:        s.clock.Now().UTC(),
		Room:              state.Room,
		Members:           membersCopy,
		Teams:             teamsCopy,
		CurrentMember:     viewerCopy,
		Session:           state.Session,
		ActivePlayerCount: len(state.Players),
		NetworkInfo:       netInfo,
	}

	if state.Session == nil {
		snap.ActivePlayerCount = countActiveMembers(state.Members)
		return snap
	}

	var currQ *game.SessionQuestionSnapshot
	if state.Session.CurrentQuestionIndex >= 0 && state.Session.CurrentQuestionIndex < len(state.Questions) {
		q := state.Questions[state.Session.CurrentQuestionIndex]
		currQ = &q
		if state.Session.Status == "in_progress" {
			dto := game.BuildPublicQuestionDTO(q, nil)
			snap.CurrentQuestion = &dto
		}
	}

	submittedSet := make(map[uuid.UUID]bool, len(state.Players))
	if currQ != nil {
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
	}

	snap.SubmittedCount = len(submittedSet)
	lb, tlb := buildLeaderboards(state, submittedSet)
	snap.Leaderboard = lb
	snap.TeamLeaderboard = tlb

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

func (s *Service) buildNetworkInfo(rm RoomRecord) NetworkJoinInfo {
	if s.sys == nil {
		return ComputeRoomJoinInfo(rm.NetworkMode, "", "", "", 80, rm.NetworkMode == NetworkModeLAN, rm.Code)
	}
	info := s.sys.NetworkInfo()
	lanBase := info.LANBaseURL
	if lanBase == "" && info.NetworkMode == NetworkModeLAN {
		lanBase = info.JoinBaseURL
	}
	pubBase := info.PublicBaseURL
	if pubBase == "" && info.NetworkMode == NetworkModePublic {
		pubBase = info.JoinBaseURL
	}
	return ComputeRoomJoinInfo(rm.NetworkMode, lanBase, pubBase, info.HostIP, info.Port, info.NeedsHostIPConfirmation, rm.Code)
}

func generateUniqueRoomCode(ctx context.Context, repo Repository) (string, error) {
	for attempt := 0; attempt < 8; attempt++ {
		buf := make([]byte, 6)
		for i := range buf {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(inviteCodeAlphabet))))
			if err != nil {
				return "", apperr.Internal(err)
			}
			buf[i] = inviteCodeAlphabet[n.Int64()]
		}
		code := string(buf)
		_, err := repo.ResolveRoomIDByCode(ctx, code)
		if err != nil {
			// ErrRoomNotFound means code is available!
			return code, nil
		}
	}
	return "", apperr.Internal(nil)
}

func resolveMemberDisplayName(caller *contracts.Principal, explicit string) string {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return truncateName(trimmed, 50)
	}
	if caller != nil && strings.TrimSpace(caller.Username) != "" {
		return truncateName(caller.Username, 50)
	}
	return "Khách"
}

func truncateName(s string, maxLen int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxLen {
		return string(r)
	}
	return string(r[:maxLen])
}

func isHostOrAdmin(r RoomRecord, caller *contracts.Principal) bool {
	if caller == nil || caller.IsGuest {
		return false
	}
	if caller.Role == contracts.RoleAdmin {
		return true
	}
	return r.HostUserID != nil && *r.HostUserID == caller.UserID
}

func findMemberIndexForPrincipalOrToken(members []RoomMemberRecord, caller *contracts.Principal, token string) int {
	trimmed := strings.TrimSpace(token)
	if trimmed != "" {
		tokHash := game.HashToken(trimmed)
		for i, m := range members {
			if m.PlayerTokenHash != "" && m.PlayerTokenHash == tokHash {
				return i
			}
		}
	}
	if caller != nil && !caller.IsGuest && caller.UserID != uuid.Nil {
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

func sessionVersionOrOne(sess *RoomSessionRecord) int64 {
	if sess == nil || sess.Version <= 0 {
		return 1
	}
	return sess.Version
}
