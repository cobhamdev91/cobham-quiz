package room_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/game"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/question"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/room"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/system"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	platformredis "github.com/cobhamdev91/cobham-quiz/backend/internal/platform/redis"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/clock"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

func TestWSHubTeamIsolationAndRedisPubSubFanout(t *testing.T) {
	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("TEST_REDIS_URL not set")
	}
	rdb, err := platformredis.NewClient(redisURL)
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	hubA := room.NewWSHub(nil)
	hubB := room.NewWSHub(nil)
	brokerA := room.NewRealtimeBroker(rdb, hubA, nil)
	brokerB := room.NewRealtimeBroker(rdb, hubB, nil)
	brokerA.StartPubSubLoop(ctx)
	brokerB.StartPubSubLoop(ctx)

	roomID := uuid.New()
	teamRedID := uuid.New()
	teamBlueID := uuid.New()
	redMemberID := uuid.New()
	blueMemberID := uuid.New()

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	makeWSServer := func(hub *room.WSHub, memberID, teamID uuid.UUID) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			tid := teamID
			c := hub.Register(conn, roomID, memberID, &tid, room.MemberRolePlayer)
			c.RunPumps(ctx, nil, nil, nil)
		}))
	}

	srvRed := makeWSServer(hubA, redMemberID, teamRedID)
	defer srvRed.Close()
	srvBlue := makeWSServer(hubB, blueMemberID, teamBlueID)
	defer srvBlue.Close()

	dial := func(rawURL string) *websocket.Conn {
		wsURL := "ws" + strings.TrimPrefix(rawURL, "http")
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("dial %s: %v", wsURL, err)
		}
		return c
	}

	connRed := dial(srvRed.URL)
	defer func() { _ = connRed.Close() }()
	connBlue := dial(srvBlue.URL)
	defer func() { _ = connBlue.Close() }()

	// Allow PSubscribe setup before publishing cross-node message.
	time.Sleep(150 * time.Millisecond)

	brokerA.Publish(ctx, room.WSEnvelope{
		Event:        room.EventTeamSignal,
		RoomID:       roomID,
		ServerTime:   time.Now().UTC(),
		Payload:      map[string]any{"signal": "Chắc chắn"},
		TargetTeamID: &teamRedID,
	})

	_ = connRed.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msgBytes, err := connRed.ReadMessage()
	if err != nil {
		t.Fatalf("red client expected team:signal over pubsub: %v", err)
	}
	var got room.WSEnvelope
	if err := json.Unmarshal(msgBytes, &got); err != nil || got.Event != room.EventTeamSignal {
		t.Fatalf("unexpected envelope for Red: %s err=%v", string(msgBytes), err)
	}

	// Blue client across brokerB MUST NOT receive Red team's private draft/signal!
	_ = connBlue.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if _, msgBlue, err := connBlue.ReadMessage(); err == nil {
		t.Fatalf("SECURITY VIOLATION: Blue team received Red team signal: %s", string(msgBlue))
	}

	// Kicking Red member emits room:kicked and closes the remote WebSocket connection across Redis Pub/Sub!
	brokerB.Publish(ctx, room.WSEnvelope{
		Event:          room.EventRoomKicked,
		RoomID:         roomID,
		ServerTime:     time.Now().UTC(),
		Payload:        map[string]any{"memberId": redMemberID},
		TargetMemberID: &redMemberID,
	})
	_ = connRed.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, kickedFrame, err := connRed.ReadMessage()
	if err != nil || !strings.Contains(string(kickedFrame), room.EventRoomKicked) {
		t.Fatalf("expected room:kicked frame before socket closure, got err=%v frame=%s", err, string(kickedFrame))
	}
	if _, _, err := connRed.ReadMessage(); err == nil {
		t.Fatal("expected kicked client WebSocket connection to close immediately after room:kicked")
	}
}

func TestWSHubHasNonLANClientTracking(t *testing.T) {
	hub := room.NewWSHub(nil)
	roomID := uuid.New()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		isLAN := r.URL.Query().Get("lan") == "1"
		mid := uuid.New()
		c := hub.RegisterWithNet(conn, roomID, mid, nil, room.MemberRolePlayer, isLAN)
		defer hub.Unregister(c)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	wsBase := "ws" + strings.TrimPrefix(srv.URL, "http")
	lanConn, _, err := websocket.DefaultDialer.Dial(wsBase+"?lan=1", nil)
	if err != nil {
		t.Fatalf("dial LAN: %v", err)
	}
	if hub.HasNonLANClient(roomID) {
		t.Fatalf("expected HasNonLANClient=false when only LAN client connected")
	}

	wanConn, _, err := websocket.DefaultDialer.Dial(wsBase+"?lan=0", nil)
	if err != nil {
		t.Fatalf("dial WAN: %v", err)
	}
	connectDeadline := time.Now().Add(2 * time.Second)
	for !hub.HasNonLANClient(roomID) && time.Now().Before(connectDeadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !hub.HasNonLANClient(roomID) {
		t.Fatalf("expected HasNonLANClient=true while WAN socket connected")
	}
	_ = wanConn.Close()
	deadline := time.Now().Add(2 * time.Second)
	for hub.HasNonLANClient(roomID) && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if hub.HasNonLANClient(roomID) {
		t.Fatalf("expected HasNonLANClient=false after WAN socket disconnect")
	}
	_ = lanConn.Close()
}

func TestBrokerEnrichMembers_PrefersFresherRedisPresence(t *testing.T) {
	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("TEST_REDIS_URL not set")
	}
	rdb, err := platformredis.NewClient(redisURL)
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	brokerA := room.NewRealtimeBroker(rdb, room.NewWSHub(nil), nil)
	brokerB := room.NewRealtimeBroker(rdb, room.NewWSHub(nil), nil)
	roomID := uuid.New()
	memberID := uuid.New()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	// Instance A saw member on LAN earlier; Instance B later saw the same member reconnect from WAN.
	brokerA.SetMemberNetworkClass(roomID, memberID, true, t0)
	brokerB.SetMemberNetworkClass(roomID, memberID, false, t0.Add(5*time.Second))

	members := []room.RoomMemberRecord{{ID: memberID, Status: room.MemberStatusActive}}
	brokerA.EnrichMembers(roomID, members)
	if members[0].IsPrivateLAN() {
		t.Fatalf("expected Instance A EnrichMembers to adopt fresher WAN presence from Redis, got IsPrivateLAN=true")
	}
}

func TestKickMemberAndDowngrade_AsyncRedisPubSubDoesNotBlockDowngrade(t *testing.T) {
	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("TEST_REDIS_URL not set")
	}
	rdb, err := platformredis.NewClient(redisURL)
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	_, repo, sys, _, _, _, quizID, host := newTestRoomEnvWithHub(t)
	loader := &memQuizLoader{quizzes: map[uuid.UUID]game.QuizSource{
		quizID: {
			ID:         quizID,
			OwnerID:    &host.UserID,
			Title:      "Room WS Quiz",
			Visibility: "public",
			Status:     "published",
			Questions: []game.QuizQuestionSource{{
				ID:           uuid.New(),
				TopicTitle:   "H",
				Type:         contracts.QuestionTypeSingleChoice,
				Content:      json.RawMessage(`{"text":"Q","options":[{"id":"a","text":"A"},{"id":"b","text":"B"}]}`),
				AnswerSchema: json.RawMessage(`{"correctOptionId":"a"}`),
				Settings:     contracts.QuestionSettings{Difficulty: "easy", BasePoints: 100, TimeLimit: 20},
			}},
		},
	}}
	hub := room.NewWSHub(nil)
	// Deliberately do NOT start StartPubSubLoop so Publish is asynchronous / delayed across Redis.
	broker := room.NewRealtimeBroker(rdb, hub, nil)
	sys.net = system.NetworkInfo{
		NetworkMode:   config.NetworkModeHybrid,
		JoinBaseURL:   "https://quiz.cobham.dev",
		WANEnabled:    true,
		LANBaseURL:    "http://192.168.1.50",
		PublicBaseURL: "https://quiz.cobham.dev",
	}
	sys.policy = contracts.DefaultAccessPolicy()
	clk := clock.NewFixed(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))

	// Reuse service wired to Redis broker & hub.
	svc := room.NewService(repo, loader, question.NewDefaultRegistry(), sys, broker, hub, clk)
	lanCtx := httpx.ContextWithNetInfo(context.Background(), httpx.RequestNetInfo{ClientIP: "192.168.1.50", IsPrivateLAN: true})
	wanCtx := httpx.ContextWithNetInfo(context.Background(), httpx.RequestNetInfo{ClientIP: "203.0.113.9", IsPrivateLAN: false})

	created, err := svc.CreateRoom(lanCtx, host, room.CreateRoomInput{
		QuizID:      quizID,
		Mode:        room.ModeSpeedRace,
		NetworkMode: room.NetworkModePublic,
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	roomID := created.Room.Room.ID

	wanGuest, err := svc.JoinRoom(wanCtx, nil, room.JoinRoomInput{Code: created.Room.Room.Code, Nickname: "WanWS"})
	if err != nil {
		t.Fatalf("JoinRoom WAN: %v", err)
	}

	// Attach a real WAN WebSocket registered for wanGuest.Member.ID on hub.
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		c := hub.RegisterWithNet(conn, roomID, wanGuest.Member.ID, nil, room.MemberRolePlayer, false)
		c.RunPumps(r.Context(), nil, nil, nil)
	}))
	defer srv.Close()
	wsConn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial WAN ws: %v", err)
	}
	defer func() { _ = wsConn.Close() }()

	deadline := time.Now().Add(2 * time.Second)
	for hub.ConnectionCount(roomID) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	// Kick WAN member -> Postgres status is kicked, while PubSub loop isn't delivering CloseMember synchronously.
	if _, err := svc.KickMember(lanCtx, host, roomID, wanGuest.Member.ID); err != nil {
		t.Fatalf("KickMember: %v", err)
	}

	// Immediate downgrade public -> lan MUST succeed because no active WAN member remains, and stale kicked socket should close!
	lanMode := room.NetworkModeLAN
	if _, err := svc.UpdateRoom(lanCtx, host, roomID, room.UpdateRoomInput{NetworkMode: &lanMode}); err != nil {
		t.Fatalf("expected immediate public->lan downgrade after kicking WAN member, got %v", err)
	}
	if hub.ConnectionCount(roomID) != 0 {
		t.Fatalf("expected kicked non-LAN socket to be closed on downgrade, remaining=%d", hub.ConnectionCount(roomID))
	}
}
