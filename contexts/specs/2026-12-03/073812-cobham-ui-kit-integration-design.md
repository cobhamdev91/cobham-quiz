# Cobham UI Kit Integration (`@cobham/ui-core` + `@cobham/ui-vue`) — Design Specification

> **Date:** 2026-12-03
> **Target Repository:** `cobham-quiz` (`frontend/`, `frontend/Dockerfile`, `.github/workflows/ci.yml`)
> **Local Package Source:** `../cobham-ui-kit/release/` (`@cobham/ui-core@0.1.0`, `@cobham/ui-vue@0.1.0`)

---

## 1. Intent & Why

`cobham-quiz` currently maintains a standalone design-system stylesheet (`frontend/src/shared/styles/cyber-theme.css`, 275 lines) and six custom UI wrapper/icon components (`CyberModal.vue`, `CyberConfirmModal.vue`, `CyberEmptyState.vue`, `CyberSkeleton.vue`, `PixelIcon.vue`, `pixelIcons.ts`) using custom `--cb-px-*` CSS variables and manual `.cb-*` rules.

Inspecting `cyber-theme.css` against the shared ecosystem design system (`cobham-ui-kit`) reveals three concrete problems:
1. **Chromium Blink Performance Hazards:** `cyber-theme.css` still defines `::-webkit-scrollbar*` pseudo-elements (breaking threaded compositor scrolling) and `*, *::before, *::after` inside `@media (prefers-reduced-motion: reduce)` (forcing full-tree style invalidation), both of which `@cobham/ui-core` explicitly eliminates (`scrollbar-width: thin`, targeted `.cb-*` motion selectors, `contain: layout style paint`, and `perf="full | balanced | lite"`).
2. **Duplicated UI Primitives & Drift:** Modal focus/stack layering, confirmation dialogs, pixel sprites (`controller`, `star`, `coin`, `heart`, `trophy`, `scroll`, `shield`, `book`, `bolt`, `sound-on`, `sound-off`, `cursor`), alerts, badges, buttons, skeletons, empty states, progress bars, tabs, and form controls are hand-maintained in `cobham-quiz` rather than sourced from `@cobham/ui-vue` and `@cobham/ui-core`.
3. **Single-Theme Lock-in:** `--cb-px-*` tokens hardcode only `cyber-dark`, whereas `@cobham/ui-core` + `CobhamUiProvider` natively support live switching across all 4 `pixel` presets (`cyber-dark`, `cyber-light`, `gba-cream`, `retro-studio`) with verified WCAG AA contrast ratios and `full | balanced | lite` performance tiers.

Because `@cobham/ui-core` and `@cobham/ui-vue` are currently distributed as local release tarballs (`../cobham-ui-kit/release/*.tgz`) rather than published to public npmjs, `cobham-quiz` must vendor those compiled tarballs cleanly inside `frontend/vendor/packages/` with SHA-256 lock verification so local dev (`bun install`), Docker builds (`frontend/Dockerfile`), and GitHub Actions CI (`.github/workflows/ci.yml`) work 100% offline and deterministically.

---

## 2. Goals, Non-Goals & Anti-Goals

### Goals
1. **Deterministic Local Package Vendoring (`frontend/vendor/` + `frontend/scripts/sync-ui-kit.mjs`):**
   - Copy `cobham-ui-core-0.1.0.tgz` and `cobham-ui-vue-0.1.0.tgz` from `../cobham-ui-kit/release/` (verifying against `release/SHA256SUMS`) into `frontend/vendor/packages/`.
   - Record version, source git commit, SHA-256, and byte lengths in `frontend/vendor/cobham-ui-kit.lock.json`.
   - Support `--verify` offline (zero dependency on `../cobham-ui-kit` at CI/Docker runtime) and wire `bun run verify:ui-kit` into `.github/workflows/ci.yml`.
   - Reference `file:./vendor/packages/cobham-ui-core-0.1.0.tgz` and `file:./vendor/packages/cobham-ui-vue-0.1.0.tgz` in `frontend/package.json` with `overrides` for `@cobham/ui-core`, regenerate `frontend/bun.lock`, and update `frontend/Dockerfile` to `COPY vendor ./vendor` before `bun install --frozen-lockfile`.
2. **Native `@cobham/ui-core` Tokens, CSS Layer & FPS Guardrails:**
   - Replace `frontend/src/shared/styles/cyber-theme.css` with `@cobham/ui-vue/style.css`, `@cobham/ui-vue/tailwind-preset.css`, and `@cobham/ui-core/fonts.css` (keeping `@fontsource/be-vietnam-pro` weights 400/600/700/800 and `@fontsource/noto-sans` 400/700).
   - Keep only minimal quiz-domain CSS utilities in `frontend/src/shared/styles/quiz-theme.css` (specifically `.cb-cursor-blink` step animation and `.cb-qr-bg` / `.cb-qr-fg` high-contrast SVG fill rules).
   - Eliminate 100% of `--cb-px-*` variables across `frontend/src/` in favor of `@cobham/ui-core` `--cb-*` semantic tokens and Tailwind `cb-*` utilities (`bg-cb-panel`, `text-cb-text`, `border-cb-border`, etc.).
   - Enforce zero `::-webkit-scrollbar`, zero `*` inside `@media (prefers-reduced-motion: reduce)`, and zero `--cb-px-*` tokens in `frontend/scripts/lint-static.mjs --strict`.
3. **Native `@cobham/ui-vue` Component Adoption & Provider Runtime:**
   - Mount `<CobhamUiProvider default-kit="pixel" default-theme="cyber-dark" default-perf="balanced" :persist="true" storage-key="cobham-quiz-ui-theme" locale="vi">` in `App.vue`, and set default `data-cb-kit="pixel" data-cb-theme="cyber-dark" data-cb-perf="balanced"` attributes on `<html>` in `frontend/index.html` to eliminate FOUC and ensure standalone view mounts in unit tests resolve tokens immediately.
   - Delete redundant hand-rolled shared components (`CyberModal.vue`, `CyberConfirmModal.vue`, `CyberEmptyState.vue`, `CyberSkeleton.vue`, `PixelIcon.vue`, `pixelIcons.ts`) and migrate all callers natively to `@cobham/ui-vue` (`Modal`, `ConfirmModal`, `EmptyState`, `Skeleton`, `PixelIcon`, `Button`, `Badge`, `Alert`, `ProgressBar`, `Panel`, `Card`, `Tabs`, `Input`, `Textarea`, `Select`, `QrMatrixFrame`).
   - Add a compact Theme Preset selector (`cyber-dark`, `cyber-light`, `gba-cream`, `retro-studio`) in `AppShell.vue` backed by `useTheme()` from `@cobham/ui-vue`, localized in `shared/i18n/vi.ts`.
4. **Version Bump & Ecosystem Note:**
   - Bump `frontend/package.json` `"version"` from `"1.0.0"` to `"1.1.0"`.
   - Note: `cobham-quiz` is a Docker/web client-server application (Go + Postgres + Redis + MinIO + Nginx/Caddy) with no `cobham-app.json` or `cobham-releases` manifest; therefore no `cobham-hub` / `cobham-releases` binary manifest exists to update for `cobham-quiz`.

### Non-Goals
- Modifying Go backend APIs, database schema, OpenAPI contracts (`version: 4.0.0`), or Docker Compose topology.
- Packaging `cobham-quiz` as a Wails desktop app or registering a new entry in `cobham-releases`.
- Modifying `cobham-ui-kit` source code or rebuilding its release tarballs.

### Anti-Goals
- Keeping compatibility alias shims (`CyberModal.vue`, `CyberConfirmModal.vue`, `--cb-px-*` CSS variable aliases) that preserve parallel duplicate APIs.
- Using `v-html`, `window.confirm()`, raw `#hex` color literals in Vue templates, `::-webkit-scrollbar`, or `*` inside `prefers-reduced-motion`.
- Importing `../../cobham-ui-kit` directly by path in `package.json` (which breaks Docker and GitHub CI).

---

## 3. Constraints

- **Offline Reproducibility:** `bun install --frozen-lockfile`, `bun run verify:ui-kit`, `bun run lint:strict`, `bun run typecheck`, `NO_COLOR=1 CI=true bun run test`, `bun run build`, and `docker build ./frontend` must succeed without `../cobham-ui-kit` present and without fetching `@cobham/*` from npmjs.
- **Static Audit & Lint Rules (`AGENTS.md` + `lint-static.mjs`):**
  - ESLint (`--max-warnings=0`), `vue-tsc --noEmit`, `lint-static.mjs --strict` (zero `v-html`, zero `window.confirm`, zero raw hex literals in `<template>`, zero sibling `@/modules/*` imports, zero legacy `gba-*` CSS classes, zero `::-webkit-scrollbar`, zero `*` in `prefers-reduced-motion`, zero `--cb-px-*` tokens).
  - Every exported TypeScript function/type/constant carries JSDoc (`@param`, `@returns` or concise contract doc).
  - All user-visible copy lives in `frontend/src/shared/i18n/vi.ts`.
- **Behavioral & Route Parity:** All existing routes, auth/role guards, WebSocket room behavior, gameplay modes (`classic`, `practice`, `time_attack`, `survival`), 6 question types, Quiz Builder drag-and-drop (`sortablejs`), offline QR matrix generation (`QrMatrixSvg.vue` wrapping `QrMatrixFrame` or `@cobham/ui-core` tokens), and 5 layout shells (`AppShell`, `AuthShell`, `BuilderShell`, `GameplayShell`, `ErrorShell`) remain intact.

---

## 4. Approaches Considered

| Approach | Summary | Tradeoffs | Decision |
|---|---|---|---|
| **1. Native `@cobham/ui-core` + `@cobham/ui-vue` Integration with Vendored `.tgz` Archives** | Vendor release `.tgz` files in `frontend/vendor/packages/` via `sync-ui-kit.mjs`; replace `cyber-theme.css` and custom wrappers with `@cobham/ui-vue` components + `--cb-*` tokens; update tests to native `@cobham/ui-vue` selectors. | Requires touching all `.vue` templates and updating test selectors coupled to removed internal wrapper `data-testid`s (`confirm-modal-submit` → `cb-confirm-ok`, etc.). Delivers 100% SSOT, 4 theme presets, FPS safety, and offline Docker/CI parity. | **Selected (Approach 1)** |
| **2. Thin Wrapper / CSS Alias Layer** | Keep `CyberModal.vue`, `CyberConfirmModal.vue`, `cyber-theme.css` `--cb-px-*` aliases pointing at `--cb-*`. | Leaves duplicate wrappers and two parallel styling dialects in the codebase; violates SSOT and native implementation goal. | Rejected |
| **3. Direct `file:../../cobham-ui-kit` Dependency** | Point `package.json` directly at sibling checkout. | Breaks `frontend/Dockerfile` (`context: ./frontend`) and GitHub Actions CI checkouts. | Rejected |

---

## 5. Architecture & Component Migration Design

### 5.1. Vendoring & Build Pipeline
- **`frontend/scripts/sync-ui-kit.mjs`:**
  - Resolves `COBHAM_UI_KIT_DIR` or `../../cobham-ui-kit` / `../../../cobham-ui-kit`.
  - Copies `release/cobham-ui-core-0.1.0.tgz` and `release/cobham-ui-vue-0.1.0.tgz` into `frontend/vendor/packages/`, validating against `release/SHA256SUMS`.
  - Writes `frontend/vendor/cobham-ui-kit.lock.json` (`version`, `sourceCommit`, `artifacts.coreTarball`, `artifacts.vueTarball` with `file`, `sha256`, `byteLength`).
  - With `--verify`: checks `frontend/vendor/cobham-ui-kit.lock.json` and both vendored `.tgz` hashes offline; if `node_modules/@cobham/ui-core/package.json` and `node_modules/@cobham/ui-vue/package.json` exist, verifies their versions match `lock.version`.
- **`frontend/package.json`:**
  - `version`: `"1.1.0"`
  - `dependencies`: `"@cobham/ui-core": "file:./vendor/packages/cobham-ui-core-0.1.0.tgz"`, `"@cobham/ui-vue": "file:./vendor/packages/cobham-ui-vue-0.1.0.tgz"`
  - `overrides`: `{ "@cobham/ui-core": "file:./vendor/packages/cobham-ui-core-0.1.0.tgz" }`
  - `scripts`: add `"sync:ui-kit": "node scripts/sync-ui-kit.mjs"`, `"verify:ui-kit": "node scripts/sync-ui-kit.mjs --verify"`.
- **`frontend/Dockerfile` & `.github/workflows/ci.yml`:**
  - `Dockerfile` copies `package.json bun.lock* ./` and `vendor ./vendor`, then runs `bun install --frozen-lockfile`.
  - `ci.yml` runs `bun run verify:ui-kit` before `bun run lint:strict`.

### 5.2. CSS Tokens, Typography & FPS Guardrails
- **`frontend/index.html`:** Set `data-cb-kit="pixel" data-cb-theme="cyber-dark" data-cb-perf="balanced"` on `<html>`.
- **`frontend/src/style.css`:**
  - Keep self-hosted font imports (`@fontsource/be-vietnam-pro/{400,600,700,800}.css`, `@fontsource/noto-sans/{400,700}.css`) and `@cobham/ui-core/fonts.css` removed/deduplicated cleanly (since `be-vietnam-pro` 400/600/700/800 + `noto-sans` already cover `@cobham/ui-core/fonts.css` weights 400/500/600/700 — include `@fontsource/be-vietnam-pro/500.css` or import `@cobham/ui-core/fonts.css` + `800.css` + `noto-sans`!).
  - Import `@import "tailwindcss";`, `@import "@cobham/ui-vue/style.css";`, `@import "@cobham/ui-vue/tailwind-preset.css";`, and `@import "./shared/styles/quiz-theme.css";`.
  - Keep `@theme` `--font-sans` & `--font-mono` mapped to `var(--cb-font-sans)` & `var(--cb-font-mono)` and `@layer base` styling `html, body, #app` using `var(--cb-bg-deep)`, `var(--cb-text)`, `var(--cb-font-sans)`.
- **`frontend/src/shared/styles/quiz-theme.css` (replaces `cyber-theme.css`):**
  - Contains ONLY `@keyframes cb-cursor-step` + `.cb-cursor-blink` and `.cb-qr-bg` / `.cb-qr-fg` rules (no `::-webkit-scrollbar`, no `*` reduced-motion, no duplicated `.cb-panel`/`.cb-btn`/`.cb-badge`/`.cb-input`/`.cb-select`/`.cb-textarea`/`.cb-tab`/`.cb-alert*`/`.cb-progress-*`).
  - Also map `.cb-hud` -> `.cb-mono` (or migrate every `.cb-hud` usage directly to `.cb-mono`!). Migrating `.cb-hud` → `.cb-mono` natively leaves zero legacy `cyber-theme.css` classes!
- **Semantic Token & Class Migration (`frontend/src/`):**
  - `--cb-px-bg-deep` → `--cb-bg-deep`
  - `--cb-px-bg-panel` → `--cb-bg-panel`
  - `--cb-px-bg-header` → `--cb-bg-header`
  - `--cb-px-bg-card` → `--cb-bg-card`
  - `--cb-px-bg-hover` → `--cb-bg-hover`
  - `--cb-px-bg-active` → `--cb-bg-active`
  - `--cb-px-bg-muted` → `--cb-bg-deep`
  - `--cb-px-border-steel` / `--cb-px-border-hi` / `--cb-px-steel-hi` / `--cb-px-border-lo` → `--cb-border-steel` / `--cb-border-hi` / `--cb-border-lo`
  - `--cb-px-emerald*` → `--cb-primary-fg` / `--cb-primary-border` / `--cb-primary-bg`
  - `--cb-px-cyan*` → `--cb-info-fg` / `--cb-info-border` / `--cb-info-bg`
  - `--cb-px-amber*` / `--cb-px-orange` → `--cb-warn-fg` / `--cb-warn-border` / `--cb-warn-bg`
  - `--cb-px-crimson*` → `--cb-danger-fg` / `--cb-danger-border` / `--cb-danger-bg`
  - `--cb-px-text` / `--cb-px-muted` / `--cb-px-dim` → `--cb-text` / `--cb-muted` / `--cb-dim`
  - `.cb-bg-grid` → `.cb-stage`
  - `.cb-panel-muted` → `.cb-panel-recessed`
  - `.cb-hud` → `.cb-mono`
  - `.cb-btn-cyan` → `.cb-btn-info` (or `<Button variant="info">`)
  - `.cb-btn-amber` → `.cb-btn-warn` (or `<Button variant="warn">`)
  - `.cb-badge-emerald` → `.cb-badge-primary` (or `<Badge variant="primary">`)
  - `.cb-badge-cyan` → `.cb-badge-info` (or `<Badge variant="info">`)
  - `.cb-badge-amber` → `.cb-badge-warn` (or `<Badge variant="warn">`)
  - `.cb-badge-crimson` → `.cb-badge-danger` (or `<Badge variant="danger">`)
  - `.cb-alert-error` → `.cb-alert .cb-alert-danger` (or `<Alert tone="danger">`)
  - `.cb-alert-warn` → `.cb-alert .cb-alert-warn` (or `<Alert tone="warn">`)
  - `.cb-alert-success` → `.cb-alert .cb-alert-success` (or `<Alert tone="success">`)
  - Scroll containers (`overflow-y-auto` / `overflow-auto`) add `.cb-scroll` for compositor-friendly thin scrollbars across all 4 presets.

### 5.3. Native `@cobham/ui-vue` Component Mapping & Provider Setup
- **`App.vue` + `shared/constants/theme.ts`:**
  - `shared/constants/theme.ts`: exports `QUIZ_THEME_OPTIONS` (`cyber-dark`, `cyber-light`, `gba-cream`, `retro-studio` mapped from `PIXEL_THEME_PRESETS`) and i18n label keys (`theme.preset.cyberDark`, `theme.preset.cyberLight`, `theme.preset.gbaCream`, `theme.preset.retroStudio`) so `'gba-cream'` stays cleanly in `.ts` constants while `lint-static.mjs` checks legacy GBA CSS classes.
  - `App.vue` wraps `<component :is="activeShell"><RouterView /></component>` inside `<CobhamUiProvider default-kit="pixel" default-theme="cyber-dark" default-perf="balanced" :persist="true" storage-key="cobham-quiz-ui-theme" locale="vi">`.
  - Note on `CobhamUiProvider` in unit tests: Views mounted individually in tests (`HomeView`, `AdminDashboardView`, `QuizBuilderView`, `RoomLobbyPlayView`, etc.) do not always mount `App.vue`. Because `index.html` / `:where(...)` tokens work on `document.documentElement`, and `@cobham/ui-vue` components read `inject(I18N_CTX_KEY, null)` / `inject(PERF_CTX_KEY, null)` safely with defaults (`useCobhamI18n` falls back to `DEFAULT_MESSAGES_VI` and `usePerf` falls back to `'inherit'`/`'balanced'`), standalone view mounts continue working cleanly. (We will verify this explicitly across all 31 test suites!)
- **Shared Components (`frontend/src/shared/components/`):**
  - **Delete:** `CyberModal.vue`, `CyberConfirmModal.vue`, `CyberEmptyState.vue`, `CyberSkeleton.vue`, `PixelIcon.vue`, `pixelIcons.ts`, `PixelIcon.spec.ts`, `CyberModal.spec.ts`.
  - **Migrate to `@cobham/ui-vue`:**
    - `Modal`: Used in `HostRoomModal.vue`, `QuizImportExportModal.vue`, `QuizPreviewModal.vue`, `UserManagementPanel.vue`, `RoomLobbyPanel.vue` (`:open`, `:title`, `:description`, `:size="'sm'|'md'|'lg'|'xl'"`, `#footer`).
    - `ConfirmModal`: Used in `LibraryView.vue`, `QuizBuilderView.vue`, `GameSessionView.vue`, `RoomLobbyPanel.vue`, `CategoryManagerPanel.vue`, `UserManagementPanel.vue` (`:open`, `:title`, `:message`, `:confirm-label`, `:cancel-label`, `:loading`, `:danger`, `@confirm`, `@update:open`).
    - `EmptyState`: Used in `HomeView.vue`, `ExploreView.vue`, `LibraryView.vue`, `QuizDetailView.vue`, `GameHistoryView.vue`, `RoomDirectoryView.vue` (note `subtitle` → `description`, `:icon` uses `@cobham/ui-core` sprite names).
    - `Skeleton`: Used directly (or wrapped in a tiny local layout skeleton block if multi-row) in `HomeView.vue`, `ExploreView.vue`, `LibraryView.vue`, `QuizDetailView.vue`, `PlaySetupView.vue`, `GameSessionView.vue`, `GameResultView.vue`, `RoomDirectoryView.vue`, `RoomLobbyPlayView.vue`.
    - `PixelIcon`: Imported from `@cobham/ui-vue` with numeric `:size="16" | 24 | 32"` (replacing `size="sm" | "md" | "lg"`).
    - `Button`, `Badge`, `Alert`, `ProgressBar`, `Input`, `Textarea`, `Panel`, `Card`, `StatCard`: Adopted across `shared/layouts/*`, `shared/components/QuizCard.vue`, `shared/components/game/*`, and all feature modules (`auth`, `dashboard`, `quiz`, `game`, `room`, `admin`).
    - `QrMatrixSvg.vue`: Keeps `encodeQrMatrix()` from `shared/qr/qrEncoder.ts` and stays declarative crispEdges SVG; uses high-contrast `.cb-qr-bg` (`#ffffff`) and `.cb-qr-fg` (`#080d17`) for reliable physical phone camera scanning regardless of light/dark theme preset (wrapped in `.cb-qr-frame` border styling).
    - **Builder Call #1 — Form `<select>` and `<input type="checkbox">` / `<input type="radio">` Semantics:**
      Keep native semantic `<select class="cb-select">`, `<input type="checkbox">`, and `<input type="radio">` where `<label for="...">`, `name="..."`, or native form submission/accessibility semantics are already wired (`AccessPolicyPanel`, `UserManagementPanel`, `QuestionEditorForm`, `QuestionSettingsPanel`, `HostRoomModal`, `ExploreView`, `ShortAnswerEditor`, `TrueFalseEditor`, `ChoiceOptionsEditor`), styled natively by `@cobham/ui-core`'s `.cb-select` and semantic `--cb-*` tokens (`accent-[var(--cb-info-border)]`). Use `@cobham/ui-vue`'s `<Select>` for the new Theme Preset switcher in `AppShell.vue` (via `useTheme()`), `<Input>` for text/password/number/email inputs, `<Textarea>` for multi-line inputs, `<Button>` for action buttons, `<Badge>` for status/count badges, `<Alert>` for banners/alerts, `<ProgressBar>` for quiz preview & HUD progress bars, and `<Tabs>` (or `@cobham/ui-core` `.cb-tab` where custom router/SFX hooks wrap triggers) cleanly.
    - **Builder Call #2 — Soft vs Solid Arcade Buttons:**
      Map `cb-btn-primary` / `cb-btn-cyan` / `cb-btn-amber` / `cb-btn-danger` to `<Button variant="primary | info | warn | danger">` (or `-soft` where subtle tint is desired, e.g. inactive/selected option tiles) — keeping WCAG AA contrast across all 4 `pixel` theme presets.
    - **Builder Call #3 — `AppShell.vue` Theme Switcher & `useTheme()` Safety:**
      `AppShell.vue` exposes a compact Theme Preset selector (`data-testid="theme-preset-select"`) when `THEME_CTX_KEY` is provided by `CobhamUiProvider` (safely injecting `THEME_CTX_KEY` with `null` fallback so tests that mount `AppShell` standalone without `CobhamUiProvider` never throw!).

### 5.4. Lint Guardrails (`frontend/scripts/lint-static.mjs`)
- Update `lint-static.mjs` to:
  1. Check legacy GBA CSS class names (`/\bgba-(?:btn|panel|card|badge|tag|input|select|dialog|modal|alert|tab|grid|paper|ink|wood)\b/`) in `.vue` files.
  2. Enforce zero `::-webkit-scrollbar` in `.css` / `.vue` files under `src/`.
  3. Enforce zero wildcard `*` rules inside `@media (prefers-reduced-motion: reduce)` in `.css` / `.vue` files under `src/`.
  4. Enforce zero legacy `--cb-px-` custom properties anywhere in `src/`.

### 5.5. Verification Strategy
- New unit/integration test file `frontend/src/shared/uiKitIntegration.spec.ts` verifying:
  - `CobhamUiProvider` mounts and switches all 4 presets (`cyber-dark`, `cyber-light`, `gba-cream`, `retro-studio`) and persists to `localStorage`.
  - `@cobham/ui-vue` `PixelIcon`, `Modal`, `ConfirmModal`, `EmptyState`, `Skeleton`, `Button`, `Badge`, `Alert`, `ProgressBar` render with expected DOM semantics and `--cb-*` styling.
  - Static CSS/source check confirming zero `::-webkit-scrollbar`, zero `*` in `prefers-reduced-motion`, and zero `--cb-px-*` tokens across `src/`.
- Update existing `.spec.ts` test files where selectors targeted removed wrapper internals (`data-testid="confirm-modal-submit"` → `data-testid="cb-confirm-ok"`, `data-testid="confirm-modal-cancel"` → `data-testid="cb-confirm-cancel"`, `data-testid="modal-close"` → `button[aria-label="Đóng"]`, `.cb-panel-muted` → `.cb-panel-recessed`, `.cb-badge-crimson` → `.cb-badge-danger`, etc.).
- Run full verification after final edits:
  - `bun install --frozen-lockfile`
  - `bun run verify:ui-kit`
  - `bun run lint:strict`
  - `bun run typecheck`
  - `NO_COLOR=1 CI=true bun run test`
  - `bun run build`
  - `backend/`: `gofmt`, `go vet ./...`, `go test -count=1 ./...`
  - Build `frontend/Dockerfile` check (`docker build` if Docker daemon available, or inspect Dockerfile parity).

