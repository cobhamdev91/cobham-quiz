# Wave 1 Engineering Standards Refactor & 5-Layout Cyber Arcade Grid Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans (or superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Eliminate `AGENTS.md` (§0–§10) structural, tooling, SSOT, modularity, security, and test-noise debt across `cobham-quiz`, and rebuild the entire Vue UI using `cobham-toolkit-OD`'s **Option A (`16-Bit Cyber Arcade Grid`)** tokens across a 5-Layout architecture (`Public`, `Dashboard`, `3-Pane Builder`, `Fullscreen Gameplay`, `Admin`/`Auth`) backed strictly by existing Wave 1 APIs.

**Architecture:** Harden backend primitives (`contracts`, `security`, `httpx`, `quizplay`, `question`, `config`) and split bloated services (`room`, `game`, `quiz`) into single-responsibility files behind narrow ports without SQL migrations, while synchronizing `openapi.yaml` on `409`/signal/preset/seed edges. On the frontend, replace `gba-theme.css` + 730 raw hex literals with semantic `--cb-*` tokens, split `shared/types/api.ts`, consolidate shared primitives (`reka-ui` `CyberModal`, declarative `QrMatrixSvg`, `QuestionRenderer`, `runAsync`), decompose views into focused components/composables, and wire all 15 routes across 5 responsive layouts.

**Tech Stack:** Go 1.27 (chi, pgx/v5, go-redis/v9, gorilla/websocket, MinIO), PostgreSQL 16, Redis 7, Nginx, OpenAPI YAML, Vue 3.5 + TypeScript + Pinia + Vue Router 4 + Tailwind CSS v4 + Reka UI + Lucide + ESLint/Vitest.

**Spec:** [210700-cyber-grid-refactor-and-5layout-design.md](../../specs/2026-12-02/210700-cyber-grid-refactor-and-5layout-design.md)

## Global Constraints
- Zero SQL migrations and zero Wave 2 tables/endpoints (`XP`, `Achievements`, `Global Leaderboard`, `Challenges`, `Friends`, `Covers`, `Ratings`).
- Keep all existing routes functional (`/`, `/rooms`, `/rooms/:code`, `/play/:quizId`, `/sessions/:id`, `/sessions/:id/result`, `/quizzes/new`, `/quizzes/:id/edit`, `/history`, `/admin`, `/login`, `/register`, `/guest`) alongside `/explore`, `/quizzes/:id`, `/join`, `/library`, and catch-all `/:pathMatch(.*)*`.
- Design aesthetic strictly **Option A (`16-Bit Cyber Arcade Grid`)**: Obsidian/Deep Slate (`#080d17`, `#0e1626`, `#132038`, `#111c30`, `#172742`), `8px` cyan pixel grid, `0px` sharp corners, `2px` steel double-bevel frames (`#33507a` / `#5b82b8` / `#04070e`), semantic accents (`#34f59a`, `#38bdf8`, `#fbbf24`, `#fda4af`), `Be Vietnam Pro` body/headings + `ui-monospace` HUDs.
- Zero raw hex classes (`bg-[#...]`, `border-[#...]`, `text-[#...]`) in `.vue` templates; zero legacy `.gba-*` shims; zero `v-html` SVG strings; zero sibling-module cross-imports; 100% i18n via `vi.ts`; 100% GoDoc/JSDoc on shared modules; 0 Vitest stderr warnings/errors.
- Preserve Hybrid per-room LAN/WAN access control, `allow_wan_rooms`, `1b` `409 ERR_ROOM_HAS_WAN_MEMBERS`, and dual-QR switcher behavior.

## Review Focus
1. Chunked request JSON bodies (`ContentLength == -1`), malformed integer pagination params, and `public`/`hybrid` startup credential validation (`DATABASE_URL`/`MINIO_SECRET_KEY`/`JWT_SECRET` rejected vs `BOOTSTRAP_ADMIN_PASSWORD` permitted unset post-bootstrap) — pinned in Tasks 2 & 3.
2. `isOriginAllowed` rejecting non-HTTP/HTTPS schemes (`javascript://192.168.1.50`), and cross-room Guest JWT (`caller.RoomCode: "ROOMA"`) attempting REST join/snapshot, WebSocket handshake (`ServeWS`), or solo `/sessions` on `"ROOMB"` -> rejected `403 ERR_FORBIDDEN`, plus `ShuffleSeed` omitted from serialized JSON — pinned in Tasks 3 & 4.
3. Inbound `SendTeamSignal` normalizing both canonical `signal_sure` and legacy `"Chắc chắn"` cleanly while broadcasting canonical `signal_sure`, and `/answers`, `/team-draft`, `/team-lock` returning `409 Conflict` for expired/eliminated errors matching `openapi.yaml` — pinned in Task 4.
4. `reka-ui` `CyberModal` closing cleanly on `Esc` with focus/ARIA semantics and HTTP-LAN `useClipboard` fallback working cleanly when `navigator.clipboard` is unavailable or rejects — pinned in Task 5.
5. Room-scoped guest clearing ephemeral session before solo play (`allowAnonymousSolo=true`), `MatchingEditor` deleting rows cleanly without stale pairs, and mobile `375px` viewports keeping bottom-nav/header compact (`<=72px`) with zero horizontal overflow (`scrollWidth <= clientWidth`) — pinned in Tasks 6 & 7.

---

### Task 1: Repo Tooling, Formatter, Linter, Root Cleanup & CI Workflow

**Files:**
- Remove: `/home/cobhamap91/Projects/cobham-quiz/node_modules/.vite-temp` (root stray cache, outside git worktree if empty)
- Create: `.editorconfig`, `backend/.golangci.yml`, `.github/workflows/ci.yml`, `frontend/eslint.config.mjs` (plus fallback `frontend/scripts/lint-static.mjs`)
- Modify: `Makefile`, `backend/go.mod`, `backend/go.sum`, 23 unformatted Go files via `gofmt -w`, `frontend/package.json`, `frontend/bun.lock`

**Interfaces:**
- Produces CLI & CI targets: `make fmt-check`, `make lint-backend`, `make lint-frontend`, `make test-backend-race`, `bun run lint`, `bun run typecheck`.

- [ ] **Step 1: Inspect stray root cache, `gofmt -l`, and `go mod tidy -diff` baseline**
  Run `cd backend && gofmt -l . && go mod tidy -diff`.
  Expected: 23 unformatted files and `go.mod` `gorilla/websocket // indirect` diff.
- [ ] **Step 2: Create `.editorconfig`, `backend/.golangci.yml`, `.github/workflows/ci.yml`, and tighten `Makefile`**
  Pin `SQLC_VERSION ?= v1.28.0`, refuse `.env.*.example` on `make up-public` unless `ALLOW_EXAMPLE_ENV=1`, and add `fmt-check`, `lint`, `test-backend-race`, `test-all`.
- [ ] **Step 3: Format Go files (`gofmt -w .`) and run `go mod tidy`**
  Run `cd backend && gofmt -l . && go mod tidy && go vet ./...`.
  Expected: empty `gofmt -l .`, clean `go.mod`, exit `0`.
- [ ] **Step 4: Install ESLint/Prettier in `frontend/` and create `frontend/eslint.config.mjs` + `frontend/scripts/lint-static.mjs`**
  Configure `@eslint/js`, `typescript-eslint`, `eslint-plugin-vue`, and `scripts/lint-static.mjs` enforcing zero raw hex literals (`#[0-9a-fA-F]{3,8}` inside `.vue` templates/script blocks), zero `.gba-` selectors, zero `v-html`, zero sibling cross-module imports, and 100% i18n key parity. Add `"lint": "eslint . && node scripts/lint-static.mjs --staged-ready"` (configured so existing migration tasks pass before legacy UI cleanup completes, or add `"lint:strict"` activated in Task 7) and `"typecheck": "vue-tsc --noEmit"` to `frontend/package.json`. Note: keep `eslint` running cleanly on every turn by scoping legacy warnings cleanly until Task 7 flips `--strict` on!
- [ ] **Step 5: Run verification & commit Task 1**
  Run `gofmt -l backend/`, `go vet ./...`, `bun run typecheck`, `bun run test`, `bun run build`.
  Expected: exit `0`. Commit: `chore(tooling): add editorconfig, golangci, eslint, CI workflow, and gofmt tidy`.

---

### Task 2: Backend Shared SSOT (`contracts`, `security`, `httpx`, `quizplay`, `question`) & 100% GoDoc Coverage

**Files:**
- Modify: `backend/internal/shared/contracts/contracts.go`
- Create: `backend/internal/shared/quizplay/quizplay.go`, `backend/internal/shared/quizplay/quizplay_test.go`
- Modify: `backend/internal/shared/security/password.go`, create: `backend/internal/shared/security/password_test.go`
- Create: `backend/internal/shared/clock/clock_test.go`, `backend/internal/shared/errors/errors_test.go`
- Modify: `backend/internal/shared/httpx/clientip.go`, `backend/internal/shared/httpx/respond.go`, create: `backend/internal/shared/httpx/respond_test.go`
- Modify: `backend/internal/modules/question/{types.go,fill_blank.go,matching.go,true_false.go,short_answer.go,registry.go}`, `backend/internal/modules/quiz/types.go`

**Interfaces:**
- Produces in `contracts`: `NetworkMode*`, `RoomStatus*`, `Nav*`, `Reveal*`, `Difficulty*`, `MemberStatus*`, `TeamSignal*`, `DefaultTeamPresets`, `(p *Principal) IsGuestPrincipal() bool`, `UserRoleReader` (`GetUserRole(ctx, userID) (string, error)`), `QuizSourceReader` (`LoadQuizSource(ctx, quizID, viewerUserID) (QuizSource, error)`), shared `QuestionSettings` / `SessionRules` / `QuizSource` DTOs cleanly decoupled from `game`.
- Produces in `quizplay`: `CryptoSeed() int64`, `FilterQuestions`, `ShuffleQuestions`, `BuildQuestionSnapshots`, `ComputeClampedLatencyMs`, `ClampInt`, `RankFromAccuracy`.
- Produces in `security`: `GenerateSecretToken() (string, string, error)`, `HashToken(string) string`, `DummyVerifyPassword()`.
- Produces in `httpx`: `ParseUUIDParam`, `ParsePaginationQuery`, `DecodeJSON`, `WriteNoContent`, JSON encode logging in `WriteJSON`.
- Produces in `question`: `DefaultSettings() contracts.QuestionSettings`, deduplicated canonical key & boolean/short payload builders.

- [ ] **Step 1: Write failing unit tests for Review Focus #1 & new shared primitives (RED)**
  - `httpx/respond_test.go`: `TestDecodeJSON_ChunkedBodyAndEOF` (`ContentLength == -1` chunked JSON passes while disallowed empty rejects), `TestParsePaginationQuery_InvalidInts` (`limit=abc` -> `400 ERR_VALIDATION`), `TestParseUUIDParam_Invalid`.
  - `security/password_test.go`: `TestGenerateSecretToken_AndHash`, `TestDummyVerifyPassword`.
  - `clock_test.go`, `errors_test.go`, `quizplay_test.go`: fixed/system clock behavior, `AppError` wrapping/mapping, `PCGShuffle` determinism & `RankFromAccuracy` bounds.
- [ ] **Step 2: Run unit tests to verify RED**
  Run `cd backend && go test ./internal/shared/...`
  Expected: FAIL on undefined symbols.
- [ ] **Step 3: Implement shared packages, question deduplication, and 100% GoDoc comments**
  Document every exported constant/type/function across `contracts`, `httpx`, `security`, `quiz/types.go`, keeping backward-compatible aliases in `game`/`room` where needed until Tasks 3–4 complete consumer rewiring.
- [ ] **Step 4: Run tests to verify GREEN & commit Task 2**
  Run `cd backend && go test -race -count=1 ./internal/shared/... ./internal/modules/question/...`
  Expected: PASS (`0` skips, `0` failures). Commit: `refactor(shared): centralize SSOT contracts, quizplay helpers, httpx decoders, and GoDoc`.

---

### Task 3: Config Hardening, Security Guards, Repository Ports & Unit Coverage (`config`, `auth`, `admin`, `quiz`, `media`, `system`, `cmd/server`)

**Files:**
- Modify: `backend/internal/platform/config/{config.go,config_test.go}`, `backend/internal/platform/database/postgres.go`, `backend/internal/platform/ratelimit/ratelimit.go`
- Modify: `backend/internal/modules/auth/{service.go,handler.go,bootstrap.go}`, create: `backend/internal/modules/auth/repository.go`, `service_unit_test.go`
- Modify: `backend/internal/modules/admin/{service.go,handler.go}`, create: `backend/internal/modules/admin/repository.go`, `service_unit_test.go`
- Modify: `backend/internal/modules/quiz/{service.go,importer.go,handler.go}` -> split cleanly into `quiz_crud.go`, `topic_question.go`, `catalog.go`, `repository_pg.go`; create: `service_unit_test.go` (implementing `contracts.QuizSourceReader`)
- Modify: `backend/internal/modules/media/{service.go,handler.go}`, create: `service_unit_test.go`
- Modify: `backend/internal/modules/system/{service.go,handler.go}` (add logger + repository port)
- Modify: `backend/internal/modules/seed/loader.go` (inject `clock.Clock`)
- Modify: `backend/cmd/server/main.go`, create: `backend/cmd/server/middleware_test.go`

**Interfaces:**
- Consumes Task 2 `contracts`, `security`, `httpx`, `quizplay`, `question.DefaultSettings`.
- Produces in `config`: nested `HTTP`, `Database`, `RateLimit`, `Media`, `RoomRuntime`, `GameRuntime` structs; non-default DB/MinIO/JWT enforcement in `public` & `hybrid+PublicBaseURL` (no empty `BOOTSTRAP_ADMIN_PASSWORD` crash post-bootstrap).
- Produces narrow repo interfaces & unit-testable `auth`, `admin`, `quiz`, `media`, `system` services + `quiz.NewQuizSourceReader(...)` + `auth.NewUserRoleReader(...)`.

- [ ] **Step 1: Write failing tests for Review Focus #1b & #2 + module unit tests (RED)**
  - `config_test.go`: `TestLoadFromEnv_RejectsDefaultSecretsInPublicAndHybrid` (rejects `cobham_dev_pass` / `cobhamminio123` / weak JWT while allowing empty `BOOTSTRAP_ADMIN_PASSWORD` in `LoadFromEnv`); `TestValidateBootstrapPassword_RejectsDefault`.
  - `cmd/server/middleware_test.go`: `TestIsOriginAllowed_RejectsNonHTTPSchemes` (`javascript://192.168.1.10`, `file://localhost` rejected even with `AllowPrivateLANOrigins=true`), `TestCORSAndRateLimitMiddleware`.
  - `service_unit_test.go` files for `auth` (timing-safe unknown user `DummyVerifyPassword`, guest vs login/register), `admin` (role updates, cannot demote last admin), `quiz` (CRUD, publish validation, clone), `media` (10MiB/MIME guards, rollback log on DB error).
- [ ] **Step 2: Run targeted tests to verify RED**
  Run `cd backend && go test ./internal/platform/config/... ./internal/modules/{auth,admin,quiz,media}/... ./cmd/server/...`
  Expected: FAIL cleanly on unimplemented guards & interfaces.
- [ ] **Step 3: Implement config nesting/guards, module repo ports, `quiz` splits, error logging, UUID/pagination standardization, and `cmd/server` hardening**
  Propagate logger to Redis caches/brokers, derive WS lifecycle context from `sigCtx`, log `TickDeadlines` errors, inject `clock.Clock` in `bootstrap.go`/`seed/loader.go`, standardize `400 ERR_VALIDATION` UUID & pagination parsing across all handlers via `httpx`.
- [ ] **Step 4: Update existing `config_test.go` cases to supply explicit strong test DSN/MinIO credentials in `public`/`hybrid` subtests and run full non-room tests (GREEN)**
  Run `cd backend && TEST_DATABASE_URL="..." TEST_REDIS_URL="..." go test -race -count=1 ./internal/platform/... ./internal/modules/{auth,admin,quiz,media,system,seed}/... ./cmd/server/...`
  Expected: PASS (`0` failures; unit suites run even without env!). Commit: `refactor(backend): harden config secrets, split quiz, extract repo ports, and add unit coverage`.

---

### Task 4: Decompose `game` & `room` God Services, Guest `RoomCode` Isolation (`ServeWS` + Solo + Room), OpenAPI Sync & Full GoDoc

**Files:**
- Decompose `backend/internal/modules/game/service.go` -> `session_lifecycle.go`, `answer_submission.go`, `deadline_reconciler.go`, `snapshot_presenter.go` + `repository.go` + `repository_pg.go` + `state_cache.go` + `handler.go` (delete `room_exports.go` and unused `cookieSecure` field)
- Decompose `backend/internal/modules/room/{service.go,match_engine.go}` -> `room_crud.go`, `membership.go`, `match_lifecycle.go`, `match_answering.go`, `snapshot_presenter.go` + `types.go` + `repository.go` + `repository_pg.go` + `cache_pubsub.go` + `ws.go` + `handler.go` (delete unused `cookieSecure` & legacy constructor)
- Modify: `backend/internal/modules/room/{ws_test.go,service_test.go,handler_test.go,repository_test.go}`, `backend/internal/modules/game/{service_test.go,handler_test.go}`, `backend/cmd/server/server_integration_test.go`
- Modify: `backend/api/openapi.yaml`

**Interfaces:**
- Consumes Tasks 2–3 (`contracts`, `quizplay`, `security`, `httpx`, `QuizSourceReader`, `UserRoleReader`).
- Produces clean decoupled `game` & `room` packages with 100% GoDoc on `room/types.go`, strict `caller.RoomCode` enforcement across ALL room REST methods + `ServeWS` + `game`, hidden `ShuffleSeed`, removed `ClientSentAtMs`, `409 Conflict` parity on expired/eliminated answers, canonical `ValidTeamSignals` (`signal_*` + legacy input normalization) & `defaultTeamPresets` (`team_red`..`team_green`).

- [ ] **Step 1: Write failing tests for Review Focus #2b & #3 (RED)**
  - `room/service_test.go` & `room/handler_test.go`: `TestGuestRoomCodeIsolation_RESTAndWS` (guest JWT scoped to `RoomCode: "ROOMA"` calling `GetRoom`/`JoinRoom`/`ServeWS`/actions on `"ROOMB"` -> `403 ERR_FORBIDDEN`); `TestRoomSessionSnapshot_NeverLeaksShuffleSeed`; `TestAnswerEndpoints_Return409OnExpiredAndEliminated`; `TestSendTeamSignal_NormalizesLegacyAndCanonical`.
  - `game/service_test.go`: `TestGuestWithRoomCode_BlockedFromSoloGame` (`403 ERR_FORBIDDEN`).
- [ ] **Step 2: Run targeted tests to confirm RED**
  Run `cd backend && go test ./internal/modules/game/... ./internal/modules/room/...`
  Expected: FAIL on missing guards, `400` status, legacy signal output, leaked `shuffleSeed`.
- [ ] **Step 3: Decompose `game` & `room`, remove `room_exports.go` & cross-imports, fix DB/Redis/context/eviction/clock/GoDoc bugs, and sync `backend/api/openapi.yaml`**
  Add periodic TTL eviction sweep to `RealtimeBroker` (`StartEvictionLoop` / inline sweep on sync), replace `_ = json.Unmarshal` in both `game` and `room` PG repos with explicit error returns, document every constant in `room/types.go`, update `ws_test.go`/`service_test.go`/`repository_test.go`/`server_integration_test.go` for canonical signals/presets/`409`, and verify OpenAPI script parity.
- [ ] **Step 4: Run complete backend verification (`go vet`, `gofmt -l`, full `-race` test suite with live DB+Redis AND unit-only mode) + OpenAPI parity check**
  Run `cd backend && gofmt -l . && go vet ./... && go test -count=1 -race ./... && TEST_DATABASE_URL="..." TEST_REDIS_URL="..." go test -count=1 -race ./...`
  Expected: ALL backend packages PASS cleanly (`0` errors, empty `gofmt`), OpenAPI parity `missing=0 extra=0`. Commit: `refactor(game,room): decompose services, enforce guest room isolation, hide shuffleSeed, and sync OpenAPI`.

---

### Task 5: Frontend `16-Bit Cyber Arcade Grid` Design System, `shared/` Cleanup, `reka-ui` `CyberModal`, and 5-Layout Router Shells

**Files:**
- Modify: `frontend/index.html`, `frontend/src/style.css`, replace `gba-theme.css` -> create `frontend/src/shared/styles/cyber-theme.css`
- Split `frontend/src/shared/types/api.ts` -> `common.ts`, `auth.ts`, `system.ts`, `quiz.ts`, `question.ts`, `game.ts`, `room.ts`, `admin.ts`, `index.ts` (keep `api.ts` re-export barrel during migration, or update imports cleanly and delete bloat)
- Create: `frontend/src/shared/constants/routes.ts`, `frontend/src/shared/utils/{storage.ts,download.ts,media.ts}`, `frontend/src/shared/stores/storeHelpers.ts`, `frontend/src/shared/composables/{useClipboard.ts,useQuizPermissions.ts,useCountdownClock.ts}`
- Modify all stores (`authStore.ts`, `systemStore.ts`, `quizStore.ts`, `gameStore.ts`, `roomStore.ts`, `adminStore.ts`) adding `runAsync` error capture, single-flight `bootstrapPromise`, and 100% JSDoc
- Move & create shared components in `frontend/src/shared/components/`: `CyberModal.vue` (`reka-ui`), `CyberConfirmModal.vue`, `QrMatrixSvg.vue` (modify `qrEncoder.ts` to expose grid matrix), `CyberSkeleton.vue`, `CyberEmptyState.vue`, `QuizCard.vue`, `PixelIcon.vue` + `pixelIcons.ts` (CSS var colors), `question/{QuestionRenderer.vue,*Renderer.vue,blankTokens.ts}`, `game/{GameTimerBar.vue,ScoreDeltaBanner.vue,AnswerRevealBox.vue}`
- Create 5 layout wrappers in `frontend/src/shared/layouts/`: `AppShell.vue` (left Cyber Rail `232px` + slim `56px` Quick-Join Topbar + tablet drawer + mobile 4-tab Bottom Nav), `BuilderShell.vue`, `GameplayShell.vue`, `AuthShell.vue`
- Modify `frontend/src/App.vue`, `frontend/src/app/router/index.ts`, `frontend/src/shared/i18n/vi.ts`, `frontend/src/shared/audio/useRetroSfx.ts`

**Interfaces:**
- Produces unified `.cb-*` semantic CSS layer, domain type barrels, error-safe Pinia stores, shared UI/question/game primitives (zero sibling imports), `AppShell`/`BuilderShell`/`GameplayShell`/`AuthShell`, localized UI strings.

- [ ] **Step 1: Write failing unit tests for Review Focus #4 & new shared primitives (`storeHelpers`, `systemStore` single-flight, `CyberModal`, `QrMatrixSvg`, `useClipboard`, `router.spec.ts` `guestOnly` + `404`) (RED)**
- [ ] **Step 2: Run targeted Vitest specs to confirm RED**
  Run `cd frontend && bun run test -- src/app/router/router.spec.ts src/shared/`
  Expected: FAIL cleanly.
- [ ] **Step 3: Implement tokens, split types, store helpers + full JSDoc, shared primitives (`reka-ui` `CyberModal`, declarative `QrMatrixSvg`, `question/`, `game/`), 5-Layout shells, and `App.vue`/`router/index.ts`/`vi.ts`**
  Ensure zero raw hex tokens inside Vue templates/shared TS files, zero `v-html`, zero `.gba-badge-danger`, and `useClipboard` fallback via temporary `<textarea>` + `document.execCommand('copy')` when HTTPS `navigator.clipboard` fails.
- [ ] **Step 4: Update `App.spec.ts` & `router.spec.ts` & `QuestionRenderer.spec.ts` & `gameStore.spec.ts`/`adminStore.spec.ts`/`roomSocket.spec.ts` and verify GREEN**
  Run `cd frontend && NO_COLOR=1 CI=true bun run test -- src/shared/ src/App.spec.ts src/app/router/router.spec.ts`
  Expected: PASS (`0` errors). Commit: `feat(frontend-core): add 16-bit cyber arcade design tokens, shared UI primitives, and 5-layout router shells`.

---

### Task 6: Redesign & Decompose Public Discovery (`/`, `/explore`, `/quizzes/:id`, `/join`), Workspace (`/library`, `/history`), `BuilderLayout` (`/quizzes/new`, `/quizzes/:id/edit`), `AdminLayout` & `AuthLayout`

**Files:**
- Modify / Create in `modules/dashboard/`: `HomeView.vue`, `ExploreView.vue`, `QuizDetailView.vue`, `LibraryView.vue`, `HomeView.spec.ts`, `ExploreDetailLibrary.spec.ts`
- Modify / Create in `modules/game/`: `GameHistoryView.vue` (dual Solo+Multiplayer tabs + KPI summary tiles)
- Modify / Create in `modules/auth/`: `LoginView.vue`, `RegisterView.vue`, `GuestJoinView.vue`, `AuthShell` card polish (`LoginView.spec.ts`, `RegisterView.spec.ts`, `GuestJoinView.spec.ts`)
- Modify / Create in `modules/room/`: `JoinGameView.vue` (`/join` using `POST /rooms/join`)
- Decompose & Redesign `modules/quiz/`: `QuizBuilderView.vue` (3-Pane `BuilderShell`), `QuestionListSidebar.vue` + composable `useQuestionDragSort.ts`, `QuestionEditorForm.vue` + per-type subcomponents (`modules/quiz/components/editors/{ChoiceEditor.vue,TrueFalseEditor.vue,ShortAnswerEditor.vue,FillBlankEditor.vue,MatchingEditor.vue}` with matching item delete button!), `QuestionMetaPanel.vue`, `TopicManagerPanel.vue`, `QuizImportExportModal.vue`, `QuizPreviewModal.vue`, `MediaUploader.vue` + specs (`QuizBuilderView.spec.ts`, `QuizBuilderModals.spec.ts`, `QuestionEditorForm.spec.ts`, `MediaUploader.spec.ts`)
- Modify `modules/admin/`: `AdminDashboardView.vue`, `AccessPolicyPanel.vue`, `UserManagementPanel.vue`, `CategoryManagerPanel.vue`, `AuditLogPanel.vue`, `AdminDashboardView.spec.ts` (responsive mobile card views, `CyberModal`, `CyberConfirmModal`, revoke toast)
- Create: `shared/components/NotFoundView.vue`

**Interfaces:**
- Consumes Task 5 `AppShell`, `BuilderShell`, `AuthShell`, `CyberModal`, `CyberConfirmModal`, `CyberSkeleton`, `QuizCard`, `useQuizPermissions`, `vi.ts`, split store helpers.

- [ ] **Step 1: Write/update component tests FIRST (`HomeView.spec.ts`, `ExploreDetailLibrary.spec.ts`, `QuestionEditorForm.spec.ts`, `QuizBuilderView.spec.ts`, `AdminDashboardView.spec.ts`, `LoginView.spec.ts`) asserting new layouts, `MatchingEditor` delete row, `/rooms` route resolved with 0 stderr errors/warnings (RED)**
- [ ] **Step 2: Run targeted Vitest specs to confirm RED**
  Run `cd frontend && bun run test -- src/modules/dashboard/ src/modules/quiz/ src/modules/admin/ src/modules/auth/`
  Expected: FAIL on missing new views / removed `.gba-*` / matching delete controls.
- [ ] **Step 3: Implement redesigned views, decomposed sub-editors, drag-sort composable, responsive Admin cards, and 3-Pane Builder**
  Remove redundant 7 category grid on Home; use `v-if="Boolean(hostModalQuiz)"` on `<HostRoomModal>` to stop eager `/rooms/modes` fetch noise; move all hardcoded `%`/`s`/`ms`/`-` copy to `vi.ts`.
- [ ] **Step 4: Run Vitest + verify 0 stderr warnings/errors across tested specs (GREEN)**
  Run `cd frontend && NO_COLOR=1 CI=true bun run test -- src/modules/dashboard/ src/modules/quiz/ src/modules/admin/ src/modules/auth/`
  Expected: PASS with zero stderr noise! Commit: `feat(frontend-views): redesign public, library, history, 3-pane quiz builder, auth, and admin layouts`.

---

### Task 7: Redesign & Decompose Fullscreen `GameplayLayout` (`PlaySetup`, `Solo Arena`, `Lobby`, `Multiplayer Arena`, `Results`), Complete Verification Gates & Live Review

**Files:**
- Decompose & Redesign `modules/game/`: `PlaySetupView.vue` + `components/{ModeSelectionGrid.vue,PlayRulesPanel.vue}`, `GameSessionView.vue` + `composables/{useGameTimers.ts,useFreeSheetDrafts.ts}` + `components/{SessionHudBar.vue,SessionFreeSheetNav.vue}`, `GameResultView.vue`, `gameViews.spec.ts`
- Decompose & Redesign `modules/room/`: `RoomDirectoryView.vue`, `RoomLobbyPlayView.vue`, `components/{HostRoomModal.vue,RoomLobbyPanel.vue,MultiplayerArenaPanel.vue,RoomResultPanel.vue}`, `roomViews.spec.ts`
- Delete obsolete `gba-theme.css` (and verify zero leftovers!) + update `frontend/scripts/lint-static.mjs` strict gates (`--strict` on all `.vue` & `.ts` files).

**Interfaces:**
- Consumes Tasks 4–6 (`GameplayShell`, `CyberModal`, `QrMatrixSvg`, `QuestionRenderer`, `GameTimerBar`, `ScoreDeltaBanner`, `AnswerRevealBox`, `useClipboard`, neutral `signal_sure`..`signal_agree` & `team_red`..`team_green` keys).

- [ ] **Step 1: Write/update `gameViews.spec.ts` & `roomViews.spec.ts` FIRST for Review Focus #5 (RED)**
  Verify: room-locked guest calling solo `PlaySetup` auto-clears session cleanly; `GameSessionView` uses `.cb-badge-crimson` (not `.gba-badge-danger`); `MultiplayerArenaPanel` sends & renders canonical `signal_sure` via `vi.ts`; `RoomLobbyPanel` translates `team_red` -> `Đội Đỏ` while preserving custom team names, opens `CyberModal` Dual QR using declarative `<svg>`, copies cleanly via fallback, keeps host kick/team controls `>= 44px`.
- [ ] **Step 2: Run targeted Vitest specs to confirm RED**
  Run `cd frontend && bun run test -- src/modules/game/ src/modules/room/`
  Expected: FAIL on missing refactored components & canonical signal/badge expectations.
- [ ] **Step 3: Implement all Fullscreen `GameplayLayout` views/components/composables, delete `gba-theme.css`, and enable strict lint gate**
- [ ] **Step 4: Run ALL static, unit, integration, race, OpenAPI, and build gates (GREEN)**
  Run:
  - `cd backend && gofmt -l . && go vet ./... && TEST_DATABASE_URL="..." TEST_REDIS_URL="..." go test -count=1 -race ./...`
  - `cd frontend && bun run lint && bun run typecheck && NO_COLOR=1 CI=true bun run test && bun run build`
  - OpenAPI parity script (`missing=0 extra=0`)
  Expected: ALL checks PASS with **0 Vitest stderr errors/warnings**, **0 raw hex tokens in `.vue`**, **0 `.gba-` refs**, **0 `v-html`**, **0 unformatted Go files**. Commit: `feat(gameplay): complete fullscreen cyber arcade gameplay, lobby, results, and strict frontend lint gates`.

---

### Task 8: Final Whole-Branch Pro Review, Live Docker Build & Visual Playwright Audit (`1440px` & `375px`), PR Merge & Worktree Cleanup

- [ ] **Step 1:** Run fresh whole-branch Pro code review (`64b6b7a..HEAD` or `c41c7ed..HEAD`) + fix any Critical/Important findings via TDD + re-run complete Go/Frontend/OpenAPI verification.
- [ ] **Step 2:** Rebuild live Docker stack from worktree or merged `main`, run `./scripts/start-lan.sh --detached` + restart `proxy-lan`, verify `/api/v1/healthz`, `/api/v1/system/network-info`, `/api/v1/system/capabilities`.
- [ ] **Step 3:** Capture Playwright live screenshots across Desktop (`1440×900`) and Mobile (`375×812`) routes (`/`, `/explore`, `/quizzes/:id`, `/rooms`, `/join`, `/login`, `/quizzes/new`, `/admin`) and visually verify crisp typography, zero horizontal overflow, compact `<72px` mobile nav, high contrast, and Cyber Arcade Grid fidelity.
- [ ] **Step 4:** Push `feat/cyber-grid-refactor`, create PR against `main`, merge cleanly (`gh pr merge --merge`), pull `main`, remove `.worktrees/cyber-grid-refactor` + prune + delete local feature branch, rebuild live Docker stack on `main` and re-verify live endpoints cleanly.
