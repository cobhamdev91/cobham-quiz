package room

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const (
	wsWriteWait       = 10 * time.Second
	wsPongWait        = 45 * time.Second
	wsPingPeriod      = 15 * time.Second
	wsMaxMessageBytes = 64 * 1024
	wsSendQueueDepth  = 64
)

// WSClient represents a single authenticated WebSocket subscriber joined to one room.
type WSClient struct {
	hub          *WSHub
	conn         *websocket.Conn
	roomID       uuid.UUID
	memberID     uuid.UUID
	teamID       *uuid.UUID
	role         string
	isPrivateLAN bool
	send         chan []byte
	closeMu      sync.Mutex
	closed       bool
}

// WSHub manages local WebSocket clients grouped by room ID with safe single-writer pumps and slow-consumer eviction.
type WSHub struct {
	mu    sync.RWMutex
	rooms map[uuid.UUID]map[*WSClient]struct{}
	log   *slog.Logger
}

// NewWSHub constructs a new thread-safe WSHub.
func NewWSHub(log *slog.Logger) *WSHub {
	if log == nil {
		log = slog.Default()
	}
	return &WSHub{
		rooms: make(map[uuid.UUID]map[*WSClient]struct{}),
		log:   log,
	}
}

// Register creates a WSClient, adds it to its room bucket, and returns it so caller can run read/write loops.
func (h *WSHub) Register(conn *websocket.Conn, roomID, memberID uuid.UUID, teamID *uuid.UUID, role string) *WSClient {
	return h.RegisterWithNet(conn, roomID, memberID, teamID, role, true)
}

// RegisterWithNet registers a WSClient annotated with whether the peer arrived from a private LAN IP.
func (h *WSHub) RegisterWithNet(conn *websocket.Conn, roomID, memberID uuid.UUID, teamID *uuid.UUID, role string, isPrivateLAN bool) *WSClient {
	client := &WSClient{
		hub:          h,
		conn:         conn,
		roomID:       roomID,
		memberID:     memberID,
		teamID:       teamID,
		role:         role,
		isPrivateLAN: isPrivateLAN,
		send:         make(chan []byte, wsSendQueueDepth),
	}
	h.mu.Lock()
	set, ok := h.rooms[roomID]
	if !ok {
		set = make(map[*WSClient]struct{})
		h.rooms[roomID] = set
	}
	set[client] = struct{}{}
	h.mu.Unlock()
	return client
}

// HasNonLANClient reports whether roomID currently has any connected WebSocket client from a non-private WAN IP.
func (h *WSHub) HasNonLANClient(roomID uuid.UUID) bool {
	return h.HasActiveNonLANClient(roomID, nil)
}

// HasActiveNonLANClient reports whether roomID has any connected WAN socket, filtered to activeMemberIDs when provided.
func (h *WSHub) HasActiveNonLANClient(roomID uuid.UUID, activeMemberIDs map[uuid.UUID]bool) bool {
	if h == nil {
		return false
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	set := h.rooms[roomID]
	for c := range set {
		if activeMemberIDs != nil && !activeMemberIDs[c.memberID] {
			continue
		}
		if !c.isPrivateLAN {
			return true
		}
	}
	return false
}

// CloseNonActiveMembers closes any local sockets in roomID whose memberID is not present in activeMemberIDs.
func (h *WSHub) CloseNonActiveMembers(roomID uuid.UUID, activeMemberIDs map[uuid.UUID]bool) {
	if h == nil {
		return
	}
	h.mu.Lock()
	set := h.rooms[roomID]
	var toClose []*WSClient
	for c := range set {
		if !activeMemberIDs[c.memberID] {
			delete(set, c)
			toClose = append(toClose, c)
		}
	}
	if len(set) == 0 && set != nil {
		delete(h.rooms, roomID)
	}
	h.mu.Unlock()
	for _, c := range toClose {
		c.closeSend()
	}
}

// UpdateMemberTeam updates a connected socket's team membership after lobby team assignment changes.
func (h *WSHub) UpdateMemberTeam(roomID, memberID uuid.UUID, teamID *uuid.UUID) {
	h.mu.Lock()
	set := h.rooms[roomID]
	for c := range set {
		if c.memberID == memberID {
			c.teamID = teamID
		}
	}
	h.mu.Unlock()
}

// Unregister removes client from its room and closes its outbound queue.
func (h *WSHub) Unregister(client *WSClient) {
	if client == nil {
		return
	}
	h.mu.Lock()
	if set, ok := h.rooms[client.roomID]; ok {
		delete(set, client)
		if len(set) == 0 {
			delete(h.rooms, client.roomID)
		}
	}
	h.mu.Unlock()
	client.closeSend()
}

// SendToMember enqueues a direct envelope to sockets belonging to memberID inside roomID.
func (h *WSHub) SendToMember(roomID, memberID uuid.UUID, env WSEnvelope) {
	env.TargetMemberID = &memberID
	h.Deliver(env)
}

// CloseMember terminates active WebSocket sessions belonging to memberID cleanly after write flush.
func (h *WSHub) CloseMember(roomID, memberID uuid.UUID) {
	h.mu.Lock()
	set := h.rooms[roomID]
	var toClose []*WSClient
	for c := range set {
		if c.memberID == memberID {
			delete(set, c)
			toClose = append(toClose, c)
		}
	}
	if len(set) == 0 && set != nil {
		delete(h.rooms, roomID)
	}
	h.mu.Unlock()

	for _, c := range toClose {
		c.closeSend()
	}
}

// Deliver serializes env once and enqueues it cleanly to matching sockets in env.RoomID.
func (h *WSHub) Deliver(env WSEnvelope) {
	if env.Event == EventTeamUpdate {
		h.syncMemberTeamsFromEnvelope(env)
	}

	raw, err := json.Marshal(env)
	if err != nil {
		return
	}

	h.mu.RLock()
	set := h.rooms[env.RoomID]
	if len(set) == 0 {
		h.mu.RUnlock()
		return
	}
	targets := make([]*WSClient, 0, len(set))
	for c := range set {
		if env.TargetMemberID != nil && c.memberID != *env.TargetMemberID {
			continue
		}
		if env.TargetTeamID != nil {
			inTeam := c.teamID != nil && *c.teamID == *env.TargetTeamID
			isHost := env.IncludeHost && c.role == MemberRoleHost
			if !inTeam && !isHost {
				continue
			}
		}
		targets = append(targets, c)
	}
	h.mu.RUnlock()

	for _, c := range targets {
		if !c.trySend(raw) {
			h.log.Warn("evicting slow websocket client", "roomId", env.RoomID, "memberId", c.memberID)
			h.Unregister(c)
			_ = c.conn.Close()
		}
	}

	if env.Event == EventRoomKicked && env.TargetMemberID != nil {
		h.CloseMember(env.RoomID, *env.TargetMemberID)
	} else if env.Event == EventMemberLeft {
		if mid, ok := extractMemberIDFromPayload(env.Payload); ok {
			h.CloseMember(env.RoomID, mid)
		}
	}
}

func (h *WSHub) syncMemberTeamsFromEnvelope(env WSEnvelope) {
	raw, err := json.Marshal(env.Payload)
	if err != nil {
		return
	}
	var parsed struct {
		MemberTeams map[string]string `json:"memberTeams"`
	}
	if json.Unmarshal(raw, &parsed) != nil || len(parsed.MemberTeams) == 0 {
		return
	}
	h.mu.Lock()
	set := h.rooms[env.RoomID]
	for c := range set {
		if tidStr, ok := parsed.MemberTeams[c.memberID.String()]; ok {
			if tidStr == "" {
				c.teamID = nil
			} else if parsedID, parseErr := uuid.Parse(tidStr); parseErr == nil {
				idCopy := parsedID
				c.teamID = &idCopy
			}
		}
	}
	h.mu.Unlock()
}

func extractMemberIDFromPayload(payload any) (uuid.UUID, bool) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return uuid.Nil, false
	}
	var parsed struct {
		MemberID string `json:"memberId"`
	}
	if json.Unmarshal(raw, &parsed) != nil || parsed.MemberID == "" {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(parsed.MemberID)
	return id, err == nil
}

// ConnectionCount returns currently registered local WS connections for roomID.
func (h *WSHub) ConnectionCount(roomID uuid.UUID) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms[roomID])
}

func (c *WSClient) trySend(raw []byte) bool {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closed {
		return false
	}
	select {
	case c.send <- raw:
		return true
	default:
		return false
	}
}

func (c *WSClient) closeSend() {
	c.closeMu.Lock()
	if !c.closed {
		c.closed = true
		close(c.send)
	}
	c.closeMu.Unlock()
}

// RunPumps executes the single-writer outbound loop and inbound action reader until disconnect or context shutdown.
func (c *WSClient) RunPumps(
	ctx context.Context,
	onTouch func(),
	onAction func(frame WSInboundFrame),
	onDisconnect func(),
) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		c.writePump(ctx)
	}()

	defer func() {
		c.hub.Unregister(c)
		_ = c.conn.Close()
		wg.Wait()
		if onDisconnect != nil {
			onDisconnect()
		}
	}()

	c.conn.SetReadLimit(wsMaxMessageBytes)
	_ = c.conn.SetReadDeadline(time.Now().Add(wsPongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(wsPongWait))
		if onTouch != nil {
			onTouch()
		}
		return nil
	})

	for {
		_, payload, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		_ = c.conn.SetReadDeadline(time.Now().Add(wsPongWait))
		if onTouch != nil {
			onTouch()
		}
		var frame WSInboundFrame
		if err := json.Unmarshal(payload, &frame); err != nil {
			if errRaw, mErr := json.Marshal(WSEnvelope{
				Event:      EventError,
				RoomID:     c.roomID,
				ServerTime: time.Now().UTC(),
				Payload:    map[string]any{"code": "ERR_VALIDATION", "reason": "invalid_ws_frame"},
			}); mErr == nil {
				c.trySend(errRaw)
			}
			continue
		}
		if onAction != nil {
			onAction(frame)
		}
	}
}

func (c *WSClient) writePump(ctx context.Context) {
	ticker := time.NewTicker(wsPingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case <-ctx.Done():
			_ = c.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, "shutdown"), time.Now().Add(wsWriteWait))
			return
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(wsWriteWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
