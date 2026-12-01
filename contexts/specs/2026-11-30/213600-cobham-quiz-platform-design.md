# Cobham Quiz Platform — Official Design Specification

## 1. Intent & Why

Build **Cobham Quiz**, a unified, browser-based Quiz Platform (`Create · Play · Compete · Collaborate`) that replaces the current single-course static React client (`src/App.tsx`, `src/lib/quizEngine.ts`, `src/data/questions.json`) in this repository.

Instead of implementing separate applications or hardcoded conditionals for each quiz format, the system is built around a **Core Quiz Engine** composed of three decoupled backend engines:

1. **Question Engine** — polymorphic question schemas, validation, secret-stripping, and grading via a Registry + Strategy pattern.
2. **Game Engine & Scoring Pipeline** — data-driven `SessionRules`, lifecycle management, and configurable scoring decoupled from individual question types.
3. **Realtime Session & Room Engine** — server-authoritative WebSocket synchronization, Redis hot state, reconnection recovery, and team coordination.

The platform serves **combined educational study and live competition/collaboration** over a standard web browser (zero desktop/mobile installation required), running seamlessly in both **Private LAN (offline-capable)** and **Public Internet** deployments, and seeding the existing 120-question bank (*Thanh toán quốc tế trong du lịch*, `FTS702047`) as ready-to-play initial content.

---

## 2. Goals, Non-Goals, and Anti-Goals

### Goals (MVP)
- **Browser-first Web App**: Zero-install client accessible on desktop, tablet, and phone via URL or QR code.
- **Dual Network Readiness (LAN + Public)**: Single reverse-proxy entrypoint with relative URLs, offline-bundled fonts/assets, LAN IP QR resolution, and environment profiles (`lan` vs `public`).
- **Dual Participation Model (Accounts + Guest) with Admin-Configurable Access**:
  - **Guest** joins live rooms quickly with Room Code (+ optional Passcode) and nickname (subject to Admin policy).
  - **Registered Accounts** (`player`, `creator`, `admin`) with Admin-configurable capabilities (e.g., whether `player` can host rooms or author quizzes, and whether anonymous Solo play is enabled).
- **Dedicated Admin Dashboard (`/admin`)**: Separate governance area for managing user accounts, controlling registration policy (`open` / `closed` / `approval`), managing content categories (`quiz_categories`), and configuring role/guest/anonymous-solo access policies live without code changes.
- **Config-Driven Gameplay Rules (`SessionRules`)**: Quiz Creators, Solo Players, and Room Hosts configure navigation (`free_sheet` vs `sequential_locked`), answer mutability, timer scope, reveal timing, survival lives (`maxLives`), team answer policy (`consensus_coop` vs `aggregate_battle`), and host participation per session, backed by compatibility validation in the engine.
- **Quiz Management & Builder**: Create/edit/duplicate/publish quizzes, assign content genres (`quiz_categories` + tags) and intra-quiz topics (`quiz_topics`), JSON import/export, media uploads (S3-compatible/MinIO), and live preview.
- **6 MVP Question Types**: `single_choice`, `multiple_choice`, `true_false`, `short_answer`, `fill_blank`, `matching`.
- **MVP Game Modes + Rule-Unlocked Variants**: `classic`, `practice`, `time_attack`, `speed_race`, `one_vs_one` (1v1), and `team_coop` (Team Co-op đồng đội, plus **Team Battle** via `teamAnswerPolicy` and **Survival / Knockout** via `maxLives`).
- **Server-Authoritative Correctness**: Answers, timers, lives, and scores are validated and computed exclusively on the Go server, including when the Room Host also participates as a player.

### Non-Goals (Deferred Beyond MVP)
- Multi-tenant SaaS / organization isolation (v1 is single-organization Public or Self-hosted).
- P1/P2 interactive & media question types requiring specialized editors/UI (`ordering`, `drag_drop`, `image_choice`, `audio`, `video`, `crossword`, `word_search`, `hotspot`, `ranking`).
- Advanced round/board/story/wager game modes (`millionaire`, `jeopardy`, `treasure_hunt`, `escape_room`, `battle_royale`, `majority_guess`, `betting`, `confidence`, `adaptive`).
- Full gamification (XP, levels, badges, daily challenges, seasonal events) and AI Quiz Generator.
- Native desktop/mobile packaging (Wails, Electron, Tauri).

### Anti-Goals
- **No mode/type coupling**: Never branch scoring or question rendering inside `if mode == ... && type == ...` chains.
- **No contradictory rule states**: Never allow `allowAnswerChange: true` combined with `revealTiming: 'immediate'`, `maxLives > 0` combined with `navigationMode: 'free_sheet'`, or expose `answer_schema` to a playing Host during an active match.
- **No answer leakage**: Never ship `answer_schema` or correct option flags in question-delivery payloads prior to authorized reveal.
- **No internet dependency in LAN mode**: Never rely on external CDNs (such as Google Fonts in legacy `index.html`) or mandatory third-party OAuth to boot or play.
- **No RAM-only live game state**: Never keep active multiplayer session state exclusively inside a single Go process's memory without Redis backing and sequence recovery.

---

## 3. Constraints & Repository Context

- **Current Workspace State**: `cobham-quiz` currently contains a client-only React 19 + Vite + TypeScript app (`package.json`, `src/App.tsx`, `src/lib/quizEngine.ts`, `src/lib/storage.ts`, `src/data/questions.json`). Legacy React code remains preserved in git history (`15b02be`) and is replaced cleanly at root by `backend/`, `frontend/`, `deploy/`, `scripts/`, and `docker-compose.yml`.
- **Target Runtime & Stack**:
  - **Backend**: Go (`1.27+`), `chi`, `pgx`, `sqlc`, `golang-migrate`, `coder/websocket`, `go-redis`, `go-playground/validator`, structured `slog`/`zap`.
  - **Frontend**: Vue 3, TypeScript, Vite, Pinia, Vue Router, Tailwind CSS, Reka UI / shadcn-vue, GSAP / Motion for Vue, SortableJS, local QR rendering, bundled `lucide-vue-next` icons and self-hosted fonts (`Be Vietnam Pro`, `Noto Sans`).
  - **Data & Infra**: PostgreSQL (JSONB + relational core), Redis (hot session state, leaderboards, drafts, sequence/idempotency), MinIO (S3-compatible media), Nginx or Caddy (single-origin reverse proxy), Docker Compose.
- **Repository Standards (`AGENTS.md`)**:
  - **SSOT**: Single authoritative source for enums, API routes, error codes, and OpenAPI/JSON schemas.
  - **Modular Decoupling**: Feature modules in Go (`internal/modules/*`) and Vue (`src/modules/*`) must not import sibling module internals; cross-module communication flows through narrow interfaces and domain events.
  - **i18n**: Backend returns structured error codes + metadata (`code`, `params`); frontend owns localized user-facing copy (default Vietnamese `vi`, structured for multi-locale expansion).
  - **Documentation & Testing**: GoDoc on exported Go APIs, JSDoc on exported TS APIs, deterministic tests via injected clocks and seeded RNGs.

---

## 4. Architectural Approaches Considered

Two weak alternatives were discarded upfront: **Microservices** (unnecessary network latency and distributed state complexity when Game Engine and Room Manager share hot session state) and **parallel React + Vue frontends** (doubles maintenance for Quiz Builder and Question Renderers).

Three realistic approaches were evaluated:

1. **Approach 1 (Selected): Clean Monorepo (`backend/` Go Modular Monolith + `frontend/` Vue 3) with Full MVP Infra (PostgreSQL + Redis + MinIO + Proxy) in Docker Compose**
   - Replaces the React root cleanly while importing `src/data/questions.json` as initial seed data and preserving its study workflows (`topic`, `wrong`, `flagged`, `practice`, `exam`, option/question shuffling).
   - Implements Redis-backed hot session state, monotonic event sequences, idempotency keys, and MinIO media proxying from Day 1.
   - *Trade-off*: Slightly heavier initial Phase 1 compose setup than Postgres-only, but eliminates Phase 4 rewrites when adding WebSocket reconnection, multi-instance state, and media uploads.

2. **Approach 2: Postgres-Only Monolith (In-Memory Go Room Actors + Local Disk First, Redis/MinIO Later)**
   - Faster week-1 local iteration with a single database dependency, *but* loses in-progress multiplayer sessions on backend restart and forces state serialization rework before robust reconnect/scaling.

3. **Approach 3: Staged Strangler Migration (Keep React Running Alongside Go + Vue 3)**
   - Preserves the legacy React UI at `/` until Vue 3 reaches parity, *but* duplicates Vite/TS build chains, proxy routing, and cleanup effort.

---

## 5. Quiz Taxonomy & Extensibility Map

The platform models quiz variety across **content genres** (`quiz_categories` + `tags`) and **three orthogonal gameplay axes** (**Question Types × Game Modes × Session Modes**) so future formats plug into the existing Core Quiz Engine without architectural rewrites.

### 5.1. Content Genres (`quiz_categories` & `tags`)

Separate from intra-quiz `quiz_topics`, quizzes belong to a platform-wide category (`quiz_categories`, seeded at startup and manageable by Admin in `/admin`) plus free-form searchable `tags`:

- `study` — Học tập & Ôn thi *(initial home for the seeded 120-question TTTDQT bank)*
- `general` — Kiến thức tổng hợp
- `tech` — Khoa học & Công nghệ
- `language` — Ngoại ngữ
- `business` — Kinh tế & Nghiệp vụ
- `entertainment` — Giải trí & Đố vui
- `other` — Khác

### 5.2. Axis 1 — Question Types (15 Types: 6 MVP + 9 Post-MVP)

| Type | Phase | Priority | Engine / Renderer Strategy |
| :--- | :--- | :--- | :--- |
| `single_choice` | **MVP (Phase 2)** | P0 | `QuestionTypeHandler` + `SingleChoiceRenderer` |
| `multiple_choice` | **MVP (Phase 2)** | P0 | `QuestionTypeHandler` + `MultipleChoiceRenderer` (supports `partialCredit`) |
| `true_false` | **MVP (Phase 2)** | P0 | `QuestionTypeHandler` + `TrueFalseRenderer` |
| `short_answer` | **MVP (Phase 2)** | P0 | Shares Unicode/normalization matcher with `fill_blank`, single concise input UI |
| `fill_blank` | **MVP (Phase 2)** | P0 | Inline segment blanks + normalized `acceptedAnswers[]` + optional `partialCredit` |
| `matching` | **MVP (Phase 2)** | P1 | Left/Right pairs (with optional unused distractors) + click/SortableJS UI |
| `ordering` | Phase 5 | P1 | Ordered list submission + SortableJS sequence validation |
| `drag_drop` | Phase 5 | P1 | Zone-to-token mapping JSONB + Drag-and-drop canvas |
| `image_choice` | Phase 5 | P1 | Reuses choice evaluator with MinIO image option payloads |
| `audio` | Phase 5 | P2 | Media-backed prompt (`mediaAssetId`) + playback controls + choice/text evaluation |
| `video` | Phase 5 | P2 | Media-backed prompt (`mediaAssetId`) + video segment cue + evaluation |
| `crossword` | Phase 5 | P2 | Grid/clue matrix schema + multi-word validator |
| `word_search` | Phase 5 | P2 | Letter-matrix coordinate path validator |
| `hotspot` | Phase 5 | P2 | Image + polygon/circle region hit-test (`x, y` normalized coordinates) |
| `ranking` | Phase 5 | P2 | Preference/priority rank submission + rank-distance or consensus evaluation |

### 5.3. Axis 2 — Game Modes (6 Groups, 22 Modes)

| Group | Mode | Phase | How Engine Delivers It |
| :--- | :--- | :--- | :--- |
| **Solo** | `classic` | **MVP** | `SessionRules` preset (`sequential_locked` or `free_sheet`, fixed/difficulty points) |
| **Solo** | `practice` | **MVP** | Study preset (`all/topic/wrong/flagged`, immediate feedback/explanation, `user_question_progress`) |
| **Solo / Room** | `time_attack` | **MVP** | `whole_session` countdown (`free_sheet` exam-style or `sequential_locked` blitz) |
| **Solo / Room** | `survival` | **MVP (via rule)** | Unlocked immediately by setting `SessionRules.maxLives > 0` (e.g., 1 or 3 lives) |
| **Interactive** | `matching` / `ordering` / `drag_drop` | **MVP (`matching`)** / Phase 5 | Driven automatically by `QuestionTypeHandler` + interactive renderers inside any session |
| **Competitive** | `speed_race` | **MVP** | Synchronous room, `per_question` timer, `speedBonusMode: 'per_question'`, live leaderboard |
| **Competitive** | `one_vs_one` (1v1) | **MVP** | 2-contestant room, live opponent progress indicator, score→accuracy→latency tie-break |
| **Competitive** | `knockout` | **MVP (via rule)** / Phase 5 | Basic elimination unlocked via `maxLives` + `stopOnLastSurvivor`; bracketed waves in Phase 5 |
| **Competitive** | `team_battle` | **MVP (via rule)** | Unlocked in team rooms via `teamAnswerPolicy: 'aggregate_battle'` (sum or avg) |
| **Competitive** | `battle_royale` | Phase 5 | Multi-round elimination + `EliminationPolicy` hook |
| **Round-based** | `millionaire` | Phase 5 | Escalating difficulty tiers, lifelines & safe-haven checkpoints via `RoundHandler` |
| **Round-based** | `jeopardy` | Phase 5 | Category × point value board selection state via `RoundHandler` |
| **Round-based** | `treasure_hunt` | Phase 5 | Sequential clue nodes & map unlock progression via `ProgressionUnlockHook` |
| **Round-based** | `escape_room` | Phase 5 | Puzzle lock dependencies & shared inventory via `ProgressionUnlockHook` |
| **Social** | `live_quiz` | **MVP** | Host-paced room (`hostParticipates: false`) with synchronous reveal & leaderboard |
| **Social** | `team_coop` | **MVP** | Team consensus mode (`teamAnswerPolicy: 'consensus_coop'`, draft sync, majority/captain lock) |
| **Social** | `majority_guess` | Phase 5 | Evaluates against live crowd plurality via `MajorityConsensusHook` |
| **Special** | `betting` | Phase 5 | Pre-question point wager via `WagerConfidenceHook` |
| **Special** | `confidence` | Phase 5 | Confidence tier multiplier + penalty via `WagerConfidenceHook` |
| **Special** | `adaptive` | Phase 5 | Dynamic next-question difficulty routing via `AdaptiveQuestionSelector` |

### 5.4. Axis 3 — Session Modes (5 Organization Models)

- **MVP**: `Solo`, `Multiplayer` (independent players), `Team` (1-team Co-op or multi-team Co-op/Battle), `Host & Participants` (supporting both moderator-only and playing-host modes).
- **Phase 5**: `Asynchronous` (deadline-based challenge links without simultaneous online presence).

### 5.5. Engine Extension Hooks (Narrow Interfaces)

To ensure Phase 5 modes require only new plugin implementations rather than modifying core session orchestration:
- `RoundHandler`: Manages multi-round structure, board state (Jeopardy), lifelines/checkpoints (Millionaire).
- `EliminationPolicy`: Handles life counters (`maxLives` in MVP) and multi-wave cutoffs (`Knockout`, `Battle Royale`).
- `WagerConfidenceHook`: Captures pre-answer wager or confidence tiers and feeds multipliers into `ScoringPipeline`.
- `ProgressionUnlockHook`: Evaluates clue/lock dependencies before exposing next nodes (`Treasure Hunt`, `Escape Room`).
- `AdaptiveQuestionSelector`: Picks next question dynamically based on rolling accuracy/difficulty (`Adaptive`).
- `MajorityConsensusHook`: Aggregates crowd distribution for grading (`Majority Guess`).

---

## 6. System Architecture & Decoupled Components

### 6.1. Repository Layout

```text
cobham-quiz/
├── backend/
│   ├── cmd/
│   │   └── server/main.go          # HTTP + WS server & optional CLI subcommands (migrate, seed, bootstrap-admin)
│   ├── internal/
│   │   ├── platform/               # database (pgx), redis, websocket, storage (S3/MinIO), config, logger, ratelimit
│   │   ├── shared/                 # errors, events, clock, rng, protocol envelopes, shared value types
│   │   └── modules/
│   │       ├── auth/               # JWT + refresh cookies, guest tokens, access policy & registration guard
│   │       ├── admin/              # user lifecycle management, system access policy, categories CRUD, audit log
│   │       ├── user/               # profiles, user_question_progress (wrong/flagged/mastered), history
│   │       ├── quiz/               # quiz CRUD, categories, quiz_topics, import/export, publish/duplicate
│   │       ├── question/           # QuestionTypeHandler registry, validation, secret stripping, grading
│   │       ├── game/               # GameEngine, SessionRules validation, lifecycle, GameMode strategy registry
│   │       ├── scoring/            # ScoringPipeline & configurable scoring rules
│   │       ├── room/               # Room codes, passcodes, lobby lock, host-as-player/moderator, WS hub
│   │       ├── team/               # Team roster, consensus_coop (draft/vote/lock) & aggregate_battle scoring
│   │       ├── result/             # Score reports, topic breakdown, session analytics
│   │       └── media/              # Upload validation, MinIO/S3 persistence, /media/* streaming
│   ├── migrations/                 # golang-migrate SQL migrations
│   ├── queries/                    # sqlc SQL queries + generated Go code
│   ├── seeds/                      # Seed datasets (categories + migrated 120 TTTDQT questions)
│   ├── api/openapi.yaml            # SSOT REST API specification
│   └── Dockerfile
├── frontend/
│   ├── src/
│   │   ├── app/                    # router (with capability & admin guards), layouts, i18n setup
│   │   ├── modules/
│   │   │   ├── auth/               # login, register (respects registration_mode), guest join
│   │   │   ├── admin/              # dedicated Admin Dashboard (users, access policy, quiz categories, audit logs)
│   │   │   ├── dashboard/          # home, discover quizzes (category/tag filters), personal history & review
│   │   │   ├── quiz/               # builder, topic manager, editor, JSON import/export, preview
│   │   │   ├── question/           # QuestionRenderer registry (6 MVP types)
│   │   │   ├── game/               # game arena (free-sheet grid & sequential stepper), timer sync, lives/Co-op HUD
│   │   │   ├── room/               # lobby, QR invite modal, team assignment, host controls
│   │   │   └── result/             # summary, topic breakdown, retry wrong/same
│   │   └── shared/                 # API client, WS client, Pinia stores, UI primitives, i18n dictionary
│   ├── public/fonts/               # Self-hosted Be Vietnam Pro & Noto Sans WOFF2
│   └── Dockerfile
├── deploy/
│   ├── proxy/                      # Nginx / Caddy templates for LAN & Public
│   └── env/                        # .env.lan.example, .env.public.example
├── scripts/                        # Helper launchers (e.g., start-lan.sh detecting host LAN IP)
└── docker-compose.yml
```

### 6.2. LAN & Public Co-op Networking Architecture

All traffic enters through a **single reverse proxy** (Nginx for LAN/custom TLS or Caddy for automatic HTTPS in Public) so frontend, API, WebSocket, and media share **one origin**:

- `/` → Vue 3 static SPA
- `/api/v1/*` → Go HTTP API
- `/ws` → Go WebSocket gateway (`Upgrade` headers + long read/idle timeout)
- `/media/*` → Proxied MinIO/backend media endpoint (no direct MinIO port exposure required)

Key LAN & Public guarantees:
1. **Zero hard-coded hosts in frontend**: Vue uses relative URLs (`/api/v1/...`, `/media/...`) and builds the WebSocket endpoint dynamically from `window.location` (`ws:` on HTTP LAN, `wss:` on HTTPS Public). One build runs unmodified on both environments.
2. **Offline-safe asset bundling**: Fonts (`Be Vietnam Pro`, `Noto Sans`), icons, UI assets, and QR code SVG/Canvas generation are bundled locally in `frontend/`. No external CDN links.
3. **Accurate QR & Join URLs (`GET /api/v1/system/network-info`) — `[Quyết định đề xuất / Builder Call]`**:
   - In `public` mode, uses `PUBLIC_BASE_URL`.
   - In `lan` mode, Docker bridge networks on macOS/Windows (and default Linux bridge) hide the host's physical Wi-Fi/LAN IP from inside containers. Therefore:
     - Provide `LAN_HOST_IP` in `.env.lan` plus a lightweight host launcher script (`scripts/start-lan.sh`) that detects the host machine's active private IPv4 and exports `LAN_HOST_IP`, alongside an optional Linux `network_mode: host` compose override.
     - If `LAN_HOST_IP` is unset and the container only observes loopback or bridge (`127.0.0.1`, `172.17.x.x`) addresses, `network-info` flags `needsHostIpConfirmation: true`; the Lobby QR modal uses `window.location.origin` whenever accessed via a non-localhost IP and provides a one-click editable host-IP override if the Host opened `http://localhost` so QR codes never silently encode `localhost`.
4. **Environment Profiles (`APP_NETWORK_MODE=lan|public`)**:
   - `lan`: HTTP permitted (`COOKIE_SECURE=false`), WebSocket origin check accepts local host and private LAN subnets, OAuth disabled cleanly, Guest + local account login primary, rate limiting keyed primarily by `(sessionId, playerId, userId)` with a high shared-IP ceiling so classroom/Wi-Fi NAT groups are never falsely throttled.
   - `public`: HTTPS enforced (`COOKIE_SECURE=true`, `SameSite=Lax`), strict `ALLOWED_ORIGINS`, tighter IP + account rate limits, Postgres/Redis/MinIO ports bound strictly to internal Docker network.
5. **Private Room Protection & Clock Sync**:
   - Live rooms support optional **passcode** and **host lobby lock** to block uninvited guests when exposed publicly.
   - Every `question:show` and `game:start` event carries `serverTime` (UTC) and `deadline` (UTC); frontend computes `clockOffsetMs = serverTime - Date.now()` so Host and player countdown timers align despite local device clock skew.
   - WebSocket heartbeat (`ping/pong` every 15s) plus `lastSequence` state resync from Redis handles brief Wi-Fi drops.

---

## 7. Core Domain & Engine Specifications

### 7.1. Authentication, Config-Driven Access Policy & Admin Dashboard (MVP)

**Roles**:
- `guest` (ephemeral room-scoped token with nickname + room membership)
- `player` (standard registered account)
- `creator` (content author / elevated account)
- `admin` (full system governance via `/admin` Dashboard)

**Admin-Managed Access & Capability Policy (`system_settings.access_policy` JSONB)**:
Rather than hardcoding fixed feature gates per role, backend authorization middleware reads a cached-in-Redis, persisted-in-PostgreSQL policy editable live from the **Admin Dashboard**:
- `registration_mode`: `'open'` (self-signup active immediately) | `'closed'` (public `/register` disabled; only Admin creates accounts) | `'approval'` (self-signup creates `pending` user awaiting Admin approval).
- `default_registered_role`: `'player'` | `'creator'` (default `'player'`).
- `allow_guest_join`: `boolean` (whether unauthenticated Guests can join rooms via Room Code; default `true`).
- `allow_anonymous_solo`: `boolean` (whether unauthenticated visitors can browse public quizzes and play Solo using browser `localStorage`; default `true` in open study setups, toggled `false` by Admin to make the entire platform private/login-only).
- `role_capabilities`: configurable capability flags per role (`player`, `creator`):
  - `can_create_quiz`: default `creator: true`, `player: false` (Admin can enable for `player` if desired).
  - `can_host_room`: default `creator: true`, `player: true` (so friends with normal `player` accounts can open `1v1` / `team_coop` / `speed_race` rooms on public quizzes immediately; Admin can tighten to `creator`-only anytime).
  - `can_play_public_solo`: default `player: true`, `creator: true`.

Exposed via `GET /api/v1/system/capabilities` (publicly readable global flags: `registration_mode`, `allow_guest_join`, `allow_anonymous_solo`) and `GET /auth/me` (effective capabilities for the current user). Enforced authoritatively on every Go endpoint.

**Bootstrap Admin**: Seeded deterministically on startup from env (`BOOTSTRAP_ADMIN_EMAIL`, `BOOTSTRAP_ADMIN_PASSWORD`) if no admin exists yet (or via CLI `bootstrap-admin`).

**Admin Dashboard (`/admin`) Capabilities (MVP)**:
- **Access & Registration Policy Panel**: Live toggle/selector for `registration_mode` (`open` / `closed` / `approval`), `default_registered_role`, `allow_guest_join`, `allow_anonymous_solo`, and the `role_capabilities` matrix (`can_host_room`, `can_create_quiz`, etc.).
- **Account Management Table**: Search & filter by email/username, role, and status (`active`, `pending`, `disabled`); create account manually; approve pending users; change role; disable/re-enable account (revoking active refresh tokens immediately); reset password; inspect summary activity (quizzes owned, sessions played).
- **Content Category Manager**: Create, rename, reorder, and retire `quiz_categories` shown in Quiz Builder and Discover filters.
- **Audit Trail**: Persist `admin_audit_logs` (`actor_id`, `action`, `target_id`, `payload`, `created_at`) for every admin mutation.

### 7.2. Question Engine & Quiz Management (6 MVP Types)

**Quiz Organization & Visibility — `[Quyết định đề xuất / Builder Call]`**:
- **Categories vs. Internal Topics**: Global catalog uses `quiz_categories` + searchable `tags`, while each Quiz can optionally own internal `quiz_topics` (`id`, `quiz_id`, `order_index`, `title`, `description`) with optional `questions.topic_id` FK. This directly preserves TTTDQT's 5-topic structure, topic-scoped Practice, and `topic_breakdown` analytics.
- **Visibility & Cross-Creator Reuse**: Quizzes support `visibility`: `'public'` (visible in Discover), `'unlisted'` (playable via direct link/room), `'private'` (owner/admin only). Any permitted user/Host can play or host a room from a `published` + `public` quiz. Raw `GET /quizzes/:id/export` (which includes `answer_schema`) is restricted to quiz owner and `admin`; `POST /quizzes/:id/duplicate` is allowed for owner, `admin`, or on `public` quizzes when `allow_clone = true`. `admin` can moderate/unpublish/delete any quiz.
- **Immutable Session Snapshots**: Starting any Solo or Room session snapshots the selected question payloads, `answer_schema`, `topic` title, and `settings` into `session_questions` (`source_question_id` nullable FK `ON DELETE SET NULL`) so editing or deleting a quiz later never corrupts active matches or historical `game_results`.

**Question Engine (`QuestionTypeHandler` Interface)**:
Stored in PostgreSQL `questions` using JSONB (`content`, `answer_schema`, `settings`), validated and graded through:

```go
type QuestionTypeHandler interface {
    Type() string
    ValidateDefinition(content json.RawMessage, answerSchema json.RawMessage) error
    BuildPublicPayload(content json.RawMessage, shuffleSeed int64, shuffleOptions bool) (json.RawMessage, error)
    Evaluate(answerSchema json.RawMessage, submission json.RawMessage) (EvaluationResult, error)
    CanonicalKey(submission json.RawMessage) (string, error) // Normalized hash/key for Team Co-op voting
}
```

**6 MVP Question Types & Partial Credit — `[Quyết định đề xuất / Builder Call]`**:
1. `single_choice`: `content.text`, `options[{id, text, mediaId?}]`, `answer.correctOptionId`. Shuffling reorders options deterministically while keeping canonical IDs.
2. `multiple_choice`: `options[{id, text}]`, `answer.correctOptionIds[]`, optional `settings.partialCredit` (exact match vs proportional credit minus wrong selections, floored at 0).
3. `true_false`: `content.text`, `answer.correctBool`.
4. `short_answer`: `content.text`, optional `placeholder`, `answer.{acceptedAnswers[], caseSensitive, trimWhitespace, matchMode: 'exact'|'contains'}` (shares Unicode NFC normalizer with `fill_blank`).
5. `fill_blank`: `content.segments` / prompt with `{{blank_1}}` placeholders, `answer.blanks[{id, acceptedAnswers[], caseSensitive, trimWhitespace}]` (Unicode NFC normalization), optional `settings.partialCredit` (`correctBlanks / totalBlanks`).
6. `matching`: `content.leftItems[{id, text}]`, `content.rightItems[{id, text}]`, `answer.pairs[{leftId, rightId}]`. Allows `len(leftItems) <= len(rightItems)` so unused distractor items on the right are valid; server shuffles `rightItems` deterministically; optional `settings.partialCredit` (`matchedPairs / totalPairs`).

Each question's `settings` JSONB carries optional `difficulty` (`easy` | `medium` | `hard`, default `medium`), `basePoints` (default `100`), `timeLimit` (seconds, optional override), and `partialCredit` (`bool`, default `false`).

### 7.3. Config-Driven Game Engine, Scoring Pipeline & MVP Modes

**Session Lifecycle**:
`waiting` → `starting` → `in_progress` → `question_ended` → (`round_ended` optional) → `completed` (plus `paused` and `cancelled`).

**Data-Driven `SessionRules` (Configurable by Quiz Defaults, Solo Player & Room Host)**:
Game Modes supply validated default `SessionRules` presets, which the Quiz Creator, Solo player, or Room Host can customize within engine-enforced invariants:

- `navigationMode`: `'free_sheet'` (delivers full secret-stripped `session_questions` upfront; player navigates freely via question grid and reviews before finishing — preserving legacy `tttdqt-quiz` Exam/Practice ergonomics) | `'sequential_locked'` (one question at a time via `question:show`; submission locks that question).
- `allowAnswerChange`: `boolean` (permitted when `navigationMode == 'free_sheet'` and `revealTiming != 'immediate'`).
- `timerScope`: `'none'` | `'per_question'` | `'whole_session'` (with configurable duration, e.g., 15/30/45/60m exam or per-question seconds).
- `revealTiming`: `'immediate'` (feedback + explanation right after locking an answer/team lock) | `'on_question_end'` (after all active players/teams lock or question deadline expires) | `'on_game_end'` (only after session finishes).
- `earlyCloseOnAllSubmitted`: `boolean` (in `sequential_locked` live rooms, advances to `question_ended` immediately when all active players/teams submit, or waits for Host/timer).
- `maxLives`: `integer` (`0` = unlimited; `>= 1` = Survival / Knockout lives mode — wrong or unanswered question deducts 1 life; hitting `0` marks `session_players.status = 'eliminated'`, blocks further scoring/answers with `PLAYER_ELIMINATED`, and allows live spectating; optional `stopOnLastSurvivor: bool` ends multiplayer rooms when `<= 1` survivor remains).
- `teamAnswerPolicy`: `'consensus_coop'` (Team Co-op: shared draft/vote/lock submission and unified team score) | `'aggregate_battle'` (Team Battle: individual answers aggregated into team score via `teamAggregation: 'sum' | 'avg'`, default `'sum'`).
- `hostParticipates`: `boolean` (Host plays as an active contestant/teammate vs non-playing moderator; see §7.4 for anti-cheat guard).
- `scoring`: `{ speedBonusMode: 'none' | 'per_question' | 'session_remaining_time', streakBonus: bool, negativePenalty: number, difficultyMultipliers: { easy, medium, hard } }`.

**Engine Compatibility Invariants (`GameEngine.ValidateConfig`)**:
1. Reject `allowAnswerChange: true` paired with `revealTiming: 'immediate'` (prevents peeking at the correct answer and changing selection).
2. Reject `navigationMode: 'free_sheet'` paired with `speedBonusMode: 'per_question'` or `timerScope: 'per_question'` (free-sheet uses `'whole_session'` or `'none'` timer, and optional `'session_remaining_time'` speed bonus).
3. Reject `maxLives > 0` paired with `navigationMode: 'free_sheet'` (lives/survival requires sequential evaluation).
4. Reject `revealTiming: 'immediate'` in multi-player / multi-team competitive rooms (including `aggregate_battle`) unless Host explicitly overrides an anti-spoiler warning (default preset is `'on_question_end'`).

**Independent Scoring Pipeline**:
Configured solely from `SessionRules.scoring`, never inside `QuestionTypeHandler`:
`FinalPoints = max(0, BasePoints * DifficultyMultiplier * CorrectnessRatio + SpeedBonus + StreakBonus - Penalty)`
Emits immutable `score_events` and updates Redis leaderboard (`ZSET`) + `session_players` / `teams` totals.

**MVP Game Modes (Default Presets over `SessionRules`)**:
1. **`classic`**: Default `sequential_locked` (customizable to `free_sheet`), optional timer, fixed/difficulty points, `on_game_end` or `on_question_end` reveal, optional `maxLives` for Survival. Works Solo or Host-paced Live.
2. **`practice`**: Study preset supporting scopes (`all`, `topic`, `wrong`, `flagged`), default `free_sheet` (with immediate check-per-question button or `sequential_locked` + `immediate` reveal with explanation, live streak counter), and `timerScope: 'none'`. Checking a single question locks *that* question so `allowAnswerChange` cannot mutate an already-revealed question.
3. **`time_attack`**: Supports both **Solo** and **Multiplayer Room**. Default preset replaces legacy `exam`: `free_sheet` + `allowAnswerChange: true` + `timerScope: 'whole_session'` (15/30/45/60m or custom) + `revealTiming: 'on_game_end'`, with optional switch to `sequential_locked` + `per_question` blitz (`speedBonusMode: 'per_question'`) configured by Creator/Host.
4. **`speed_race`**: Live synchronous multiplayer preset: `sequential_locked`, `per_question` timer, `speedBonusMode: 'per_question'`, `streakBonus: true`, `revealTiming: 'on_question_end'`, live leaderboard update after each question (supports `maxLives > 0` for Knockout flavor).
5. **`one_vs_one` (1v1 Battle)**: Live room capped at 2 active contestants (with `hostParticipates: true` default when created by a player so 2 friends can duel without a 3rd referee, or `false` if a neutral Host runs it). Shows real-time opponent answer-status indicator (submitted vs thinking without leaking choice) and applies deterministic tie-breaker (score → accuracy → lower cumulative response latency ms).
6. **`team_coop` (Team Co-op đồng đội & Team Battle via `teamAnswerPolicy` — MVP)**:
   - Supports **1-team Co-op** (whole group on one team aiming for shared score/accuracy target) or **multi-team Co-op / Team Battle**. Defaults `hostParticipates: true` so friend groups can start with 2+ people.
   - **When `teamAnswerPolicy == 'consensus_coop'` (Team Co-op)**:
     - Teammates see each other's live tentative choices (`team:draft_answer`) and quick preset signals/short team chat (`team:signal` / `team:message`) scoped strictly to their team via Redis/WS.
     - Consensus Rule (`majority_vote` default, or `captain_lock`): locks automatically once `>50%` of active online teammates pick the same `CanonicalKey`, or when Captain clicks Lock, or at deadline via plurality (Captain/earliest tie-break).
     - All teammates receive shared team evaluation (`answer:result`) and earn unified Team Score + Team Streak.
   - **When `teamAnswerPolicy == 'aggregate_battle'` (Team Battle)**:
     - Teammates submit individual answers before deadline (`revealTiming: 'on_question_end'`), and the Team Score aggregates members' earned points (`sum` or `avg`).
   - **Technical Edge Cases — `[Quyết định đề xuất / Builder Call]`**:
     - Disconnects apply a 10s grace window before shrinking the active online teammate denominator in majority math; if the Captain drops past grace, Host or oldest connected teammate auto-assumes acting Captain.
     - Unlocked lobbies allow players to join/switch teams freely unless Host toggles `teamsLocked`; optional `coopTargetScore` / `coopTargetAccuracy` setting for 1-team Co-op victory summary.

**Study Progress Semantics (`user_question_progress`) — `[Quyết định đề xuất / Builder Call]`**:
- `wrong`/`flagged` scopes default to the selected quiz (`?quizId=...`), with an optional Dashboard-wide "Review All Wrong / Flagged" view.
- `user_question_progress` (`wrong`, `mastered`) updates on completed Solo `practice`/`classic`/`time_attack` sessions (matching legacy `storage.ts` so abandoned sessions don't corrupt mastery), while flag toggles (`POST /me/progress/flag`) persist immediately.
- Group consensus answers in `team_coop` (`consensus_coop`) do **not** overwrite personal solo `wrong`/`mastered` records.
- Unauthenticated Solo progress (when `allow_anonymous_solo = true`) stays in browser `localStorage` cleanly without auto-merging into existing accounts upon login.

### 7.4. Realtime, Host-as-Player Isolation & Redis State

- **Host-as-Player Anti-Cheat Guarantee**: When `hostParticipates: true`, the Go backend treats the Host's WS/API session identically to a contestant for all question delivery (`BuildPublicPayload` strips `answer_schema` even for the Host during an active session, and `/export` is blocked for active participants). Host controls remain strictly lifecycle/moderation (`start`, `next`, `pause`, `resume`, `kick`, `lock`, `teams`).
- **Mid-Game Joins & Disconnect Fallbacks — `[Quyết định đề xuất / Builder Call]`**:
  - Existing `room_members` can always reconnect mid-game and resync from Redis (`room:resync` with `lastSequence`); brand-new players joining after `game:start` is controlled by `allowLateJoin: boolean` (default `false` in `one_vs_one` and competitive rooms, optional `true` in `classic`/`speed_race`).
  - If a non-playing Host disconnects past 30s grace, server auto-advances on question deadlines (or lets Host transfer control) so games never deadlock; in `one_vs_one`, disconnect past grace forfeits to the opponent.
- **Active State in Redis**:
  - `room:{roomId}:meta` (hash/JSON: host, `hostParticipates`, code, passcode hash, locked, `allowLateJoin`, status, config, sequence counter)
  - `room:{roomId}:members` (includes `status`: `active|eliminated|disconnected`, `remainingLives`) & `room:{roomId}:teams`
  - `session:{sessionId}:state` (mode, `SessionRules`, current question index / free-sheet drafts, phase, `questionStartedAt`, `deadline`, server sequence)
  - `session:{sessionId}:answers:{questionId}` + `idem:{sessionId}:{playerId}:{questionId}:{clientMsgId}` (prevents duplicate submissions even under concurrent retries near deadline)
  - `session:{sessionId}:leaderboard` (`ZSET` score with encoded latency tie-breaker)
- **Event Envelope**:
  ```json
  {
    "event": "question:show",
    "version": 1,
    "sessionId": "uuid",
    "sequence": 12,
    "serverTime": "2026-11-30T14:00:00.120Z",
    "payload": {}
  }
  ```
- **WS Authorization**: Server verifies sender role/membership on every inbound event (`game:start`, `game:next`, `room:kick`, `room:lock` restricted to Host/Admin; `team:lock_answer` restricted to Team Captain; `answer:submit` / `team:draft_answer` restricted to active (`status == 'active'`) room player before `deadline`).

---

## 8. Data Model & Initial Seed Migration

### Core PostgreSQL Tables
- **Identity & Governance**: `users` (`id`, `email`, `username`, `password_hash`, `role`, `status`: `active|pending|disabled`, timestamps), `refresh_tokens`, `system_settings` (`key`, `value` JSONB — includes `access_policy`), `admin_audit_logs`
- **Content**: `quiz_categories` (`id`, `slug`, `name`, `description`, `order_index`, `is_active`), `quizzes` (`category_id` FK, `tags` JSONB/TEXT[], `visibility`: `public|unlisted|private`, `allow_clone`, `default_rules` JSONB, `status`: `draft|published|archived`), `quiz_topics` (`id`, `quiz_id`, `order_index`, `title`, `description`), `questions` (`quiz_id`, `topic_id` nullable FK, `type`, `content` JSONB, `answer_schema` JSONB, `settings` JSONB, `explanation`, `order_index`, `deleted_at`), `media_assets`
- **Study Progress**: `user_question_progress` (`user_id`, `question_id`, `status`: `wrong|mastered`, `is_flagged`, `last_answered_at`)
- **Rooms & Teams**: `rooms` (`code`, `passcode_hash`, `network_mode`, `host_user_id`, `host_participates`, `is_locked`, `allow_late_join`, `status`, `config` JSONB), `room_members`, `teams`, `team_members`
- **Gameplay & Results**: `game_sessions` (`mode`, `rules` JSONB, `status`, `started_at`, `ended_at`), `session_questions` (ordered immutable snapshot per session: `source_question_id` nullable, `topic_id`, `topic_title`, `type`, `content` JSONB, `answer_schema` JSONB, `settings` JSONB, `explanation`), `session_players` (`remaining_lives`, `status`, `score`, `streak`), `player_answers` (`idempotency_key`, `submission` JSONB, `is_correct`, `correctness_ratio`, `latency_ms`, `points_awarded`), `score_events`, `game_results` (`summary` JSONB, `topic_breakdown` JSONB)

### Legacy TTTDQT Seed Adapter
- Seed default `quiz_categories` (`study`, `general`, `tech`, `language`, `business`, `entertainment`, `other`) and convert `src/data/questions.json` (5 topics, 120 `single_choice` questions, `courseTitle`: *"Thanh toán quốc tế trong du lịch"*, `courseCode`: *"FTS702047"*) into an idempotent Go seed loader (`backend/seeds/tttdqt_questions.json`) mapped to `category = 'study'`, deterministic UUIDs/slugs, `quiz_topics` 1..5, and `visibility = 'public'`.

---

## 9. API & WebSocket Surface (MVP Summary)

### REST (`/api/v1`)
- **System & Catalog**: `GET /system/capabilities`, `GET /system/network-info`, `GET /categories`, `GET /healthz`
- **Auth**: `POST /auth/register`, `POST /auth/login`, `POST /auth/refresh`, `POST /auth/logout`, `POST /auth/guest`, `GET /auth/me`
- **Admin (`/admin/*`, `admin` role required)**:
  - `GET /admin/settings`, `PATCH /admin/settings/access-policy`
  - `GET /admin/users`, `POST /admin/users`, `PATCH /admin/users/:id`, `POST /admin/users/:id/reset-password`, `DELETE /admin/users/:id/sessions`
  - `POST/PATCH/DELETE /admin/categories`
  - `GET /admin/audit-logs`
- **Quizzes & Questions**: `GET/POST /quizzes` (filter by `category`, `tag`, `search`), `GET/PATCH/DELETE /quizzes/:id`, `POST /quizzes/:id/publish`, `POST /quizzes/:id/duplicate`, `POST /quizzes/import`, `GET /quizzes/:id/export`, `POST/PATCH/DELETE /quizzes/:id/topics`, `POST /quizzes/:id/questions`, `PATCH/DELETE /questions/:id`, `POST /media/upload`
- **Progress & History**: `GET /me/progress`, `POST /me/progress/flag`, `DELETE /me/progress`, `GET /me/history`
- **Rooms & Sessions**:
  - `POST /rooms`, `POST /rooms/join`, `GET /rooms/:id`, `POST /rooms/:id/leave`, `POST /rooms/:id/lock`, `POST /rooms/:id/kick`, `POST /rooms/:id/teams`, `POST /rooms/:id/start`
  - `POST /sessions` (Solo start with `SessionRules`), `GET /sessions/:id`, `PUT /sessions/:id/drafts`, `POST /sessions/:id/answer`, `POST /sessions/:id/next`, `POST /sessions/:id/pause`, `POST /sessions/:id/resume`, `POST /sessions/:id/finish`, `GET /sessions/:id/results`, `GET /sessions/:id/leaderboard`

### WebSocket (`/ws`)
- Client → Server: `room:join`, `room:leave`, `room:resync`, `answer:submit` (or `draft:update`), `team:draft_answer`, `team:lock_answer`, `team:signal`, `ping`
- Server → Client: `room:state`, `team:update`, `game:start` (includes `session_questions` when `navigationMode == 'free_sheet'`), `question:show`, `team:draft_sync`, `answer:ack`, `answer:result`, `player:eliminated`, `timer:tick`, `leaderboard:update`, `game:finish`, `error`, `pong`

---

## 10. Frontend UX & Architecture (Vue 3 + TypeScript)

- **5 Primary Views**:
  1. **Home / User Dashboard (`/`)**: Quick-join room by Code/QR, browse & filter public quizzes by `quiz_categories` and `tags` (including seeded TTTDQT 120-question quiz), launch Solo with customizable `SessionRules` (mode preset + toggles for question jump, answer editing, timer, reveal timing, `maxLives`, scopes `all/topic/wrong/flagged`), view personal history.
  2. **Quiz Builder (`/quizzes/new`, `/quizzes/:id/edit`)**: Assign `quiz_categories` & `tags`, manage `quiz_topics`, drag-to-reorder questions, type switcher (6 MVP types), difficulty/base-points/partial-credit settings, default `SessionRules`, media uploader, JSON import/export, interactive Preview modal.
  3. **Game Arena (`/play/:sessionId`)**: Adapts cleanly from `SessionRules` — renders **Free-Sheet Navigator Grid + Submit Confirmation** when `navigationMode == 'free_sheet'`, or **Single-Question Stepper** when `sequential_locked`; server-synced countdown timer (`clockOffsetMs`); remaining lives indicator when `maxLives > 0`; dynamic Question Renderer Registry (`SingleChoice`, `MultipleChoice`, `TrueFalse`, `ShortAnswer`, `FillBlank`, `Matching`); Practice explanation banner; Team Co-op live teammate-draft & consensus bar; GSAP transitions; Result Summary with topic breakdown & retry-wrong action.
  4. **Host & Multiplayer Lobby (`/rooms/:code`)**: Scannable QR Code + copyable join URL (auto-resolved for LAN or Public, with inline LAN IP confirmation if needed), passcode badge, `hostParticipates` toggle, `SessionRules` configurator (`maxLives`, `teamAnswerPolicy`, reveal timing), player/team roster management, live host controls & real-time leaderboard.
  5. **Admin Dashboard (`/admin`)**: Separate governance navigation — Registration Policy controls (`open` / `closed` / `approval`), `allow_guest_join` & `allow_anonymous_solo` switches, Role Capability matrix (`can_host_room`, `can_create_quiz`), Content Category Manager (`quiz_categories`), full User Account Management table, and Audit Log.

---

## 11. Delivery Phases

1. **Phase 1 — Foundation, Auth & Admin Governance**:
   Monorepo scaffold (`backend/`, `frontend/`, `deploy/`, `scripts/`, `docker-compose.yml`), reverse proxy (`lan`/`public`), PostgreSQL migrations + `sqlc`, default `quiz_categories` + TTTDQT 120-question seed + bootstrap admin, Auth + Access Policy Guard, dedicated Admin Dashboard UI.
2. **Phase 2 — Quiz Builder & 6 MVP Question Types**:
   Quiz, Category & Topic CRUD, `QuestionTypeHandler` backend registry + Vue Question Renderer registry (`single_choice`, `multiple_choice`, `true_false`, `short_answer`, `fill_blank`, `matching`), MinIO media upload/proxy, JSON import/export, Quiz Preview.
3. **Phase 3 — Config-Driven Core Game Engine, Scoring & Solo Modes**:
   `SessionRules` validator (`free_sheet`, `sequential_locked`, `maxLives`, `revealTiming`) + `session_questions` snapshotter + Scoring Pipeline, Solo `classic`, `practice`, `time_attack`, and Survival rule support, Result Summary & topic breakdown analytics.
4. **Phase 4 — Realtime Multiplayer, LAN/Public Polish, Team Co-op & Team Battle**:
   WebSocket hub + Redis hot state/sequence/idempotency, Room Lobby + QR network-info + Passcode/Lock + `hostParticipates`, `speed_race`, `one_vs_one`, `team_coop` (`consensus_coop` + `aggregate_battle`), Survival/Knockout live elimination, reconnect recovery & integration tests.
5. **Phase 5 — Post-MVP Extensions**:
   Remaining 9 P1/P2 Question Types (`ordering`, `drag_drop`, `image_choice`, `audio`, `video`, `crossword`, `word_search`, `hotspot`, `ranking`), Round-based/Story/Special Game Modes (`millionaire`, `jeopardy`, `treasure_hunt`, `escape_room`, `battle_royale`, `majority_guess`, `betting`, `confidence`, `adaptive`), `Asynchronous` sessions, Gamification & AI Quiz Generator.

---

## 12. What's Left to the Builder

- Exact PostgreSQL column types, indexes, and `sqlc` query splits across modules.
- Exact visual tokens, responsive breakpoints, animations, and shadcn-vue component styling details.
- Exact rate-limit numeric thresholds per `lan` vs `public` profile and JWT expiry durations.
- Exact `nginx.conf` / `Caddyfile` headers and Docker Compose healthcheck intervals.
- OpenAPI full schema definitions and test fixture payloads beyond the behavioral contracts defined above.
