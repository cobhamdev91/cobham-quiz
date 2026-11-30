package storage_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/storage"
)

func TestNewMinIOStore_ValidationAndEndpointNormalization(t *testing.T) {
	if _, err := storage.NewMinIOStore(config.Config{}); err == nil {
		t.Fatal("expected error when MinIO endpoint is empty")
	}

	store, err := storage.NewMinIOStore(config.Config{
		MinIOEndpoint:  "http://127.0.0.1:9000",
		MinIOAccessKey: "minioadmin",
		MinIOSecretKey: "minioadmin",
		MinIOBucket:    "cobham-media",
		MinIOUseSSL:    false,
	})
	if err != nil {
		t.Fatalf("unexpected error constructing MinIOStore: %v", err)
	}
	var _ storage.ObjectStore = store
	if store.Endpoint() != "127.0.0.1:9000" {
		t.Fatalf("expected stripped endpoint 127.0.0.1:9000, got %q", store.Endpoint())
	}
	if store.DefaultBucket() != "cobham-media" {
		t.Fatalf("expected bucket cobham-media, got %q", store.DefaultBucket())
	}
}

func TestMinIOStore_LiveRoundtrip(t *testing.T) {
	endpoint := strings.TrimSpace(os.Getenv("TEST_MINIO_ENDPOINT"))
	if endpoint == "" {
		t.Skip("TEST_MINIO_ENDPOINT not configured; skipping live MinIO integration test")
	}

	store, err := storage.NewMinIOStore(config.Config{
		MinIOEndpoint:  endpoint,
		MinIOAccessKey: os.Getenv("TEST_MINIO_ACCESS_KEY"),
		MinIOSecretKey: os.Getenv("TEST_MINIO_SECRET_KEY"),
		MinIOBucket:    "cobham-media-test",
		MinIOUseSSL:    false,
	})
	if err != nil {
		t.Fatalf("NewMinIOStore failed: %v", err)
	}

	ctx := context.Background()
	if err := store.EnsureBucket(ctx, "cobham-media-test"); err != nil {
		t.Fatalf("EnsureBucket failed: %v", err)
	}

	payload := []byte("\x89PNG\r\n\x1a\ntest-minio-object")
	if err := store.PutObject(ctx, "cobham-media-test", "test/roundtrip.png", "image/png", bytes.NewReader(payload), int64(len(payload))); err != nil {
		t.Fatalf("PutObject failed: %v", err)
	}
	defer func() {
		_ = store.DeleteObject(ctx, "cobham-media-test", "test/roundtrip.png")
	}()

	rc, info, err := store.GetObject(ctx, "cobham-media-test", "test/roundtrip.png")
	if err != nil {
		t.Fatalf("GetObject failed: %v", err)
	}
	defer rc.Close()

	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload mismatch: got %q, want %q", got, payload)
	}
	if info.ContentType != "image/png" || info.Size != int64(len(payload)) {
		t.Fatalf("unexpected info: %+v", info)
	}
}
