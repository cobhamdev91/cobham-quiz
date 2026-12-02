# Hybrid Per-Room LAN / WAN Access Control & Dual-Origin QR Design

## 1. Context & Intent
Cobham Quiz currently operates under a global `APP_NETWORK_MODE` (`lan` | `public`), even though the `rooms` table and Room DTOs already persist a per-room `network_mode` (`lan` | `public`). In real deployments exposed through Nginx / Caddy / Tunnel to the public internet, hosts need to run **one unified server** that:
- Keeps internal classroom / office **LAN rooms** strictly isolated to private internal IP addresses (`lan` mode: hidden from WAN directory queries, blocked from WAN join/preview/WS connections, QR linking to the LAN host IP).
- Exposes a **per-room checkbox ("Cho phép truy cập từ IP WAN")** when creating or editing a room (`HostRoomModal` and Lobby settings) so a Host can selectively open a room to external internet participants (`public` / WAN+LAN mode, QR targeting the public HTTPS domain), bounded by an Admin-managed platform kill switch.

### Goals
1. Enable a single server instance (`APP_NETWORK_MODE=hybrid`, alongside strict separation for legacy `lan` and `public` profiles) to hold both LAN origin metadata (`LAN_HOST_IP`, `PROXY_PORT`) and public origin metadata (`PUBLIC_BASE_URL`, `ALLOWED_ORIGINS`) simultaneously.
2. Accurately resolve real client IP addresses and scheme behind Docker Nginx / host reverse proxy / Cloudflare Tunnel without allowing header spoofing.
3. Enforce network-mode access isolation at Room REST & WebSocket `/ws` boundaries: `lan` rooms reject non-private WAN clients and stay hidden from WAN directory listings; `public` rooms admit both LAN and WAN clients.
4. Provide an Admin gate (`allow_wan_rooms` in `AccessPolicy`) governing new WAN room creation / WAN toggling (while allowing pre-existing `public` rooms to continue finishing cleanly), plus a Host per-room checkbox (`Cho phép truy cập từ IP WAN`) in create & lobby UI with safe `public -> lan` downgrade protection (`409` if WAN members are present).
5. Apply NAT-aware rate limiting per request IP class (`lan` quota for private IPs, stricter `public` quota for WAN IPs) in `hybrid` mode.

### Non-Goals & Anti-Goals
- **No SQL schema migration**: `rooms.network_mode` (`lan` | `public`) and `system_settings.access_policy` JSONB already exist; adding a second column or per-room CIDR whitelist is out of scope.
- **No external database for GeoIP/Cidr-by-ISP**: LAN vs WAN classification relies strictly on verified standard private/loopback IP ranges (`RFC1918`, `RFC4193` ULA, loopback, link-local) after trusted-proxy stripping.
- **No trusting unverified `X-Forwarded-For` / `CF-Connecting-IP` headers**: a WAN client must never spoof `192.168.1.10` or `127.0.0.1` to bypass a `lan` room gate.

---

## 2. Chosen Approach & Alternatives Considered

### Alternatives Considered
1. **Approach 1 (Selected): Hybrid Dual-Origin Backend + Trusted-Proxy IP Gate + Per-Room WAN Checkbox + Admin Global Switch (`rooms.network_mode` = `'lan' | 'public'`)**
   - Reuses `rooms.network_mode` (`'lan'` = internal LAN only, `'public'` = WAN + LAN enabled) with zero DB migration.
   - Adds `hybrid` runtime mode, trusted-proxy client IP & proto resolution, per-room enforcement across REST + `/ws`, Admin `allow_wan_rooms` toggle, and Host checkbox UI.
   - Trade-off: cleanly depends on reverse proxy preserving standard forwarding headers (`X-Forwarded-For` / `X-Forwarded-Proto`) for trusted proxy hops.
2. **Approach 2: Per-Room IP/CIDR Allowlist + Mandatory Passcode**
   - Rejected because cellular 4G/5G CGNAT IPs rotate constantly (making manual IP allowlists impractical), and optional passcode already exists independently on `CreateRoomInput`.
3. **Approach 3: Two Completely Separate LAN and WAN Deployments Sharing Redis/DB**
   - Rejected because a Host cannot toggle a single room between LAN-only and WAN-enabled inside one UI/URL space, and doubles container/proxy operations.

---

## 3. Detailed Architecture & Component Design

### 3.1. Trusted Client IP, Private-LAN Check & Proto Resolution (`shared/httpx` + `config`)
- **Config additions (`backend/internal/platform/config/config.go`):**
  - Support `APP_NETWORK_MODE=lan | public | hybrid` (new `NetworkModeHybrid = "hybrid"`).
  - Add `TRUSTED_PROXIES` env var (comma-separated IPs or CIDRs, parsed via `netip.ParsePrefix` / `netip.ParseAddr` during `LoadFromEnv` — fail startup on invalid syntax). Default when unset across **all** modes (`lan`, `hybrid`, `public`): `127.0.0.0/8,::1/128,172.16.0.0/12` (covers local loopback tunnels/host reverse proxies and both `proxy-lan` Nginx and `proxy-public` Caddy on Docker bridges, preventing rate-limiter IP collapse while excluding home/office Wi-Fi `192.168.0.0/16` and `10.0.0.0/8` client LANs unless explicitly added to `TRUSTED_PROXIES`) — **[Builder Call]**.
  - Strict mode separation — **[Builder Call]**:
    - `APP_NETWORK_MODE=lan`: strictly LAN-only (`wanEnabled = false`, even if `PUBLIC_BASE_URL` happens to be set in env; operators enabling WAN rooms must set `APP_NETWORK_MODE=hybrid` or `public` so full `JWT_SECRET`, `ALLOWED_ORIGINS`, `COOKIE_SECURE`, and rate-limit hardening apply cleanly).
    - `APP_NETWORK_MODE=public`: requires `PUBLIC_BASE_URL`, `ALLOWED_ORIGINS`, `>=32`-byte non-default `JWT_SECRET`, `COOKIE_SECURE=true` (unless overridden), `AllowPrivateLANOrigins=false`.
    - `APP_NETWORK_MODE=hybrid`: permits optional `PUBLIC_BASE_URL` (valid HTTP/HTTPS URL -> sets `wanEnabled = PublicBaseURL != ""`), requires non-default `JWT_SECRET` (`>= 32` bytes) whenever `PUBLIC_BASE_URL != ""`, auto-derives `ALLOWED_ORIGINS` from `PUBLIC_BASE_URL` when unset while keeping `AllowPrivateLANOrigins = true` so local `192.168.*` / `localhost` origins remain permitted for CORS and WebSocket upgrades.
  - Support `COOKIE_SECURE=auto` (or automatic behavior when `APP_NETWORK_MODE=hybrid` and `COOKIE_SECURE` env is unset) vs explicit boolean `true` / `false`. When automatic (`hybrid`), cookies mark `Secure` **only on HTTPS requests** (`r.TLS != nil` or trusted proxy sending `X-Forwarded-Proto: https`) so plain HTTP `http://192.168.x.x` LAN sessions still retain `HttpOnly` refresh/member cookies while HTTPS WAN traffic gets `Secure` cookies.
- **Nginx Header Preservation (`deploy/proxy/nginx.lan.conf`):**
  - Define an Nginx `map $http_x_forwarded_proto $forwarded_proto { default $http_x_forwarded_proto; '' $scheme; }` and pass `proxy_set_header X-Forwarded-Proto $forwarded_proto;` so an external HTTPS reverse proxy (e.g., host Nginx/Caddy/Cloudflare Tunnel) sitting in front of container Nginx does not have its `https` scheme overwritten to `http`.
  - Keep `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;` intact.
- **Client IP Resolution (`backend/internal/shared/httpx/clientip.go`):**
  - Single authoritative parser used by middleware (`main.go`), `auth`/`game`/`room` handlers:
    1. Parse `r.RemoteAddr` into `netip.Addr` (`unmap` IPv4-mapped IPv6 `::ffff:192.168.1.5` -> `192.168.1.5`).
    2. If `remoteAddr` is **not** within `TrustedProxies`, immediately return `remoteAddr` and ignore `X-Forwarded-For` / `X-Real-IP` completely (anti-spoofing guard).
    3. If `remoteAddr` **is** within `TrustedProxies`:
       - Walk `X-Forwarded-For` tokens **from right to left**: skip valid IPs present in `TrustedProxies`, and return the **first valid IP not in `TrustedProxies`**. (If all tokens in `XFF` are valid IPs inside `TrustedProxies`, return the leftmost trusted IP; if a malformed token appears, stop before trusting further left and fall back safely to the last valid IP or `X-Real-IP` / `remoteAddr`).
       - Only if `X-Forwarded-For` yields no valid IP, check `X-Real-IP`; otherwise fall back to `remoteAddr`.
  - **`IsPrivateLANIP(addr)` helper:** returns `true` for loopback (`127.0.0.0/8`, `::1`), RFC1918 / RFC4193 private (`addr.IsPrivate()`), link-local unicast (`169.254.0.0/16`, `fe80::/10`) — always unmapping IPv4-mapped IPv6 first.
  - Attach `httpx.RequestNetInfo{ClientIP, IsPrivateLAN, IsHTTPS}` onto `r.Context()` once in root router middleware (`backend/cmd/server/main.go`). Also wire per-IP quota switching into `ratelimit.MemoryLimiter` when `networkMode == "hybrid"` (`IsPrivateLAN == true` -> LAN ceiling `300/1000`; WAN IP -> Public ceiling `60/180`).

### 3.2. Platform Governance (`contracts.AccessPolicy`, `admin`, `system`)
- **`contracts.AccessPolicy` (`backend/internal/shared/contracts/contracts.go`):**
  - Add `AllowWanRooms bool` (`json:"allow_wan_rooms"`).
  - [Builder Call]: Because existing persisted JSONB `system_settings.access_policy` rows in Postgres/Redis omit `allow_wan_rooms` (Go unmarshals missing bool to `false`), use pointer/custom hydration or initialize `DefaultAccessPolicy()` with `AllowWanRooms: true` AND handle nil/`null` key absence on `access_policy` JSON unmarshal (`allow_wan_rooms` defaults to `true` if absent in existing DB JSON, and persists explicitly once saved in `/admin`) — **critical** so upgrading existing deployments does not silently break WAN rooms until Admin saves once!
- **`system.NetworkInfo` (`GET /api/v1/system/network-info`):**
  - Keep existing fields (`networkMode`, `joinBaseUrl`, `needsHostIpConfirmation`, `hostIp`, `port`) and add additive fields:
    - `wanEnabled: bool` (true when runtime `APP_NETWORK_MODE == "public"` OR `APP_NETWORK_MODE == "hybrid" && PUBLIC_BASE_URL != ""`; strictly `false` when `APP_NETWORK_MODE == "lan"` — **[Builder Call]**)
    - `clientIsPrivateLan: bool` (evaluated from `httpx.RequestNetInfo` so frontend knows accurately whether the current browser is accessing from LAN vs WAN)
    - `lanBaseUrl?: string` (computed LAN HTTP URL e.g. `http://192.168.1.252` or empty if unknown)
    - `publicBaseUrl?: string` (trimmed `PUBLIC_BASE_URL`, e.g. `https://quiz.example.com`)
  - In `hybrid` mode:
    - Top-level `joinBaseUrl` uses `publicBaseUrl` if present else `lanBaseUrl`; `needsHostIpConfirmation` indicates whether LAN auto-detection failed (`lanBaseUrl == ""`).

### 3.3. Per-Room Network Mode Policy & Enforcement (`room` module & OpenAPI)
- **Canonical Mapping (Zero DB Migration):**
  - `room.NetworkMode == "lan"`: **LAN only** (IP WAN blocked).
  - `room.NetworkMode == "public"`: **LAN + WAN enabled** (checkbox **"Cho phép truy cập từ IP WAN"** = checked).
- **Error Codes (`backend/internal/shared/errors/errors.go` & `openapi.yaml` & `vi.ts`):**
  - Add `ErrRoomLANOnly = "ERR_ROOM_LAN_ONLY"` (HTTP `403 Forbidden`) when a WAN client (`!IsPrivateLAN`) attempts to create/toggle/preview/join/interact/connect WS on a `lan` room.
  - Add `ErrRoomWANDisabled = "ERR_ROOM_WAN_DISABLED"` (HTTP `403 Forbidden`) when a Host tries to create a `public` room or switch `lan -> public` while `!policy.AllowWanRooms` or server `!wanEnabled`.
  - Add `ErrRoomHasWANMembers = "ERR_ROOM_HAS_WAN_MEMBERS"` (HTTP `409 Conflict`) when a Host tries to switch an active `public` room down to `lan` while any active member or active WebSocket client from a WAN IP is still inside the room (user decision `1b`: reject downgrade until Host kicks/removes WAN members first).
- **Defaulting & Validation on Create / Update (`room/service.go` & `ws.go`):**
  - **Strict `APP_NETWORK_MODE=public` behavior — [Builder Call]:** reject `networkMode: "lan"` in `CreateRoom` / `UpdateRoom` with `400 ERR_VALIDATION` (`{field: "networkMode"}`), while still honoring `policy.AllowWanRooms` (`false` blocks creating new `public` rooms with `403 ERR_ROOM_WAN_DISABLED`).
  - `CreateRoom`:
    - If `input.NetworkMode == ""`: default to `NetworkModePublic` only when runtime `APP_NETWORK_MODE == "public"`; otherwise default to `NetworkModeLAN` (`lan` & `hybrid` default safely to LAN-only unless the Host checks "Cho phép truy cập từ IP WAN").
    - If `netMode == "public"`: verify `policy.AllowWanRooms` AND `s.sys.NetworkInfo().WANEnabled` -> otherwise return `403 ERR_ROOM_WAN_DISABLED`.
    - If `netMode == "lan"`: verify runtime `!= "public"` (else `400 ERR_VALIDATION`) and verify `callerNet.IsPrivateLAN` (else `403 ERR_ROOM_LAN_ONLY` so a remote WAN host cannot lock themselves out).
    - Initialize `LastSeenFromLAN = callerNet.IsPrivateLAN` on host `RoomMemberRecord` in Redis hot state.
  - **Admin `allow_wan_rooms = false` Scope (User Decision `2`):**
    - Acts exclusively as a **creation and `lan -> public` toggle gate**. Existing already-created `public` rooms keep running, remain visible in `/rooms`, accept WAN joins/answers/`/ws` until they finish or close naturally, and may still be switched `public -> lan` if eligible.
  - **Downgrade Guard on `UpdateRoom` (`PATCH /api/v1/rooms/{id}`):**
    - Track `*bool` / `LastSeenFromLAN bool` (defaulting `true` if absent in legacy Redis state, set to `callerNet.IsPrivateLAN` on `CreateRoom`, `JoinRoom`, and `ServeWS` connect) on `RoomMemberRecord` in Redis hot state AND track `isPrivateLAN bool` on each active connected socket inside `WSHub`.
    - Host can toggle `networkMode` while room status is `waiting` (matching existing `UpdateRoom` status rules):
      - `lan -> public`: verify `policy.AllowWanRooms && sysInfo.WANEnabled` (`403 ERR_ROOM_WAN_DISABLED` otherwise).
      - `public -> lan`: verify `runtime != "public"` (`400 ERR_VALIDATION`), verify Host caller `callerNet.IsPrivateLAN` (`403 ERR_ROOM_LAN_ONLY`), and check whether any active member in `state.Members` has `LastSeenFromLAN == false` OR `WSHub` holds any active non-LAN socket for `roomID` -> if any exist, return `409 ERR_ROOM_HAS_WAN_MEMBERS` without mutating state.
      - On success, persist and broadcast updated `room:state` snapshot so Lobby badges & QR URLs update immediately.
- **Directory Filtering (`GET /api/v1/rooms`):**
  - Pass `callerNet.IsPrivateLAN` into `ListOpenRooms`:
    - If `!callerNet.IsPrivateLAN` (request arrives from WAN), filter directory items strictly to `room.NetworkMode == "public"` and recalculate/query total count accurately from Postgres (`WHERE ... AND network_mode = 'public'`) so pagination totals remain exact!
    - If `callerNet.IsPrivateLAN` (request arrives inside LAN), return both `lan` and `public` rooms (each badge clearly indicates `LAN nội bộ` or `LAN + WAN`).
- **Room Endpoints & `/ws` Gate:**
  - Endpoints operating on a specific room (`GetRoom`, `JoinRoom`, `LeaveRoom`, `ManageTeams`, `SubmitAnswer`, `SubmitTeamDraft`, `LockTeamAnswer`, `GetResult`, and `ServeWS`):
    - Whenever `state.Room.NetworkMode == "lan"` and `!callerNet.IsPrivateLAN`, immediately reject before admitting/joining/upgrading WS with `403 ERR_ROOM_LAN_ONLY`!
- **Per-Room `NetworkJoinInfo` (`buildNetworkInfo`):**
  - `buildNetworkInfo(room RoomRecord)` receives the room's `NetworkMode` (not only server mode!):
    - If `room.NetworkMode == "lan"`:
      - `networkMode: "lan"`
      - `joinBaseUrl: sysInfo.LANBaseURL`
      - `joinUrl`: `sysInfo.LANBaseURL + "/rooms/" + code` (or `"/rooms/" + code` if `LANBaseURL == ""`)
      - `needsHostIpConfirmation: sysInfo.LANBaseURL == ""`
      - Additive fields: `lanJoinUrl`, `publicJoinUrl: ""`
    - If `room.NetworkMode == "public"`:
      - `networkMode: "public"`
      - `joinBaseUrl: sysInfo.PublicBaseURL` (fallback `sysInfo.JoinBaseURL`)
      - `joinUrl`: `publicBaseUrl + "/rooms/" + code`
      - `needsHostIpConfirmation: false`
      - Additive fields: `publicJoinUrl: publicJoinUrl`, `lanJoinUrl: sysInfo.LANBaseURL != "" ? sysInfo.LANBaseURL + "/rooms/" + code : ""`

### 3.4. Frontend UI & Localized Copy (`frontend/`)
- **Types (`shared/types/api.ts`):**
  - Add `allowWanRooms` mapping on `AccessPolicy` / `AccessPolicyWire` (`allow_wan_rooms`).
  - Add additive `wanEnabled`, `clientIsPrivateLan`, `lanBaseUrl`, `publicBaseUrl` on `NetworkInfo`; additive `lanJoinUrl`, `publicJoinUrl` on `RoomNetworkJoinInfo`.
- **Admin Dashboard (`AccessPolicyPanel.vue`):**
  - Add checkbox toggle: `"Cho phép Host mở phòng ra Internet (IP WAN)"` (`allowWanRooms`), showing an informative hint if `PUBLIC_BASE_URL` / WAN runtime is not configured on the server yet.
- **Host Room Creation (`HostRoomModal.vue`):**
  - Add checkbox: **"Cho phép truy cập từ IP WAN"** (unchecked by default when server mode is `lan` or `hybrid`, checked & locked when strict `public` mode and `allowWanRooms` is enabled).
  - Shows contextual helper text:
    - Unchecked (`lan`): *"Chỉ thiết bị trong mạng nội bộ (Wi-Fi/LAN) mới xem và vào được phòng. IP từ Internet sẽ bị chặn."*
    - Checked (`public`): *"Cả thiết bị mạng LAN lẫn người chơi qua Internet (WAN) đều có thể vào phòng. Khuyến nghị đặt mật khẩu phòng nếu chia sẻ rộng rãi."*
  - Disabled / blocked with clear message when:
    - `!systemStore.capabilities.allowWanRooms` (*"Quản trị viên đã tắt tính năng mở phòng WAN"* — even in strict `public` mode, prevents false checked/lock deadlock), OR
    - `!systemStore.networkInfo?.wanEnabled` (*"Máy chủ chưa cấu hình chế độ hybrid/public với PUBLIC_BASE_URL cho WAN"*), OR
    - Host is currently accessing from a WAN IP (`!systemStore.networkInfo?.clientIsPrivateLan`): checkbox stays checked & locked (`public`) because a WAN Host cannot open a `lan`-only room.
- **Room Lobby (`RoomLobbyPanel.vue`) & Directory (`RoomDirectoryView.vue`):**
  - Show network badge on room header & directory cards: **`Chỉ LAN nội bộ`** vs **`LAN + WAN (Public)`**.
  - Host in Lobby (`status === 'waiting'`) sees a checkbox/toggle to switch **`Cho phép IP WAN`** ON/OFF (`PATCH /api/v1/rooms/{id}`), surfacing server errors cleanly (including `ERR_ROOM_HAS_WAN_MEMBERS` when WAN players are still in the room).
  - **QR Modal / Share URL in `RoomLobbyPanel.vue`:**
    - When `room.networkMode == 'public'` and both `publicJoinUrl` and `lanJoinUrl` exist, show `publicJoinUrl` (`https://...`) as primary QR/link by default, with a quick switcher tab **`Link WAN (Public)`** / **`Link LAN nội bộ`** (`http://192.168...`)!
    - When `room.networkMode == 'lan'`, encode `lanJoinUrl` (or local IP override if needed), and clearly show *"Chỉ quét trong cùng Wi-Fi / LAN"*.
  - Add Vietnamese error strings in `shared/i18n/vi.ts` for `ERR_ROOM_LAN_ONLY`, `ERR_ROOM_WAN_DISABLED`, and `ERR_ROOM_HAS_WAN_MEMBERS`.

### 3.5. Cookie Handling Note in `hybrid` Mode (`auth/handler.go` & `room/handler.go` & `game/handler.go`)
- Currently `game.Handler` and `room.Handler` store `cookieSecure bool` at startup (`cfg.CookieSecure`). `auth.Handler` uses `cfg.CookieSecure`.
- [Builder Call]: Replace static `bool` cookie flag with a tiny function/policy check against `r *http.Request` (`httpx.ShouldUseSecureCookie(r, cfg.NetworkMode, cfg.CookieSecure)`) so in `hybrid` mode HTTPS WAN traffic sets `Secure: true` and HTTP LAN traffic sets `Secure: false` seamlessly on the exact same running process!

### 3.6. Deploy & Environment Templates (`deploy/`)
- Update `.env.lan.example` / add optional `hybrid` notes or `.env.hybrid.example` documenting `APP_NETWORK_MODE=hybrid`, `PUBLIC_BASE_URL`, `ALLOWED_ORIGINS`, `TRUSTED_PROXIES`, `LAN_HOST_IP`, and `JWT_SECRET`.
- Update `deploy/proxy/nginx.lan.conf` with `$http_x_forwarded_proto` fallback map so upstream host TLS proxies do not lose `https` scheme.

---

## 4. Verification Plan
1. **Unit & Integration Tests (Backend Go `-race`):**
   - `httpx`: right-to-left `X-Forwarded-For` stripping with spoofed headers, `TRUSTED_PROXIES`, `IsPrivateLANIP` for IPv4/IPv6/IPv4-mapped IPv6, and per-request `Secure` cookie evaluation.
   - `config`: `hybrid` validation (`JWT_SECRET` length when `PUBLIC_BASE_URL` set, invalid `TRUSTED_PROXIES` rejected), `COOKIE_SECURE=auto`.
   - `ratelimit`: `hybrid` applies LAN threshold to private IPs and strict Public threshold to WAN IPs.
   - `admin` & `contracts`: `AccessPolicy.allow_wan_rooms` backwards compatibility when absent in legacy JSONB, persisted toggle audit.
   - `room`: create `lan` vs `public`, reject `public` when `!allow_wan_rooms` or `!wanEnabled`, reject WAN client creating/toggling `lan` room, filter `GET /rooms` pagination accurately by WAN vs LAN IP, enforce `ERR_ROOM_LAN_ONLY` across `GetRoom`, `JoinRoom`, `SubmitAnswer`, `ManageTeams`, `LeaveRoom`, `GetResult`, and `/ws` upgrade, and verify `NetworkJoinInfo` emits `publicJoinUrl` vs `lanJoinUrl`.
2. **Frontend Tests (`vitest` & `vue-tsc --noEmit && vite build`):**
   - `AccessPolicyPanel`, `HostRoomModal`, `RoomLobbyPanel` (QR switching WAN/LAN + host toggle), `RoomDirectoryView` badges, and `systemStore` mapping.
3. **OpenAPI & Docker LAN/WAN Simulation Verification:**
   - Sync `backend/api/openapi.yaml` (`ERR_ROOM_LAN_ONLY`, `ERR_ROOM_WAN_DISABLED`, `ERR_ROOM_HAS_WAN_MEMBERS`, `allow_wan_rooms`, `NetworkInfo` / `RoomNetworkJoinInfo` fields, `hybrid` runtime docs).
   - Additional backend unit/integration coverage for `1b` (`public -> lan` rejected `409 ERR_ROOM_HAS_WAN_MEMBERS` while active WAN member or WAN `/ws` client present, succeeds once kicked) and `2` (`allow_wan_rooms = false` blocks new `public` rooms & `lan -> public` upgrades while existing `public` rooms keep running for WAN clients).
   - Rebuild Docker via `./scripts/start-lan.sh` / test simulated `X-Forwarded-For` WAN request vs LAN request cleanly.

---

## 5. Summary of Builder Calls
1. **Strict `APP_NETWORK_MODE=lan` vs `hybrid` separation:** `lan` always keeps `wanEnabled = false`; mixed LAN + WAN hosting explicitly requires `APP_NETWORK_MODE=hybrid` so `JWT_SECRET`, `ALLOWED_ORIGINS`, per-request `Secure` cookies, and hybrid IP rate limiting always activate together.
2. **Default `TRUSTED_PROXIES` across all modes (`lan`, `hybrid`, `public`):** defaults to `127.0.0.0/8,::1/128,172.16.0.0/12` so Docker `proxy-lan` Nginx, `proxy-public` Caddy, and local tunnels strip cleanly without treating client Wi-Fi (`192.168.*`, `10.*`) headers as trusted.
3. **Strict `APP_NETWORK_MODE=public` behavior:** rejects `networkMode: "lan"` (`400 ERR_VALIDATION`) because LAN origins are disabled, while still honoring Admin `allow_wan_rooms = false` (`403 ERR_ROOM_WAN_DISABLED`).
4. **Backward-compatible `allow_wan_rooms` JSONB hydration:** missing key in legacy Postgres/Redis `access_policy` payloads hydrates as `true` until explicitly changed in `/admin`.
5. **Per-request `COOKIE_SECURE=auto` in `hybrid`:** `Secure` cookie flag toggles per request (`HTTPS` WAN -> `true`, plain HTTP LAN -> `false`) so LAN browsers never silently drop cookies.

