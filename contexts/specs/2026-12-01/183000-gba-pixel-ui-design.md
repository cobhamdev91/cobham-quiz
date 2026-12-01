# Thiết kế Giao diện Pixel GBA Crisp RPG — Cobham Quiz

## 1. Bối cảnh & Mục tiêu (Intent & Goals)

Người dùng đề xuất làm mới toàn bộ giao diện **Cobham Quiz** theo phong cách **đồ họa pixel 8-bit/16-bit retro game** mang cảm hứng máy cầm tay **Nintendo / Game Boy Advance (GBA Crisp RPG — Phương án A đã chốt)** với 3 yêu cầu cốt lõi:
1. **Tươi sáng, rõ ràng, dễ đọc tiếng Việt:** Nền giấy kem ấm đặc trưng GBA, viền pixel đen sắc nét, màu nhấn Nintendo tươi sáng thay cho giao diện phẳng xanh ngọc (teal) bo tròn hiện tại.
2. **Đồng đều xuyên suốt mọi màn hình:** Áp dụng thống nhất từ Shell/Navbar, Trang chủ & Kho đề, Đăng nhập/Đăng ký/Khách tham gia nhanh, 6 loại trình render câu hỏi, **Trình soạn bộ đề + Modal xem trước/Import-Export**, đến **Trang quản trị Admin** — đồng thời làm chuẩn giao diện cho **Phase 3 & Phase 4**.
3. **Chạy hoàn toàn offline trong mạng LAN + Âm thanh 8-bit bật/tắt linh hoạt:** Toàn bộ font chữ, icon pixel và âm thanh 8-bit được đóng gói/tổng hợp nội bộ (zero external CDN / external media requests), đi kèm nút bật/tắt hiệu ứng âm thanh (SFX) trên thanh điều hướng.

---

## 2. Phạm vi, Phi mục tiêu & Chống mục tiêu (Scope, Non-Goals & Anti-Goals)

### Phạm vi triển khai (Frontend Only)
- **Hệ thống nền tảng (`frontend/src/`):**
  - `style.css` & `shared/styles/gba-theme.css` (Design tokens, Tailwind v4 `@theme` font mapping, thư viện CSS `.gba-*`).
  - `shared/components/PixelIcon.vue` (Hệ thống sprite SVG `shape-rendering="crispEdges"`).
  - `shared/audio/useRetroSfx.ts` (Bộ tổng hợp âm thanh chiptune Web Audio API).
  - `shared/i18n/vi.ts` (Bổ sung khóa i18n cho điều khiển âm thanh / nhãn trạng thái mới).
  - `App.vue` (Header Nintendo cartridge, nút SFX toggle, mobile navigation).
- **23 Vue components thuộc các module hiện có (`src/modules/`):**
  - `auth/`: `LoginView.vue`, `RegisterView.vue`, `GuestJoinView.vue`.
  - `dashboard/`: `HomeView.vue`.
  - `question/`: `QuestionRenderer.vue`, `SingleChoiceRenderer.vue`, `MultipleChoiceRenderer.vue`, `TrueFalseRenderer.vue`, `ShortAnswerRenderer.vue`, `FillBlankRenderer.vue`, `MatchingRenderer.vue`.
  - `quiz/`: `QuizBuilderView.vue`, `QuestionListSidebar.vue`, `TopicManagerPanel.vue`, `QuestionEditorForm.vue`, `MediaUploader.vue`, `QuizImportExportModal.vue`, `QuizPreviewModal.vue`.
  - `admin/`: `AdminDashboardView.vue`, `AccessPolicyPanel.vue`, `UserManagementPanel.vue`, `CategoryManagerPanel.vue`, `AuditLogPanel.vue`.

### Phi mục tiêu (Non-Goals)
- **Không** thay đổi Backend Go API, cấu trúc database PostgreSQL, Pinia stores business logic, payload JSON hoặc routing paths.
- **Không** tự ý implement trước các tính năng nghiệp vụ mới của Phase 3 (phòng thi đấu Live/Solo practice) hay Phase 4 (Cloze/Hotspot).
- **Không** dùng font CDN ngoài Internet (như `fonts.googleapis.com`).

### Chống mục tiêu (Anti-Goals)
- **Tuyệt đối không dùng font bitmap pixel cho nội dung câu hỏi dài, đáp án dài hoặc bảng quản trị:** Đọc đoạn văn tiếng Việt có dấu bằng font bitmap nhỏ gây mỏi mắt.
- **Tuyệt đối không vi phạm tương phản WCAG AA (`< 4.5:1`):** Cụ thể cấm dùng chữ trắng `#FFFFFF` trên nền vàng Gold `#F59E0B` hoặc xanh lá sáng `#16A34A`, cấm dùng chữ xám nhạt `#64748B` trên nền kem cát `#E7DEC0`.
- **Tuyệt đối không xóa hoặc đổi tên các test/DOM contracts:** Giữ nguyên toàn bộ `data-test="..."`, `data-testid="..."`, `role="dialog"`, `role="alert"`, `role="radio"`, `role="checkbox"`, `.drag-handle` (SortableJS) và `name="..."` trên input.

---

## 3. Hệ thống Màu sắc & Contrast Tokens (Single Source of Truth)

Mọi màu sắc được định nghĩa tập trung trong `frontend/src/style.css` (`:root` + `@theme`) để đảm bảo tính nhất quán trên toàn hệ thống.

| Token CSS | Hex | Vai trò trong UI | Quy tắc Tương phản (WCAG AA >= 4.5:1) |
|---|---|---|---|
| `--gba-bg` | `#F6F1DC` | Nền trang chính (GBA Warm Cream) kết hợp lưới chấm pixel CSS `16px` (`rgba(30,41,59,0.08)`) | Văn bản `#1E293B` đạt ~13.0:1; văn bản phụ `#475569` đạt ~6.38:1 |
| `--gba-surface` | `#FFFDF5` | Mặt hộp thoại RPG, thẻ bộ đề, khung câu hỏi, ô input, nền bảng dữ liệu | Văn bản `#1E293B` đạt ~13.7:1; link Cobalt `#1D4ED8` đạt ~6.66:1 |
| `--gba-surface-alt` | `#E7DEC0` | Viền lòng trong hộp thoại (bevel), header bảng Admin, thẻ lọc phụ, vùng inset | Văn bản `#1E293B` đạt ~10.9:1; văn bản phụ `#475569` đạt ~5.36:1 |
| `--gba-ink` | `#1E293B` | Viền pixel `2px`–`3px`, bóng đổ cứng `0px`-blur, chữ chính | Tương phản tối ưu trên mọi nền sáng |
| `--gba-muted` | `#475569` | Mô tả phụ, timestamp, placeholder đậm/hint (không dùng `#64748B` cho chữ trên `#E7DEC0`) | Đạt > 5.3:1 trên cả `#FFFDF5`, `#F6F1DC`, `#E7DEC0` |
| `--gba-primary` | `#2563EB` | Nút hành động chính (Nintendo Cobalt), tab đang chọn, trạng thái câu trả lời đang chọn | Chữ `#FFFFFF` trên `#2563EB` đạt ~5.77:1 |
| `--gba-primary-hover` | `#1D4ED8` | Hover nút Cobalt, text link nhấn trên nền kem/trắng | Chữ `#FFFFFF` đạt ~6.7:1 |
| `--gba-primary-soft` | `#DBEAFE` | Nền highlight nhẹ cho đáp án/hàng câu hỏi đang chọn | Văn bản `#1E293B` / `#1E3A8A` đạt > 8.5:1 |
| `--gba-gold` | `#F59E0B` | Nút CTA nổi bật (`CHƠI NGAY` / `THAM GIA`), huy hiệu Sao/Xu, thẻ nổi bật | **BẮT BUỘC dùng chữ tối `#1E293B`** (~6.91:1). Cấm chữ trắng! |
| `--gba-gold-hover` | `#D97706` | Hover nút Gold Coin | Dùng chữ `#1E293B` (~5.4:1) |
| `--gba-gold-soft` | `#FEF3C7` | Nền badge vai trò / cảnh báo mạng LAN / trạng thái chờ duyệt | Chữ `#78350F` hoặc `#1E293B` đạt > 6.5:1 |
| `--gba-gold-ink` | `#78350F` | Chữ tiêu đề cảnh báo/nhãn vàng trên nền sáng | Đạt > 7.0:1 trên `#FEF3C7` & `#FFFDF5` |
| `--gba-success` | `#15803D` | Nút Emerald (`Xuất bản`), badge `Hoạt động / Đã xuất bản` có chữ trắng | Chữ `#FFFFFF` trên `#15803D` đạt ~4.66:1 (vượt chuẩn 4.5:1) |
| `--gba-success-bar` | `#16A34A` | Thanh tiến độ RPG HP Bar & icon đồ họa (chỉ dùng cho thành phần phi văn bản >= 3:1) | Đạt > 3.0:1 trên `#E7DEC0` cho đồ họa |
| `--gba-success-soft` | `#DCFCE7` | Nền thông báo thành công (`role="status"`) / đáp án đúng | Chữ `#14532D` đạt > 7.5:1 |
| `--gba-success-ink` | `#14532D` | Chữ trong hộp phản hồi đúng / trạng thái thành công | Đạt > 7.5:1 trên `#DCFCE7` |
| `--gba-danger` | `#DC2626` | Nút xóa, vô hiệu hóa, biểu tượng trái tim HP, viền cảnh báo lỗi | Chữ `#FFFFFF` trên `#DC2626` đạt ~4.64:1 |
| `--gba-danger-hover` | `#B91C1C` | Hover nút nguy hiểm Crimson | Chữ `#FFFFFF` đạt ~6.4:1 |
| `--gba-danger-soft` | `#FEE2E2` | Nền hộp thông báo lỗi (`role="alert"`) / đáp án sai | Chữ `#991B1B` đạt > 7.0:1 |
| `--gba-danger-ink` | `#991B1B` | Chữ cảnh báo lỗi trên nền hồng nhạt | Đạt > 7.0:1 |

**Đồng bộ token cũ:** Các biến `:root` cũ (`--color-primary`, `--color-background`, `--color-surface`, `--color-foreground`, `--color-muted`, `--color-border`, `--color-danger`) được cập nhật giá trị tương ứng sang bảng GBA để không vỡ bất kỳ style kế thừa nào.

---

## 4. Kiến trúc Typography & Ngôn ngữ Tiếng Việt (Self-Hosted Offline)

### Kiểm chứng Font Tiếng Việt (Offline LAN)
- Do các font pixel thuần tiếng Anh (`Press Start 2P`, `Pixelify Sans`, `Silkscreen`, `Tiny5`) thiếu dấu thanh tiếng Việt (`ă, â, đ, ê, ô, ơ, ư`), hệ thống sử dụng **`@fontsource/handjet`** (đã kiểm chứng hỗ trợ đầy đủ tập con ký tự `vietnamese` của Google Fonts).
- Bổ sung duy nhất 1 npm dependency mới trong `frontend/package.json`: `@fontsource/handjet`.
- Import trực tiếp các trọng số CSS vào `frontend/src/style.css`:
  - `@fontsource/handjet/500.css`
  - `@fontsource/handjet/600.css`
  - `@fontsource/handjet/700.css`
  - `@fontsource/handjet/800.css`
  - Kết hợp bộ font body hiện hữu: `@fontsource/be-vietnam-pro/{400,500,600,700}.css` và `@fontsource/noto-sans/{400,500,600,700}.css`.
- Khi build Vite (`bun run build`), toàn bộ file `.woff2` nằm trong `dist/assets/` và phục vụ trực tiếp qua Nginx trong mạng LAN.

### Phân vai chữ (`--font-pixel` vs `--font-sans` vs `font-mono`)
Khai báo trong `@theme` của Tailwind CSS v4 (`frontend/src/style.css`):
- `--font-pixel: "Handjet", "Be Vietnam Pro", system-ui, sans-serif;`
- `--font-sans: "Be Vietnam Pro", "Noto Sans", system-ui, -apple-system, sans-serif;`

Quy tắc sử dụng bắt buộc:
1. **`font-pixel` (`Handjet`)** — chỉ dùng cho bề mặt mang tính "arcade HUD / game chrome":
   - Logo thương hiệu `COBHAM QUIZ`, nhãn điều hướng Navbar.
   - Tiêu đề màn hình lớn (`h1`, `h2` của Hero, hộp thoại RPG, header modal, tên tab `AdminDashboardView` & `HomeView`).
   - Nút CTA chính/phụ, chip danh mục/vai trò/trạng thái (`.gba-badge`), huy hiệu ký tự lựa chọn (`A`, `B`, `C`, `D`), bộ đếm số lượng câu hỏi / tiến độ (`1 / 120`, `12 CÂU`).
   - Kích thước tối thiểu `14px` cho badge và `>= 18px` cho tiêu đề/CTA để nét pixel không bị vỡ trên màn hình mật độ thấp; luôn thêm `tracking-[0.02em]` giúp dấu tiếng Việt thoáng, không dính chữ.
2. **`font-sans` (`Be Vietnam Pro`)** — mặc định cho toàn bộ `body`:
   - Đề bài câu hỏi (`legend`, `p`), nội dung phương án trả lời, mô tả bộ đề, hướng dẫn biểu mẫu.
   - Tất cả ô nhập liệu (`input`, `textarea`, `select`), thông báo lỗi/phản hồi (`role="alert"`, `role="status"`), nội dung bảng quản trị (`UserManagementPanel`, `CategoryManagerPanel`).
   - Cỡ chữ tối thiểu `14px` (`text-sm`) đến `16px` (`text-base`) với `leading-relaxed` (`1.5`–`1.6`).
3. **`font-mono`** — dùng cho URL mạng LAN (`joinBaseUrl`), slug danh mục, mã hành động và timestamp trong `AuditLogPanel`, thẻ JSON Import/Export.

---

## 5. Thư viện CSS Primitives (`.gba-*`) & Trợ năng (A11y / Motion)

Tất cả class dùng chung được định nghĩa dưới `@layer components` trong file mới `frontend/src/shared/styles/gba-theme.css` (được `@import "./shared/styles/gba-theme.css";` trong `frontend/src/style.css`) nhằm tránh lặp lại chuỗi utility Tailwind dài dòng trên 24 file `.vue`.

### Bộ Primitives Cốt lõi
1. **`.gba-bg-grid`**: Nền trang `#F6F1DC` phủ lưới chấm pixel CSS `background-image: radial-gradient(rgba(30, 41, 59, 0.08) 1px, transparent 1px); background-size: 16px 16px;`.
2. **`.gba-panel`**: Khối bề mặt chuẩn GBA: `rounded-none border-[3px] border-[#1E293B] bg-[#FFFDF5] shadow-[4px_4px_0_#1E293B]`.
3. **`.gba-panel-muted`**: Khối lõm/lớp nền phụ: `rounded-none border-2 border-[#1E293B] bg-[#E7DEC0]`.
4. **`.gba-dialog`**: Hộp thoại RPG hai lớp viền cho Hero banner, thẻ Login/Register/Guest, Modal xem trước & Import/Export:
   - `rounded-none border-[3px] border-[#1E293B] bg-[#FFFDF5] shadow-[inset_0_0_0_4px_#E7DEC0,6px_6px_0_#1E293B]` (viền trong cát ấm 4px + bóng pixel cứng 6px).
5. **`.gba-btn` + Biến thể màu**:
   - Hình học: `inline-flex min-h-11 items-center justify-center gap-2 rounded-none border-[3px] border-[#1E293B] px-4 py-2 font-pixel text-base font-bold tracking-[0.02em] shadow-[3px_3px_0_#1E293B] transition-transform duration-75`.
   - Tương tác nhấn kiểu phím máy bấm: `hover:-translate-x-[1px] hover:-translate-y-[1px] hover:shadow-[4px_4px_0_#1E293B] active:translate-x-[2px] active:translate-y-[2px] active:shadow-[1px_1px_0_#1E293B] disabled:opacity-50 disabled:cursor-not-allowed disabled:transform-none`.
   - Biến thể:
     - `.gba-btn-primary`: nền `#2563EB`, chữ `#FFFFFF`, hover `#1D4ED8`.
     - `.gba-btn-gold`: nền `#F59E0B`, chữ `#1E293B`, hover `#D97706`.
     - `.gba-btn-emerald`: nền `#15803D`, chữ `#FFFFFF`, hover `#166534`.
     - `.gba-btn-danger`: nền `#DC2626`, chữ `#FFFFFF`, hover `#B91C1C`.
     - `.gba-btn-secondary`: nền `#FFFDF5`, chữ `#1E293B`, hover `#E7DEC0`.
     - `.gba-btn-ghost`: `border-2 shadow-[2px_2px_0_#1E293B]`, nền `#E7DEC0`, chữ `#1E293B`, hover `#FFFDF5`.
6. **`.gba-input`, `.gba-select`, `.gba-textarea`**:
   - `min-h-11 w-full rounded-none border-[2.5px] border-[#1E293B] bg-[#FFFDF5] px-3 py-2 font-sans text-sm text-[#1E293B] shadow-[inset_2px_2px_0_#E7DEC0]`.
   - Focus: viền chuyển `#2563EB` kèm vòng sáng cứng không mờ `box-shadow: 0 0 0 2px #2563EB; outline: none;`.
7. **`.gba-tab`**: `min-h-11 rounded-none border-[3px] border-[#1E293B] px-4 py-2 font-pixel text-base font-bold tracking-[0.02em]`. Active dùng Cobalt `#2563EB` + `#FFFFFF` + `shadow-[2px_2px_0_#1E293B]`; Inactive dùng `#E7DEC0` + `#1E293B` (hover `#FFFDF5`).
8. **`.gba-badge` (+ `-cobalt`, `-gold`, `-emerald`, `-crimson`, `-neutral`)**: `inline-flex items-center gap-1.5 rounded-none border-2 border-[#1E293B] px-2.5 py-0.5 font-pixel text-sm font-bold leading-tight`.
9. **`.gba-progress-track` & `.gba-progress-fill`**: Thanh HP/Tiến độ chia đốt RPG (`border-[3px] border-[#1E293B] bg-[#E7DEC0] h-4`, lõi `#16A34A` kèm vạch chia đốt `repeating-linear-gradient(90deg, transparent, transparent 14px, rgba(30,41,59,0.22) 14px, rgba(30,41,59,0.22) 16px)`).
10. **`.gba-table-wrap` & `.gba-table`**: Viền ngoài `3px solid #1E293B`, `thead` nền `#E7DEC0` chữ `font-pixel text-base uppercase text-[#1E293B]`, đường kẻ hàng `2px solid #D6CCA9`, hover hàng `#FEF9E7`.
11. **`.gba-alert` (`-error`, `-warn`, `-success`)**: Khối thông báo viền `3px` tương ứng `#DC2626`/`#FEE2E2`/`#991B1B`, `#D97706`/`#FEF3C7`/`#78350F`, `#15803D`/`#DCFCE7`/`#14532D`.

### Quy tắc Trợ năng & Chuyển động (Accessibility & Motion)
- **Kích thước chạm (`>= 44×44px`):** Toàn bộ button, tab, link điều hướng, nút đóng modal và nút di chuyển/xóa câu hỏi đảm bảo `min-h-11` (và `min-w-11` đối với icon buttons).
- **Focus bàn phím:** Toàn bộ phần tử tương tác giữ `:focus-visible` rõ nét (`outline: 3px solid #2563EB; outline-offset: 2px;`).
- **Animation giật bậc & Reduced Motion:**
  - Con trỏ RPG `.gba-cursor-blink` nhấp nháy bằng `animation: gba-blink 900ms steps(2, end) infinite;`.
  - `@media (prefers-reduced-motion: reduce)` trong `style.css` vô hiệu hóa mọi hiệu ứng nhấp nháy và dịch chuyển press, giữ chuyển trạng thái tức thì (`0.01ms`).

---

## 6. Hệ thống Biểu tượng Pixel (`PixelIcon.vue`) & Luật Kết hợp Lucide

Tạo component `frontend/src/shared/components/PixelIcon.vue` hiển thị các sprite vector lưới `16x16` (`viewBox="0 0 16 16"`, `shape-rendering="crispEdges"`, chỉ dùng các `<rect>` tọa độ nguyên, zero ảnh PNG rời, đổi màu linh hoạt theo palette GBA).

### Bộ Sprite Đóng gói (`PixelIconName`)
```ts
export type PixelIconName =
  | 'controller' // Tay cầm/máy GBA — logo & nút Chơi/Khám phá
  | 'star'       // Ngôi sao vàng — huy hiệu nổi bật / Hero
  | 'coin'       // Đồng xu — điểm số / huy hiệu thưởng
  | 'heart'      // Trái tim Crimson — lượt chơi / trạng thái
  | 'trophy'     // Cúp vàng — tổng kết xem trước / bảng xếp hạng
  | 'scroll'     // Cuộn giấy RPG — bộ đề & số lượng câu hỏi
  | 'shield'     // Khiên Cobalt/Gold — trang Quản trị & chính sách bảo mật
  | 'book'       // Sách mở — danh mục học tập
  | 'bolt'       // Tia chớp Gold — Tham gia nhanh / Khách LAN
  | 'sound-on'   // Loa 8-bit đang bật sóng âm
  | 'sound-off'  // Loa 8-bit kèm dấu X tắt tiếng
  | 'cursor'     // Mũi tên tam giác RPG (▶) — mục đang chọn
```
- Props chuẩn: `name: PixelIconName`, `size?: 'sm' | 'md' | 'lg'` (lần lượt `16px`, `24px`, `32px` — bội số nguyên của lưới `16` để không bị nhòe pixel), `decorative?: boolean` (mặc định `true` gắn `aria-hidden="true"`).

### Luật Kết hợp với `lucide-vue-next`
- **`<PixelIcon>`** đảm nhiệm các điểm nhấn nhận diện game: thương hiệu Navbar, Hero emblem, tiêu đề các card thống kê/quản trị, thẻ danh mục chính, con trỏ `▶` trong lựa chọn trắc nghiệm, và nút bật/tắt SFX.
- **`lucide-vue-next`** (giữ `stroke-width="2.25"` để nét dày cứng cáp đồng bộ với viền pixel) đảm nhiệm các nút thao tác CRUD dày đặc trong Quiz Builder và bảng Admin: `Plus`, `Pencil`, `Trash2`, `Upload`, `Download`, `Search`, `ArrowUp`, `ArrowDown`, `GripVertical`, `Save`, `Eye`, `X`, `Check`.

---

## 7. Âm thanh 8-bit Tổng hợp (`useRetroSfx.ts` — Web Audio API)

Tạo module `frontend/src/shared/audio/useRetroSfx.ts` có JSDoc đầy đủ, **không phụ thuộc bất kỳ file `.mp3` / `.wav` nào**.

### Thiết kế Trạng thái & Lưu trữ
- Biến trạng thái singleton reactive `isMuted = ref<boolean>(readInitialMutedState())` chia sẻ đồng nhất giữa nút toggle trên `App.vue` và mọi view con.
- Key lưu trữ `localStorage`: `'cobham.sfx.muted'` (`'1'` = tắt tiếng, `'0'` hoặc chưa thiết lập = **bật mặc định** ở âm lượng rất êm).
- Độ lớn an toàn: Giới hạn `GainNode` đỉnh tối đa `<= 0.05` (square wave) hoặc `<= 0.07` (triangle wave), giảm tuyến tính về `0.0001` cuối nốt để tránh tiếng tách (pop/click) trong môi trường phòng học/văn phòng.

### API & Nốt Chiptune
| Hàm xuất | Hình sóng & Cao độ | Thời lượng | Điểm kích hoạt trong UI |
|---|---|---|---|
| `playSelect()` | `square`, nhảy bậc `660Hz -> 880Hz` | ~55ms | Chọn phương án câu hỏi (`SingleChoice`, `MultipleChoice`, `TrueFalse`, `Matching`), chuyển tab (`HomeView`, `AdminDashboardView`), bật âm thanh từ trạng thái tắt |
| `playSuccess()` | `triangle`, arpeggio `523.25Hz (C5) -> 659.25Hz (E5) -> 783.99Hz (G5)` | ~180ms | Kiểm tra đáp án Đúng trong `QuizPreviewModal`, lưu/xuất bản bộ đề thành công |
| `playError()` | `square`, giật xuống `220Hz -> 155Hz` | ~130ms | Kiểm tra đáp án Sai trong `QuizPreviewModal`, xuất hiện lỗi kiểm tra dữ liệu |
| `playNav()` | `triangle`, nốt gõ nhẹ `480Hz` | ~35ms | Nhấn các nút mở hộp thoại / CTA chuyển trang |
| `toggleMute()` | Đảo `isMuted`, ghi `localStorage`, phát `playSelect()` nếu vừa bật ON | — | Nút loa `data-testid="sfx-toggle"` trên Header `App.vue` |

### An toàn Môi trường (Graceful Degradation)
- Khởi tạo `AudioContext` lazy duy nhất một lần trong lần tương tác đầu tiên của người dùng (`audioCtx.resume()` nếu ở trạng thái `'suspended'`).
- Nếu chạy trong SSR, môi trường test `Vitest`/`happy-dom` không có `AudioContext`/`webkitAudioContext`, hoặc trình duyệt chặn âm thanh: hàm bắt ngoại lệ `try/catch` và trả về im lặng (safe no-op), không bao giờ làm hỏng test hay throw error ra giao diện.

---

## 8. Quy hoạch Chuyển đổi Từng Module (Toàn bộ 24 `.vue` + Phase 3–4)

### 8.1. `frontend/src/shared/i18n/vi.ts` & `frontend/src/App.vue`
- Bổ sung vào `vi.ts`:
  - `'nav.soundOn': 'Âm thanh 8-bit đang bật'`
  - `'nav.soundOff': 'Âm thanh 8-bit đang tắt'`
  - `'nav.soundShort': 'SFX'`
  - Không thay đổi hay làm sai lệch các khóa i18n hiện có.
- **`App.vue`**:
  - Bao bọc ứng dụng bằng nền `.gba-bg-grid min-h-screen text-[#1E293B]`.
  - Thanh Header đổi sang cartridge bar: `border-b-[3px] border-[#1E293B] bg-[#FFFDF5]`.
  - Logo bên trái: khối vuông `.gba-panel bg-[#2563EB] text-white h-10 w-10` chứa `<PixelIcon name="controller" size="md" />` + chữ `COBHAM QUIZ` dùng `font-pixel text-xl font-extrabold uppercase`.
  - Các nút nav (`Trang chủ`, `Quản trị hệ thống`, `Tham gia nhanh`, `Đăng ký`, `Đăng nhập`): giữ nguyên route paths, sử dụng `.gba-btn-ghost` hoặc active Cobalt `bg-[#2563EB] text-white border-[2px] border-[#1E293B] shadow-[2px_2px_0_#1E293B]`, giữ `min-h-11`.
  - Cụm phải header: nút bật/tắt SFX (`data-testid="sfx-toggle"`, `aria-pressed="!isMuted"`, hiển thị `<PixelIcon :name="isMuted ? 'sound-off' : 'sound-on'" size="sm" />` + nhãn `SFX` `font-pixel`), badge user + role dùng `.gba-badge` nền `#FEF3C7` với tên ngắn gọn, và nút Đăng xuất `.gba-btn-secondary`.
  - Responsive `375px`: Cho phép thanh điều hướng xuống dòng gọn hoặc cuộn an toàn không tràn ngang (`flex-wrap gap-2`, tránh cắt mất nút SFX và nút Đăng nhập/Đăng xuất).

### 8.2. Trang chủ & Danh mục (`modules/dashboard/HomeView.vue`)
- **Hero RPG Quest Banner (`.gba-dialog`):**
  - Nhãn đầu `.gba-badge` Gold (`bg-[#FEF3C7] text-[#78350F]`) kèm `<PixelIcon name="star" size="sm" />`.
  - Tiêu đề `h1` dùng `font-pixel text-2xl sm:text-4xl font-bold text-[#1E293B]`.
  - Mô tả `p` dùng `font-sans` (`Be Vietnam Pro`), dễ đọc trên nền kem `#FFFDF5`.
  - Hàng CTA: `Tạo bộ đề` (`.gba-btn-primary`), `Tham gia nhanh` (`.gba-btn-gold`), `Import/Export` & `Quản trị` (`.gba-btn-secondary`).
- **Thẻ LAN Telemetry (`.gba-panel-muted`):**
  - Viền `3px`, biểu tượng Wifi + địa chỉ `joinBaseUrl` đặt trong khung `bg-[#FFFDF5] border-2 border-[#1E293B] font-mono`, cảnh báo host IP dùng `.gba-alert-warn`.
- **Thanh Tab & Lọc danh mục:**
  - Tab `Khám phá` / `Bộ đề của tôi` dùng `.gba-tab` (gọi `playSelect()` khi đổi tab).
  - Khối thẻ danh mục & thanh filter chip dùng nút pixel (`min-h-11 rounded-none border-2 border-[#1E293B] font-pixel`), active màu Cobalt `#2563EB` + chữ trắng.
  - Ô tìm kiếm `type="search"` và nút tìm kiếm dùng `.gba-input` + `.gba-btn-secondary` (giữ nguyên bộ lọc hiện có, không thêm `<select>` filter mới).
- **Thẻ Bộ đề (Quiz Cartridge Card `.gba-panel`):**
  - Dải pixel màu nhấn trên mép trên card (`h-2 border-b-[3px] border-[#1E293B] bg-[#2563EB]` hoặc `#F59E0B` với bản nháp/công khai).
  - Tên bộ đề `Be Vietnam Pro` `font-bold`, mô tả tối đa 2-3 dòng dễ quét, badge số câu hỏi (`<PixelIcon name="scroll" size="sm" />` + `font-pixel`), trạng thái Công khai/Riêng tư (`.gba-badge`).
  - Cụm nút hành động ở chân card giữ nguyên đúng hai thao tác hiện hữu: `Nhân bản` (`.gba-btn-secondary`) và `Chỉnh sửa` (`.gba-btn-primary`) đảm bảo `min-h-11` (không thêm nút Xóa ở `HomeView` — thao tác xóa giữ nguyên trong `QuizBuilderView` với `.gba-btn-danger`).

### 8.3. Khối Xác thực & Khách (`modules/auth/{LoginView,RegisterView,GuestJoinView}.vue`)
- Khung giữa màn hình (`.gba-dialog p-6 sm:p-8`) với icon pixel đầu thẻ (`controller` / `scroll` / `bolt`) trong ô vuông nền Cobalt/Gold viền đen.
- Thông báo lỗi `role="alert"` dùng `.gba-alert-error`.
- Input dùng `.gba-input` giữ nguyên `name="..."`, `id="..."`, `autocomplete="..."`, `required`.
- Nút submit dùng `.gba-btn-primary` (Login/Register) hoặc `.gba-btn-gold` (GuestJoin).

### 8.4. Bộ 6 Trình Hiển thị Câu hỏi (`modules/question/*.vue`)
- **`QuestionRenderer.vue`**: Giữ nguyên cơ chế dispatch dynamic component, riêng khung `data-test="question-feedback"` dùng `.gba-alert-success` / `.gba-alert-error` kèm `<PixelIcon name="coin" />` (khi đúng) hoặc `<PixelIcon name="heart" />` (khi sai).
- **`SingleChoiceRenderer.vue` & `MultipleChoiceRenderer.vue`**:
  - Nội dung câu hỏi `<legend>` giữ `Be Vietnam Pro` `text-base sm:text-lg font-semibold text-[#1E293B]`.
  - Mỗi đáp án (`role="radio"` / `role="checkbox"`) là một RPG option tile: `min-h-11 rounded-none border-[3px] border-[#1E293B] shadow-[3px_3px_0_#1E293B]`.
  - Khi chưa chọn: nền `#FFFDF5`, hover `#FEF9E7`. Khi đang chọn (`aria-checked="true"`): nền `#DBEAFE`, viền `#2563EB`, ô ký tự `A/B/C/D` đảo sang nền `#2563EB` chữ `#FFFFFF` dùng `font-pixel font-bold`, bên cạnh hiển thị `<PixelIcon name="cursor" size="sm" class="gba-cursor-blink text-[#2563EB]" />`. Chọn gọi `playSelect()`.
- **`TrueFalseRenderer.vue`**:
  - Giữ nguyên `[data-test="tf-true"]` và `[data-test="tf-false"]`. Nút Đúng khi active chuyển viền/nền Emerald (`#DCFCE7` + `#15803D` + chữ `#14532D`), nút Sai khi active chuyển Crimson (`#FEE2E2` + `#DC2626` + chữ `#991B1B`).
- **`ShortAnswerRenderer.vue` & `FillBlankRenderer.vue`**:
  - Input dùng `.gba-input`, phần chỗ trống trong `FillBlankRenderer` hiển thị badge đánh số vị trí điền từ bằng `font-pixel border-2 border-[#1E293B] bg-[#FEF3C7] text-[#78350F]`.
- **`MatchingRenderer.vue`**:
  - Hai cột Ghép đôi là các slot `.gba-panel` / `.gba-panel-muted`, cặp đã nối hiển thị cùng mã số/màu nối rõ (`#DBEAFE` viền Cobalt hoặc `#FEF3C7` viền Gold) bằng chip `font-pixel font-bold` dễ phân biệt không chỉ dựa vào màu sắc.

### 8.5. Trình Soạn Bộ đề & Modals (`modules/quiz/*.vue`)
Giữ nguyên **tuyệt đối toàn bộ** `data-test="..."` và class `.drag-handle` của SortableJS:
- **`QuizBuilderView.vue`**:
  - Thanh công cụ đầu trang `.gba-panel`: nút Quay lại (`.gba-btn-ghost`), tiêu đề + badge trạng thái `.gba-badge`, nút `Import/Export`, `Xem trước`, `Xuất bản` (`.gba-btn-emerald`), `Xóa` (`.gba-btn-danger`).
  - Khối Metadata (`[data-test="metadata-form"]`) & lưới 2 cột (Sidebar + Editor) dùng `.gba-panel` và `.gba-input`/`.gba-select`.
- **`QuestionListSidebar.vue`**:
  - Giữ `listEl` và `.drag-handle` cho `Sortable.create(...)`. Mỗi mục câu hỏi là một cartridge item (`border-2 border-[#1E293B]`); câu đang sửa được tô `#DBEAFE` kèm vạch trái Cobalt `4px`.
  - Nút `[data-test="add-question-btn"]` dùng `.gba-btn-primary`; các nút `move-up-btn-*` / `move-down-btn-*` dùng `.gba-btn-ghost` đảm bảo `min-h-11 min-w-11` (hoặc vùng bấm đủ 44px) để dễ bấm.
- **`TopicManagerPanel.vue` & `QuestionEditorForm.vue`**:
  - Tách nhóm nội dung câu hỏi, danh sách phương án, giải thích đáp án trong các khung `.gba-panel-muted` rõ phân cấp; toàn bộ input/textarea dùng `.gba-input`/`.gba-textarea`; nút Lưu (`[data-test="save-question-btn"]`) dùng `.gba-btn-primary`.
- **`MediaUploader.vue`**:
  - Khung upload nét đứt `3px dashed #1E293B` trên nền `#FFFDF5`, ảnh preview đóng khung `border-[3px] border-[#1E293B]`.
- **`QuizImportExportModal.vue` & `QuizPreviewModal.vue`**:
  - Backdrop `bg-slate-900/65`, khung hộp thoại `.gba-dialog`, thanh header hộp thoại nền `#E7DEC0 border-b-[3px] border-[#1E293B]`.
  - Trong `QuizPreviewModal.vue` (`role="dialog"`): thêm thanh tiến độ câu hỏi `.gba-progress-track` + bộ đếm `font-pixel` (`CÂU 1 / N`). Khi nhấn `[data-test="preview-check-btn"]`, gọi `playSuccess()` nếu đúng hoặc `playError()` nếu sai.

### 8.6. Trang Quản trị Admin (`modules/admin/*.vue`)
Giữ nguyên **tuyệt đối toàn bộ** `data-testid="..."`:
- **`AdminDashboardView.vue`**:
  - Header Command Panel (`.gba-panel`) kèm `<PixelIcon name="shield" size="lg" />`, 4 tab (`tab-policy`, `tab-users`, `tab-categories`, `tab-audit`) dùng `.gba-tab` + gọi `playSelect()`.
- **`AccessPolicyPanel.vue`**:
  - Các `fieldset` chính sách dùng `.gba-panel-muted p-4`, ô chọn radio/checkbox `h-5 w-5 accent-[#2563EB]`, nhãn mô tả dùng `Be Vietnam Pro` tương phản cao, nút Lưu dùng `.gba-btn-primary`.
- **`UserManagementPanel.vue`**:
  - Thanh tìm kiếm + lọc dùng `.gba-input` / `.gba-select`; nút `open-create-user` dùng `.gba-btn-primary`; bảng người dùng dùng `.gba-table-wrap .gba-table`; badge trạng thái `.gba-badge` (`active` Emerald, `pending` Gold, `disabled` Crimson); nút hành động hàng bảng đảm bảo `min-h-11`.
  - Modal tạo user (`create-user-modal`, `role="dialog"`) dùng `.gba-dialog`; form đặt lại mật khẩu inline trong cột thao tác (`resetTargetId === user.id`) giữ nguyên cấu trúc inline nhưng bọc gọn bằng `.gba-panel-muted p-2` kết hợp `.gba-input` và nút lưu `.gba-btn-primary`.
- **`CategoryManagerPanel.vue` & `AuditLogPanel.vue`**:
  - Danh mục dùng `.gba-table` + ô chỉnh sửa inline `.gba-input` giữ nguyên `edit-category-*` / `save-category-*`; Audit log hiển thị dưới dạng nhật ký retro console table (`.gba-table`, cột hành động dùng `.gba-badge`).

### 8.7. Quy ước Kế thừa cho Phase 3 & Phase 4
Mọi view tương lai (Solo Practice, Phòng chờ Host/Guest, Màn hình thi đấu Live WebSocket, Bảng xếp hạng Podium, Cloze/Hotspot, Collections) bắt buộc dùng lại `.gba-panel`, `.gba-dialog`, `.gba-btn-*`, `.gba-progress-track`, `<PixelIcon>`, `useRetroSfx`, và `font-pixel` / `Be Vietnam Pro` — không tái sử dụng palette teal/rounded cũ.

---

## 9. Kiểm thử & Tiêu chuẩn Nghiệm thu (Verification Plan)

1. **Automated Unit Tests (`cd frontend && bun run test`):**
   - Toàn bộ 8 file test hiện có (28 test cases: Router, Stores, Auth/Register, AdminDashboard, QuestionRenderer, QuizBuilder, QuizBuilderModals) **phải pass 100% không nới lỏng assertion**.
   - Bổ sung mới:
     - `frontend/src/shared/audio/useRetroSfx.spec.ts`: kiểm tra đồng bộ `localStorage` `'cobham.sfx.muted'`, hành vi `toggleMute()`, và cơ chế safe no-op khi môi trường không có `AudioContext`.
     - `frontend/src/shared/components/PixelIcon.spec.ts`: kiểm tra render SVG với `shape-rendering="crispEdges"` cho mọi icon hợp lệ trong `PixelIconName`.
2. **Offline Bundle & CSS Build Check (`cd frontend && bun run build`):**
   - Build thành công không lỗi TypeScript/Vite.
   - Kiểm tra `frontend/dist/` có chứa file font `handjet-vietnamese-*.woff2` nội bộ và không xuất hiện URL ngoại tuyến Google Fonts (`fonts.googleapis.com` / `fonts.gstatic.com`).
3. **Kiểm tra Trực quan & Responsive trên Docker LAN Stack:**
   - Rebuild container `frontend` (`docker compose up -d --build frontend`), mở thực tế trên trình duyệt ở độ rộng **Desktop (`1280px`)** và **Mobile (`375px`)** qua các trang: Home, Login, Quiz Builder (+ Preview Modal), Admin Dashboard.
   - Xác nhận: chữ tiếng Việt có dấu hiển thị sắc nét, không lỗi font trên nút/tiêu đề Handjet, không tràn ngang ở `375px`, tương phản rõ nét và nút tắt/bật SFX hoạt động chuẩn.

---

## 10. Các Điểm Đã Chốt Sau Rà Soát (Design Calls Resolved)

1. **Giữ nguyên phạm vi nghiệp vụ ở `HomeView.vue`:** Không tự ý bổ sung nút Xóa đề hay bộ lọc `<select>` mới trong đợt đổi giao diện; chỉ restyle đúng hai nút hành động `Nhân bản` / `Chỉnh sửa`, chip danh mục và thanh tìm kiếm hiện hữu (xóa bộ đề vẫn nằm trong `QuizBuilderView.vue`).
2. **Giữ nguyên form đặt lại mật khẩu inline ở `UserManagementPanel.vue`:** Chỉ nâng cấp kiểu dáng bằng hộp `.gba-panel-muted` gọn trong ô bảng, còn `create-user-modal` giữ nguyên cấu trúc overlay `role="dialog"` với `.gba-dialog`.
3. **Âm thanh 8-bit mặc định bật ở mức âm lượng êm (`gain <= 0.05`):** Khuyến khích cảm giác handheld GBA ngay lần bấm đầu tiên (tuân thủ chính sách gesture trình duyệt), luôn có nút `SFX` trên Navbar để tắt tức thì và lưu vào `localStorage`.


