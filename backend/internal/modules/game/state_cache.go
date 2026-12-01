package game

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

const (
	sessionCacheKeyPrefix = "game:session:"
	sessionCacheTTL       = 2 * time.Hour
)

// RedisHotStateCache caches active HotSessionState payloads in Redis with transparent degradation.
type RedisHotStateCache struct {
	rdb *goredis.Client
}

// NewRedisHotStateCache constructs a RedisHotStateCache backed by rdb (nil operates as a safe no-op store).
func NewRedisHotStateCache(rdb *goredis.Client) *RedisHotStateCache {
	return &RedisHotStateCache{rdb: rdb}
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
		if errors.Is(err, goredis.Nil) {
			return HotSessionState{}, false, nil
		}
		return HotSessionState{}, false, nil
	}
	if len(raw) == 0 {
		return HotSessionState{}, false, nil
	}
	state, err := unmarshalHotState(raw)
	if err != nil {
		return HotSessionState{}, false, nil
	}
	return state, true, nil
}

// Set persists state to Redis under a 2-hour sliding TTL, degrading silently if Redis is unavailable.
func (c *RedisHotStateCache) Set(ctx context.Context, state HotSessionState) error {
	if c == nil || c.rdb == nil {
		return nil
	}
	encoded, err := marshalHotState(state)
	if err != nil {
		return err
	}
	_ = c.rdb.Set(ctx, sessionCacheKey(state.ID), encoded, sessionCacheTTL).Err()
	return nil
}

// Delete removes sessionID from Redis cache.
func (c *RedisHotStateCache) Delete(ctx context.Context, sessionID uuid.UUID) error {
	if c == nil || c.rdb == nil {
		return nil
	}
	_ = c.rdb.Del(ctx, sessionCacheKey(sessionID)).Err()
	return nil
}
