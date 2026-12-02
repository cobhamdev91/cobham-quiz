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

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/room"
	platformredis "github.com/cobhamdev91/cobham-quiz/backend/internal/platform/redis"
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
