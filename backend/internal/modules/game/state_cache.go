package game

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

const (
	sessionCacheKeyPrefix = "game:session:"
	flagsCacheKeyPrefix   = "game:flags:"
	sessionCacheTTL       = 2 * time.Hour
)

// RedisHotStateCache caches active HotSessionState payloads in Redis with transparent degradation.
type RedisHotStateCache struct {
	rdb *goredis.Client
	ttl time.Duration
	log *slog.Logger
}

// NewRedisHotStateCache constructs a RedisHotStateCache backed by rdb using default TTL and slog.Default().
func NewRedisHotStateCache(rdb *goredis.Client) *RedisHotStateCache {
	return NewRedisHotStateCacheWithOptions(rdb, sessionCacheTTL, nil)
}

// NewRedisHotStateCacheWithOptions constructs a RedisHotStateCache with configurable TTL and logger.
func NewRedisHotStateCacheWithOptions(rdb *goredis.Client, ttl time.Duration, log *slog.Logger) *RedisHotStateCache {
	if ttl <= 0 {
		ttl = sessionCacheTTL
	}
	if log == nil {
		log = slog.Default()
	}
	return &RedisHotStateCache{rdb: rdb, ttl: ttl, log: log}
}

func sessionCacheKey(sessionID uuid.UUID) string {
	return sessionCacheKeyPrefix + sessionID.String()
}

func marshalHotState(state HotSessionState) ([]byte, error) {
	return json.Marshal(state)
}

func unmarshalHotState(raw []byte) (HotSessionState, error) {
	var state HotSessionState
	err := json.Unmarshal(raw, &state)
	return state, err
}

// Get loads a cached HotSessionState from Redis, treating misses or transient Redis failures safely as misses.
func (c *RedisHotStateCache) Get(ctx context.Context, sessionID uuid.UUID) (HotSessionState, bool, error) {
	if c == nil || c.rdb == nil {
		return HotSessionState{}, false, nil
	}
	raw, err := c.rdb.Get(ctx, sessionCacheKey(sessionID)).Bytes()
	if err != nil {
		if !errors.Is(err, goredis.Nil) {
			c.log.Warn("game redis cache get failed", "session_id", sessionID.String(), "error", err)
		}
		return HotSessionState{}, false, nil
	}
	if len(raw) == 0 {
		return HotSessionState{}, false, nil
	}
	state, err := unmarshalHotState(raw)
	if err != nil {
		c.log.Warn("game redis cache unmarshal failed", "session_id", sessionID.String(), "error", err)
		return HotSessionState{}, false, nil
	}
	return state, true, nil
}

// Set persists state to Redis under the configured sliding TTL, degrading cleanly with logging if Redis fails.
func (c *RedisHotStateCache) Set(ctx context.Context, state HotSessionState) error {
	if c == nil || c.rdb == nil {
		return nil
	}
	encoded, err := marshalHotState(state)
	if err != nil {
		return err
	}
	if err := c.rdb.Set(ctx, sessionCacheKey(state.ID), encoded, c.ttl).Err(); err != nil {
		c.log.Warn("game redis cache set failed", "session_id", state.ID.String(), "error", err)
	}
	return nil
}

// Delete removes sessionID from Redis cache.
func (c *RedisHotStateCache) Delete(ctx context.Context, sessionID uuid.UUID) error {
	if c == nil || c.rdb == nil {
		return nil
	}
	if err := c.rdb.Del(ctx, sessionCacheKey(sessionID)).Err(); err != nil {
		c.log.Warn("game redis cache delete failed", "session_id", sessionID.String(), "error", err)
	}
	return nil
}

func flagsCacheKey(userID uuid.UUID) string {
	return flagsCacheKeyPrefix + userID.String()
}

// GetUserFlags loads cached flagged question IDs for userID from Redis.
func (c *RedisHotStateCache) GetUserFlags(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]bool, bool, error) {
	if c == nil || c.rdb == nil {
		return nil, false, nil
	}
	raw, err := c.rdb.Get(ctx, flagsCacheKey(userID)).Bytes()
	if err != nil {
		if !errors.Is(err, goredis.Nil) {
			c.log.Warn("game redis user flags get failed", "user_id", userID.String(), "error", err)
		}
		return nil, false, nil
	}
	if len(raw) == 0 {
		return nil, false, nil
	}
	var strMap map[string]bool
	if err := json.Unmarshal(raw, &strMap); err != nil {
		c.log.Warn("game redis user flags unmarshal failed", "user_id", userID.String(), "error", err)
		return nil, false, nil
	}
	out := make(map[uuid.UUID]bool, len(strMap))
	for k, v := range strMap {
		if id, parseErr := uuid.Parse(k); parseErr == nil && v {
			out[id] = true
		}
	}
	return out, true, nil
}

// SetUserFlags caches the complete flagged question map for userID in Redis.
func (c *RedisHotStateCache) SetUserFlags(ctx context.Context, userID uuid.UUID, flags map[uuid.UUID]bool) error {
	if c == nil || c.rdb == nil {
		return nil
	}
	strMap := make(map[string]bool, len(flags))
	for k, v := range flags {
		if v {
			strMap[k.String()] = true
		}
	}
	encoded, err := json.Marshal(strMap)
	if err != nil {
		return err
	}
	if err := c.rdb.Set(ctx, flagsCacheKey(userID), encoded, c.ttl).Err(); err != nil {
		c.log.Warn("game redis user flags set failed", "user_id", userID.String(), "error", err)
	}
	return nil
}

// SetUserFlag mutates a single question flag entry in Redis if a cached map exists.
func (c *RedisHotStateCache) SetUserFlag(ctx context.Context, userID, questionID uuid.UUID, flagged bool) error {
	if c == nil || c.rdb == nil {
		return nil
	}
	flags, ok, err := c.GetUserFlags(ctx, userID)
	if err != nil || !ok {
		return nil
	}
	if flagged {
		flags[questionID] = true
	} else {
		delete(flags, questionID)
	}
	return c.SetUserFlags(ctx, userID, flags)
}
