package game

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"

	platformredis "github.com/cobhamdev91/cobham-quiz/backend/internal/platform/redis"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

func TestRedisHotStateCacheNilClientNoOp(t *testing.T) {
	ctx := context.Background()
	cache := NewRedisHotStateCache(nil)
	sid := uuid.New()

	if err := cache.Set(ctx, HotSessionState{ID: sid}); err != nil {
		t.Fatalf("nil client Set error = %v, want nil", err)
	}
	if _, ok, err := cache.Get(ctx, sid); err != nil || ok {
		t.Fatalf("nil client Get = (%v, %v), want (false, nil)", ok, err)
	}
	if err := cache.Delete(ctx, sid); err != nil {
		t.Fatalf("nil client Delete error = %v, want nil", err)
	}
}

func TestRedisHotStateCacheRoundTrip(t *testing.T) {
	sid := uuid.New()
	qid := uuid.New()
	uid := uuid.New()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	expected := HotSessionState{
		ID:                   sid,
		QuizID:               &qid,
		QuizTitle:            "TTTDQT Chapter 1",
		HostUserID:           &uid,
		Mode:                 ModeClassic,
		Rules:                classicModeHandler{}.Descriptor().DefaultRules,
		Status:               SessionStatusInProgress,
		Version:              2,
		CurrentQuestionIndex: 1,
		TotalQuestions:       2,
		ShuffleSeed:          42,
		StartedAt:            &now,
		CreatedAt:            now,
		Player: SessionPlayerRecord{
			ID:             uuid.New(),
			SessionID:      sid,
			UserID:         &uid,
			DisplayName:    "tester",
			RemainingLives: 2,
			Status:         "active",
			Score:          150,
			Streak:         1,
			JoinedAt:       now,
		},
		FreeSheetDrafts: map[string]json.RawMessage{
			qid.String(): []byte(`{"selectedOptionId":"a"}`),
		},
		Questions: []SessionQuestionSnapshot{
			{
				ID:            uuid.New(),
				SessionID:     sid,
				TopicTitle:    "Topic 1",
				OrderIndex:    0,
				Type:          contracts.QuestionTypeTrueFalse,
				PublicContent: []byte(`{"text":"Sky is blue"}`),
				AnswerSchema:  []byte(`{"correctValue":true}`),
				Settings:      contracts.QuestionSettings{BasePoints: 100, TimeLimit: 20},
			},
		},
		Answers: []PlayerAnswerRecord{},
	}

	if redisURL := os.Getenv("TEST_REDIS_URL"); redisURL != "" {
		client, err := platformredis.NewClient(redisURL)
		if err != nil {
			t.Fatalf("connect TEST_REDIS_URL: %v", err)
		}
		defer client.Close()

		ctx := context.Background()
		cache := NewRedisHotStateCache(client)
		defer func() { _ = cache.Delete(ctx, sid) }()

		if err := cache.Set(ctx, expected); err != nil {
			t.Fatalf("redis Set: %v", err)
		}
		ttl, err := client.TTL(ctx, sessionCacheKey(sid)).Result()
		if err != nil || ttl <= 0 {
			t.Fatalf("expected positive TTL for %s, got %v (err=%v)", sessionCacheKey(sid), ttl, err)
		}

		got, ok, err := cache.Get(ctx, sid)
		if err != nil || !ok {
			t.Fatalf("redis Get = (%v, %v), want true/nil", ok, err)
		}
		if got.ID != expected.ID || got.QuizTitle != expected.QuizTitle || got.Player.Score != 150 || got.Player.RemainingLives != 2 || len(got.FreeSheetDrafts) != 1 || len(got.Questions) != 1 {
			t.Fatalf("round-trip mismatch: %+v", got)
		}
		return
	}

	// Deterministic local codec & key round-trip verification when TEST_REDIS_URL is absent
	if key := sessionCacheKey(sid); key != "game:session:"+sid.String() {
		t.Fatalf("unexpected cache key %q", key)
	}
	raw, err := marshalHotState(expected)
	if err != nil {
		t.Fatalf("marshalHotState: %v", err)
	}
	got, err := unmarshalHotState(raw)
	if err != nil {
		t.Fatalf("unmarshalHotState: %v", err)
	}
	if got.ID != expected.ID || got.Version != 2 || got.Player.RemainingLives != 2 || len(got.FreeSheetDrafts) != 1 || string(got.Questions[0].PublicContent) != `{"text":"Sky is blue"}` {
		t.Fatalf("codec round-trip mismatch: %+v", got)
	}
	var _ *goredis.Client
}

