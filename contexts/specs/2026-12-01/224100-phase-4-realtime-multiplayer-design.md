# Phase 4 – Realtime Multiplayer Rooms & WebSocket Engine Design Specification

## 1. Intent & Why
Deliver **Phase 4 (Realtime Multiplayer Rooms, LAN/Public Play, Team Co-op & Team Battle)** cleanly on top of the verified Phase 1–3 foundation:
1. Turn any published/owned quiz into a synchronized multiplayer arena supporting 4 core room presets (`speed_race`, `one_vs_one`, `live_quiz`, `team_coop`) alongside Survival/Knockout rules (`maxLives`, `stopOnLastSurvivor`), `earlyCloseOnAllSubmitted`, and Team policies (`consensus_coop` | `aggregate_battle`).
2. Run seamlessly behind single-origin Nginx LAN and Caddy Public reverse proxies with zero external CDN/registry runtime dependencies, clock-skew compensation (`serverTime` / `clockOffsetMs`), WebSocket reconnect recovery (`lastSequence`), and Redis Pub/Sub horizontal scalability.
3. Preserve strict server authority, Host-as-Player secret isolation, clean decoupling between `game` and `room`, and unified GBA Crisp RPG UI across Directory, Lobby, QR LAN sharing, Team Roster, Live Match, Presenter Console, and Final Podium.

## 2. Goals, Non-Goals & Anti-Goals

### Goals
- Authoritative Go Room & Match Engine (`backend/internal/modules/room/`) built cleanly atop exported helpers from `game` (`BuildQuizQuestionSnapshots`, `ModeRegistry`, `ScoringPipeline`, `ComputeTopicBreakdown`) and `contracts.QuestionEngine` without circular module imports.
- RFC 6455 WebSocket gateway (`/ws`) built with `github.com/gorilla/websocket v1.5.3` (mutex-guarded per-connection writer, 15s ping/pong heartbeat) + Redis Pub/Sub (`room:{roomId}:pubsub`) + Redis hot match state (`room:{roomId}:state`).
- Full REST + WebSocket parity under `/api/v1/rooms*` + `/ws`, plus `GET /api/v1/rooms` active open room directory, `POST /rooms/{id}/reveal`, `POST /rooms/{id}/reset`, and `PATCH /rooms/{id}` for between-round room reconfiguration.
- Zero-dependency pure TypeScript ISO/IEC 18004 Byte-mode QR SVG encoder (`frontend/src/shared/qr/qrEncoder.ts`) + Vue 3 GBA Multiplayer views (`/rooms` RoomDirectoryView, `/rooms/:code` RoomLobbyPlayView + modular panels).
- Updated `backend/api/openapi.yaml` SSOT contracts and rebuilt Docker Compose stack running Phase 1–4 end-to-end on `:80`.

### Non-Goals (Deferred to Phase 5)
- Remaining 9 post-MVP question types (`ordering`, `drag_drop`, `image_choice`, `audio`, `video`, `crossword`, `word_search`, `hotspot`, `ranking`).
- Multiplayer `free_sheet` + whole-session timers (Phase 4 rooms are strictly `sequential_locked`; `free_sheet` stays Solo Phase 3).
- Round-based/Story/Special modes (`millionaire`, `jeopardy`, `treasure_hunt`, `escape_room`, `battle_royale`, `majority_guess`, `betting`, `confidence`, `adaptive`).
- Asynchronous challenge links, Achievements/XP, Global Cross-Quiz Leaderboards.

### Anti-Goals
- Storing authoritative room state solely in single-process Go memory without PostgreSQL/Redis durability.
- Sending `answerSchema` or un-redacted opponent choices to contestants or playing Hosts before question reveal.
- Exposing PostgreSQL/Redis/MinIO ports directly or fetching external fonts/QR assets from public CDNs at runtime.

## 3. Global Constraints & Repository Conventions
- **Go 1.27 (`chi/v5`, `pgx/v5`, `go-redis/v9`, `gorilla/websocket v1.5.3`)**, additive SQL migration `000005_phase4_multiplayer_rooms.{up,down}.sql` (never alter `000001`–`000004`).
- **Frontend:** Vue 3 `<script setup lang="ts">`, Pinia Composition API, Tailwind v4 GBA styles, 100% localized copy in `frontend/src/shared/i18n/vi.ts`, pure TypeScript offline QR SVG encoder (zero new npm registry dependencies).
- **Security:** `/ws` origin checks reuse `ALLOWED_ORIGINS` + `ALLOW_PRIVATE_LAN_ORIGINS`; `corsMiddleware` permits `X-Room-Member-Token` and `X-Session-Player-Token`; Guest join respects `access_policy.allow_guest_join`; Room create enforces `can_host_room`.
- **Solo History Isolation:** `game/repository_pg.go` `ListHistory` filters `AND gs.room_id IS NULL` so `/sessions/history` cleanly remains Solo history; multiplayer room results are retrieved via `GET /api/v1/rooms/{id}/result` (`?sessionId=...` optional for past matches).

## 4. Approaches Considered & Architectural Choice

### 4.1. Match Engine & WebSocket Fanout Topology
1. **In-Memory Only Hub:** Cannot scale horizontally or survive server restarts. Rejected.
2. **PostgreSQL + Redis Hot State (`room:{roomId}:state`) + Redis Pub/Sub (`room:{roomId}:pubsub`) + Background Deadline Ticker:**
   - **Chosen:** All mutations (`Start`, `SubmitAnswer`, `TeamDraft`, `TeamLock`, `Reveal`, `Next`, `Finish`, `Reset`) execute inside atomic PostgreSQL `FOR UPDATE` transactions (`MutateRoomMatch`) updating Redis cache and publishing sequenced `WSEnvelope` frames to Redis Pub/Sub `room:{roomId}:pubsub`. A single background ticker (`500ms`) + lazy expiration checks on REST/WS access guarantee deadlines, 3s reveal auto-advance (`speed_race`/`one_vs_one`/`team_coop`), `10s` disconnect grace sweeps, and `30s` disconnected-host safety progression even across server restarts.

### 4.2. Clean Decoupling Between `game` and `room`
- `game` exports pure quiz snapshot/scoring/breakdown helpers:
  - `game.PrepareQuizSnapshots(src QuizSource, rules SessionRules, engine contracts.QuestionEngine) (QuizSnapshotBundle, error)`
  - `game.EnsureQuizPlayable(src QuizSource, caller *contracts.Principal, regUserID *uuid.UUID) error`
  - `game.ComputeTopicBreakdownForAnswers(questions []SessionQuestionSnapshot, answers []PlayerAnswerRecord) []TopicBreakdownItem`
- `room` imports `game` + `contracts`; `game` NEVER imports `room` (strict acyclic dependency DAG).

## 5. Backend Architecture (`backend/internal/modules/room/`)

### 5.1. Additive Migration `000005_phase4_multiplayer_rooms`
Existing tables from `000001`: `rooms`, `room_members`, `teams`, `team_members`, `game_sessions`, `session_questions`, `session_players`, `player_answers`, `score_events`, `game_results`.
`000005` adds cleanly:
- `rooms`:
  - `quiz_id UUID REFERENCES quizzes(id) ON DELETE SET NULL`
  - `mode TEXT NOT NULL DEFAULT 'speed_race'`
  - `active_session_id UUID REFERENCES game_sessions(id) ON DELETE SET NULL`
  - `max_players INT NOT NULL DEFAULT 50`
  - `teams_locked BOOLEAN NOT NULL DEFAULT FALSE`
- `room_members` (`team_id` serves as single SSOT for room team assignment instead of duplicating `team_members` writes):
  - `player_token_hash TEXT NOT NULL DEFAULT ''`
  - `is_ready BOOLEAN NOT NULL DEFAULT FALSE`
  - `team_id UUID REFERENCES teams(id) ON DELETE SET NULL`
  - `last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- `teams`:
  - `color TEXT NOT NULL DEFAULT '#2563EB'`
  - `order_index INT NOT NULL DEFAULT 0`
  - `remaining_lives INT NOT NULL DEFAULT 0`
  - `status TEXT NOT NULL DEFAULT 'active'`
- `game_sessions`:
  - `round_phase TEXT NOT NULL DEFAULT 'waiting'` (`'waiting' | 'question_active' | 'question_ended' | 'completed'`)
  - `question_ended_at TIMESTAMPTZ`
  - `forfeited_by_member_id UUID REFERENCES room_members(id) ON DELETE SET NULL`
- `session_players`:
  - `room_member_id UUID REFERENCES room_members(id) ON DELETE SET NULL`
- `player_answers`:
  - `team_id UUID REFERENCES teams(id) ON DELETE SET NULL`
  - `ALTER COLUMN session_player_id DROP NOT NULL` (permits unified team consensus rows with `team_id` and `session_player_id IS NULL`)
  - Unique index `idx_player_answers_team_question ON player_answers(session_id, team_id, session_question_id) WHERE session_player_id IS NULL`
- Indexes:
  - `idx_rooms_status_created ON rooms(status, created_at DESC)`
  - `idx_room_members_room ON room_members(room_id, joined_at)`
  - `idx_teams_room ON teams(room_id, order_index)`

### 5.2. Room Modes, Rules & Authoritative Invariants (`types.go`, `modes.go`)
- **4 Room Presets:**
  - `speed_race`: `sequential_locked`, `questionTimeLimitSec: 20`, `speedBonusEnabled: true`, `streakBonusEnabled: true`, `revealTiming: 'on_question_end'`, `earlyCloseOnAllSubmitted: true`, `hostParticipates: true` (configurable). Auto-advances `3s` after reveal.
  - `one_vs_one`: max `2` active contestants (`hostParticipates: true` default unless set `false`), `allowLateJoin: false` forced, `questionTimeLimitSec: 20`, `revealTiming: 'on_question_end'`, `earlyCloseOnAllSubmitted: true`, shows real-time opponent `"submitted"` vs `"thinking"` badge (never leaks selection). Tie-break: `score DESC -> correctCount DESC -> totalLatencyMs ASC`. **Disconnect forfeit:** if one contestant disconnects past `10s` grace while the other remains connected, match finishes immediately with connected player declared `#1` winner (`forfeitedByMemberId` recorded; if both drop past `10s`, freeze and score as-is).
  - `live_quiz`: `hostParticipates: false` default (presenter console), supports **untimed questions (`questionTimeLimitSec == 0` waits indefinitely for Host Reveal; speed bonus disabled when `questionTimeLimitSec == 0`)**, `revealTiming: 'on_question_end'`. **Always waits in `question_ended` until Host clicks Next** (safety fallback: only if Host has been disconnected `> 30s`, server auto-reveals timed/stalled question or auto-advances after `3s`). Computes per-option histogram (`optionCounts`) on reveal!
  - `team_coop`: supports `teamAnswerPolicy`: `'consensus_coop'` (default) | `'aggregate_battle'`; `consensusRule`: `'majority_vote'` (default) | `'captain_lock'`; `teamAggregation`: `'sum'` (default) | `'avg'`; optional `coopTargetScore` & `coopTargetAccuracy`. Defaults `hostParticipates: true`, `allowLateJoin: false`. Auto-creates `Đội Đỏ` (`#DC2626`) and `Đội Xanh` (`#2563EB`) unless custom teams provided.
- **Survival (`maxLives > 0`) & `stopOnLastSurvivor` in Rooms:**
  - In `speed_race`, `one_vs_one`, `live_quiz`, `aggregate_battle`: lives tracked **per player** (`session_players.remaining_lives`); wrong or unanswered deduction hits `0` -> player `status = 'eliminated'` (`player:eliminated`). In multi-team `aggregate_battle`, `stopOnLastSurvivor` ends match when `<= 1` team still has at least one active non-eliminated member. In FFA/1v1, ends when `<= 1` active player remains (among `>= 2` starters).
  - In `consensus_coop`: lives tracked **per team** (`teams.remaining_lives` / `teams.status`); wrong or missing team answer deducts 1 team life -> `0` marks team `'eliminated'` and all its members `'eliminated'`, emitting `team:eliminated`. In multi-team `consensus_coop` (`len(teams) >= 2`), `stopOnLastSurvivor` stops match when surviving teams `<= 1`. In 1-team Co-op (`len(teams) == 1`), match plays until team lives hit `0` or all questions finish.
- **Consensus Co-op Evaluation & Result Accounting:**
  - Team drafts live per teammate in Redis (`room:{roomId}:team_drafts:{qId}`). Strictly delivered ONLY to members sharing the same `teamId`.
  - When `consensusRule == 'majority_vote'`: locks automatically once a valid non-empty `CanonicalKey` holds `count > activeOnlineTeammates / 2` (online teammates = connected via WS OR disconnected `< 10s` grace; if Captain disconnects `> 10s`, oldest connected teammate promotes to acting Captain and `team:update` broadcasts).
  - When `consensusRule == 'captain_lock'`: `>50%` auto-lock is **disabled**; drafts display intent until Captain calls `team:lock_answer` OR question expires (plurality resolves at deadline, Captain tie-breaker -> earliest timestamp).
  - Server evaluates ONCE per team (`player_answers` row with `team_id` + `session_player_id = NULL`, `score_events` with `team_id`), updates `teams.score` / `teams.streak`, AND mirrors earned `pointsDelta`, `correctCount`, `answeredCount`, `streak`, `bestStreak` onto each active teammate's `session_players` row so `GET /rooms/{id}/result` renders accurate `teamRankings` + member breakdown + `coopTargetMet`! Does NOT modify solo `user_question_progress`.
- **`aggregate_battle` Scoring:**
  - Members answer individually (`session_players.score` & individual streak via `ScoringPipeline`). After question resolution, `teams.score` updates by `sum` or rounded `avg` across **all non-eliminated `session_players` on that team in the session** (`missing = 0` prevents gaming via intentional disconnect). `teams.streak` remains `0` (unused) in `aggregate_battle`.
- **Room Config Invariants (`NormalizeRoomConfig`):**
  1. Phase 4 rooms strictly enforce `navigationMode = "sequential_locked"` — setting `"free_sheet"` returns `400 ERR_VALIDATION` (`reason: "room_requires_sequential"`).
  2. Reject `revealTiming == "immediate"` in multiplayer rooms (`ERR_VALIDATION`, `reason: "multiplayer_disallows_immediate_reveal"`).
  3. Force `maxPlayers = 2`, `allowLateJoin = false` for `one_vs_one`.
  4. When `questionTimeLimitSec == 0`: `live_quiz` permits untimed (`0`); all other presets resolve default `20s` per question or `q.Settings.TimeLimit`.

### 5.3. HTTP REST Surface (`/api/v1/rooms*` + `/ws`)
1. `GET /api/v1/rooms` *(OptionalAuth — paginated Room Directory)*: Lists `status IN ('waiting', 'playing') AND is_locked = false` rooms (plus rooms caller is a member of), returning safe summaries `{ id, code, quizTitle, mode, hostName, status, memberCount, maxPlayers, hasPasscode, allowLateJoin, createdAt }` (no `passcodeHash`). Supports `?status=waiting|playing&limit=20&offset=0`.
2. `POST /api/v1/rooms` *(RequireAuth + `can_host_room`)*: Creates room, generates unique 6-char uppercase code (`ABCDEFGHJKLMNPQRSTUVWXYZ23456789`), hashes optional passcode, creates host member, auto-creates 2 default teams for `team_coop`, sets `cobham_room_token` cookie, returns `{ room, member, memberToken }`.
3. `POST /api/v1/rooms/join` *(OptionalAuth — enforces `allow_guest_join` for guests/anonymous)*: Validates `code` (case-insensitive), `nickname` (required if anonymous/guest, optional override for logged-in user), optional `passcode`, `!isLocked`, `status != 'closed'`, capacity (`ERR_ROOM_FULL`), and late-join (`allowLateJoin` or reconnect of existing active/disconnected member!). Sets `cobham_room_token` cookie + returns `{ room, member, memberToken }` (frontend stores `memberToken` per-room in `sessionStorage` and sends `X-Room-Member-Token` + WS subprotocol so multiple browser tabs/rooms never collide).
4. `GET /api/v1/rooms/{idOrCode}` *(OptionalAuth / `X-Room-Member-Token` / cookie)*: Fetches safe `RoomSnapshot` (requires member access if `is_locked`, or allows public lobby preview by code cleanly without secrets so join page can prompt for passcode; exposes `questions`/`currentQuestion` ONLY to active non-kicked room members and NEVER includes `answerSchema`).
5. `PATCH /api/v1/rooms/{id}` *(Host / Admin, while `status == 'waiting'`)*: Updates `quizId`, `mode`, `rules`, `passcode`, `clearPasscode`, `hostParticipates`, `allowLateJoin`, `maxPlayers`. Broadcasts `room:state`.
6. `POST /api/v1/rooms/{id}/leave` *(Room Member)*: Marks member `'left'`. If Host leaves `waiting`, transfers Host strictly to oldest active registered user (not Guest; closes room if only guests remain or empty); if Host leaves during `playing`, transfers Host to oldest registered member or finalizes cleanly. Shifts Captain cleanly if Captain leaves. Broadcasts `room:state` / `team:update`.
7. `POST /api/v1/rooms/{id}/lock` *(Host / Admin)*: Toggles `isLocked`, `allowLateJoin`, `teamsLocked`. Broadcasts `room:state`.
8. `POST /api/v1/rooms/{id}/kick` *(Host / Admin)*: Marks target member `'kicked'`, broadcasts `room:kicked` to revoked target & `room:state` to remaining members.
9. `POST /api/v1/rooms/{id}/teams` *(Room Member / Host)*: Actions `create`, `join` (member allowed when `!teamsLocked`, using `room_members.team_id` as SSOT), `auto_assign` (Host only), `set_captain` (Host only). Broadcasts `team:update` & `room:state`.
10. `POST /api/v1/rooms/{id}/start` *(Host / Admin)*: Requires `status == 'waiting'`. Validates `>= 1` active contestant (exact `2` contestants for `one_vs_one`; assigns any unassigned contestants round-robin into teams for `team_coop`). Snapshots `game_sessions`, `session_questions`, `session_players` (non-playing Host has no `session_players` row), updates `rooms.status = 'playing'` and `active_session_id`, emits `game:start` + `question:show`. Pause/resume is intentionally disallowed in live multiplayer rooms (`reveal`/`next`/`finish` govern pacing).
11. `POST /api/v1/rooms/{id}/reveal` *(Host / Admin; blocked if `hostParticipates == true` and current question deadline hasn't expired unless `live_quiz`, preventing playing Host from cutting off opponents early)*: Closes active live question (`in_progress -> question_ended`), computes grades/deltas/lives/leaderboard/option histogram, emits `answer:result` + `leaderboard:update`.
12. `POST /api/v1/rooms/{id}/next` *(Host / Admin)*: Transitions `question_ended` -> next `question:show` (or finalizes match -> `game:finish` if last question or `stopOnLastSurvivor` reached).
13. `POST /api/v1/rooms/{id}/finish` *(Host / Admin)*: Ends active match early, persists `game_results`, transitions `rooms.status = 'completed'`, emits `game:finish`.
14. `POST /api/v1/rooms/{id}/reset` *(Host / Admin)*: "Play Again in Room" action from `'completed'` -> `'waiting'`, clears `active_session_id` pointer while keeping historical `game_sessions`/`game_results` untouched, resets `teams.score = 0, streak = 0, remaining_lives = 0, status = 'active'`, resets `is_ready = false`, emits `room:state` so clients transition smoothly back to Lobby!
15. `GET /api/v1/rooms/{id}/result` *(Room Member — including non-playing Host & eliminated players)*: Fetches podium (`rankings`, `teamRankings`, `summary`, `topicBreakdown`, `questionReviews`, `coopTargetMet`, `forfeitedByMemberId`) for `active_session_id` or `?sessionId=<uuid>`.
16. **Match Gameplay REST Parity:** `POST /api/v1/rooms/{id}/answers`, `POST /api/v1/rooms/{id}/team-draft`, `POST /api/v1/rooms/{id}/team-lock`.

### 5.4. WebSocket Gateway (`/ws`)
- `GET /ws?roomId=<uuid>` upgraded via `gorilla/websocket.Upgrader` (`CheckOrigin` reuses `IsOriginAllowed`).
- Authentication reads `Sec-WebSocket-Protocol` (`cobham-ws, bearer.<jwt>` and/or `member.<memberToken>` -> responds with subprotocol `cobham-ws`), or `Authorization` header, or `X-Room-Member-Token` header, or `cobham_room_token` cookie + `roomId`.
- Heartbeat: server writes WS Ping every `15s` (read deadline `45s`), refreshes Redis/in-memory `online` status; disconnects mark `disconnectedAt` so `10s` grace works cleanly.
- Outbound events fanned out across Go instances via Redis `PUBSUB` `room:{roomId}:pubsub` using `WSEnvelope` (`event`, `version`, `roomId`, `sessionId`, `sequence`, `serverTime`, `payload`, plus server-internal routing targets `targetTeamId` / `targetMemberId` stripped before writing to sockets!).
- Client inbound WS messages (`answer:submit`, `team:draft_answer`, `team:lock_answer`, `team:signal`, `host:reveal`, `host:next`, `host:finish`, `room:resync`, `ping`) invoke the exact same authoritative `room.Service` methods as REST!

### 5.5. Error Codes (`internal/shared/errors/errors.go`)
- `ErrRoomNotFound = "ERR_ROOM_NOT_FOUND"` (`404`)
- `ErrRoomLocked = "ERR_ROOM_LOCKED"` (`403`)
- `ErrRoomFull = "ERR_ROOM_FULL"` (`409`)
- `ErrRoomPasscodeInvalid = "ERR_ROOM_PASSCODE_INVALID"` (`403`)
- `ErrLateJoinDisabled = "ERR_LATE_JOIN_DISABLED"` (`403`)
- `ErrMemberKicked = "ERR_MEMBER_KICKED"` (`403`)

## 6. Frontend Architecture (`frontend/src/modules/room/` & `shared/qr/`)

### 6.1. Pure TS QR Encoder, WS Client & Pinia Store
- `frontend/src/shared/qr/qrEncoder.ts`: Byte-mode Reed-Solomon QR SVG matrix generator (EC level M, Versions 1–10), renders crisp `<svg shape-rendering="crispEdges">`, 100% offline.
- `frontend/src/shared/ws/roomSocket.ts`: Auto-reconnecting WS client (`ws:` / `wss:` derived from `window.location`), subprotocol Bearer JWT handshake (`['cobham-ws', 'bearer.' + token]`), 15s keepalive `ping`, reconnects with exponential backoff and emits `room:resync`.
- `frontend/src/shared/stores/roomStore.ts`: Manages `roomsDirectory`, `activeRoom`, `memberToken` (`sessionStorage` scoped by `roomId`), `clockOffsetMs`, `teamDrafts`, `teamSignals`, `lastResult`, REST actions, and WS frame dispatchers cleanly.

### 6.2. Views & Routes (GBA Crisp RPG Aesthetic)
- `App.vue`: Navigation pill to `/rooms` (`Phòng chơi`).
- `HomeView.vue`: Hero quick-join Room Code bar + `"Mở phòng"` button on playable quiz cards (`can_host_room`) opening `HostRoomModal.vue`.
- `GuestJoinView.vue`: Filling optional Room Code redirects seamlessly into `POST /api/v1/rooms/join` -> `/rooms/:code`!
- `/rooms` (`RoomDirectoryView.vue`): Join-by-code + Passcode form, live public waiting/open rooms list (`GET /api/v1/rooms`), plus "Mở phòng mới" shortcut.
- `/rooms/:code` (`RoomLobbyPlayView.vue`):
  - **Waiting state -> `RoomLobbyPanel.vue`:** Large pixel Room Code banner + copy join URL + offline scannable QR SVG modal (`networkInfo` + `needsHostIpConfirmation` editable host IP override!), Host lock/late-join/teams-lock controls, Passcode modal if prompted before joining via direct URL `/rooms/:code`, Member list + Kick action, Team management (`auto_assign`, switch team, Captain badge), Host Start Match CTA!
  - **Playing state -> `MultiplayerArenaPanel.vue`:** Server-aligned `GameTimerBar` (`serverNow = Date.now() + clockOffsetMs`), Survival Hearts / Eliminated spectator notice, `one_vs_one` live opponent badge, `team_coop` teammate draft strip + quick signals (`Chắc chắn` / `Phân vân` / `Chờ chút` / `Đồng ý`) + Captain Lock button, `QuestionRenderer` (using same 6 types), Presenter Console (`live_quiz`: answer submission count / histogram, Reveal / Next / End Early), per-question Answer Reveal & Animated Pixel Leaderboard.
  - **Completed state -> `RoomResultPanel.vue`:** Top 3 Winner Podium, Team Victory banner + `coopTargetMet` KPI badge, Forfeit winner callout (if `one_vs_one` drop), Question Reviews, Host `"Chơi lại trong phòng"` (`POST /rooms/{id}/reset`) & `"Về trang chủ"` CTAs.

## 7. Security, Performance & Verification Targets
- Concurrent `-race` tests covering WebSocket broadcast, Redis Pub/Sub frame delivery across two subscribers, Consensus Co-op >50% auto-lock & 10s captain failover, 1v1 disconnect forfeit, Survival team elimination, `live_quiz` untimed reveal/next, and `Room` Reset without corrupting completed session results.
- Multi-browser Playwright E2E test behind **live rebuilt Docker Compose `:80` Nginx proxy**: Context A (Registered Host) creates room & hosts match; Context B (Guest/Player) joins via `/rooms` + `/ws`, answers in realtime, sees live leaderboard & final podium!

## 8. What's Left to the Builder
- Exact CSS grid layout and colors within existing GBA dialog/panel tokens.
- Exact `qrcode` ECC/mask selection strategy inside `qrEncoder.ts` as long as generated SVGs scan deterministically across standard QR decoders.
