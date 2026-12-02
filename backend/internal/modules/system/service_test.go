package system_test

import (
	"encoding/json"
	"net"
	"net/http/httptest"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/system"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

func TestNetworkInfo_PublicMode(t *testing.T) {
	cfg := config.Config{
		NetworkMode:   config.NetworkModePublic,
		PublicBaseURL: "https://quiz.cobham.dev",
	}
	svc := system.NewService(cfg, nil, nil, nil, nil)

	info := svc.NetworkInfo()
	if info.JoinBaseURL != "https://quiz.cobham.dev" {
		t.Fatalf("expected joinBaseUrl %q, got %q", "https://quiz.cobham.dev", info.JoinBaseURL)
	}
	if info.NeedsHostIPConfirmation {
		t.Fatalf("expected needsHostIpConfirmation=false in public mode")
	}
}

func TestNetworkInfo_LANModeExplicitIP(t *testing.T) {
	cfg := config.Config{
		NetworkMode: config.NetworkModeLAN,
		LANHostIP:   "192.168.1.42",
		ProxyPort:   8080,
	}
	svc := system.NewService(cfg, nil, nil, nil, nil)

	info := svc.NetworkInfo()
	if info.JoinBaseURL != "http://192.168.1.42:8080" {
		t.Fatalf("expected joinBaseUrl %q, got %q", "http://192.168.1.42:8080", info.JoinBaseURL)
	}
	if info.NeedsHostIPConfirmation {
		t.Fatalf("expected needsHostIpConfirmation=false when LAN_HOST_IP is set")
	}
}

func TestNetworkInfo_LANBridgeFallbackWarning(t *testing.T) {
	cfg := config.Config{
		NetworkMode: config.NetworkModeLAN,
		LANHostIP:   "",
		ProxyPort:   80,
	}
	fakeAddrs := func() ([]net.IP, error) {
		return []net.IP{
			net.ParseIP("127.0.0.1"),
			net.ParseIP("172.17.0.2"),
			net.ParseIP("172.18.0.5"),
			net.ParseIP("172.24.0.3"),
		}, nil
	}
	svc := system.NewService(cfg, nil, nil, nil, fakeAddrs)

	info := svc.NetworkInfo()
	if !info.NeedsHostIPConfirmation {
		t.Fatalf("expected needsHostIpConfirmation=true when only loopback/docker bridge exist")
	}
	if info.JoinBaseURL != "" {
		t.Fatalf("expected empty joinBaseUrl on bridge fallback, got %q", info.JoinBaseURL)
	}
}

func TestNetworkInfo_HybridDualURLsAndClientClass(t *testing.T) {
	cfg := config.Config{
		NetworkMode:   config.NetworkModeHybrid,
		LANHostIP:     "192.168.1.42",
		ProxyPort:     80,
		PublicBaseURL: "https://quiz.cobham.dev",
	}
	svc := system.NewService(cfg, nil, nil, nil, nil)

	info := svc.NetworkInfo()
	if info.NetworkMode != config.NetworkModeHybrid {
		t.Fatalf("expected networkMode hybrid, got %q", info.NetworkMode)
	}
	if !info.WANEnabled {
		t.Fatalf("expected wanEnabled=true in hybrid mode with PublicBaseURL")
	}
	if info.LANBaseURL != "http://192.168.1.42" || info.PublicBaseURL != "https://quiz.cobham.dev" {
		t.Fatalf("unexpected base URLs: %+v", info)
	}
	if info.JoinBaseURL != "https://quiz.cobham.dev" {
		t.Fatalf("expected JoinBaseURL to prefer PublicBaseURL, got %q", info.JoinBaseURL)
	}
	if info.NeedsHostIPConfirmation {
		t.Fatalf("expected needsHostIpConfirmation=false when LANHostIP is known")
	}

	h := system.NewHandler(svc)
	req := httptest.NewRequest("GET", "/api/v1/system/network-info", nil)
	req = req.WithContext(httpx.ContextWithNetInfo(req.Context(), httpx.RequestNetInfo{
		ClientIP:     "203.0.113.10",
		IsPrivateLAN: false,
	}))
	rec := httptest.NewRecorder()
	h.NetworkInfo(rec, req)
	var wire system.NetworkInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if wire.ClientIsPrivateLAN {
		t.Fatalf("expected clientIsPrivateLan=false for WAN request, got %+v", wire)
	}
}

func TestNetworkInfo_LANIgnoresPublicBaseURL(t *testing.T) {
	cfg := config.Config{
		NetworkMode:   config.NetworkModeLAN,
		LANHostIP:     "192.168.1.42",
		ProxyPort:     80,
		PublicBaseURL: "https://ignored.example.com",
	}
	svc := system.NewService(cfg, nil, nil, nil, nil)

	info := svc.NetworkInfo()
	if info.WANEnabled {
		t.Fatalf("expected wanEnabled=false in strict lan mode")
	}
	if info.PublicBaseURL != "" {
		t.Fatalf("expected empty PublicBaseURL in strict lan mode, got %q", info.PublicBaseURL)
	}
	if info.JoinBaseURL != "http://192.168.1.42" {
		t.Fatalf("expected http://192.168.1.42, got %q", info.JoinBaseURL)
	}
}
