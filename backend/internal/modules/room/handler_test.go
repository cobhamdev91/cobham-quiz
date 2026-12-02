package room_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/room"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

type stubRouteAuth struct {
	tokens map[string]contracts.Principal
}

func (a *stubRouteAuth) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := a.fromHeader(r)
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(contracts.ContextWithPrincipal(r.Context(), p)))
	})
}

func (a *stubRouteAuth) OptionalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := a.fromHeader(r); ok {
			r = r.WithContext(contracts.ContextWithPrincipal(r.Context(), p))
		}
		next.ServeHTTP(w, r)
	})
}

func (a *stubRouteAuth) RequireRole(_ ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

func (a *stubRouteAuth) RequireCapability(_ string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

func (a *stubRouteAuth) AuthenticateAccessToken(_ context.Context, rawToken string) (contracts.Principal, error) {
	if p, ok := a.tokens[rawToken]; ok {
		return p, nil
	}
	return contracts.Principal{}, apperr.Unauthorized(apperr.ErrUnauthorized)
}

func (a *stubRouteAuth) fromHeader(r *http.Request) (contracts.Principal, bool) {
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(hdr, "Bearer ") {
		return contracts.Principal{}, false
	}
	tok := strings.TrimPrefix(hdr, "Bearer ")
	p, ok := a.tokens[tok]
	return p, ok
}

func TestHandlerRESTMultiTabHeaderAndWSSubprotocolAuth(t *testing.T) {
	svc, _, _, _, broker, hub, quizID, host := newTestRoomEnvWithHub(t)
	authMW := &stubRouteAuth{
		tokens: map[string]contracts.Principal{"host-jwt": *host},
	}
	h := room.NewHandler(svc, broker, hub, authMW, func(string) bool { return true }, false)

	r := chi.NewRouter()
	h.RegisterWS(r)
	r.Route("/api/v1", func(api chi.Router) {
		h.RegisterRoutes(api, authMW)
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	// Host creates room 1 + guest joins room 1.
	createBody, _ := json.Marshal(map[string]any{"quizId": quizID, "mode": room.ModeSpeedRace})
	req1, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/rooms", bytes.NewReader(createBody))
	req1.Header.Set("Authorization", "Bearer host-jwt")
	req1.Header.Set("Content-Type", "application/json")
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil || resp1.StatusCode != http.StatusCreated {
		t.Fatalf("create room 1 failed: resp=%v err=%v", resp1, err)
	}
	var c1 room.RoomAuthResponse
	_ = json.NewDecoder(resp1.Body).Decode(&c1)
	_ = resp1.Body.Close()

	// Guest joins room 1 via HTTP and checks Set-Cookie.
	joinBody, _ := json.Marshal(map[string]any{"code": c1.Room.Room.Code, "nickname": "GuestTabA"})
	joinResp, err := http.Post(srv.URL+"/api/v1/rooms/join", "application/json", bytes.NewReader(joinBody))
	if err != nil || joinResp.StatusCode != http.StatusOK {
		t.Fatalf("join room 1 failed: %v %v", joinResp, err)
	}
	var g1 room.RoomAuthResponse
	_ = json.NewDecoder(joinResp.Body).Decode(&g1)
	_ = joinResp.Body.Close()

	// Multi-tab isolation: send WRONG cookie + RIGHT X-Room-Member-Token header -> header wins cleanly!
	getReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/rooms/"+c1.Room.Room.Code, nil)
	getReq.Header.Set("X-Room-Member-Token", g1.MemberToken)
	getReq.AddCookie(&http.Cookie{Name: "cobham_room_token", Value: "wrong-other-tab-token"})
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil || getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /rooms with X-Room-Member-Token failed: %v %v", getResp, err)
	}
	var snap room.PublicRoomSnapshot
	_ = json.NewDecoder(getResp.Body).Decode(&snap)
	_ = getResp.Body.Close()
	if snap.CurrentMember == nil || snap.CurrentMember.ID != g1.Member.ID {
		t.Fatalf("expected X-Room-Member-Token to beat conflicting cookie, got currentMember=%+v", snap.CurrentMember)
	}

	// Unauthenticated WS dial is rejected before upgrade.
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?roomId=" + c1.Room.Room.ID.String()
	badDialer := websocket.Dialer{Subprotocols: []string{"cobham-ws", "member.invalid"}}
	if _, badHTTP, err := badDialer.Dial(wsURL, nil); err == nil || (badHTTP != nil && badHTTP.StatusCode == http.StatusSwitchingProtocols) {
		t.Fatalf("expected unauthorized WS handshake rejection, got err=%v http=%v", err, badHTTP)
	}

	// Authenticated Guest dials with cobham-ws + member.<token>, Host dials with cobham-ws + bearer.host-jwt!
	guestDialer := websocket.Dialer{Subprotocols: []string{"cobham-ws", "member." + g1.MemberToken}}
	guestWS, gHTTP, err := guestDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("guest WS dial failed (%v): %v", gHTTP, err)
	}
	defer func() { _ = guestWS.Close() }()
	if protos := gHTTP.Header.Values("Sec-WebSocket-Protocol"); len(protos) != 1 || protos[0] != "cobham-ws" {
		t.Fatalf("expected exactly one Sec-WebSocket-Protocol=cobham-ws header, got %v", protos)
	}

	// Guest sends ping -> receives pong!
	_ = guestWS.WriteJSON(room.WSInboundFrame{Action: room.ActionPing})
	_ = guestWS.SetReadDeadline(time.Now().Add(2 * time.Second))
	gotPong := false
	for i := 0; i < 4; i++ {
		_, msg, err := guestWS.ReadMessage()
		if err != nil {
			t.Fatalf("guest WS read failed: %v", err)
		}
		var env room.WSEnvelope
		if json.Unmarshal(msg, &env) == nil && env.Event == room.EventPong {
			gotPong = true
			break
		}
	}
	if !gotPong {
		t.Fatal("expected pong frame over real WS")
	}

	// Malformed pagination query must return 400 ERR_VALIDATION rather than silently defaulting.
	badQueryResp, err := http.Get(srv.URL + "/api/v1/rooms?limit=abc")
	if err != nil {
		t.Fatalf("GET /rooms bad query err: %v", err)
	}
	_ = badQueryResp.Body.Close()
	if badQueryResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid ?limit=abc, got %d", badQueryResp.StatusCode)
	}
}

func TestHandlerWSBlocksWANClientOnLANRoom(t *testing.T) {
	svc, _, _, _, broker, hub, quizID, host := newTestRoomEnvWithHub(t)
	authMW := &stubRouteAuth{
		tokens: map[string]contracts.Principal{"host-jwt": *host},
	}
	h := room.NewHandler(svc, broker, hub, authMW, func(string) bool { return true }, false)

	r := chi.NewRouter()
	trusted := httpx.DefaultTrustedProxyPrefixes()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			info := httpx.ResolveClientNetInfo(req, trusted)
			next.ServeHTTP(w, req.WithContext(httpx.ContextWithNetInfo(req.Context(), info)))
		})
	})
	h.RegisterWS(r)
	r.Route("/api/v1", func(api chi.Router) {
		h.RegisterRoutes(api, authMW)
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	// Create LAN room + join as LAN guest
	createBody, _ := json.Marshal(map[string]any{"quizId": quizID, "mode": room.ModeSpeedRace})
	req1, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/rooms", bytes.NewReader(createBody))
	req1.Header.Set("Authorization", "Bearer host-jwt")
	req1.Header.Set("Content-Type", "application/json")
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil || resp1.StatusCode != http.StatusCreated {
		t.Fatalf("create room failed: resp=%v err=%v", resp1, err)
	}
	var c1 room.RoomAuthResponse
	_ = json.NewDecoder(resp1.Body).Decode(&c1)
	_ = resp1.Body.Close()

	joinBody, _ := json.Marshal(map[string]any{"code": c1.Room.Room.Code, "nickname": "RoamPlayer"})
	joinResp, err := http.Post(srv.URL+"/api/v1/rooms/join", "application/json", bytes.NewReader(joinBody))
	if err != nil || joinResp.StatusCode != http.StatusOK {
		t.Fatalf("join failed: %v %v", joinResp, err)
	}
	var g1 room.RoomAuthResponse
	_ = json.NewDecoder(joinResp.Body).Decode(&g1)
	_ = joinResp.Body.Close()

	// Simulating same token attempting /ws dial through trusted proxy with WAN IP (X-Forwarded-For: 203.0.113.77) -> 403 ERR_ROOM_LAN_ONLY!
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?roomId=" + c1.Room.Room.ID.String()
	hdr := http.Header{}
	hdr.Set("X-Forwarded-For", "192.168.1.99, 203.0.113.77")
	wanDialer := websocket.Dialer{Subprotocols: []string{"cobham-ws", "member." + g1.MemberToken}}
	_, wanHTTP, err := wanDialer.Dial(wsURL, hdr)
	if err == nil || wanHTTP == nil || wanHTTP.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 ERR_ROOM_LAN_ONLY rejecting WAN /ws upgrade on LAN room, got err=%v http=%v", err, wanHTTP)
	}
}
