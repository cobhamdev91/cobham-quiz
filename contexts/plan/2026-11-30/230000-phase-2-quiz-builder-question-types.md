# Phase 2 — Quiz Builder & 6 MVP Question Types Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement the polymorphic backend `QuestionTypeHandler` registry for all 6 MVP question types, MinIO-backed media upload/streaming, full Quiz/Topic/Question CRUD + Publish/Duplicate/Import/Export APIs, and the Vue 3 Quiz Builder, Discover Catalog, and 6-type Question Renderer registry.

**Architecture:** Extends the Phase 1 Go Modular Monolith and Vue 3 TypeScript shell while strictly preserving sibling module decoupling (`internal/modules/*` and `src/modules/*` never import sibling modules; shared `QuestionEngine`, `EvaluationResult`, and `QuestionSettings` contracts sit in `internal/shared/contracts`). Backend exposes REST endpoints under `/api/v1/quizzes`, `/api/v1/questions`, and `/api/v1/media` (plus `/media/{id}` streaming via Nginx/Caddy); Frontend routes all calls through Pinia stores and relative `/api/v1/*` + `/media/*` URLs with self-hosted assets and localized Vietnamese UI copy.

**Tech Stack:** Go 1.27+, Chi, pgx/v5, sqlc, golang.org/x/text (Unicode NFC), minio-go/v7, Vue 3, TypeScript, Pinia, Vue Router, Tailwind CSS v4, Reka UI, lucide-vue-next, SortableJS, Vitest, PostgreSQL 16, MinIO (`cgr.dev/chainguard/minio`), Docker Compose.

**Spec:** `contexts/specs/2026-11-30/213600-cobham-quiz-platform-design.md`

## Global Constraints

- **Go Backend Stack:** Go `1.27+`, `chi`, `pgx`, `sqlc`, `golang-migrate`, `go-redis`, `golang.org/x/text/unicode/norm`, `minio-go/v7`, structured `slog`.
- **Frontend Stack:** Vue 3, TypeScript, Vite, Pinia, Vue Router, Tailwind CSS v4, Reka UI, `lucide-vue-next`, `sortablejs`, self-hosted fonts (zero external CDN calls).
- **Same-Origin Relative URLs:** Frontend MUST use relative `/api/v1/...` and `/media/...` paths and never hardcode `localhost`, backend ports, or MinIO URLs.
- **Modular Decoupling (`AGENTS.md`):** Feature modules (`internal/modules/*` and `src/modules/*`) MUST NOT import sibling internal packages directly; cross-module contracts live in `internal/shared/contracts` and `src/shared/*`.
- **i18n & Structured Errors (`AGENTS.md`):** Backend returns structured error codes + metadata (`code`, `params`); Vue 3 frontend translates all error codes and UI copy in `src/shared/i18n/vi.ts`.
- **Contract Documentation (`AGENTS.md`):** GoDoc on exported Go symbols; JSDoc on exported TypeScript symbols; `backend/api/openapi.yaml` remains the REST contract SSOT.
- **Zero Answer Leakage (`Spec §2`):** Public quiz reads and `BuildPublicPayload` MUST strip `answer_schema` and correct-answer indicators prior to authorized reveal.

## Review Focus

- **Zero Answer Leakage on Public Quiz & Export Boundaries:** `BuildPublicPayload` and public `GET /quizzes/{id}` MUST strip all `answer_schema` fields (`correctOptionId`, `correctOptionIds`, `correctBool`, `acceptedAnswers`, `pairs`), while `GET /quizzes/{id}/export` and `?view=editor` MUST return `403 ERR_FORBIDDEN` for non-owners/non-admins even on `public` quizzes. *(Pinned in Task 1, Task 2 & Task 5)*
- **Magic-Byte MIME & Size Enforcement on Media Upload:** `POST /media/upload` MUST inspect actual file bytes (`http.DetectContentType`), reject `image/svg+xml`/HTML/executables regardless of filename extension, and reject payloads exceeding the configured byte cap (`ERR_MEDIA_TOO_LARGE`, `ERR_MEDIA_UNSUPPORTED_TYPE`) before writing to MinIO. *(Pinned in Task 3)*
- **Vietnamese Unicode NFC Normalization & Partial-Credit Clamping:** `short_answer` and `fill_blank` MUST normalize NFD and NFC Vietnamese input equivalently, and `multiple_choice` partial credit with wrong selections MUST clamp to `[0.0, 1.0]`. *(Pinned in Task 1 & Task 2)*
- **Publish Gate & Clone Permission Enforcement:** `POST /quizzes/{id}/publish` MUST fail when a quiz has 0 active questions or invalid definitions, and `POST /quizzes/{id}/duplicate` MUST return `403` when cloning another creator's `public` quiz with `allow_clone=false` or any `private` quiz. *(Pinned in Task 4)*
- **Atomic JSON Import & Soft-Deleted Question Exclusion:** `POST /quizzes/import` MUST roll back the entire quiz/topics/questions transaction if any single question fails validation, and soft-deleted questions (`deleted_at IS NOT NULL`) MUST never appear in quiz payloads, exports, reorders, or publish counts. *(Pinned in Task 4 & Task 5)*

---

## File Structure Map

- **Backend Shared & Errors:**
  - Modify: `backend/internal/shared/errors/errors.go`, `backend/internal/shared/contracts/contracts.go`
- **Backend Platform Storage:**
  - Create: `backend/internal/platform/storage/minio.go`, `backend/internal/platform/storage/minio_test.go`
- **Backend Feature Modules:**
  - Create: `backend/internal/modules/question/{types.go,normalize.go,registry.go,single_choice.go,multiple_choice.go,true_false.go,short_answer.go,fill_blank.go,matching.go,registry_test.go}`
  - Create: `backend/internal/modules/media/{types.go,service.go,handler.go,service_test.go}`
  - Create: `backend/internal/modules/quiz/{types.go,service.go,importer.go,handler.go,service_test.go,handler_test.go}`
- **Backend SQL, Wiring & OpenAPI:**
  - Create: `backend/queries/quiz.sql`, `backend/queries/media.sql` (and regenerate `backend/internal/platform/database/sqlcgen`)
  - Modify: `backend/cmd/server/main.go`, `backend/cmd/server/server_integration_test.go`, `backend/api/openapi.yaml`
- **Frontend Shared, Stores & Router:**
  - Modify: `frontend/package.json` (add `sortablejs`, `@types/sortablejs`), `frontend/src/shared/types/api.ts`, `frontend/src/shared/i18n/vi.ts`, `frontend/src/app/router/index.ts`
  - Create: `frontend/src/shared/stores/quizStore.ts`, `frontend/src/shared/stores/quizStore.spec.ts`
- **Frontend Modules:**
  - Modify: `frontend/src/modules/dashboard/HomeView.vue`
  - Create: `frontend/src/modules/question/{QuestionRenderer,SingleChoiceRenderer,MultipleChoiceRenderer,TrueFalseRenderer,ShortAnswerRenderer,FillBlankRenderer,MatchingRenderer}.vue`, `frontend/src/modules/question/QuestionRenderer.spec.ts`
  - Create: `frontend/src/modules/quiz/{QuizBuilderView,TopicManagerPanel,QuestionListSidebar,QuestionEditorForm,MediaUploader,QuizImportExportModal,QuizPreviewModal}.vue`, `frontend/src/modules/quiz/QuizBuilderView.spec.ts`

---

### Task 1: Shared Question Engine Contracts, Registry & Choice/Boolean Handlers

**Files:**
- Modify: `backend/internal/shared/errors/errors.go`
- Modify: `backend/internal/shared/contracts/contracts.go`
- Create: `backend/internal/modules/question/{types.go,registry.go,single_choice.go,multiple_choice.go,true_false.go}`
- Test: `backend/internal/modules/question/choice_boolean_test.go`

**Interfaces:**
- Produces in `contracts`:
  - `QuestionTypeSingleChoice`, `QuestionTypeMultipleChoice`, `QuestionTypeTrueFalse`, `QuestionTypeShortAnswer`, `QuestionTypeFillBlank`, `QuestionTypeMatching`
  - `QuestionSettings{Difficulty string, BasePoints int, TimeLimit int, PartialCredit bool}`
  - `EvaluationResult{IsCorrect bool, CorrectnessRatio float64, CanonicalKey string, Feedback map[string]any}`
  - `QuestionEngine` interface (`ValidateDefinition(qType string, content, answerSchema json.RawMessage) error`, `BuildPublicPayload(qType string, content json.RawMessage, shuffleSeed int64, shuffleOptions bool) (json.RawMessage, error)`, `Evaluate(qType string, answerSchema json.RawMessage, settings QuestionSettings, submission json.RawMessage) (EvaluationResult, error)`, `CanonicalKey(qType string, submission json.RawMessage) (string, error)`)
- Produces in `question`:
  - `question.QuestionTypeHandler` (`Type()`, `ValidateDefinition()`, `BuildPublicPayload()`, `Evaluate()`, `CanonicalKey()`)
  - `question.Registry` implementing `contracts.QuestionEngine`
  - `question.NewDefaultRegistry() *Registry`

- [ ] **Step 1: Add Phase 2 error codes (`ErrQuestionInvalid`, `ErrQuizNotPublishable`, `ErrQuizCloneDisabled`, `ErrMediaTooLarge`, `ErrMediaUnsupportedType`) to `errors.go` and `QuestionEngine` contracts to `contracts.go`**
  Add GoDoc comments on every new exported constant, struct, and interface method.

- [ ] **Step 2: Write failing tests in `backend/internal/modules/question/choice_boolean_test.go`**
  - `TestSingleChoiceHandler`: validates definition (rejects `< 2` options, duplicate option IDs, missing `correctOptionId`), verifies `BuildPublicPayload` shuffles options deterministically by `shuffleSeed` while preserving IDs and never containing `correctOptionId` in serialized output, grades exact match, and checks `CanonicalKey`.
  - `TestMultipleChoiceHandler`: tests `partialCredit=false` (exact set match only), `partialCredit=true` (`(2 correct - 1 wrong) / 2 == 0.5`, and `(1 correct - 2 wrong) / 2` clamped to `0.0`), and unordered `CanonicalKey` normalization (`["b","a"]` == `["a","b"]`).
  - `TestTrueFalseHandler`: validates boolean schema and grades `true`/`false` submissions.

- [ ] **Step 3: Run tests to verify failure**
  Run: `cd backend && go test ./internal/modules/question/...` -> Expected: FAIL (`Registry` and handlers undefined).

- [ ] **Step 4: Implement `types.go`, `registry.go`, `single_choice.go`, `multiple_choice.go`, `true_false.go`**
  Use `math/rand/v2.NewPCG` seeded deterministically from `shuffleSeed` for option permutation so replay/reconnect payloads stay consistent. Return structured `*apperr.AppError` (`ErrQuestionInvalid`) with `field`/`reason` params on schema errors.

- [ ] **Step 5: Run tests to verify pass and commit**
  Run: `cd backend && go test -count=1 ./internal/modules/question/... ./internal/shared/... -v` -> Expected: PASS.
  ```bash
  git add backend/internal/shared backend/internal/modules/question
  git commit -m "feat(question): add QuestionEngine contracts, registry, and choice/boolean handlers"
  ```

---

### Task 2: Unicode NFC Normalizer & `short_answer`, `fill_blank`, `matching` Handlers

**Files:**
- Create: `backend/internal/modules/question/{normalize.go,short_answer.go,fill_blank.go,matching.go}`
- Modify: `backend/internal/modules/question/registry.go` (register `short_answer`, `fill_blank`, `matching` in `NewDefaultRegistry`)
- Test: `backend/internal/modules/question/text_matching_test.go`

**Interfaces:**
- Consumes: `golang.org/x/text/unicode/norm`, `question.QuestionTypeHandler`, `question.Registry`
- Produces: Complete 6-type `question.NewDefaultRegistry()` covering `single_choice`, `multiple_choice`, `true_false`, `short_answer`, `fill_blank`, `matching`.

- [ ] **Step 1: Write failing tests in `backend/internal/modules/question/text_matching_test.go`**
  - `TestShortAnswerHandler_UnicodeNFC`: submits NFD-decomposed Vietnamese (`"Toa\u0301n ho\u0323c"`) against NFC-composed `acceptedAnswers` (`["Toán học"]`) with `trimWhitespace=true, caseSensitive=false` -> asserts `IsCorrect == true` and identical `CanonicalKey`; tests `matchMode: "contains"` vs `"exact"`.
  - `TestFillBlankHandler_PlaceholdersAndPartialCredit`: validates `{{blank_1}}` & `{{blank_2}}` match `answer.blanks`, verifies `BuildPublicPayload` returns segments/blank metadata without `acceptedAnswers`, and evaluates 1/2 correct blanks -> `CorrectnessRatio == 0.5` when `partialCredit=true`, `0.0` when `false`.
  - `TestMatchingHandler_DistractorsAndShuffle`: validates `len(leftItems) <= len(rightItems)` (3 left, 4 right including distractor), verifies `BuildPublicPayload` shuffles `rightItems` deterministically without leaking `pairs`, and grades `partialCredit=true` (`2/3`) vs `false` (`0`).

- [ ] **Step 2: Run tests to verify failure**
  Run: `cd backend && go test ./internal/modules/question/...` -> Expected: FAIL.

- [ ] **Step 3: Implement `normalize.go`, `short_answer.go`, `fill_blank.go`, `matching.go` and register all 6 in `registry.go`**
  Ensure `normalizeText(raw string, trim, caseSensitive bool) string` applies `norm.NFC.String`, optional `strings.TrimSpace`, whitespace collapsing, and `strings.ToLower`.

- [ ] **Step 4: Run tests to verify pass and commit**
  Run: `cd backend && go test -count=1 ./internal/modules/question/... -v` -> Expected: PASS.
  ```bash
  git add backend/internal/modules/question backend/go.mod backend/go.sum
  git commit -m "feat(question): add NFC normalizer, short_answer, fill_blank, and matching handlers"
  ```

---

### Task 3: MinIO Storage Platform & `media` Upload/Streaming Module

**Files:**
- Create: `backend/internal/platform/storage/minio.go`
- Create: `backend/queries/media.sql` (and regenerate `sqlcgen`)
- Create: `backend/internal/modules/media/{types.go,service.go,handler.go}`
- Test: `backend/internal/platform/storage/minio_test.go`, `backend/internal/modules/media/service_test.go`

**Interfaces:**
- Consumes: `config.Config`, `*sqlcgen.Queries`, `contracts.RouteAuth`
- Produces:
  - `storage.ObjectStore` interface (`PutObject`, `GetObject`, `DeleteObject`, `EnsureBucket`) + `storage.MinIOStore`
  - `media.Service` (`Upload(ctx, uploaderID, filename, r io.Reader, declaredSize int64)`, `Open(ctx, mediaID uuid.UUID)`)
  - `media.Handler.RegisterRoutes(api chi.Router, root chi.Router, mw contracts.RouteAuth)` mounting `POST /api/v1/media/upload` (auth + `can_create_quiz` capability) and `GET /media/{id}` + `GET /api/v1/media/{id}`.

- [ ] **Step 1: Add `backend/queries/media.sql` (`CreateMediaAsset`, `GetMediaAssetByID`) and regenerate `sqlc`**
  Run: `cd backend && go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate`

- [ ] **Step 2: Write failing tests in `storage/minio_test.go` and `media/service_test.go`**
  - `TestUpload_MagicByteAndSizeGuards` (using an in-memory `ObjectStore` fake + `testdb.Setup`):
    - Uploads valid PNG magic bytes -> creates `media_assets` row, returns `/media/{id}`, and `Open()` streams identical bytes + `image/png`.
    - Uploads `<svg><script>alert(1)</script></svg>` named `evil.png` -> rejected with `415 ERR_MEDIA_UNSUPPORTED_TYPE` (never persisted to `ObjectStore` or DB).
    - Uploads payload exceeding `MaxUploadBytes` (`10 MiB`) -> rejected with `413 ERR_MEDIA_TOO_LARGE`.

- [ ] **Step 3: Run tests to verify failure**
  Run: `cd backend && go test ./internal/platform/storage/... ./internal/modules/media/...` -> Expected: FAIL.

- [ ] **Step 4: Implement `storage/minio.go` and `media/{types.go,service.go,handler.go}`**
  Read bounded `io.LimitReader(r, maxBytes+1)` into buffer/sniff first 512 bytes via `http.DetectContentType`; allow only `image/png`, `image/jpeg`, `image/webp`, `image/gif`, `audio/mpeg`, `audio/ogg`, `video/mp4`, `video/webm`. Set `X-Content-Type-Options: nosniff` and `Cache-Control: public, max-age=86400` on `GET /media/{id}`.

- [ ] **Step 5: Run tests to verify pass and commit**
  Run: `cd backend && TEST_DATABASE_URL=... go test -count=1 ./internal/platform/storage/... ./internal/modules/media/... -v` -> Expected: PASS.
  ```bash
  git add backend/queries/media.sql backend/internal/platform/database/sqlcgen backend/internal/platform/storage backend/internal/modules/media backend/go.mod backend/go.sum
  git commit -m "feat(media): add MinIO S3 storage client and magic-byte-validated media upload/stream"
  ```

---

### Task 4: `sqlc` Quiz Queries & Backend `quiz` CRUD, Publish & Duplicate Service

**Files:**
- Create: `backend/queries/quiz.sql` (and regenerate `sqlcgen`)
- Create: `backend/internal/modules/quiz/{types.go,service.go}`
- Test: `backend/internal/modules/quiz/service_test.go`

**Interfaces:**
- Consumes: `*pgxpool.Pool`, `*sqlcgen.Queries`, `contracts.QuestionEngine`, `clock.Clock`
- Produces:
  - `quiz.Service` (`ListQuizzes`, `GetQuizPublic`, `GetQuizForEditor`, `CreateQuiz`, `UpdateQuiz`, `DeleteQuiz`, `PublishQuiz`, `DuplicateQuiz`, `CreateTopic`, `UpdateTopic`, `DeleteTopic`, `CreateQuestion`, `UpdateQuestion`, `DeleteQuestion`, `ReorderQuestions`, `EvaluatePreview`)

- [ ] **Step 1: Write `backend/queries/quiz.sql` and run `sqlc generate`**
  Include queries for filtered quiz listing (`category` slug, `tag` JSONB containment, `search`, `owner_id`, `visibility`, `status`), quiz/topic/question CRUD (filtering `deleted_at IS NULL`), soft-delete (`SET deleted_at = $2`), reorder, and transactional duplication.

- [ ] **Step 2: Write failing tests in `backend/internal/modules/quiz/service_test.go`**
  - `TestPublishQuiz_RequiresValidQuestions`: publishing a draft quiz with 0 active questions returns `400 ERR_QUIZ_NOT_PUBLISHABLE`; adding 1 valid question allows publish (`status == "published"`), and soft-deleting that question prevents re-publish.
  - `TestDuplicateQuiz_VisibilityAndAllowClone`: cloning another creator's `public`+`published` quiz with `allow_clone=true` copies quiz + topics + non-deleted questions into caller's `draft`; cloning when `allow_clone=false` or `private` returns `403 ERR_QUIZ_CLONE_DISABLED` / `ERR_FORBIDDEN` (while `admin` can clone/moderate any).
  - `TestGetQuizPublic_NeverLeaksAnswers`: asserts `GetQuizPublic` on seeded TTTDQT or newly created multi-type quiz returns stripped payloads with zero `answer_schema` keys, while `GetQuizForEditor` rejects non-owners with `403 ERR_FORBIDDEN`.
  - `TestQuizSoftDeleteAndReorder`: soft-deletes a question (`deleted_at` set), reorders remaining questions, and asserts deleted question does not appear in list, publish count, or duplicate.

- [ ] **Step 3: Run tests to verify failure**
  Run: `cd backend && go test ./internal/modules/quiz/...` -> Expected: FAIL.

- [ ] **Step 4: Implement `quiz/types.go` and `quiz/service.go`**
  Validate every question on `CreateQuestion` and `UpdateQuestion` via `contracts.QuestionEngine.ValidateDefinition`. Generate unique URL-safe slugs on create/duplicate with collision retry suffix.

- [ ] **Step 5: Run tests to verify pass and commit**
  Run: `cd backend && TEST_DATABASE_URL=... go test -count=1 ./internal/modules/quiz/... -v` -> Expected: PASS.
  ```bash
  git add backend/queries/quiz.sql backend/internal/platform/database/sqlcgen backend/internal/modules/quiz
  git commit -m "feat(quiz): add quiz, topic, and question CRUD, publish gates, and cloning service"
  ```

---

### Task 5: Quiz JSON Import/Export, HTTP Handler & Go Server Wiring

**Files:**
- Create: `backend/internal/modules/quiz/{importer.go,handler.go}`
- Modify: `backend/cmd/server/main.go` (wire `storage.MinIOStore`, `question.NewDefaultRegistry()`, `media.Service`, `quiz.Service`, mount `/api/v1` routes + root `/media/{id}`)
- Modify: `backend/internal/modules/auth/middleware.go` / `contracts.go` if `OptionalAuth` + `RequireCapability` are needed on `contracts.RouteAuth`
- Test: `backend/internal/modules/quiz/handler_test.go`, `backend/cmd/server/server_integration_test.go`

**Interfaces:**
- Consumes: `contracts.RouteAuth` (`RequireAuth`, `OptionalAuth`, `RequireRole`, `RequireCapability`), `quiz.Service`, `media.Handler`
- Produces:
  - `quiz.Service.ImportJSON(ctx, ownerID, rawJSON)` and `quiz.Service.ExportJSON(ctx, actor, quizID)`
  - `quiz.Handler.RegisterRoutes(r chi.Router, mw contracts.RouteAuth)` mounting:
    - `GET /quizzes`, `POST /quizzes`, `POST /quizzes/import`
    - `GET /quizzes/{id}`, `PATCH /quizzes/{id}`, `DELETE /quizzes/{id}`
    - `POST /quizzes/{id}/publish`, `POST /quizzes/{id}/duplicate`, `GET /quizzes/{id}/export`, `POST /quizzes/{id}/preview-evaluate`
    - `POST /quizzes/{id}/topics`, `PATCH /quizzes/{id}/topics/{topicId}`, `DELETE /quizzes/{id}/topics/{topicId}`
    - `POST /quizzes/{id}/questions`, `PUT /quizzes/{id}/questions/reorder`, `PATCH /questions/{id}`, `DELETE /questions/{id}`

- [ ] **Step 1: Extend `contracts.RouteAuth` cleanly with `OptionalAuth` and `RequireCapability` (already implemented by `*auth.Middleware`)**

- [ ] **Step 2: Write failing tests in `quiz/handler_test.go` and `cmd/server/server_integration_test.go`**
  - `TestImportQuiz_AtomicRollbackOnInvalidQuestion`: submits JSON payload containing 2 valid questions (`single_choice`, `fill_blank`) and 1 invalid `matching` question -> asserts `400 ERR_QUESTION_INVALID` and zero quizzes/topics/questions inserted in DB.
  - `TestImportAndExport_RoundtripAndOwnerOnly`: imports a valid multi-type quiz, verifies non-owner receives `403 ERR_FORBIDDEN` on `GET /api/v1/quizzes/{id}/export` and `GET /api/v1/quizzes/{id}?view=editor`, while owner exports full JSON including `answer_schema`.
  - `TestQuizRoutes_CapabilityPolicyLiveEnforcement`: verifies `player` with `can_create_quiz=false` gets `403 ERR_FORBIDDEN` on `POST /api/v1/quizzes`; Admin flips `role_capabilities.player.can_create_quiz=true` -> `player` immediately succeeds creating, publishing, and evaluating preview on a quiz, and `GET /media/{id}` streams uploaded PNG bytes.

- [ ] **Step 3: Run tests to verify failure**
  Run: `cd backend && go test ./internal/modules/quiz/... ./cmd/server/...` -> Expected: FAIL.

- [ ] **Step 4: Implement `quiz/importer.go`, `quiz/handler.go`, and wire `media` + `quiz` + `question` in `cmd/server/main.go`**
  Support importing both Cobham v1 export schema (`topics`, `questions[{type, content, answer, settings, explanation}]`) and legacy `src/data/questions.json` schema (`courseTitle`, `courseCode`, `questions[{question, options, correctIndex}]`). Gracefully handle MinIO connection fallback/warning in unit test environments when `storage` is injected vs `serve`.

- [ ] **Step 5: Run full backend suite and commit**
  Run: `cd backend && go vet ./... && TEST_DATABASE_URL=... TEST_REDIS_URL=... go test -count=1 ./... -v` -> Expected: PASS.
  ```bash
  git add backend/internal/shared/contracts backend/internal/modules/quiz backend/cmd/server
  git commit -m "feat(quiz-api): add JSON import/export, preview evaluation, and full server wiring"
  ```

---

### Task 6: Frontend Quiz Types, Vietnamese i18n, `quizStore` & Live Discover Catalog on `HomeView`

**Files:**
- Modify: `frontend/src/shared/types/api.ts`, `frontend/src/shared/i18n/vi.ts`, `frontend/src/modules/dashboard/HomeView.vue`
- Create: `frontend/src/shared/stores/quizStore.ts`, `frontend/src/shared/stores/quizStore.spec.ts`

**Interfaces:**
- Consumes: `/api/v1/quizzes`, `/api/v1/quizzes/{id}`, `/api/v1/quizzes/{id}/duplicate`, `/api/v1/quizzes/import`, `/api/v1/media/upload`
- Produces: Typed `QuestionType`, `QuestionContent` unions for all 6 MVP types, `QuizSummary`, `QuizDetail`, `TopicItem`, `QuestionItem`, and `useQuizStore()`.

- [ ] **Step 1: Write failing tests in `frontend/src/shared/stores/quizStore.spec.ts`**
  - Verifies `fetchQuizzes({ category: 'study', search: 'FTS702047' })` calls `/api/v1/quizzes?category=study&search=FTS702047` and populates `quizzes`.
  - Verifies `uploadMedia(file)` sends `FormData` to `/api/v1/media/upload` using relative path and Bearer header (not `JSON.stringify`) and returns relative `/media/{id}` URL.
  - Verifies `importQuiz(json)` translates backend `ERR_QUESTION_INVALID` via `t()`.

- [ ] **Step 2: Run test to verify failure**
  Run: `cd frontend && bun run test` -> Expected: FAIL.

- [ ] **Step 3: Add Phase 2 types & i18n keys (`vi.ts`), extend `apiClient.postFormData` in `client.ts`, implement `quizStore.ts`, and wire live Discover filters + quiz cards on `HomeView.vue`**
  Include JSDoc on all exported interfaces, functions, and `useQuizStore()`. Update `HomeView.vue` to show live quizzes from `quizStore.quizzes` with category filter pills, search input, "Bộ đề của tôi" tab for signed-in users, "Tạo bộ đề mới" CTA (`can_create_quiz`), "Nhân bản", and "Chỉnh sửa" links.

- [ ] **Step 4: Run Vitest + build and commit**
  Run: `cd frontend && bun run test && bun run build` -> Expected: PASS.
  ```bash
  git add frontend/src/shared frontend/src/modules/dashboard
  git commit -m "feat(frontend): add quizStore, 6-type contracts, i18n copy, and live catalog discovery"
  ```

---

### Task 7: Vue 6-Type `QuestionRenderer` Registry

**Files:**
- Create: `frontend/src/modules/question/{QuestionRenderer,SingleChoiceRenderer,MultipleChoiceRenderer,TrueFalseRenderer,ShortAnswerRenderer,FillBlankRenderer,MatchingRenderer}.vue`
- Test: `frontend/src/modules/question/QuestionRenderer.spec.ts`

**Interfaces:**
- Consumes: `QuestionItem`, `QuestionSubmission`, `EvaluationResult` from `@/shared/types/api`, `t()` from `@/shared/i18n/vi`
- Produces: Reusable `QuestionRenderer.vue` (`props: { question, modelValue, disabled?, result? }`, `emits: ['update:modelValue']`) ready for both Quiz Preview (Phase 2) and Game Arena (Phases 3–4).

- [ ] **Step 1: Write failing component tests in `frontend/src/modules/question/QuestionRenderer.spec.ts`**
  - Renders each of the 6 types (`single_choice`, `multiple_choice`, `true_false`, `short_answer`, `fill_blank`, `matching`) via `QuestionRenderer.vue`.
  - Verifies interactive emission of canonical submission shapes:
    - `single_choice`: `{ selectedOptionId: "b" }`
    - `multiple_choice`: `{ selectedOptionIds: ["a", "c"] }`
    - `true_false`: `{ value: true }`
    - `short_answer`: `{ text: "Tỷ giá giao ngay" }`
    - `fill_blank`: `{ blanks: { blank_1: "Spot", blank_2: "Forward" } }`
    - `matching`: `{ pairs: [{ leftId: "l1", rightId: "r2" }] }`
  - Verifies `disabled=true` prevents mutating selections and `result` displays localized feedback styling without relying on color alone (uses Lucide `CheckCircle2`/`XCircle` icons).

- [ ] **Step 2: Run test to verify failure**
  Run: `cd frontend && bun run test` -> Expected: FAIL.

- [ ] **Step 3: Implement `QuestionRenderer.vue` and all 6 renderer components**
  Ensure accessible `<label>`/`fieldset`/`aria-pressed` bindings, `>= 44px` touch targets, relative `/media/...` image display when `mediaId` is present, and clean keyboard-accessible click-to-pair UX for `MatchingRenderer.vue` (works equally well on desktop and mobile touchscreens without fragile pointer-only drag).

- [ ] **Step 4: Run Vitest + build and commit**
  Run: `cd frontend && bun run test && bun run build` -> Expected: PASS.
  ```bash
  git add frontend/src/modules/question
  git commit -m "feat(question-ui): implement 6-type Vue QuestionRenderer registry"
  ```

---

### Task 8: Quiz Builder UI, Topic Manager, Drag-to-Reorder & Media Uploader

**Files:**
- Modify: `frontend/package.json` (add `sortablejs`, `@types/sortablejs`), `frontend/src/app/router/index.ts` (mount `/quizzes/new` and `/quizzes/:id/edit` with `meta: { requiresAuth: true, capability: 'can_create_quiz' }`)
- Create: `frontend/src/modules/quiz/{QuizBuilderView,TopicManagerPanel,QuestionListSidebar,QuestionEditorForm,MediaUploader}.vue`
- Test: `frontend/src/modules/quiz/QuizBuilderView.spec.ts`, modify `frontend/src/app/router/router.spec.ts`

**Interfaces:**
- Consumes: `useQuizStore()`, `useSystemStore()`, `useAuthStore()`, `/api/v1/quizzes/*`, `/api/v1/media/upload`
- Produces: `/quizzes/new` and `/quizzes/:id/edit` Builder workspace supporting category/tags, visibility/allowClone, default `SessionRules`, topics CRUD, SortableJS drag-to-reorder + accessible move-up/down buttons, all 6 question editor schemas, and image upload.

- [ ] **Step 1: Install `sortablejs` + `@types/sortablejs` in `frontend/` and add failing tests in `QuizBuilderView.spec.ts` and `router.spec.ts`**
  - `router.spec.ts`: blocks `player` without `can_create_quiz` from `/quizzes/new`, allows `creator` (or `player` when capability enabled).
  - `QuizBuilderView.spec.ts`:
    - Creates a new quiz draft (`POST /api/v1/quizzes`), adds a topic (`POST /api/v1/quizzes/{id}/topics`), switches question editor type across `single_choice`, `fill_blank`, and `matching`, saves questions (`POST /api/v1/quizzes/{id}/questions`), reorders questions (`PUT /api/v1/quizzes/{id}/questions/reorder`), and publishes (`POST /api/v1/quizzes/{id}/publish`).

- [ ] **Step 2: Run test to verify failure**
  Run: `cd frontend && bun run test` -> Expected: FAIL.

- [ ] **Step 3: Implement `QuizBuilderView.vue` and sub-panels, plus mount routes in `router/index.ts`**
  Keep leaf components free of raw `fetch` calls (route all API calls through `useQuizStore()`). Validate `fill_blank` `{{blank_1}}` placeholder sync cleanly in `QuestionEditorForm.vue` so creators can auto-detect blanks from text.

- [ ] **Step 4: Run Vitest + build and commit**
  Run: `cd frontend && bun run test && bun run build` -> Expected: PASS.
  ```bash
  git add frontend/package.json frontend/bun.lock frontend/src/app/router frontend/src/modules/quiz
  git commit -m "feat(quiz-builder): add Quiz Builder UI, topic manager, SortableJS reorder, and media uploader"
  ```

---

### Task 9: JSON Import/Export Modal, Interactive Preview Modal, OpenAPI SSOT & Docker Compose E2E

**Files:**
- Create: `frontend/src/modules/quiz/{QuizImportExportModal,QuizPreviewModal}.vue`
- Modify: `frontend/src/modules/quiz/QuizBuilderView.vue`, `frontend/src/modules/dashboard/HomeView.vue`
- Modify: `backend/api/openapi.yaml` (document all Phase 2 `/quizzes/*`, `/questions/*`, `/media/*` endpoints and 6-type JSON schemas)
- Test: `frontend/src/modules/quiz/QuizBuilderModals.spec.ts`

**Interfaces:**
- Consumes: `QuestionRenderer.vue`, `useQuizStore()`, `/api/v1/quizzes/{import,:id/export,:id/preview-evaluate}`
- Produces: Complete Phase 2 Builder modals, updated authoritative `backend/api/openapi.yaml`, and full-stack Docker verification.

- [ ] **Step 1: Write failing tests in `frontend/src/modules/quiz/QuizBuilderModals.spec.ts`**
  - `QuizImportExportModal`: validates pasting/uploading JSON calls `quizStore.importQuiz()` and triggers file download on export (`GET /api/v1/quizzes/{id}/export`).
  - `QuizPreviewModal`: renders questions through `QuestionRenderer.vue`, submits answer to `POST /api/v1/quizzes/{id}/preview-evaluate`, and displays server evaluation feedback (`isCorrect`, `correctnessRatio`).

- [ ] **Step 2: Run test to verify failure**
  Run: `cd frontend && bun run test` -> Expected: FAIL.

- [ ] **Step 3: Implement `QuizImportExportModal.vue`, `QuizPreviewModal.vue`, wire triggers in `QuizBuilderView.vue` & `HomeView.vue`, and update `backend/api/openapi.yaml`**

- [ ] **Step 4: Run full unit/integration tests, frontend build, and Docker Compose LAN E2E smoke test**
  Run:
  ```bash
  cd backend && go vet ./... && TEST_DATABASE_URL=... TEST_REDIS_URL=... go test -count=1 ./...
  cd frontend && bun run test && bun run build
  ./scripts/start-lan.sh --detached
  docker compose exec backend /app/server migrate up
  docker compose exec backend /app/server seed
  docker compose exec backend /app/server bootstrap-admin
  ```
  Verify via `curl`:
  - `GET http://localhost/api/v1/quizzes?category=study` -> returns seeded `FTS702047` quiz (120 questions) without `answer_schema`
  - `GET http://localhost/api/v1/quizzes/{tttdqtId}/export` as non-admin player -> `403 ERR_FORBIDDEN`; as admin -> `200 OK`
  - `POST http://localhost/api/v1/media/upload` (valid PNG as creator/admin) -> `201 Created`, `GET http://localhost/media/{id}` -> `200 OK` (`image/png`)
  - `POST http://localhost/api/v1/quizzes` + `POST /quizzes/{id}/questions` (all 6 types) + `POST /quizzes/{id}/publish` -> `200 OK`
  - `GET http://localhost/quizzes/new` -> serves Vue SPA cleanly.

- [ ] **Step 5: Commit**
  ```bash
  git add frontend backend/api/openapi.yaml
  git commit -m "feat(phase-2): complete quiz import/export, live preview, OpenAPI SSOT, and E2E verification"
  ```

---

## Self-Review

1. **Spec Coverage (Phase 2 Scope — §7.2, §9, §10, §11):**
   - `QuestionTypeHandler` registry + 6 MVP types (`single_choice`, `multiple_choice`, `true_false`, `short_answer`, `fill_blank`, `matching`) + partial credit + NFC normalization -> Tasks 1 & 2.
   - MinIO S3 storage + `/media/upload` + `/media/*` proxy streaming -> Task 3.
   - Quiz/Topic/Question CRUD, `visibility`, `allow_clone`, `publish`, `duplicate`, `import`/`export`, `deleted_at` soft-delete -> Tasks 4 & 5.
   - Live Discover filters (`category`, `tag`, `search`) on HomeView -> Task 6.
   - Vue 6-type `QuestionRenderer` registry -> Task 7.
   - Quiz Builder (`/quizzes/new`, `/quizzes/:id/edit`), topic manager, SortableJS reorder, media uploader, JSON import/export, interactive Preview modal -> Tasks 8 & 9.
   - OpenAPI SSOT updates -> Task 9.
2. **Type & Interface Consistency:** `contracts.QuestionEngine`, `contracts.QuestionSettings`, `contracts.EvaluationResult`, `contracts.RouteAuth` (`RequireAuth`, `OptionalAuth`, `RequireRole`, `RequireCapability`), `useQuizStore()`, and `/api/v1/quizzes/*`, `/api/v1/questions/*`, `/api/v1/media/*` align consistently across Tasks 1–9 and build directly on Phase 1's `sqlc` schema (`quizzes`, `quiz_topics`, `questions`, `media_assets`).
3. **Review Focus Coverage:** All 5 failure modes in Review Focus are pinned explicitly in Tasks 1, 2, 3, 4, and 5.
4. **Proportion:** Concise file maps, explicit interface signatures, and clear TDD steps without writing raw implementation bodies in the plan.

