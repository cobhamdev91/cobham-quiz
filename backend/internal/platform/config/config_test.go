package config_test

import (
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
)

func TestLoadFromEnv_NetworkModeDefaults(t *testing.T) {
	t.Run("lan mode defaults", func(t *testing.T) {
		t.Setenv("APP_NETWORK_MODE", "lan")
		t.Setenv("COOKIE_SECURE", "")
		t.Setenv("PUBLIC_BASE_URL", "")
		t.Setenv("ALLOWED_ORIGINS", "")

		cfg, err := config.LoadFromEnv()
		if err != nil {
			t.Fatalf("unexpected error in lan mode: %v", err)
		}
		if cfg.NetworkMode != config.NetworkModeLAN {
			t.Fatalf("expected NetworkMode %q, got %q", config.NetworkModeLAN, cfg.NetworkMode)
		}
		if cfg.CookieSecure {
			t.Fatalf("expected CookieSecure=false in lan mode")
		}
		if !cfg.AllowPrivateLANOrigins {
			t.Fatalf("expected AllowPrivateLANOrigins=true in lan mode")
		}
	})

	t.Run("public mode requires base url and allowed origins", func(t *testing.T) {
		t.Setenv("APP_NETWORK_MODE", "public")
		t.Setenv("COOKIE_SECURE", "")
		t.Setenv("PUBLIC_BASE_URL", "")
		t.Setenv("ALLOWED_ORIGINS", "")

		if _, err := config.LoadFromEnv(); err == nil {
			t.Fatalf("expected error when PUBLIC_BASE_URL and ALLOWED_ORIGINS are missing in public mode")
		}
	})

	t.Run("public mode defaults when required vars set", func(t *testing.T) {
		t.Setenv("APP_NETWORK_MODE", "public")
		t.Setenv("COOKIE_SECURE", "")
		t.Setenv("PUBLIC_BASE_URL", "https://quiz.cobham.dev")
		t.Setenv("ALLOWED_ORIGINS", "https://quiz.cobham.dev,https://admin.cobham.dev")
		t.Setenv("JWT_SECRET", "prod-secret-key-at-least-32-characters-long")

		cfg, err := config.LoadFromEnv()
		if err != nil {
			t.Fatalf("unexpected error in valid public mode: %v", err)
		}
		if cfg.NetworkMode != config.NetworkModePublic {
			t.Fatalf("expected NetworkMode %q, got %q", config.NetworkModePublic, cfg.NetworkMode)
		}
		if !cfg.CookieSecure {
			t.Fatalf("expected CookieSecure=true in public mode")
		}
		if cfg.AllowPrivateLANOrigins {
			t.Fatalf("expected AllowPrivateLANOrigins=false in public mode")
		}
		if len(cfg.AllowedOrigins) != 2 {
			t.Fatalf("expected 2 allowed origins, got %d", len(cfg.AllowedOrigins))
		}
	})

	t.Run("public mode rejects weak or default jwt secret", func(t *testing.T) {
		t.Setenv("APP_NETWORK_MODE", "public")
		t.Setenv("PUBLIC_BASE_URL", "https://quiz.cobham.dev")
		t.Setenv("ALLOWED_ORIGINS", "https://quiz.cobham.dev")
		t.Setenv("JWT_SECRET", "")

		if _, err := config.LoadFromEnv(); err == nil {
			t.Fatalf("expected error when JWT_SECRET is unset/default in public mode")
		}

		t.Setenv("JWT_SECRET", "short-secret")
		if _, err := config.LoadFromEnv(); err == nil {
			t.Fatalf("expected error when JWT_SECRET is shorter than 32 bytes in public mode")
		}
	})

	t.Run("hybrid mode derives origins, enforces JWT secret when PUBLIC_BASE_URL set, and defaults trusted proxies", func(t *testing.T) {
		t.Setenv("APP_NETWORK_MODE", "hybrid")
		t.Setenv("COOKIE_SECURE", "")
		t.Setenv("PUBLIC_BASE_URL", "https://quiz.cobham.dev/")
		t.Setenv("ALLOWED_ORIGINS", "")
		t.Setenv("LAN_HOST_IP", "192.168.1.252")
		t.Setenv("TRUSTED_PROXIES", "")
		t.Setenv("JWT_SECRET", "hybrid-prod-secret-at-least-32-characters")

		cfg, err := config.LoadFromEnv()
		if err != nil {
			t.Fatalf("unexpected error in valid hybrid mode: %v", err)
		}
		if cfg.NetworkMode != config.NetworkModeHybrid {
			t.Fatalf("expected NetworkMode %q, got %q", config.NetworkModeHybrid, cfg.NetworkMode)
		}
		if cfg.CookieSecureMode != "auto" {
			t.Fatalf("expected CookieSecureMode %q, got %q", "auto", cfg.CookieSecureMode)
		}
		if !cfg.AllowPrivateLANOrigins {
			t.Fatalf("expected AllowPrivateLANOrigins=true in hybrid mode")
		}
		if len(cfg.AllowedOrigins) != 1 || cfg.AllowedOrigins[0] != "https://quiz.cobham.dev" {
			t.Fatalf("expected auto-derived AllowedOrigins [https://quiz.cobham.dev], got %v", cfg.AllowedOrigins)
		}
		if len(cfg.TrustedProxies) != 3 {
			t.Fatalf("expected 3 default TrustedProxies, got %d", len(cfg.TrustedProxies))
		}
	})

	t.Run("hybrid mode rejects weak JWT secret when PUBLIC_BASE_URL set", func(t *testing.T) {
		t.Setenv("APP_NETWORK_MODE", "hybrid")
		t.Setenv("PUBLIC_BASE_URL", "https://quiz.cobham.dev")
		t.Setenv("JWT_SECRET", "")

		if _, err := config.LoadFromEnv(); err == nil {
			t.Fatalf("expected error when hybrid has PUBLIC_BASE_URL without strong JWT_SECRET")
		}
	})

	t.Run("rejects invalid TRUSTED_PROXIES or invalid COOKIE_SECURE", func(t *testing.T) {
		t.Setenv("APP_NETWORK_MODE", "lan")
		t.Setenv("TRUSTED_PROXIES", "bad-cidr")
		if _, err := config.LoadFromEnv(); err == nil {
			t.Fatalf("expected error on invalid TRUSTED_PROXIES")
		}

		t.Setenv("TRUSTED_PROXIES", "")
		t.Setenv("COOKIE_SECURE", "invalid-bool")
		if _, err := config.LoadFromEnv(); err == nil {
			t.Fatalf("expected error on invalid COOKIE_SECURE")
		}
	})
}
