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

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/httpx"
)

const (
	// NetworkModeLAN configures the server for offline-capable local network deployments.
	NetworkModeLAN = contracts.NetworkModeLAN
	// NetworkModePublic configures the server for public HTTPS deployments.
	NetworkModePublic = contracts.NetworkModePublic
	// NetworkModeHybrid configures the server for simultaneous LAN and Public WAN room hosting.
	NetworkModeHybrid = contracts.NetworkModeHybrid

	// CookieSecureAuto enables Secure cookies on HTTPS requests and omits Secure on plain HTTP LAN requests.
	CookieSecureAuto = httpx.CookieSecureAuto
	// CookieSecureAlways forces Secure cookies regardless of scheme.
	CookieSecureAlways = httpx.CookieSecureTrue
	// CookieSecureNever disables Secure cookies.
	CookieSecureNever = httpx.CookieSecureFalse

	defaultDevJWTSecret        = "dev-insecure-jwt-secret-change-in-prod"
	defaultDevDatabasePassword = "cobham_dev_pass"
	defaultDevMinIOSecret      = "cobhamminio123"
	defaultDevAdminPassword    = "ChangeMe123!"
	minStrongJWTSecretLen      = 32
	minStrongAdminPasswordLen  = 12
)

// HTTPConfig tunes server request header, keepalive, and graceful shutdown timeouts.
type HTTPConfig struct {
	ReadHeaderTimeout time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
}

// DatabaseConfig tunes PostgreSQL pgxpool connection limits and lifetimes.
type DatabaseConfig struct {
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

// RateLimitConfig defines sliding-window limits for auth and general API traffic across LAN and WAN clients.
type RateLimitConfig struct {
	Window            time.Duration
	AuthSubjectLimit  int
	AuthIPLimitPublic int
	AuthIPLimitLAN    int
	APISubjectLimit   int
	APIIPLimitPublic  int
	APIIPLimitLAN     int
}

// MediaConfig configures upload size bounds and default object storage bucket settings.
type MediaConfig struct {
	MaxUploadBytes int64
}

// RoomRuntimeConfig tunes background room deadline polling intervals.
type RoomRuntimeConfig struct {
	DeadlineTickInterval time.Duration
}

// GameRuntimeConfig tunes hot solo session caching lifetimes.
type GameRuntimeConfig struct {
	HotStateTTL time.Duration
}

// DefaultHTTPConfig returns baseline HTTP timeout defaults.
func DefaultHTTPConfig() HTTPConfig {
	return HTTPConfig{
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		ShutdownTimeout:   10 * time.Second,
	}
}

// DefaultDatabaseConfig returns baseline PostgreSQL pool sizing defaults.
func DefaultDatabaseConfig() DatabaseConfig {
	return DatabaseConfig{
		MaxConns:        25,
		MinConns:        2,
		MaxConnLifetime: 30 * time.Minute,
		MaxConnIdleTime: 5 * time.Minute,
	}
}

// DefaultRateLimitConfig returns baseline LAN-aware rate-limit defaults.
func DefaultRateLimitConfig() RateLimitConfig {
	return RateLimitConfig{
		Window:            time.Minute,
		AuthSubjectLimit:  10,
		AuthIPLimitPublic: 60,
		AuthIPLimitLAN:    300,
		APISubjectLimit:   60,
		APIIPLimitPublic:  180,
		APIIPLimitLAN:     1000,
	}
}

// DefaultMediaConfig returns baseline upload size limits.
func DefaultMediaConfig() MediaConfig {
	return MediaConfig{
		MaxUploadBytes: 10 << 20,
	}
}

// DefaultRoomRuntimeConfig returns baseline multiplayer room tick cadence defaults.
func DefaultRoomRuntimeConfig() RoomRuntimeConfig {
	return RoomRuntimeConfig{
		DeadlineTickInterval: 500 * time.Millisecond,
	}
}

// DefaultGameRuntimeConfig returns baseline solo session cache lifetime defaults.
func DefaultGameRuntimeConfig() GameRuntimeConfig {
	return GameRuntimeConfig{
		HotStateTTL: 24 * time.Hour,
	}
}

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
	HTTP                   HTTPConfig
	Database               DatabaseConfig
	RateLimit              RateLimitConfig
	Media                  MediaConfig
	RoomRuntime            RoomRuntimeConfig
	GameRuntime            GameRuntimeConfig
}

// ResolvedHTTP returns c.HTTP populated with baseline defaults for zero fields.
func (c Config) ResolvedHTTP() HTTPConfig {
	d := DefaultHTTPConfig()
	if c.HTTP.ReadHeaderTimeout > 0 {
		d.ReadHeaderTimeout = c.HTTP.ReadHeaderTimeout
	}
	if c.HTTP.IdleTimeout > 0 {
		d.IdleTimeout = c.HTTP.IdleTimeout
	}
	if c.HTTP.ShutdownTimeout > 0 {
		d.ShutdownTimeout = c.HTTP.ShutdownTimeout
	}
	return d
}

// ResolvedDatabase returns c.Database populated with baseline defaults for zero fields.
func (c Config) ResolvedDatabase() DatabaseConfig {
	d := DefaultDatabaseConfig()
	if c.Database.MaxConns > 0 {
		d.MaxConns = c.Database.MaxConns
	}
	if c.Database.MinConns > 0 {
		d.MinConns = c.Database.MinConns
	}
	if c.Database.MaxConnLifetime > 0 {
		d.MaxConnLifetime = c.Database.MaxConnLifetime
	}
	if c.Database.MaxConnIdleTime > 0 {
		d.MaxConnIdleTime = c.Database.MaxConnIdleTime
	}
	return d
}

// ResolvedRateLimit returns c.RateLimit populated with baseline defaults for zero fields.
func (c Config) ResolvedRateLimit() RateLimitConfig {
	d := DefaultRateLimitConfig()
	if c.RateLimit.Window > 0 {
		d.Window = c.RateLimit.Window
	}
	if c.RateLimit.AuthSubjectLimit > 0 {
		d.AuthSubjectLimit = c.RateLimit.AuthSubjectLimit
	}
	if c.RateLimit.AuthIPLimitPublic > 0 {
		d.AuthIPLimitPublic = c.RateLimit.AuthIPLimitPublic
	}
	if c.RateLimit.AuthIPLimitLAN > 0 {
		d.AuthIPLimitLAN = c.RateLimit.AuthIPLimitLAN
	}
	if c.RateLimit.APISubjectLimit > 0 {
		d.APISubjectLimit = c.RateLimit.APISubjectLimit
	}
	if c.RateLimit.APIIPLimitPublic > 0 {
		d.APIIPLimitPublic = c.RateLimit.APIIPLimitPublic
	}
	if c.RateLimit.APIIPLimitLAN > 0 {
		d.APIIPLimitLAN = c.RateLimit.APIIPLimitLAN
	}
	return d
}

// ValidateBootstrapPassword ensures strong admin credentials when running bootstrap-admin in non-LAN deployments.
func ValidateBootstrapPassword(networkMode, password string) error {
	mode := strings.ToLower(strings.TrimSpace(networkMode))
	if mode == "" || mode == NetworkModeLAN {
		if strings.TrimSpace(password) == "" {
			return errors.New("bootstrap admin password must not be empty")
		}
		return nil
	}
	trimmed := strings.TrimSpace(password)
	if len(trimmed) < minStrongAdminPasswordLen || trimmed == defaultDevAdminPassword {
		return fmt.Errorf("BOOTSTRAP_ADMIN_PASSWORD must be at least %d characters and non-default in %s mode", minStrongAdminPasswordLen, mode)
	}
	return nil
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
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	minioSecretKey := strings.TrimSpace(os.Getenv("MINIO_SECRET_KEY"))
	requiresStrongSecrets := isPublic || (isHybrid && publicBaseURL != "")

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
	} else if isHybrid && publicBaseURL != "" {
		derivedOrigin, err := parseHTTPOrigin(publicBaseURL)
		if err != nil {
			return Config{}, fmt.Errorf("invalid PUBLIC_BASE_URL %q: %w", publicBaseURL, err)
		}
		if len(allowedOrigins) == 0 {
			allowedOrigins = []string{derivedOrigin}
		}
	}

	if requiresStrongSecrets {
		if jwtSecret == "" || jwtSecret == defaultDevJWTSecret || len(jwtSecret) < minStrongJWTSecretLen {
			return Config{}, fmt.Errorf("JWT_SECRET must be at least %d bytes and non-default when APP_NETWORK_MODE=%s", minStrongJWTSecretLen, mode)
		}
		if databaseURL == "" || strings.Contains(databaseURL, defaultDevDatabasePassword) {
			return Config{}, fmt.Errorf("DATABASE_URL must be explicitly set without the dev password when APP_NETWORK_MODE=%s", mode)
		}
		if minioSecretKey == "" || minioSecretKey == defaultDevMinIOSecret {
			return Config{}, fmt.Errorf("MINIO_SECRET_KEY must be explicitly set and non-default when APP_NETWORK_MODE=%s", mode)
		}
	} else {
		if jwtSecret == "" {
			jwtSecret = defaultDevJWTSecret
		}
		if databaseURL == "" {
			databaseURL = "postgres://cobham:cobham_dev_pass@localhost:5432/cobham_quiz?sslmode=disable"
		}
		if minioSecretKey == "" {
			minioSecretKey = defaultDevMinIOSecret
		}
	}

	bootstrapPassword := strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"))
	if bootstrapPassword == "" && mode == NetworkModeLAN {
		bootstrapPassword = defaultDevAdminPassword
	}

	cfg := Config{
		NetworkMode:            mode,
		ServerAddr:             getenvDefault("SERVER_ADDR", ":8080"),
		DatabaseURL:            databaseURL,
		RedisURL:               getenvDefault("REDIS_URL", "redis://localhost:6379/0"),
		MinIOEndpoint:          getenvDefault("MINIO_ENDPOINT", "localhost:9000"),
		MinIOAccessKey:         getenvDefault("MINIO_ACCESS_KEY", "cobhamminio"),
		MinIOSecretKey:         minioSecretKey,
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
		BootstrapAdminPassword: bootstrapPassword,
		LogLevel:               strings.ToLower(getenvDefault("LOG_LEVEL", "info")),
		HTTP:                   DefaultHTTPConfig(),
		Database:               DefaultDatabaseConfig(),
		RateLimit:              DefaultRateLimitConfig(),
		Media:                  DefaultMediaConfig(),
		RoomRuntime:            DefaultRoomRuntimeConfig(),
		GameRuntime:            DefaultGameRuntimeConfig(),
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
