# Phase 3 – Core Game Engine Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans (inline execution with task-start/task-done ledger) or superpowers:subagent-driven-development to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build Phase 3 Core Game Engine with pluggable GameMode & ScoringStrategy registries, immutable question snapshots, Redis hot-state caching with PostgreSQL durability, and GBA Crisp RPG Solo gameplay views across all 6 question types.

**Architecture:** Decoupled `internal/modules/game` modular monolith package speaking solely through `internal/shared/contracts` (`QuestionEngine`, `PolicyProvider`, `Principal`, `RouteAuth`). `CreateSession` snapshots & sanitizes questions once in a batched PG insert and warms Redis `game:session:{id}`; hot reads hit Redis in `O(1)` while mutations run idempotent row-locked PostgreSQL transactions with write-through Redis sync. Vue 3 lazy-loads `/play/:quizId`, `/sessions/:id`, `/sessions/:id/result`, and `/history` over a Pinia `gameStore` and an isolated `GameTimerBar` tick component.

**Tech Stack:** Go 1.27, Chi v5, pgx v5, go-redis v9, golang-migrate v4, Vue 3, TypeScript, Pinia, Tailwind CSS, Vitest, Playwright.

**Spec:** `/home/cobhamap91/Projects/cobham-quiz/contexts/specs/2026-12-01/211428-phase-3-core-game-engine-design.md`

## Global Constraints

- Zero hardcoded user-facing copy in Vue templates or Go responses; backend uses `AppError` (`ERR_*` codes in `internal/shared/errors/errors.go`) mapped via `frontend/src/shared/i18n/vi.ts`.
- All exported Go symbols carry GoDoc (`// Symbol ...`); all exported TypeScript symbols carry JSDoc (`/** ... */`).
- Zero `if mode == ...` / `switch mode` branching in `service.go` or `handler.go` (route mode behavior through `ModeHandler`).
- Never leak `answerSchema` or explanations in unanswered `currentQuestion` payloads; reveal only on settled immediate feedback (`immediateFeedback == true`) or finalized `completed` results.
- Never persist anonymous/guest `UserID` into FK-constrained `users(id)` columns (`game_sessions.host_user_id`, `session_players.user_id`, `user_question_progress.user_id`).
- Additive DB migration `000003_game_engine_sessions` in `backend/migrations/`.
- UI must follow GBA Crisp RPG tokens (`gba-panel`, `gba-btn`, `gba-progress-track`, `PixelIcon`, `useRetroSfx`), `Handjet` >= 18px on headings/CTAs, `>= 4.5:1` contrast, `>= 44px` controls, `role="progressbar"`, `prefers-reduced-motion`.

## Review Focus

- Concurrent/double-click answer submission (`idempotencyKey` replay vs two distinct keys racing on the same `session_question_id`): returns stored `200 OK` replay on identical key, `409` or stored settled state cleanly on duplicate question without double-scoring (`Task 5`, `Task 6`).
- Guest JWT (`IsGuest: true`) caller hitting `/sessions` while `allow_anonymous_solo = true` vs hitting `/sessions/history` or `/progress/questions/{id}/flag` or `reviewFilter != "all"`: succeeds without PG FK `23503` via `guest_id` + token hash, and cleanly returns `403 ERR_FORBIDDEN` on registered-only endpoints (`Task 2`, `Task 5`).
- `time_attack` run with soft per-question `SpeedWindowMs > 0` when global session expires right before or during submission: completes session at `sessionDeadlineAt` and returns `409 ERR_SESSION_COMPLETED` instead of dividing by zero or hanging (`Task 2`, `Task 5`).
- Cold Redis cache miss (Redis restarted/flushed mid-session right before `GET /sessions/{id}` or `POST /next` after `Pause`): transparently hydrates exact paused/active state + deadline + already-answered feedback from PostgreSQL (`Task 5`, `Task 6`).
- Anonymous caller accessing `/sessions/{id}` or `/sessions/{id}/result` with a missing or wrong `X-Session-Player-Token` / `cobham_solo_token` cookie: rejected with `403 ERR_FORBIDDEN` (`Task 5`, `Task 6`).

---

### Task 1: Shared Error Codes & Database Migration 000003

**Files:**
- Modify: `backend/internal/shared/errors/errors.go`
- Create: `backend/migrations/000003_game_engine_sessions.up.sql`
- Create: `backend/migrations/000003_game_engine_sessions.down.sql`
- Modify: `backend/internal/platform/database/migrate_test.go`

**Interfaces:**
- Produces: `apperr.ErrGameModeNotFound`, `apperr.ErrSessionCompleted`, `apperr.ErrSessionPaused`, `apperr.ErrSessionNotPaused`, `apperr.ErrQuestionExpired`, `apperr.ErrNoMatchingQuestions` (`backend/internal/shared/errors/errors.go`)
- Produces: Migration `000003_game_engine_sessions` extending `game_sessions`, `session_players`, `player_answers` + indexes.

- [ ] **Step 1: Write failing migration & error code check in `backend/internal/platform/database/migrate_test.go`**

```go
func TestMigrationsIncludePhase3GameEngine(t *testing.T) {
	upBytes, err := migrations.FS.ReadFile("000003_game_engine_sessions.up.sql")
	if err != nil {
		t.Fatalf("read 000003 up migration: %v", err)
	}
	downBytes, err := migrations.FS.ReadFile("000003_game_engine_sessions.down.sql")
	if err != nil {
		t.Fatalf("read 000003 down migration: %v", err)
	}
	upSQL := string(upBytes)
	for _, needle := range []string{"quiz_title", "version BIGINT", "player_token_hash", "score_breakdown", "skipped BOOLEAN", "timed_out BOOLEAN", "idx_game_sessions_host_created"} {
		if !strings.Contains(upSQL, needle) {
			t.Fatalf("expected %q in 000003 up migration", needle)
		}
	}
	if !strings.Contains(string(downBytes), "DROP INDEX IF EXISTS idx_game_sessions_host_created") {
		t.Fatalf("expected index drop in 000003 down migration")
	}
}
```
Also verify in test that new `apperr.ErrGameModeNotFound` .. `apperr.ErrNoMatchingQuestions` compile and match spec strings.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/platform/database -run TestMigrationsIncludePhase3GameEngine -v`
Expected: FAIL (`000003_game_engine_sessions.up.sql` missing)

- [ ] **Step 3: Add error constants in `backend/internal/shared/errors/errors.go` and create `000003_game_engine_sessions.up.sql` & `.down.sql`**

Add GoDoc constants to `errors.go`:
`ErrGameModeNotFound = "ERR_GAME_MODE_NOT_FOUND"`, `ErrSessionCompleted = "ERR_SESSION_COMPLETED"`, `ErrSessionPaused = "ERR_SESSION_PAUSED"`, `ErrSessionNotPaused = "ERR_SESSION_NOT_PAUSED"`, `ErrQuestionExpired = "ERR_QUESTION_EXPIRED"`, `ErrNoMatchingQuestions = "ERR_NO_MATCHING_QUESTIONS"`.

Write idempotent `ALTER TABLE ... ADD COLUMN IF NOT EXISTS` statements & indexes in `000003_game_engine_sessions.up.sql` matching spec §5.1 (`player_token_hash`, `skipped`, `timed_out`, `score_breakdown`, `version`, `current_question_index`, `total_questions`, `shuffle_seed`, deadlines, stats, and 4 indexes), and matching reversible `DROP INDEX IF EXISTS` + `ALTER TABLE ... DROP COLUMN IF EXISTS` in `.down.sql`.

- [ ] **Step 4: Run database package tests**

Run: `cd backend && go test ./internal/platform/database ./internal/shared/errors -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/shared/errors/errors.go backend/migrations/000003_game_engine_sessions.up.sql backend/migrations/000003_game_engine_sessions.down.sql backend/internal/platform/database/migrate_test.go
git commit -m "feat(game): add Phase 3 error codes and session schema migration"
```

---

### Task 2: Domain Types, Mode Registry & Scoring Pipeline

**Files:**
- Create: `backend/internal/modules/game/types.go`
- Create: `backend/internal/modules/game/mode.go`
- Create: `backend/internal/modules/game/scoring.go`
- Create: `backend/internal/modules/game/mode_scoring_test.go`

**Interfaces:**
- Produces: `SessionRules`, `ModeDescriptor`, `ModeCapabilities`, `ModeHandler`, `ModeRegistry`, `NewDefaultModeRegistry()` (`mode.go`)
- Produces: `ScoringComponent*`, `ScoreDelta`, `ScoreInput`, `ScoringStrategy`, `ScoringPipeline`, `NewDefaultScoringPipeline()` (`scoring.go`)
- Produces: `SessionStatus*`, `ReviewFilter*`, `HotSessionState`, `SessionQuestionSnapshot`, `PublicSessionSnapshot`, `SubmitAnswerOutcome`, `GameResultDetail`, `GameHistoryResult` (`types.go`)

- [ ] **Step 1: Write failing tests & benchmark in `backend/internal/modules/game/mode_scoring_test.go`**

Test cases:
1. `TestModeRegistryNormalizeRules`: `classic`, `practice`, `time_attack` defaults, numeric bounds clamping (`globalTimeLimitSec` clamped `30..1800`, `speedBonusMax` `0..500`, `negativePenalty` `0..500`), rejecting `reviewFilter != "all"` in non-practice (`ERR_VALIDATION`), rejecting `reviewFilter != "all"` for unauthenticated (`ERR_UNAUTHORIZED`) and guest (`ERR_FORBIDDEN`), rejecting unknown mode.
2. `TestModeRegistryTimings`: `time_attack` returns `QuestionDuration == 0` and `SpeedWindow > 0` (using question timeLimit / fallback `20s`); `classic` returns both `QuestionDuration > 0` and equal `SpeedWindow`; `practice` returns `0` for both.
3. `TestScoringPipelineComponents`: tests exact points for full correct (`base + difficulty(medium=1.25) + speed + streak(2..)`), partial credit (`ratio = 0.5` awards rounded half base + proportional speed, keeps streak unchanged), wrong answer negative penalty clamped cleanly to `MinScore`, and unconditional `0` delta for `IsSkip` / `IsTimeout`.
4. `BenchmarkScoringPipeline`: benchmarks `pipeline.Evaluate(input)` across 5 active strategies.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/modules/game -v`
Expected: FAIL (`package ... undefined`)

- [ ] **Step 3: Implement `types.go`, `mode.go`, and `scoring.go`**

Follow spec §5.2 exact interfaces, constants, GoDoc comments, validation clamps, `ModeHandler` implementations (`classic`, `practice`, `time_attack`), thread-safe `ModeRegistry`, and zero-allocation ordered `ScoringPipeline`.

- [ ] **Step 4: Run tests and benchmark**

Run: `cd backend && go test -v -bench=. -benchmem ./internal/modules/game`
Expected: PASS (all unit tests green; benchmark runs cleanly `< 5000 ns/op`)

- [ ] **Step 5: Commit**

```bash
git add backend/internal/modules/game/types.go backend/internal/modules/game/mode.go backend/internal/modules/game/scoring.go backend/internal/modules/game/mode_scoring_test.go
git commit -m "feat(game): implement pluggable ModeRegistry and ScoringPipeline"
```

---

### Task 3: Result & Topic Breakdown Aggregator

**Files:**
- Create: `backend/internal/modules/game/result.go`
- Create: `backend/internal/modules/game/result_test.go`

**Interfaces:**
- Consumes: `SessionQuestionSnapshot`, `PlayerAnswerRecord`, `SessionPlayerRecord`, `ModeHandler`, `SessionRules`
- Produces: `ComputeResult(mode string, handler ModeHandler, rules SessionRules, startedAt, endedAt time.Time, questions []SessionQuestionSnapshot, answers []PlayerAnswerRecord, player SessionPlayerRecord) (GameResultSummary, []TopicBreakdownItem)`

- [ ] **Step 1: Write failing tests in `backend/internal/modules/game/result_test.go`**

Test cases:
1. `TestComputeResultClassicComplete`: checks counts (`correct`, `partial`, `incorrect`, `skipped`, `timedOut`, `unanswered`), partial credit ratio included in `accuracyPercent`, theoretical `maxPossibleScore` across all `totalQuestions`, Rank thresholds (`S >= 90`, `A >= 75`, `B >= 60`, `C >= 40`, `D < 40`), and ordered `TopicBreakdown` per-topic accuracy/avgLatency/points.
2. `TestComputeResultTimeAttackPartialRun`: 120 questions total, player answers 4 of 4 correctly and time expires -> `accuracyPercent == 100.0`, `rank == "S"`, `unansweredCount == 116`, `maxPossibleScore` scoped to attempted `4` questions.
3. `TestComputeResultEmptyOrSkipped`: all skipped/0 answered -> `accuracyPercent == 0`, `rank == "D"`, zero division guard intact.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/modules/game -run TestComputeResult -v`
Expected: FAIL (`ComputeResult` undefined)

- [ ] **Step 3: Implement `result.go`**

Implement exact §5.4 formulas cleanly in pure functions with GoDoc comments.

- [ ] **Step 4: Run tests**

Run: `cd backend && go test ./internal/modules/game -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/modules/game/result.go backend/internal/modules/game/result_test.go
git commit -m "feat(game): add deterministic session result and topic breakdown aggregator"
```

---

### Task 4: PostgreSQL Repository & Redis Hot-State Cache

**Files:**
- Create: `backend/internal/modules/game/repository.go`
- Create: `backend/internal/modules/game/state_cache.go`
- Create: `backend/internal/modules/game/repository_pg.go`
- Create: `backend/internal/modules/game/state_cache_test.go`

**Interfaces:**
- Consumes: `types.go` structs
- Produces: `Repository` interface (`LoadQuizSource`, `CreateSession`, `GetSessionBundle`, `MutateSession`, `SaveResult`, `GetResult`, `ListHistory`, `SetQuestionFlag`, `GetQuizProgressSummary`), `HotStateStore` interface (`Get`, `Set`, `Delete`), `NewPostgresRepository(pool *pgxpool.Pool)`, `NewRedisHotStateCache(rdb *goredis.Client)`

- [ ] **Step 1: Write failing cache unit tests in `backend/internal/modules/game/state_cache_test.go`**

Test cases:
- `TestRedisHotStateCacheNilClientNoOp`: `Get` returns `(HotSessionState{}, false, nil)`, `Set` and `Delete` return `nil` gracefully.
- `TestRedisHotStateCacheRoundTrip`: when `TEST_REDIS_URL` env var is set (or via mini in-memory test double when unset), verifies JSON round-trip preserves `HotSessionState` fields cleanly and keys use `game:session:{id}` with positive TTL.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd backend && go test ./internal/modules/game -run TestRedisHotStateCache -v`
Expected: FAIL (`NewRedisHotStateCache` undefined)

- [ ] **Step 3: Implement `repository.go`, `state_cache.go`, and `repository_pg.go`**

Design details:
- `MutateSession(ctx, sessionID, func(ctx, txSession) error)` executes inside one `pgx.Tx` with `SELECT ... FROM game_sessions WHERE id = $1 FOR UPDATE`, hydrating current `SessionPlayerRecord` and settled `PlayerAnswerRecord` slice cleanly.
- `CreateSession` uses `pgx.Batch` to insert all `N` `SessionQuestionSnapshot` rows in a single DB round-trip inside the creation transaction.
- `MutateSession` updates `game_sessions`, `session_players`, inserts new `player_answers` (`ON CONFLICT DO NOTHING` + re-read check), bulk inserts `score_events` via `pgx.Batch`, conditionally upserts `user_question_progress` ONLY when `userID != nil`, and upserts `game_results` when `completed`.
- `ListHistory` queries `game_sessions` joined with `session_players` & optional `game_results` summary using `(host_user_id, created_at DESC)` index (`user_id` bound only).

- [ ] **Step 4: Run unit & compile checks**

Run: `cd backend && go vet ./internal/modules/game/... && go test ./internal/modules/game -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/modules/game/repository.go backend/internal/modules/game/state_cache.go backend/internal/modules/game/repository_pg.go backend/internal/modules/game/state_cache_test.go
git commit -m "feat(game): implement PG repository port and Redis hot-state cache"
```

---

### Task 5: Game Engine Lifecycle Service

**Files:**
- Create: `backend/internal/modules/game/service.go`
- Create: `backend/internal/modules/game/service_test.go`

**Interfaces:**
- Consumes: `Repository`, `HotStateStore`, `ModeRegistry`, `ScoringPipeline`, `contracts.QuestionEngine`, `contracts.PolicyProvider`, `clock.Clock`
- Produces: `Service` methods (`ListModes`, `CreateSession`, `GetSession`, `SubmitAnswer`, `NextOrSkip`, `PauseSession`, `ResumeSession`, `FinishSession`, `GetResult`, `ListHistory`, `SetQuestionFlag`, `GetQuizProgressSummary`, `VerifyPlayerToken`)

- [ ] **Step 1: Write failing unit tests in `backend/internal/modules/game/service_test.go`**

Using an in-memory thread-safe mock `Repository`, mock `HotStateStore` (with hit counters!), `clock.FixedClock`, and real `question.NewDefaultRegistry()`, write focused tests covering EVERY requirement and Review Focus case:
1. `TestCreateSessionAccessAndQuizGates`: signed-in creator/player (`can_play_public_solo`), denied player (`ERR_FORBIDDEN`), anonymous blocked when `AllowAnonymousSolo == false` (`ERR_ANONYMOUS_SOLO_DISABLED`), Guest JWT (`IsGuest: true`) allowed with `user_id == nil` + `guest_id != nil` + `playerTokenHash` when `AllowAnonymousSolo == true` (and denied when `false`), unlisted published quiz playable, own draft playable, other's draft forbidden (`ERR_FORBIDDEN`), archived blocked.
2. `TestGetSessionRedisHotHitZeroDBReads`: `CreateSession` warms cache -> 2nd `GetSession` reads solely from `HotStateStore` (`repo.GetSessionCalls == 0`) AND strips `answerSchema` & `explanation` from unanswered `CurrentQuestion`.
3. `TestClassicLifecycleTimeoutAndIdempotency`: submit answer -> duplicate `idempotencyKey` returns exact cached `SubmitAnswerOutcome` with zero double scoring -> two rapid distinct calls on same `sessionQuestionId` do not double-score -> late `SubmitAnswer` past `questionDeadlineAt + grace` settles `timed_out = true` and returns `409 ERR_QUESTION_EXPIRED` -> `GET /sessions/{id}` after deadline lazily advances/completes -> `Pause`/`Resume` shifts deadline cleanly.
4. `TestPracticeFilterImmediateRevealAndFlag`: topic + `wrong_or_flagged` filters -> `ImmediateFeedback` includes `answerSchema` + `explanation` on `SubmitAnswer` and on cold-cache/reload `GetSession` while awaiting next -> final question keeps `awaitingNext = true` until `NextOrSkip` -> permanent `Skip` resets streak, avoids negative penalty, and leaves `user_question_progress` untouched -> `SetQuestionFlag` blocks Guest JWT (`403`).
5. `TestTimeAttackGlobalExpiry`: global deadline (`180s`), fast answers receive soft `SpeedWindowMs` speed bonus, interaction after `sessionDeadlineAt + grace` completes session and returns `409 ERR_SESSION_COMPLETED`, cold cache fallback rebuilds full session from PG when cache returns miss.
6. `TestSessionOwnershipEnforcement`: another user or wrong/missing `playerToken` gets `403 ERR_FORBIDDEN` on `GetSession`, `SubmitAnswer`, `GetResult`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd backend && go test ./internal/modules/game -run Test -v`
Expected: FAIL (`NewService` undefined)

- [ ] **Step 3: Implement `service.go`**

Ensure constant-time HMAC/SHA-256 hash comparison (`subtle.ConstantTimeCompare`), strict zero-leak projection (`toPublicSnapshot`), clean `ModeHandler` delegation (zero `switch mode` statements), and graceful write-through Redis sync on mutations.

- [ ] **Step 4: Run all game unit tests & benchmarks**

Run: `cd backend && go test -v -race ./internal/modules/game/...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/modules/game/service.go backend/internal/modules/game/service_test.go
git commit -m "feat(game): implement server-authoritative game session lifecycle service"
```

---

### Task 6: HTTP Handlers, Router Wiring & Integration Tests

**Files:**
- Create: `backend/internal/modules/game/handler.go`
- Create: `backend/internal/modules/game/handler_test.go`
- Modify: `backend/cmd/server/main.go`
- Modify: `backend/cmd/server/server_integration_test.go`

**Interfaces:**
- Consumes: `game.Service`, `contracts.RouteAuth`, `httpx`
- Produces: `game.Handler` (`RegisterRoutes(api chi.Router, mw contracts.RouteAuth)`) mounted in `cmd/server/main.go`.

- [ ] **Step 1: Write failing handler & integration tests in `backend/internal/modules/game/handler_test.go` and `backend/cmd/server/server_integration_test.go`**

Tests:
- `handler_test.go`: HTTP parsing/status codes (`400` bad UUID / JSON, `401` on `/history` anon, `403` on `/history` Guest JWT, cookie `cobham_solo_token` + `X-Session-Player-Token` forwarding, cookie flags `HttpOnly` + `Path=/api/v1/sessions`).
- `server_integration_test.go` (`TestPhase3SoloGameEngineEndToEnd`): full HTTP lifecycle against real PostgreSQL + Redis (auto-skipped if env vars absent, verified explicitly during Task 6 & final check with running DB/Redis!): create/seed quiz covering all 6 question types -> start `classic` as registered user -> pause -> resume -> answer all 6 types (verifying idempotent retry + no `answerSchema` leak in active `GET`) -> click final `/next` -> `GET /result` (`S` rank + topic breakdown) -> flush Redis key & reload `/result` + `/history` -> test anonymous solo with cookie & rejected rogue caller -> test `practice` flag + `wrong_or_flagged` replay!

- [ ] **Step 2: Run handler tests to verify they fail**

Run: `cd backend && go test ./internal/modules/game -run TestHandler -v`
Expected: FAIL (`NewHandler` undefined)

- [ ] **Step 3: Implement `handler.go` and wire `cmd/server/main.go`**

Mount routes matching exact §5.5 spec table (keeping `/sessions/history` static route registered before `/sessions/{id}` in Chi, or Chi handles literal/param cleanly — explicitly order `/sessions/history` before `/sessions/{id}`!).

- [ ] **Step 4: Run full backend vet, unit tests, and integration tests**

Run: `cd backend && go vet ./... && go test -count=1 ./...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add backend/internal/modules/game/handler.go backend/internal/modules/game/handler_test.go backend/cmd/server/main.go backend/cmd/server/server_integration_test.go
git commit -m "feat(game): wire HTTP endpoints and end-to-end Phase 3 integration tests"
```

---

### Task 7: Frontend Contracts, Localized Dictionary, Pinia Store & Routing

**Files:**
- Modify: `frontend/src/shared/types/api.ts`
- Modify: `frontend/src/shared/i18n/vi.ts`
- Modify: `frontend/src/shared/api/client.ts` (verify/allow custom headers passthrough cleanly if not already supported — inspect first!)
- Create: `frontend/src/shared/stores/gameStore.ts`
- Create: `frontend/src/shared/stores/gameStore.spec.ts`
- Modify: `frontend/src/app/router/index.ts`
- Modify: `frontend/src/shared/components/AppHeader.vue` (add registered-user `Lịch sử chơi` link)

**Interfaces:**
- Produces: `GameModeDescriptor`, `SessionRules`, `GameSessionSnapshot`, `SubmitAnswerOutcome`, `GameResultDetail`, `GameHistoryResult`, `QuizProgressSummary` (`api.ts`); `useGameStore` (`gameStore.ts`); lazy routes `/play/:quizId`, `/sessions/:id`, `/sessions/:id/result`, `/history` (`router/index.ts`).

- [ ] **Step 1: Write failing store & router tests in `frontend/src/shared/stores/gameStore.spec.ts`**

Tests:
- `fetchModes` caches descriptors.
- `startSession` persists `playerToken` in `sessionStorage` and attaches `X-Session-Player-Token` header on subsequent `fetchSession`, `submitAnswer`, `nextOrSkip`, `pauseSession`, `resumeSession`, `finishSession`, `fetchResult` calls.
- Router guard redirects unauthenticated or `isGuest` caller away from `/history` (`guest` redirected cleanly instead of failing API).

- [ ] **Step 2: Run Vitest on store spec to verify it fails**

Run: `cd frontend && bun run test src/shared/stores/gameStore.spec.ts`
Expected: FAIL (`gameStore` not found)

- [ ] **Step 3: Implement types, i18n keys (`vi.ts`), `gameStore.ts`, router routes & `AppHeader` nav link**

Ensure all 6 new `ERR_*` codes (`ERR_GAME_MODE_NOT_FOUND`, `ERR_SESSION_COMPLETED`, `ERR_SESSION_PAUSED`, `ERR_SESSION_NOT_PAUSED`, `ERR_QUESTION_EXPIRED`, `ERR_NO_MATCHING_QUESTIONS`) and complete localized UI strings (`game.*`) exist in `vi.ts`, and every exported symbol carries JSDoc.

- [ ] **Step 4: Run Vitest store test**

Run: `cd frontend && bun run test src/shared/stores/gameStore.spec.ts`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add frontend/src/shared/types/api.ts frontend/src/shared/i18n/vi.ts frontend/src/shared/api/client.ts frontend/src/shared/stores/gameStore.ts frontend/src/shared/stores/gameStore.spec.ts frontend/src/app/router/index.ts frontend/src/shared/components/AppHeader.vue
git commit -m "feat(frontend): add Phase 3 game API contracts, vi i18n keys, store and routes"
```

---

### Task 8: GBA Gameplay UI Views, Timer/Reveal Components & HomeView Solo Entry

**Files:**
- Create: `frontend/src/modules/game/components/GameTimerBar.vue`
- Create: `frontend/src/modules/game/components/AnswerRevealBox.vue`
- Create: `frontend/src/modules/game/components/ScoreDeltaBanner.vue`
- Create: `frontend/src/modules/game/PlaySetupView.vue`
- Create: `frontend/src/modules/game/GameSessionView.vue`
- Create: `frontend/src/modules/game/GameResultView.vue`
- Create: `frontend/src/modules/game/GameHistoryView.vue`
- Modify: `frontend/src/modules/dashboard/HomeView.vue`
- Modify: `frontend/src/modules/dashboard/HomeView.spec.ts`
- Create: `frontend/src/modules/game/gameViews.spec.ts`

**Interfaces:**
- Consumes: `useGameStore`, `useQuizStore`, `useAuthStore`, `useSystemStore`, `QuestionRenderer`, `PixelIcon`, `useRetroSfx`, `t`
- Produces: Complete playable GBA Crisp RPG UI across all 6 question types, solo config, live gameplay HUD, answer reveal, result & topic analytics, and personal match history.

- [ ] **Step 1: Write failing component & view tests in `frontend/src/modules/game/gameViews.spec.ts` and extend `HomeView.spec.ts`**

Test assertions:
- `HomeView.spec.ts`: shows `"Chơi Solo"` (`/play/:id`) CTA on published cards when solo allowed, hides/shows lock banner accurately for signed-in users without `can_play_public_solo` vs guests when `allowAnonymousSolo == false`.
- `gameViews.spec.ts`:
  - `AnswerRevealBox`: renders localized correct answers cleanly across all 6 question types (`single_choice`, `multiple_choice`, `true_false`, `short_answer`, `fill_blank`, `matching`).
  - `GameTimerBar`: computes server-adjusted remaining seconds, applies warning colors `< 25%`, emits `expired` cleanly, includes accessible `role="progressbar"` & `aria-valuenow`.
  - `PlaySetupView`: switches between `classic`, `practice`, `time_attack`, renders topic/review filters only in `practice`, disables non-all review filters for guest/anonymous, calls `startSession` and navigates to `/sessions/:id`.
  - `GameSessionView`: renders HUD score/streak/progress bar, submits answer via `<QuestionRenderer>`, displays `ScoreDeltaBanner` & `AnswerRevealBox` on `immediateFeedback`, triggers Practice Flag button, handles `409 ERR_QUESTION_EXPIRED` refresh smoothly, advances with `Next` / `Finish`.
  - `GameResultView`: renders Rank crest (`S/A/B/C/D`), topic breakdown bars, ordered question reviews, and `"Ôn lại câu làm sai"` Practice launcher when eligible.

- [ ] **Step 2: Run Vitest on new & modified specs to verify failure**

Run: `cd frontend && bun run test src/modules/game/gameViews.spec.ts src/modules/dashboard/HomeView.spec.ts`
Expected: FAIL (`modules/game/...` missing)

- [ ] **Step 3: Implement all gameplay components, 4 views, and `HomeView.vue` Solo CTA**

Follow GBA Crisp RPG classes (`.gba-panel`, `.gba-dialog`, `.gba-btn-*`, `.gba-progress-track`, `.gba-badge*`, `min-h-11` buttons, `font-pixel` `>= 18px`, `prefers-reduced-motion`, `useRetroSfx`), keeping timers strictly encapsulated inside `GameTimerBar.vue`.

- [ ] **Step 4: Run complete frontend tests + production build**

Run: `cd frontend && bun run test && bun run build`
Expected: PASS (0 test failures, clean Vite production bundle with lazy game chunks)

- [ ] **Step 5: Commit**

```bash
git add frontend/src/modules/game/ frontend/src/modules/dashboard/HomeView.vue frontend/src/modules/dashboard/HomeView.spec.ts
git commit -m "feat(frontend): implement GBA Crisp RPG gameplay views, timer HUD, and result analytics"
```

