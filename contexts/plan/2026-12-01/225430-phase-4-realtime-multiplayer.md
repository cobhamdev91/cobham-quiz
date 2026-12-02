# Phase 4 – Realtime Multiplayer Rooms & WebSocket Engine Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to execute this plan task-by-task cleanly using strict TDD.

**Goal:** Implement full server-authoritative Realtime Multiplayer Rooms (`speed_race`, `one_vs_one`, `live_quiz`, `team_coop` with `consensus_coop` + `aggregate_battle`, plus `maxLives` Survival/Knockout), WebSocket gateway (`/ws`) + Redis Pub/Sub horizontal fanout, GBA Pixel Room UI (`/rooms`, `/rooms/:code`, offline QR SVG, live clock sync), OpenAPI v4 SSOT, and Docker Compose rebuild verification.

**Architecture:** `room` module (`backend/internal/modules/room/`) reuses `game`'s exported quiz snapshot/scoring/breakdown helpers and `contracts.QuestionEngine` via unidirectional dependency (`room -> game`, never reverse). Authoritative state mutations execute inside row-locked PostgreSQL transactions synced to Redis state (`room:{roomId}:state`) and broadcast across Go nodes via Redis Pub/Sub (`room:{roomId}:pubsub`).

**Tech Stack:** Go 1.27 (`chi/v5`, `pgx/v5`, `go-redis/v9`, `github.com/gorilla/websocket v1.5.3`), PostgreSQL 16 (migration `000005`), Redis 7 Pub/Sub, Vue 3 + TypeScript + Pinia + Vitest + Pure TS QR SVG Encoder, Nginx/Caddy `/ws` proxy.

**Spec:** [224100-phase-4-realtime-multiplayer-design.md](../../specs/2026-12-01/224100-phase-4-realtime-multiplayer-design.md)

## Global Constraints
- Never edit `000001`–`000004`; add `000005_phase4_multiplayer_rooms.{up,down}.sql` additively.
- `game.PostgresRepository.ListHistory` MUST filter `AND gs.room_id IS NULL` so multiplayer sessions never contaminate solo history.
- `answerSchema` and `explanation` MUST NEVER appear in active room question payloads (`room:state`, `question:show`), including for participating hosts (`hostParticipates == true`).
- Zero URL query-string JWT tokens in HTTP logs; pass WebSocket tokens cleanly via `Sec-WebSocket-Protocol` (`cobham-ws, bearer.<jwt>`, `member.<token>`) or headers/cookies.
- Zero external CDN/npm runtime dependencies (`github.com/gorilla/websocket v1.5.3` from cache; pure TS QR SVG generator `frontend/src/shared/qr/qrEncoder.ts`).
- Every UI copy string lives in `frontend/src/shared/i18n/vi.ts`.

## Review Focus
1. **Multi-room cookie collision:** Concurrent tabs in two rooms must prioritize `X-Room-Member-Token` (REST) and `member.<token>` WS subprotocol over the convenience `cobham_room_token` cookie.
2. **Host-as-Player anti-cheat:** When `hostParticipates == true`, Host receives identical secret-stripped `question:show` and is blocked from premature `POST /rooms/{id}/reveal` in competitive modes before question end.
3. **`consensus_coop` disconnect denominator & `captain_lock`:** With `majority_vote`, dropping offline >10s shrinks teammate denominator and promotes acting Captain; with `captain_lock`, >50% auto-lock stays disabled until Captain lock or expiry.
4. **`1v1` disconnect forfeit vs tie-breaker:** Contestant offline >10s forfeits automatically to the connected survivor even if trailing on points.
5. **WebSocket Hijacker through `chi` middleware:** `GET /ws` upgrade succeeds cleanly end-to-end through full `NewRouter` (`requestLoggerMiddleware` + `rateLimitMiddleware` + `corsMiddleware`) AND Nginx proxy `:80`.

---

### Task 1: Shared Foundation — Migration `000005`, Error Codes, Solo History Isolation & Exported `game` Helpers

**Files:**
- Modify: `backend/go.mod` (add `github.com/gorilla/websocket v1.5.3`)
- Modify: `backend/internal/shared/errors/errors.go` (`ErrRoomNotFound`, `ErrRoomLocked`, `ErrRoomFull`, `ErrRoomPasscodeInvalid`, `ErrLateJoinDisabled`, `ErrMemberKicked`)
- Create: `backend/migrations/000005_phase4_multiplayer_rooms.up.sql`
- Create: `backend/migrations/000005_phase4_multiplayer_rooms.down.sql`
- Modify: `backend/internal/platform/database/migrate_test.go`
- Modify: `backend/internal/modules/game/repository_pg.go` (`AND gs.room_id IS NULL` in `ListHistory`)
- Modify: `backend/internal/modules/game/service.go` & `backend/internal/modules/game/result.go` (export `EnsureQuizPlayable`, `FilterAndBuildSnapshots`, `ComputeTopicBreakdownForAnswers`)
- Test: `backend/internal/modules/game/service_test.go`

- [ ] Step 1: Add `gorilla/websocket v1.5.3` to `backend/go.mod` (`go mod tidy` / `go test`), add the 6 `ErrRoom*` / `ErrLateJoinDisabled` / `ErrMemberKicked` constants in `errors.go`.
- [ ] Step 2: Create additive `000005_phase4_multiplayer_rooms.{up,down}.sql`, extend `migrate_test.go` to verify up/down/up tables + columns cleanly.
- [ ] Step 3: Filter `AND gs.room_id IS NULL` inside `game.PostgresRepository.ListHistory` (both count and rows query), export `EnsureQuizPlayable` + `PrepareRoomQuestionSnapshots` + `ComputeResult`, and run `go test -count=1 ./internal/platform/database ./internal/modules/game` -> PASS and commit.

### Task 2: Room Domain Types, Mode Presets, Consensus Co-op & Scoring Rules

**Files:**
- Create: `backend/internal/modules/room/types.go`
- Create: `backend/internal/modules/room/modes.go`
- Create: `backend/internal/modules/room/modes_test.go`

- [ ] Step 1: Define `Room`, `RoomConfig`, `RoomRules`, `RoomMember`, `RoomTeam`, `RoomMatchState`, `PublicRoomSnapshot`, `RoomResultDetail`, `TeamDraftEntry`, `WSEnvelope`, and mode constants (`speed_race`, `one_vs_one`, `live_quiz`, `team_coop`).
- [ ] Step 2: Implement `ListRoomModes()`, `NormalizeRoomConfig(...)`, compatibility invariants (reject `free_sheet`, reject `immediate` reveal in multiplayer, force `one_vs_one` cap `2` + `allowLateJoin=false`, reject `consensus_coop && maxLives > 0`, allow untimed `0` only on `live_quiz`), and team ranking / individual ranking / tie-breaker calculators.
- [ ] Step 3: Write `modes_test.go` TDD specs covering all invariants, presets, and tie-breakers; run `go test -count=1 ./internal/modules/room` -> PASS and commit.

### Task 3: Room PostgreSQL Repository & Redis Hot-State + Pub/Sub Hub

**Files:**
- Create: `backend/internal/modules/room/repository.go`
- Create: `backend/internal/modules/room/repository_pg.go`
- Create: `backend/internal/modules/room/cache_pubsub.go`
- Create: `backend/internal/modules/room/ws.go`
- Test: `backend/internal/modules/room/repository_test.go`
- Test: `backend/internal/modules/room/ws_test.go`

- [ ] Step 1: Define `Repository` & `PubSubHub` interfaces supporting Lobby directory (`ListOpenRooms`), atomic room/team/member CRUD (`FOR UPDATE`), match snapshot creation (`game_sessions` + `session_questions` + `session_players`), team consensus `player_answers` persistence (`session_player_id NULL`), `ResetRoomForReplay`, and `GetRoomResult`.
- [ ] Step 2: Implement `PostgresRepository` in `repository_pg.go` and Redis hot-state + `PUBSUB` channel `room:{roomId}:pubsub` (`RedisPubSubBroker` + local `WSHub` registry managing per-connection serialized write loops, `15s` ping heartbeat, targeted `targetTeamId`/`targetMemberId` stripping before socket write).
- [ ] Step 3: Write integration/unit tests against real PG16 + Redis7 (`repository_test.go`, `ws_test.go`), verify concurrent `-race` safety -> PASS and commit.

### Task 4: Server-Authoritative Room & Match Lifecycle Service (`service.go`)

**Files:**
- Create: `backend/internal/modules/room/service.go`
- Test: `backend/internal/modules/room/service_test.go`

- [ ] Step 1: Implement lobby flows (`ListOpenRooms`, `CreateRoom`, `JoinRoom`, `GetRoom`, `UpdateRoom`, `LeaveRoom` with strict registered-user Host transfer & Captain promotion, `LockRoom`, `KickMember`, `ManageTeams` with `create`/`join`/`auto_assign`/`set_captain`).
- [ ] Step 2: Implement match orchestration (`StartMatch`, `SubmitAnswer`, `SubmitTeamDraft`, `LockTeamAnswer`, `RevealQuestion`, `NextQuestion`, `FinishMatch`, `ResetRoom`, `GetResult`, `ListRoomHistory`, `TickDeadlines`):
  - `consensus_coop` >50% majority auto-lock, `captain_lock` override, `10s` disconnect grace denominator & acting captain promotion.
  - `aggregate_battle` sum & active-roster avg aggregation + team streak.
  - `one_vs_one` `opponent:status` broadcast + `10s` disconnect forfeit winner (`forfeitedByMemberId`).
  - `live_quiz` untimed/timed reveal + option histogram + waiting-for-host Next + `30s` host-offline fallback.
  - Survival `maxLives` per player AND per team (`consensus_coop`) + `stopOnLastSurvivor`.
  - Host-as-Player anti-cheat (`answerSchema` stripped, competitive host early-reveal blocked).
- [ ] Step 3: Write comprehensive `service_test.go` TDD suite exercising every rule, disconnect grace, consensus auto-lock, 1v1 forfeit, reset replay, and `-race` concurrency; run `go test -count=1 -race ./internal/modules/room` -> PASS and commit.

### Task 5: HTTP REST + WebSocket Gateway Wiring, Middleware & OpenAPI v4 Sync

**Files:**
- Create: `backend/internal/modules/room/handler.go`
- Test: `backend/internal/modules/room/handler_test.go`
- Modify: `backend/cmd/server/main.go` (wire `room` service, `/ws` route, background `500ms` deadline ticker, `Hijacker`-safe requestLogger, CORS `X-Room-Member-Token`)
- Test: `backend/cmd/server/server_integration_test.go` (full PG+Redis+WS live upgrade + concurrent multiplayer match test)
- Modify: `backend/api/openapi.yaml` (bump `4.0.0`, add `Room` tag and all Phase 4 endpoints & schemas)

- [ ] Step 1: Implement `room.Handler` (`/rooms*` endpoints + `/ws` upgrade handler authenticating JWT subprotocol / header or `member.<token>` / `cobham_room_token` cookie, echoing `cobham-ws`).
- [ ] Step 2: Update `cmd/server/main.go`: register `/api/v1/rooms*` + `/ws`, add `X-Room-Member-Token` CORS header, skip `WrapResponseWriter` wrapping on `Upgrade: websocket` requests, start background `TickDeadlines` goroutine cleanly tied to shutdown `ctx`.
- [ ] Step 3: Write `handler_test.go` + real PG/Redis/WS E2E test in `server_integration_test.go`, update `openapi.yaml`, validate YAML refs, run `go vet ./... && go test -count=1 -race ./...` -> PASS and commit.

### Task 6: Frontend Pure-TS QR Encoder, WS Client, API Contracts, i18n & `roomStore`

**Files:**
- Create: `frontend/src/shared/qr/qrEncoder.ts`
- Test: `frontend/src/shared/qr/qrEncoder.spec.ts`
- Create: `frontend/src/shared/ws/roomSocket.ts`
- Modify: `frontend/src/shared/types/api.ts`
- Modify: `frontend/src/shared/i18n/vi.ts`
- Create: `frontend/src/shared/stores/roomStore.ts`
- Test: `frontend/src/shared/stores/roomStore.spec.ts`
- Modify: `frontend/src/app/router/index.ts`, `frontend/src/App.vue`, `frontend/src/modules/auth/GuestJoinView.vue`, `frontend/src/modules/dashboard/HomeView.vue`

- [ ] Step 1: Build and unit-test offline pure-TS Byte-mode ISO/IEC 18004 QR SVG encoder (`qrEncoder.ts` supporting QR Versions 1–10 EC Level M with verified Reed-Solomon parity + format/version info).
- [ ] Step 2: Implement `roomSocket.ts` (auto-reconnecting WS with `cobham-ws`, `bearer.<jwt>`, `member.<token>` subprotocols, 15s ping, `room:resync`) & `roomStore.ts` (`sessionStorage` token map, `clockOffsetMs`, reducer for all `WSEnvelope` events + REST fallback actions).
- [ ] Step 3: Wire `/rooms` & `/rooms/:code` routes, `App.vue` `"Phòng chơi"` link, `HomeView.vue` quick-join bar & `"Mở phòng"` Host modal CTA, `GuestJoinView.vue` auto-join redirect, complete `vi.ts` dictionary, and run `bun run test` -> PASS and commit.

### Task 7: Frontend GBA Multiplayer Views (`/rooms`, Lobby + QR, Live Arena, Presenter Console, Podium)

**Files:**
- Create: `frontend/src/modules/room/RoomDirectoryView.vue`
- Create: `frontend/src/modules/room/RoomLobbyPlayView.vue`
- Create: `frontend/src/modules/room/components/HostRoomModal.vue`
- Create: `frontend/src/modules/room/components/RoomLobbyPanel.vue`
- Create: `frontend/src/modules/room/components/MultiplayerArenaPanel.vue`
- Create: `frontend/src/modules/room/components/RoomResultPanel.vue`
- Test: `frontend/src/modules/room/roomViews.spec.ts`

- [ ] Step 1: Implement `HostRoomModal.vue`, `RoomDirectoryView.vue` (Code/Passcode Join + Open Rooms list + Refresh), and `RoomLobbyPanel.vue` (Pixel Room Code, Copy URL, QR SVG modal with `needsHostIpConfirmation` editable LAN IP override, Lock/Late-Join/Teams-Lock controls, Member/Kick list, Team Roster + Auto-Assign + Captain badge, Start Match button).
- [ ] Step 2: Implement `MultiplayerArenaPanel.vue` (`clockOffsetMs`-aligned `GameTimerBar`, Survival hearts & Eliminated spectator banner, `one_vs_one` live opponent badge, `team_coop` teammate draft chips + quick signals + Captain Lock, `live_quiz` Presenter Console with Reveal/Next/Finish & option histogram, Question Reveal + Live Pixel Leaderboard) and `RoomResultPanel.vue` (Winner Podium, Team Victory + Co-op KPI, Topic Breakdown, Question Reviews, Host `"Chơi lại trong phòng"` Reset button).
- [ ] Step 3: Write `roomViews.spec.ts`, run `bun run test && bun run build` -> PASS and commit.
