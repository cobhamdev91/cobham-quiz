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
	roomStateTTL         = 2 * time.Hour
	roomDraftsTTL        = 2 * time.Hour
	roomEvictionInterval = 5 * time.Minute
	roomRedisTimeout     = 2 * time.Second
)

type pubsubWireEnvelope struct {
	Envelope       WSEnvelope `json:"envelope"`
	TargetTeamID   *uuid.UUID `json:"targetTeamId,omitempty"`
	TargetMemberID *uuid.UUID `json:"targetMemberId,omitempty"`
	IncludeHost    bool       `json:"includeHost,omitempty"`
}

type cachedMemState struct {
	state     HotRoomState
	expiresAt time.Time
}

type cachedMemDrafts struct {
	entries   map[uuid.UUID]TeamDraftEntry
	expiresAt time.Time
}

type cachedMemReveal struct {
	reveal    QuestionRevealPayload
	expiresAt time.Time
}

type memSeqEntry struct {
	counter  atomic.Int64
	lastUsed time.Time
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

// RealtimeBroker coordinates Redis hot state caching, team drafts, presence status, and cross-node Pub/Sub fanout.
type RealtimeBroker struct {
	rdb *goredis.Client
	hub *WSHub
	log *slog.Logger

	mu         sync.RWMutex
	memStates  map[uuid.UUID]cachedMemState
	memDrafts  map[string]cachedMemDrafts // key: roomId:sessionId:qId
	memSeq     map[uuid.UUID]*memSeqEntry
	presence   map[string]*memberPresenceEntry // key: roomId:memberId
	lastReveal map[string]cachedMemReveal      // key: roomId:sessionId:qIndex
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
		memStates:  make(map[uuid.UUID]cachedMemState),
		memDrafts:  make(map[string]cachedMemDrafts),
		memSeq:     make(map[uuid.UUID]*memSeqEntry),
		presence:   make(map[string]*memberPresenceEntry),
		lastReveal: make(map[string]cachedMemReveal),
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

func boundedRedisContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), roomRedisTimeout)
}

func detachedRedisContext(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		return boundedRedisContext()
	}
	return context.WithTimeout(context.WithoutCancel(parent), roomRedisTimeout)
}

// StartPubSubLoop subscribes to room:*:pubsub on Redis so multi-instance backend nodes fan out events seamlessly.
func (b *RealtimeBroker) StartPubSubLoop(ctx context.Context) {
	if b.rdb == nil {
		return
	}
	sub := b.rdb.PSubscribe(ctx, "room:*:pubsub")
	ch := sub.Channel()
	go func() {
		defer func() {
			if err := sub.Close(); err != nil {
				b.log.Warn("room pubsub close error", "error", err)
			}
		}()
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

// StartEvictionLoop periodically sweeps expired in-memory room states, drafts, reveals, sequences, and stale presence entries until ctx cancels.
func (b *RealtimeBroker) StartEvictionLoop(ctx context.Context) {
	ticker := time.NewTicker(roomEvictionInterval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				b.EvictExpired(now.UTC())
			}
		}
	}()
}

// EvictExpired removes stale in-memory cache and disconnected presence entries whose TTL has elapsed at now.
func (b *RealtimeBroker) EvictExpired(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, entry := range b.memStates {
		if !now.Before(entry.expiresAt) {
			delete(b.memStates, id)
		}
	}
	for k, entry := range b.memDrafts {
		if !now.Before(entry.expiresAt) {
			delete(b.memDrafts, k)
		}
	}
	for k, entry := range b.lastReveal {
		if !now.Before(entry.expiresAt) {
			delete(b.lastReveal, k)
		}
	}
	for id, entry := range b.memSeq {
		if now.Sub(entry.lastUsed) >= roomStateTTL {
			delete(b.memSeq, id)
		}
	}
	for k, entry := range b.presence {
		if entry.ConnCount == 0 && !entry.Online && now.Sub(entry.LastSeenAt) >= roomStateTTL {
			delete(b.presence, k)
		}
	}
}

// NextSequence generates a monotonically increasing event sequence per room.
func (b *RealtimeBroker) NextSequence(ctx context.Context, roomID uuid.UUID) int64 {
	if b.rdb != nil {
		if seq, err := b.rdb.Incr(ctx, roomSeqCacheKey(roomID)).Result(); err == nil {
			if expErr := b.rdb.Expire(ctx, roomSeqCacheKey(roomID), roomStateTTL).Err(); expErr != nil {
				b.log.Warn("room seq expire failed", "roomId", roomID, "error", expErr)
			}
			return seq
		} else {
			b.log.Warn("room seq incr fallback to memory", "roomId", roomID, "error", err)
		}
	}
	now := time.Now().UTC()
	b.mu.Lock()
	entry, ok := b.memSeq[roomID]
	if !ok {
		entry = &memSeqEntry{}
		b.memSeq[roomID] = entry
	}
	entry.lastUsed = now
	b.mu.Unlock()
	return entry.counter.Add(1)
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
		if payload, err := json.Marshal(wire); err != nil {
			b.log.Warn("room pubsub marshal failed", "roomId", env.RoomID, "event", env.Event, "error", err)
		} else if err := b.rdb.Publish(ctx, roomPubSubChannel(env.RoomID), payload).Err(); err == nil {
			return
		} else {
			b.log.Warn("room pubsub publish failed, delivering locally", "roomId", env.RoomID, "event", env.Event, "error", err)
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
	expiresAt := time.Now().UTC().Add(roomStateTTL)
	b.mu.Lock()
	b.memStates[cloned.Room.ID] = cachedMemState{state: cloned, expiresAt: expiresAt}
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
		raw, err := json.Marshal(envelope)
		if err != nil {
			b.log.Warn("marshal cached room state failed", "roomId", state.Room.ID, "error", err)
			return
		}
		rctx, cancel := detachedRedisContext(ctx)
		defer cancel()
		if err := b.rdb.Set(rctx, roomStateCacheKey(state.Room.ID), raw, roomStateTTL).Err(); err != nil {
			b.log.Warn("redis set room state failed", "roomId", state.Room.ID, "error", err)
		}
	}
}

// GetState reads HotRoomState from Redis first, falling back to local memory cache.
func (b *RealtimeBroker) GetState(ctx context.Context, roomID uuid.UUID) (HotRoomState, bool) {
	if b.rdb != nil {
		raw, err := b.rdb.Get(ctx, roomStateCacheKey(roomID)).Bytes()
		if err == nil && len(raw) > 0 {
			var envelope cachedHotRoomState
			if uErr := json.Unmarshal(raw, &envelope); uErr == nil && envelope.State.Room.ID != uuid.Nil {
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
			} else if uErr != nil {
				b.log.Warn("unmarshal cached room state failed", "roomId", roomID, "error", uErr)
			}
		} else if err != nil && err != goredis.Nil {
			b.log.Warn("redis get room state failed", "roomId", roomID, "error", err)
		}
	}
	now := time.Now().UTC()
	b.mu.RLock()
	entry, ok := b.memStates[roomID]
	var st HotRoomState
	if ok && now.Before(entry.expiresAt) {
		st = cloneHotRoomState(entry.state)
	} else {
		ok = false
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
		rctx, cancel := detachedRedisContext(ctx)
		defer cancel()
		if err := b.rdb.Del(rctx, roomStateCacheKey(roomID)).Err(); err != nil {
			b.log.Warn("redis del room state failed", "roomId", roomID, "error", err)
		}
	}
}

// SetTeamDraft stores one teammate's selected answer draft for the current consensus_coop question.
func (b *RealtimeBroker) SetTeamDraft(ctx context.Context, roomID, sessionID, qID uuid.UUID, entry TeamDraftEntry) []TeamDraftEntry {
	key := roomDraftHashKey(roomID, sessionID, qID)
	expiresAt := time.Now().UTC().Add(roomDraftsTTL)
	b.mu.Lock()
	bucket, ok := b.memDrafts[key]
	if !ok {
		bucket = cachedMemDrafts{entries: make(map[uuid.UUID]TeamDraftEntry)}
	}
	bucket.entries[entry.MemberID] = entry
	bucket.expiresAt = expiresAt
	b.memDrafts[key] = bucket
	b.mu.Unlock()

	if b.rdb != nil {
		raw, err := json.Marshal(entry)
		if err != nil {
			b.log.Warn("marshal team draft failed", "roomId", roomID, "error", err)
		} else {
			if err := b.rdb.HSet(ctx, key, entry.MemberID.String(), raw).Err(); err != nil {
				b.log.Warn("redis hset team draft failed", "roomId", roomID, "error", err)
			}
			if err := b.rdb.Expire(ctx, key, roomDraftsTTL).Err(); err != nil {
				b.log.Warn("redis expire team draft failed", "roomId", roomID, "error", err)
			}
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
				if uErr := json.Unmarshal([]byte(raw), &e); uErr != nil {
					b.log.Warn("unmarshal team draft failed", "roomId", roomID, "error", uErr)
					continue
				}
				if teamID == uuid.Nil || e.TeamID == teamID {
					all = append(all, e)
				}
			}
			return all
		} else if err != nil && err != goredis.Nil {
			b.log.Warn("redis hgetall team drafts failed", "roomId", roomID, "error", err)
		}
	}
	now := time.Now().UTC()
	b.mu.RLock()
	if bucket, ok := b.memDrafts[key]; ok && now.Before(bucket.expiresAt) {
		for _, e := range bucket.entries {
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
		rctx, cancel := detachedRedisContext(ctx)
		defer cancel()
		if err := b.rdb.Del(rctx, key).Err(); err != nil {
			b.log.Warn("redis del team drafts failed", "roomId", roomID, "error", err)
		}
	}
}

// SaveReveal stores the most recent question reveal payload in memory and Redis for room:resync recovery.
func (b *RealtimeBroker) SaveReveal(roomID, sessionID uuid.UUID, qIndex int, reveal QuestionRevealPayload) {
	expiresAt := time.Now().UTC().Add(roomStateTTL)
	b.mu.Lock()
	b.lastReveal[revealKey(roomID, sessionID, qIndex)] = cachedMemReveal{reveal: reveal, expiresAt: expiresAt}
	b.mu.Unlock()
	if b.rdb != nil {
		raw, err := json.Marshal(reveal)
		if err != nil {
			b.log.Warn("marshal reveal payload failed", "roomId", roomID, "error", err)
			return
		}
		rctx, cancel := boundedRedisContext()
		defer cancel()
		if err := b.rdb.Set(rctx, roomRevealCacheKey(roomID, sessionID, qIndex), raw, roomStateTTL).Err(); err != nil {
			b.log.Warn("redis set reveal payload failed", "roomId", roomID, "error", err)
		}
	}
}

// GetReveal fetches cached reveal payload from Redis first, falling back to local memory.
func (b *RealtimeBroker) GetReveal(roomID, sessionID uuid.UUID, qIndex int) (QuestionRevealPayload, bool) {
	if b.rdb != nil {
		rctx, cancel := boundedRedisContext()
		raw, err := b.rdb.Get(rctx, roomRevealCacheKey(roomID, sessionID, qIndex)).Bytes()
		cancel()
		if err == nil && len(raw) > 0 {
			var rev QuestionRevealPayload
			if uErr := json.Unmarshal(raw, &rev); uErr == nil && rev.QuestionID != uuid.Nil {
				return rev, true
			} else if uErr != nil {
				b.log.Warn("unmarshal reveal payload failed", "roomId", roomID, "error", uErr)
			}
		} else if err != nil && err != goredis.Nil {
			b.log.Warn("redis get reveal payload failed", "roomId", roomID, "error", err)
		}
	}
	now := time.Now().UTC()
	b.mu.RLock()
	entry, ok := b.lastReveal[revealKey(roomID, sessionID, qIndex)]
	b.mu.RUnlock()
	if !ok || !now.Before(entry.expiresAt) {
		return QuestionRevealPayload{}, false
	}
	return entry.reveal, true
}

func (b *RealtimeBroker) persistPresenceEntry(roomID, memberID uuid.UUID, entry memberPresenceEntry) {
	if b.rdb == nil {
		return
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		b.log.Warn("marshal member presence failed", "roomId", roomID, "memberId", memberID, "error", err)
		return
	}
	key := roomPresenceHashKey(roomID)
	rctx, cancel := boundedRedisContext()
	defer cancel()
	if err := b.rdb.HSet(rctx, key, memberID.String(), raw).Err(); err != nil {
		b.log.Warn("redis hset member presence failed", "roomId", roomID, "memberId", memberID, "error", err)
	}
	if err := b.rdb.Expire(rctx, key, roomStateTTL).Err(); err != nil {
		b.log.Warn("redis expire member presence failed", "roomId", roomID, "error", err)
	}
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
		rctx, cancel := boundedRedisContext()
		rawMap, err := b.rdb.HGetAll(rctx, roomPresenceHashKey(roomID)).Result()
		cancel()
		if err == nil && len(rawMap) > 0 {
			redisPresence = make(map[string]memberPresenceEntry, len(rawMap))
			for field, raw := range rawMap {
				var e memberPresenceEntry
				if uErr := json.Unmarshal([]byte(raw), &e); uErr != nil {
					b.log.Warn("unmarshal member presence failed", "roomId", roomID, "error", uErr)
					continue
				}
				redisPresence[field] = e
			}
		} else if err != nil && err != goredis.Nil {
			b.log.Warn("redis hgetall member presence failed", "roomId", roomID, "error", err)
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
