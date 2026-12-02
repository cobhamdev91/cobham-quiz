package room

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/quizplay"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/security"
)

const inviteCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

var defaultTeamColors = map[string]string{
	contracts.TeamPresetRed:    "#DC2626",
	contracts.TeamPresetBlue:   "#2563EB",
	contracts.TeamPresetYellow: "#D97706",
	contracts.TeamPresetGreen:  "#16A34A",
}

// Service implements server-authoritative multiplayer rooms, lobby orchestration, and match execution.
type Service struct {
	repo       Repository
	quizLoader contracts.QuizSourceReader
	roleReader contracts.UserRoleReader
	engine     contracts.QuestionEngine
	sys        SystemProvider
	broker     *RealtimeBroker
	hub        *WSHub
	clock      clock.Clock
	scorer     *quizplay.ScoringPipeline
	log        *slog.Logger
}

// NewService constructs a multiplayer room Service, resolving contracts.UserRoleReader automatically when repo implements it.
func NewService(
	repo Repository,
	quizLoader contracts.QuizSourceReader,
	engine contracts.QuestionEngine,
	sys SystemProvider,
	broker *RealtimeBroker,
	hub *WSHub,
	clk clock.Clock,
) *Service {
	var rr contracts.UserRoleReader
	if reader, ok := repo.(contracts.UserRoleReader); ok {
		rr = reader
	}
	return NewServiceWithDeps(repo, quizLoader, rr, engine, sys, broker, hub, clk, nil)
}

// NewServiceWithDeps constructs a multiplayer room Service with explicit boundary ports and structured logger.
func NewServiceWithDeps(
	repo Repository,
	quizLoader contracts.QuizSourceReader,
	roleReader contracts.UserRoleReader,
	engine contracts.QuestionEngine,
	sys SystemProvider,
	broker *RealtimeBroker,
	hub *WSHub,
	clk clock.Clock,
	log *slog.Logger,
) *Service {
	if clk == nil {
		clk = clock.RealClock{}
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		repo:       repo,
		quizLoader: quizLoader,
		roleReader: roleReader,
		engine:     engine,
		sys:        sys,
		broker:     broker,
		hub:        hub,
		clock:      clk,
		scorer:     quizplay.NewDefaultScoringPipeline(),
		log:        log,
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
	return s.repo.ListOpenRooms(ctx, caller.RegisteredUUID(), filter)
}

// CreateRoom provisions a new room, optional passcode hash, initial host member, and default teams for team_coop.
func (s *Service) CreateRoom(ctx context.Context, caller *contracts.Principal, input CreateRoomInput) (RoomAuthResponse, error) {
	regUserID := caller.RegisteredUUID()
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
	if err := quizplay.EnsureQuizPlayable(src, caller, regUserID); err != nil {
		return RoomAuthResponse{}, err
	}

	cfg, hostParticipates, allowLateJoin, maxPlayers, err := NormalizeRoomConfig(
		input.Mode, input.Config, input.HostParticipates, input.AllowLateJoin, input.MaxPlayers,
	)
	if err != nil {
		return RoomAuthResponse{}, err
	}
	if candidates := quizplay.FilterQuestions(src.Questions, nil, cfg.Rules.ToSessionRules()); len(candidates) == 0 {
		return RoomAuthResponse{}, apperr.New(apperr.ErrNoMatchingQuestions, http.StatusBadRequest, nil)
	}

	netMode, err := resolveCreateNetworkMode(ctx, input.NetworkMode, policy, s.sys.NetworkInfo())
	if err != nil {
		return RoomAuthResponse{}, err
	}
	passcodeHash, err := hashOptionalPasscode(input.Passcode)
	if err != nil {
		return RoomAuthResponse{}, err
	}
	memberToken, memberTokenHash, err := security.GenerateSecretToken()
	if err != nil {
		return RoomAuthResponse{}, apperr.Internal(err)
	}
	code, err := generateUniqueRoomCode(ctx, s.repo)
	if err != nil {
		return RoomAuthResponse{}, err
	}

	now := s.clock.Now().UTC()
	roomID := uuid.New()
	hostMemberID := uuid.New()
	initialTeams, hostTeamID := buildInitialTeams(input.Mode, roomID, hostMemberID, hostParticipates, now)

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
		DisplayName:     resolveMemberDisplayName(caller, input.DisplayName),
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
	if err := ensureGuestRoomScope(caller, state.Room); err != nil {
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
		return s.buildPublicPreview(state), nil
	}
	return s.buildPublicSnapshot(ctx, state, viewer), nil
}

// UpdateRoom updates waiting room quiz, mode, rules, passcode, or gate settings (Host/Admin only).
func (s *Service) UpdateRoom(ctx context.Context, caller *contracts.Principal, roomID uuid.UUID, input UpdateRoomInput) (PublicRoomSnapshot, error) {
	regUserID := caller.RegisteredUUID()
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
	var loadedQuiz *contracts.QuizSource
	if input.QuizID != nil && *input.QuizID != uuid.Nil {
		src, err := s.quizLoader.LoadQuizSource(ctx, *input.QuizID, regUserID)
		if err != nil {
			return PublicRoomSnapshot{}, err
		}
		if err := quizplay.EnsureQuizPlayable(src, caller, regUserID); err != nil {
			return PublicRoomSnapshot{}, err
		}
		loadedQuiz = &src
	}

	var downgradedActiveIDs map[uuid.UUID]bool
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
		if state.Room.Status != RoomStatusWaiting {
			return nil, apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "room_not_waiting"})
		}

		if err := applyNormalizedRoomConfig(&state.Room, state.Members, input); err != nil {
			return nil, err
		}
		if loadedQuiz != nil {
			state.Room.QuizID = &loadedQuiz.ID
			state.Room.QuizTitle = loadedQuiz.Title
		}
		if input.NetworkMode != nil {
			activeIDs, err := s.applyNetworkModeTransition(ctx, state, *input.NetworkMode, policy, sysInfo)
			if err != nil {
				return nil, err
			}
			if activeIDs != nil {
				downgradedActiveIDs = activeIDs
			}
		}
		if err := applyRoomPasscodeUpdate(&state.Room, input.Passcode, input.ClearPasscode); err != nil {
			return nil, err
		}

		plan := &RoomMutationPlan{UpdateRoom: true}
		if state.Room.Mode == ModeTeamCoop && len(state.Teams) == 0 {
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
		if err := ensureGuestRoomScope(caller, state.Room); err != nil {
			return nil, err
		}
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

// ListRoomHistory returns paginated completed multiplayer matches attended by caller.
func (s *Service) ListRoomHistory(ctx context.Context, caller *contracts.Principal, filter RoomHistoryFilter) (RoomHistoryResult, error) {
	regID := caller.RegisteredUUID()
	if regID == nil {
		return RoomHistoryResult{}, apperr.Unauthorized(apperr.ErrUnauthorized)
	}
	return s.repo.ListRoomHistory(ctx, *regID, filter)
}

func resolveCreateNetworkMode(
	ctx context.Context,
	requested string,
	policy contracts.AccessPolicy,
	sysInfo contracts.NetworkInfo,
) (string, error) {
	netMode := strings.TrimSpace(requested)
	if netMode == "" {
		if sysInfo.NetworkMode == NetworkModePublic {
			netMode = NetworkModePublic
		} else {
			netMode = NetworkModeLAN
		}
	}
	if netMode != NetworkModeLAN && netMode != NetworkModePublic {
		return "", apperr.Validation(map[string]any{"field": "networkMode"})
	}
	if sysInfo.NetworkMode == NetworkModePublic && netMode == NetworkModeLAN {
		return "", apperr.Validation(map[string]any{"field": "networkMode"})
	}
	if netMode == NetworkModePublic {
		if !policy.AllowWanRooms || !sysInfo.WANEnabled {
			return "", apperr.Forbidden(apperr.ErrRoomWANDisabled, nil)
		}
		return netMode, nil
	}
	if !CallerIsPrivateLAN(ctx) {
		return "", apperr.Forbidden(apperr.ErrRoomLANOnly, nil)
	}
	return netMode, nil
}

func hashOptionalPasscode(passcode string) (string, error) {
	trimmed := strings.TrimSpace(passcode)
	if trimmed == "" {
		return "", nil
	}
	if len([]rune(trimmed)) < 2 || len([]rune(trimmed)) > 32 {
		return "", apperr.Validation(map[string]any{"field": "passcode"})
	}
	h, err := security.HashPassword(trimmed)
	if err != nil {
		return "", apperr.Internal(err)
	}
	return h, nil
}

func buildInitialTeams(mode string, roomID, hostMemberID uuid.UUID, hostParticipates bool, now time.Time) ([]RoomTeamRecord, *uuid.UUID) {
	if mode != ModeTeamCoop {
		return nil, nil
	}
	teams := make([]RoomTeamRecord, 0, 2)
	var hostTeamID *uuid.UUID
	for i := 0; i < 2; i++ {
		tid := uuid.New()
		name, color := defaultTeamPreset(i)
		tm := RoomTeamRecord{
			ID:         tid,
			RoomID:     roomID,
			Name:       name,
			Color:      color,
			OrderIndex: i,
			Status:     TeamStatusActive,
			CreatedAt:  now,
		}
		if i == 0 && hostParticipates {
			hmID := hostMemberID
			tm.CaptainMemberID = &hmID
			hostTeamID = &tid
		}
		teams = append(teams, tm)
	}
	return teams, hostTeamID
}

func applyNormalizedRoomConfig(rm *RoomRecord, members []RoomMemberRecord, input UpdateRoomInput) error {
	nextMode := rm.Mode
	if input.Mode != nil {
		nextMode = *input.Mode
	}
	rawCfg := input.Config
	if len(rawCfg) == 0 && nextMode == rm.Mode {
		encoded, err := json.Marshal(rm.Config)
		if err != nil {
			return apperr.Internal(err)
		}
		rawCfg = encoded
	}
	hpPtr := input.HostParticipates
	if hpPtr == nil && nextMode == rm.Mode {
		v := rm.HostParticipates
		hpPtr = &v
	}
	ljPtr := input.AllowLateJoin
	if ljPtr == nil && nextMode == rm.Mode {
		v := rm.AllowLateJoin
		ljPtr = &v
	}
	maxP := rm.MaxPlayers
	if input.MaxPlayers != nil {
		maxP = *input.MaxPlayers
	}

	cfg, hp, lateJoin, clampedMax, err := NormalizeRoomConfig(nextMode, rawCfg, hpPtr, ljPtr, maxP)
	if err != nil {
		return err
	}
	if activeCnt := countContestantMembers(*rm, members); activeCnt > clampedMax {
		return apperr.Conflict(apperr.ErrRoomFull, map[string]any{"activeMembers": activeCnt, "maxPlayers": clampedMax})
	}
	rm.Mode = nextMode
	rm.Config = cfg
	rm.HostParticipates = hp
	rm.AllowLateJoin = lateJoin
	rm.MaxPlayers = clampedMax
	return nil
}

func (s *Service) applyNetworkModeTransition(
	ctx context.Context,
	state *HotRoomState,
	targetMode string,
	policy contracts.AccessPolicy,
	sysInfo contracts.NetworkInfo,
) (map[uuid.UUID]bool, error) {
	nm := strings.TrimSpace(targetMode)
	if nm != NetworkModeLAN && nm != NetworkModePublic {
		return nil, apperr.Validation(map[string]any{"field": "networkMode"})
	}
	if sysInfo.NetworkMode == NetworkModePublic && nm == NetworkModeLAN {
		return nil, apperr.Validation(map[string]any{"field": "networkMode"})
	}
	if nm == state.Room.NetworkMode {
		return nil, nil
	}
	if nm == NetworkModePublic {
		if !policy.AllowWanRooms || !sysInfo.WANEnabled {
			return nil, apperr.Forbidden(apperr.ErrRoomWANDisabled, nil)
		}
		state.Room.NetworkMode = nm
		return nil, nil
	}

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
	state.Room.NetworkMode = nm
	return activeIDs, nil
}

func applyRoomPasscodeUpdate(rm *RoomRecord, passcode *string, clear bool) error {
	if clear {
		rm.PasscodeHash = ""
		rm.HasPasscode = false
		return nil
	}
	if passcode == nil || strings.TrimSpace(*passcode) == "" {
		return nil
	}
	hashed, err := hashOptionalPasscode(*passcode)
	if err != nil {
		return err
	}
	rm.PasscodeHash = hashed
	rm.HasPasscode = true
	return nil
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

func defaultTeamPreset(idx int) (string, string) {
	presets := contracts.DefaultTeamPresets()
	key := presets[idx%len(presets)]
	color := defaultTeamColors[key]
	if color == "" {
		color = "#2563EB"
	}
	return key, color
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
		if _, err := repo.ResolveRoomIDByCode(ctx, code); err != nil {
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
	return "player"
}

func truncateName(s string, maxLen int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxLen {
		return string(r)
	}
	return string(r[:maxLen])
}

func isHostOrAdmin(r RoomRecord, caller *contracts.Principal) bool {
	if caller == nil || caller.IsGuestPrincipal() {
		return false
	}
	if caller.Role == contracts.RoleAdmin {
		return true
	}
	return r.HostUserID != nil && *r.HostUserID == caller.UserID
}
