package media_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/media"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/storage"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/testdb"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
	apperr "github.com/cobhamdev91/cobham-quiz/backend/internal/shared/errors"
)

type memoryObjectStore struct {
	mu      sync.Mutex
	buckets map[string]bool
	objects map[string]storedObject
}

type storedObject struct {
	contentType string
	data        []byte
}

func newMemoryObjectStore() *memoryObjectStore {
	return &memoryObjectStore{
		buckets: make(map[string]bool),
		objects: make(map[string]storedObject),
	}
}

func (m *memoryObjectStore) EnsureBucket(_ context.Context, bucket string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.buckets[bucket] = true
	return nil
}

func (m *memoryObjectStore) PutObject(_ context.Context, bucket, key, contentType string, r io.Reader, _ int64) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[bucket+"/"+key] = storedObject{contentType: contentType, data: data}
	return nil
}

func (m *memoryObjectStore) GetObject(_ context.Context, bucket, key string) (io.ReadCloser, storage.ObjectInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	obj, ok := m.objects[bucket+"/"+key]
	if !ok {
		return nil, storage.ObjectInfo{}, apperr.NotFound(map[string]any{"resource": "media_object"})
	}
	return io.NopCloser(bytes.NewReader(obj.data)), storage.ObjectInfo{
		Key:         key,
		ContentType: obj.contentType,
		Size:        int64(len(obj.data)),
	}, nil
}

func (m *memoryObjectStore) DeleteObject(_ context.Context, bucket, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, bucket+"/"+key)
	return nil
}

func (m *memoryObjectStore) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.objects)
}

type stubRouteAuth struct {
	principal *contracts.Principal
}

func (s *stubRouteAuth) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.principal == nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ctx := contracts.ContextWithPrincipal(r.Context(), *s.principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *stubRouteAuth) OptionalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.principal != nil {
			r = r.WithContext(contracts.ContextWithPrincipal(r.Context(), *s.principal))
		}
		next.ServeHTTP(w, r)
	})
}

func (s *stubRouteAuth) RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

func (s *stubRouteAuth) RequireCapability(capKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := contracts.PrincipalFromContext(r.Context())
			if !ok || !p.Capabilities[capKey] {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func seedUploaderUser(t *testing.T, q *sqlcgen.Queries) uuid.UUID {
	t.Helper()
	uid := uuid.New()
	now := time.Now().UTC()
	_, err := q.CreateUser(context.Background(), sqlcgen.CreateUserParams{
		ID:           uid,
		Email:        "creator-" + uid.String()[:8] + "@example.com",
		Username:     "creator_" + uid.String()[:8],
		PasswordHash: "hash",
		Role:         contracts.RoleCreator,
		Status:       contracts.StatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	return uid
}

func assertAppErrCode(t *testing.T, err error, expectedCode string, expectedStatus int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %s, got nil", expectedCode)
	}
	var appErr *apperr.AppError
	if !apperr.As(err, &appErr) {
		t.Fatalf("expected *apperr.AppError, got %T: %v", err, err)
	}
	if appErr.Code != expectedCode || appErr.HTTPStatus != expectedStatus {
		t.Fatalf("expected %s (%d), got %s (%d)", expectedCode, expectedStatus, appErr.Code, appErr.HTTPStatus)
	}
}

func TestUpload_MagicByteAndSizeGuards(t *testing.T) {
	pool, _ := testdb.Setup(t, true)
	q := sqlcgen.New(pool)
	store := newMemoryObjectStore()
	svc := media.NewService(q, store, "cobham-media")
	uid := seedUploaderUser(t, q)
	ctx := context.Background()

	// 1. Valid PNG magic bytes -> stored cleanly & Open streams identical bytes.
	pngPayload := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), make([]byte, 32)...)
	asset, err := svc.Upload(ctx, uid, "diagram.png", bytes.NewReader(pngPayload))
	if err != nil {
		t.Fatalf("Upload PNG failed: %v", err)
	}
	if asset.ContentType != "image/png" {
		t.Fatalf("expected image/png, got %q", asset.ContentType)
	}
	if asset.URL != "/media/"+asset.ID.String() {
		t.Fatalf("unexpected media URL %q", asset.URL)
	}
	if store.Count() != 1 {
		t.Fatalf("expected 1 stored object, got %d", store.Count())
	}

	rc, opened, err := svc.Open(ctx, asset.ID)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer rc.Close()
	streamed, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(streamed, pngPayload) || opened.ContentType != "image/png" {
		t.Fatalf("streamed data mismatch: got %d bytes (%s)", len(streamed), opened.ContentType)
	}

	// 2. Spoofed SVG disguised with .png filename -> rejected with 415 ERR_MEDIA_UNSUPPORTED_TYPE.
	svgSpoof := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	_, err = svc.Upload(ctx, uid, "evil.png", bytes.NewReader(svgSpoof))
	assertAppErrCode(t, err, apperr.ErrMediaUnsupportedType, http.StatusUnsupportedMediaType)
	if store.Count() != 1 {
		t.Fatalf("rejected upload must not persist object; count=%d", store.Count())
	}

	// 3. Payload exceeding MaxUploadBytes (10 MiB) -> rejected with 413 ERR_MEDIA_TOO_LARGE.
	tooBig := bytes.Repeat([]byte{0xFF, 0xD8, 0xFF, 0xE0}, int(media.MaxUploadBytes/4)+10)
	_, err = svc.Upload(ctx, uid, "huge.jpg", bytes.NewReader(tooBig))
	assertAppErrCode(t, err, apperr.ErrMediaTooLarge, http.StatusRequestEntityTooLarge)
	if store.Count() != 1 {
		t.Fatalf("oversized upload must not persist object; count=%d", store.Count())
	}
}

func TestMediaHandler_UploadAndStream(t *testing.T) {
	pool, _ := testdb.Setup(t, true)
	q := sqlcgen.New(pool)
	store := newMemoryObjectStore()
	svc := media.NewService(q, store, "cobham-media")
	uid := seedUploaderUser(t, q)

	authStub := &stubRouteAuth{
		principal: &contracts.Principal{
			UserID: uid,
			Role:   contracts.RoleCreator,
			Status: contracts.StatusActive,
			Capabilities: map[string]bool{
				contracts.CapCreateQuiz: true,
			},
		},
	}

	r := chi.NewRouter()
	api := chi.NewRouter()
	handler := media.NewHandler(svc)
	handler.RegisterRoutes(api, r, authStub)
	r.Mount("/api/v1", api)

	// Upload multipart PNG.
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "quiz-photo.png")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	pngBytes := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDRmockpng")
	if _, err := part.Write(pngBytes); err != nil {
		t.Fatalf("part.Write: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("writer.Close: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/media/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rec.Code, rec.Body.String())
	}

	var uploadResp struct {
		Asset media.MediaAsset `json:"asset"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &uploadResp); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	if uploadResp.Asset.URL == "" || uploadResp.Asset.ContentType != "image/png" {
		t.Fatalf("unexpected upload response: %+v", uploadResp)
	}

	// Stream via GET /media/{id}.
	getReq := httptest.NewRequest(http.MethodGet, uploadResp.Asset.URL, nil)
	getRec := httptest.NewRecorder()
	r.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK streaming media, got %d", getRec.Code)
	}
	if getRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header")
	}
	if !bytes.Equal(getRec.Body.Bytes(), pngBytes) {
		t.Fatalf("streamed bytes mismatch")
	}
}
