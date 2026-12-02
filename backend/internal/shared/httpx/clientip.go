package httpx

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

type netInfoContextKey struct{}

// Cookie security modes supported by runtime configuration and handlers.
const (
	// CookieSecureAuto infers the Secure attribute dynamically from request scheme or forwarded headers.
	CookieSecureAuto = "auto"
	// CookieSecureTrue always sets Secure=true on authentication cookies.
	CookieSecureTrue = "true"
	// CookieSecureFalse disables the Secure cookie flag (for plain HTTP LAN deployments).
	CookieSecureFalse = "false"
)

// RequestNetInfo describes the verified client IP, private-LAN classification, and HTTPS status for one HTTP/WS request.
type RequestNetInfo struct {
	ClientIP     string
	IsPrivateLAN bool
	IsHTTPS      bool
}

// DefaultTrustedProxyPrefixes returns loopback and Docker bridge CIDR ranges trusted when TRUSTED_PROXIES is unset.
func DefaultTrustedProxyPrefixes() []netip.Prefix {
	return []netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("::1/128"),
		netip.MustParsePrefix("172.16.0.0/12"),
	}
}

// ParseTrustedProxies parses a comma-separated list of IP addresses or CIDR prefixes.
func ParseTrustedProxies(raw string) ([]netip.Prefix, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	parts := strings.Split(trimmed, ",")
	out := make([]netip.Prefix, 0, len(parts))
	for _, p := range parts {
		token := strings.TrimSpace(p)
		if token == "" {
			continue
		}
		if strings.Contains(token, "/") {
			pfx, err := netip.ParsePrefix(token)
			if err != nil {
				return nil, fmt.Errorf("invalid trusted proxy CIDR %q: %w", token, err)
			}
			out = append(out, netip.PrefixFrom(pfx.Addr().Unmap(), pfx.Bits()))
			continue
		}
		addr, err := netip.ParseAddr(token)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy IP %q: %w", token, err)
		}
		addr = addr.Unmap()
		bits := 128
		if addr.Is4() {
			bits = 32
		}
		out = append(out, netip.PrefixFrom(addr, bits))
	}
	return out, nil
}

// IsPrivateLANIP returns true when addr belongs to loopback, RFC1918/RFC4193 private ranges, or link-local unicast.
func IsPrivateLANIP(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	u := addr.Unmap()
	return u.IsLoopback() || u.IsPrivate() || u.IsLinkLocalUnicast()
}

// ParseIPAddress parses raw IP strings (including host:port forms and IPv4-mapped IPv6) into a canonical netip.Addr.
func ParseIPAddress(raw string) (netip.Addr, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return netip.Addr{}, false
	}
	if addr, err := netip.ParseAddr(s); err == nil {
		return addr.Unmap(), true
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		if addr, err := netip.ParseAddr(strings.TrimSpace(host)); err == nil {
			return addr.Unmap(), true
		}
	}
	return netip.Addr{}, false
}

// ResolveClientNetInfo resolves the unspoofable client IP, LAN status, and HTTPS scheme behind trusted reverse proxies.
func ResolveClientNetInfo(r *http.Request, trusted []netip.Prefix) RequestNetInfo {
	if r == nil {
		return RequestNetInfo{}
	}
	remoteAddr, ok := ParseIPAddress(r.RemoteAddr)
	if !ok {
		return RequestNetInfo{
			ClientIP:     strings.TrimSpace(r.RemoteAddr),
			IsPrivateLAN: false,
			IsHTTPS:      r.TLS != nil,
		}
	}

	remoteTrusted := containsAddr(trusted, remoteAddr)
	isHTTPS := r.TLS != nil || (remoteTrusted && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https"))

	clientAddr := remoteAddr
	if remoteTrusted {
		if resolved, found := resolveFromForwardedHeaders(r, trusted, remoteAddr); found {
			clientAddr = resolved
		}
	}

	return RequestNetInfo{
		ClientIP:     clientAddr.String(),
		IsPrivateLAN: IsPrivateLANIP(clientAddr),
		IsHTTPS:      isHTTPS,
	}
}

func resolveFromForwardedHeaders(r *http.Request, trusted []netip.Prefix, remoteAddr netip.Addr) (netip.Addr, bool) {
	if xff := strings.TrimSpace(strings.Join(r.Header.Values("X-Forwarded-For"), ",")); xff != "" {
		parts := strings.Split(xff, ",")
		lastTrusted := remoteAddr
		sawTrusted := false
		for i := len(parts) - 1; i >= 0; i-- {
			addr, ok := ParseIPAddress(parts[i])
			if !ok {
				if sawTrusted {
					return lastTrusted, true
				}
				return netip.Addr{}, false
			}
			if containsAddr(trusted, addr) {
				lastTrusted = addr
				sawTrusted = true
				continue
			}
			return addr, true
		}
		if sawTrusted {
			return lastTrusted, true
		}
	}

	if xReal := strings.TrimSpace(r.Header.Get("X-Real-IP")); xReal != "" {
		if addr, ok := ParseIPAddress(xReal); ok {
			return addr, true
		}
	}
	return netip.Addr{}, false
}

func containsAddr(prefixes []netip.Prefix, addr netip.Addr) bool {
	u := addr.Unmap()
	for _, p := range prefixes {
		if p.Contains(u) {
			return true
		}
	}
	return false
}

// ContextWithNetInfo attaches verified client network metadata onto ctx.
func ContextWithNetInfo(ctx context.Context, info RequestNetInfo) context.Context {
	return context.WithValue(ctx, netInfoContextKey{}, info)
}

// NetInfoFromContext extracts verified client network metadata from ctx when attached by router middleware.
func NetInfoFromContext(ctx context.Context) (RequestNetInfo, bool) {
	if ctx == nil {
		return RequestNetInfo{}, false
	}
	info, ok := ctx.Value(netInfoContextKey{}).(RequestNetInfo)
	return info, ok
}

// ShouldUseSecureCookie evaluates whether outbound Set-Cookie headers should include Secure for the given request.
func ShouldUseSecureCookie(r *http.Request, cookieSecureMode string) bool {
	switch strings.ToLower(strings.TrimSpace(cookieSecureMode)) {
	case CookieSecureTrue:
		return true
	case CookieSecureFalse, "":
		return false
	case CookieSecureAuto:
		if r == nil {
			return false
		}
		if info, ok := NetInfoFromContext(r.Context()); ok {
			return info.IsHTTPS
		}
		return r.TLS != nil
	default:
		return false
	}
}
