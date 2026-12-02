package media_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/media"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/storage"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

type unitMediaRepo struct {
	assets  map[uuid.UUID]sqlcgen.MediaAsset
	failPut bool
}

func (u *unitMediaRepo) CreateMediaAsset(_ context.Context, arg sqlcgen.CreateMediaAssetParams) (sqlcgen.MediaAsset, error) {
	if u.failPut {
		return sqlcgen.MediaAsset{}, errors.New("db insert failure")
	}
	row := sqlcgen.MediaAsset{
		ID:          arg.ID,
		UploaderID:  arg.UploaderID,
		Bucket:      arg.Bucket,
		ObjectKey:   arg.ObjectKey,
		ContentType: arg.ContentType,
		SizeBytes:   arg.SizeBytes,
	}
	u.assets[row.ID] = row
	return row, nil
}

func (u *unitMediaRepo) GetMediaAssetByID(_ context.Context, id uuid.UUID) (sqlcgen.MediaAsset, error) {
	a, ok := u.assets[id]
	if !ok {
		return sqlcgen.MediaAsset{}, pgx.ErrNoRows
	}
	return a, nil
}

type unitObjectStore struct {
	blobs   map[string][]byte
	deleted int
}

func (s *unitObjectStore) EnsureBucket(context.Context, string) error { return nil }
func (s *unitObjectStore) PutObject(_ context.Context, _, key, _ string, r io.Reader, _ int64) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.blobs[key] = b
	return nil
}
func (s *unitObjectStore) GetObject(_ context.Context, _, key string) (io.ReadCloser, storage.ObjectInfo, error) {
	b, ok := s.blobs[key]
	if !ok {
		return nil, storage.ObjectInfo{}, apperr.NotFound(nil)
	}
	return io.NopCloser(bytes.NewReader(b)), storage.ObjectInfo{
		Key:         key,
		ContentType: "image/png",
		Size:        int64(len(b)),
	}, nil
}
func (s *unitObjectStore) DeleteObject(_ context.Context, _, key string) error {
	s.deleted++
	delete(s.blobs, key)
	return nil
}

func TestMediaServiceUnit_GuardsAndCompensationRollback(t *testing.T) {
	repo := &unitMediaRepo{assets: make(map[uuid.UUID]sqlcgen.MediaAsset)}
	store := &unitObjectStore{blobs: make(map[string][]byte)}
	svc := media.NewService(repo, store, "cobham-media")

	// 1. Disguised SVG payload must fail MIME sniffing.
	_, err := svc.Upload(context.Background(), uuid.New(), "bad.png", bytes.NewBufferString("<svg xmlns='http://www.w3.org/2000/svg'></svg>"))
	if appErr := apperr.FromError(err); appErr == nil || appErr.HTTPStatus != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 Unsupported Media Type for SVG, got %v", err)
	}

	// 2. Oversized payload > 10 MiB returns ERR_MEDIA_TOO_LARGE.
	tooLarge := make([]byte, media.MaxUploadBytes+10)
	_, err = svc.Upload(context.Background(), uuid.New(), "big.png", bytes.NewReader(tooLarge))
	if appErr := apperr.FromError(err); appErr == nil || appErr.Code != apperr.ErrMediaTooLarge {
		t.Fatalf("expected ERR_MEDIA_TOO_LARGE, got %v", err)
	}

	// 3. Valid PNG succeeds, and DB failure triggers compensating MinIO delete.
	validPNG := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00}
	asset, err := svc.Upload(context.Background(), uuid.New(), "ok.png", bytes.NewReader(validPNG))
	if err != nil || asset.ContentType != "image/png" {
		t.Fatalf("expected image/png upload, got %+v err=%v", asset, err)
	}

	repo.failPut = true
	if _, err := svc.Upload(context.Background(), uuid.New(), "fail.png", bytes.NewReader(validPNG)); err == nil || store.deleted != 1 {
		t.Fatalf("expected DB failure to roll back uploaded MinIO object cleanly, err=%v deleted=%d", err, store.deleted)
	}
}
