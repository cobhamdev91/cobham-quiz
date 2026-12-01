# Phase 1 — Foundation, Auth & Admin Governance Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Restructure `cobham-quiz` into a containerized Go Modular Monolith + Vue 3 TypeScript web platform with LAN/Public dual-mode networking, Postgres + Redis + MinIO infrastructure, the seeded 120-question TTTDQT dataset, policy-driven authentication, and a dedicated Admin Dashboard.

**Architecture:** Clean monorepo (`backend/`, `frontend/`, `deploy/`, `scripts/`, `docker-compose.yml`) fronted by a single-origin reverse proxy (`/`, `/api/v1/*`, `/ws`, `/media/*`). Go `chi` + `pgx` + `sqlc` + `golang-migrate` + `go-redis` implements decoupled `auth`, `admin`, `system`, and `seed` modules backed by PostgreSQL JSONB policies and Redis caches; Vue 3 + Vite + Pinia + Tailwind consumes relative URLs with self-hosted fonts and localized Vietnamese copy. *Scope check note:* Per the spec's 4 delivery phases, this Phase 1 plan delivers a runnable, testable foundation; Phases 2–4 (Quiz Builder & 6 Question Types, Solo Game Engine & Scoring, Realtime Multiplayer & Team Co-op) each get their own plan built directly on Phase 1's verified `sqlc` schema and APIs.

**Tech Stack:** Go 1.27+, Chi, pgx/v5, sqlc, golang-migrate/v4, go-redis/v9, Argon2id + JWT, Vue 3, TypeScript, Vite, Pinia, Vue Router, Tailwind CSS v4, Reka UI, lucide-vue-next, Vitest, PostgreSQL 16, Redis 7, MinIO, Nginx/Caddy, Docker Compose.

**Spec:** `contexts/specs/2026-11-30/213600-cobham-quiz-platform-design.md`

## Global Constraints

- **Go Backend Stack:** Go `1.27+`, `chi`, `pgx`, `sqlc`, `golang-migrate`, `coder/websocket`, `go-redis`, `go-playground/validator`, structured `slog`.
- **Frontend Stack:** Vue 3, TypeScript, Vite, Pinia, Vue Router, Tailwind CSS, Reka UI / shadcn-vue, `lucide-vue-next`, self-hosted `Be Vietnam Pro` & `Noto Sans` WOFF2 fonts (zero external CDN calls for fonts, icons, or JS).
- **Same-Origin Relative URLs:** Frontend MUST use relative `/api/v1/...` and `/media/...` paths and never hardcode `localhost`, backend ports, or MinIO URLs.
- **Modular Decoupling (`AGENTS.md`):** Feature modules (`internal/modules/*` and `src/modules/*`) MUST NOT import sibling internal packages directly; shared contracts live in `internal/shared/*` and `src/shared/*`.
- **i18n & Structured Errors (`AGENTS.md`):** Backend returns structured error codes + metadata (`code`, `params`); Vue 3 frontend translates all error codes and UI copy in `src/shared/i18n/` (default `vi`).
- **Contract Documentation (`AGENTS.md`):** GoDoc on exported Go symbols; JSDoc on exported TypeScript symbols; `backend/api/openapi.yaml` serves as the REST contract SSOT.
- **Testability (`AGENTS.md`):** Inject `clock.Clock` interfaces into token/rate-limit/service code; no wall-clock sleeps in unit tests.
- **LAN vs Public Network Profiles:** `APP_NETWORK_MODE=lan|public` controls `COOKIE_SECURE` (`false` in `lan`, `true` in `public`), origin policy, and NAT-friendly rate limiting.

## Review Focus

- **Disabled/Demoted User Holding Active Refresh Cookie:** When Admin disables a user or revokes sessions, `POST /auth/refresh` and protected endpoints MUST fail immediately (`401`/`403`) rather than issuing a fresh access token. *(Pinned in Task 6 & Task 7)*
- **Last-Admin Lockout Protection:** An Admin attempting to disable or demote themselves or the sole remaining active `admin` MUST be rejected with `ERR_CANNOT_DEMOTE_LAST_ADMIN`. *(Pinned in Task 7)*
- **LAN HTTP Refresh Cookie & Bridge IP Fallback:** In `APP_NETWORK_MODE=lan`, auth refresh cookies MUST set `Secure=false` so HTTP clients (`http://192.168.x.y`) return cookies, and `/system/network-info` without `LAN_HOST_IP` MUST flag `needsHostIpConfirmation: true` instead of emitting `127.0.0.1` or Docker bridge `172.17.x.x`. *(Pinned in Task 5 & Task 6)*
- **Live Registration Policy & Pending Approval Enforcement:** Switching `registration_mode` to `'closed'` or `'approval'` (or `allow_guest_join=false`) MUST block/hold `POST /auth/register`, `POST /auth/login` (`ERR_ACCOUNT_PENDING_APPROVAL`), and `POST /auth/guest` (`ERR_GUEST_JOIN_DISABLED`) immediately on the server. *(Pinned in Task 6 & Task 7)*
- **Idempotent TTTDQT Seeding:** Re-running `seed` multiple times MUST NOT fail or duplicate categories, the `FTS702047` quiz, its 5 topics, or its 120 questions. *(Pinned in Task 4)*

---

## File Structure Map

- **Infra & Scripts:** `docker-compose.yml`, `Makefile`, `deploy/env/.env.lan.example`, `deploy/env/.env.public.example`, `deploy/proxy/nginx.lan.conf`, `deploy/proxy/Caddyfile.public`, `scripts/start-lan.sh`
- **Backend Core & Shared:** `backend/go.mod`, `backend/Dockerfile`, `backend/sqlc.yaml`, `backend/api/openapi.yaml`, `backend/cmd/server/main.go`, `backend/internal/shared/clock/clock.go`, `backend/internal/shared/errors/errors.go`, `backend/internal/shared/httpx/respond.go`
- **Backend Platform:** `backend/internal/platform/config/config.go`, `backend/internal/platform/logger/logger.go`, `backend/internal/platform/database/postgres.go`, `backend/internal/platform/database/migrate.go`, `backend/internal/platform/redis/redis.go`, `backend/internal/platform/ratelimit/ratelimit.go`
- **SQL & Seeds:** `backend/migrations/000001_initial_schema.up.sql`, `backend/migrations/000001_initial_schema.down.sql`, `backend/queries/{auth,admin,catalog,seed}.sql`, `backend/seeds/{categories.json,tttdqt_questions.json}`
- **Backend Feature Modules:**
  - `backend/internal/modules/seed/{loader.go,loader_test.go}`
  - `backend/internal/modules/system/{types.go,service.go,handler.go,service_test.go}`
  - `backend/internal/modules/auth/{types.go,password.go,jwt.go,bootstrap.go,service.go,middleware.go,handler.go,service_test.go}`
  - `backend/internal/modules/admin/{types.go,service.go,handler.go,service_test.go}`
- **Frontend Shell & Modules:** `frontend/package.json`, `frontend/vite.config.ts`, `frontend/tsconfig.json`, `frontend/index.html`, `frontend/Dockerfile`, `frontend/public/fonts/*.woff2`, `frontend/src/main.ts`, `frontend/src/App.vue`, `frontend/src/app/router/index.ts`, `frontend/src/shared/{i18n/vi.ts,api/client.ts,stores/systemStore.ts,stores/authStore.ts,stores/adminStore.ts}`, `frontend/src/modules/auth/{LoginView,RegisterView,GuestJoinModal}.vue`, `frontend/src/modules/dashboard/HomeView.vue`, `frontend/src/modules/admin/{AdminDashboardView,AccessPolicyPanel,UserManagementPanel,CategoryManagerPanel,AuditLogPanel}.vue`

---

### Task 1: Monorepo Restructure, TTTDQT Seed Extraction & Compose Scaffolding

**Files:**
- Create: `backend/seeds/categories.json`, `backend/seeds/tttdqt_questions.json`
- Create: `docker-compose.yml`, `Makefile`, `scripts/start-lan.sh`
- Create: `deploy/env/.env.lan.example`, `deploy/env/.env.public.example`, `deploy/proxy/nginx.lan.conf`, `deploy/proxy/Caddyfile.public`
- Create: `backend/go.mod`, `backend/Dockerfile`, `backend/cmd/server/main.go`
- Remove: Legacy React root files (`src/`, `index.html`, `package.json`, `bun.lock`, `tsconfig.json`, `vite.config.ts`) after copying/transforming `src/data/questions.json` (git commit `15b02be` retains legacy code)
- Test: `backend/seeds/seed_files_test.go`

**Interfaces:**
- Produces: Canonical seed files `backend/seeds/categories.json` (7 slugs: `study`, `general`, `tech`, `language`, `business`, `entertainment`, `other`) and `backend/seeds/tttdqt_questions.json` (`courseCode: "FTS702047"`, 5 topics, 120 `single_choice` questions), plus working `docker-compose.yml` (`lan` and `public` profiles).

- [ ] **Step 1: Transform `src/data/questions.json` into `backend/seeds/tttdqt_questions.json` and create `backend/seeds/categories.json`**
  Write a one-off Bun/Node script or direct transformation reading `src/data/questions.json` to emit `backend/seeds/tttdqt_questions.json` with `courseCode`, `courseTitle`, `categorySlug: "study"`, `topics[1..5]`, and 120 questions mapped with `type: "single_choice"`, stable option IDs `"a"|"b"|"c"|"d"`, and `answer.correctOptionId`. Create `backend/seeds/categories.json` with the 7 default categories.

- [ ] **Step 2: Write failing seed-integrity test in `backend/seeds/seed_files_test.go`**
  Test `TestSeedJSONIntegrity`: embeds `categories.json` and `tttdqt_questions.json`, asserts 7 unique category slugs (including `"study"`), asserts `"FTS702047"`, 5 topics, and 120 questions (24 per topic) each with 4 options and a valid `correctOptionId`.

- [ ] **Step 3: Initialize `backend/go.mod` and run failing test**
  Initialize module `github.com/cobhamdev91/cobham-quiz/backend` (`go 1.27`). Run: `cd backend && go test ./seeds/... -v` -> Expected: PASS once Step 1 files exist (or FAIL before Step 1 if written test-first).

- [ ] **Step 4: Remove legacy React root files and scaffold Docker Compose, Proxy, Env & `cmd/server/main.go`**
  Verify `git log -1 --oneline` shows `15b02be`, then `git rm -r src index.html package.json bun.lock tsconfig.json vite.config.ts`. Create `docker-compose.yml` defining `postgres` (postgres:16-alpine), `redis` (redis:7-alpine), `minio` (minio/minio), `backend`, `frontend`, and `proxy` (`nginx` in `lan` profile, `caddy` in `public` profile), `deploy/proxy/nginx.lan.conf` (proxying `/`, `/api/v1/`, `/ws`, `/media/`), `deploy/proxy/Caddyfile.public`, `deploy/env/.env.lan.example`, `deploy/env/.env.public.example`, `scripts/start-lan.sh` (detecting physical LAN IPv4 into `LAN_HOST_IP`), `Makefile`, and minimal `backend/cmd/server/main.go`.

- [ ] **Step 5: Verify Compose syntax & seed tests, then commit**
  Run: `docker compose --env-file deploy/env/.env.lan.example config -q && cd backend && go test ./seeds/...`
  Expected: exit 0 and `PASS`.
  Commit: `git add -A && git commit -m "chore: restructure monorepo, extract tttdqt seed, add docker compose"`

---

### Task 2: Shared Platform Primitives, Config Profiles (`lan`/`public`) & Structured Errors

**Files:**
- Create: `backend/internal/shared/clock/clock.go`
- Create: `backend/internal/shared/errors/errors.go`, `backend/internal/shared/httpx/respond.go`
- Create: `backend/internal/platform/config/config.go`, `backend/internal/platform/logger/logger.go`, `backend/internal/platform/ratelimit/ratelimit.go`
- Test: `backend/internal/platform/config/config_test.go`, `backend/internal/platform/ratelimit/ratelimit_test.go`

**Interfaces:**
- Produces:
  - `clock.Clock` (`Now() time.Time`), `clock.RealClock`, `clock.FixedClock`
  - `errors.AppError{Code string, HTTPStatus int, Params map[string]any, Err error}` + exported constants `ErrValidation`, `ErrUnauthorized`, `ErrForbidden`, `ErrNotFound`, `ErrConflict`, `ErrRateLimited`, `ErrRegistrationDisabled`, `ErrAccountPendingApproval`, `ErrAccountDisabled`, `ErrGuestJoinDisabled`, `ErrAnonymousSoloDisabled`, `ErrCannotDemoteLastAdmin`, `ErrInvalidCredentials`, `ErrInternal`
  - `httpx.WriteJSON(w http.ResponseWriter, status int, data any)`, `httpx.WriteError(w http.ResponseWriter, err error)`
  - `config.Config` & `config.LoadFromEnv() (Config, error)`
  - `ratelimit.Limiter` (`Allow(ctx context.Context, subjectKey string, ip string, bucket string) (bool, error)`)

- [ ] **Step 1: Write failing tests in `config_test.go` and `ratelimit_test.go`**
  - `TestLoadFromEnv_NetworkModeDefaults`: verifies `APP_NETWORK_MODE=lan` defaults `CookieSecure=false` and `AllowPrivateLANOrigins=true`, while `APP_NETWORK_MODE=public` defaults `CookieSecure=true` and requires `PUBLIC_BASE_URL` & `ALLOWED_ORIGINS` non-empty.
  - `TestRateLimiter_LANSharedNAT`: with `FixedClock`, sends 20 distinct `subjectKey`s from the same `ip` under `lan` profile -> asserts all allowed (no false NAT block), whereas repeating the same `subjectKey` beyond its threshold returns `false`.

- [ ] **Step 2: Run tests to verify failure**
  Run: `cd backend && go test ./internal/platform/...` -> Expected: FAIL (packages not created).

- [ ] **Step 3: Implement `clock`, `errors`, `httpx`, `config`, `logger`, and `ratelimit`**
  Write GoDoc comments on every exported symbol. Ensure `errors` emits machine-readable `code` and `params` only (never hardcoded localized UI copy).

- [ ] **Step 4: Run tests to verify pass**
  Run: `cd backend && go test ./internal/shared/... ./internal/platform/... -v` -> Expected: PASS.

- [ ] **Step 5: Commit**
  ```bash
  git add backend/internal/shared backend/internal/platform backend/go.mod backend/go.sum
  git commit -m "feat(platform): add config profiles, structured errors, clock, and NAT-safe rate limiter"
  ```

---

### Task 3: PostgreSQL Migrations, `sqlc` Queries, Database & Redis Platform

**Files:**
- Create: `backend/migrations/000001_initial_schema.up.sql`, `backend/migrations/000001_initial_schema.down.sql`
- Create: `backend/sqlc.yaml`
- Create: `backend/queries/{auth,admin,catalog,seed}.sql`
- Create: `backend/internal/platform/database/{postgres.go,migrate.go}`
- Create: `backend/internal/platform/redis/redis.go`
- Test: `backend/internal/platform/database/migrate_test.go`

**Interfaces:**
- Consumes: `config.Config`
- Produces: `database.NewPool(ctx, databaseURL) (*pgxpool.Pool, error)`, `database.RunMigrations(databaseURL, direction) error`, generated `sqlcgen.Queries` (`*sqlcgen.Queries`), `redis.NewClient(redisURL) (*goredis.Client, error)`.

- [ ] **Step 1: Write `000001_initial_schema.up.sql` & `.down.sql` covering all tables in Design Doc §8**
  Include `users`, `refresh_tokens`, `system_settings`, `admin_audit_logs`, `quiz_categories`, `quizzes`, `quiz_topics`, `questions`, `media_assets`, `user_question_progress`, `rooms`, `room_members`, `teams`, `team_members`, `game_sessions`, `session_questions`, `session_players`, `player_answers`, `score_events`, `game_results` with UUID PKs, foreign keys (`session_questions.source_question_id ON DELETE SET NULL`), and indexes (`users(email)`, `users(username)`, `refresh_tokens(token_hash)`, `quizzes(category_id, visibility, status)`, `questions(quiz_id, topic_id, order_index)`).

- [ ] **Step 2: Write `backend/sqlc.yaml` and Phase 1 queries in `backend/queries/{auth,admin,catalog,seed}.sql`**
  Generate Go code via `go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate` inside `backend/`.

- [ ] **Step 3: Write failing migration roundtrip test `TestMigrationsUpDownUp`**
  In `migrate_test.go`, skip gracefully if `TEST_DATABASE_URL` is unset (and run against test Postgres via `docker compose` in CI/verification), verifying `Up` -> `Down` -> `Up` leaves all 20 tables cleanly created.

- [ ] **Step 4: Implement `database/{postgres.go,migrate.go}` (with `embed.FS` + `golang-migrate/v4/source/iofs`) and `redis/redis.go`**
  Run `TEST_DATABASE_URL=... go test ./internal/platform/database/... -v` -> Expected: PASS.

- [ ] **Step 5: Commit**
  ```bash
  git add backend/migrations backend/queries backend/sqlc.yaml backend/internal/platform/database backend/internal/platform/redis backend/go.mod backend/go.sum
  git commit -m "feat(db): add initial PostgreSQL schema migrations, sqlc queries, and Redis client"
  ```

---

### Task 4: Idempotent Seed Loader & Bootstrap Admin CLI

**Files:**
- Create: `backend/internal/modules/auth/password.go`, `backend/internal/modules/auth/bootstrap.go`
- Create: `backend/internal/modules/seed/loader.go`
- Modify: `backend/cmd/server/main.go`
- Test: `backend/internal/modules/seed/loader_test.go`, `backend/internal/modules/auth/bootstrap_test.go`

**Interfaces:**
- Consumes: `*sqlcgen.Queries`, `backend/seeds/{categories.json,tttdqt_questions.json}`
- Produces: `seed.Run(ctx context.Context, q *sqlcgen.Queries) (seed.Report, error)`, `auth.EnsureBootstrapAdmin(ctx context.Context, q *sqlcgen.Queries, email, username, password string) error`, `auth.HashPassword(plain string) (string, error)`, `auth.VerifyPassword(plain, encoded string) bool`.

- [ ] **Step 1: Write failing tests for password hashing, bootstrap admin, and idempotent seeding**
  - `TestHashAndVerifyPassword`: verifies Argon2id hash roundtrip and mismatch rejection.
  - `TestEnsureBootstrapAdmin_Idempotent`: creates admin on empty DB, becomes no-op when an active admin already exists.
  - `TestSeedRun_Idempotent`: runs `seed.Run` twice against `TEST_DATABASE_URL` and asserts exact counts stay 7 categories, 1 `FTS702047` quiz, 5 topics, 120 questions, and 1 default `access_policy` row in `system_settings` (`registration_mode: "open"`, `default_registered_role: "player"`, `allow_guest_join: true`, `allow_anonymous_solo: true`, `role_capabilities.player.can_host_room: true`, `can_create_quiz: false`).

- [ ] **Step 2: Run tests to verify failure**
  Run: `cd backend && go test ./internal/modules/seed/... ./internal/modules/auth/...` -> Expected: FAIL (not defined).

- [ ] **Step 3: Implement `password.go`, `bootstrap.go`, `seed/loader.go`, and wire `migrate`/`seed`/`bootstrap-admin`/`serve` subcommands in `cmd/server/main.go`**
  Use deterministic UUID v5 (`google/uuid.NewSHA1`) for seeded categories, `FTS702047` quiz, 5 topics, and 120 questions with `ON CONFLICT DO UPDATE` upserts.

- [ ] **Step 4: Run unit + DB tests to verify pass**
  Run: `cd backend && TEST_DATABASE_URL=... go test ./internal/modules/seed/... ./internal/modules/auth/... -v` -> Expected: PASS.

- [ ] **Step 5: Commit**
  ```bash
  git add backend/internal/modules/seed backend/internal/modules/auth/password.go backend/internal/modules/auth/bootstrap.go backend/cmd/server/main.go
  git commit -m "feat(seed): add idempotent TTTDQT/category seeder and bootstrap admin CLI"
  ```

---

### Task 5: System Capabilities, LAN/Public Network Info & Public Categories API

**Files:**
- Create: `backend/internal/modules/system/{types.go,service.go,handler.go}`
- Test: `backend/internal/modules/system/service_test.go`

**Interfaces:**
- Consumes: `config.Config`, `*sqlcgen.Queries`, `*goredis.Client`
- Produces:
  - `system.AccessPolicy`, `system.RoleCapabilities`
  - `system.Service` (`Capabilities(ctx)`, `InvalidatePolicyCache(ctx)`, `NetworkInfo()`, `ListCategories(ctx)`, `Health(ctx)`)
  - `system.RegisterRoutes(r chi.Router)` mounting `GET /healthz`, `GET /system/capabilities`, `GET /system/network-info`, `GET /categories`.

- [ ] **Step 1: Write failing tests in `backend/internal/modules/system/service_test.go`**
  - `TestNetworkInfo_PublicMode`: sets `NetworkMode="public"`, `PublicBaseURL="https://quiz.cobham.dev"`, asserts `joinBaseUrl == "https://quiz.cobham.dev"` and `needsHostIpConfirmation == false`.
  - `TestNetworkInfo_LANModeExplicitIP`: sets `NetworkMode="lan"`, `LANHostIP="192.168.1.42"`, `ProxyPort=8080`, asserts `joinBaseUrl == "http://192.168.1.42:8080"` and `needsHostIpConfirmation == false`.
  - `TestNetworkInfo_LANBridgeFallbackWarning`: injects interface list containing only `127.0.0.1` and Docker bridge `172.17.0.2` with empty `LANHostIP`; asserts `needsHostIpConfirmation == true` and `joinBaseUrl == ""` (never returns `127.0.0.1` or `172.17.0.2`).

- [ ] **Step 2: Run tests to verify failure**
  Run: `cd backend && go test ./internal/modules/system/...` -> Expected: FAIL.

- [ ] **Step 3: Implement `system/{types.go,service.go,handler.go}`**
  Inject an interface-enumeration function (`NetAddrProvider`) into `system.Service` so `NetworkInfo` is deterministically unit-testable without inspecting live OS interfaces in tests. Cache `access_policy` in Redis (`system:access_policy`) with Postgres fallback.

- [ ] **Step 4: Run tests to verify pass**
  Run: `cd backend && go test ./internal/modules/system/... -v` -> Expected: PASS.

- [ ] **Step 5: Commit**
  ```bash
  git add backend/internal/modules/system
  git commit -m "feat(system): add capabilities, LAN/public network-info, healthz, and categories API"
  ```

---

### Task 6: Auth Module, Registration Policy Guard & Capability Middleware

**Files:**
- Create: `backend/internal/modules/auth/{types.go,jwt.go,service.go,middleware.go,handler.go}`
- Test: `backend/internal/modules/auth/service_test.go`, `backend/internal/modules/auth/handler_test.go`

**Interfaces:**
- Consumes: `config.Config`, `clock.Clock`, `*sqlcgen.Queries`, `*goredis.Client`, `system.PolicyProvider` (`Capabilities(ctx context.Context) (system.AccessPolicy, error)`)
- Produces:
  - `auth.Principal{UserID uuid.UUID, Role string, IsGuest bool, GuestName string, Capabilities map[string]bool}`
  - `auth.Middleware` (`RequireAuth`, `OptionalAuth`, `RequireRole(roles ...string)`, `RequireCapability(cap string)`)
  - `auth.RegisterRoutes(r chi.Router)` mounting `POST /auth/{register,login,refresh,logout,guest}` and `GET /auth/me`.

- [ ] **Step 1: Write failing tests in `service_test.go` and `handler_test.go`**
  - `TestRegister_Policies`:
    - `registration_mode="closed"` -> returns `403 ERR_REGISTRATION_DISABLED`.
    - `registration_mode="approval"` -> creates user with `status="pending"` and subsequent `POST /auth/login` fails with `403 ERR_ACCOUNT_PENDING_APPROVAL`.
    - `registration_mode="open"` -> creates active user with `default_registered_role`.
  - `TestLoginAndRefresh_CookieSecurity`: asserts `Set-Cookie` omits `Secure` when `NetworkMode="lan"` and sets `Secure; HttpOnly; SameSite=Lax` when `NetworkMode="public"`.
  - `TestRefresh_DisabledUserRejected`: disables user after login, runs `POST /auth/refresh`, asserts `403 ERR_ACCOUNT_DISABLED` and no new access token issued.
  - `TestGuestJoin_RespectsPolicy`: `allow_guest_join=false` rejects `POST /auth/guest` with `403 ERR_GUEST_JOIN_DISABLED`; `true` returns guest JWT with `role="guest"`.

- [ ] **Step 2: Run tests to verify failure**
  Run: `cd backend && go test ./internal/modules/auth/...` -> Expected: FAIL.

- [ ] **Step 3: Implement `jwt.go`, `service.go`, `middleware.go`, `handler.go`**
  Hash refresh tokens with SHA-256 before storing in `refresh_tokens`; check `auth:revoked:{userID}` in Redis + `users.status` in DB during refresh and `RequireAuth`.

- [ ] **Step 4: Run tests to verify pass**
  Run: `cd backend && go test ./internal/modules/auth/... -v` -> Expected: PASS.

- [ ] **Step 5: Commit**
  ```bash
  git add backend/internal/modules/auth
  git commit -m "feat(auth): implement JWT/refresh rotation, guest join, and policy guards"
  ```

---

### Task 7: Admin Module (Users, Access Policy, Categories & Audit Trail) & Go Server Wiring

**Files:**
- Create: `backend/internal/modules/admin/{types.go,service.go,handler.go}`
- Modify: `backend/cmd/server/main.go` (wire full `chi` router, CORS/origin checks, `ratelimit`, `system`, `auth`, `admin`)
- Test: `backend/internal/modules/admin/service_test.go`, `backend/cmd/server/server_integration_test.go`

**Interfaces:**
- Consumes: `auth.Middleware`, `auth.HashPassword`, `system.Service`, `*sqlcgen.Queries`, `*goredis.Client`, `clock.Clock`
- Produces: `admin.RegisterRoutes(r chi.Router, mw *auth.Middleware)` mounting:
  - `GET /admin/settings`, `PATCH /admin/settings/access-policy`
  - `GET /admin/users`, `POST /admin/users`, `PATCH /admin/users/:id`, `POST /admin/users/:id/reset-password`, `DELETE /admin/users/:id/sessions`
  - `POST/PATCH/DELETE /admin/categories`
  - `GET /admin/audit-logs`

- [ ] **Step 1: Write failing tests in `admin/service_test.go` and `server_integration_test.go`**
  - `TestUpdateUser_LastAdminProtection`: attempting to disable or demote the sole active `admin` (or self-demote) returns `409 ERR_CANNOT_DEMOTE_LAST_ADMIN`.
  - `TestDisableUser_RevokesSessionsImmediately`: disables user via `PATCH /admin/users/:id`, verifies `refresh_tokens` revoked in DB + Redis revocation key set + subsequent `/auth/refresh` fails.
  - `TestUpdateAccessPolicy_LiveEnforcement`: Admin switches `registration_mode` to `"closed"` via `PATCH /admin/settings/access-policy`, verifies `GET /system/capabilities` reflects `"closed"` and `POST /auth/register` fails with `ERR_REGISTRATION_DISABLED`, plus `admin_audit_logs` entry recorded.
  - `TestAdminCategoryCRUD`: Admin creates, updates, and deletes a non-seeded category; verifies audit logs written.

- [ ] **Step 2: Run tests to verify failure**
  Run: `cd backend && go test ./internal/modules/admin/... ./cmd/server/...` -> Expected: FAIL.

- [ ] **Step 3: Implement `admin/{types.go,service.go,handler.go}` and wire router in `cmd/server/main.go`**
  Ensure every admin mutation executes inside a DB transaction inserting into `admin_audit_logs`, and invalidates Redis policy/revocation keys after commit.

- [ ] **Step 4: Run full Go test suite**
  Run: `cd backend && TEST_DATABASE_URL=... TEST_REDIS_URL=... go test ./... -v` -> Expected: PASS.

- [ ] **Step 5: Commit**
  ```bash
  git add backend/internal/modules/admin backend/cmd/server/main.go backend/cmd/server/server_integration_test.go
  git commit -m "feat(admin): add user governance, access policy, category CRUD, audit logs, and router wiring"
  ```

---

### Task 8: Vue 3 + TypeScript Frontend Shell, Self-Hosted Fonts, i18n & Auth Flows

**Files:**
- Create: `frontend/package.json`, `frontend/tsconfig.json`, `frontend/vite.config.ts`, `frontend/index.html`, `frontend/Dockerfile`
- Create: `frontend/public/fonts/*.woff2` (or `@fontsource/be-vietnam-pro` + `@fontsource/noto-sans` bundled locally; zero external CDN `<link>` tags)
- Create: `frontend/src/main.ts`, `frontend/src/App.vue`, `frontend/src/style.css`
- Create: `frontend/src/shared/i18n/vi.ts`, `frontend/src/shared/api/client.ts`
- Create: `frontend/src/shared/stores/{systemStore,authStore}.ts`
- Create: `frontend/src/app/router/index.ts`
- Create: `frontend/src/modules/auth/{LoginView,RegisterView,GuestJoinView}.vue`, `frontend/src/modules/dashboard/HomeView.vue`
- Test: `frontend/src/shared/stores/authStore.spec.ts`, `frontend/src/modules/auth/RegisterView.spec.ts`, `frontend/src/app/router/router.spec.ts`

**Interfaces:**
- Consumes: `/api/v1/system/{capabilities,network-info}`, `/api/v1/categories`, `/api/v1/auth/*`
- Produces: `useSystemStore()`, `useAuthStore()`, `apiClient`, `t(codeOrKey, params)`, `router` with meta guards `{ requiresAuth, requiresAdmin, capability }`.

- [ ] **Step 1: Initialize `frontend/` dependencies & config**
  Include `vue`, `vue-router`, `pinia`, `reka-ui`, `lucide-vue-next`, `tailwindcss`, `@tailwindcss/vite`, `@fontsource/be-vietnam-pro`, `@fontsource/noto-sans`, `vitest`, `@vue/test-utils`, `happy-dom`. Verify `frontend/index.html` contains zero `fonts.googleapis.com` or external CDN links.

- [ ] **Step 2: Write failing frontend unit tests**
  - `authStore.spec.ts`: verifies single-flight `/auth/refresh` on `401` and error code translation (`ERR_ACCOUNT_PENDING_APPROVAL` -> localized Vietnamese copy).
  - `RegisterView.spec.ts`: renders closed-registration notice when `systemStore.capabilities.registrationMode === 'closed'`, renders pending-approval message after signup when `'approval'`, and submits when `'open'`.
  - `router.spec.ts`: blocks non-admin users navigating to `/admin` and redirects unauthenticated users appropriately.

- [ ] **Step 3: Run tests to verify failure**
  Run: `cd frontend && bun run test` -> Expected: FAIL.

- [ ] **Step 4: Implement stores, API client, i18n dictionary, router guards, Auth views, and Home shell**
  Add JSDoc on exported store composables, API client functions, and type interfaces. Ensure HomeView displays public categories and TTTDQT starter card placeholder cleanly while keeping Solo/Builder entry points clearly wired for Phases 2–3.

- [ ] **Step 5: Run Vitest + TypeScript check + Vite build, then commit**
  Run: `cd frontend && bun run test && bun run build` -> Expected: PASS.
  ```bash
  git add frontend
  git commit -m "feat(frontend): add Vue 3 shell, self-hosted fonts, i18n, auth views, and router guards"
  ```

---

### Task 9: Dedicated Admin Dashboard UI, OpenAPI SSOT & End-to-End Docker Verification

**Files:**
- Create: `frontend/src/shared/stores/adminStore.ts`
- Create: `frontend/src/modules/admin/{AdminDashboardView,AccessPolicyPanel,UserManagementPanel,CategoryManagerPanel,AuditLogPanel}.vue`
- Modify: `frontend/src/app/router/index.ts` (mount `/admin` route to `AdminDashboardView`)
- Create: `backend/api/openapi.yaml` (documenting all Phase 1 REST endpoints & structured error schema)
- Test: `frontend/src/modules/admin/AdminDashboardView.spec.ts`

**Interfaces:**
- Consumes: `useAuthStore()`, `useSystemStore()`, `/api/v1/admin/*` endpoints
- Produces: `useAdminStore()`, `/admin` governance UI, authoritative `backend/api/openapi.yaml`.

- [ ] **Step 1: Write failing Admin Dashboard component tests in `AdminDashboardView.spec.ts`**
  - Renders registration mode switcher (`open` / `closed` / `approval`), `allowGuestJoin`, `allowAnonymousSolo`, and role capability toggles; verifies saving calls `PATCH /admin/settings/access-policy` and refreshes `systemStore`.
  - Verifies user table filters by role/status, creates user manually via modal, disables an active user, and displays translated `ERR_CANNOT_DEMOTE_LAST_ADMIN` error if returned by API.

- [ ] **Step 2: Run test to verify failure**
  Run: `cd frontend && bun run test` -> Expected: FAIL.

- [ ] **Step 3: Implement `adminStore.ts`, `AdminDashboardView.vue` + 4 panels, and write `backend/api/openapi.yaml`**
  Keep UI leaf components free of raw `fetch` calls (route all transport through `adminStore` / `apiClient` per `AGENTS.md`).

- [ ] **Step 4: Run unit tests, build, and full Docker Compose end-to-end smoke test**
  Run:
  ```bash
  cd backend && go test ./...
  cd frontend && bun run test && bun run build
  ./scripts/start-lan.sh --detached   # or docker compose --env-file deploy/env/.env.lan.example --profile lan up -d --build
  docker compose exec backend /app/server migrate up
  docker compose exec backend /app/server seed
  docker compose exec backend /app/server bootstrap-admin
  ```
  Verify via `curl`:
  - `GET http://localhost/api/v1/healthz` -> `200 OK`
  - `GET http://localhost/api/v1/categories` -> 7 seeded categories
  - `POST http://localhost/api/v1/auth/login` (bootstrap admin) -> `200 OK` + refresh cookie without `Secure` flag in `lan` mode
  - `PATCH http://localhost/api/v1/admin/settings/access-policy` (`registration_mode: "closed"`) -> subsequent `POST /api/v1/auth/register` returns `403 ERR_REGISTRATION_DISABLED`
  - `GET http://localhost/admin` -> serves Vue SPA cleanly.

- [ ] **Step 5: Commit**
  ```bash
  git add frontend backend/api/openapi.yaml scripts/start-lan.sh
  git commit -m "feat(admin-ui): complete Admin Dashboard UI, OpenAPI contract, and Phase 1 E2E verification"
  ```

---

## Self-Review

1. **Spec Coverage (Phase 1 Scope):** Monorepo layout & Docker Compose (`lan`/`public`) -> Task 1; Config profiles & structured i18n errors -> Task 2; Full PostgreSQL schema & Redis -> Task 3; Default 7 categories + 120 TTTDQT seed + bootstrap admin -> Task 4; System capabilities + LAN/Public network-info -> Task 5; Auth + Guest + Policy Guards -> Task 6; Admin User/Policy/Categories/Audit API -> Task 7; Vue 3 shell + self-hosted fonts + Auth UI -> Task 8; Dedicated Admin Dashboard UI + OpenAPI + E2E -> Task 9.
2. **Type & Interface Consistency:** `AccessPolicy`, `Principal`, `AppError` codes (`ERR_REGISTRATION_DISABLED`, `ERR_ACCOUNT_PENDING_APPROVAL`, `ERR_ACCOUNT_DISABLED`, `ERR_GUEST_JOIN_DISABLED`, `ERR_CANNOT_DEMOTE_LAST_ADMIN`), and API routes (`/api/v1/system/*`, `/api/v1/auth/*`, `/api/v1/admin/*`, `/api/v1/categories`) match consistently across backend Tasks 2–7 and frontend Tasks 8–9.
3. **Review Focus Coverage:** All 5 failure modes in Review Focus map explicitly to test cases in Tasks 4, 5, 6, and 7.
4. **Proportion:** Concise task/interface specification without dumping raw boilerplate implementation bodies.

