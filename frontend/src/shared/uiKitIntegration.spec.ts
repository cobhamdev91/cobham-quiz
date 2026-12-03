import { defineComponent, h, inject } from 'vue'
import { describe, expect, it, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { PIXEL_THEME_PRESETS, type PixelIconName, type ThemePresetId } from '@cobham/ui-core'
import { CobhamUiProvider, ConfirmModal, Modal, PixelIcon, THEME_CTX_KEY } from '@cobham/ui-vue'
import { QUIZ_DEFAULT_KIT, QUIZ_DEFAULT_PERF, QUIZ_THEME_STORAGE_KEY } from '@/shared/constants/theme'

const QUIZ_SPRITE_NAMES: readonly PixelIconName[] = [
  'controller',
  'star',
  'coin',
  'heart',
  'trophy',
  'scroll',
  'shield',
  'book',
  'bolt',
  'sound-on',
  'sound-off',
  'cursor',
]

describe('Cobham UI Kit native integration', () => {
  beforeEach(() => {
    localStorage.clear()
    delete document.documentElement.dataset.cbKit
    delete document.documentElement.dataset.cbTheme
    delete document.documentElement.dataset.cbPerf
  })

  it('switches all 4 PIXEL_THEME_PRESETS and persists data-cb-theme + localStorage cleanly', async () => {
    const Consumer = defineComponent({
      setup() {
        const themeCtx = inject(THEME_CTX_KEY, null)
        return { themeCtx }
      },
      template: '<button data-testid="ctx-probe" type="button">{{ themeCtx?.state.value.theme }}</button>',
    })

    const wrapper = mount(CobhamUiProvider, {
      props: {
        scope: 'root',
        defaultKit: QUIZ_DEFAULT_KIT,
        defaultTheme: 'cyber-dark',
        defaultPerf: QUIZ_DEFAULT_PERF,
        persist: true,
        storageKey: QUIZ_THEME_STORAGE_KEY,
        locale: 'vi',
      },
      slots: {
        default: () => h(Consumer),
      },
    })

    const expectedThemes: ThemePresetId[] = ['cyber-dark', 'cyber-light', 'gba-cream', 'retro-studio']
    expect(Object.keys(PIXEL_THEME_PRESETS).sort()).toEqual([...expectedThemes].sort())

    const childCtx = wrapper.findComponent(Consumer).vm.themeCtx
    expect(childCtx).not.toBeNull()

    for (const preset of expectedThemes) {
      childCtx!.setTheme(preset)
      await wrapper.vm.$nextTick()
      expect(document.documentElement.getAttribute('data-cb-theme')).toBe(preset)
      const persisted = JSON.parse(localStorage.getItem(QUIZ_THEME_STORAGE_KEY) || '{}') as { theme?: string }
      expect(persisted.theme).toBe(preset)
    }

    wrapper.unmount()
  })

  it('renders all 12 quiz sprite icons with crisp 16x16 geometry and accessible attributes', () => {
    for (const name of QUIZ_SPRITE_NAMES) {
      const deco = mount(PixelIcon, { props: { name, size: 16 } }).get('svg')
      expect(deco.attributes('viewBox')).toBe('0 0 16 16')
      expect(deco.attributes('shape-rendering')).toBe('crispEdges')
      expect(deco.attributes('aria-hidden')).toBe('true')
      expect(deco.findAll('rect').length).toBeGreaterThan(0)

      const labeled = mount(PixelIcon, { props: { name, size: 24, label: `Icon ${name}` } }).get('svg')
      expect(labeled.attributes('aria-label')).toBe(`Icon ${name}`)
      expect(labeled.attributes('aria-hidden')).toBeUndefined()
    }
  })

  it('renders accessible @cobham/ui-vue Modal and ConfirmModal emitting confirm, cancel, and update:open', async () => {
    const modalWrapper = mount(Modal, {
      attachTo: document.body,
      props: {
        open: true,
        title: 'Chi tiết',
        description: 'Mô tả modal',
        size: 'md',
      },
      slots: {
        default: '<p>Nội dung</p>',
      },
    })
    await modalWrapper.vm.$nextTick()
    expect(modalWrapper.find('[role="dialog"].cb-dialog').exists()).toBe(true)
    await modalWrapper.get('button[aria-label="Đóng"]').trigger('click')
    expect(modalWrapper.emitted('update:open')?.[0]).toEqual([false])
    modalWrapper.unmount()

    const confirmWrapper = mount(ConfirmModal, {
      attachTo: document.body,
      props: {
        open: true,
        title: 'Xác nhận',
        message: 'Thực hiện thao tác?',
        confirmLabel: 'Đồng ý',
        cancelLabel: 'Hủy',
        danger: true,
      },
    })
    await confirmWrapper.vm.$nextTick()
    await confirmWrapper.get('[data-testid="cb-confirm-ok"]').trigger('click')
    expect(confirmWrapper.emitted('confirm')).toHaveLength(1)

    await confirmWrapper.get('[data-testid="cb-confirm-cancel"]').trigger('click')
    expect(confirmWrapper.emitted('cancel')).toHaveLength(1)
    expect(confirmWrapper.emitted('update:open')?.[0]).toEqual([false])
    confirmWrapper.unmount()
  })

  it('contains zero deleted legacy wrapper files, --cb-px-* tokens, or contrast regressions across Vue/TS sources', () => {
    const sourceFiles = import.meta.glob(['/src/**/*.{vue,ts}', '!/src/**/*.spec.ts'], {
      query: '?raw',
      import: 'default',
      eager: true,
    }) as Record<string, string>

    const removedLegacyFiles = [
      '/src/shared/components/CyberConfirmModal.vue',
      '/src/shared/components/CyberEmptyState.vue',
      '/src/shared/components/CyberModal.spec.ts',
      '/src/shared/components/CyberModal.vue',
      '/src/shared/components/CyberSkeleton.vue',
      '/src/shared/components/PixelIcon.spec.ts',
      '/src/shared/components/PixelIcon.vue',
      '/src/shared/components/pixelIcons.ts',
    ]

    for (const rel of removedLegacyFiles) {
      expect(sourceFiles[rel]).toBeUndefined()
    }

    const entries = Object.entries(sourceFiles).filter(([file]) => !file.endsWith('.spec.ts'))
    expect(entries.length).toBeGreaterThan(20)

    for (const [file, content] of entries) {
      expect(content.length).toBeGreaterThan(0)
      expect(content, `${file} should not reference --cb-px-`).not.toMatch(/--cb-px-/)
      expect(content, `${file} should not import deleted legacy wrappers`).not.toMatch(
        /from\s+['"]@\/shared\/components\/(?:Cyber[A-Za-z0-9]*|PixelIcon|pixelIcons)['"]|cyber-theme\.css/,
      )
      expect(content, `${file} should use --cb-info-fg instead of --cb-info-solid for text/icon foreground`).not.toMatch(
        /(?:^|\s|['":])(?:hover:)?text-\[var\(--cb-info-solid\)\]/,
      )
      expect(content, `${file} should use --cb-*-solid-fg instead of --cb-bg-deep on solid backgrounds`).not.toMatch(
        /bg-\[var\(--cb-(?:primary|info|warn|danger)-solid\)\]\s+text-\[var\(--cb-bg-deep\)\]/,
      )
    }
  })
})
