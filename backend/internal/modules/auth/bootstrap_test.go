package auth_test

import (
	"context"
	"os"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/auth"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := auth.HashPassword("S3cur3-P@ssphrase!")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if hash == "" || hash == "S3cur3-P@ssphrase!" {
		t.Fatalf("expected encoded Argon2id hash, got %q", hash)
	}
	if !auth.VerifyPassword("S3cur3-P@ssphrase!", hash) {
		t.Fatalf("expected matching password to verify")
	}
	if auth.VerifyPassword("wrong-password", hash) {
		t.Fatalf("expected mismatched password to fail verification")
	}
	if auth.VerifyPassword("S3cur3-P@ssphrase!", "malformed-hash") {
		t.Fatalf("expected malformed hash to return false")
	}
}

func TestEnsureBootstrapAdmin_Idempotent(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping bootstrap admin DB test")
	}

	if err := database.RunMigrations(dsn, "up"); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	ctx := context.Background()
	pool, err := database.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, "TRUNCATE TABLE users CASCADE"); err != nil {
		t.Fatalf("truncate users: %v", err)
	}

	q := database.NewQueries(pool)

	if err := auth.EnsureBootstrapAdmin(ctx, q, "admin@cobham.local", "admin", "ChangeMe123!"); err != nil {
		t.Fatalf("first EnsureBootstrapAdmin failed: %v", err)
	}

	admins, err := q.CountActiveAdmins(ctx)
	if err != nil {
		t.Fatalf("count active admins: %v", err)
	}
	if admins != 1 {
		t.Fatalf("expected 1 active admin after bootstrap, got %d", admins)
	}

	// Second call with different credentials must be a strict no-op when an active admin exists.
	if err := auth.EnsureBootstrapAdmin(ctx, q, "second@cobham.local", "secondadmin", "OtherPass123!"); err != nil {
		t.Fatalf("second EnsureBootstrapAdmin failed: %v", err)
	}

	admins, err = q.CountActiveAdmins(ctx)
	if err != nil {
		t.Fatalf("count active admins after second call: %v", err)
	}
	if admins != 1 {
		t.Fatalf("expected still 1 active admin, got %d", admins)
	}
}
