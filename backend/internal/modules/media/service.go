package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/storage"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

var allowedMimeExtensions = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/webp": ".webp",
	"image/gif":  ".gif",
	"audio/mpeg": ".mp3",
	"audio/ogg":  ".ogg",
	"video/mp4":  ".mp4",
	"video/webm": ".webm",
}

// Service validates uploaded media magic bytes, persists objects to MinIO, and indexes metadata in PostgreSQL.
type Service struct {
	q           Repository
	store       storage.ObjectStore
	bucket      string
	log         *slog.Logger
	bucketReady atomic.Bool
}

// NewService constructs a media Service backed by q and store for the given bucket using slog.Default().
func NewService(q Repository, store storage.ObjectStore, bucket string) *Service {
	return NewServiceWithLogger(q, store, bucket, nil)
}

// NewServiceWithLogger constructs a media Service with explicit structured logging.
func NewServiceWithLogger(q Repository, store storage.ObjectStore, bucket string, log *slog.Logger) *Service {
	b := strings.TrimSpace(bucket)
	if b == "" {
		b = "cobham-media"
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		q:      q,
		store:  store,
		bucket: b,
		log:    log,
	}
}

func (s *Service) ensureBucketOnce(ctx context.Context) error {
	if s.bucketReady.Load() {
		return nil
	}
	if err := s.store.EnsureBucket(ctx, s.bucket); err != nil {
		return err
	}
	s.bucketReady.Store(true)
	return nil
}

// Upload inspects magic bytes up to MaxUploadBytes, stores the blob in ObjectStore, and records media_assets metadata.
func (s *Service) Upload(ctx context.Context, uploaderID uuid.UUID, _ string, r io.Reader) (MediaAsset, error) {
	if r == nil {
		return MediaAsset{}, apperr.Validation(map[string]any{"field": "file", "reason": "required"})
	}
	if s.store == nil || s.q == nil {
		return MediaAsset{}, apperr.Internal(fmt.Errorf("media service dependencies not initialized"))
	}

	data, err := io.ReadAll(io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		return MediaAsset{}, apperr.Wrap(err, apperr.ErrValidation, http.StatusBadRequest, map[string]any{"field": "file", "reason": "read_failed"})
	}
	if int64(len(data)) > MaxUploadBytes {
		return MediaAsset{}, apperr.New(apperr.ErrMediaTooLarge, http.StatusRequestEntityTooLarge, map[string]any{
			"maxBytes": MaxUploadBytes,
		})
	}
	if len(data) == 0 {
		return MediaAsset{}, apperr.Validation(map[string]any{"field": "file", "reason": "empty"})
	}

	contentType := sniffAllowedContentType(data)
	ext, ok := allowedMimeExtensions[contentType]
	if !ok {
		return MediaAsset{}, apperr.New(apperr.ErrMediaUnsupportedType, http.StatusUnsupportedMediaType, map[string]any{
			"detected": http.DetectContentType(data[:min(len(data), 512)]),
		})
	}

	if err := s.ensureBucketOnce(ctx); err != nil {
		return MediaAsset{}, apperr.Internal(err)
	}

	id := uuid.New()
	objectKey := fmt.Sprintf("media/%s%s", id.String(), ext)
	sizeBytes := int64(len(data))

	if err := s.store.PutObject(ctx, s.bucket, objectKey, contentType, bytes.NewReader(data), sizeBytes); err != nil {
		return MediaAsset{}, apperr.Internal(err)
	}

	var uploaderPtr *uuid.UUID
	if uploaderID != uuid.Nil {
		uid := uploaderID
		uploaderPtr = &uid
	}

	row, err := s.q.CreateMediaAsset(ctx, sqlcgen.CreateMediaAssetParams{
		ID:          id,
		UploaderID:  uploaderPtr,
		Bucket:      s.bucket,
		ObjectKey:   objectKey,
		ContentType: contentType,
		SizeBytes:   sizeBytes,
	})
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if delErr := s.store.DeleteObject(cleanupCtx, s.bucket, objectKey); delErr != nil {
			s.log.Warn("media rollback object delete failed", "bucket", s.bucket, "object_key", objectKey, "error", delErr)
		}
		return MediaAsset{}, apperr.Internal(err)
	}

	return MediaAsset{
		ID:          row.ID,
		UploaderID:  row.UploaderID,
		ContentType: row.ContentType,
		SizeBytes:   row.SizeBytes,
		URL:         "/media/" + row.ID.String(),
		CreatedAt:   row.CreatedAt,
	}, nil
}

// Open resolves metadata from PostgreSQL and opens the stored byte stream from ObjectStore.
func (s *Service) Open(ctx context.Context, id uuid.UUID) (io.ReadCloser, MediaAsset, error) {
	if s.store == nil || s.q == nil {
		return nil, MediaAsset{}, apperr.Internal(fmt.Errorf("media service dependencies not initialized"))
	}
	row, err := s.q.GetMediaAssetByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, MediaAsset{}, apperr.NotFound(map[string]any{"resource": "media_asset"})
		}
		return nil, MediaAsset{}, apperr.Internal(err)
	}

	rc, _, err := s.store.GetObject(ctx, row.Bucket, row.ObjectKey)
	if err != nil {
		var appErr *apperr.AppError
		if apperr.As(err, &appErr) {
			return nil, MediaAsset{}, appErr
		}
		return nil, MediaAsset{}, apperr.Internal(err)
	}

	return rc, MediaAsset{
		ID:          row.ID,
		UploaderID:  row.UploaderID,
		ContentType: row.ContentType,
		SizeBytes:   row.SizeBytes,
		URL:         "/media/" + row.ID.String(),
		CreatedAt:   row.CreatedAt,
	}, nil
}

func sniffAllowedContentType(data []byte) string {
	head := data[:min(len(data), 512)]
	detected := http.DetectContentType(head)
	if idx := strings.IndexByte(detected, ';'); idx >= 0 {
		detected = strings.TrimSpace(detected[:idx])
	}

	if detected == "application/ogg" {
		return "audio/ogg"
	}
	if _, ok := allowedMimeExtensions[detected]; ok {
		return detected
	}

	// Only inspect binary audio/video container headers when stdlib sniff sees raw bytes,
	// preventing disguised SVG/HTML/XML documents from matching magic patterns.
	if detected == "application/octet-stream" {
		if bytes.HasPrefix(head, []byte("OggS")) {
			return "audio/ogg"
		}
		if bytes.HasPrefix(head, []byte("ID3")) || (len(head) >= 2 && head[0] == 0xFF && (head[1]&0xE0) == 0xE0) {
			return "audio/mpeg"
		}
		if len(head) >= 12 && string(head[4:8]) == "ftyp" {
			return "video/mp4"
		}
		if bytes.HasPrefix(head, []byte{0x1A, 0x45, 0xDF, 0xA3}) && bytes.Contains(head, []byte("webm")) {
			return "video/webm"
		}
	}

	return detected
}
