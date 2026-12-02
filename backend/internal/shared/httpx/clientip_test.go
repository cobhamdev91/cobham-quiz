package httpx_test

import (
	"crypto/tls"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

func TestParseTrustedProxies(t *testing.T) {
	prefixes, err := httpx.ParseTrustedProxies("127.0.0.1, 172.16.0.0/12, ::1/128")
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if len(prefixes) != 3 {
		t.Fatalf("expected 3 prefixes, got %d", len(prefixes))
	}
	if !prefixes[0].Contains(netip.MustParseAddr("127.0.0.1")) || !prefixes[0].IsSingleIP() {
		t.Fatalf("expected single IP /32 prefix for bare IPv4, got %v", prefixes[0])
	}
	if _, err := httpx.ParseTrustedProxies("not-an-ip"); err == nil {
		t.Fatalf("expected error on invalid proxy CIDR/IP")
	}
}

func TestIsPrivateLANIP(t *testing.T) {
	cases := []struct {
		addr string
		want bool
	}{
		{"127.0.0.1", true},
		{"192.168.1.25", true},
		{"10.20.0.5", true},
		{"172.18.0.4", true},
		{"169.254.10.2", true},
		{"::1", true},
		{"fc00::1", true},
		{"fe80::1", true},
		{"::ffff:192.168.1.15", true},
		{"8.8.8.8", false},
		{"203.0.113.10", false},
		{"::ffff:203.0.113.10", false},
		{"2001:4860:4860::8888", false},
	}
	for _, tc := range cases {
		addr := netip.MustParseAddr(tc.addr)
		if got := httpx.IsPrivateLANIP(addr); got != tc.want {
			t.Fatalf("IsPrivateLANIP(%s) = %v, want %v", tc.addr, got, tc.want)
		}
	}
}

func TestResolveClientIP_SpoofingAndMalformedXFF(t *testing.T) {
	trusted := httpx.DefaultTrustedProxyPrefixes()

	t.Run("untrusted remote ignores XFF and X-Real-IP completely", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/rooms", nil)
		req.RemoteAddr = "203.0.113.45:51234"
		req.Header.Set("X-Forwarded-For", "192.168.1.10, 127.0.0.1")
		req.Header.Set("X-Real-IP", "192.168.1.10")

		info := httpx.ResolveClientNetInfo(req, trusted)
		if info.ClientIP != "203.0.113.45" || info.IsPrivateLAN {
			t.Fatalf("expected untrusted remote 203.0.113.45 (WAN), got %+v", info)
		}
	})

	t.Run("trusted docker bridge strips right-to-left ignoring spoofed left LAN IP", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/rooms", nil)
		req.RemoteAddr = "172.18.0.2:44321"
		req.Header.Set("X-Real-IP", "127.0.0.1")
		req.Header.Set("X-Forwarded-For", "192.168.1.10, 203.0.113.9, 127.0.0.1")

		info := httpx.ResolveClientNetInfo(req, trusted)
		if info.ClientIP != "203.0.113.9" || info.IsPrivateLAN {
			t.Fatalf("expected real WAN IP 203.0.113.9 (IsPrivateLAN=false), got %+v", info)
		}
	})

	t.Run("malformed XFF token stops right-to-left walk safely", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/rooms", nil)
		req.RemoteAddr = "172.18.0.2:44321"
		req.Header.Set("X-Forwarded-For", "192.168.1.50, garbage-ip, 198.51.100.7")

		info := httpx.ResolveClientNetInfo(req, trusted)
		if info.ClientIP != "198.51.100.7" || info.IsPrivateLAN {
			t.Fatalf("expected 198.51.100.7 before malformed token, got %+v", info)
		}
	})

	t.Run("real LAN client through Docker Nginx keeps IsPrivateLAN=true", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/rooms", nil)
		req.RemoteAddr = "172.18.0.2:44321"
		req.Header.Set("X-Forwarded-For", "192.168.1.42")
		req.Header.Set("X-Real-IP", "192.168.1.42")

		info := httpx.ResolveClientNetInfo(req, trusted)
		if info.ClientIP != "192.168.1.42" || !info.IsPrivateLAN {
			t.Fatalf("expected private LAN 192.168.1.42, got %+v", info)
		}
	})

	t.Run("IPv4-mapped IPv6 LAN client recognized cleanly", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/rooms", nil)
		req.RemoteAddr = "[::ffff:192.168.1.88]:9000"

		info := httpx.ResolveClientNetInfo(req, trusted)
		if info.ClientIP != "192.168.1.88" || !info.IsPrivateLAN {
			t.Fatalf("expected unmapped 192.168.1.88 private LAN, got %+v", info)
		}
	})

	t.Run("folds multiple X-Forwarded-For header lines right-to-left", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/rooms", nil)
		req.RemoteAddr = "172.18.0.2:44321"
		req.Header.Add("X-Forwarded-For", "192.168.1.10")
		req.Header.Add("X-Forwarded-For", "203.0.113.9")

		info := httpx.ResolveClientNetInfo(req, trusted)
		if info.ClientIP != "203.0.113.9" || info.IsPrivateLAN {
			t.Fatalf("expected folded XFF rightmost untrusted 203.0.113.9 (IsPrivateLAN=false), got %+v", info)
		}
	})
}

func TestShouldUseSecureCookie_HybridAuto(t *testing.T) {
	trusted := httpx.DefaultTrustedProxyPrefixes()

	// Trusted proxy sending X-Forwarded-Proto: https -> Secure=true
	httpsReq := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	httpsReq.RemoteAddr = "172.18.0.2:1234"
	httpsReq.Header.Set("X-Forwarded-Proto", "https")
	httpsReq = httpsReq.WithContext(httpx.ContextWithNetInfo(httpsReq.Context(), httpx.ResolveClientNetInfo(httpsReq, trusted)))
	if !httpx.ShouldUseSecureCookie(httpsReq, "auto") {
		t.Fatalf("expected Secure cookie true for trusted X-Forwarded-Proto=https in auto mode")
	}

	// Plain HTTP LAN request through Docker proxy -> Secure=false
	httpLanReq := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	httpLanReq.RemoteAddr = "172.18.0.2:1234"
	httpLanReq.Header.Set("X-Forwarded-Proto", "http")
	httpLanReq = httpLanReq.WithContext(httpx.ContextWithNetInfo(httpLanReq.Context(), httpx.ResolveClientNetInfo(httpLanReq, trusted)))
	if httpx.ShouldUseSecureCookie(httpLanReq, "auto") {
		t.Fatalf("expected Secure cookie false for plain HTTP LAN request in auto mode")
	}

	// Untrusted remote spoofing X-Forwarded-Proto: https -> Secure=false (without TLS)
	spoofReq := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	spoofReq.RemoteAddr = "203.0.113.5:1234"
	spoofReq.Header.Set("X-Forwarded-Proto", "https")
	spoofReq = spoofReq.WithContext(httpx.ContextWithNetInfo(spoofReq.Context(), httpx.ResolveClientNetInfo(spoofReq, trusted)))
	if httpx.ShouldUseSecureCookie(spoofReq, "auto") {
		t.Fatalf("expected Secure cookie false when untrusted peer spoofs X-Forwarded-Proto")
	}

	// Direct TLS connection -> Secure=true regardless
	tlsReq := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	tlsReq.TLS = &tls.ConnectionState{}
	if !httpx.ShouldUseSecureCookie(tlsReq, "auto") {
		t.Fatalf("expected Secure cookie true when r.TLS != nil")
	}
}
