# Phase 3 Completeness: Survival, Free-Sheet & OpenAPI SSOT Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task cleanly using strict TDD.

**Goal:** Add `survival` (`maxLives`) and `free_sheet` (`navigationMode` + drafts + batch grading) plus minor Phase 3 polish (`supportsScoring`, `quiz.defaultRules` preset, history pagination, `ResumeSession` zero-remaining guard) and sync `backend/api/openapi.yaml` cleanly as SSOT.

**Architecture:** Extend `backend/internal/modules/game/` strictly via `SessionRules`, `ModeRegistry`, and additive migration `000004_phase3_survival_freesheet`. Share one atomic `MutateSession` persistence boundary and one `HotSessionState` Redis payload while ensuring `free_sheet` never leaks answer keys and `survival` enforces life loss and elimination atomically on the server.

**Tech Stack:** Go 1.27 (`chi`, `pgx/v5`, `go-redis/v9`, `golang-migrate`), PostgreSQL 16, Redis 7, OpenAPI 3.1.0, Vue 3 + TypeScript + Pinia + Vitest + Vite.

**Spec:** [222142-phase-3-survival-freesheet-openapi-design.md](../../specs/2026-12-01/222142-phase-3-survival-freesheet-openapi-design.md)

## Global Constraints
- Never modify already-merged migrations `000001`–`000003`; add `000004_phase3_survival_freesheet.{up,down}.sql` additively.
- `AnswerSchema` and `Explanation` MUST NEVER appear in active `PublicSessionSnapshot` questions (`Questions[]` or `CurrentQuestion`) prior to settling that question under `ImmediateFeedback`.
- Reject invalid rule combinations deterministically: `allowAnswerChange && revealTiming == 'immediate'`, `navigationMode == 'free_sheet' && maxLives > 0`, and `navigationMode == 'free_sheet' && questionTimeLimitSec > 0`.
- Zero hardcoded Vietnamese strings inside Vue templates; place every label cleanly in `frontend/src/shared/i18n/vi.ts`.
- Preserve 100% pass rate across existing Phase 1–3 backend and frontend test suites (`go test -count=1 -race ./...`, `bun run test`, `bun run build`).

## Review Focus
1. **Free-sheet draft tamper after check:** Calling `PUT /sessions/{id}/drafts` for a question already checked/locked in Practice immediate mode must return `409 ERR_CONFLICT`, never overwriting `Answers` or resetting score.
2. **Idempotent replay vs elimination in Survival:** Re-submitting the SAME `idempotencyKey` right on the killing blow must return the settled `idempotentReplay: true` outcome, whereas submitting a *new* answer after `player.status == 'eliminated'` returns `409 ERR_PLAYER_ELIMINATED` (`ERR_SESSION_COMPLETED` / `ERR_PLAYER_ELIMINATED`).
3. **Free-sheet batch finish under missing drafts & partial credit:** Finishing a `free_sheet` session with some drafted answers and some blank unanswered questions must grade only drafted questions, treat undrafted questions cleanly as `unanswered` (not skipped/timed out unless global timeout), and batch-upsert `user_question_progress` for all graded questions in one transaction.
4. **Global timeout auto-grading in Free-Sheet:** When `SessionDeadlineAt + grace` expires in `free_sheet`, `GetSession` / `SubmitAnswer` / `PutDraft` must grade any saved drafts before completing cleanly at `SessionDeadlineAt`.
5. **Backward compatibility on `immediateFeedback` JSON:** Legacy callers sending only `{ "immediateFeedback": false }` or `{}` without explicit `navigationMode`/`revealTiming` keep identical classic/practice/time_attack behavior.

---

### Task 1: Error Code, Additive Migration `000004`, Mode & Rule Invariants

**Files:**
- Modify: `backend/internal/shared/errors/errors.go`
- Create: `backend/migrations/000004_phase3_survival_freesheet.up.sql`
- Create: `backend/migrations/000004_phase3_survival_freesheet.down.sql`
- Modify: `backend/internal/platform/database/migrate_test.go`
- Modify: `backend/internal/modules/game/types.go`
- Modify: `backend/internal/modules/game/mode.go`
- Test: `backend/internal/modules/game/mode_scoring_test.go`

- [ ] Step 1: Add `ErrPlayerEliminated` + HTTP conflict mapping (`errors.go`) and `000004` migration adding `free_sheet_drafts JSONB NOT NULL DEFAULT '{}'::jsonb` on `game_sessions`, updating `migrate_test.go` up/down assertions.
- [ ] Step 2: Extend `types.go` with `ModeSurvival`, `NavSequential`, `NavFreeSheet`, `RevealImmediate`, `RevealOnQuestionEnd`, `RevealOnGameEnd`, `SessionRules` fields (`NavigationMode`, `AllowAnswerChange`, `RevealTiming`, `MaxLives`, `StopOnLastSurvivor`), `ModeCapabilities` (`SupportsScoring`, `SupportsSurvival`, `SupportsFreeSheet`), `SessionPlayerRecord.RemainingLives`, `PublicPlayerState.RemainingLives`, `GameResultSummary.Eliminated`, `HotSessionState.FreeSheetDrafts`, `PublicSessionSnapshot.{Questions, Drafts, CheckedFeedback}`, and `PutDraftInput`.
- [ ] Step 3: Implement `survivalModeHandler` and rule invariants in `mode.go`; verify tests in `mode_scoring_test.go` cover survival bounds, free-sheet incompatibilities, and legacy `immediateFeedback` backward compat.
- [ ] Step 4: Run `go test -count=1 ./internal/modules/game ./internal/platform/database` -> PASS and commit.

### Task 2: Repository & Redis Cache Upgrades (`remaining_lives`, `free_sheet_drafts`, Batched Mutations)

**Files:**
- Modify: `backend/internal/modules/game/repository.go`
- Modify: `backend/internal/modules/game/repository_pg.go`
- Modify: `backend/internal/modules/game/state_cache.go`
- Test: `backend/internal/modules/game/state_cache_test.go`

- [ ] Step 1: Add `ProgressMutation` slice + `NewAnswers []PlayerAnswerRecord` to `MutationChanges`.
- [ ] Step 2: Update `repository_pg.go` (`CreateSession`, `GetSession`, `MutateSession`) to persist/read `game_sessions.free_sheet_drafts` and `session_players.remaining_lives`, batch insert `NewAnswers`, and batch upsert `ProgressUpdates` atomically inside the `MutateSession` transaction.
- [ ] Step 3: Update `state_cache_test.go` to verify `FreeSheetDrafts` + `RemainingLives` JSON round-trip in Redis and `go test -count=1 -race ./internal/modules/game` -> PASS and commit.

### Task 3: Game Engine Survival, Free-Sheet, `PutDraft` & HTTP Handler

**Files:**
- Modify: `backend/internal/modules/game/result.go`
- Modify: `backend/internal/modules/game/service.go`
- Modify: `backend/internal/modules/game/handler.go`
- Test: `backend/internal/modules/game/result_test.go`
- Test: `backend/internal/modules/game/service_test.go`
- Test: `backend/internal/modules/game/handler_test.go`
- Test: `backend/cmd/server/server_integration_test.go`

- [ ] Step 1: Update `result.go` to record `Summary.Eliminated = (player.Status == "eliminated")` and verify `result_test.go`.
- [ ] Step 2: Update `service.go` (`CreateSession`, `GetSession`, `PutDraft`, `SubmitAnswer`, `NextOrSkip`, `FinishSession`, `ResumeSession`, `recordTimeoutAndAdvanceInPlace`, `reconcileExpiredDeadline`, `toPublicSnapshot`):
  - Survival life initialization (`MaxLives`), decrement on wrong answer / timeout / skip, immediate Solo completion + `ERR_PLAYER_ELIMINATED` on new answer after elimination while preserving idempotent replay.
  - Free-sheet upfront `Questions` projection (secret-stripped + live `IsFlagged`), `PutDraft`, individual Practice check-and-lock (`CheckedFeedback`), batch grading of remaining `FreeSheetDrafts` in `FinishSession` and global deadline expiry, plus `ResumeSession` zero-remaining fix.
- [ ] Step 3: Wire `PUT /sessions/{id}/drafts` in `handler.go` and add unit/integration tests across `service_test.go`, `handler_test.go`, and `server_integration_test.go`.
- [ ] Step 4: Run `go vet ./...` & full `go test -count=1 -race ./...` (against real PG16 + Redis7) -> PASS and commit.

### Task 4: OpenAPI 3.1 SSOT Synchronization (`backend/api/openapi.yaml`)

**Files:**
- Modify: `backend/api/openapi.yaml`

- [ ] Step 1: Bump `info.version` to `3.0.0`, register `Game` tag, and document all 13 Phase 3 paths (`GET /game-modes`, `POST /sessions`, `GET /sessions/{id}`, `PUT /sessions/{id}/drafts`, `POST /sessions/{id}/answers`, `POST /sessions/{id}/next`, `POST /sessions/{id}/pause`, `POST /sessions/{id}/resume`, `POST /sessions/{id}/finish`, `GET /sessions/{id}/result`, `GET /sessions/history`, `POST /progress/questions/{questionId}/flag`, `GET /quizzes/{id}/progress-summary`) and schemas cleanly matching `handler.go` + `types.go`.
- [ ] Step 2: Validate OpenAPI YAML syntax using Go `go.yaml.in/yaml/v3` parser check, verify required tags/paths match `handler.go`, and commit.

### Task 5: Frontend Types, i18n, `gameStore`, `PlaySetupView` & `GameHistoryView` Pagination

**Files:**
- Modify: `frontend/src/shared/types/api.ts`
- Modify: `frontend/src/shared/i18n/vi.ts`
- Modify: `frontend/src/shared/stores/gameStore.ts`
- Modify: `frontend/src/shared/stores/gameStore.spec.ts`
- Modify: `frontend/src/modules/game/PlaySetupView.vue`
- Modify: `frontend/src/modules/game/GameHistoryView.vue`

- [ ] Step 1: Add TypeScript types for `survival`, `free_sheet`, `remainingLives`, `eliminated`, `PutDraftPayload`, `ModeCapabilities.{supportsScoring,supportsSurvival,supportsFreeSheet}`, i18n strings in `vi.ts`, and `putDraft` action in `gameStore.ts` + `gameStore.spec.ts`.
- [ ] Step 2: Update `PlaySetupView.vue` (`supportsScoring` capability check, `survival` + `maxLives` picker, `free_sheet` + `allowAnswerChange` toggles, `quiz.defaultRules` apply preset button) and `GameHistoryView.vue` pagination controls (`limit = 20`).
- [ ] Step 3: Run `bun run test` -> PASS and commit.

### Task 6: Frontend Survival Hearts HUD, Free-Sheet Arena & Result Badge

**Files:**
- Modify: `frontend/src/modules/game/GameSessionView.vue`
- Modify: `frontend/src/modules/game/GameResultView.vue`
- Modify: `frontend/src/modules/game/gameViews.spec.ts`

- [ ] Step 1: Render Survival lives indicator (`remainingLives` hearts) in `GameSessionView.vue` and `summary.eliminated` badge in `GameResultView.vue`.
- [ ] Step 2: Render `free_sheet` Question Navigator Grid (`1..N` showing active/drafted/checked/flagged state), free jump / Prev / Next buttons, debounced + explicit draft save (`PUT /sessions/{id}/drafts`), per-question check button when allowed, and Exam Finish confirmation modal showing answered vs remaining counts.
- [ ] Step 3: Add Vitest specs in `gameViews.spec.ts`, run `bun run test && bun run build` -> PASS and commit.
