// Package config loads and validates runtime configuration for LAN and Public network profiles.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

const (
	// NetworkModeLAN configures the server for offline-capable local network deployments.
	NetworkModeLAN = "lan"
	// NetworkModePublic configures the server for public HTTPS deployments.
	NetworkModePublic = "public"
	// NetworkModeHybrid configures the server for simultaneous LAN and Public WAN room hosting.
	NetworkModeHybrid = "hybrid"

	// CookieSecureAuto enables Secure cookies on HTTPS requests and omits Secure on plain HTTP LAN requests.
	CookieSecureAuto = httpx.CookieSecureAuto
	// CookieSecureAlways forces Secure cookies regardless of scheme.
	CookieSecureAlways = httpx.CookieSecureTrue
	// CookieSecureNever disables Secure cookies.
	CookieSecureNever = httpx.CookieSecureFalse

	defaultDevJWTSecret = "dev-insecure-jwt-secret-change-in-prod"
)

// Config holds the validated application configuration loaded from environment variables.
type Config struct {
	NetworkMode            string
	ServerAddr             string
	DatabaseURL            string
	RedisURL               string
	MinIOEndpoint          string
	MinIOAccessKey         string
	MinIOSecretKey         string
	MinIOBucket            string
	MinIOUseSSL            bool
	JWTSecret              string
	JWTAccessTTL           time.Duration
	JWTRefreshTTL          time.Duration
	CookieSecure           bool
	CookieSecureMode       string
	AllowPrivateLANOrigins bool
	TrustedProxies         []netip.Prefix
	LANHostIP              string
	ProxyPort              int
	PublicBaseURL          string
	AllowedOrigins         []string
	BootstrapAdminEmail    string
	BootstrapAdminUsername string
	BootstrapAdminPassword string
	LogLevel               string
}

// LoadFromEnv reads environment variables, applies network profile defaults, and validates required settings.
func LoadFromEnv() (Config, error) {
	mode := strings.ToLower(strings.TrimSpace(getenvDefault("APP_NETWORK_MODE", NetworkModeLAN)))
	if mode != NetworkModeLAN && mode != NetworkModePublic && mode != NetworkModeHybrid {
		return Config{}, fmt.Errorf("invalid APP_NETWORK_MODE %q: must be %q, %q, or %q", mode, NetworkModeLAN, NetworkModePublic, NetworkModeHybrid)
	}

	isPublic := mode == NetworkModePublic
	isHybrid := mode == NetworkModeHybrid

	cookieSecure := isPublic
	cookieSecureMode := CookieSecureNever
	if isPublic {
		cookieSecureMode = CookieSecureAlways
	} else if isHybrid {
		cookieSecureMode = CookieSecureAuto
	}
	if rawCookie := strings.TrimSpace(os.Getenv("COOKIE_SECURE")); rawCookie != "" {
		if strings.EqualFold(rawCookie, CookieSecureAuto) {
			cookieSecure = false
			cookieSecureMode = CookieSecureAuto
		} else {
			parsed, err := strconv.ParseBool(rawCookie)
			if err != nil {
				return Config{}, fmt.Errorf("invalid COOKIE_SECURE %q: %w", rawCookie, err)
			}
			cookieSecure = parsed
			if parsed {
				cookieSecureMode = CookieSecureAlways
			} else {
				cookieSecureMode = CookieSecureNever
			}
		}
	}

	accessTTL, err := parseDurationEnv("JWT_ACCESS_TTL", 15*time.Minute)
	if err != nil {
		return Config{}, err
	}
	refreshTTL, err := parseDurationEnv("JWT_REFRESH_TTL", 7*24*time.Hour)
	if err != nil {
		return Config{}, err
	}

	proxyPort := 80
	if rawPort := strings.TrimSpace(os.Getenv("PROXY_PORT")); rawPort != "" {
		parsed, err := strconv.Atoi(rawPort)
		if err != nil || parsed <= 0 || parsed > 65535 {
			return Config{}, fmt.Errorf("invalid PROXY_PORT %q", rawPort)
		}
		proxyPort = parsed
	}

	useSSL := false
	if rawSSL := strings.TrimSpace(os.Getenv("MINIO_USE_SSL")); rawSSL != "" {
		parsed, err := strconv.ParseBool(rawSSL)
		if err != nil {
			return Config{}, fmt.Errorf("invalid MINIO_USE_SSL %q: %w", rawSSL, err)
		}
		useSSL = parsed
	}

	trustedProxies := httpx.DefaultTrustedProxyPrefixes()
	if rawTrusted := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES")); rawTrusted != "" {
		parsedProxies, err := httpx.ParseTrustedProxies(rawTrusted)
		if err != nil {
			return Config{}, err
		}
		trustedProxies = parsedProxies
	}

	allowedOrigins := splitCSV(os.Getenv("ALLOWED_ORIGINS"))
	publicBaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")), "/")
	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))

	if isPublic {
		if publicBaseURL == "" {
			return Config{}, errors.New("PUBLIC_BASE_URL is required when APP_NETWORK_MODE=public")
		}
		if _, err := parseHTTPOrigin(publicBaseURL); err != nil {
			return Config{}, fmt.Errorf("invalid PUBLIC_BASE_URL %q: %w", publicBaseURL, err)
		}
		if len(allowedOrigins) == 0 {
			return Config{}, errors.New("ALLOWED_ORIGINS is required when APP_NETWORK_MODE=public")
		}
		if jwtSecret == "" || jwtSecret == defaultDevJWTSecret || len(jwtSecret) < 32 {
			return Config{}, errors.New("JWT_SECRET must be at least 32 bytes and non-default when APP_NETWORK_MODE=public")
		}
	} else if isHybrid && publicBaseURL != "" {
		derivedOrigin, err := parseHTTPOrigin(publicBaseURL)
		if err != nil {
			return Config{}, fmt.Errorf("invalid PUBLIC_BASE_URL %q: %w", publicBaseURL, err)
		}
		if jwtSecret == "" || jwtSecret == defaultDevJWTSecret || len(jwtSecret) < 32 {
			return Config{}, errors.New("JWT_SECRET must be at least 32 bytes and non-default when hybrid has PUBLIC_BASE_URL configured")
		}
		if len(allowedOrigins) == 0 {
			allowedOrigins = []string{derivedOrigin}
		}
	} else if jwtSecret == "" {
		jwtSecret = defaultDevJWTSecret
	}

	cfg := Config{
		NetworkMode:            mode,
		ServerAddr:             getenvDefault("SERVER_ADDR", ":8080"),
		DatabaseURL:            getenvDefault("DATABASE_URL", "postgres://cobham:cobham_dev_pass@localhost:5432/cobham_quiz?sslmode=disable"),
		RedisURL:               getenvDefault("REDIS_URL", "redis://localhost:6379/0"),
		MinIOEndpoint:          getenvDefault("MINIO_ENDPOINT", "localhost:9000"),
		MinIOAccessKey:         getenvDefault("MINIO_ACCESS_KEY", "cobhamminio"),
		MinIOSecretKey:         getenvDefault("MINIO_SECRET_KEY", "cobhamminio123"),
		MinIOBucket:            getenvDefault("MINIO_BUCKET", "cobham-media"),
		MinIOUseSSL:            useSSL,
		JWTSecret:              jwtSecret,
		JWTAccessTTL:           accessTTL,
		JWTRefreshTTL:          refreshTTL,
		CookieSecure:           cookieSecure,
		CookieSecureMode:       cookieSecureMode,
		AllowPrivateLANOrigins: !isPublic,
		TrustedProxies:         trustedProxies,
		LANHostIP:              strings.TrimSpace(os.Getenv("LAN_HOST_IP")),
		ProxyPort:              proxyPort,
		PublicBaseURL:          publicBaseURL,
		AllowedOrigins:         allowedOrigins,
		BootstrapAdminEmail:    getenvDefault("BOOTSTRAP_ADMIN_EMAIL", "admin@cobham.local"),
		BootstrapAdminUsername: getenvDefault("BOOTSTRAP_ADMIN_USERNAME", "admin"),
		BootstrapAdminPassword: getenvDefault("BOOTSTRAP_ADMIN_PASSWORD", "ChangeMe123!"),
		LogLevel:               strings.ToLower(getenvDefault("LOG_LEVEL", "info")),
	}

	return cfg, nil
}

func parseHTTPOrigin(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if (scheme != "http" && scheme != "https") || strings.TrimSpace(u.Host) == "" {
		return "", errors.New("must be an http or https URL with host")
	}
	return scheme + "://" + u.Host, nil
}

func getenvDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseDurationEnv(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid %s %q", key, raw)
	}
	return d, nil
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimRight(strings.TrimSpace(p), "/")
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
