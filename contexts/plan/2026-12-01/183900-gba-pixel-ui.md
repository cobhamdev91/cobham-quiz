# Thiết kế & Triển khai Giao diện Pixel GBA Crisp RPG — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans (Native chosen by user) to implement this plan task-by-task in isolated git worktree `.worktrees/gba-pixel-ui` (branch `feat/gba-pixel-ui`). Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Chuyển đổi đồng bộ toàn bộ giao diện Cobham Quiz frontend sang phong cách GBA Crisp RPG 8-bit/16-bit (nền kem ấm `#F6F1DC`, Cobalt `#2563EB`, Gold `#F59E0B`, font Việt `Handjet` + `Be Vietnam Pro` self-hosted offline, sprite `PixelIcon`, âm thanh chiptune Web Audio tắt/bật được) trên cả 24 Vue components trong khi bảo toàn 100% logic nghiệp vụ và toàn bộ 28 unit tests hiện hữu.

**Architecture:** Thiết lập lớp nền thiết kế tập trung (`style.css` + `shared/styles/gba-theme.css`) chứa color tokens, Tailwind v4 `@theme` font mapping và thư viện CSS `.gba-*` dùng lại; đóng gói `PixelIcon.vue` + `pixelIcons.ts` cho biểu tượng pixel grid `16x16` và `useRetroSfx.ts` cho Web Audio SFX singleton lưu `localStorage`; sau đó chuyển đổi lần lượt theo từng cụm module độc lập (Shell & Auth → Home & 6 Question Renderers → Quiz Builder & Modals → Admin Dashboard).

**Tech Stack:** Vue 3.5, Vite 6, TypeScript 5.8, Tailwind CSS v4 (`@tailwindcss/vite`), `@fontsource/handjet`, `@fontsource/be-vietnam-pro`, `@fontsource/noto-sans`, `lucide-vue-next`, Web Audio API, Vitest 3 + `@vue/test-utils` + `happy-dom`.

**Spec:** `/home/cobhamap91/Projects/cobham-quiz/contexts/specs/2026-12-01/183000-gba-pixel-ui-design.md`

## Global Constraints

- Worktree & Branch isolation: mọi chỉnh sửa code thực hiện trong `.worktrees/gba-pixel-ui` trên nhánh `feat/gba-pixel-ui`; không sửa trực tiếp nhánh `main`.
- Offline LAN invariant: zero external font/media CDN URLs (`fonts.googleapis.com` / `fonts.gstatic.com`); `@fontsource/handjet` weights `500`, `600`, `700`, `800` phải được đóng gói nội bộ vào `dist/assets/`.
- Single new dependency limit: chỉ thêm duy nhất `@fontsource/handjet` vào `frontend/package.json`.
- Zero hardcoded user-facing copy: mọi nhãn hiển thị mới (bao gồm nút SFX) phải khai báo trong `frontend/src/shared/i18n/vi.ts` và gọi qua `t(...)`.
- Readability pairing: `font-pixel` (`"Handjet"`) chỉ dùng cho logo, navbar, H1/H2 RPG headers, tab, badge, bộ đếm HUD và nút CTA (`>= 14px` cho badge, `>= 18px` cho tiêu đề/CTA); nội dung câu hỏi dài, đáp án, input/select/textarea và bảng Admin bắt buộc dùng `Be Vietnam Pro` (`font-sans`).
- WCAG AA contrast (`>= 4.5:1`): chữ trên nền Gold (`#F59E0B`) BẮT BUỘC là mực tối `#1E293B`; nút/badge Emerald chữ trắng dùng `#15803D` (`#16A34A` chỉ dùng cho thành phần phi văn bản như `.gba-progress-fill`); chữ phụ dùng `#475569` (không dùng `#64748B` trên `#E7DEC0`).
- Touch targets & A11y: nút, tab, link và icon actions dùng `min-h-11` (`>= 44px`, thêm `min-w-11` cho icon buttons); giữ `:focus-visible` (`3px solid #2563EB`); giữ `@media (prefers-reduced-motion: reduce)`.
- Preserve existing DOM/Test contracts: giữ nguyên toàn bộ `data-test="..."`, `data-testid="..."`, `role="dialog"`, `role="alert"`, `role="radio"`, `role="checkbox"`, `.drag-handle` (SortableJS), `name="..."`, và API/Pinia store behaviors; không tự ý thêm nút Xóa hoặc `<select>` mới ở `HomeView.vue`, giữ inline reset password trong `UserManagementPanel.vue`.

## Review Focus

- Môi trường không có `AudioContext` / `webkitAudioContext`, trình duyệt lỗi khi `.resume()`, hoặc giá trị rác trong `localStorage['cobham.sfx.muted']` — `useRetroSfx()` phải xử lý an toàn (safe no-op, fallback unmuted) không throw lỗi trong test hoặc trình duyệt hạn chế. (Pinned in Task 2: `useRetroSfx.spec.ts`)
- Rendering `<PixelIcon>` cho cả 12 sprite names với `size="sm" | "md" | "lg"` — kích thước SVG phải giữ bội số nguyên (`16`, `24`, `32`), `shape-rendering="crispEdges"`, và `aria-hidden="true"` khi decorative. (Pinned in Task 3: `PixelIcon.spec.ts`)
- Nút bật/tắt `SFX` trên `App.vue` (`data-testid="sfx-toggle"`) — nhấn nhiều lần phải đồng bộ `aria-pressed`, `localStorage`, icon `sound-on`/`sound-off`, và nhãn i18n `t(...)` trên desktop lẫn mobile (`375px`) không tràn ngang. (Pinned in Task 4: `App.spec.ts`)
- Bản build production `vite build` đóng gói font tiếng Việt offline — `dist/assets/` phải có `handjet-vietnamese-*.woff2` và không chứa URL `fonts.googleapis.com`. (Pinned in Task 1 & Task 8)
- Trạng thái phản hồi một phần (`correctnessRatio` trong `(0, 1)`) của `QuestionRenderer`, cue âm thanh Đúng/Sai + thanh tiến độ RPG của `QuizPreviewModal`, và modal/inline reset password + Sortable `.drag-handle` vẫn giữ đúng DOM & hành vi sau restyle. (Pinned in Tasks 5, 6, 7)

---

### Task 1: Thiết lập Font Handjet Offline, Design Tokens & Thư viện CSS `.gba-*`

**Files:**
- Modify: `.worktrees/gba-pixel-ui/frontend/package.json`
- Create: `.worktrees/gba-pixel-ui/frontend/src/shared/styles/gba-theme.css`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/style.css`
- Test check: existing suite (`bun --cwd frontend run test`) + offline font bundle check (`bun --cwd frontend run build`)

**Interfaces:**
- Produces CSS utility & component classes:
  - `@theme`: `--font-pixel`, `--font-sans`
  - `:root` tokens: `--gba-bg`, `--gba-surface`, `--gba-surface-alt`, `--gba-ink`, `--gba-muted`, `--gba-primary`, `--gba-primary-hover`, `--gba-primary-soft`, `--gba-gold`, `--gba-gold-hover`, `--gba-gold-soft`, `--gba-gold-ink`, `--gba-success`, `--gba-success-bar`, `--gba-success-soft`, `--gba-success-ink`, `--gba-danger`, `--gba-danger-hover`, `--gba-danger-soft`, `--gba-danger-ink`
  - Component classes: `.gba-bg-grid`, `.gba-panel`, `.gba-panel-muted`, `.gba-dialog`, `.gba-btn`, `.gba-btn-primary`, `.gba-btn-gold`, `.gba-btn-emerald`, `.gba-btn-danger`, `.gba-btn-secondary`, `.gba-btn-ghost`, `.gba-input`, `.gba-select`, `.gba-textarea`, `.gba-tab`, `.gba-tab-active`, `.gba-tab-inactive`, `.gba-badge`, `.gba-badge-cobalt`, `.gba-badge-gold`, `.gba-badge-emerald`, `.gba-badge-crimson`, `.gba-badge-neutral`, `.gba-progress-track`, `.gba-progress-fill`, `.gba-table-wrap`, `.gba-table`, `.gba-alert-error`, `.gba-alert-warn`, `.gba-alert-success`, `.gba-cursor-blink`

- [ ] **Step 1: Cài `@fontsource/handjet` trong worktree frontend**

Run inside `/home/cobhamap91/Projects/cobham-quiz/.worktrees/gba-pixel-ui`:
```bash
bun --cwd frontend add @fontsource/handjet
```
Expected: exit 0, `@fontsource/handjet` added in `frontend/package.json` and `node_modules/@fontsource/handjet/{500,600,700,800}.css` exist.

- [ ] **Step 2: Viết test kiểm tra token/style import & script build trước khi sửa CSS (hoặc xác nhận build failing nếu thiếu `gba-theme.css`)**

Kiểm tra nhanh bằng `node` hoặc viết cấu trúc CSS: tạo trước tham chiếu `@import "./shared/styles/gba-theme.css";` trong `style.css`? Đúng quy trình sạch: tạo `frontend/src/shared/styles/gba-theme.css` chứa toàn bộ `.gba-*` `@layer components` với pixel keyframes (`gba-blink`) và `:focus-visible` rule.

Exact tokens & geometry required in `frontend/src/shared/styles/gba-theme.css`:
- `.gba-bg-grid`: `#F6F1DC` + `radial-gradient(rgba(30, 41, 59, 0.08) 1px, transparent 1px)` với `background-size: 16px 16px`
- `.gba-panel`: `rounded-none border-[3px] border-[#1E293B] bg-[#FFFDF5] shadow-[4px_4px_0_#1E293B]`
- `.gba-panel-muted`: `rounded-none border-2 border-[#1E293B] bg-[#E7DEC0]`
- `.gba-dialog`: `rounded-none border-[3px] border-[#1E293B] bg-[#FFFDF5] shadow-[inset_0_0_0_4px_#E7DEC0,6px_6px_0_#1E293B]`
- `.gba-btn`: `min-h-11`, `border-[3px] border-[#1E293B]`, `rounded-none`, `font-pixel`, `font-bold`, `tracking-[0.02em]`, `shadow-[3px_3px_0_#1E293B]`, hover `-translate-x-px -translate-y-px shadow-[4px_4px_0_#1E293B]`, active `translate-x-[2px] translate-y-[2px] shadow-[1px_1px_0_#1E293B]`, disabled no-transform `opacity-50`
- `.gba-btn-primary` (`#2563EB`/`#FFFFFF`, hover `#1D4ED8`), `.gba-btn-gold` (`#F59E0B`/`#1E293B`, hover `#D97706`), `.gba-btn-emerald` (`#15803D`/`#FFFFFF`, hover `#166534`), `.gba-btn-danger` (`#DC2626`/`#FFFFFF`, hover `#B91C1C`), `.gba-btn-secondary` (`#FFFDF5`/`#1E293B`, hover `#E7DEC0`), `.gba-btn-ghost` (`border-2 shadow-[2px_2px_0_#1E293B] bg-[#E7DEC0] text-[#1E293B] hover:bg-[#FFFDF5]`)
- `.gba-input`, `.gba-select`, `.gba-textarea`: `min-h-11 w-full rounded-none border-[2.5px] border-[#1E293B] bg-[#FFFDF5] px-3 py-2 font-sans text-sm text-[#1E293B] placeholder:text-[#64748B] shadow-[inset_2px_2px_0_#E7DEC0] focus-visible:outline-none focus-visible:border-[#2563EB] focus-visible:shadow-[0_0_0_2px_#2563EB]`
- `.gba-tab`, `.gba-tab-active`, `.gba-tab-inactive`
- `.gba-badge` + color variants (`-cobalt`, `-gold`, `-emerald`, `-crimson`, `-neutral`)
- `.gba-progress-track` + `.gba-progress-fill` (HP segmented tick lines using `repeating-linear-gradient(90deg, ...)`)
- `.gba-table-wrap` + `.gba-table` (`thead` `#E7DEC0`, row divider `2px solid #D6CCA9`, hover `#FEF9E7`)
- `.gba-alert-error`, `.gba-alert-warn`, `.gba-alert-success`
- Global `@layer base` `:focus-visible { outline: 3px solid #2563EB; outline-offset: 2px; }` & `@keyframes gba-blink` (`steps(2, end)`)

- [ ] **Step 3: Cập nhật `frontend/src/style.css`**

Import `@fontsource/handjet/{500,600,700,800}.css`, giữ `@fontsource/be-vietnam-pro/{400,500,600,700}.css` & `@fontsource/noto-sans/{400,500,600,700}.css`, khai báo Tailwind v4 `@theme` (`--font-pixel`, `--font-sans`), cập nhật `:root` `--gba-*` + `--color-*` bridge, thiết lập `body` background `#F6F1DC` và mực `#1E293B`, giữ `@media (prefers-reduced-motion: reduce)`, và `@import "./shared/styles/gba-theme.css";`.

- [ ] **Step 4: Chạy build + kiểm tra font Vietnamese offline + test baseline**

Run:
```bash
bun --cwd frontend run test && bun --cwd frontend run build && ls frontend/dist/assets/ | grep -i handjet-vietnamese && ! grep -rn "fonts.googleapis.com\|fonts.gstatic.com" frontend/dist/
```
Expected: `8 passed (8)` (`28 passed`), `vue-tsc` + `vite build` exit 0, `handjet-vietnamese-*.woff2` files present in `frontend/dist/assets/`, zero external Google CDN strings.

- [ ] **Step 5: Commit Task 1**

```bash
git add frontend/package.json frontend/bun.lock frontend/src/style.css frontend/src/shared/styles/gba-theme.css
git commit -m "feat(ui): add Handjet pixel font, GBA color palette tokens, and CSS primitives"
```

---

### Task 2: Bộ Tổng hợp Âm thanh 8-bit Web Audio API (`useRetroSfx.ts`)

**Files:**
- Create: `.worktrees/gba-pixel-ui/frontend/src/shared/audio/useRetroSfx.ts`
- Test: `.worktrees/gba-pixel-ui/frontend/src/shared/audio/useRetroSfx.spec.ts`

**Interfaces:**
- Produces from `@/shared/audio/useRetroSfx`:
  - `export const SFX_STORAGE_KEY = 'cobham.sfx.muted'`
  - `export function useRetroSfx(): { isMuted: Ref<boolean>; toggleMute: () => void; playSelect: () => void; playSuccess: () => void; playError: () => void; playNav: () => void }`
  - `export function __resetRetroSfxForTests(): void` (cho phép cô lập singleton state giữa các test case)

- [ ] **Step 1: Write the failing test `frontend/src/shared/audio/useRetroSfx.spec.ts`**

Cover:
1. `defaults to unmuted when localStorage key is absent or invalid ('bad-value')`
2. `loads muted state when localStorage['cobham.sfx.muted'] === '1'`
3. `toggleMute flips shared reactive state across instances and persists to localStorage`
4. `playSelect, playSuccess, playError, playNav are safe no-ops without AudioContext`
5. `plays clamped chiptune tones (gain <= 0.07) when AudioContext exists and swallows errors if resume throws`

- [ ] **Step 2: Run test to verify it fails**

Run: `bun --cwd frontend run test -- src/shared/audio/useRetroSfx.spec.ts`
Expected: FAIL (`Cannot find module './useRetroSfx'`)

- [ ] **Step 3: Implement `frontend/src/shared/audio/useRetroSfx.ts`**

Implement module-level singleton `isMuted`, `getAudioContext()`, envelope helper `scheduleTone(freqStart, freqEnd, durationSec, type, peakGain)` wrapped in `try/catch`, clamping peak gain (`<= 0.05` square, `<= 0.07` triangle), syncing `localStorage[SFX_STORAGE_KEY]`, playing `playSelect()` when `toggleMute()` transitions muted -> unmuted, and full JSDoc docstrings on exported symbols.

- [ ] **Step 4: Run tests to verify pass**

Run: `bun --cwd frontend run test -- src/shared/audio/useRetroSfx.spec.ts`
Expected: PASS (5 tests passing)

- [ ] **Step 5: Commit Task 2**

```bash
git add frontend/src/shared/audio/useRetroSfx.ts frontend/src/shared/audio/useRetroSfx.spec.ts
git commit -m "feat(ui): add Web Audio API 8-bit chiptune SFX composable with mute persistence"
```

---

### Task 3: Hệ thống Biểu tượng Pixel SVG `PixelIcon.vue`

**Files:**
- Create: `.worktrees/gba-pixel-ui/frontend/src/shared/components/pixelIcons.ts`
- Create: `.worktrees/gba-pixel-ui/frontend/src/shared/components/PixelIcon.vue`
- Test: `.worktrees/gba-pixel-ui/frontend/src/shared/components/PixelIcon.spec.ts`

**Interfaces:**
- Produces from `@/shared/components/pixelIcons`:
  - `export type PixelIconName = 'controller' | 'star' | 'coin' | 'heart' | 'trophy' | 'scroll' | 'shield' | 'book' | 'bolt' | 'sound-on' | 'sound-off' | 'cursor'`
  - `export interface PixelRect { x: number; y: number; w: number; h: number; fill?: string; opacity?: number }`
  - `export const PIXEL_ICON_SPRITES: Record<PixelIconName, PixelRect[]>`
- Produces `<PixelIcon name="..." size="sm|md|lg" decorative />` (`sm` -> `16`, `md` -> `24`, `lg` -> `32`, `viewBox="0 0 16 16"`, `shape-rendering="crispEdges"`, `aria-hidden="true"` when `decorative` defaults `true`).

- [ ] **Step 1: Write the failing test `frontend/src/shared/components/PixelIcon.spec.ts`**

Cover:
1. Renders all 12 `PixelIconName` variants with `viewBox="0 0 16 16"`, `shape-rendering="crispEdges"`, and non-empty `<rect>` pixels
2. Maps `size="sm"` -> `16`, `size="md"` -> `24`, `size="lg"` -> `32` integer pixel `width`/`height`
3. Sets `aria-hidden="true"` when `decorative` is omitted/`true` and omits `aria-hidden` when `decorative="false"`

- [ ] **Step 2: Run test to verify it fails**

Run: `bun --cwd frontend run test -- src/shared/components/PixelIcon.spec.ts`
Expected: FAIL (`Cannot find module './PixelIcon.vue'`)

- [ ] **Step 3: Implement `pixelIcons.ts` and `PixelIcon.vue`**

Author clean crisp 16×16 coordinate rectangles in `pixelIcons.ts` (each motif unmistakable: GBA controller D-pad/buttons, faceted star, gold coin with shine slot, pixel heart, trophy cup, rolled RPG parchment scroll, cobalt/gold shield, open spellbook, lightning bolt, speaker with sound waves, speaker with X, right-pointing RPG `▶` cursor) + `<PixelIcon>` Vue SFC with JSDoc props comments.

- [ ] **Step 4: Run test to verify pass**

Run: `bun --cwd frontend run test -- src/shared/components/PixelIcon.spec.ts`
Expected: PASS

- [ ] **Step 5: Commit Task 3**

```bash
git add frontend/src/shared/components/pixelIcons.ts frontend/src/shared/components/PixelIcon.vue frontend/src/shared/components/PixelIcon.spec.ts
git commit -m "feat(ui): add 16x16 crispEdges PixelIcon component and 12 SVG sprites"
```

---

### Task 4: Khung Ứng dụng Shell (`App.vue`), Copy i18n & Khối Xác thực (`auth/*.vue`)

**Files:**
- Modify: `.worktrees/gba-pixel-ui/frontend/src/shared/i18n/vi.ts`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/App.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/auth/LoginView.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/auth/RegisterView.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/auth/GuestJoinView.vue`
- Create: `.worktrees/gba-pixel-ui/frontend/src/App.spec.ts`
- Verify existing: `.worktrees/gba-pixel-ui/frontend/src/modules/auth/RegisterView.spec.ts`

**Interfaces:**
- Consumes: `useRetroSfx` (`isMuted`, `toggleMute`, `playNav`), `<PixelIcon>`, `.gba-*` classes
- Produces i18n keys in `vi.ts`: `'nav.soundOn'`, `'nav.soundOff'`, `'nav.soundShort'`
- Preserves routes `/`, `/admin`, `/guest`, `/register`, `/login`, skip link `#main-content`, all `input[name="..."]`, `role="alert"`, `role="status"`.

- [ ] **Step 1: Write failing test `frontend/src/App.spec.ts`**

Cover:
1. Renders brand link `Cobham Quiz`, skip-to-main link (`#main-content`), and `[data-testid="sfx-toggle"]` with localized `aria-label` matching `t('nav.soundOn')` and `aria-pressed="true"` by default.
2. Clicking `[data-testid="sfx-toggle"]` flips `aria-pressed` to `"false"`, swaps `aria-label` to `t('nav.soundOff')`, updates `localStorage['cobham.sfx.muted']` to `'1'`, and toggles sprite between `'sound-on'` and `'sound-off'`.
3. Renders authenticated user chip + role label cleanly alongside logout CTA without throwing if Web Audio is unavailable.

- [ ] **Step 2: Run test to verify it fails**

Run: `bun --cwd frontend run test -- src/App.spec.ts`
Expected: FAIL (`Cannot find [data-testid="sfx-toggle"]`)

- [ ] **Step 3: Implement `vi.ts`, `App.vue`, `LoginView.vue`, `RegisterView.vue`, `GuestJoinView.vue`**

- `vi.ts`: Add `'nav.soundOn'`, `'nav.soundOff'`, `'nav.soundShort'`.
- `App.vue`: Wrap app in `.gba-bg-grid min-h-screen text-[#1E293B]`; restyle header cartridge bar (`border-b-[3px] border-[#1E293B] bg-[#FFFDF5]`), brand square (`controller` `<PixelIcon>`), active nav items (`bg-[#2563EB] text-white border-2 border-[#1E293B] shadow-[2px_2px_0_#1E293B]`), SFX button (`data-testid="sfx-toggle"`, `min-h-11`), role chip `.gba-badge-gold`, logout `.gba-btn-secondary`; ensure clean `flex-wrap` for `375px` mobile without overflow.
- `LoginView.vue`, `RegisterView.vue`, `GuestJoinView.vue`: Use `.gba-dialog`, `<PixelIcon>` header badge (`controller`, `scroll`, `bolt`), `.gba-alert-error` / `.gba-alert-warn` / `.gba-alert-success`, `.gba-input`, `.gba-btn-primary` / `.gba-btn-gold`. Preserve every `name`, `id`, `required`, `autocomplete`, and `role` attribute.

- [ ] **Step 4: Run App + Auth tests**

Run: `bun --cwd frontend run test -- src/App.spec.ts src/modules/auth/RegisterView.spec.ts`
Expected: PASS

- [ ] **Step 5: Commit Task 4**

```bash
git add frontend/src/shared/i18n/vi.ts frontend/src/App.vue frontend/src/App.spec.ts frontend/src/modules/auth/LoginView.vue frontend/src/modules/auth/RegisterView.vue frontend/src/modules/auth/GuestJoinView.vue
git commit -m "feat(ui): restyle App shell with SFX toggle and GBA auth views"
```

---

### Task 5: Trang chủ (`HomeView.vue`) & Bộ 6 Trình Render Câu hỏi (`modules/question/*.vue`)

**Files:**
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/dashboard/HomeView.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/question/QuestionRenderer.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/question/SingleChoiceRenderer.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/question/MultipleChoiceRenderer.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/question/TrueFalseRenderer.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/question/ShortAnswerRenderer.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/question/FillBlankRenderer.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/question/MatchingRenderer.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/question/QuestionRenderer.spec.ts`
- Create: `.worktrees/gba-pixel-ui/frontend/src/modules/dashboard/HomeView.spec.ts`

**Interfaces:**
- Consumes: `<PixelIcon>`, `useRetroSfx` (`playSelect`, `playNav`), `.gba-*` classes
- Preserves in `HomeView`: Discover/Mine tabs, Category cards + category chip buttons, Search `<input type="search">` + submit button, Quiz cartridge cards keeping **only Duplicate + Edit** buttons (`min-h-11`), LAN host banner, zero new Delete buttons or `<select>` filters.
- Preserves in `question/`: all props/emits, `role="radio"`, `role="checkbox"`, `[data-test="tf-true"]`, `[data-test="tf-false"]`, `[data-test="question-feedback"]`.

- [ ] **Step 1: Add failing tests in `HomeView.spec.ts` and extend `QuestionRenderer.spec.ts`**

- In `QuestionRenderer.spec.ts`: add tests asserting:
  1. Selecting an option in `single_choice` triggers selected RPG style (`aria-checked="true"`) + renders active cursor marker `[data-pixel-cursor="true"]`
  2. Partial-credit `EvaluationResult` (`{ isCorrect: false, correctnessRatio: 0.5 }`) renders `[data-test="question-feedback"]` with `.gba-alert-warn` styling rather than full-error/full-success.
- In `HomeView.spec.ts`: mock `quizStore` & `systemStore` to assert:
  1. Hero `.gba-dialog`, LAN card (when `networkInfo` present), category chips, Search input, Discover/Mine tabs, and Quiz cards render with only Duplicate + Edit action buttons (no extra delete button or `<select>` filter).
  2. Clicking a tab calls `switchTab` + persists `useRetroSfx.playSelect` trigger cleanly.

- [ ] **Step 2: Run targeted specs to verify failure**

Run: `bun --cwd frontend run test -- src/modules/question/QuestionRenderer.spec.ts src/modules/dashboard/HomeView.spec.ts`
Expected: FAIL on newly added `[data-pixel-cursor="true"]` / `.gba-alert-warn` / `HomeView.spec.ts` assertions.

- [ ] **Step 3: Restyle `HomeView.vue` and all 7 `modules/question/*.vue` components**

- `HomeView.vue`: RPG Hero `.gba-dialog` + `star` badge + `font-pixel` H1 + `.gba-btn-primary` / `.gba-btn-gold` / `.gba-btn-secondary` CTAs; LAN box `.gba-panel-muted` + `font-mono` LAN link + `.gba-alert-warn`; Category cards (`book` `<PixelIcon>`); `.gba-tab` Discover/Mine calling `playSelect()`; Category chips `min-h-11` pixel toggle buttons + Search `.gba-input`; Quiz cards `.gba-panel` with top cobalt/gold bar, category/status/visibility `.gba-badge`, question counter with `scroll` `<PixelIcon>`, and only Duplicate + Edit (`min-h-11`).
- `QuestionRenderer.vue`: Crisp bordered stem media frames; 3-way feedback banner (`.gba-alert-success` + `coin`, `.gba-alert-warn` + `star`, `.gba-alert-error` + `heart`).
- `SingleChoiceRenderer.vue` & `MultipleChoiceRenderer.vue`: Readable `Be Vietnam Pro` legend; RPG option tiles (`border-[3px] border-[#1E293B] shadow-[3px_3px_0_#1E293B]`), selected `#DBEAFE` + `#2563EB` border + `font-pixel` keycap badge + `<PixelIcon name="cursor" data-pixel-cursor="true" class="gba-cursor-blink" />`, calling `playSelect()` on toggle.
- `TrueFalseRenderer.vue`: Dual big GBA tiles (`min-h-12`, `#DCFCE7`/`#15803D`/`#14532D` active True, `#FEE2E2`/`#DC2626`/`#991B1B` active False) calling `playSelect()`.
- `ShortAnswerRenderer.vue` & `FillBlankRenderer.vue`: `.gba-input` RPG fields; blank tokens styled as `.gba-badge-gold`.
- `MatchingRenderer.vue`: Paired RPG slot cards (`.gba-panel` / `.gba-panel-muted`), Cobalt/Gold numbered chip badges (`font-pixel font-bold`), `playSelect()` on pairing interaction.

- [ ] **Step 4: Run HomeView & QuestionRenderer tests**

Run: `bun --cwd frontend run test -- src/modules/question/QuestionRenderer.spec.ts src/modules/dashboard/HomeView.spec.ts`
Expected: PASS

- [ ] **Step 5: Commit Task 5**

```bash
git add frontend/src/modules/dashboard/HomeView.vue frontend/src/modules/dashboard/HomeView.spec.ts frontend/src/modules/question/
git commit -m "feat(ui): restyle HomeView catalog and 6 question renderers in GBA RPG theme"
```

---

### Task 6: Trình Soạn Bộ Đề & Modals (`modules/quiz/*.vue`)

**Files:**
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/quiz/QuizBuilderView.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/quiz/QuestionListSidebar.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/quiz/TopicManagerPanel.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/quiz/QuestionEditorForm.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/quiz/MediaUploader.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/quiz/QuizImportExportModal.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/quiz/QuizPreviewModal.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/quiz/QuizBuilderModals.spec.ts`
- Verify existing: `.worktrees/gba-pixel-ui/frontend/src/modules/quiz/QuizBuilderView.spec.ts`

**Interfaces:**
- Consumes: `.gba-*` classes, `<PixelIcon>`, `useRetroSfx` (`playSuccess`, `playError`, `playSelect`)
- Preserves ALL `[data-test="..."]` selectors (`metadata-form`, `quiz-title-input`, `quiz-category-select`, `save-metadata-btn`, `import-export-btn`, `preview-quiz-btn`, `publish-quiz-btn`, `delete-quiz-btn`, `topic-form`, `topic-title-input`, `add-topic-btn`, `add-question-btn`, `move-up-btn-*`, `move-down-btn-*`, `question-form`, `question-type-select`, `fill-template-input`, `question-text-input`, `fill-blank-answer-*`, `save-question-btn`, `import-json-textarea`, `export-download-btn`, `import-submit-btn`, `preview-check-btn`, `question-feedback`), `.drag-handle`, `role="dialog"`, `role="alert"`.

- [ ] **Step 1: Add failing assertions in `QuizBuilderModals.spec.ts`**

Extend `QuizBuilderModals.spec.ts` to assert:
1. `QuizPreviewModal` renders `[data-test="preview-progress"]` progress bar (`.gba-progress-track` + `.gba-progress-fill`) updating width across questions
2. Answering correctly/wrongly and triggering `[data-test="preview-check-btn"]` calls `playSuccess` when `isCorrect === true` (and `playError` when `isCorrect === false`) while keeping `.gba-dialog` open cleanly.

- [ ] **Step 2: Run modal spec to verify failure**

Run: `bun --cwd frontend run test -- src/modules/quiz/QuizBuilderModals.spec.ts`
Expected: FAIL (`[data-test="preview-progress"]` missing)

- [ ] **Step 3: Restyle all 7 Quiz Builder & Modal components**

- `QuizBuilderView.vue`: Top cartridge bar `.gba-panel`, status badge `.gba-badge`, Emerald Publish `.gba-btn-emerald`, Danger Delete `.gba-btn-danger`, Metadata `.gba-panel`, `.gba-input`/`.gba-select`; trigger `playSuccess()` on save/publish success and `playError()` on failure.
- `QuestionListSidebar.vue`: `.gba-panel` sidebar; keep `.drag-handle` untouched for SortableJS; crisp `border-2 border-[#1E293B]` list rows with Cobalt `#DBEAFE` + `border-l-4 border-[#2563EB]` active mark; `min-h-11 min-w-11` move/add buttons.
- `TopicManagerPanel.vue` & `QuestionEditorForm.vue`: `.gba-panel` / `.gba-panel-muted`, `.gba-input` / `.gba-select` / `.gba-textarea`, `min-h-11` action controls.
- `MediaUploader.vue`: `border-[3px] border-dashed border-[#1E293B] bg-[#FFFDF5]`, pixel-bordered preview media.
- `QuizImportExportModal.vue`: `.gba-dialog` overlay (`bg-slate-900/65`), `#E7DEC0 border-b-[3px] border-[#1E293B]` modal titlebar with `<PixelIcon name="scroll" />`, `min-h-11 min-w-11` close button, `.gba-textarea` JSON editor, `.gba-btn-primary` / `.gba-btn-gold`.
- `QuizPreviewModal.vue`: `.gba-dialog`, RPG HUD bar adding `[data-test="preview-progress"]` (`.gba-progress-track` / `.gba-progress-fill`) + `font-pixel` `1 / N` counter, calls `playSuccess()` / `playError()` from `useRetroSfx()` right after `quizStore.evaluatePreview` resolves!

- [ ] **Step 4: Run Quiz Builder & Modal test suites**

Run: `bun --cwd frontend run test -- src/modules/quiz/QuizBuilderView.spec.ts src/modules/quiz/QuizBuilderModals.spec.ts`
Expected: PASS

- [ ] **Step 5: Commit Task 6**

```bash
git add frontend/src/modules/quiz/
git commit -m "feat(ui): restyle Quiz Builder workbench, sidebar, uploader, and modals"
```

---

### Task 7: Trang Quản trị Admin (`modules/admin/*.vue`)

**Files:**
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/admin/AdminDashboardView.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/admin/AccessPolicyPanel.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/admin/UserManagementPanel.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/admin/CategoryManagerPanel.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/admin/AuditLogPanel.vue`
- Modify: `.worktrees/gba-pixel-ui/frontend/src/modules/admin/AdminDashboardView.spec.ts`

**Interfaces:**
- Consumes: `.gba-*` classes, `<PixelIcon name="shield" />`, `useRetroSfx` (`playSelect`, `playSuccess`, `playError`)
- Preserves ALL `data-testid` selectors (`tab-policy`, `tab-users`, `tab-categories`, `tab-audit`, `access-policy-form`, `user-search`, `filter-role`, `filter-status`, `open-create-user`, `toggle-status-*`, `create-user-modal`, `create-user-form`, `create-user-*`, `edit-category-*`, `save-category-*`) and keeps reset-password form inline inside table actions column.

- [ ] **Step 1: Add failing assertions in `AdminDashboardView.spec.ts`**

Extend `AdminDashboardView.spec.ts` to assert:
1. Active tab switches apply `.gba-tab-active` class (`aria-selected="true"`) and invoke `playSelect()` feedback
2. Opening inline reset-password form in `UserManagementPanel` keeps it inside the row as `.gba-panel-muted` (not an extra `role="dialog"`) while `create-user-modal` uses `.gba-dialog`.

- [ ] **Step 2: Run Admin spec to verify failure**

Run: `bun --cwd frontend run test -- src/modules/admin/AdminDashboardView.spec.ts`
Expected: FAIL on `.gba-tab-active` / `.gba-panel-muted` / `.gba-dialog` class check.

- [ ] **Step 3: Restyle all 5 Admin views/panels**

- `AdminDashboardView.vue`: Command `.gba-panel` header with `<PixelIcon name="shield" size="lg" />`, 4 `.gba-tab` buttons invoking `playSelect()` on tab change.
- `AccessPolicyPanel.vue`: Grouped `.gba-panel-muted` fieldsets, `accent-[#2563EB]` radio/checkboxes (`h-5 w-5`), `.gba-alert-success` (`role="status"`), `.gba-btn-primary` save button + `playSuccess()` on save.
- `UserManagementPanel.vue`: Search `.gba-input`, filter `.gba-select`, `.gba-table-wrap .gba-table`, `.gba-badge` status badges (`active` emerald, `pending` gold, `disabled` crimson), `min-h-11` action buttons, inline password reset form wrapped in `.gba-panel-muted p-2`, and `create-user-modal` styled with `.gba-dialog`.
- `CategoryManagerPanel.vue`: Add form + `.gba-table-wrap .gba-table` with inline `.gba-input` editors and `min-h-11` Save/Cancel/Edit buttons.
- `AuditLogPanel.vue`: `.gba-table-wrap .gba-table`, monospace timestamps & target IDs, action code `.gba-badge-cobalt`.

- [ ] **Step 4: Run AdminDashboardView tests**

Run: `bun --cwd frontend run test -- src/modules/admin/AdminDashboardView.spec.ts`
Expected: PASS

- [ ] **Step 5: Commit Task 7**

```bash
git add frontend/src/modules/admin/
git commit -m "feat(ui): restyle Admin dashboard, access policy, users, categories, and audit log"
```

---

### Task 8: Toàn bộ Code Review (`pro`), Verification & Live Browser Visual Check

**Files:**
- Read-only inspection + any Critical/Important fixes identified in review across `.worktrees/gba-pixel-ui/frontend/`

- [ ] **Step 1: Generate whole-branch diff review package & run full test/typecheck/build suite**

Run inside `/home/cobhamap91/Projects/cobham-quiz/.worktrees/gba-pixel-ui`:
```bash
MERGE_BASE=$(git merge-base main HEAD)
bash /home/cobhamap91/.gemini/config/skills/subagent-driven-development/scripts/review-package /home/cobhamap91/Projects/cobham-quiz/contexts/plan/2026-12-01/183900-gba-pixel-ui.md "$MERGE_BASE" HEAD
bun --cwd frontend run test && bun --cwd frontend run build
ls frontend/dist/assets/ | grep -i handjet-vietnamese
! grep -rn "fonts.googleapis.com\|fonts.gstatic.com" frontend/dist/
```
Expected: Review package written, all test files pass 100%, `vue-tsc --noEmit && vite build` passes cleanly, `handjet-vietnamese-*.woff2` emitted, zero CDN links.

- [ ] **Step 2: Dispatch fresh `pro` whole-branch reviewer subagent**

Invoke `self` subagent with `Model: "pro"` using `/home/cobhamap91/.gemini/config/skills/requesting-code-review/code-reviewer.md`, passing:
- Review package diff path
- Plan path (`/home/cobhamap91/Projects/cobham-quiz/contexts/plan/2026-12-01/183900-gba-pixel-ui.md`)
- Spec path (`/home/cobhamap91/Projects/cobham-quiz/contexts/specs/2026-12-01/183000-gba-pixel-ui-design.md`)
- Verbatim `Review Focus` list + any ledger `Ruling:` lines.

- [ ] **Step 3: Resolve any Critical/Important findings via RED→GREEN TDD pass & record Deferred Minors**

If Critical/Important findings exist: fix in one TDD pass, re-run full `bun --cwd frontend run test && bun --cwd frontend run build`, commit fix. Record Minor findings cleanly in ledger.

- [ ] **Step 4: Kiểm tra trực quan trình duyệt thực tế (`1280px` Desktop & `375px` Mobile) trên Worktree Build**

Khởi chạy `vite preview` tạm thời trong `.worktrees/gba-pixel-ui/frontend` (kết nối proxy `/api` tới backend đang chạy trên `localhost` nếu sẵn có, hoặc `vite preview --port 4173`), kiểm tra trực quan qua Chrome/Playwright:
1. Trang chủ (`/`), Đăng nhập (`/login`), Tham gia nhanh (`/guest`) trên cả `1280x800` và `375x844` — xác nhận không tràn ngang (`scrollWidth <= innerWidth`), font Handjet + Be Vietnam Pro hiển thị đầy đủ dấu tiếng Việt (`ê, ă, đ, ư, ơ`), tương phản chữ trên nút Gold/Cobalt/Emerald rõ nét, nút `SFX` trên Navbar đổi trạng thái sạch.
2. Tắt `vite preview` server sạch sẽ ngay sau khi nghiệm thu; xóa `.superpowers/sdd/` workspace sau khi lưu đủ ledger cho final report.

- [ ] **Step 5: Chạy `finishing-a-development-branch` & tổng hợp báo cáo cuối cho người dùng**

Run final confirmation check (`git status`, `bun --cwd frontend run test && bun --cwd frontend run build`), báo cáo kết quả cùng danh sách Rulings/Deferred minors (nếu có) và trình bày đúng 3 phương án tích hợp (`Merge về main` / `Push tạo PR` / `Giữ nhánh .worktrees/gba-pixel-ui`).

