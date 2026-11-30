package system_test

import (
	"net"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/system"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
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
