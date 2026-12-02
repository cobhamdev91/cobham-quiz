# Hybrid Per-Room LAN / WAN Access Control & Dual-Origin QR Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans (or superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Enable one unified server deployment (`APP_NETWORK_MODE=hybrid`, while preserving strict `lan` and `public` profiles) with trusted-proxy IP resolution, Admin `allow_wan_rooms` gating, a per-room Host checkbox ("Cho phép truy cập từ IP WAN") isolating `lan` rooms from non-private WAN clients, safe `public -> lan` downgrade protection (`409`), and dual LAN/WAN QR URLs.

**Architecture:** Reuses the existing `rooms.network_mode` column (`'lan' | 'public'`) and `system_settings.access_policy` JSONB with zero SQL schema migrations. Adds centralized trusted-proxy IP & proto parsing in `shared/httpx`, injects `RequestNetInfo` into every HTTP/WS context, enforces LAN/WAN isolation across `room` REST endpoints, Postgres directory queries, and `/ws`, and extends `HostRoomModal`, `RoomLobbyPanel`, `RoomDirectoryView`, `AccessPolicyPanel`, and `openapi.yaml`.

**Tech Stack:** Go 1.27 (chi, pgx/v5, go-redis/v9, gorilla/websocket), PostgreSQL 16, Redis 7, Nginx, OpenAPI 3.1/4.x YAML, Vue 3 + TypeScript + Pinia + Tailwind + Vitest.

**Spec:** [192549-hybrid-lan-wan-rooms-design.md](../../specs/2026-12-02/192549-hybrid-lan-wan-rooms-design.md)

## Global Constraints
- No new SQL migration: reuse `rooms.network_mode` (`'lan' | 'public'`) and `system_settings.access_policy` JSONB.
- Strict mode separation: `APP_NETWORK_MODE=lan` always keeps `wanEnabled = false`; mixed hosting requires `APP_NETWORK_MODE=hybrid`.
- Default `TRUSTED_PROXIES` when unset across all modes (`lan`, `hybrid`, `public`): `127.0.0.0/8,::1/128,172.16.0.0/12` (never trusting `192.168.0.0/16` or `10.0.0.0/8` headers unless explicitly configured).
- Strict `APP_NETWORK_MODE=public` rejects `networkMode: "lan"` (`400 ERR_VALIDATION`) and still honors `allow_wan_rooms = false` (`403 ERR_ROOM_WAN_DISABLED`).
- `allow_wan_rooms` in legacy `access_policy` JSONB without the key must hydrate as `true`; toggling `allow_wan_rooms = false` only gates creating/enabling WAN rooms (existing `public` rooms keep running).
- Switching a `waiting` room from `public -> lan` must reject (`409 ERR_ROOM_HAS_WAN_MEMBERS`) while any active member or active `/ws` client is from WAN.
- Zero hardcoded user-facing copy in Vue templates (all labels/errors in `frontend/src/shared/i18n/vi.ts`).
- OpenAPI (`backend/api/openapi.yaml`) must maintain 100% route, schema, and error-enum parity.

## Review Focus
- Spoofed `X-Forwarded-For: 192.168.1.10` + malformed intermediate tokens sent from an untrusted WAN client behind router NAT or a single trusted proxy -> pinned in Task 1 (`TestResolveClientIP_SpoofingAndMalformedXFF`).
- External HTTPS proxy fronting container Nginx on `:80` (`X-Forwarded-Proto: https`) vs direct HTTP LAN access (`http://192.168.x.x`) cookie `Secure` flag in `hybrid` mode -> pinned in Task 1 (`TestShouldUseSecureCookie_HybridAuto`) & Task 3 (`TestAuthGameRoom_HybridDynamicSecureCookie`).
- Legacy Postgres `system_settings.access_policy` JSONB row lacking `"allow_wan_rooms"` must hydrate `AllowWanRooms: true` instead of Go zero-value `false` -> pinned in Task 2 (`TestAccessPolicy_LegacyJSONHydration`).
- Unjoined `WAN` visitor (`GET /api/v1/rooms/{code}`, `GET /api/v1/rooms` pagination `total`, `POST /api/v1/rooms/join`, `GET /ws`) targeting a `lan`-only room must never leak snapshot details, miscount `total`, or stay connected after `public -> lan` attempt -> pinned in Task 3 (`TestHybridLANWANGates_AndDowngradeGuard`).
- Pre-existing `public` room when Admin flips `allow_wan_rooms = false` must still list, accept WAN joins, and stay playable, while creating a new `public` room or upgrading `lan -> public` fails `403 ERR_ROOM_WAN_DISABLED` -> pinned in Task 3 (`TestAdminAllowWanToggle_CreateGateOnly`).

---

### Task 1: Trusted Proxy Client IP, Private-LAN Classification & Hybrid Config/RateLimit

**Files:**
- Create: `backend/internal/shared/httpx/clientip.go`
- Test: `backend/internal/shared/httpx/clientip_test.go`
- Modify: `backend/internal/platform/config/config.go`
- Test: `backend/internal/platform/config/config_test.go`
- Modify: `backend/internal/platform/ratelimit/ratelimit.go`
- Test: `backend/internal/platform/ratelimit/ratelimit_test.go`

**Interfaces:**
- Produces in `httpx`:
  - `type RequestNetInfo struct { ClientIP string; IsPrivateLAN bool; IsHTTPS bool }`
  - `func ContextWithNetInfo(ctx context.Context, info RequestNetInfo) context.Context`
  - `func NetInfoFromContext(ctx context.Context) (RequestNetInfo, bool)`
  - `func ParseTrustedProxies(csv string) ([]netip.Prefix, error)`
  - `func IsPrivateLANIP(addr netip.Addr) bool`
  - `func ResolveClientNetInfo(r *http.Request, trusted []netip.Prefix) RequestNetInfo`
  - `func ShouldUseSecureCookie(r *http.Request, cookieSecureMode string) bool`
- Produces in `config`:
  - `const NetworkModeHybrid = "hybrid"`
  - `const CookieSecureAuto = "auto"`, `CookieSecureAlways = "true"`, `CookieSecureNever = "false"`
  - `Config.CookieSecureMode string`, `Config.TrustedProxies []netip.Prefix`
- Produces in `ratelimit`:
  - `MemoryLimiter` tuned for `networkMode == "hybrid"` inspecting client IP (`httpx.IsPrivateLANIP`) per `Allow(...)` call: private LAN -> `300/1000`, public WAN -> `60/180`.

- [ ] **Step 1: Write failing unit tests in `backend/internal/shared/httpx/clientip_test.go`**
  Test cases:
  - `TestResolveClientIP_SpoofingAndMalformedXFF`: direct untrusted remote ignores `XFF`/`X-Real-IP`; trusted `172.18.0.2` strips right-to-left stopping at `203.0.113.9` ignoring spoofed left `192.168.1.50`; stops cleanly at malformed XFF token; handles IPv4-mapped IPv6 `::ffff:192.168.1.12`.
  - `TestIsPrivateLANIP`: checks `127.0.0.1`, `192.168.1.5`, `10.0.0.2`, `172.18.0.5`, `169.254.1.2`, `fc00::1`, `fe80::1` -> `true`; `8.8.8.8`, `203.0.113.10`, `2001:4860:4860::8888` -> `false`.
  - `TestShouldUseSecureCookie_HybridAuto`: with `CookieSecureAuto`, returns `true` for trusted proxy sending `X-Forwarded-Proto: https` (or `r.TLS != nil`) and `false` for plain HTTP LAN `X-Forwarded-Proto: http` or untrusted spoofed `X-Forwarded-Proto: https`.
- [ ] **Step 2: Run `cd backend && go test ./internal/shared/httpx/...` to confirm RED**
  Expected: FAIL with undefined `httpx` client IP symbols.
- [ ] **Step 3: Implement `backend/internal/shared/httpx/clientip.go`**
  Implement `ParseTrustedProxies`, `DefaultTrustedProxyPrefixes()`, `IsPrivateLANIP`, `ResolveClientNetInfo`, `ContextWithNetInfo`, `NetInfoFromContext`, and `ShouldUseSecureCookie`.
- [ ] **Step 4: Run `cd backend && go test -v ./internal/shared/httpx/...` to confirm GREEN**
  Expected: PASS.
- [ ] **Step 5: Write failing tests in `config_test.go` and `ratelimit_test.go`**
  - `config_test.go`: `APP_NETWORK_MODE=hybrid` with valid `PUBLIC_BASE_URL` + >=32-byte `JWT_SECRET` sets `CookieSecureMode=auto`, `AllowPrivateLANOrigins=true`, auto-derives `AllowedOrigins`, defaults `TrustedProxies`; rejects short/default `JWT_SECRET` when `PUBLIC_BASE_URL` is non-empty; rejects invalid `PUBLIC_BASE_URL`; rejects invalid `TRUSTED_PROXIES` syntax; `COOKIE_SECURE=auto|true|false` parsing.
  - `ratelimit_test.go`: `NewMemoryLimiter(clk, config.NetworkModeHybrid)` allows >60 auth requests/min up to 300 from `192.168.1.50` while rejecting the 61st auth request from `203.0.113.50`.
- [ ] **Step 6: Run `cd backend && go test ./internal/platform/config/... ./internal/platform/ratelimit/...` to confirm RED**
  Expected: FAIL cleanly.
- [ ] **Step 7: Update `config.go` and `ratelimit.go` to pass all tests**
  Keep existing `Config.CookieSecure` populated for backward compatibility (`true` only for explicit `true` or `public` default), add `CookieSecureMode` & `TrustedProxies`, support `hybrid` validation, and dynamically switch bucket policy by IP class in `MemoryLimiter` when `hybridMode == true`.
- [ ] **Step 8: Run `cd backend && go test -race ./internal/shared/httpx/... ./internal/platform/config/... ./internal/platform/ratelimit/...` to confirm GREEN**
  Expected: PASS.
- [ ] **Step 9: Commit Task 1**
  ```bash
  git add backend/internal/shared/httpx backend/internal/platform/config backend/internal/platform/ratelimit
  git commit -m "feat(platform): add trusted proxy IP resolution, hybrid mode config, and adaptive rate limiting"
  ```

---

### Task 2: Governance Policy (`allow_wan_rooms`), Room Error Codes & Dual-Origin `system.NetworkInfo`

**Files:**
- Modify: `backend/internal/shared/contracts/contracts.go`
- Create: `backend/internal/shared/contracts/contracts_test.go`
- Modify: `backend/internal/shared/errors/errors.go`
- Modify: `backend/internal/modules/system/types.go`
- Modify: `backend/internal/modules/system/service.go`
- Modify: `backend/internal/modules/system/handler.go`
- Modify: `backend/internal/modules/system/service_test.go`

**Interfaces:**
- Produces in `contracts`:
  - `AccessPolicy.AllowWanRooms bool` (`json:"allow_wan_rooms"`)
  - `(p *AccessPolicy) UnmarshalJSON(data []byte) error` preserving `AllowWanRooms: true` when absent/null in JSON.
- Produces in `errors`:
  - `ErrRoomLANOnly = "ERR_ROOM_LAN_ONLY"`
  - `ErrRoomWANDisabled = "ERR_ROOM_WAN_DISABLED"`
  - `ErrRoomHasWANMembers = "ERR_ROOM_HAS_WAN_MEMBERS"`
- Produces in `system`:
  - `NetworkInfo` fields: `WANEnabled bool` (`json:"wanEnabled"`), `ClientIsPrivateLAN bool` (`json:"clientIsPrivateLan"`), `LANBaseURL string` (`json:"lanBaseUrl,omitempty"`), `PublicBaseURL string` (`json:"publicBaseUrl,omitempty"`).
  - `(s *Service) NetworkInfo() NetworkInfo` + `(s *Service) NetworkInfoForClient(isPrivateLAN bool) NetworkInfo`.

- [ ] **Step 1: Write failing tests in `contracts_test.go` and `system/service_test.go`**
  - `contracts_test.go`: `TestAccessPolicy_LegacyJSONHydration` unmarshals old JSON without `"allow_wan_rooms"` -> `AllowWanRooms == true`, and explicit `"allow_wan_rooms": false` -> `AllowWanRooms == false`.
  - `system/service_test.go`:
    - `TestNetworkInfo_HybridDualURLs`: `NetworkModeHybrid`, `LANHostIP="192.168.1.42"`, `ProxyPort=80`, `PublicBaseURL="https://quiz.cobham.dev"` -> `WANEnabled=true`, `LANBaseURL="http://192.168.1.42"`, `PublicBaseURL="https://quiz.cobham.dev"`, `JoinBaseURL="https://quiz.cobham.dev"`, `NeedsHostIPConfirmation=false`.
    - `TestNetworkInfo_LANIgnoresPublicBaseURL`: `NetworkModeLAN` with `PublicBaseURL="https://ignored.dev"` keeps `WANEnabled=false` and `PublicBaseURL=""`.
    - `TestNetworkInfoForClient_Flag`: verifies `ClientIsPrivateLAN` reflects input boolean cleanly.
- [ ] **Step 2: Run `cd backend && go test ./internal/shared/contracts/... ./internal/modules/system/...` to confirm RED**
  Expected: FAIL on missing fields/methods.
- [ ] **Step 3: Implement `contracts.go`, `errors.go`, and `system/{types,service,handler}.go`**
  Wire `GET /system/network-info` handler to read `httpx.NetInfoFromContext(r.Context())` (defaulting `IsPrivateLAN: true` when invoked directly without middleware, consistent with unit handlers) and return `NetworkInfoForClient(isPrivateLAN)`.
- [ ] **Step 4: Run `cd backend && go test -race ./internal/shared/... ./internal/modules/system/... ./internal/modules/admin/... ./internal/modules/auth/...` to confirm GREEN**
  Expected: PASS (no regression in admin/auth/seed tests).
- [ ] **Step 5: Commit Task 2**
  ```bash
  git add backend/internal/shared/contracts backend/internal/shared/errors backend/internal/modules/system
  git commit -m "feat(system): add allow_wan_rooms policy, WAN error codes, and dual-origin NetworkInfo"
  ```

---

### Task 3: Per-Room LAN/WAN Isolation, `1b` Downgrade Guard, Dynamic Cookies & Proxy Setup

**Files:**
- Modify: `backend/internal/modules/room/types.go`
- Modify: `backend/internal/modules/room/repository.go`
- Modify: `backend/internal/modules/room/repository_pg.go`
- Modify: `backend/internal/modules/room/ws.go`
- Modify: `backend/internal/modules/room/service.go`
- Modify: `backend/internal/modules/room/match_engine.go`
- Modify: `backend/internal/modules/room/handler.go`
- Modify: `backend/internal/modules/room/{service_test,repository_test,handler_test,ws_test}.go`
- Modify: `backend/internal/modules/auth/handler.go` & `backend/internal/modules/auth/service.go`
- Modify: `backend/internal/modules/game/handler.go`
- Modify: `backend/cmd/server/main.go`
- Modify: `backend/cmd/server/server_integration_test.go`
- Modify: `deploy/proxy/nginx.lan.conf`
- Create: `deploy/env/.env.hybrid.example`

**Interfaces:**
- Consumes `httpx.ResolveClientNetInfo`, `httpx.NetInfoFromContext`, `httpx.ShouldUseSecureCookie`, `contracts.AccessPolicy.AllowWanRooms`, `system.Service.NetworkInfo`.
- Produces in `room`:
  - `RoomMemberRecord.LastSeenFromLAN *bool` (`json:"-"` or internal persistence/Redis presence) + helper `(m RoomMemberRecord) IsPrivateLAN() bool` (returns `true` if `LastSeenFromLAN == nil || *LastSeenFromLAN`).
  - `RoomDirectoryItem.NetworkMode string` (`json:"networkMode"`) + `RoomDirectoryFilter.PrivateLANOnly *bool`.
  - `NetworkJoinInfo`: additive `LANJoinURL string` (`json:"lanJoinUrl,omitempty"`), `PublicJoinURL string` (`json:"publicJoinUrl,omitempty"`).
  - `WSHub.Register(..., isPrivateLAN bool)` + `WSHub.HasNonLANClient(roomID uuid.UUID) bool`.
  - `CreateRoom` / `UpdateRoom` / `GetRoom` / `JoinRoom` / `ListOpenRooms` / `ServeWS` / action methods enforce LAN/WAN access rules from spec.
- Produces in `auth` / `game` / `room` handlers:
  - Dynamic `httpx.ShouldUseSecureCookie(r, cookieSecureMode)` via `NewHandlerWithCookieMode` (preserving legacy `NewHandler` signatures).

- [ ] **Step 1: Write failing tests in `room/{service_test,handler_test,repository_test}.go` and `server_integration_test.go`**
  - `service_test.go`:
    - `TestHybridLANWANGates_AndDowngradeGuard`:
      - Hybrid server defaults `CreateRoom` to `lan`; WAN caller trying to create `lan` fails `403 ERR_ROOM_LAN_ONLY`; LAN caller checking `public` gets `publicJoinUrl` & `lanJoinUrl`.
      - WAN caller calling `GetRoom`, `JoinRoom`, `ManageTeams`, `SubmitAnswer`, `LeaveRoom`, `GetResult` on `lan` room fails `403 ERR_ROOM_LAN_ONLY`.
      - `UpdateRoom` switching `public -> lan` while an active WAN member (`LastSeenFromLAN = false`) is present fails `409 ERR_ROOM_HAS_WAN_MEMBERS`; succeeds once WAN member is kicked/left.
      - Strict `NetworkModePublic` runtime rejects `networkMode: "lan"` (`400 ERR_VALIDATION`), honors `AllowWanRooms: false` (`403 ERR_ROOM_WAN_DISABLED`).
    - `TestAdminAllowWanToggle_CreateGateOnly`: `AllowWanRooms = false` blocks new `public` `CreateRoom` and `lan -> public` `UpdateRoom` (`403 ERR_ROOM_WAN_DISABLED`), while pre-existing `public` room still lists in WAN `ListOpenRooms` and accepts WAN `JoinRoom` and match play.
  - `repository_test.go`: `ListOpenRooms` with `PrivateLANOnly` filter (`false` -> only `network_mode = 'public'` rooms returned AND exact `Total` count matches!).
  - `handler_test.go`: `/ws` upgrade from spoofed/WAN client on `lan` room rejected `403 ERR_ROOM_LAN_ONLY`; WSHub `HasNonLANClient` detects active WAN socket cleanly.
  - `server_integration_test.go`: update `doJSONRequest` to set realistic local `req.RemoteAddr = "127.0.0.1:12345"` (avoiding synthetic RFC5737 `192.0.2.1` false WAN mismatch on existing LAN tests), and add end-to-end `hybrid` router integration test (`doJSONRequestFrom`) covering:
    - `AuthGameRoom_HybridDynamicSecureCookie` (`X-Forwarded-Proto: https` via trusted Docker bridge proxy sets `Secure` cookie; HTTP LAN `192.168.1.50` omits `Secure`),
    - Spoofed `X-Forwarded-For: 192.168.1.10` from WAN blocked on `lan` room `GET /rooms/{code}`, `POST /rooms/join`, `GET /rooms` listing, and `GET /ws`,
    - Real `192.168.1.50` client succeeds seamlessly.
- [ ] **Step 2: Run `cd backend && TEST_DATABASE_URL=... TEST_REDIS_URL=... go test ./internal/modules/room/... ./cmd/server/...` to confirm RED**
  Expected: FAIL.
- [ ] **Step 3: Implement backend changes across `room`, `auth`, `game`, `cmd/server/main.go`, and `deploy/`**
  - Update `WSHub.Register`? Wait — keep `Register(conn, roomID, memberID, teamID, role)` intact or add `RegisterWithNet(..., isPrivateLAN bool)` so `ws_test.go` compiles untouched + test `RegisterWithNet` in `ws_test.go`!
  - Inject `httpx.ResolveClientNetInfo(r, cfg.TrustedProxies)` in a middleware near top of router in `backend/cmd/server/main.go` before rate limiter and route handlers; apply `isOriginAllowed` for `hybrid` (`cfg.AllowPrivateLANOrigins` + `cfg.AllowedOrigins`).
  - Pass caller `isPrivateLAN` from `r.Context()` inside `room` HTTP handlers & `ServeWS`.
  - Enforce `ensureRoomLANAccess(ctx, state.Room)` across `GetRoom`, `JoinRoom`, `LeaveRoom`, `ManageTeams`, `StartMatch`, `RevealQuestion`, `NextQuestion`, `FinishMatch`, `ResetRoom`, `SubmitAnswer`, `SubmitTeamDraft`, `LockTeamAnswer`, `SendTeamSignal`, `GetResult`, and `ServeWS` + `handleWSAction` (`wsCtx` carries captured `RequestNetInfo`!).
  - Update `buildNetworkInfo(room RoomRecord)` to emit per-room URLs (`lanJoinUrl`, `publicJoinUrl`, `joinUrl`).
  - Add `$http_x_forwarded_proto` map to `deploy/proxy/nginx.lan.conf` and add `deploy/env/.env.hybrid.example`.
- [ ] **Step 4: Run `cd backend && TEST_DATABASE_URL='postgres://cobham:cobham_dev_pass@172.20.0.3:5432/cobham_quiz?sslmode=disable' TEST_REDIS_URL='redis://172.20.0.4:6379/1' go test -count=1 -race ./...` to confirm GREEN**
  Expected: PASS across all Go packages.
- [ ] **Step 5: Commit Task 3**
  ```bash
  git add backend/internal/modules/room backend/internal/modules/auth backend/internal/modules/game backend/cmd/server deploy
  git commit -m "feat(room): enforce per-room LAN/WAN isolation, 1b downgrade guard, and hybrid dual URLs"
  ```

---

### Task 4: OpenAPI Specification Synchronization

**Files:**
- Modify: `backend/api/openapi.yaml`

**Interfaces:**
- Synchronizes `ErrorCode` enum, `AccessPolicy`, `SystemNetworkInfo`, `RoomDirectoryItem`, `RoomNetworkJoinInfo`, `NetworkMode` docs, and `ERR_ROOM_LAN_ONLY` / `ERR_ROOM_WAN_DISABLED` / `ERR_ROOM_HAS_WAN_MEMBERS` error responses.

- [ ] **Step 1: Inspect `openapi.yaml` schemas & routes to identify exact lines**
  Verify schema names (`ErrorCode`, `AccessPolicy`, `SystemNetworkInfo`, `RoomDirectoryItem`, `RoomNetworkJoinInfo`, `CreateRoomRequest`, `UpdateRoomRequest`).
- [ ] **Step 2: Update `backend/api/openapi.yaml`**
  - Add `ERR_ROOM_LAN_ONLY`, `ERR_ROOM_WAN_DISABLED`, `ERR_ROOM_HAS_WAN_MEMBERS` to `ErrorCode` enum and relevant room route descriptions/responses (`403`/`409`).
  - Add `allow_wan_rooms` to `AccessPolicy`.
  - Add `wanEnabled`, `clientIsPrivateLan`, `lanBaseUrl`, `publicBaseUrl` to `SystemNetworkInfo` (`networkMode` enum `[lan, public, hybrid]`).
  - Add `networkMode` to `RoomDirectoryItem`; add `lanJoinUrl`, `publicJoinUrl` to `RoomNetworkJoinInfo`.
- [ ] **Step 3: Validate YAML parse, `$ref` integrity, route parity, and error-enum parity**
  Run verification script checking all routes (`backend/cmd/server` + handlers vs `openapi.yaml`) and error constants (`errors.go` vs `openapi.yaml` `ErrorCode`).
  Expected: `0` parse errors, `0` unmatched routes, `0` missing error codes.
- [ ] **Step 4: Commit Task 4**
  ```bash
  git add backend/api/openapi.yaml
  git commit -m "docs(openapi): sync hybrid network mode, allow_wan_rooms, dual QR URLs, and room LAN/WAN errors"
  ```

---

### Task 5: Frontend Types, i18n, Admin Policy, Per-Room WAN Checkbox & Dual QR Switcher

**Files:**
- Modify: `frontend/src/shared/types/api.ts`
- Modify: `frontend/src/shared/i18n/vi.ts`
- Modify: `frontend/src/shared/stores/systemStore.ts`
- Modify: `frontend/src/modules/admin/AccessPolicyPanel.vue`
- Modify: `frontend/src/modules/admin/AdminDashboardView.spec.ts`
- Modify: `frontend/src/modules/room/components/HostRoomModal.vue`
- Modify: `frontend/src/modules/room/components/RoomLobbyPanel.vue`
- Modify: `frontend/src/modules/room/RoomDirectoryView.vue`
- Modify: `frontend/src/modules/room/roomViews.spec.ts`

**Interfaces:**
- Consumes updated `GET /api/v1/system/network-info`, `AccessPolicy`, `PATCH /api/v1/rooms/{id}`, `PublicRoomSnapshot.networkInfo`, `RoomDirectoryItem.networkMode`.
- All user-visible strings placed in `frontend/src/shared/i18n/vi.ts` (zero hardcoded Vietnamese prose in `.vue`).

- [ ] **Step 1: Write failing Vitest cases in `AdminDashboardView.spec.ts` and `roomViews.spec.ts`**
  - `AdminDashboardView.spec.ts`: toggle `allowWanRooms` checkbox (`input[name="allowWanRooms"]`) -> sends `allow_wan_rooms: false` in `PATCH /api/v1/admin/settings/access-policy` and updates `systemStore.capabilities.allowWanRooms`.
  - `roomViews.spec.ts`:
    - `HostRoomModal`: in `hybrid` (`wanEnabled: true`, `allowWanRooms: true`, `clientIsPrivateLan: true`), checkbox defaults unchecked (`networkMode: 'lan'`); checking sends `networkMode: 'public'`; when `!allowWanRooms` or `!wanEnabled`, checkbox is disabled with notice; when `clientIsPrivateLan === false` and WAN allowed, checkbox stays checked & locked (`networkMode: 'public'`).
    - `RoomLobbyPanel`: Host toggles WAN checkbox (`updateRoom` called); switching WAN->LAN surfaces `ERR_ROOM_HAS_WAN_MEMBERS` message when server rejects `409`; QR modal for `public` room with both `publicJoinUrl` and `lanJoinUrl` defaults to `publicJoinUrl` and switches cleanly to `lanJoinUrl` tab!
    - `RoomDirectoryView`: renders badge `Chỉ LAN nội bộ` vs `LAN + WAN (Public)` per `item.networkMode`.
- [ ] **Step 2: Run `cd frontend && bun run test` to confirm RED**
  Expected: FAIL on missing controls / types / i18n keys.
- [ ] **Step 3: Implement frontend changes cleanly**
  - Update `shared/types/api.ts` (`AccessPolicy.allowWanRooms` defaulting `wire.allow_wan_rooms ?? true`, `NetworkInfo` fields, `NetworkJoinInfo` fields, `RoomDirectoryItem.networkMode`).
  - Update `shared/i18n/vi.ts` with error translations (`ERR_ROOM_LAN_ONLY`, `ERR_ROOM_WAN_DISABLED`, `ERR_ROOM_HAS_WAN_MEMBERS`) and UI strings.
  - Update `AccessPolicyPanel.vue`, `HostRoomModal.vue`, `RoomLobbyPanel.vue`, `RoomDirectoryView.vue`.
- [ ] **Step 4: Run `cd frontend && bun run test && bun run build` to confirm GREEN**
  Expected: all tests PASS, `vue-tsc --noEmit` & `vite build` exit `0`.
- [ ] **Step 5: Commit Task 5**
  ```bash
  git add frontend/
  git commit -m "feat(frontend): add per-room WAN IP toggle, Admin WAN gate, directory badges, and dual LAN/WAN QR switcher"
  ```

---

### Task 6: Final Whole-Branch Review, End-to-End Docker/Simulation Verification, PR #4 Merge & Cleanup

**Files:**
- Modify: fixes (if any) from final code review only (each Critical/Important via TDD).

- [ ] **Step 1: Run complete backend & frontend checks**
  - `cd backend && go vet ./... && TEST_DATABASE_URL='postgres://cobham:cobham_dev_pass@172.20.0.3:5432/cobham_quiz?sslmode=disable' TEST_REDIS_URL='redis://172.20.0.4:6379/1' go test -count=1 -race ./...`
  - `cd frontend && bun run test && bun run build`
  - Re-verify `openapi.yaml` route/error-enum script.
- [ ] **Step 2: Dispatch fresh final whole-branch code reviewer (`pro` model) against `main..HEAD` + Review Focus**
  Address any Critical/Important findings with TDD + full suite re-run; ledger any deferred Minors.
- [ ] **Step 3: Rebuild Docker stack via `./scripts/start-lan.sh --detached` and verify live HTTP/API LAN vs simulated WAN behavior cleanly**
- [ ] **Step 4: Push branch `feat/hybrid-lan-wan-rooms`, create PR to `main`, merge cleanly (`gh pr merge --merge`), sync local `main`, remove worktree (`git worktree remove`) & delete local feature branch**
  Verify `git status -s -uall` is clean on `main`, `git worktree list` shows only main repo, and `docker compose ps` + `healthz` are green.
