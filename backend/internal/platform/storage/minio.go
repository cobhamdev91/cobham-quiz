// Package storage provides S3-compatible object storage abstractions backed by MinIO.
package storage

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

// ObjectInfo describes a stored object's key, MIME type, and byte length.
type ObjectInfo struct {
	Key         string
	ContentType string
	Size        int64
}

// ObjectStore abstracts bucket initialization, streaming upload, download, and deletion.
type ObjectStore interface {
	// EnsureBucket creates bucket when it does not already exist.
	EnsureBucket(ctx context.Context, bucket string) error
	// PutObject uploads size bytes of contentType from r to bucket/key.
	PutObject(ctx context.Context, bucket, key, contentType string, r io.Reader, size int64) error
	// GetObject returns a readable stream and metadata for bucket/key.
	GetObject(ctx context.Context, bucket, key string) (io.ReadCloser, ObjectInfo, error)
	// DeleteObject removes bucket/key from object storage.
	DeleteObject(ctx context.Context, bucket, key string) error
}

// MinIOStore implements ObjectStore using minio-go v7.
type MinIOStore struct {
	client        *minio.Client
	endpoint      string
	defaultBucket string
}

var _ ObjectStore = (*MinIOStore)(nil)

// NewMinIOStore constructs a configured MinIO object storage client.
func NewMinIOStore(cfg config.Config) (*MinIOStore, error) {
	endpoint, useSSL, err := normalizeMinIOEndpoint(cfg.MinIOEndpoint, cfg.MinIOUseSSL)
	if err != nil {
		return nil, err
	}
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.MinIOAccessKey, cfg.MinIOSecretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("init minio client: %w", err)
	}
	bucket := strings.TrimSpace(cfg.MinIOBucket)
	if bucket == "" {
		bucket = "cobham-media"
	}
	return &MinIOStore{
		client:        client,
		endpoint:      endpoint,
		defaultBucket: bucket,
	}, nil
}

// Endpoint returns the normalized host:port endpoint configured for this store.
func (s *MinIOStore) Endpoint() string {
	return s.endpoint
}

// DefaultBucket returns the default bucket name configured for this store.
func (s *MinIOStore) DefaultBucket() string {
	return s.defaultBucket
}

// EnsureBucket verifies that bucket exists and creates it when missing.
func (s *MinIOStore) EnsureBucket(ctx context.Context, bucket string) error {
	exists, err := s.client.BucketExists(ctx, bucket)
	if err != nil {
		return fmt.Errorf("check minio bucket %q: %w", bucket, err)
	}
	if exists {
		return nil
	}
	if err := s.client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
		resp := minio.ToErrorResponse(err)
		if resp.Code == "BucketAlreadyOwnedByYou" || resp.Code == "BucketAlreadyExists" {
			return nil
		}
		return fmt.Errorf("create minio bucket %q: %w", bucket, err)
	}
	return nil
}

// PutObject uploads a bounded stream with explicit Content-Type to MinIO.
func (s *MinIOStore) PutObject(ctx context.Context, bucket, key, contentType string, r io.Reader, size int64) error {
	_, err := s.client.PutObject(ctx, bucket, key, r, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	if err != nil {
		return fmt.Errorf("put minio object %s/%s: %w", bucket, key, err)
	}
	return nil
}

// GetObject opens a readable stream for bucket/key and verifies object existence.
func (s *MinIOStore) GetObject(ctx context.Context, bucket, key string) (io.ReadCloser, ObjectInfo, error) {
	obj, err := s.client.GetObject(ctx, bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, ObjectInfo{}, fmt.Errorf("open minio object %s/%s: %w", bucket, key, err)
	}
	stat, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		resp := minio.ToErrorResponse(err)
		if resp.Code == "NoSuchKey" || resp.Code == "NoSuchBucket" {
			return nil, ObjectInfo{}, apperr.NotFound(map[string]any{"resource": "media_object"})
		}
		return nil, ObjectInfo{}, fmt.Errorf("stat minio object %s/%s: %w", bucket, key, err)
	}
	return obj, ObjectInfo{
		Key:         stat.Key,
		ContentType: stat.ContentType,
		Size:        stat.Size,
	}, nil
}

// DeleteObject removes bucket/key from MinIO.
func (s *MinIOStore) DeleteObject(ctx context.Context, bucket, key string) error {
	if err := s.client.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("delete minio object %s/%s: %w", bucket, key, err)
	}
	return nil
}

func normalizeMinIOEndpoint(raw string, defaultSSL bool) (string, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false, fmt.Errorf("MINIO_ENDPOINT cannot be empty")
	}
	if !strings.Contains(trimmed, "://") {
		return strings.TrimRight(trimmed, "/"), defaultSSL, nil
	}
	u, err := url.Parse(trimmed)
	if err != nil || strings.TrimSpace(u.Host) == "" {
		return "", false, fmt.Errorf("invalid MINIO_ENDPOINT %q", raw)
	}
	useSSL := defaultSSL
	if u.Scheme == "https" {
		useSSL = true
	} else if u.Scheme == "http" {
		useSSL = false
	}
	return u.Host, useSSL, nil
}
