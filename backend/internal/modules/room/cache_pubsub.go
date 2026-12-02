package room

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

const (
	roomStateTTL  = 2 * time.Hour
	roomDraftsTTL = 2 * time.Hour
)

type pubsubWireEnvelope struct {
	Envelope       WSEnvelope `json:"envelope"`
	TargetTeamID   *uuid.UUID `json:"targetTeamId,omitempty"`
	TargetMemberID *uuid.UUID `json:"targetMemberId,omitempty"`
	IncludeHost    bool       `json:"includeHost,omitempty"`
}

// RealtimeBroker coordinates Redis hot state caching, team drafts, presence status, and cross-node Pub/Sub fanout.
type RealtimeBroker struct {
	rdb *goredis.Client
	hub *WSHub
	log *slog.Logger

	mu           sync.RWMutex
	memStates    map[uuid.UUID]HotRoomState
	memDrafts    map[string]map[uuid.UUID]TeamDraftEntry // key: roomId:sessionId:qId
	memSeq       map[uuid.UUID]*atomic.Int64
	presence     map[string]*memberPresenceEntry // key: roomId:memberId
	lastReveal   map[string]QuestionRevealPayload // key: roomId:sessionId:qIndex
}

type memberPresenceEntry struct {
	RoomID          uuid.UUID
	MemberID        uuid.UUID
	Online          bool
	ConnCount       int
	LastSeenAt      time.Time
	DisconnectedAt  *time.Time
	LastSeenFromLAN *bool `json:"lastSeenFromLan,omitempty"`
}

// NewRealtimeBroker creates a RealtimeBroker backed optionally by Redis and attached to hub.
func NewRealtimeBroker(rdb *goredis.Client, hub *WSHub, log *slog.Logger) *RealtimeBroker {
	if log == nil {
		log = slog.Default()
	}
	return &RealtimeBroker{
		rdb:        rdb,
		hub:        hub,
		log:        log,
		memStates:  make(map[uuid.UUID]HotRoomState),
		memDrafts:  make(map[string]map[uuid.UUID]TeamDraftEntry),
		memSeq:     make(map[uuid.UUID]*atomic.Int64),
		presence:   make(map[string]*memberPresenceEntry),
		lastReveal: make(map[string]QuestionRevealPayload),
	}
}

func roomStateCacheKey(roomID uuid.UUID) string {
	return "room:" + roomID.String() + ":state"
}

func roomSeqCacheKey(roomID uuid.UUID) string {
	return "room:" + roomID.String() + ":seq"
}

func roomDraftHashKey(roomID, sessionID, qID uuid.UUID) string {
	return fmt.Sprintf("room:%s:drafts:%s:%s", roomID.String(), sessionID.String(), qID.String())
}

func roomPubSubChannel(roomID uuid.UUID) string {
	return "room:" + roomID.String() + ":pubsub"
}

func presenceKey(roomID, memberID uuid.UUID) string {
	return roomID.String() + ":" + memberID.String()
}

func revealKey(roomID, sessionID uuid.UUID, qIndex int) string {
	return fmt.Sprintf("%s:%s:%d", roomID.String(), sessionID.String(), qIndex)
}

func roomRevealCacheKey(roomID, sessionID uuid.UUID, qIndex int) string {
	return fmt.Sprintf("room:%s:reveal:%s:%d", roomID.String(), sessionID.String(), qIndex)
}

func roomPresenceHashKey(roomID uuid.UUID) string {
	return "room:" + roomID.String() + ":presence"
}

// StartPubSubLoop subscribes to room:*:pubsub on Redis so multi-instance backend nodes fan out events seamlessly.
func (b *RealtimeBroker) StartPubSubLoop(ctx context.Context) {
	if b.rdb == nil {
		return
	}
	sub := b.rdb.PSubscribe(ctx, "room:*:pubsub")
	ch := sub.Channel()
	go func() {
		defer func() { _ = sub.Close() }()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				var wire pubsubWireEnvelope
				if err := json.Unmarshal([]byte(msg.Payload), &wire); err != nil {
					b.log.Warn("invalid room pubsub message", "error", err)
					continue
				}
				env := wire.Envelope
				env.TargetTeamID = wire.TargetTeamID
				env.TargetMemberID = wire.TargetMemberID
				env.IncludeHost = wire.IncludeHost
				if b.hub != nil {
					b.hub.Deliver(env)
				}
			}
		}
	}()
}

// NextSequence generates a monotonically increasing event sequence per room.
func (b *RealtimeBroker) NextSequence(ctx context.Context, roomID uuid.UUID) int64 {
	if b.rdb != nil {
		if seq, err := b.rdb.Incr(ctx, roomSeqCacheKey(roomID)).Result(); err == nil {
			_ = b.rdb.Expire(ctx, roomSeqCacheKey(roomID), roomStateTTL).Err()
			return seq
		}
	}
	b.mu.Lock()
	ctr, ok := b.memSeq[roomID]
	if !ok {
		ctr = &atomic.Int64{}
		b.memSeq[roomID] = ctr
	}
	b.mu.Unlock()
	return ctr.Add(1)
}

// Publish emits an event across Redis Pub/Sub when configured or directly into the local WSHub.
func (b *RealtimeBroker) Publish(ctx context.Context, env WSEnvelope) {
	if env.Sequence == 0 {
		env.Sequence = b.NextSequence(ctx, env.RoomID)
	}
	if env.ServerTime.IsZero() {
		env.ServerTime = time.Now().UTC()
	}
	if b.rdb != nil {
		wire := pubsubWireEnvelope{
			Envelope:       env,
			TargetTeamID:   env.TargetTeamID,
			TargetMemberID: env.TargetMemberID,
			IncludeHost:    env.IncludeHost,
		}
		if payload, err := json.Marshal(wire); err == nil {
			if err := b.rdb.Publish(ctx, roomPubSubChannel(env.RoomID), payload).Err(); err == nil {
				return
			}
		}
	}
	if b.hub != nil {
		b.hub.Deliver(env)
	}
}

type cachedHotRoomState struct {
	State          HotRoomState         `json:"state"`
	PasscodeHash   string               `json:"passcodeHash,omitempty"`
	MemberHashes   map[uuid.UUID]string `json:"memberHashes,omitempty"`
	MemberLANFlags map[uuid.UUID]*bool  `json:"memberLanFlags,omitempty"`
}

func cloneBoolPtr(bp *bool) *bool {
	if bp == nil {
		return nil
	}
	v := *bp
	return &v
}

func cloneTimePtr(tp *time.Time) *time.Time {
	if tp == nil {
		return nil
	}
	v := *tp
	return &v
}

func cloneHotRoomState(st HotRoomState) HotRoomState {
	out := st
	out.Members = slices.Clone(st.Members)
	for i := range out.Members {
		out.Members[i].DisconnectedAt = cloneTimePtr(st.Members[i].DisconnectedAt)
		out.Members[i].LastSeenFromLAN = cloneBoolPtr(st.Members[i].LastSeenFromLAN)
	}
	out.Teams = slices.Clone(st.Teams)
	if st.Session != nil {
		sc := *st.Session
		sc.StartedAt = cloneTimePtr(sc.StartedAt)
		sc.EndedAt = cloneTimePtr(sc.EndedAt)
		sc.QuestionStartedAt = cloneTimePtr(sc.QuestionStartedAt)
		sc.QuestionDeadlineAt = cloneTimePtr(sc.QuestionDeadlineAt)
		sc.QuestionEndedAt = cloneTimePtr(sc.QuestionEndedAt)
		out.Session = &sc
	}
	out.Players = slices.Clone(st.Players)
	out.Questions = slices.Clone(st.Questions)
	out.Answers = slices.Clone(st.Answers)
	if len(st.Drafts) > 0 {
		draftsCopy := make(map[string][]TeamDraftEntry, len(st.Drafts))
		for k, v := range st.Drafts {
			draftsCopy[k] = slices.Clone(v)
		}
		out.Drafts = draftsCopy
	}
	return out
}

// SetState stores HotRoomState in Redis (when enabled) and in local fallback cache.
func (b *RealtimeBroker) SetState(ctx context.Context, state HotRoomState) {
	cloned := cloneHotRoomState(state)
	b.mu.Lock()
	b.memStates[cloned.Room.ID] = cloned
	b.mu.Unlock()
	if b.rdb != nil {
		memberHashes := make(map[uuid.UUID]string, len(state.Members))
		memberLANFlags := make(map[uuid.UUID]*bool, len(state.Members))
		for _, m := range state.Members {
			if m.PlayerTokenHash != "" {
				memberHashes[m.ID] = m.PlayerTokenHash
			}
			if m.LastSeenFromLAN != nil {
				memberLANFlags[m.ID] = cloneBoolPtr(m.LastSeenFromLAN)
			}
		}
		envelope := cachedHotRoomState{
			State:          state,
			PasscodeHash:   state.Room.PasscodeHash,
			MemberHashes:   memberHashes,
			MemberLANFlags: memberLANFlags,
		}
		if raw, err := json.Marshal(envelope); err == nil {
			_ = b.rdb.Set(ctx, roomStateCacheKey(state.Room.ID), raw, roomStateTTL).Err()
		}
	}
}

// GetState reads HotRoomState from Redis first, falling back to local memory cache.
func (b *RealtimeBroker) GetState(ctx context.Context, roomID uuid.UUID) (HotRoomState, bool) {
	if b.rdb != nil {
		if raw, err := b.rdb.Get(ctx, roomStateCacheKey(roomID)).Bytes(); err == nil && len(raw) > 0 {
			var envelope cachedHotRoomState
			if json.Unmarshal(raw, &envelope) == nil && envelope.State.Room.ID != uuid.Nil {
				st := envelope.State
				st.Room.PasscodeHash = envelope.PasscodeHash
				for i := range st.Members {
					if h, ok := envelope.MemberHashes[st.Members[i].ID]; ok {
						st.Members[i].PlayerTokenHash = h
					}
					if f, ok := envelope.MemberLANFlags[st.Members[i].ID]; ok {
						st.Members[i].LastSeenFromLAN = cloneBoolPtr(f)
					}
				}
				return st, true
			}
		}
	}
	b.mu.RLock()
	st, ok := b.memStates[roomID]
	if ok {
		st = cloneHotRoomState(st)
	}
	b.mu.RUnlock()
	return st, ok
}

// InvalidateState removes cached room state after mutations requiring reload or cleanup.
func (b *RealtimeBroker) InvalidateState(ctx context.Context, roomID uuid.UUID) {
	b.mu.Lock()
	delete(b.memStates, roomID)
	b.mu.Unlock()
	if b.rdb != nil {
		_ = b.rdb.Del(ctx, roomStateCacheKey(roomID)).Err()
	}
}

// SetTeamDraft stores one teammate's selected answer draft for the current consensus_coop question.
func (b *RealtimeBroker) SetTeamDraft(ctx context.Context, roomID, sessionID, qID uuid.UUID, entry TeamDraftEntry) []TeamDraftEntry {
	key := roomDraftHashKey(roomID, sessionID, qID)
	b.mu.Lock()
	m, ok := b.memDrafts[key]
	if !ok {
		m = make(map[uuid.UUID]TeamDraftEntry)
		b.memDrafts[key] = m
	}
	m[entry.MemberID] = entry
	b.mu.Unlock()

	if b.rdb != nil {
		if raw, err := json.Marshal(entry); err == nil {
			_ = b.rdb.HSet(ctx, key, entry.MemberID.String(), raw).Err()
			_ = b.rdb.Expire(ctx, key, roomDraftsTTL).Err()
		}
	}
	return b.ListTeamDrafts(ctx, roomID, sessionID, qID, entry.TeamID)
}

// ListTeamDrafts lists current drafts filtered optionally to one teamID (nil returns all teams' drafts).
func (b *RealtimeBroker) ListTeamDrafts(ctx context.Context, roomID, sessionID, qID, teamID uuid.UUID) []TeamDraftEntry {
	key := roomDraftHashKey(roomID, sessionID, qID)
	var all []TeamDraftEntry
	if b.rdb != nil {
		if rawMap, err := b.rdb.HGetAll(ctx, key).Result(); err == nil && len(rawMap) > 0 {
			for _, raw := range rawMap {
				var e TeamDraftEntry
				if json.Unmarshal([]byte(raw), &e) == nil {
					if teamID == uuid.Nil || e.TeamID == teamID {
						all = append(all, e)
					}
				}
			}
			return all
		}
	}
	b.mu.RLock()
	if m, ok := b.memDrafts[key]; ok {
		for _, e := range m {
			if teamID == uuid.Nil || e.TeamID == teamID {
				all = append(all, e)
			}
		}
	}
	b.mu.RUnlock()
	return all
}

// ClearQuestionDrafts removes all team drafts for a question after resolution or advance.
func (b *RealtimeBroker) ClearQuestionDrafts(ctx context.Context, roomID, sessionID, qID uuid.UUID) {
	key := roomDraftHashKey(roomID, sessionID, qID)
	b.mu.Lock()
	delete(b.memDrafts, key)
	b.mu.Unlock()
	if b.rdb != nil {
		_ = b.rdb.Del(ctx, key).Err()
	}
}

// SaveReveal stores the most recent question reveal payload in memory and Redis for room:resync recovery.
func (b *RealtimeBroker) SaveReveal(roomID, sessionID uuid.UUID, qIndex int, reveal QuestionRevealPayload) {
	b.mu.Lock()
	b.lastReveal[revealKey(roomID, sessionID, qIndex)] = reveal
	b.mu.Unlock()
	if b.rdb != nil {
		if raw, err := json.Marshal(reveal); err == nil {
			_ = b.rdb.Set(context.Background(), roomRevealCacheKey(roomID, sessionID, qIndex), raw, roomStateTTL).Err()
		}
	}
}

// GetReveal fetches cached reveal payload from Redis first, falling back to local memory.
func (b *RealtimeBroker) GetReveal(roomID, sessionID uuid.UUID, qIndex int) (QuestionRevealPayload, bool) {
	if b.rdb != nil {
		if raw, err := b.rdb.Get(context.Background(), roomRevealCacheKey(roomID, sessionID, qIndex)).Bytes(); err == nil && len(raw) > 0 {
			var rev QuestionRevealPayload
			if json.Unmarshal(raw, &rev) == nil && rev.QuestionID != uuid.Nil {
				return rev, true
			}
		}
	}
	b.mu.RLock()
	r, ok := b.lastReveal[revealKey(roomID, sessionID, qIndex)]
	b.mu.RUnlock()
	return r, ok
}

func (b *RealtimeBroker) persistPresenceEntry(roomID, memberID uuid.UUID, entry memberPresenceEntry) {
	if b.rdb == nil {
		return
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return
	}
	key := roomPresenceHashKey(roomID)
	_ = b.rdb.HSet(context.Background(), key, memberID.String(), raw).Err()
	_ = b.rdb.Expire(context.Background(), key, roomStateTTL).Err()
}

// MarkConnected records an active WebSocket attachment for memberID and clears any disconnect grace timestamp.
func (b *RealtimeBroker) MarkConnected(roomID, memberID uuid.UUID, now time.Time) {
	key := presenceKey(roomID, memberID)
	b.mu.Lock()
	p, ok := b.presence[key]
	if !ok {
		p = &memberPresenceEntry{RoomID: roomID, MemberID: memberID}
		b.presence[key] = p
	}
	p.ConnCount++
	p.Online = true
	p.LastSeenAt = now
	p.DisconnectedAt = nil
	snapshot := *p
	b.mu.Unlock()
	b.persistPresenceEntry(roomID, memberID, snapshot)
}

// TouchPresence refreshes online heartbeat timestamp for an active connection or REST poll.
func (b *RealtimeBroker) TouchPresence(roomID, memberID uuid.UUID, now time.Time) {
	key := presenceKey(roomID, memberID)
	b.mu.Lock()
	p, ok := b.presence[key]
	var snapshot *memberPresenceEntry
	if ok {
		p.LastSeenAt = now
		if p.ConnCount > 0 {
			p.Online = true
			p.DisconnectedAt = nil
		}
		cp := *p
		snapshot = &cp
	}
	b.mu.Unlock()
	if snapshot != nil {
		b.persistPresenceEntry(roomID, memberID, *snapshot)
	}
}

// MarkDisconnected decrements active socket count and marks DisconnectedAt once all sockets close.
func (b *RealtimeBroker) MarkDisconnected(roomID, memberID uuid.UUID, now time.Time) {
	key := presenceKey(roomID, memberID)
	b.mu.Lock()
	p, ok := b.presence[key]
	var snapshot *memberPresenceEntry
	if ok {
		if p.ConnCount > 0 {
			p.ConnCount--
		}
		if p.ConnCount == 0 {
			p.Online = false
			ts := now
			p.DisconnectedAt = &ts
		}
		cp := *p
		snapshot = &cp
	}
	b.mu.Unlock()
	if snapshot != nil {
		b.persistPresenceEntry(roomID, memberID, *snapshot)
	}
}

// SetPresence overrides live presence explicitly (useful in deterministic disconnect tests).
func (b *RealtimeBroker) SetPresence(roomID, memberID uuid.UUID, online bool, disconnectedAt *time.Time, lastSeen time.Time) {
	key := presenceKey(roomID, memberID)
	entry := &memberPresenceEntry{
		RoomID:         roomID,
		MemberID:       memberID,
		Online:         online,
		ConnCount:      boolToInt(online),
		LastSeenAt:     lastSeen,
		DisconnectedAt: disconnectedAt,
	}
	b.mu.Lock()
	b.presence[key] = entry
	snapshot := *entry
	b.mu.Unlock()
	b.persistPresenceEntry(roomID, memberID, snapshot)
}

// SetMemberNetworkClass records whether memberID last joined or connected from a private LAN IP.
func (b *RealtimeBroker) SetMemberNetworkClass(roomID, memberID uuid.UUID, isPrivateLAN bool, now time.Time) {
	if b == nil {
		return
	}
	key := presenceKey(roomID, memberID)
	b.mu.Lock()
	p, ok := b.presence[key]
	if !ok {
		p = &memberPresenceEntry{
			RoomID:     roomID,
			MemberID:   memberID,
			Online:     true,
			LastSeenAt: now,
		}
		b.presence[key] = p
	}
	p.LastSeenFromLAN = cloneBoolPtr(&isPrivateLAN)
	if now.After(p.LastSeenAt) {
		p.LastSeenAt = now
	}
	snapshot := *p
	snapshot.LastSeenFromLAN = cloneBoolPtr(p.LastSeenFromLAN)
	b.mu.Unlock()
	b.persistPresenceEntry(roomID, memberID, snapshot)
}

// EnrichMembers annotates live Online, DisconnectedAt, and LastSeenFromLAN metadata onto RoomMemberRecord slices.
func (b *RealtimeBroker) EnrichMembers(roomID uuid.UUID, members []RoomMemberRecord) {
	var redisPresence map[string]memberPresenceEntry
	if b.rdb != nil {
		if rawMap, err := b.rdb.HGetAll(context.Background(), roomPresenceHashKey(roomID)).Result(); err == nil && len(rawMap) > 0 {
			redisPresence = make(map[string]memberPresenceEntry, len(rawMap))
			for field, raw := range rawMap {
				var e memberPresenceEntry
				if json.Unmarshal([]byte(raw), &e) == nil {
					redisPresence[field] = e
				}
			}
		}
	}

	b.mu.RLock()
	defer b.mu.RUnlock()
	for i := range members {
		key := presenceKey(roomID, members[i].ID)
		p, ok := b.presence[key]
		if redisPresence != nil {
			if re, exists := redisPresence[members[i].ID.String()]; exists {
				if !ok || re.LastSeenAt.After(p.LastSeenAt) ||
					(re.LastSeenAt.Equal(p.LastSeenAt) && re.LastSeenFromLAN != nil && p.LastSeenFromLAN == nil) {
					reCopy := re
					p = &reCopy
					ok = true
				}
			}
		}
		if ok {
			members[i].Online = p.Online
			if p.DisconnectedAt != nil {
				d := *p.DisconnectedAt
				members[i].DisconnectedAt = &d
			} else {
				members[i].DisconnectedAt = nil
			}
			if p.LastSeenFromLAN != nil {
				members[i].LastSeenFromLAN = cloneBoolPtr(p.LastSeenFromLAN)
			}
			if p.LastSeenAt.After(members[i].LastSeenAt) {
				members[i].LastSeenAt = p.LastSeenAt
			}
		} else {
			// Default newly joined REST members as reachable during initial connect grace until socket attaches.
			members[i].Online = members[i].Status == MemberStatusActive
		}
	}
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
