// Package testdb provisions isolated ephemeral PostgreSQL databases for parallel integration tests.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database"
)

// Setup creates an isolated temporary PostgreSQL database from TEST_DATABASE_URL, optionally runs
// up-migrations, and registers cleanup to drop the database when t finishes.
func Setup(t *testing.T, migrateUp bool) (*pgxpool.Pool, string) {
	t.Helper()

	baseDSN := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if baseDSN == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}

	parsed, err := url.Parse(baseDSN)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}

	suffix := randomHex(6)
	dbName := "cobham_test_" + suffix

	ctx := context.Background()
	adminPool, err := database.NewPool(ctx, baseDSN)
	if err != nil {
		t.Fatalf("connect base TEST_DATABASE_URL: %v", err)
	}

	if _, err := adminPool.Exec(ctx, fmt.Sprintf(`CREATE DATABASE "%s"`, dbName)); err != nil {
		adminPool.Close()
		t.Fatalf("create isolated test database %s: %v", dbName, err)
	}

	testURL := *parsed
	testURL.Path = "/" + dbName
	testDSN := testURL.String()

	if migrateUp {
		if err := database.RunMigrations(testDSN, "up"); err != nil {
			_, _ = adminPool.Exec(ctx, fmt.Sprintf(`DROP DATABASE IF EXISTS "%s" WITH (FORCE)`, dbName))
			adminPool.Close()
			t.Fatalf("run migrations on %s: %v", dbName, err)
		}
	}

	pool, err := database.NewPool(ctx, testDSN)
	if err != nil {
		_, _ = adminPool.Exec(ctx, fmt.Sprintf(`DROP DATABASE IF EXISTS "%s" WITH (FORCE)`, dbName))
		adminPool.Close()
		t.Fatalf("connect isolated test database %s: %v", dbName, err)
	}

	t.Cleanup(func() {
		pool.Close()
		_, _ = adminPool.Exec(context.Background(), fmt.Sprintf(`DROP DATABASE IF EXISTS "%s" WITH (FORCE)`, dbName))
		adminPool.Close()
	})

	return pool, testDSN
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
