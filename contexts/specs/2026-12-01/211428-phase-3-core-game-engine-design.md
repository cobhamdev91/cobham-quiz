# Phase 3 – Core Game Engine Design

## 1. Intent & Why

Phase 3 delivers the runnable, server-authoritative Solo Quiz gameplay loop for Cobham Quiz (`Create -> Play -> Review -> Improve`) on top of the completed Phase 1 (Auth/Policy/Network/Catalog) and Phase 2 (Quiz Builder + 6-type Question Engine + GBA Pixel UI) foundation.

Because Phase 4 (Realtime Multiplayer Rooms via WebSocket) and Phase 5 (Team Battles, Survival, Betting, Leaderboards) build directly on top of this engine, Phase 3 prioritizes two architectural properties from day one:
1. **Extensibility & Modularity (`scale tuỳ biến`):** Decoupled plugin registries for Game Modes (`ModeHandler`) and Scoring Rules (`ScoringStrategy`), strict JSON rule schemas, and immutable question snapshots so new solo or multiplayer modes plug in without modifying the core orchestrator.
2. **Low-Latency Runtime Performance (`tối ưu hiệu năng`):** Single-transaction question snapshot projection at session start, Redis hot-state caching (`O(1)` active session reads with transparent PostgreSQL fallback), idempotent transactional answer submission, and minimal-rerender timer ticking on Vue 3.

---

## 2. Goals, Non-Goals & Anti-Goals

### Goals
- Implement decoupled `internal/modules/game` adhering cleanly to Modular Monolith boundaries (zero direct imports of `quiz` internals; cross-module contracts only via `internal/shared/contracts`).
- Support all 6 MVP question types seamlessly (`single_choice`, `multiple_choice`, `true_false`, `short_answer`, `fill_blank`, `matching`) by delegating projection and grading to `contracts.QuestionEngine`.
- Ship 3 distinct, customizable Solo Game Modes via a Strategy/Registry plugin system:
  - **`classic`**: Sequential play, per-question server timer, score + streak + optional speed bonus + optional negative penalty, configurable pause or immediate feedback, optional skip.
  - **`practice`**: Untimed study & review mode (`QuestionDuration = 0`), optional topic filtering, optional adaptive progress filtering (`all`, `wrong`, `flagged`, `wrong_or_flagged`) backed by `user_question_progress`, immediate answer evaluation + correct answer reveal + explanation + question bookmarking (`is_flagged`), replay wrong/flagged review session from setup or results.
  - **`time_attack`**: Global session countdown budget (`globalTimeLimitSec`, default `180s`, configurable `30s–1800s`), no per-question hard expiry cutoff, speed-weighted per-question scoring using soft reference windows + streak combo scoring, automatic completion when global budget expires.
- Provide durable session lifecycle management (`in_progress` -> `paused` -> `in_progress` -> `completed`), optimistic locking (`version`), idempotent submission keys, and cryptographically bound anonymous/guest solo play gated by live `AccessPolicy.AllowAnonymousSolo`.
- Compute deterministic final `game_results` (`summary` + `topic_breakdown`) and personal session match history (`GET /api/v1/sessions/history`).
- Build responsive, accessible Vue 3 gameplay views styled in the established **GBA Crisp RPG** design system (`PlaySetupView`, `GameSessionView`, `GameResultView`, `GameHistoryView`), fully localized via `frontend/src/shared/i18n/vi.ts`.

### Non-Goals (Deferred Cleanly to Phases 4–5)
- WebSocket hub, room codes, lobby join, multi-player live leaderboard broadcast (Phase 4).
- Survival, Knockout, Speed Race multiplayer, Team Battle, Betting, Confidence, Achievements, Global Leaderboards (Phase 5) — though `ModeRegistry` and `ScoringPipeline` interfaces explicitly prepare hooks for them.

### Anti-Goals
- Never scatter `if mode == ...` / `switch mode` across HTTP handlers, services, or Vue components.
- Never leak `answerSchema`, canonical answer keys, or unanswered question explanations to clients before a question has been settled in `player_answers` (when `immediateFeedback == true`) or before the session enters `completed`.
- Never trust client-supplied timestamps, latencies, or scores.
- Never hold authoritative game state solely in Go process heap RAM (unsafe across restarts or horizontal replicas).
- Never allow duplicate HTTP retries or double-clicks to award duplicate points or corrupt streak counters.

---

## 3. Global Constraints & Repository Conventions

- **Backend Runtime:** Go 1.27, `chi/v5`, `pgx/v5`, `go-redis/v9`, `google/uuid`, `golang-migrate/v4`.
- **Database Migrations:** Additive SQL migrations in `backend/migrations/` (`000003_game_engine_sessions.up.sql` & `.down.sql`); existing tables `user_question_progress`, `game_sessions`, `session_questions`, `session_players`, `player_answers`, `score_events`, `game_results` from `000001_initial_schema.up.sql` are reused and extended cleanly.
- **Documentation & Standards (`AGENTS.md`):**
  - Exported Go symbols carry GoDoc (`// Symbol ...`). Exported TypeScript symbols carry JSDoc (`/** ... */`).
  - Zero hardcoded user-facing Vietnamese text anywhere in Vue templates or Go responses: backend returns structured `AppError` (`ERR_*` constants in `internal/shared/errors/errors.go`); Vue maps all copy & errors through `frontend/src/shared/i18n/vi.ts`.
- **UI & Accessibility:**
  - All views must use GBA tokens & primitives (`gba-panel`, `gba-dialog`, `gba-btn`, `gba-progress-track`, `PixelIcon`, `useRetroSfx`), `Handjet` display >= 18px, `Be Vietnam Pro` body, contrast >= 4.5:1, interactive targets >= 44px, `role="progressbar"` on timer/progress bars, `prefers-reduced-motion` respected.

---

## 4. Approaches Considered & Architectural Choice

### Considered Approaches
1. **Approach A — PostgreSQL-Only Synchronous CRUD per Step:**
   - Every `GET /sessions/{id}`, `POST /answers`, `POST /next` runs multi-table JOINs across `game_sessions`, `session_questions`, `session_players`, `player_answers` and re-projects JSONB payloads on every request.
   - *Trade-off:* Simple, but incurs high DB read IOPS and repeated JSON allocation on active polling/timers; scales poorly once multiplayer bursts hit.
2. **Approach B — In-Memory Go Map State with Periodic Flush:**
   - Fast single-node latency, zero Redis overhead.
   - *Trade-off:* Violates stateless horizontal scaling, loses paused/active progress on container restart, breaks multi-replica deployments.
3. **Approach C (Selected) — Modular Strategy Engine + Immutable Session Snapshot + Redis Hot-State Cache (with Postgres Source of Truth):**
   - **Creation (`POST /sessions`):** Resolves mode & validated rules once, filters candidate questions, projects `BuildPublicPayload` ONCE per question, and writes immutable snapshots into `session_questions` via batched PostgreSQL insert (`pgx.Batch`), while writing `HotSessionState` into Redis (`game:session:{id}`, TTL 2h sliding).
   - **Hot Reads (`GET /sessions/{id}`):** Served in `O(1)` directly from Redis (single GET + `clk.Now()` deadline computation), touching PostgreSQL ZERO times on warm active hits; automatically hydrates from PostgreSQL on cache miss or Redis downtime.
   - **Atomic Writes (`POST /answers`, `/next`, `/pause`, `/resume`, `/finish`):** Execute inside one short PostgreSQL transaction (`SELECT ... FOR UPDATE` on `game_sessions` row, `version = version + 1`, unique constraints enforcing idempotency on `player_answers`, `INSERT` itemized `score_events`, `UPDATE session_players`, `UPSERT user_question_progress`), followed by write-through update of the Redis `HotSessionState`.
   - **Why Chosen:** Combines single-digit-millisecond reads, strict crash/restart durability, horizontal stateless scalability across multiple Go replicas, clean idempotency, and direct compatibility with Phase 4 WebSocket pub/sub state sync.

---

## 5. Backend Architecture (`backend/internal/modules/game/`)

### 5.1 Database Migration `000003_game_engine_sessions`

Extends the schema created in `000001_initial_schema.up.sql`:
- **`game_sessions` additions:**
  - `quiz_title TEXT NOT NULL DEFAULT ''`
  - `version BIGINT NOT NULL DEFAULT 1`
  - `current_question_index INT NOT NULL DEFAULT 0`
  - `total_questions INT NOT NULL DEFAULT 0`
  - `shuffle_seed BIGINT NOT NULL DEFAULT 0`
  - `question_started_at TIMESTAMPTZ`
  - `question_deadline_at TIMESTAMPTZ`
  - `session_deadline_at TIMESTAMPTZ`
  - `paused_remaining_ms INT NOT NULL DEFAULT 0`
- **`session_players` additions:**
  - `player_token_hash TEXT NOT NULL DEFAULT ''` (SHA-256 hex digest of secret token issued for anonymous/guest solo sessions; empty when bound to registered `user_id`)
  - `correct_count INT NOT NULL DEFAULT 0`
  - `answered_count INT NOT NULL DEFAULT 0`
  - `best_streak INT NOT NULL DEFAULT 0`
  - `total_latency_ms BIGINT NOT NULL DEFAULT 0`
- **`player_answers` additions:**
  - `score_breakdown JSONB NOT NULL DEFAULT '[]'::jsonb`
  - `timed_out BOOLEAN NOT NULL DEFAULT FALSE`
  - `skipped BOOLEAN NOT NULL DEFAULT FALSE`
- **Indexes:**
  - `idx_game_sessions_host_created ON game_sessions (host_user_id, created_at DESC) WHERE host_user_id IS NOT NULL`
  - `idx_session_questions_session_order ON session_questions (session_id, order_index)`
  - `idx_player_answers_session_player_time ON player_answers (session_id, session_player_id, answered_at)`
  - `idx_user_question_progress_user_filter ON user_question_progress (user_id, status, is_flagged)`

### 5.2 Core Domain Contracts & Plugin Registries

#### A. Rules & Configuration (`types.go`)
```go
type SessionRules struct {
    QuestionLimit        int      `json:"questionLimit"`        // 0 = all matching questions; 1..200
    TopicIDs             []string `json:"topicIds,omitempty"`   // Optional subset filter
    ReviewFilter         string   `json:"reviewFilter"`         // "all" | "wrong" | "flagged" | "wrong_or_flagged" (practice)
    ShuffleQuestions     bool     `json:"shuffleQuestions"`
    ShuffleOptions       bool     `json:"shuffleOptions"`
    QuestionTimeLimitSec int      `json:"questionTimeLimitSec"` // 0 = use question setting / unlimited per mode; >0 overrides/caps
    GlobalTimeLimitSec   int      `json:"globalTimeLimitSec"`   // Used by time_attack (30..1800, default 180)
    SpeedBonusEnabled    bool     `json:"speedBonusEnabled"`
    SpeedBonusMax        int      `json:"speedBonusMax"`        // Default 50
    StreakBonusEnabled   bool     `json:"streakBonusEnabled"`
    StreakStepBonus      int      `json:"streakStepBonus"`      // Default 10 per streak step
    StreakMaxCap         int      `json:"streakMaxCap"`         // Default 5
    DifficultyMultiplier bool     `json:"difficultyMultiplier"` // easy 1.0, medium 1.25, hard 1.5
    NegativePenalty      int      `json:"negativePenalty"`      // 0 = disabled; >0 subtracts bounded points on wrong
    MinScore             int      `json:"minScore"`             // Floor (default 0)
    ImmediateFeedback    bool     `json:"immediateFeedback"`    // Show evaluation, answerSchema & explanation right after answer
    AllowPause           bool     `json:"allowPause"`
    AllowSkip            bool     `json:"allowSkip"`
}
```
*Settled Design Call:* `player_answers` remains append-only/idempotent (`UNIQUE(session_id, session_player_id, session_question_id)`). Practice remediation uses `immediateFeedback = true` + solution reveal on submit plus targeted Replay Wrong/Flagged sessions (`reviewFilter: "wrong" | "wrong_or_flagged"`) launched directly from Setup or Result views.

#### B. GameMode Strategy & Registry (`mode.go`)
- `ModeDescriptor`: `ID`, `Group` (`"solo"`), `NameKey`, `DescriptionKey`, `DefaultRules`, `Capabilities` (`UsesPerQuestionTimer`, `UsesGlobalTimer`, `SupportsTopicFilter`, `SupportsReviewFilter`, `SupportsPause`, `SupportsSkip`, `SupportsImmediateFeedback`).
- `ModeHandler` interface:
  - `Descriptor() ModeDescriptor`
  - `NormalizeRules(raw json.RawMessage, isRegisteredUser bool) (SessionRules, error)` — merges client overrides atop mode defaults, clamps numeric bounds (`globalTimeLimitSec`: `30..1800`, `questionTimeLimitSec`: `0..600`, `questionLimit`: `0..200`, `speedBonusMax`: `0..500`, `streakStepBonus`: `0..200`, `streakMaxCap`: `1..20`, `negativePenalty`: `0..500`), rejects `reviewFilter != "all"` on non-practice modes (`ERR_VALIDATION`) and rejects `reviewFilter != "all"` when `!isRegisteredUser` (`ERR_FORBIDDEN` for guest JWT, `ERR_UNAUTHORIZED` for unauthenticated).
  - `QuestionDuration(rules SessionRules, qSettings contracts.QuestionSettings) time.Duration` — returns hard per-question deadline duration: `max(rules.QuestionTimeLimitSec, 5)` or `max(qSettings.TimeLimit, 20)` seconds for `classic`; `0` (unlimited) for `practice` and `time_attack`.
  - `SpeedWindow(rules SessionRules, qSettings contracts.QuestionSettings) time.Duration` — returns soft/hard denominator used by `SpeedBonusStrategy`: equals `QuestionDuration` for `classic`; equals `rules.QuestionTimeLimitSec > 0 ? rules.QuestionTimeLimitSec : max(qSettings.TimeLimit, 20)` seconds for `time_attack` (enabling real speed-weighted scoring per question without per-question hard expiry); `0` for `practice`.
  - `SessionDuration(rules SessionRules) time.Duration` — returns `time.Duration(rules.GlobalTimeLimitSec) * time.Second` for `time_attack`, `0` otherwise.
  - `RequiresTotalDenominator() bool` — returns `true` for `classic` (accuracy measured across all `totalQuestions`), `false` for `practice` and `time_attack` (accuracy measured across attempted/resolved questions).
- `ModeRegistry`: thread-safe map with `Register(ModeHandler)`, `Get(id string) (ModeHandler, bool)`, `List() []ModeDescriptor`. Default registry registers:
  - **`classic`:** `QuestionTimeLimitSec: 0` (uses question setting fallback 20s), `SpeedBonusEnabled: true`, `SpeedBonusMax: 50`, `StreakBonusEnabled: true`, `StreakStepBonus: 10`, `StreakMaxCap: 5`, `DifficultyMultiplier: true`, `ImmediateFeedback: true`, `AllowPause: true`, `AllowSkip: true`.
  - **`practice`:** `ImmediateFeedback: true`, `AllowPause: true`, `AllowSkip: true`, timers/bonuses/penalties off (`ReviewFilter: "all"`).
  - **`time_attack`:** `GlobalTimeLimitSec: 180`, `ShuffleQuestions: true`, `ShuffleOptions: true`, `SpeedBonusEnabled: true`, `SpeedBonusMax: 50`, `StreakBonusEnabled: true`, `StreakStepBonus: 10`, `StreakMaxCap: 5`, `DifficultyMultiplier: true`, `ImmediateFeedback: false`, `AllowPause: false`, `AllowSkip: true`.

#### C. Composable Scoring Engine (`scoring.go`)
- `ScoringComponent` constants (SSOT for `score_events.component`, `score_breakdown`, and frontend translation):
  - `"base"`, `"difficulty"`, `"speed"`, `"streak"`, `"penalty"`.
- `ScoringStrategy` interface:
  - `Name() string`
  - `Compute(in ScoreInput) ScoreDelta` (using `SpeedWindowMs`, `LatencyMs`, `Evaluation`, `Settings`, `Rules`, `CurrentScore`, `NewStreak`, `IsSkip`, `IsTimeout`).
- Default ordered `ScoringPipeline` (returns zero deltas unconditionally if `IsSkip || IsTimeout`):
  1. `BasePointsStrategy`: base = `Settings.BasePoints` (fallback `100` if `<= 0`). Awards `int(math.Round(float64(base) * in.Evaluation.CorrectnessRatio))`.
  2. `DifficultyMultiplierStrategy`: when `Rules.DifficultyMultiplier && baseDelta > 0`, applies factor (`easy: 1.0`, `medium: 1.25`, `hard: 1.5`) -> delta `int(math.Round(float64(baseDelta) * (factor - 1.0)))`.
  3. `SpeedBonusStrategy`: when `Rules.SpeedBonusEnabled && Rules.SpeedBonusMax > 0 && in.Evaluation.CorrectnessRatio > 0 && in.SpeedWindowMs > 0`:
     `remainingFraction = clamp((SpeedWindowMs - LatencyMs) / SpeedWindowMs, 0, 1)`, delta `int(math.Round(float64(Rules.SpeedBonusMax) * remainingFraction * in.Evaluation.CorrectnessRatio))`.
  4. `StreakBonusStrategy`: new streak = `in.CurrentStreak + 1` if `in.Evaluation.IsCorrect`; stays `in.CurrentStreak` if partial (`0 < CorrectnessRatio < 1`); resets to `0` if `CorrectnessRatio == 0 || IsSkip || IsTimeout`. When `Rules.StreakBonusEnabled && in.Evaluation.IsCorrect && newStreak >= 2`, awards `min(newStreak-1, Rules.StreakMaxCap) * Rules.StreakStepBonus`.
  5. `NegativePenaltyStrategy`: when `Rules.NegativePenalty > 0 && in.Evaluation.CorrectnessRatio == 0 && !in.IsSkip && !in.IsTimeout`, subtracts up to `Rules.NegativePenalty` clamped so `in.CurrentScore + runningTotal - penalty >= Rules.MinScore`.

### 5.3 Server-Authoritative Lifecycle, Deadlines, Skips & Identity Binding

- **Identity & Access Rules (Aligned Across Backend & Frontend):**
  - `isRegisteredAccount(viewer)`: `viewer != nil && !viewer.IsGuest && viewer.Role != contracts.RoleGuest`.
  - **Quiz Playability Gate (`CreateSession`):** Any caller allowed to play may start a session on `status == "published" && (visibility == "public" || visibility == "unlisted")`, OR the quiz owner / `admin` may start a session on their own `private` or `draft` quiz (never `archived`, and must contain at least 1 question).
  - **Caller Policy Gate:**
    - If `isRegisteredAccount(viewer)`: requires `viewer.Role == "admin" || viewer.Capabilities[contracts.CapPlayPublicSolo]`; otherwise `403 ERR_FORBIDDEN`.
    - If `!isRegisteredAccount(viewer)` (either `viewer == nil` anonymous OR `viewer.IsGuest == true` holding an ephemeral Guest JWT whose `UserID` does NOT exist in `users`):
      - Checks live `PolicyProvider.Capabilities(ctx).AllowAnonymousSolo`; if `false`, returns `403 ERR_ANONYMOUS_SOLO_DISABLED`.
      - Persists `game_sessions.host_user_id = NULL`, `session_players.user_id = NULL`, sets `session_players.guest_id = &viewer.UserID` when `viewer != nil && viewer.IsGuest`, defaults `displayName` to `viewer.GuestName` if blank, generates a 32-byte random `playerToken`, hashes SHA-256 hex into `session_players.player_token_hash`, sets cookie `cobham_solo_token` (`HttpOnly`, `SameSite=Lax`, `Path=/api/v1/sessions`), and returns `playerToken` in `POST /sessions` response.
- **Server-Authoritative Clock & Expiry Semantics:**
  - `submissionGrace = 1000 * time.Millisecond` applies ONLY on deadline boundary checks (`now <= deadline + submissionGrace`); recorded `latencyMs` clamps into `[0, effectiveWindowMs]`.
  - **On `GET /sessions/{id}`:** If active session has expired on the server clock:
    - `classic` (`now > questionDeadlineAt + grace`): lazily commits a timeout row (`timed_out = true, skipped = false, idempotency_key = "timeout:" + questionID, streak = 0, points_awarded = 0`), advances `current_question_index` (or completes + computes `game_results` if last question), updates Postgres + Redis, and returns the updated `PublicSessionSnapshot`!
    - `time_attack` (`now > sessionDeadlineAt + grace`): transitions `status -> "completed"`, `ended_at = sessionDeadlineAt`, computes `game_results`, updates Postgres + Redis, and returns completed snapshot!
  - **On Late `POST /sessions/{id}/answers`:**
    - First checks `session_question_id` & idempotency key: if exact `idempotency_key` already recorded, replays `200 OK` cached `SubmitAnswerOutcome`.
    - If session is already `completed`, returns `409 ERR_SESSION_COMPLETED`.
    - If session is `paused`, returns `409 ERR_SESSION_PAUSED`.
    - If `time_attack` expired (`now > sessionDeadlineAt + grace`): lazily completes session cleanly (`ended_at = sessionDeadlineAt`, writes `game_results`), writes through to Redis, and returns `409 ERR_SESSION_COMPLETED`.
    - If `classic` current question expired (`now > questionDeadlineAt + grace`) OR `sessionQuestionId != currentQuestion.ID`:
      - When current question expired, lazily commits the `timeout:<questionID>` settle row & advances/completes, then returns `409 ERR_QUESTION_EXPIRED` with `Params: {"sessionQuestionId": ..., "sessionStatus": ...}` so frontend refreshes immediately onto the next question or results!
- **Explicit Skip & Next (`POST /sessions/{id}/next`):**
  - If current question is ALREADY answered (`awaitingNext` after `ImmediateFeedback`), `POST /next` advances `current_question_index` cleanly (or transitions `status -> "completed"` + saves `game_results` if on last question!), resets per-question timer on the new question, and returns updated snapshot.
  - If current question is NOT yet answered and `{skip: true}`:
    - Requires `rules.AllowSkip == true` (else `403 ERR_FORBIDDEN` or `400 ERR_VALIDATION`).
    - Permanently skips the question (no re-queuing): writes `player_answers` row with `skipped = true, timed_out = false, submission = '{}', is_correct = false, correctness_ratio = 0, points_awarded = 0, idempotency_key = "skip:" + questionID`, resets `streak = 0`, does NOT apply `NegativePenalty`, does NOT mark `user_question_progress` as `'wrong'`, and advances to next question (or completes session if final question!).
- **Final Question with `ImmediateFeedback == true`:**
  - `POST /answers` on the final question grades & records the answer and keeps `status = "in_progress"` with `awaitingNext = true, hasMoreQuestions = false` so the learner reads the solution/explanation banner and clicks `"Xem kết quả"` (`POST /next` or `POST /finish`), which transitions `status -> "completed"` and persists `game_results`.
  - When `ImmediateFeedback == false`, `POST /answers` on the final question immediately transitions `status -> "completed"` and persists `game_results` in the same transaction.
- **Anti-Leak Answer & Explanation Reveal Boundary:**
  - Active unanswered `currentQuestion` NEVER includes `answerSchema` or `explanation`.
  - When `ImmediateFeedback == true`, `SubmitAnswerResponse` returns `evaluation`, `scoreBreakdown`, `pointsAwarded`, `answerSchema`, and `explanation` for that just-submitted question; `GET /sessions/{id}` also returns `currentQuestionFeedback` (including `answerSchema` and `explanation`) ONLY if `currentQuestion` already has a persisted answer row AND `ImmediateFeedback == true`.
  - Full `questionReviews` (including `answerSchema`, `explanation`, user `submission`, `scoreBreakdown`) is returned by `GET /sessions/{id}/result` strictly when `status == "completed"`.

### 5.4 Result Calculation & Topic Breakdown (`result.go`)

Computed deterministically when transitioning to `completed` and persisted idempotently via `INSERT INTO game_results ... ON CONFLICT (session_id) DO NOTHING`:
- **`summary`:**
  - `totalQuestions`, `answeredCount` (`!skipped && !timedOut`), `correctCount` (`!skipped && !timedOut && isCorrect`), `partialCount` (`!skipped && !timedOut && !isCorrect && correctnessRatio > 0`), `incorrectCount` (`!skipped && !timedOut && correctnessRatio == 0`), `skippedCount` (`skipped == true`), `timedOutCount` (`timedOut == true`), `unansweredCount` (`totalQuestions - answeredCount - skippedCount - timedOutCount`), `score`, `maxPossibleScore`, `accuracyPercent`, `bestStreak`, `totalLatencyMs`, `avgLatencyMs`, `durationSec`, `rank`.
- **Exact Formulas:**
  - **`accuracyPercent`**:
    - `sumCorrectnessRatio` = sum of `correctnessRatio` over all non-skipped, non-timed-out answers (`!skipped && !timedOut`).
    - `denominator`:
      - If `mode == "classic"`: `totalQuestions`
      - If `mode == "practice"` or `"time_attack"`: `answeredCount + skippedCount + timedOutCount` (returns `0.0` if `denominator == 0`).
    - `accuracyPercent = clamp(math.Round((sumCorrectnessRatio / float64(denominator)) * 1000) / 10, 0, 100)` (e.g. `87.5`).
  - **`rank`** (if `answeredCount == 0`, `"D"`):
    - `"S"` (`>= 90.0`), `"A"` (`>= 75.0`), `"B"` (`>= 60.0`), `"C"` (`>= 40.0`), `"D"` (`< 40.0`).
  - **`maxPossibleScore`**:
    - Computed over `scopeCount`: `totalQuestions` for `classic`; `max(answeredCount + skippedCount + timedOutCount, 0)` (in question order) for `time_attack` / `practice` (0 when scoring components are disabled in `practice`). For each question `i`:
      `effBase = settings.BasePoints > 0 ? settings.BasePoints : 100`,
      `diffFactor = difficultyMultiplier ? factor(difficulty) : 1.0`,
      `qMax = round(round(effBase * diffFactor)) + (speedEnabled ? speedBonusMax : 0) + (streakEnabled && i >= 1 ? min(i, streakMaxCap) * streakStepBonus : 0)`.
- **`topic_breakdown`:** Ordered by first topic appearance; each item carries `topicId`, `topicTitle` (raw topic title or empty string mapped cleanly to localized `"Chung"` on frontend), `totalQuestions`, `answeredCount`, `correctCount`, `accuracyPercent`, `avgLatencyMs`, `pointsEarned`.

### 5.5 HTTP API Endpoints (`/api/v1`)

| Method | Path | Auth | Purpose |
|---|---|---|---|
| `GET` | `/api/v1/game-modes` | `OptionalAuth` | List registered game modes, capabilities, and normalized default rules. |
| `POST` | `/api/v1/sessions` | `OptionalAuth` | Start a new solo game session for `quizId`. Validates quiz playability + `can_play_public_solo` (registered users) or `allow_anonymous_solo` (anonymous & Guest JWT callers; returns `403 ERR_ANONYMOUS_SOLO_DISABLED`). Returns `session` snapshot (+ sets `HttpOnly` `cobham_solo_token` cookie and `playerToken` for anonymous/guest callers). |
| `GET` | `/api/v1/sessions/history` | `RequireAuth` | Paginated list of registered user's solo sessions (`limit`, `offset`, `status`, `mode`); returns `403 ERR_FORBIDDEN` for Guest JWT callers. |
| `GET` | `/api/v1/sessions/{id}` | `OptionalAuth` + Owner/Token | Fetch current `PublicSessionSnapshot` (reconciles server deadlines lazily). Served in `O(1)` from Redis hot cache when warm and non-expired. |
| `POST` | `/api/v1/sessions/{id}/answers` | `OptionalAuth` + Owner/Token | Submit `{sessionQuestionId, idempotencyKey, submission}` -> evaluates via `QuestionEngine`, scores via `ScoringPipeline`, updates streak/progress, advances index/completes if needed. Returns `409 ERR_QUESTION_EXPIRED` or `409 ERR_SESSION_COMPLETED` on late boundary expiry. |
| `POST` | `/api/v1/sessions/{id}/next` | `OptionalAuth` + Owner/Token | Advance after immediate feedback, or explicitly skip current question (`{skip: true}`). |
| `POST` | `/api/v1/sessions/{id}/pause` | `OptionalAuth` + Owner/Token | Pause active session when `rules.AllowPause == true`. |
| `POST` | `/api/v1/sessions/{id}/resume` | `OptionalAuth` + Owner/Token | Resume paused session and reconstruct deadlines. |
| `POST` | `/api/v1/sessions/{id}/finish` | `OptionalAuth` + Owner/Token | Explicitly finish/conclude active or paused session early and finalize `game_results`. |
| `GET` | `/api/v1/sessions/{id}/result` | `OptionalAuth` + Owner/Token | Return finalized `summary`, `topicBreakdown`, and full ordered `questionReviews` (including `answerSchema` + `explanation`, strictly valid once `status == 'completed'`). |
| `POST` | `/api/v1/progress/questions/{questionId}/flag` | `RequireAuth` | Toggle `{flagged: boolean}` on `user_question_progress` for registered user; returns `403 ERR_FORBIDDEN` for Guest JWT callers. |
| `GET` | `/api/v1/quizzes/{id}/progress-summary` | `RequireAuth` | Lightweight counts `{wrongCount, flaggedCount, masteredCount}` per quiz for Practice Setup; returns `403 ERR_FORBIDDEN` for Guest JWT callers. |

### 5.6 New Error Codes (`internal/shared/errors/errors.go`)
- `ErrGameModeNotFound = "ERR_GAME_MODE_NOT_FOUND"` (`400`)
- `ErrSessionCompleted = "ERR_SESSION_COMPLETED"` (`409`)
- `ErrSessionPaused = "ERR_SESSION_PAUSED"` (`409`)
- `ErrSessionNotPaused = "ERR_SESSION_NOT_PAUSED"` (`409`)
- `ErrQuestionExpired = "ERR_QUESTION_EXPIRED"` (`409`)
- `ErrNoMatchingQuestions = "ERR_NO_MATCHING_QUESTIONS"` (`400`)

---

## 6. Frontend Architecture (`frontend/src/modules/game/`)

### 6.1 Routing & Lazy Loading (`frontend/src/app/router/index.ts`)
- `/play/:quizId` (`PlaySetupView.vue`, checks live solo policy & quiz access cleanly)
- `/sessions/:id` (`GameSessionView.vue`)
- `/sessions/:id/result` (`GameResultView.vue`)
- `/history` (`GameHistoryView.vue`, `requiresAuth: true` AND non-guest guard)
- `HomeView.vue`: adds primary GBA CTA `Chơi Solo` (`/play/${quiz.id}`) on playable quiz cards (`published` + `public`/`unlisted`, or own quizzes) gated by unified `canPlaySolo`: registered accounts check `authStore.isAdmin || authStore.hasCapability('can_play_public_solo')`; anonymous/Guest callers check `systemStore.capabilities.allowAnonymousSolo`. Also adds header nav link `Lịch sử chơi` (`/history`) when `authStore.isAuthenticated && !authStore.isGuest`.

### 6.2 State Management (`frontend/src/shared/stores/gameStore.ts`)
- Clean reactive Pinia store managing:
  - `modes: GameModeDescriptor[]` (cached once per session)
  - `activeSession: GameSessionSnapshot | null`
  - `lastOutcome: SubmitAnswerOutcome | null`
  - `result: GameResultDetail | null`
  - `history: GameHistoryResult | null`
  - `progressSummary: QuizProgressSummary | null`
  - Anonymous/guest solo token persistence in `sessionStorage` (`cobham_solo_tokens[sessionId]`) automatically attached as `X-Session-Player-Token` header on `/sessions/{id}*` calls (alongside backend `HttpOnly` cookie).
  - Error formatting through existing `formatErrorMessage`.

### 6.3 Views & Components (GBA Crisp RPG Visual Language)
- **`PlaySetupView.vue`:** Loads `quizStore.fetchQuizPublic(quizId)`, `gameStore.fetchModes()`, and (if registered non-guest user) `gameStore.fetchQuizProgress(quizId)`. Renders:
  - Cartridge quiz header, 3 selectable Mode Cartridges (`Classic`, `Practice`, `Time Attack`), Mode-specific Customization Drawer (`Practice` topic chips + review filter counts; `Classic` rule toggles; `Time Attack` global budget selector `60s/120s/180s/300s` + speed/streak toggles), optional display name input for anonymous/guest players, disabled banner + Login CTA when `!canPlaySolo`, and GBA `Bắt đầu chơi` CTA.
- **`GameSessionView.vue` + `GameTimerBar.vue` + `ScoreDeltaBanner.vue` + `AnswerRevealBox.vue`:**
  - `GameTimerBar.vue`: isolates lightweight server-corrected clock ticking and emits `expired` once when timer reaches `0`, triggering `gameStore.fetchSession(id)` or settling cleanly.
  - Top RPG HUD strip: Mode badge, Progress (`Câu 3 / 10`), Score (`00450`), Streak Combo Pill (`COMBO x3`), `role="progressbar"` HP/Timer gauge, Pause/Resume button, Finish/Exit dialog.
  - Main stage: `<QuestionRenderer v-model="submission" :question="currentQuestion" :disabled="lockedByFeedback || isPaused" :result="feedbackEvaluation" :explanation="feedbackExplanation" />` plus `<AnswerRevealBox>` formatting canonical correct answer across all 6 question types whenever `answerSchema` is revealed in immediate feedback (or post-game review).
  - Practice Flag toggle (`Đánh dấu câu hỏi` shown for registered accounts `isAuthenticated && !isGuest`), Bottom RPG Action Dock (`Nộp đáp án`, `Bỏ qua`, `Câu tiếp theo ->` / `Xem kết quả ->`), and `ScoreDeltaBanner.vue` + `useRetroSfx`.
  - Handles `409 ERR_QUESTION_EXPIRED` & `409 ERR_SESSION_COMPLETED` smoothly by showing localized timeout notice / redirecting cleanly after session refresh.
- **`GameResultView.vue`:** Rank Crest (`S/A/B/C/D`), Summary Stats, Replay / Practice Wrong Questions CTA (registered accounts when missed > 0), Topic Breakdown bars, and full Ordered Question Review list with `<AnswerRevealBox>` + Flag toggle for all 6 types.
- **`GameHistoryView.vue`:** Filterable list of registered user's solo sessions with `Tiếp tục` or `Xem kết quả`.

---

## 7. Security, Performance & Verification Targets

### Security & Anti-Cheat
- Zero `answerSchema` inside `PublicQuestionSnapshot` or active unanswered `HotSessionState` public DTOs.
- Strict double-gate ownership checks on every `/sessions/{id}*` endpoint: registered accounts checked strictly by `session_players.user_id == principal.UserID`; anonymous/guest sessions checked strictly by constant-time SHA-256 comparison of `X-Session-Player-Token` or `cobham_solo_token` cookie against `session_players.player_token_hash`.
- Server-authoritative time clamping and strict Postgres `SELECT ... FOR UPDATE` row locking + idempotency key constraint prevent race exploits.

### Performance Budgets & Benchmarks
- Go `ScoringPipeline` grading benchmark `< 5 µs/op` and zero DB round-trips during evaluation calculation.
- Warm `GET /api/v1/sessions/{id}` via Redis hot-state cache executes **0 PostgreSQL queries** (single Redis GET) while non-expired.
- `CreateSession` inserts all `N` question snapshots using single `pgx.Batch` rather than `N` sequential round-trips.
- Frontend routes code-split via dynamic `import(...)`; active timer updates isolated inside `GameTimerBar.vue`.

### Verification Scope
- **Backend Unit Tests:** `GameModeRegistry` normalization & rule bounds, `ScoringPipeline` (all 5 components + speed window for `time_attack` + skip/timeout zeroing + partial credit + floor clamping), `Service` lifecycle with mock repository/clock/Redis (`classic`, `practice` topic & review filters, `time_attack` global timeout, pause/resume, idempotent duplicate answer replay, `409 ERR_QUESTION_EXPIRED`, `answerSchema` anti-leak checks, guest JWT & anonymous token ownership + rejection on `/history` & `/progress/*`).
- **Backend Integration Tests (Postgres + Redis):** End-to-end `cmd/server` tests covering real SQL migration `000003`, `CreateSession` -> `SubmitAnswer` across all 6 question types -> `Pause` -> `Resume` -> `Finish` -> `GetResult` -> `History` -> `Practice Flag` -> cold-cache Postgres fallback when Redis flushed.
- **Backend Benchmarks:** `go test -bench=. ./internal/modules/game/...` verifying low allocation & speed.
- **Frontend Unit Tests (`Vitest`):** `gameStore`, `GameTimerBar`, `AnswerRevealBox`, `PlaySetupView`, `GameSessionView`, `GameResultView`, `HomeView` solo gating rendering/interactions/i18n/error paths.
- **Full Stack & Live Browser (`Playwright`):** End-to-end verification across desktop & mobile, zero console errors, WCAG contrast & 44px touch targets.
