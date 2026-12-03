# Cobham UI Kit Integration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans (Native execution chosen by user) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Migrate `cobham-quiz/frontend` natively onto local vendored `@cobham/ui-core@0.1.0` and `@cobham/ui-vue@0.1.0` packages from `../cobham-ui-kit`, eliminating duplicated wrappers and Blink FPS hazards while enabling 4-preset theming (`cyber-dark`, `cyber-light`, `gba-cream`, `retro-studio`), bumping `frontend/package.json` to `1.1.0`, and keeping Docker/CI 100% offline-reproducible.

**Architecture:** Vendor `cobham-ui-core-0.1.0.tgz` and `cobham-ui-vue-0.1.0.tgz` into `frontend/vendor/packages/` with SHA-256 lock verification (`frontend/scripts/sync-ui-kit.mjs`). Wrap `App.vue` in `<CobhamUiProvider>` and replace `cyber-theme.css` + custom wrappers (`CyberModal`, `CyberConfirmModal`, `CyberEmptyState`, `CyberSkeleton`, `PixelIcon`) natively with `@cobham/ui-vue` components and `--cb-*` semantic tokens across all layouts and feature modules.

**Tech Stack:** Bun `1.4.2`, Vite `6`, Vue `3.5`, TypeScript `5.8+`, Tailwind CSS v4 (`@tailwindcss/vite`), `@cobham/ui-core@0.1.0`, `@cobham/ui-vue@0.1.0`, `reka-ui`, `lucide-vue-next`, `sortablejs`, Vitest + `@vue/test-utils` + `happy-dom`, ESLint `10`.

**Spec:** [contexts/specs/2026-12-03/073812-cobham-ui-kit-integration-design.md](contexts/specs/2026-12-03/073812-cobham-ui-kit-integration-design.md)

## Global Constraints

- Work exclusively inside `.worktrees/feat-cobham-ui-kit` on branch `feat/cobham-ui-kit-integration`.
- Vendor `.tgz` archives from `../cobham-ui-kit/release/` into `frontend/vendor/packages/` and verify via `frontend/vendor/cobham-ui-kit.lock.json` (`bun run verify:ui-kit`); never import `../../cobham-ui-kit` by relative path in `package.json`.
- `bun install --frozen-lockfile`, `bun run verify:ui-kit`, `bun run lint:strict`, `bun run typecheck`, `NO_COLOR=1 CI=true bun run test`, and `bun run build` must run cleanly offline without `../cobham-ui-kit` present at build/CI time.
- Zero `::-webkit-scrollbar` anywhere in `frontend/src/`.
- Zero universal `*` selector inside `@media (prefers-reduced-motion: reduce)` anywhere in `frontend/src/`.
- Zero `--cb-px-*` variables remaining in `frontend/src/` after Task 7 cleanup; zero `v-html`, zero `window.confirm()`, zero raw `#hex` literals in `<template>`, zero sibling `@/modules/*` imports, zero legacy `gba-*` CSS class names.
- All user-visible copy must live in `frontend/src/shared/i18n/vi.ts`; all exported TypeScript symbols/functions must carry JSDoc comments (`AGENTS.md` §7).
- `frontend/package.json` `"version"` bumped `1.0.0` → `1.1.0`.

## Review Focus

- **Tampered or missing vendored tarball / lock mismatch:** `frontend/scripts/sync-ui-kit.mjs --verify` must fail with a non-zero exit code when a tarball is altered, missing, or out of sync with `node_modules/@cobham/ui-*` (pinned in Task 1).
- **Standalone component mount without `<CobhamUiProvider>`:** Views and `AppShell` mounted directly in Vitest without `App.vue` must safely handle absent `THEME_CTX_KEY` (`inject(THEME_CTX_KEY, null)`) without throwing (pinned in Task 2).
- **Theme preset switching & corrupted `localStorage`:** Switching across `cyber-dark`, `cyber-light`, `gba-cream`, `retro-studio` updates `data-cb-theme` and recovers cleanly if `localStorage` holds invalid JSON or an unknown preset ID (pinned in Task 2 & Task 7).
- **QR code high contrast across all theme presets:** `QrMatrixSvg` must retain `.cb-qr-bg` (`#ffffff`) and `.cb-qr-fg` (`#080d17`) contrast even under dark or cream presets (pinned in Task 3 & Task 5).
- **Static CSS/FPS guardrail enforcement:** `lint-static.mjs --strict` must reject `::-webkit-scrollbar`, `*` inside `prefers-reduced-motion`, `--cb-px-*` tokens, and legacy `gba-*` classes across `frontend/src/` (pinned in Task 7).

---

### Task 1: Vendor Local `@cobham/ui-core` & `@cobham/ui-vue`, Bump Version `1.1.0`, Update Dockerfile & CI

**Files:**
- Create: `frontend/scripts/sync-ui-kit.mjs`
- Create: `frontend/scripts/__tests__/syncUiKit.spec.ts`
- Create: `frontend/vendor/packages/cobham-ui-core-0.1.0.tgz`
- Create: `frontend/vendor/packages/cobham-ui-vue-0.1.0.tgz`
- Create: `frontend/vendor/cobham-ui-kit.lock.json`
- Modify: `frontend/package.json`
- Modify: `frontend/bun.lock`
- Modify: `frontend/Dockerfile`
- Modify: `.github/workflows/ci.yml`

**Interfaces:**
- Consumes: `/home/cobhamap91/Projects/cobham-ui-kit/release/{cobham-ui-core-0.1.0.tgz,cobham-ui-vue-0.1.0.tgz,SHA256SUMS}`
- Produces:
  - `frontend/vendor/cobham-ui-kit.lock.json` (`{ version, sourceCommit, artifacts: { coreTarball, vueTarball } }`)
  - `frontend/scripts/sync-ui-kit.mjs` exporting `verifyVendored(repoRoot?: string): { version: string }` (or CLI `--verify` / sync mode)
  - `frontend/package.json` with `"version": "1.1.0"`, `@cobham/ui-core` & `@cobham/ui-vue` file dependencies + `overrides`, `"sync:ui-kit"`, `"verify:ui-kit"`.

- [ ] **Step 1: Write the failing test `frontend/scripts/__tests__/syncUiKit.spec.ts`**

Write Vitest unit tests creating an isolated temp fixture directory with valid tarballs + matching `cobham-ui-kit.lock.json` (asserting `verifyVendored(tmpDir)` passes) and tampered tarball bytes / mismatched lock SHA-256 (asserting `verifyVendored(tmpDir)` throws an integrity error).

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && NO_COLOR=1 CI=true bun run test -- scripts/__tests__/syncUiKit.spec.ts`
Expected: FAIL (`Cannot find module '../sync-ui-kit.mjs'`).

- [ ] **Step 3: Implement `frontend/scripts/sync-ui-kit.mjs`, run sync, update `package.json` (`1.1.0`) + `bun.lock`, `Dockerfile`, and `ci.yml`**

- Implement `frontend/scripts/sync-ui-kit.mjs` exporting `verifyVendored` and `syncFromSource` (only auto-executing CLI when invoked directly via `import.meta.url`), validating `SHA256SUMS` during sync, writing `vendor/cobham-ui-kit.lock.json`, and checking `node_modules/@cobham/ui-{core,vue}/package.json` version parity when present.
- Run `node scripts/sync-ui-kit.mjs` inside `frontend/`.
- Update `frontend/package.json`: `"version": "1.1.0"`, add `"@cobham/ui-core": "file:./vendor/packages/cobham-ui-core-0.1.0.tgz"`, `"@cobham/ui-vue": "file:./vendor/packages/cobham-ui-vue-0.1.0.tgz"`, `"overrides": { "@cobham/ui-core": "file:./vendor/packages/cobham-ui-core-0.1.0.tgz" }`, and `"sync:ui-kit"` / `"verify:ui-kit"` scripts.
- Run `bun install` and then `bun install --frozen-lockfile` inside `frontend/` to confirm zero registry lookups for `@cobham/*`.
- Update `frontend/Dockerfile` (`COPY vendor ./vendor` before `RUN bun install --frozen-lockfile`) and `.github/workflows/ci.yml` (add `bun run verify:ui-kit` before `bun run lint:strict`).

- [ ] **Step 4: Run verification tests**

Run: `cd frontend && bun run verify:ui-kit && NO_COLOR=1 CI=true bun run test -- scripts/__tests__/syncUiKit.spec.ts && bun run lint:strict && bun run typecheck`
Expected: PASS (exit 0; `syncUiKit.spec.ts` passes, `verify:ui-kit` prints verified v0.1.0).

- [ ] **Step 5: Commit**

```bash
git add frontend/vendor/ frontend/scripts/sync-ui-kit.mjs frontend/scripts/__tests__/syncUiKit.spec.ts frontend/package.json frontend/bun.lock frontend/Dockerfile .github/workflows/ci.yml
git commit -m "chore(frontend): vendor local cobham-ui-kit packages, bump v1.1.0, and wire CI/Docker verification"
```

---

### Task 2: Root `CobhamUiProvider`, Theme Constants, `style.css` & Layout Shells Migration

**Files:**
- Create: `frontend/src/shared/constants/theme.ts`
- Create: `frontend/src/shared/styles/quiz-theme.css`
- Modify: `frontend/index.html`
- Modify: `frontend/src/style.css`
- Modify: `frontend/src/App.vue`
- Modify: `frontend/src/shared/i18n/vi.ts`
- Modify: `frontend/src/shared/layouts/AppShell.vue`
- Modify: `frontend/src/shared/layouts/AuthShell.vue`
- Modify: `frontend/src/shared/layouts/BuilderShell.vue`
- Modify: `frontend/src/shared/layouts/ErrorShell.vue`
- Modify: `frontend/src/shared/layouts/GameplayShell.vue`
- Modify: `frontend/src/App.spec.ts`

**Interfaces:**
- Consumes: `@cobham/ui-vue` (`CobhamUiProvider`, `THEME_CTX_KEY`, `Button`, `Badge`, `Input`, `PixelIcon`, `Select`, `@cobham/ui-vue/style.css`, `@cobham/ui-vue/tailwind-preset.css`), `@cobham/ui-core` (`PIXEL_THEME_PRESETS`, `type ThemePresetId`)
- Produces:
  - `QUIZ_THEME_STORAGE_KEY`, `QUIZ_DEFAULT_KIT`, `QUIZ_DEFAULT_THEME`, `QUIZ_DEFAULT_PERF`, `QUIZ_THEME_OPTIONS`, `getThemePresetLabelKey()` in `shared/constants/theme.ts`
  - `theme.label` and `theme.preset.*` copy in `shared/i18n/vi.ts`
  - `.cb-cursor-blink` and `.cb-qr-bg`/`.cb-qr-fg` in `shared/styles/quiz-theme.css`

- [ ] **Step 1: Add failing test assertions in `frontend/src/App.spec.ts` for `CobhamUiProvider` & Theme Switcher**

Extend `App.spec.ts` to assert:
- Mounting `App` wraps router views with `CobhamUiProvider`, setting `data-cb-kit="pixel"`, `data-cb-theme="cyber-dark"`, `data-cb-perf="balanced"` on `document.documentElement`.
- `AppShell` renders `[data-testid="theme-preset-select"]`, and changing the theme preset updates `data-cb-theme` on `document.documentElement` and persists to `localStorage` (`cobham-quiz-ui-theme`).
- Corrupted JSON in `localStorage['cobham-quiz-ui-theme']` falls back safely to `cyber-dark` without throwing.
- Mounting `AppShell` standalone without `CobhamUiProvider` degrades gracefully without throwing.

- [ ] **Step 2: Run `App.spec.ts` to verify failure**

Run: `cd frontend && NO_COLOR=1 CI=true bun run test -- src/App.spec.ts`
Expected: FAIL (`theme-preset-select` and `data-cb-kit` attributes not set yet).

- [ ] **Step 3: Implement theme constants, `index.html`, `style.css`, `quiz-theme.css`, `App.vue`, i18n copy, and migrate all 5 layout shells**

- Update `frontend/index.html` `<html>` attributes (`data-cb-kit="pixel" data-cb-theme="cyber-dark" data-cb-perf="balanced"`).
- Create `shared/constants/theme.ts` exporting `QUIZ_THEME_STORAGE_KEY = 'cobham-quiz-ui-theme'`, `QUIZ_DEFAULT_KIT = 'pixel'`, `QUIZ_DEFAULT_THEME = 'cyber-dark'`, `QUIZ_DEFAULT_PERF = 'balanced'`, and `QUIZ_THEME_OPTIONS` mapped from `PIXEL_THEME_PRESETS` (with full JSDoc).
- Create `shared/styles/quiz-theme.css` containing `.cb-cursor-blink` + `.cb-qr-bg`/`.cb-qr-fg` (and temporary `.cb-hud { font-family: var(--cb-font-mono); font-variant-numeric: tabular-nums; }` until Task 7 cleans up any remaining `.cb-hud` references).
- Update `frontend/src/style.css` to import `@fontsource/be-vietnam-pro/{400,500,600,700,800}.css`, `@fontsource/noto-sans/{400,700}.css`, `@import "tailwindcss";`, `@import "@cobham/ui-vue/style.css";`, `@import "@cobham/ui-vue/tailwind-preset.css";`, `@import "./shared/styles/quiz-theme.css";`, and `@import "./shared/styles/cyber-theme.css";` (kept temporarily ONLY for un-migrated modules in Tasks 3–6 and removed in Task 7 — ensure `quiz-theme.css` / `@cobham/ui-vue/style.css` overrides take precedence cleanly, OR better: keep `cyber-theme.css` imported BEFORE `@cobham/ui-vue/style.css` so `@cobham/ui-vue` always wins!).
- Wrap `App.vue` in `<CobhamUiProvider :default-kit="QUIZ_DEFAULT_KIT" :default-theme="QUIZ_DEFAULT_THEME" :default-perf="QUIZ_DEFAULT_PERF" :persist="true" :storage-key="QUIZ_THEME_STORAGE_KEY" locale="vi">`.
- Migrate `AppShell.vue`, `AuthShell.vue`, `BuilderShell.vue`, `ErrorShell.vue`, `GameplayShell.vue` natively to `@cobham/ui-vue` (`PixelIcon`, `Button`, `Badge`, `Input`) and `--cb-*` tokens / `.cb-stage` / `.cb-scroll` / `.cb-panel-recessed` / `.cb-mono`, adding a compact Theme Preset `<Select>` in `AppShell.vue` when `THEME_CTX_KEY` is provided (safely using `inject(THEME_CTX_KEY, null)`). Note: preserve existing `App.spec.ts` `data-testid`s (`cyber-sidebar`, `sidebar-nav-scroll`, `mobile-bottom-nav`, `quick-join-input`, `quick-join-submit`, `sfx-toggle`, `gameplay-shell`, `auth-shell`, `builder-shell`, `error-shell`).

- [ ] **Step 4: Run tests, lint, typecheck**

Run: `cd frontend && bun run lint:strict && bun run typecheck && NO_COLOR=1 CI=true bun run test -- src/App.spec.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/index.html frontend/src/style.css frontend/src/App.vue frontend/src/App.spec.ts frontend/src/shared/constants/theme.ts frontend/src/shared/styles/quiz-theme.css frontend/src/shared/i18n/vi.ts frontend/src/shared/layouts/
git commit -m "feat(ui): wire CobhamUiProvider, theme preset switcher, and migrate 5 layout shells"
```

---

### Task 3: Migrate Shared Quiz Components (`QuizCard`, `QrMatrixSvg`, `HostRoomModal`, `game/*`, `question/*`)

**Files:**
- Modify: `frontend/src/shared/components/QuizCard.vue`
- Modify: `frontend/src/shared/components/QrMatrixSvg.vue`
- Modify: `frontend/src/shared/components/QrMatrixSvg.spec.ts`
- Modify: `frontend/src/shared/components/room/HostRoomModal.vue`
- Modify: `frontend/src/shared/components/game/AnswerRevealBox.vue`
- Modify: `frontend/src/shared/components/game/GameTimerBar.vue`
- Modify: `frontend/src/shared/components/game/ScoreDeltaBanner.vue`
- Modify: `frontend/src/shared/components/question/QuestionRenderer.vue`
- Modify: `frontend/src/shared/components/question/SingleChoiceRenderer.vue`
- Modify: `frontend/src/shared/components/question/MultipleChoiceRenderer.vue`
- Modify: `frontend/src/shared/components/question/TrueFalseRenderer.vue`
- Modify: `frontend/src/shared/components/question/ShortAnswerRenderer.vue`
- Modify: `frontend/src/shared/components/question/FillBlankRenderer.vue`
- Modify: `frontend/src/shared/components/question/MatchingRenderer.vue`
- Modify: `frontend/src/shared/components/question/QuestionRenderer.spec.ts`

**Interfaces:**
- Consumes: `@cobham/ui-vue` (`Card`, `Badge`, `Button`, `Alert`, `ProgressBar`, `Modal`, `PixelIcon`, `Input`, `Textarea`, `Panel`)
- Produces: Zero `--cb-px-*` variables or legacy `CyberModal`/`PixelIcon` imports in any shared component under `shared/components/{QuizCard,QrMatrixSvg,room/*,game/*,question/*}`.

- [ ] **Step 1: Update `QrMatrixSvg.spec.ts` and `QuestionRenderer.spec.ts` (if needed) to verify `@cobham/ui-vue` integration**

Verify `QrMatrixSvg` uses `.cb-qr-frame` / `var(--cb-border-steel)` + `.cb-qr-bg` / `.cb-qr-fg` (maintaining scan-safe high contrast across all themes), and `QuestionRenderer.spec.ts` asserts `PixelIcon` (`viewBox="0 0 16 16"`, `shape-rendering="crispEdges"`) and `--cb-*` tokens cleanly.

- [ ] **Step 2: Run targeted shared component tests to establish baseline**

Run: `cd frontend && NO_COLOR=1 CI=true bun run test -- src/shared/components/QrMatrixSvg.spec.ts src/shared/components/question/QuestionRenderer.spec.ts`
Expected: Baseline run observed before migrating components.

- [ ] **Step 3: Migrate shared components to native `@cobham/ui-vue` and `--cb-*` tokens**

- `QuizCard.vue`: Use `<Card interactive>`, `<Badge variant="info|primary|warn|neutral">`, `<Button variant="info|ghost" size="sm">`, `.cb-btn .cb-btn-primary` / `.cb-btn-secondary` on `<RouterLink>`, `.cb-mono`, `--cb-text` / `--cb-muted` / `--cb-border-steel`. Keep `sm:flex-row` for `layout === 'list'` so `ExploreDetailLibrary.spec.ts` list toggle passes.
- `QrMatrixSvg.vue`: Replace `border-[var(--cb-px-border-steel)]` with `border-[var(--cb-border-steel)]` and preserve `.cb-qr-bg` / `.cb-qr-fg` high-contrast SVG rects/path.
- `HostRoomModal.vue`: Replace `CyberModal` with `@cobham/ui-vue` `<Modal size="md" :open="open" ...>` (note footer slot or form actions), `<Alert tone="danger">`, `<Input>`, `<Button>`, and `--cb-*` tokens.
- `AnswerRevealBox.vue`, `ScoreDeltaBanner.vue`, `GameTimerBar.vue`: Replace `--cb-px-*` tokens, `cb-alert-*`, `cb-panel`, `cb-progress-*` with `@cobham/ui-vue` `<ProgressBar>`, `<Alert>`, `<Badge>`, `<PixelIcon>`, and `--cb-*` tokens (preserve `aria-valuenow` and `cb-progress-fill-danger` class behavior verified in `gameViews.spec.ts`).
- `QuestionRenderer.vue` & 6 question type renderers: Migrate `PixelIcon` imports to `@cobham/ui-vue` (`:size="16"`), `<Input>`, `<Badge>`, `--cb-*` semantic tokens (`--cb-info-border`, `--cb-info-bg`, `--cb-primary-*`, `--cb-danger-*`, `--cb-warn-*`, `--cb-border-steel`, `--cb-text`, `--cb-muted`), `.cb-mono`, `.cb-btn`.

- [ ] **Step 4: Run tests, lint, typecheck**

Run: `cd frontend && bun run lint:strict && bun run typecheck && NO_COLOR=1 CI=true bun run test -- src/shared/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/shared/
git commit -m "refactor(ui): migrate shared quiz, game, room modal, and question components to @cobham/ui-vue"
```

---

### Task 4: Migrate `auth` and `dashboard` Modules to `@cobham/ui-vue`

**Files:**
- Modify: `frontend/src/modules/auth/LoginView.vue`
- Modify: `frontend/src/modules/auth/RegisterView.vue`
- Modify: `frontend/src/modules/auth/GuestJoinView.vue`
- Modify: `frontend/src/modules/dashboard/HomeView.vue`
- Modify: `frontend/src/modules/dashboard/ExploreView.vue`
- Modify: `frontend/src/modules/dashboard/LibraryView.vue`
- Modify: `frontend/src/modules/dashboard/QuizDetailView.vue`
- Modify: `frontend/src/modules/dashboard/JoinGameView.vue`
- Modify: `frontend/src/modules/dashboard/NotFoundView.vue`
- Modify: `frontend/src/modules/dashboard/ExploreDetailLibrary.spec.ts`
- Modify: `frontend/src/modules/dashboard/HomeView.spec.ts`
- Modify: `frontend/src/modules/auth/*.spec.ts` (as needed)

**Interfaces:**
- Consumes: `@cobham/ui-vue` (`PixelIcon`, `EmptyState`, `Skeleton`, `ConfirmModal`, `Button`, `Badge`, `Alert`, `Card`, `Input`)
- Produces: Zero legacy `Cyber*` / `PixelIcon` local imports and zero `--cb-px-*` tokens in `modules/auth/` and `modules/dashboard/`.

- [ ] **Step 1: Update `ExploreDetailLibrary.spec.ts` for native `ConfirmModal` test-id (`cb-confirm-ok`)**

Update `ExploreDetailLibrary.spec.ts` line 183 (`confirm-modal-submit` → `cb-confirm-ok`) so TDD fails against `CyberConfirmModal` until `LibraryView.vue` migrates to `@cobham/ui-vue`'s `ConfirmModal`.

- [ ] **Step 2: Run `auth` and `dashboard` tests to verify red**

Run: `cd frontend && NO_COLOR=1 CI=true bun run test -- src/modules/dashboard/ExploreDetailLibrary.spec.ts`
Expected: FAIL (`Unable to find [data-testid="cb-confirm-ok"]`).

- [ ] **Step 3: Migrate `modules/auth/*` and `modules/dashboard/*` views**

- Replace `PixelIcon` imports with `@cobham/ui-vue` (`:size="16" | 24 | 32"`).
- Replace `CyberEmptyState` with `<EmptyState :title="..." :description="..." icon="...">`.
- Replace `CyberSkeleton` with `@cobham/ui-vue` `<Skeleton>` loading blocks inside `.cb-panel`.
- Replace `CyberConfirmModal` in `LibraryView.vue` with `<ConfirmModal :loading="deleting" danger ...>`.
- Replace `cb-btn-*`, `cb-badge-*`, `cb-alert-*`, `cb-panel-muted`, `cb-hud`, `--cb-px-*` with `<Button>`, `<Badge>`, `<Alert>`, `<Input>`, `.cb-panel-recessed`, `.cb-mono`, `--cb-*` tokens across all 9 views. Preserve `.cb-dialog` on hero/auth cards (`HomeView`, `LoginView`, `RegisterView`, `GuestJoinView`, `JoinGameView`, `LibraryView`, `QuizDetailView`) and `.cb-scroll` on scrollable lists.

- [ ] **Step 4: Run all `auth` & `dashboard` tests, lint, typecheck**

Run: `cd frontend && bun run lint:strict && bun run typecheck && NO_COLOR=1 CI=true bun run test -- src/modules/auth/ src/modules/dashboard/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/modules/auth/ frontend/src/modules/dashboard/
git commit -m "refactor(ui): migrate auth and dashboard modules to @cobham/ui-vue"
```

---

### Task 5: Migrate `game` and `room` Modules to `@cobham/ui-vue`

**Files:**
- Modify: `frontend/src/modules/game/PlaySetupView.vue`
- Modify: `frontend/src/modules/game/GameSessionView.vue`
- Modify: `frontend/src/modules/game/GameResultView.vue`
- Modify: `frontend/src/modules/game/GameHistoryView.vue`
- Modify: `frontend/src/modules/game/components/SessionHudBar.vue`
- Modify: `frontend/src/modules/game/components/SessionFreeSheetNav.vue`
- Modify: `frontend/src/modules/game/gameViews.spec.ts`
- Modify: `frontend/src/modules/room/RoomDirectoryView.vue`
- Modify: `frontend/src/modules/room/RoomLobbyPlayView.vue`
- Modify: `frontend/src/modules/room/components/RoomLobbyPanel.vue`
- Modify: `frontend/src/modules/room/components/MultiplayerArenaPanel.vue`
- Modify: `frontend/src/modules/room/components/RoomResultPanel.vue`
- Modify: `frontend/src/modules/room/roomViews.spec.ts`

**Interfaces:**
- Consumes: `@cobham/ui-vue` (`Modal`, `ConfirmModal`, `EmptyState`, `Skeleton`, `PixelIcon`, `Button`, `Badge`, `Alert`, `ProgressBar`, `Input`, `Card`, `Panel`)
- Produces: Zero legacy `Cyber*` / `PixelIcon` local imports and zero `--cb-px-*` tokens in `modules/game/` and `modules/room/`.

- [ ] **Step 1: Update `gameViews.spec.ts` and `roomViews.spec.ts` for native `@cobham/ui-vue` selectors (`cb-confirm-ok`, `.cb-badge-danger`)**

- In `gameViews.spec.ts`: update `[data-testid="confirm-modal-submit"]` → `[data-testid="cb-confirm-ok"]`.
- In `roomViews.spec.ts`: update `[data-testid="confirm-modal-submit"]` → `[data-testid="cb-confirm-ok"]` and `.cb-badge-crimson` → `.cb-badge-danger`.

- [ ] **Step 2: Run `gameViews.spec.ts` and `roomViews.spec.ts` to verify red**

Run: `cd frontend && NO_COLOR=1 CI=true bun run test -- src/modules/game/gameViews.spec.ts src/modules/room/roomViews.spec.ts`
Expected: FAIL on `cb-confirm-ok` and `.cb-badge-danger` assertions.

- [ ] **Step 3: Migrate `modules/game/*` and `modules/room/*` components and views**

- `GameSessionView.vue`: Replace `CyberConfirmModal` with `<ConfirmModal>`, `CyberSkeleton` with `<Skeleton>`, `PixelIcon` with `@cobham/ui-vue`, `--cb-px-*` with `--cb-*`, `cb-btn-*` / `cb-badge-*` / `cb-alert-*` / `cb-panel-muted` / `cb-hud` with native `@cobham/ui-vue` primitives.
- `PlaySetupView.vue`, `GameResultView.vue`, `GameHistoryView.vue`, `SessionHudBar.vue`, `SessionFreeSheetNav.vue`: Migrate to `<ProgressBar>`, `<EmptyState>`, `<Skeleton>`, `<PixelIcon>`, `<Button>`, `<Badge>`, `<Alert>`, `.cb-scroll`, `.cb-mono`, `--cb-*`.
- `RoomDirectoryView.vue`, `RoomLobbyPlayView.vue`, `RoomLobbyPanel.vue`, `MultiplayerArenaPanel.vue`, `RoomResultPanel.vue`: Migrate `CyberModal` → `<Modal size="sm">`, `CyberConfirmModal` → `<ConfirmModal>`, `CyberEmptyState` → `<EmptyState>`, `CyberSkeleton` → `<Skeleton>`, `PixelIcon` → `@cobham/ui-vue`, `<Badge variant="danger">` for eliminated badge (`.cb-badge-danger`), `.cb-scroll`, `.cb-mono`, `--cb-*`. Keep QR container background `bg-white` or `.cb-qr-bg` wrapper with `QrMatrixSvg` so phone cameras scan reliably under every theme preset.

- [ ] **Step 4: Run `game` & `room` tests, lint, typecheck**

Run: `cd frontend && bun run lint:strict && bun run typecheck && NO_COLOR=1 CI=true bun run test -- src/modules/game/ src/modules/room/ src/modules/dashboard/HistoryDualTab.spec.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/modules/game/ frontend/src/modules/room/
git commit -m "refactor(ui): migrate game and room modules to @cobham/ui-vue"
```

---

### Task 6: Migrate `quiz` Builder and `admin` Modules to `@cobham/ui-vue`

**Files:**
- Modify: `frontend/src/modules/quiz/QuizBuilderView.vue`
- Modify: `frontend/src/modules/quiz/QuestionListSidebar.vue`
- Modify: `frontend/src/modules/quiz/QuestionEditorForm.vue`
- Modify: `frontend/src/modules/quiz/TopicManagerPanel.vue`
- Modify: `frontend/src/modules/quiz/MediaUploader.vue`
- Modify: `frontend/src/modules/quiz/QuizImportExportModal.vue`
- Modify: `frontend/src/modules/quiz/QuizPreviewModal.vue`
- Modify: `frontend/src/modules/quiz/editors/{ChoiceOptionsEditor,FillBlankEditor,MatchingEditor,QuestionSettingsPanel,ShortAnswerEditor,TrueFalseEditor}.vue`
- Modify: `frontend/src/modules/quiz/{QuizBuilderView,QuizBuilderModals}.spec.ts`
- Modify: `frontend/src/modules/admin/AdminDashboardView.vue`
- Modify: `frontend/src/modules/admin/AccessPolicyPanel.vue`
- Modify: `frontend/src/modules/admin/CategoryManagerPanel.vue`
- Modify: `frontend/src/modules/admin/UserManagementPanel.vue`
- Modify: `frontend/src/modules/admin/AuditLogPanel.vue`
- Modify: `frontend/src/modules/admin/AdminDashboardView.spec.ts`

**Interfaces:**
- Consumes: `@cobham/ui-vue` (`Modal`, `ConfirmModal`, `PixelIcon`, `Button`, `Badge`, `Alert`, `ProgressBar`, `Input`, `Textarea`, `Skeleton`)
- Produces: Zero legacy `Cyber*` / `PixelIcon` local imports and zero `--cb-px-*` tokens in `modules/quiz/` and `modules/admin/`.

- [ ] **Step 1: Update `QuizBuilderView.spec.ts` and `AdminDashboardView.spec.ts` for native `@cobham/ui-vue` selectors**

- `QuizBuilderView.spec.ts`: `[data-testid="confirm-modal-submit"]` → `[data-testid="cb-confirm-ok"]`, `[data-testid="confirm-modal-cancel"]` → `[data-testid="cb-confirm-cancel"]`.
- `AdminDashboardView.spec.ts`: `[data-testid="modal-close"]` → `button[aria-label="Đóng"]` (matching `@cobham/ui-vue` `Modal`), `.cb-panel-muted` → `.cb-panel-recessed`, `[data-testid="confirm-modal-submit"]` (if used) → `[data-testid="cb-confirm-ok"]`.

- [ ] **Step 2: Run `quiz` & `admin` tests to verify red**

Run: `cd frontend && NO_COLOR=1 CI=true bun run test -- src/modules/quiz/QuizBuilderView.spec.ts src/modules/admin/AdminDashboardView.spec.ts`
Expected: FAIL on updated `@cobham/ui-vue` selectors.

- [ ] **Step 3: Migrate `modules/quiz/*` and `modules/admin/*` components**

- Migrate all `CyberModal` → `<Modal :size="...">`, `CyberConfirmModal` → `<ConfirmModal :loading="...">`, `PixelIcon` → `@cobham/ui-vue`, `QuizPreviewModal` progress bar → `@cobham/ui-vue` `<ProgressBar>` (keeping `data-test="preview-progress"` on the fill or wrapper? Wait: inspect `QuizBuilderModals.spec.ts` lines 263-279! `QuizBuilderModals.spec.ts` checks `wrapper.get('[role="progressbar"]')` attributes AND `wrapper.get('[data-test="preview-progress"]').attributes('style')` containing `'50%'`! In `@cobham/ui-vue` `ProgressBar.vue`, the outer wrapper renders `role="progressbar"` and inner fill renders `:style="{ width: percentage + '%' }"` WITHOUT `data-test="preview-progress"`! So for `QuizPreviewModal.vue` either pass `:value` to `<ProgressBar>` + update `QuizBuilderModals.spec.ts` to assert `[role="progressbar"]` + `.cb-progress-fill` style `'50%'`! Updating `QuizBuilderModals.spec.ts` to match `@cobham/ui-vue`'s native `<ProgressBar>` `.cb-progress-fill` is clean and native!).
- Migrate `modules/admin/*` (`AdminDashboardView`, `AccessPolicyPanel`, `CategoryManagerPanel`, `UserManagementPanel`, `AuditLogPanel`) to `<Modal>`, `<ConfirmModal>`, `<Button>`, `<Badge>`, `<Alert>`, `<Input>`, `.cb-panel-recessed`, `.cb-scroll`, `.cb-mono`, `--cb-*` tokens. Preserve `td form.cb-panel-recessed` on inline password reset form and `role="tab"` + `.cb-tab-active` on Admin tabs.

- [ ] **Step 4: Run `quiz` & `admin` tests, lint, typecheck**

Run: `cd frontend && bun run lint:strict && bun run typecheck && NO_COLOR=1 CI=true bun run test -- src/modules/quiz/ src/modules/admin/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/modules/quiz/ frontend/src/modules/admin/
git commit -m "refactor(ui): migrate quiz builder and admin modules to @cobham/ui-vue"
```

---

### Task 7: Delete Legacy Wrappers & `cyber-theme.css`, Harden `lint-static.mjs`, Add Integration Spec & Final Verify

**Files:**
- Delete: `frontend/src/shared/styles/cyber-theme.css`
- Delete: `frontend/src/shared/components/CyberModal.vue`
- Delete: `frontend/src/shared/components/CyberConfirmModal.vue`
- Delete: `frontend/src/shared/components/CyberModal.spec.ts`
- Delete: `frontend/src/shared/components/CyberEmptyState.vue`
- Delete: `frontend/src/shared/components/CyberSkeleton.vue`
- Delete: `frontend/src/shared/components/PixelIcon.vue`
- Delete: `frontend/src/shared/components/pixelIcons.ts`
- Delete: `frontend/src/shared/components/PixelIcon.spec.ts`
- Modify: `frontend/src/style.css` (remove `cyber-theme.css` import)
- Modify: `frontend/src/shared/styles/quiz-theme.css` (remove temporary `.cb-hud` alias if unused)
- Modify: `frontend/scripts/lint-static.mjs`
- Create: `frontend/src/shared/uiKitIntegration.spec.ts`

**Interfaces:**
- Consumes: All migrated views/components from Tasks 2–6
- Produces: Zero duplicated legacy wrappers/CSS, strict `lint-static.mjs` guardrails, and comprehensive `uiKitIntegration.spec.ts`.

- [ ] **Step 1: Write failing tests in `frontend/src/shared/uiKitIntegration.spec.ts` and harden `lint-static.mjs`**

Write `uiKitIntegration.spec.ts` testing:
1. `CobhamUiProvider` renders and switches all 4 `PIXEL_THEME_PRESETS` (`cyber-dark`, `cyber-light`, `gba-cream`, `retro-studio`) and updates `data-cb-theme` + `localStorage`.
2. `@cobham/ui-vue` `PixelIcon` renders all 12 quiz sprite names (`controller`, `star`, `coin`, `heart`, `trophy`, `scroll`, `shield`, `book`, `bolt`, `sound-on`, `sound-off`, `cursor`) with `viewBox="0 0 16 16"` and `shape-rendering="crispEdges"`.
3. `@cobham/ui-vue` `Modal` & `ConfirmModal` render accessible dialogs and emit `confirm` / `cancel` / `update:open`.
4. Static source check across `frontend/src/` confirming zero `::-webkit-scrollbar`, zero `*` inside `@media (prefers-reduced-motion: reduce)`, zero `--cb-px-*` tokens, and zero imports from removed legacy wrappers.

Update `frontend/scripts/lint-static.mjs`:
- Tighten `gba-` check to `/\bgba-(?:btn|panel|card|badge|tag|input|select|dialog|modal|alert|tab|grid|paper|ink|wood)\b/`.
- Ban `::-webkit-scrollbar`, wildcard `*` inside `prefers-reduced-motion`, and `--cb-px-` in `.css`/`.vue`/`.ts` files under `src/`.

- [ ] **Step 2: Run `lint:strict` & `uiKitIntegration.spec.ts` to verify failure while legacy `cyber-theme.css` still exists**

Run: `cd frontend && node scripts/lint-static.mjs --strict`
Expected: FAIL (`cyber-theme.css` contains `::-webkit-scrollbar`, `*` in `prefers-reduced-motion`, and `--cb-px-*`).

- [ ] **Step 3: Delete legacy wrappers & `cyber-theme.css`, clean up `style.css` and `quiz-theme.css`**

Delete the 9 legacy files (`cyber-theme.css`, `CyberModal.vue`, `CyberConfirmModal.vue`, `CyberModal.spec.ts`, `CyberEmptyState.vue`, `CyberSkeleton.vue`, `PixelIcon.vue`, `pixelIcons.ts`, `PixelIcon.spec.ts`), remove `@import "./shared/styles/cyber-theme.css";` from `src/style.css`, remove `.cb-hud` from `quiz-theme.css`, and verify zero leftover references anywhere in `frontend/src/`.

- [ ] **Step 4: Run complete verification suite (`frontend` + `backend` + `Docker` check if available)**

Run:
```bash
cd frontend && bun install --frozen-lockfile && bun run verify:ui-kit && bun run lint:strict && bun run typecheck && NO_COLOR=1 CI=true bun run test && bun run build
cd ../backend && test -z "$(gofmt -l .)" && go vet ./... && go test -count=1 ./...
```
Expected: ALL pass with exit code 0 and zero warnings/errors.

- [ ] **Step 5: Commit**

```bash
git add -A
git commit -m "chore(ui): remove legacy cyber-theme and custom wrappers, enforce FPS/token static guardrails"
```

---

## Plan Self-Review

1. **Spec coverage:**
   - Vendoring & offline CI/Docker (`sync-ui-kit.mjs`, `vendor/packages/*.tgz`, `cobham-ui-kit.lock.json`, `package.json` `overrides` + `1.1.0`, `Dockerfile`, `ci.yml`) → Task 1.
   - `CobhamUiProvider` + 4 presets + `index.html` + `style.css` + `quiz-theme.css` + `AppShell` Theme Switcher + 5 layout shells → Task 2.
   - Shared components (`QuizCard`, `QrMatrixSvg`, `HostRoomModal`, `game/*`, `question/*`) → Task 3.
   - Feature modules (`auth`, `dashboard`, `game`, `room`, `quiz`, `admin`) → Tasks 4, 5, 6.
   - Deletion of legacy files + `lint-static.mjs --strict` FPS/token enforcement + `uiKitIntegration.spec.ts` → Task 7.
2. **Step clarity:** Every task specifies exact files, `Consumes`/`Produces` interfaces, TDD RED-GREEN order, and exact verification commands.
3. **Review Focus coverage:** All 5 edge cases in Review Focus are pinned explicitly to Tasks 1, 2, 3, 5, and 7.
4. **Proportion:** Concise task plan aligned 1-to-1 with the design spec without writing full component source transcripts.
