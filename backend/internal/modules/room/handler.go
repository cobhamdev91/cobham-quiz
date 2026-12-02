package room

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

const (
	roomTokenCookieName = "cobham_room_token"
	roomTokenHeaderName = "X-Room-Member-Token"
	roomCookieMaxAgeSec = 14400
	wsSubprotocolBase   = "cobham-ws"
)

// AccessTokenAuthenticator verifies raw Bearer JWT tokens supplied over WebSocket subprotocols or headers.
type AccessTokenAuthenticator interface {
	AuthenticateAccessToken(ctx context.Context, rawToken string) (contracts.Principal, error)
}

// OriginCheckFunc validates CORS/WebSocket request Origin headers.
type OriginCheckFunc func(origin string) bool

// Handler exposes HTTP REST endpoints and the /ws WebSocket gateway for multiplayer rooms.
type Handler struct {
	svc              *Service
	broker           *RealtimeBroker
	hub              *WSHub
	tokenAuth        AccessTokenAuthenticator
	checkOrigin      OriginCheckFunc
	cookieSecure     bool
	cookieSecureMode string
	upgrader         websocket.Upgrader
}

// NewHandler constructs a multiplayer room HTTP + WebSocket Handler.
func NewHandler(
	svc *Service,
	broker *RealtimeBroker,
	hub *WSHub,
	tokenAuth AccessTokenAuthenticator,
	checkOrigin OriginCheckFunc,
	cookieSecure bool,
) *Handler {
	mode := httpx.CookieSecureFalse
	if cookieSecure {
		mode = httpx.CookieSecureTrue
	}
	return NewHandlerWithCookieMode(svc, broker, hub, tokenAuth, checkOrigin, mode)
}

// NewHandlerWithCookieMode constructs a multiplayer room Handler using an explicit cookie security policy mode ("auto" | "true" | "false").
func NewHandlerWithCookieMode(
	svc *Service,
	broker *RealtimeBroker,
	hub *WSHub,
	tokenAuth AccessTokenAuthenticator,
	checkOrigin OriginCheckFunc,
	cookieSecureMode string,
) *Handler {
	h := &Handler{
		svc:              svc,
		broker:           broker,
		hub:              hub,
		tokenAuth:        tokenAuth,
		checkOrigin:      checkOrigin,
		cookieSecure:     cookieSecureMode == httpx.CookieSecureTrue,
		cookieSecureMode: cookieSecureMode,
	}
	h.upgrader = websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		Subprotocols:    []string{wsSubprotocolBase},
		CheckOrigin: func(r *http.Request) bool {
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if origin == "" {
				return true
			}
			if checkOrigin != nil {
				return checkOrigin(origin)
			}
			return true
		},
	}
	return h
}

// RegisterRoutes mounts all /api/v1/rooms REST endpoints onto api.
func (h *Handler) RegisterRoutes(api chi.Router, mw contracts.RouteAuth) {
	api.Group(func(ar chi.Router) {
		ar.Use(mw.RequireAuth)
		ar.Get("/rooms/history", h.ListRoomHistory)
		ar.With(mw.RequireCapability(contracts.CapHostRoom)).Post("/rooms", h.CreateRoom)
		ar.Patch("/rooms/{id}", h.UpdateRoom)
		ar.Post("/rooms/{id}/lock", h.LockRoom)
		ar.Post("/rooms/{id}/kick", h.KickMember)
		ar.Post("/rooms/{id}/start", h.StartMatch)
		ar.Post("/rooms/{id}/reveal", h.RevealQuestion)
		ar.Post("/rooms/{id}/next", h.NextQuestion)
		ar.Post("/rooms/{id}/finish", h.FinishMatch)
		ar.Post("/rooms/{id}/reset", h.ResetRoom)
	})

	api.Group(func(pr chi.Router) {
		pr.Use(mw.OptionalAuth)
		pr.Get("/rooms", h.ListOpenRooms)
		pr.Get("/rooms/modes", h.ListModes)
		pr.Post("/rooms/join", h.JoinRoom)
		pr.Get("/rooms/{idOrCode}", h.GetRoom)
		pr.Post("/rooms/{id}/leave", h.LeaveRoom)
		pr.Post("/rooms/{id}/teams", h.ManageTeams)
		pr.Post("/rooms/{id}/answers", h.SubmitAnswer)
		pr.Post("/rooms/{id}/team-draft", h.SubmitTeamDraft)
		pr.Post("/rooms/{id}/team-lock", h.LockTeamAnswer)
		pr.Get("/rooms/{id}/result", h.GetResult)
	})
}

// RegisterWS mounts the /ws live multiplayer WebSocket upgrade handler on root router r.
func (h *Handler) RegisterWS(r chi.Router) {
	r.Get("/ws", h.ServeWS)
}

// ListModes handles GET /rooms/modes.
func (h *Handler) ListModes(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"modes": h.svc.ListModes()})
}

// ListOpenRooms handles GET /rooms.
func (h *Handler) ListOpenRooms(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, err := parseOptionalIntParam(q.Get("limit"), "limit")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	offset, err := parseOptionalIntParam(q.Get("offset"), "offset")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.svc.ListOpenRooms(r.Context(), optionalPrincipal(r), RoomDirectoryFilter{
		Status: q.Get("status"),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// CreateRoom handles POST /rooms.
func (h *Handler) CreateRoom(w http.ResponseWriter, r *http.Request) {
	var input CreateRoomInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	res, err := h.svc.CreateRoom(r.Context(), &caller, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.setMemberTokenCookie(w, r, res.MemberToken)
	httpx.WriteJSON(w, http.StatusCreated, res)
}

// JoinRoom handles POST /rooms/join.
func (h *Handler) JoinRoom(w http.ResponseWriter, r *http.Request) {
	var input JoinRoomInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if strings.TrimSpace(input.MemberToken) == "" {
		input.MemberToken = extractRoomMemberToken(r)
	}
	res, err := h.svc.JoinRoom(r.Context(), optionalPrincipal(r), input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.setMemberTokenCookie(w, r, res.MemberToken)
	httpx.WriteJSON(w, http.StatusOK, res)
}

// GetRoom handles GET /rooms/{idOrCode}.
func (h *Handler) GetRoom(w http.ResponseWriter, r *http.Request) {
	idOrCode := strings.TrimSpace(chi.URLParam(r, "idOrCode"))
	snap, err := h.svc.GetRoom(r.Context(), optionalPrincipal(r), idOrCode, extractRoomMemberToken(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// UpdateRoom handles PATCH /rooms/{id}.
func (h *Handler) UpdateRoom(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	var input UpdateRoomInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	snap, err := h.svc.UpdateRoom(r.Context(), &caller, roomID, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// LockRoom handles POST /rooms/{id}/lock.
func (h *Handler) LockRoom(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	var input LockRoomInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	snap, err := h.svc.LockRoom(r.Context(), &caller, roomID, input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// KickMember handles POST /rooms/{id}/kick.
func (h *Handler) KickMember(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	var body struct {
		MemberID uuid.UUID `json:"memberId"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if body.MemberID == uuid.Nil {
		httpx.WriteError(w, apperr.Validation(map[string]any{"field": "memberId"}))
		return
	}
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	snap, err := h.svc.KickMember(r.Context(), &caller, roomID, body.MemberID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// LeaveRoom handles POST /rooms/{id}/leave.
func (h *Handler) LeaveRoom(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	if err := h.svc.LeaveRoom(r.Context(), optionalPrincipal(r), roomID, extractRoomMemberToken(r)); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"left": true})
}

// ManageTeams handles POST /rooms/{id}/teams.
func (h *Handler) ManageTeams(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	var input ManageTeamsInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	snap, err := h.svc.ManageTeams(r.Context(), optionalPrincipal(r), roomID, extractRoomMemberToken(r), input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// StartMatch handles POST /rooms/{id}/start.
func (h *Handler) StartMatch(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	snap, err := h.svc.StartMatch(r.Context(), &caller, roomID, extractRoomMemberToken(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// RevealQuestion handles POST /rooms/{id}/reveal.
func (h *Handler) RevealQuestion(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	snap, err := h.svc.RevealQuestion(r.Context(), &caller, roomID, extractRoomMemberToken(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// NextQuestion handles POST /rooms/{id}/next.
func (h *Handler) NextQuestion(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	snap, err := h.svc.NextQuestion(r.Context(), &caller, roomID, extractRoomMemberToken(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// FinishMatch handles POST /rooms/{id}/finish.
func (h *Handler) FinishMatch(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	snap, err := h.svc.FinishMatch(r.Context(), &caller, roomID, extractRoomMemberToken(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// ResetRoom handles POST /rooms/{id}/reset.
func (h *Handler) ResetRoom(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	snap, err := h.svc.ResetRoom(r.Context(), &caller, roomID, extractRoomMemberToken(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// SubmitAnswer handles POST /rooms/{id}/answers.
func (h *Handler) SubmitAnswer(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	var input SubmitRoomAnswerInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	snap, err := h.svc.SubmitAnswer(r.Context(), optionalPrincipal(r), roomID, extractRoomMemberToken(r), input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// SubmitTeamDraft handles POST /rooms/{id}/team-draft.
func (h *Handler) SubmitTeamDraft(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	var input SubmitTeamDraftInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	snap, err := h.svc.SubmitTeamDraft(r.Context(), optionalPrincipal(r), roomID, extractRoomMemberToken(r), input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// LockTeamAnswer handles POST /rooms/{id}/team-lock.
func (h *Handler) LockTeamAnswer(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	var input LockTeamAnswerInput
	if err := httpx.DecodeJSON(r, &input); err != nil {
		httpx.WriteError(w, err)
		return
	}
	snap, err := h.svc.LockTeamAnswer(r.Context(), optionalPrincipal(r), roomID, extractRoomMemberToken(r), input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snap)
}

// GetResult handles GET /rooms/{id}/result.
func (h *Handler) GetResult(w http.ResponseWriter, r *http.Request) {
	roomID, ok := parseUUIDParam(w, r, "id", "roomId")
	if !ok {
		return
	}
	var sessionID *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("sessionId")); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil || parsed == uuid.Nil {
			httpx.WriteError(w, apperr.Validation(map[string]any{"field": "sessionId"}))
			return
		}
		sessionID = &parsed
	}
	res, err := h.svc.GetResult(r.Context(), optionalPrincipal(r), roomID, extractRoomMemberToken(r), sessionID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// ListRoomHistory handles GET /rooms/history.
func (h *Handler) ListRoomHistory(w http.ResponseWriter, r *http.Request) {
	caller, ok := contracts.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, apperr.Unauthorized(apperr.ErrUnauthorized))
		return
	}
	q := r.URL.Query()
	limit, err := parseOptionalIntParam(q.Get("limit"), "limit")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	offset, err := parseOptionalIntParam(q.Get("offset"), "offset")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.svc.ListRoomHistory(r.Context(), &caller, RoomHistoryFilter{
		Mode:   q.Get("mode"),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func parseOptionalIntParam(raw, field string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	val, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, apperr.Validation(map[string]any{"field": field})
	}
	return val, nil
}

// ServeWS upgrades authenticated HTTP clients onto GET /ws?roomId=<uuid>.
func (h *Handler) ServeWS(w http.ResponseWriter, r *http.Request) {
	rawRoom := strings.TrimSpace(r.URL.Query().Get("roomId"))
	if rawRoom == "" {
		httpx.WriteError(w, apperr.Validation(map[string]any{"field": "roomId"}))
		return
	}
	roomID, err := h.svc.repo.ResolveRoomIDByCode(r.Context(), rawRoom)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	caller, memberToken := h.extractWSAuth(r)
	state, err := h.svc.loadRoomStateFast(r.Context(), roomID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := ensureRoomLANAccess(r.Context(), state.Room); err != nil {
		httpx.WriteError(w, err)
		return
	}

	mIdx := findMemberIndexForPrincipalOrToken(state.Members, caller, memberToken)
	if mIdx < 0 {
		httpx.WriteError(w, apperr.Forbidden(apperr.ErrForbidden, map[string]any{"resource": "room_ws"}))
		return
	}
	member := state.Members[mIdx]
	if member.Status == MemberStatusKicked {
		httpx.WriteError(w, apperr.Forbidden(apperr.ErrMemberKicked, nil))
		return
	}
	if member.Status != MemberStatusActive {
		httpx.WriteError(w, apperr.Forbidden(apperr.ErrForbidden, nil))
		return
	}

	// gorilla/websocket already negotiates Subprotocols ([]string{wsSubprotocolBase})
	// via h.upgrader; passing it again in responseHeader emits a duplicate header that Chromium rejects.
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	callerIsLAN := CallerIsPrivateLAN(r.Context())
	now := h.svc.clock.Now().UTC()
	h.broker.SetMemberNetworkClass(roomID, member.ID, callerIsLAN, now)
	h.broker.MarkConnected(roomID, member.ID, now)
	client := h.hub.RegisterWithNet(conn, roomID, member.ID, member.TeamID, member.Role, callerIsLAN)

	// Immediately deliver authoritative resync snapshot and publish updated online presence to peers.
	h.svc.syncAndBroadcastState(r.Context(), state, nil)

	wsCtx := context.Background()
	if netInfo, ok := httpx.NetInfoFromContext(r.Context()); ok {
		wsCtx = httpx.ContextWithNetInfo(wsCtx, netInfo)
	}
	mid := member.ID
	client.RunPumps(
		wsCtx,
		func() {
			h.broker.TouchPresence(roomID, mid, h.svc.clock.Now().UTC())
		},
		func(frame WSInboundFrame) {
			h.handleWSAction(wsCtx, roomID, mid, caller, memberToken, frame)
		},
		func() {
			discNow := h.svc.clock.Now().UTC()
			h.broker.MarkDisconnected(roomID, mid, discNow)
			if st, err := h.svc.loadRoomStateFast(wsCtx, roomID); err == nil {
				h.svc.syncAndBroadcastState(wsCtx, st, nil)
			}
		},
	)
}

func (h *Handler) handleWSAction(ctx context.Context, roomID, memberID uuid.UUID, caller *contracts.Principal, memberToken string, frame WSInboundFrame) {
	var actionErr error
	switch frame.Action {
	case ActionPing:
		h.hub.SendToMember(roomID, memberID, WSEnvelope{
			Event:      EventPong,
			RoomID:     roomID,
			ServerTime: h.svc.clock.Now().UTC(),
			Payload:    map[string]any{"ok": true},
		})
		return

	case ActionRoomResync:
		snap, err := h.svc.GetRoom(ctx, caller, roomID.String(), memberToken)
		if err != nil {
			actionErr = err
		} else {
			h.hub.SendToMember(roomID, memberID, WSEnvelope{
				Event:      EventRoomState,
				Version:    sessionVersionOrOne(snap.Session),
				RoomID:     roomID,
				SessionID:  snap.Room.ActiveSessionID,
				ServerTime: h.svc.clock.Now().UTC(),
				Payload:    snap,
			})
			return
		}

	case ActionAnswerSubmit:
		var in SubmitRoomAnswerInput
		if err := json.Unmarshal(frame.Payload, &in); err != nil {
			actionErr = apperr.Validation(map[string]any{"field": "payload"})
		} else {
			_, actionErr = h.svc.SubmitAnswer(ctx, caller, roomID, memberToken, in)
		}

	case ActionTeamDraftAnswer:
		var in SubmitTeamDraftInput
		if err := json.Unmarshal(frame.Payload, &in); err != nil {
			actionErr = apperr.Validation(map[string]any{"field": "payload"})
		} else {
			_, actionErr = h.svc.SubmitTeamDraft(ctx, caller, roomID, memberToken, in)
		}

	case ActionTeamLockAnswer:
		var in LockTeamAnswerInput
		if len(frame.Payload) > 0 && json.Unmarshal(frame.Payload, &in) != nil {
			actionErr = apperr.Validation(map[string]any{"field": "payload"})
		} else {
			_, actionErr = h.svc.LockTeamAnswer(ctx, caller, roomID, memberToken, in)
		}

	case ActionTeamSignal:
		var in struct {
			Signal string `json:"signal"`
		}
		if err := json.Unmarshal(frame.Payload, &in); err != nil {
			actionErr = apperr.Validation(map[string]any{"field": "payload"})
		} else {
			actionErr = h.svc.SendTeamSignal(ctx, caller, roomID, memberToken, in.Signal)
		}

	case ActionHostReveal:
		_, actionErr = h.svc.RevealQuestion(ctx, caller, roomID, memberToken)

	case ActionHostNext:
		_, actionErr = h.svc.NextQuestion(ctx, caller, roomID, memberToken)

	case ActionHostFinish:
		_, actionErr = h.svc.FinishMatch(ctx, caller, roomID, memberToken)

	default:
		actionErr = apperr.Validation(map[string]any{"field": "action", "action": frame.Action})
	}

	if actionErr != nil {
		payload := map[string]any{"code": apperr.ErrInternal}
		if ae, ok := actionErr.(*apperr.AppError); ok {
			payload["code"] = ae.Code
			if ae.Params != nil {
				payload["params"] = ae.Params
			}
		}
		h.hub.SendToMember(roomID, memberID, WSEnvelope{
			Event:      EventError,
			RoomID:     roomID,
			ServerTime: h.svc.clock.Now().UTC(),
			Payload:    payload,
		})
	}
}

func (h *Handler) extractWSAuth(r *http.Request) (*contracts.Principal, string) {
	var (
		bearerToken string
		memberToken string
	)
	for _, proto := range websocket.Subprotocols(r) {
		trimmed := strings.TrimSpace(proto)
		if strings.HasPrefix(trimmed, "bearer.") {
			bearerToken = strings.TrimPrefix(trimmed, "bearer.")
		} else if strings.HasPrefix(trimmed, "member.") {
			memberToken = strings.TrimPrefix(trimmed, "member.")
		}
	}
	if bearerToken == "" {
		authHdr := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(strings.ToLower(authHdr), "bearer ") {
			bearerToken = strings.TrimSpace(authHdr[7:])
		}
	}
	if memberToken == "" {
		memberToken = extractRoomMemberToken(r)
	}

	var caller *contracts.Principal
	if bearerToken != "" && h.tokenAuth != nil {
		if p, err := h.tokenAuth.AuthenticateAccessToken(r.Context(), bearerToken); err == nil {
			cp := p
			caller = &cp
		}
	}
	return caller, memberToken
}

func (h *Handler) setMemberTokenCookie(w http.ResponseWriter, r *http.Request, token string) {
	if token == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     roomTokenCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   roomCookieMaxAgeSec,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   httpx.ShouldUseSecureCookie(r, h.cookieSecureMode),
	})
}

func optionalPrincipal(r *http.Request) *contracts.Principal {
	if p, ok := contracts.PrincipalFromContext(r.Context()); ok {
		return &p
	}
	return nil
}

func extractRoomMemberToken(r *http.Request) string {
	if tok := strings.TrimSpace(r.Header.Get(roomTokenHeaderName)); tok != "" {
		return tok
	}
	if cookie, err := r.Cookie(roomTokenCookieName); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

func parseUUIDParam(w http.ResponseWriter, r *http.Request, param, field string) (uuid.UUID, bool) {
	raw := strings.TrimSpace(chi.URLParam(r, param))
	parsed, err := uuid.Parse(raw)
	if err != nil || parsed == uuid.Nil {
		httpx.WriteError(w, apperr.Validation(map[string]any{"field": field, "reason": "invalid_uuid"}))
		return uuid.Nil, false
	}
	return parsed, true
}
