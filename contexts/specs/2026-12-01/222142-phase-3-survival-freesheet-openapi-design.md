# Phase 3 Completeness: Survival Mode, Free-Sheet Exam Flow & OpenAPI SSOT

## 1. Intent & Why
Complete the remaining Solo MVP game engine rules and SSOT contracts prior to building Phase 4 Realtime Multiplayer Rooms:
1. **`survival` (`maxLives`)** — Solo and future Multiplayer lives/elimination rule where wrong answers or timeouts deduct lives until `0` (`eliminated`).
2. **`free_sheet` (`navigationMode` + `allowAnswerChange` + `revealTiming`)** — Exam/Practice sheet navigation delivering all public questions upfront, allowing free jumping and draft edits (`PUT /sessions/{id}/drafts`), with batch grading on session finish or individual check-and-lock in Practice.
3. **Phase 3 Polish & OpenAPI SSOT** — `supportsScoring` capability flag, optional `quiz.defaultRules` preset selector in `PlaySetupView`, offset/limit pagination controls in `GameHistoryView`, `ResumeSession` zero-remaining guard, and full OpenAPI 3.1 contract sync in `backend/api/openapi.yaml`.

## 2. Approaches Considered
1. **Separate standalone services for `free_sheet` and `survival`:** Creates duplicate quiz loading, auth binding, progress updates, and snapshot logic. Rejected.
2. **Extend `game.ModeRegistry` + `SessionRules` + additive migration `000004`:** Keeps one authoritative `Service`, one `MutateSession` transactional boundary, one `HotSessionState` Redis payload, and prepares `maxLives` / `stopOnLastSurvivor` / `remaining_lives` directly for Phase 4 rooms. **Chosen.**

## 3. Domain & Backend Design (`backend/internal/modules/game/`)

### 3.1. Additive Migration `000004_phase3_survival_freesheet`
- `ALTER TABLE game_sessions ADD COLUMN IF NOT EXISTS free_sheet_drafts JSONB NOT NULL DEFAULT '{}'::jsonb;`
- Keep `000001`–`000003` untouched.
- Persist and load `session_players.remaining_lives` (already present in `000001`) inside `PostgresRepository.CreateSession`, `GetSession`, and `MutateSession`.

### 3.2. `SessionRules`, `ModeCapabilities` & Compatibility Invariants (`types.go`, `mode.go`)
- Add `MaxLives int` (`json:"maxLives"`, clamped `[0, 10]`), `StopOnLastSurvivor bool` (`json:"stopOnLastSurvivor"`), `NavigationMode string` (`"sequential_locked"` | `"free_sheet"`), `AllowAnswerChange bool`, `RevealTiming string` (`"immediate"` | `"on_question_end"` | `"on_game_end"`).
- Keep `ImmediateFeedback` synced cleanly with `RevealTiming` (`RevealTiming == "immediate"` -> `ImmediateFeedback = true`; omitting `RevealTiming` derives `"immediate"` or `"on_game_end"` from `ImmediateFeedback` for backward compatibility).
- Add `ModeCapabilities`: `SupportsScoring bool`, `SupportsSurvival bool`, `SupportsFreeSheet bool`.
  - Register `ModeSurvival = "survival"` preset (`DefaultRules`: `MaxLives: 3`, `NavigationMode: "sequential_locked"`, `QuestionTimeLimitSec: 20`, `AllowPause: true`, `AllowSkip: false`, `ImmediateFeedback: true`).
  - `classic` also sets `SupportsSurvival: true`, `SupportsFreeSheet: true`, `SupportsScoring: true`.
  - `practice` sets `SupportsScoring: false`, `SupportsFreeSheet: true`, `SupportsSurvival: false`.
  - `time_attack` sets `SupportsScoring: true`, `SupportsFreeSheet: true`, `SupportsSurvival: false`.
- Compatibility invariants in `NormalizeRules`:
  1. Reject `AllowAnswerChange == true && RevealTiming == "immediate"` (`ERR_VALIDATION`, `reason: "answer_change_requires_deferred_reveal"`).
  2. Reject `NavigationMode == "free_sheet" && MaxLives > 0` (`ERR_VALIDATION`, `reason: "survival_requires_sequential"`).
  3. Reject `NavigationMode == "free_sheet" && QuestionTimeLimitSec > 0` (`ERR_VALIDATION`, `reason: "free_sheet_disallows_per_question_timer"`); when `NavigationMode == "free_sheet"` in `classic`, clamp question timer off cleanly so `QuestionDuration` returns `0`.
  4. When `AllowAnswerChange == true`, `SpeedBonusEnabled` only computes whole-session speed if `GlobalTimeLimitSec > 0` (per-question speed bonus disabled cleanly for `free_sheet`).

### 3.3. Survival Execution & Error Code
- New error code `ErrPlayerEliminated = "ERR_PLAYER_ELIMINATED"` (`409 Conflict` or `403` — using `409 Conflict` matching session terminal state semantics in `errors.go`).
- When `rules.MaxLives > 0`:
  - `player.RemainingLives` starts at `rules.MaxLives`.
  - Wrong answer (`!eval.IsCorrect`) or question timeout (`recordTimeoutAndAdvanceInPlace`) or skip deducts 1 life (`RemainingLives = max(0, RemainingLives-1)`).
  - Hitting `RemainingLives == 0` transitions `player.Status = "eliminated"`, completes Solo session immediately via `completeSessionInPlace`, sets `GameResultSummary.Eliminated = true`, and records `EndedAt`.
  - Calling `SubmitAnswer` / `NextOrSkip` while `player.Status == "eliminated"` returns `ERR_PLAYER_ELIMINATED`.

### 3.4. `free_sheet` Lifecycle & Endpoints (`service.go`, `handler.go`, `repository_pg.go`)
- Add `FreeSheetDrafts map[string]json.RawMessage` to `HotSessionState`.
- Add `Questions []PublicQuestionDTO` (`omitempty`, secret-stripped + `IsFlagged`), `Drafts map[string]json.RawMessage` (`omitempty`), and `CheckedFeedback map[string]CurrentQuestionFeedback` (`omitempty`) to `PublicSessionSnapshot` when `Rules.NavigationMode == "free_sheet"`.
- New endpoint `PUT /api/v1/sessions/{id}/drafts` (`PutDraftInput{ SessionQuestionID, Submission }`):
  - Saves/overwrites submission in `state.FreeSheetDrafts[qId]` if `NavigationMode == "free_sheet"`, session `in_progress`, not past global deadline + grace, and question has not already been individually locked/settled in `Answers`.
  - If an answer record already exists in `Answers` (e.g., Practice single-question check already revealed it), returns `409 ERR_CONFLICT` (`reason: "question_already_locked"`).
- `SubmitAnswer` in `free_sheet`:
  - Allows answering any `sessionQuestionId` present in `state.Questions` (no `CurrentQuestionIndex` lock).
  - If `RevealTiming == "immediate"` (e.g., Practice "Kiểm tra ngay"): evaluates & settles that question into `Answers` immediately, removes from `FreeSheetDrafts` (locks it), sets `CheckedFeedback`, does NOT auto-advance or finish until caller clicks Finish or checks all!
  - If `RevealTiming != "immediate"` and `!AllowAnswerChange`: settles question into `Answers` without clearing pending finish.
- `FinishSession` & Global Deadline Timeout in `free_sheet`:
  - Grades all unresolved questions present in `state.FreeSheetDrafts` deterministically in question order, appends `PlayerAnswerRecord` entries, computes final `Score`, `Streak`, `ProgressUpdates` batch (using upgraded `MutationChanges.ProgressUpdates []ProgressMutation` & `NewAnswers []PlayerAnswerRecord`), persists `game_results`, and marks session `completed`.

### 3.5. `ResumeSession` Edge Fix & OpenAPI Sync (`backend/api/openapi.yaml`)
- In `ResumeSession`: if `handler.SessionDuration(state.Rules) > 0 && state.PausedRemainingMs <= 0`, finalize session cleanly via `completeSessionInPlace`.
- Bump `openapi.yaml` to `3.0.0`, add `Game` tag, and document all 13 Phase 3 endpoints and schemas accurately.

## 4. Frontend Design (`frontend/src/modules/game/`)
- Update `api.ts` & `vi.ts` with `survival`, `free_sheet`, `remainingLives`, `eliminated`, `supportsScoring`, `supportsSurvival`, `supportsFreeSheet`, `putSessionDraft`, and pagination copy.
- `PlaySetupView.vue`:
  - Use `capabilities.supportsScoring` instead of `id !== 'practice'`.
  - Add 4th mode option `survival` (`Sinh tồn`) + selector for `maxLives` (`1..5`) when `supportsSurvival`.
  - Add `navigationMode` toggle (`Tuần tự từng câu` vs `Tự do cả bài (Free-Sheet)`) when `supportsFreeSheet && maxLives === 0`, plus `allowAnswerChange` when `free_sheet` & deferred reveal.
  - Add quick preset button `"Áp dụng cấu hình mặc định của đề"` when `quiz.defaultRules` has keys.
- `GameSessionView.vue`:
  - Show Survival hearts HUD (`♥ x remainingLives`) when `rules.maxLives > 0`.
  - Render **Free-Sheet Navigator Grid** (`1..N` buttons showing active/drafted/flagged/checked state), Prev/Next buttons, debounced auto-save draft (`PUT /sessions/{id}/drafts`), per-question check button when `capabilities.supportsImmediateReview && free_sheet`, and Finish Exam confirmation modal showing answered/unanswered counts.
- `GameResultView.vue`: Show eliminated badge when `summary.eliminated` is true.
- `GameHistoryView.vue`: Add Next/Prev page controls (`limit = 20`) honoring `total`.

## 5. What's Left to the Builder
- Exact CSS layout for GBA heart badges and Free-Sheet grid buttons inside existing pixel card tokens.
- Exact debounce interval (`250ms`–`400ms`) for draft saves before explicit submit/navigation flush.
