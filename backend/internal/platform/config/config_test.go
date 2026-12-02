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
		t.Setenv("DATABASE_URL", "postgres://cobham:VeryStrongDBPass!2026@postgres:5432/cobham_quiz?sslmode=require")
		t.Setenv("MINIO_SECRET_KEY", "VeryStrongMinioSecret!2026")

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
		t.Setenv("DATABASE_URL", "postgres://cobham:VeryStrongDBPass!2026@postgres:5432/cobham_quiz?sslmode=require")
		t.Setenv("MINIO_SECRET_KEY", "VeryStrongMinioSecret!2026")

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

func TestLoadFromEnv_RejectsDefaultSecretsInPublicAndHybrid(t *testing.T) {
	setBasePublic := func(t *testing.T) {
		t.Helper()
		t.Setenv("APP_NETWORK_MODE", "public")
		t.Setenv("PUBLIC_BASE_URL", "https://quiz.cobham.dev")
		t.Setenv("ALLOWED_ORIGINS", "https://quiz.cobham.dev")
		t.Setenv("JWT_SECRET", "prod-secret-key-at-least-32-characters-long")
		t.Setenv("DATABASE_URL", "postgres://cobham:VeryStrongDBPass!2026@postgres:5432/cobham_quiz?sslmode=require")
		t.Setenv("MINIO_SECRET_KEY", "VeryStrongMinioSecret!2026")
		t.Setenv("BOOTSTRAP_ADMIN_PASSWORD", "")
	}

	t.Run("public mode rejects default dev DATABASE_URL password", func(t *testing.T) {
		setBasePublic(t)
		t.Setenv("DATABASE_URL", "")
		if _, err := config.LoadFromEnv(); err == nil {
			t.Fatalf("expected error when DATABASE_URL is unset/dev in public mode")
		}
		t.Setenv("DATABASE_URL", "postgres://cobham:cobham_dev_pass@postgres:5432/cobham_quiz")
		if _, err := config.LoadFromEnv(); err == nil {
			t.Fatalf("expected error when DATABASE_URL carries cobham_dev_pass in public mode")
		}
	})

	t.Run("public mode rejects default or empty MINIO_SECRET_KEY", func(t *testing.T) {
		setBasePublic(t)
		t.Setenv("MINIO_SECRET_KEY", "")
		if _, err := config.LoadFromEnv(); err == nil {
			t.Fatalf("expected error when MINIO_SECRET_KEY is unset/dev in public mode")
		}
		t.Setenv("MINIO_SECRET_KEY", "cobhamminio123")
		if _, err := config.LoadFromEnv(); err == nil {
			t.Fatalf("expected error when MINIO_SECRET_KEY carries default secret in public mode")
		}
	})

	t.Run("hybrid mode with PUBLIC_BASE_URL enforces strong DB and MinIO secrets", func(t *testing.T) {
		t.Setenv("APP_NETWORK_MODE", "hybrid")
		t.Setenv("PUBLIC_BASE_URL", "https://quiz.cobham.dev")
		t.Setenv("ALLOWED_ORIGINS", "https://quiz.cobham.dev")
		t.Setenv("JWT_SECRET", "hybrid-prod-secret-at-least-32-characters")
		t.Setenv("DATABASE_URL", "postgres://cobham:cobham_dev_pass@localhost:5432/cobham_quiz")
		t.Setenv("MINIO_SECRET_KEY", "VeryStrongMinioSecret!2026")
		if _, err := config.LoadFromEnv(); err == nil {
			t.Fatalf("expected error in hybrid+PUBLIC_BASE_URL with dev DB secret")
		}
	})

	t.Run("public mode allows empty BOOTSTRAP_ADMIN_PASSWORD post-bootstrap and populates operational sub-configs", func(t *testing.T) {
		setBasePublic(t)
		cfg, err := config.LoadFromEnv()
		if err != nil {
			t.Fatalf("expected public config with strong DB/MinIO/JWT and unset bootstrap password to pass, got %v", err)
		}
		if cfg.BootstrapAdminPassword != "" {
			t.Fatalf("expected empty BootstrapAdminPassword when unset in public mode, got %q", cfg.BootstrapAdminPassword)
		}
		if cfg.HTTP.IdleTimeout <= 0 || cfg.Database.MaxConns <= 0 || cfg.Media.MaxUploadBytes <= 0 || cfg.RoomRuntime.DeadlineTickInterval <= 0 || cfg.GameRuntime.HotStateTTL <= 0 || cfg.RateLimit.AuthSubjectLimit <= 0 {
			t.Fatalf("expected populated operational sub-configs, got %+v", cfg)
		}
	})
}

func TestValidateBootstrapPassword_RejectsDefault(t *testing.T) {
	if err := config.ValidateBootstrapPassword(config.NetworkModeLAN, "ChangeMe123!"); err != nil {
		t.Fatalf("expected dev fallback permitted in lan mode, got %v", err)
	}
	for _, bad := range []string{"", "ChangeMe123!", "short123"} {
		if err := config.ValidateBootstrapPassword(config.NetworkModePublic, bad); err == nil {
			t.Fatalf("expected ValidateBootstrapPassword(public, %q) to fail", bad)
		}
	}
	if err := config.ValidateBootstrapPassword(config.NetworkModeHybrid, "StrongAdminPassword#2026"); err != nil {
		t.Fatalf("expected strong bootstrap password to pass in hybrid mode, got %v", err)
	}
}
