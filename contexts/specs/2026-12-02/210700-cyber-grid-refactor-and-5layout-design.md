# Design Spec: Wave 1 — Engineering Standards Refactor (`AGENTS.md`) & 5-Layout `16-Bit Cyber Arcade Grid` Redesign

> **Date:** 2026-12-02
> **Scope:** Wave 1 of Cobham Quiz modernization — full codebase compliance with `AGENTS.md` (§0–§10) across `backend/` & `frontend/`, critical security/resilience fixes, and complete UI/UX overhaul adopting `cobham-toolkit-OD`'s **Option A (`16-Bit Cyber Arcade Grid`)** visual language and a **5-Layout Gaming/SaaS Architecture** over all existing platform features.
> **Companion Reference:** `/home/cobhamap91/Projects/cobham-toolkit-OD/internal/cdp/pixeltheme.css` and `contexts/specs/2026-12-01/234000-evad-pixel-art-hud-design.md`.

---

## 1. Intent & Why

Audits of `cobham-quiz` against `AGENTS.md` and live browser checks (`1440×900` and `375×812`) revealed two compounding problems:

1. **Structural Engineering Debt (`AGENTS.md` §0–§10):**
   - `backend/` lacks `.editorconfig`, `.golangci.yml`, CI workflows, `go mod tidy` cleanliness, and has 23 unformatted Go files, **77/741** missing GoDoc symbols, duplicated literals/logic across `room` (3,601 lines across `service.go` + `match_engine.go`), `game` (1,543 lines), and `quiz` (1,193 lines), direct cross-module imports (`room` → `game`/`system`, raw sibling SQL), swallowed DB/Redis errors, security gaps (guest `RoomCode` claim unchecked, `ShuffleSeed` serialized to JSON, missing non-default credential guard in `public` mode, wildcard LAN CORS scheme), and 32 tests skipped without backing services.
   - `frontend/` has **730 raw hex tokens** outside CSS, a **1,272-line** `shared/types/api.ts` monolith, **69 missing JSDoc items**, **10 unguarded `roomStore` actions**, **8 swallowed `.catch` blocks**, **8 cross-module Vue imports**, **13 hardcoded UI text leaks**, an unused `reka-ui` dependency while all 6 modals lack Esc/focus-trap/ARIA, an undefined CSS class bug (`gba-badge-danger`), a race condition in `systemStore.bootstrap()`, and 8 Vitest stderr errors/warnings in `HomeView.spec.ts`.
2. **Cluttered, Box-Heavy UI/UX:**
   - The current warm-cream parchment theme puts thick `3px #1E293B` borders and `4px–6px` solid offset shadows around nested boxes at every level ("box-in-box-in-box"), pairs condensed `Handjet` font (distorting Vietnamese diacritics) inconsistently beside `Be Vietnam Pro` buttons, explodes the mobile `375px` navbar to **231px (4 rows)**, duplicates the 7 category tiles directly above 8 identical filter pills on Home, crowds quiz cards with 9 badges/tags, lacks loading skeletons, and keeps admin tables horizontally overflowing on mobile.

Wave 1 resolves both cleanly before Wave 2 adds new community/gamification database modules (XP, Achievements, Global Leaderboards, Daily Challenges, Friends, Covers/Ratings).

---

## 2. Goals, Non-Goals, and Anti-Goals

### Goals
1. **Repo Tooling & CI Discipline (`AGENTS.md` §0):**
   - Clean stray root `.superpowers/` / `node_modules/.vite-temp` artifacts, add `.editorconfig`, `backend/.golangci.yml`, clean `Makefile` targets (`fmt-check`, `lint`, `test-unit`, `test-race`), `go mod tidy` cleanup, `frontend` ESLint + `lint` script (or strict static verification), and `.github/workflows/ci.yml`.
2. **Backend `AGENTS.md` Compliance, Refactoring & Security Fixes:**
   - Centralize SSOT constants in `internal/shared/contracts`, common HTTP helpers (`ParseUUIDParam`, `ParsePaginationQuery`, `DecodeJSONBody`, `WriteError`) in `internal/shared/httpx`, opaque token helpers in `internal/shared/security`, and shared stateless quiz prep/scoring helpers without `room` bypassing `game` internals via `game/room_exports.go`.
   - Decompose `room` (`3,601L`), `game` (`1,543L`), and `quiz` (`1,193L`) into focused files by domain responsibility; extract narrow repository/cache ports across `admin`, `auth`, `quiz`, `media`, `system`, `room`, and `game`; remove sibling table SQL queries.
   - Fix all identified security, OpenAPI, error-handling, i18n, and GoDoc issues (`caller.RoomCode` verification, `ShuffleSeed` `json:"-"`, non-default secret guard in `public`/`hybrid`, HTTP/HTTPS scheme check in `isOriginAllowed`, `409 Conflict` parity, `ERR_CONFLICT`/`ERR_VALIDATION` neutrality, structured error logging on DB/Redis/ticker paths, `clock.Clock` injection everywhere, dummy Argon2id on unknown user, graceful WS context cancellation, broker memory map eviction, 100% GoDoc coverage, unit test coverage across `admin`/`auth`/`quiz`/`media`/`security`/`clock`/`errors`).
3. **Frontend `AGENTS.md` Compliance & Architecture:**
   - Split `shared/types/api.ts` into domain modules under `shared/types/` with explicit wire mappers; enforce single source of routes (`shared/constants/routes.ts`), `runAsync` error capture helper across all stores (`roomStore` 26 actions documented & error-safe), zero raw hex literals in `.vue`/non-style `.ts` (semantic `--cb-*` CSS variables + Tailwind `@theme` utilities), `shared/components/` housing reusable modal/question/game/UI primitives (zero sibling-module imports), declarative SVG QR rendering (zero `v-html`), safe media URL allowlist, single-flight `systemStore.bootstrap()`, HTTP-LAN clipboard fallback, `vi.ts` 100% i18n compliance, 100% JSDoc on shared modules/stores, and **0 Vitest stderr warnings/errors**.
4. **`16-Bit Cyber Arcade Grid` Visual System (`cobham-toolkit-OD` Option A):**
   - Obsidian/Deep Slate surfaces (`#080d17`, `#0e1626`, `#132038`, `#111c30`, `#172742`) with subtle `8px × 8px` cyan grid texture, crisp `0px` corners, `2px` steel double-bevel frames (`#33507a` border, `#5b82b8` highlight, `#04070e` drop shadow), disciplined accents (`#34f59a` emerald, `#38bdf8` cyan, `#fbbf24` amber, `#fda4af`/`#e11d48` crimson), crisp `Be Vietnam Pro` typography for Vietnamese prose + `ui-monospace` (`JetBrains/Cascadia/Consolas/Noto Sans Mono`) for room codes, timers, scores, and HUD tags, plus `crispEdges` inline pixel icons & Lucide SVG icons.
5. **5-Layout Gaming/SaaS Sitemap over All Existing Features:**
   - `PublicLayout`: `/`, `/explore`, `/quizzes/:id`, `/rooms`, `/join`, `*` (`404`). Left Cyber Rail (`232px`) + Slim `56px` Quick-Join Topbar; collapsible drawer on `768–1023px`; compact top brand/join bar + 4-item fixed bottom nav on `< 768px`.
   - `DashboardLayout`: `/library` (My Quizzes with status tabs & CRUD), `/history` (Match History & aggregated personal stats cards). Shares left Cyber Rail.
   - `BuilderLayout`: `/quizzes/new`, `/quizzes/:id/edit`. Zero app sidebar — full-viewport 3-Pane SaaS Workspace (Top Action Bar · Left Sortable Question Navigator · Center Question Editor Canvas · Right Properties/Rules/Media Rail).
   - `GameplayLayout`: `/play/:quizId`, `/sessions/:id`, `/sessions/:id/result`, `/rooms/:code` (Lobby + Arena + Match Leaderboard/Results). Fullscreen zero-sidebar experience.
   - `AdminLayout` & `AuthLayout`: `/admin` clean management workspace with mobile-friendly card lists; `/login`, `/register`, `/guest` centered arcade command dialog.

### Non-Goals
- **No SQL schema migrations** and **no Wave 2 database tables/endpoints** (`XP/Levels`, `Achievements/Badges`, `Global Platform Leaderboard`, `Daily/Weekly Challenges`, `Friends`, `Quiz Cover Image upload`, `Ratings`). Wave 1 lays the clean architecture for Wave 2.
- No breaking removal of existing working URLs (`/`, `/rooms`, `/rooms/:code`, `/play/:quizId`, `/sessions/:id`, `/sessions/:id/result`, `/quizzes/new`, `/quizzes/:id/edit`, `/history`, `/admin`, `/login`, `/register`, `/guest`).
- No Light-mode dual theme toggle in Wave 1 (user explicitly locked Option A pure `16-Bit Cyber Arcade Grid`).

### Anti-Goals (Must Never Happen)
- **Never** leave `v-html` QR injection, unchecked guest `RoomCode` cross-room access, exposed `shuffleSeed`, or silent swallowed DB/store errors.
- **Never** re-introduce raw hex Tailwind utilities (`bg-[#...]`, `text-[#...]`) in `.vue` templates or `Handjet` condensed typography over Vietnamese form/card body copy.
- **Never** duplicate category cards directly above identical filter pills, or mount `reka-ui` dialogs with broken keyboard Esc / focus-trap.
- **Never** regress existing backend integration/unit tests, OpenAPI parity, or Hybrid LAN/WAN per-room isolation & dual-QR behavior.

---

## 3. Approaches Considered

| Approach | Summary | Tradeoff | Decision |
|---|---|---|---|
| **1. Consolidated Modular Hardening + Pure Option A 5-Layout Rebuild (Zero SQL Migration, Explicit Contract Alignments)** | Refactor backend SSOT/ports/file-splits/security inside existing Go packages + align documented status/i18n edges (`409`, neutral signals/team preset keys, hide `shuffleSeed`, remove dead `ClientSentAtMs`), upgrade frontend tooling/tokens/types/shared primitives, and implement all 5 layouts in Option A (`16-Bit Cyber Arcade Grid`) over existing DB & REST endpoints. | Coordinates backend & frontend refactors cleanly before Wave 2 DB expansion without adding unrequested migrations; minor documented contract alignments (`409` status parity, `shuffleSeed` hidden, neutral team signal keys). | **Chosen (Approach 1)** |
| **2. Frontend-Only Skin Patch on Existing CSS & Views** | Reskin `gba-theme.css` variables to dark colors and tweak `HomeView.vue`/`App.vue` in place without decomposing God files or fixing backend `AGENTS.md` / security gaps. | Violates user's explicit demand for both `AGENTS.md` cleanup and non-cluttered layout restructuring. | Rejected |
| **3. Rewrite Entire Backend to New Event-Sourced / GraphQL Architecture** | Break existing REST/WS routes and database layout to rebuild domain boundaries. | Massive scope explosion that breaks OpenAPI/clients and delays Wave 2 unnecessarily. | Rejected |

---

## 4. Detailed Architecture & Technical Specification

### 4.1. Repo Tooling & Root Cleanup
1. Remove `/home/cobhamap91/Projects/cobham-quiz/node_modules/` if only stale `.vite-temp` cache exists, and ensure root stays clean (`AGENTS.md`, `Makefile`, `backend/`, `frontend/`, `deploy/`, `scripts/`, `contexts/`).
2. Add root `.editorconfig`:
   - `[*]` `charset = utf-8`, `end_of_line = lf`, `insert_final_newline = true`, `trim_trailing_whitespace = true`
   - `[*.go]` `indent_style = tab`, `indent_size = 4`
   - `[*.{ts,vue,js,json,yml,yaml,css,html,md}]` `indent_style = space`, `indent_size = 2`
3. Add `backend/.golangci.yml` configuring `linters` (`govet`, `errcheck`, `ineffassign`, `unused`, `revive` checking `exported` GoDoc rules) and formatters (`gofmt`), and run `gofmt -w .` + `go mod tidy` across `backend/`.
4. Update `Makefile`:
   - Pin `SQLC_VERSION ?= v1.28.0` instead of `@latest`.
   - Refuse `.env.*.example` in `up-public` unless `ALLOW_EXAMPLE_ENV=1`.
   - Add `fmt-check`, `lint-backend`, `lint-frontend`, `test-backend-race`, `test-all` targets.
5. Add `.github/workflows/ci.yml` running backend format/vet/race tests (with Postgres 16 + Redis 7 service containers), OpenAPI parity verification, and frontend typecheck + ESLint + Vitest + Vite build.
6. Frontend ESLint/Prettier config:
   - Check online package availability in execution environment; if available, add `eslint`, `@eslint/js`, `eslint-plugin-vue`, `typescript-eslint`, `prettier` devDependencies + `eslint.config.mjs` (banning unused vars, enforcing TS/Vue rules) and `"lint"` script in `frontend/package.json` + update `frontend/bun.lock`. *Builder Call:* If registry access fails or is restricted in CI/Docker build, implement an equivalent zero-dep TypeScript/Vue audit gate (`scripts/lint-frontend.mjs` verifying `vue-tsc --noEmit`, zero raw hex classes in `.vue`, zero hardcoded UI strings outside `vi.ts`, zero sibling-module imports) AND `eslint` whenever install succeeds.

### 4.2. Backend Refactoring, SSOT, Security & Resilience (`backend/`)

#### A. Shared Primitives & SSOT (`internal/shared/`)
1. **`internal/shared/contracts/contracts.go`:**
   - Centralize network modes (`NetworkModeLAN = "lan"`, `NetworkModePublic = "public"`, `NetworkModeHybrid = "hybrid"`).
   - Centralize quiz/room/game enums used across packages: `RoomStatusWaiting`, `RoomStatusPlaying`, `RoomStatusCompleted`, `RoomStatusClosed`; `NavSequential`, `NavFree`; `RevealImmediate`, `RevealOnQuestionEnd`, `RevealOnGameEnd`; `DifficultyEasy`, `DifficultyMedium`, `DifficultyHard`; `MemberStatusActive`, `MemberStatusLeft`, `MemberStatusKicked`; `TeamSignalSure = "signal_sure"`, `TeamSignalUnsure = "signal_unsure"`, `TeamSignalWait = "signal_wait"`, `TeamSignalAgree = "signal_agree"`; default team preset keys (`DefaultTeamPresets` returning neutral codes/keys or display defaults consistently handled across API/UI — see Builder Call #1 below).
   - Add `(p *Principal) IsGuestPrincipal() bool` method so guest checks are written once cleanly.
   - Add `UserRoleReader` and `QuizPlayableReader` (or shared `quizplay` helper package `internal/shared/quizplay` wrapping `QuestionFilter`, `PCGShuffle`, `LatencyClamp`, `ClampInt`, `RankFromAccuracy`) so `room` stops importing `internal/modules/game` via `game/room_exports.go`, and `room` stops running raw `SELECT role FROM users`.
   - Complete **100% GoDoc comments** on every exported constant/type/function.
2. **`internal/shared/security/`:**
   - Consolidate `GenerateSecretToken() (raw string, hash string, err error)` and `HashToken(raw string) string` (replacing duplicated token helpers across `auth`, `game`, and `room`), and `ComparePassword` / dummy Argon2id helper `DummyVerifyPassword()` for timing-safe unknown-user login paths.
   - Complete unit tests in `security_test.go` & `clock_test.go` & `errors_test.go`.
3. **`internal/shared/httpx/`:**
   - Consolidate `ParseUUIDParam(r *http.Request, key string) (uuid.UUID, error)` returning uniform `400 ERR_VALIDATION` across `admin`, `quiz`, `game`, `room`, and `media`.
   - Consolidate `ParsePaginationQuery(r *http.Request, defaultLimit, maxLimit int) (limit, offset int, err error)` returning uniform `400 ERR_VALIDATION` on invalid integer query params cleanly everywhere.
   - Consolidate `DecodeJSON(r *http.Request, dst any, allowEmpty bool) error` (handling chunked bodies cleanly instead of `r.ContentLength > 0` or `strings.Contains(err.Error(), "EOF")`).
   - Consolidate `WriteNoContent(w http.ResponseWriter)` & log `json.Encoder.Encode` failures cleanly in `WriteJSON`.
   - Complete GoDoc on `CookieSecureAuto`, `CookieSecureTrue`, `CookieSecureFalse`.
4. **`internal/modules/question/`:**
   - Add `DefaultSettings() contracts.QuestionSettings` (`medium`, `100`, `30`) used identically by `quiz/importer.go`, `quiz/service.go`, `game/scoring.go`, `game/mode.go`, `game/repository_pg.go`, `room/repository_pg.go`.
   - Deduplicate `buildCanonicalKey` (`fill_blank.go` & `matching.go`) and `BuildPublicPayload` (`true_false.go` & `short_answer.go`).
   - Remove dead `Registry.SupportedTypes` if unused or cover with unit tests if part of public API.

#### B. Config, Auth, Security & Operational Constants (`internal/platform/config`, `auth`, `cmd/server`)
1. **`platform/config/config.go`:**
   - Nest operational sub-configs (`HTTP`, `Database`, `RateLimit`, `Media`, `RoomRuntime`, `GameRuntime`) with sane defaults consolidated cleanly in `config.Config`.
   - **Credential Guard (Resolved):** When `NetworkMode == NetworkModePublic` or `(NetworkMode == NetworkModeHybrid && PublicBaseURL != "")`, `LoadFromEnv()` rejects default dev credentials in `DATABASE_URL` (`cobham_dev_pass`), `MINIO_SECRET_KEY` (`cobhamminio123`), and `JWT_SECRET` (weak/default/`<32` bytes), with no boolean bypass env flag; update `config_test.go`'s `public`/`hybrid` tests to supply strong test credentials. Leave `BOOTSTRAP_ADMIN_PASSWORD` empty by default in `LoadFromEnv()` (keeping `"ChangeMe123!"` dev fallback ONLY in `lan` mode and validating `len >= 12 && != "ChangeMe123!"` inside `bootstrap-admin` CLI command, so already-bootstrapped `public`/`hybrid` production containers restarting without `BOOTSTRAP_ADMIN_PASSWORD` in `.env` never fail startup). Note `server_integration_test.go` constructs `config.Config{}` directly in code and remains unaffected.
2. **`cmd/server/main.go`:**
   - Fix package comment (`// Package main ...`), replace `_ = roomSvc.TickDeadlines(ctx)` with `slog.Warn` error logging, require `http` or `https` scheme in `isOriginAllowed`, derive WS pumps' lifecycle context cleanly from server shutdown context instead of detached `context.Background()`.
3. **`auth/service.go`, `room` & `game` RoomCode Guest Guard:**
   - Execute `security.DummyVerifyPassword()` on missing user during `Login` to mitigate timing enumeration.
   - Enforce guest `RoomCode` scoping across ALL room REST methods **AND `ServeWS` (`room/handler.go`)**: if `caller != nil && caller.IsGuestPrincipal() && caller.RoomCode != ""` and `!strings.EqualFold(caller.RoomCode, room.Code)` -> reject `403 ERR_FORBIDDEN` before WS upgrade or REST mutation. `ListOpenRooms` (`GET /rooms`) remains browsable (filtering `lan`-only rooms as before). In `game/service.go` (`CreateSession` and session endpoints), reject guests holding a non-empty `caller.RoomCode` (`403 ERR_FORBIDDEN`).

#### C. Modular Splits & Resilience Fixes (`admin`, `auth`, `quiz`, `media`, `system`, `game`, `room`)
1. **Narrow Repository Interfaces & Eliminate Sibling Raw SQL:**
   - Add repository interfaces + PostgreSQL implementations (keeping `*sqlcgen.Queries` injected behind interfaces) in `admin`, `auth`, `quiz`, `media`, `system` so unit tests do not skip without Postgres/MinIO and hit real behavior.
   - Move `quiz` read queries used by `game` (`LoadQuizSource`) cleanly behind a `contracts.QuizSourceReader` port implemented by `quiz` repository/adapter rather than raw duplicate SQL inside `game/repository_pg.go`.
   - Inject `contracts.PolicyProvider` + `contracts.UserRoleReader` into `room.Service` (eliminating `room`'s direct import of `internal/modules/system` & `SELECT role FROM users`).
   - Add unit tests for `admin`, `auth`, `quiz`, `media`, `cmd/server` middlewares (`isOriginAllowed`, `corsMiddleware`, `rateLimitMiddleware`).
2. **Cohesive Sub-file Decomposition (preserving package exports):**
   - `internal/modules/room/`: organize `service.go` + `match_engine.go` into `room_crud.go`, `membership.go`, `match_lifecycle.go`, `match_answering.go`, `snapshot_presenter.go` (splitting 160–226L methods into small single-purpose helpers `< 80` lines with shallow nesting).
   - `internal/modules/game/`: organize `service.go` into `session_lifecycle.go`, `answer_submission.go`, `deadline_reconciler.go`, `snapshot_presenter.go` (`game/room_exports.go` removed!).
   - `internal/modules/quiz/`: organize `service.go` into `quiz_crud.go`, `topic_question.go`, `catalog.go` (`quiz/types.go` constants documented cleanly).
3. **Resilience, OpenAPI Sync & Error Uniformity:**
   - Remove `json:"shuffleSeed"` from `RoomSessionRecord.ShuffleSeed` (`json:"-"`) and delete dead `SubmitRoomAnswerInput.ClientSentAtMs` (server `clock.Clock` stays authoritative for anti-cheat latency scoring).
   - Propagate DB `json.Unmarshal`/`Marshal` errors cleanly instead of `_ =`; check `errors.Is(err, pgx.ErrNoRows)` explicitly in `ResolveRoomIDByCode`; pass structured `*slog.Logger` to `game.RedisHotStateCache` & `room.RealtimeBroker`; pass real request `ctx` (or `context.WithoutCancel(ctx)` with bounded timeout for detached cache cleanup with error logging) instead of `context.Background()`; add periodic TTL eviction sweep for `RealtimeBroker` in-memory fallback maps (`memStates`, `memDrafts`, `memSeq`, `presence`, `lastReveal`).
   - **Intentional Contract Alignments (`openapi.yaml` + code + tests):** Align `ERR_QUESTION_EXPIRED` and `ERR_PLAYER_ELIMINATED` to `409 Conflict` across ALL 3 room answer routes (`/rooms/{id}/answers`, `/rooms/{id}/team-draft`, `/rooms/{id}/team-lock`), matching `game/service.go`; replace raw `"match_not_completed"` error code in `room/service.go` with `apperr.Conflict(apperr.ErrConflict, map[string]any{"reason": "match_not_completed"})`; remove `shuffleSeed` from `RoomSessionRecord` in `openapi.yaml`.
   - **Resolved Signals & Team Presets Contract:** Standardize `ValidTeamSignals` and OpenAPI enum on canonical neutral keys (`signal_sure`, `signal_unsure`, `signal_wait`, `signal_agree`), accepting legacy Vietnamese aliases (`"Chắc chắn"`..`"Đồng ý"`) via `NormalizeTeamSignal` at inbound boundaries and normalizing outbound WS `team:signal` payloads to canonical keys; update `ws_test.go` and `roomViews.spec.ts` to assert canonical keys and translate display labels via `vi.ts` (`room.arena.signals.*`). Store canonical team preset names (`team_red`, `team_blue`, `team_yellow`, `team_green`) in `defaultTeamPresets` (rendering localized names via `vi.ts` `room.teams.presets.*` on match, or raw custom name if renamed by Host), updating `service_test.go`, `repository_test.go`, and `roomViews.spec.ts` to match.

---

### 4.3. Frontend Design System (`16-Bit Cyber Arcade Grid`) & `AGENTS.md` Hardening

#### A. Design Tokens (`frontend/src/style.css` & `frontend/src/shared/styles/cyber-theme.css`)
Replace `@fontsource/handjet`, `gba-theme.css`, and **all 730 raw hex tokens** with semantic CSS custom properties synced to `cobham-toolkit-OD/internal/cdp/pixeltheme.css`:
- **Surface Hierarchy (`0px` corners everywhere):**
  - `--cb-bg-deep: #080d17` (sidebar background, table header, recessed inputs, scrollbar track)
  - `--cb-bg-stage: #060b14` (page backdrop with `8px × 8px` cyan pixel grid lines `rgba(56, 189, 248, 0.045)`)
  - `--cb-bg-panel: #0e1626` (main dialogs/containers/modals + `8px × 8px` subtle grid)
  - `--cb-bg-header: #132038` (slim top utility bar, modal headers, card heads)
  - `--cb-bg-card: #111c30` (quiz cards, room cards, config tiles)
  - `--cb-bg-hover: #172742` (nav/row hover surface)
- **Steel Double-Bevel & Shadows (`2px` borders replacing `3px` black ink):**
  - `--cb-border-steel: #33507a`
  - `--cb-border-hi: #5b82b8` (inset top steel highlight)
  - `--cb-border-lo: #04070e` (outer crisp pixel shadow `3px 3px 0` / `6px 6px 0` + inset bottom depth `#09101d`)
- **Semantic Accents (WCAG AA/AAA verified contrast `>= 4.5:1`):**
  - Primary Action / Success / Active Nav: Emerald `--cb-emerald: #34f59a`, `--cb-emerald-border: #22c55e`, `--cb-emerald-bg: #0d3a2c`
  - Info / Interactive Nav / Focus: Cyan `--cb-cyan: #38bdf8`, `--cb-cyan-border: #0284c7`, `--cb-cyan-bg: #0b2d3f`
  - Featured / Play CTA / Streak: Amber `--cb-amber: #fbbf24`, `--cb-amber-border: #d97706`, `--cb-amber-bg: #2b1d07`
  - Danger / Kick / Eliminated: Crimson `--cb-crimson: #fda4af`, `--cb-crimson-border: #e11d48`, `--cb-crimson-bg: #2b1521`
  - Typography colors: `--cb-text: #e6f0ff`, `--cb-text-bright: #f8fafc`, `--cb-muted: #8fa8cc`
- **Typography:**
  - `--font-sans: "Be Vietnam Pro", system-ui, -apple-system, sans-serif` (drop `@fontsource/handjet` & redundant `@fontsource/noto-sans` imports so Vietnamese diacritics render cleanly across all headings, nav items, buttons, and cards!).
  - `--font-mono: ui-monospace, "Cascadia Mono", "Consolas", "Liberation Mono", monospace` (strictly for Room Codes, countdown timers, XP/score HUDs, status codes, URL pills, and keyboard shortcuts).
- **Primitive Component Classes (`.cb-*` replacing `.gba-*`):**
  - `.cb-frame` (`border: 2px solid var(--cb-border-steel)`, inset bevel highlight + `4px 4px 0 var(--cb-border-lo)`, `0px` corners)
  - `.cb-dialog` (`6px 6px 0 var(--cb-border-lo)` + `8px` cyan grid)
  - `.cb-card` (`background: var(--cb-bg-card)`, `2px solid var(--cb-border-steel)`, hover accent edge)
  - `.cb-btn` (`min-height: 2.75rem`, consistent font/height across toolbars — NO mixed Handjet/sans height jumps!, variants `.cb-btn-emerald`, `.cb-btn-cyan`, `.cb-btn-amber`, `.cb-btn-crimson`, `.cb-btn-ghost`, tactile `translate(1px, 1px)` active press disabled under `prefers-reduced-motion: reduce`)
  - `.cb-input`, `.cb-select`, `.cb-textarea` (`--cb-bg-deep`, `inset 2px 2px 0 var(--cb-border-lo)`, cyan `2px` focus ring)
  - `.cb-pill` / `.cb-badge` (compact high-contrast `2px` pixel status pills: `-emerald`, `-cyan`, `-amber`, `-crimson`, `-neutral`)
  - `.cb-progress-track` / `.cb-progress-fill` (segmented pixel bar like `cobham-toolkit-OD/visual-style.html`)
  - `.cb-section-head` (`border-bottom: 2px dashed var(--cb-border-steel)`)
  - Custom `8px` square pixel scrollbars (`::-webkit-scrollbar*`).

#### B. Modular Frontend Architecture (`AGENTS.md` §1, §2, §4, §5, §6, §7, §8, §10)
1. **Types & Store Helpers (`shared/types/`, `shared/constants/`, `shared/stores/`):**
   - Split `shared/types/api.ts` into `auth.ts`, `system.ts`, `quiz.ts`, `question.ts`, `game.ts`, `room.ts`, `admin.ts`, `common.ts` + barrel `index.ts`. Move `AuthPayloadWire`/`AdminCreateUserPayload`/mappers out of stores into `shared/types/`.
   - Centralize route paths & builder helpers in `shared/constants/routes.ts` and storage helpers in `shared/utils/storage.ts`.
   - Extract `runAsync(loadingRef, errorRef, fn)` in `shared/stores/storeHelpers.ts`; apply consistently across ALL stores (`adminStore`, `authStore`, `quizStore`, `gameStore`, and ALL 26 `roomStore` actions). Add 100% JSDoc on stores & types!
   - Add single-flight `bootstrapPromise` lock in `systemStore.bootstrap()`.
   - **Auth Session Probe & Router/Guest Flow (Resolved):** Keep `authStore.initSession()` unconditionally probing `POST /auth/refresh` on boot so cookie-only / pre-seeded HttpOnly browser sessions continue hydrating reliably without localStorage drift (browsers may log expected `401` network status on fresh anonymous load). Update `router/index.ts` `guestOnly` guard so signed-in registered accounts redirect to `/`, while ephemeral guests (`auth.isGuest`) CAN visit `/login` & `/register` cleanly (clearing the guest token automatically when authenticating as a registered account). In `PlaySetupView` / `HomeView`, if a room-scoped guest (`auth.user?.isGuest && auth.user.roomCode`) starts Solo play (`allowAnonymousSolo`), auto-clear the room-locked guest session first so `/sessions` does not fail with `403`. In `/join`, call `POST /rooms/join` directly (supporting optional passcode + nickname without forcing `/auth/guest`), while `/guest` (`GuestJoinView.vue`) continues supporting explicit guest identity creation (with `roomCode` optional for lobby-browse guests or specific room entry).
2. **Eliminate Cross-Module Coupling (`shared/components/` & `shared/composables/`):**
   - `shared/components/CyberModal.vue` backed by `reka-ui` (`DialogRoot`, `DialogPortal`, `DialogOverlay`, `DialogContent`, `DialogTitle`, `DialogDescription`, `DialogClose`) with unified dark backdrop, `Esc` support, focus trap, and `aria-labelledby`.
   - `shared/components/CyberConfirmModal.vue` replacing `window.confirm()` & unconfirmed deletes.
   - `shared/components/QrMatrixSvg.vue` rendering reactive declarative SVG rects from `qrEncoder.ts` matrix (zero `v-html`).
   - `shared/components/CyberSkeleton.vue` & `shared/components/CyberEmptyState.vue`.
   - `shared/components/question/` (`QuestionRenderer.vue` + 6 type renderers + media URL allowlist `isSafeMediaUrl` + extracted `parseBlankTokens` constant shared with `QuestionEditorForm`).
   - `shared/components/game/` (`GameTimerBar.vue`, `ScoreDeltaBanner.vue`, `AnswerRevealBox.vue` with localized keys fixing unused `vi.ts` reveal strings).
   - `shared/composables/`: `useClipboard.ts` (Clipboard API + `execCommand` HTTP LAN fallback + notice feedback), `useGameTimers.ts`, `useFreeSheetDrafts.ts`, `useQuestionDragSort.ts` (`SortableJS` lifecycle encapsulated cleanly out of `.vue`), `useQuizPermissions.ts`, `useCountdownClock.ts`.
3. **Component Decomposition & Complete i18n (`frontend/src/shared/i18n/vi.ts`):**
   - Decompose `GameSessionView.vue` (797L) → uses `useGameTimers`, `useFreeSheetDrafts`, `SessionHudBar.vue`, `SessionFreeSheetNav.vue`, `CyberModal`.
   - Decompose `PlaySetupView.vue` (664L) → `ModeSelectionGrid.vue` + `PlayRulesPanel.vue` (Basic mode/difficulty upfront + collapsible Advanced rules).
   - Decompose `QuestionEditorForm.vue` (658L) → `modules/quiz/components/editors/` (`ChoiceEditor.vue`, `TrueFalseEditor.vue`, `ShortAnswerEditor.vue`, `FillBlankEditor.vue`, `MatchingEditor.vue` **with row delete buttons!**) + `QuestionMetaPanel.vue` (Right Panel in 3-Pane Builder).
   - Decompose `HomeView.vue` (520L) → clean focused Home using `<AppShell>` + `<QuizCard>` (`shared/components/QuizCard.vue`, max 3 essential meta cues + 2 primary actions + link to `/quizzes/:id`).
   - Fix `QuizImportExportModal.vue` (`Blob` export extracted to `shared/utils/download.ts`), `RoomLobbyPanel.vue` (`CyberModal` for QR + `useClipboard`), `MultiplayerArenaPanel.vue` (neutral `signal_*` keys + `t()`).
   - Update `frontend/index.html` title to Vietnamese (`Cobham Quiz — Tạo đề, Ôn thi & Đấu trường Trực tuyến`) + remove remaining 13 copy leaks & unused keys in `vi.ts`.

#### C. 5-Layout Sitemap & Route Structure (Grounded Strictly in Existing Wave 1 APIs — Zero SQL Migrations)
| Route | Name | Layout | Access / Exact Data Backing (No New Endpoints) |
|---|---|---|---|
| `/` | `home` | `PublicLayout` | Compact Cyber Hero CTA + Live Open Rooms Strip (`GET /rooms`) + Featured/Discover Catalog (`GET /quizzes`, no duplicated 7 category tiles!) |
| `/explore` | `explore` | `PublicLayout` | Search (`search`), Category (`category`) via `GET /quizzes`, PLUS client-side `"Chơi được ngay"` filter (`questionCount > 0 && status === 'published'`), Grid/List toggle & client-side sort over loaded catalog page (`Mặc định`, `Nhiều câu hỏi`, `Tên A-Z`). (Quiz-level `difficulty` filter waits for Wave 2 schema). |
| `/quizzes/:id` | `quiz-detail` | `PublicLayout` | Quiz Metadata, Topic Breakdown, Preview toggle (`GET /quizzes/:id`), `[Chơi Solo]`, `[Mở phòng]`, owner `[Chỉnh sửa]` / `[Nhân bản]` |
| `/rooms` | `room-directory` | `PublicLayout` | Open rooms list (LAN vs WAN badge) + Quick Join Card (`POST /rooms/join`) |
| `/join` | `join-game` | `PublicLayout` | Focused room-code + nickname + optional passcode join calling `POST /rooms/join` directly (preserving passcode support without room-locked `/auth/guest` JWT) |
| `/library` | `library` | `DashboardLayout` | `GET /quizzes?mine=true` with client-side status tabs (`Tất cả`, `Đã xuất bản`, `Bản nháp`, `Lưu trữ` read-only view of `'archived'` rows; Publish/Edit/Duplicate/Delete via existing APIs) + library KPI cards (`Số đề của tôi`, `Đã xuất bản`, `Tổng câu hỏi`) |
| `/history` | `game-history` | `DashboardLayout` | Signed-in dual-tab Match History (`Chơi đơn` via `GET /sessions/history` & `Phòng đấu` via `GET /rooms/history`) + per-tab summary KPI tiles computed cleanly over loaded results (`total` count + avg accuracy % + best score) |
| `/quizzes/new`, `/quizzes/:id/edit` | `quiz-new`, `quiz-edit` | `BuilderLayout` | Fullscreen 3-Pane Workspace (Top Toolbar · Left Question Navigator · Center Question Editor · Right Config/Media Panel) |
| `/play/:quizId` | `play-setup` | `GameplayLayout` | Centered Mode Selection Grid + Progressive Basic/Advanced Rules |
| `/sessions/:id` | `game-session` | `GameplayLayout` | Fullscreen Focus Arena (HUD · Question · Answers · Free-Sheet Matrix · Pause/Finish `CyberModal`) |
| `/sessions/:id/result` | `game-result` | `GameplayLayout` | Podium / Rank KPI Tiles · Topic Breakdown · Filterable Question Review |
| `/rooms/:code` | `room-play` | `GameplayLayout` | Multiplayer Lobby (Copyable Code HUD, Dual WAN/LAN QR modal, Teams, Settings) + Active Arena + Match Leaderboard & Results |
| `/admin` | `admin` | `AdminLayout` | Policy (`allow_wan_rooms`, Registration, Capabilities) · Users · Categories · Audit Logs (responsive cards on `<768px`) |
| `/login`, `/register`, `/guest` | `login`, `register`, `guest` | `AuthLayout` | Centered Cyber Command Window (`max-width: 440px`); `/login` & `/register` redirect signed-in non-guest users while allowing ephemeral guests |
| `/:pathMatch(.*)*` | `not-found` | `PublicLayout` | Localized 404 Cyber Frame with return-home action |

---

## 5. Verification Plan
1. **Static & Formatter Gates:**
   - `gofmt -l backend/` returns empty output; `golangci-lint` (if installed) or `go vet ./...` passes with 0 issues.
   - Zero raw hex color literals (`#[0-9a-fA-F]{3,8}`) inside `.vue` templates; zero legacy `.gba-*` classes or shims; zero `v-html`; zero cross-module sibling imports; OpenAPI script verifies 100% route/schema/error-enum parity.
2. **Backend Full Suite:**
   - Both unit-only (`go test -race -count=1 ./...`) and live Postgres+Redis integration (`TEST_DATABASE_URL=... TEST_REDIS_URL=... go test -count=1 -race ./...`) pass with 0 failures, including new unit coverage for `admin`, `auth`, `quiz`, `media`, `security`, `clock`, `errors`, `RoomCode` guest isolation across REST + `ServeWS` + `game`, `409` status parity, `ShuffleSeed` omission, and `config` non-default credential enforcement.
3. **Frontend Suite & Build:**
   - Refactor existing frontend unit/component specs (`HomeView.spec.ts`, `AdminDashboardView.spec.ts`, `gameViews.spec.ts`, `QuestionEditorForm.spec.ts`, `QuestionRenderer.spec.ts`, `QuizBuilderModals.spec.ts`, `roomViews.spec.ts`, `App.spec.ts`, `router.spec.ts`) to match `.cb-*` classes and the 5-layout `/`, `/explore`, `/quizzes/:id`, `/library`, `/history` routes (removing obsolete `.gba-*` / raw-hex assertions cleanly), PLUS add specs for `adminStore`, `roomSocket`, `QuizDetail`, `JoinGame`, and `MediaUploader`.
   - `NO_COLOR=1 CI=true bun run test` passes ALL Vitest specs with **0 stderr warnings and 0 stderr errors** (`HomeView.spec.ts` included!).
   - `bun run build` (`vue-tsc --noEmit && vite build`) + lint verification exit `0`.
4. **Live Docker & Visual Verification (`1440×900` & `375×812`):**
   - Rebuild stack from merged `main` (`./scripts/start-lan.sh --detached` + `proxy-lan` reload), verify all health/network endpoints, and inspect Playwright screenshots across `/`, `/explore`, `/quizzes/:id`, `/rooms`, `/join`, `/login`, `/admin`, `/quizzes/new`, and `/play/:id` at Desktop (`1440px`) and Mobile (`375px`) verifying zero horizontal overflow (`scrollWidth <= clientWidth`), compact `<72px` header/bottom-nav on mobile, crisp contrast, and clean Cyber Arcade Grid alignment with `cobham-toolkit-OD`.

