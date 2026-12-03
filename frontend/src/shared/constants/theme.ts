import {
  DEFAULT_KIT_ID,
  DEFAULT_PERF_LEVEL,
  DEFAULT_THEME_ID,
  PIXEL_THEME_PRESETS,
  type KitId,
  type PerfLevel,
  type ThemePresetId,
} from '@cobham/ui-core'

/** LocalStorage key persisting Cobham Quiz theme preset & performance tier. */
export const QUIZ_THEME_STORAGE_KEY = 'cobham-quiz-ui-theme'

/** Default Cobham UI kit identifier used across Cobham Quiz. */
export const QUIZ_DEFAULT_KIT: KitId = DEFAULT_KIT_ID

/** Default Cyber Arcade theme preset identifier. */
export const QUIZ_DEFAULT_THEME: ThemePresetId = DEFAULT_THEME_ID

/** Default balanced rendering tier for web/desktop clients. */
export const QUIZ_DEFAULT_PERF: PerfLevel = DEFAULT_PERF_LEVEL

/** Selectable Pixel Kit preset descriptor paired with localized label i18n key. */
export interface QuizThemePresetOption {
  /** Registered `@cobham/ui-core` theme preset identifier. */
  value: ThemePresetId
  /** Key in `shared/i18n/vi.ts` describing the preset. */
  labelKey: string
  /** Underlying OS color scheme (`dark` or `light`). */
  colorScheme: 'dark' | 'light'
}

const PRESET_LABEL_KEYS: Record<string, string> = {
  'cyber-dark': 'theme.preset.cyberDark',
  'cyber-light': 'theme.preset.cyberLight',
  'gba-cream': 'theme.preset.gbaCream',
  'retro-studio': 'theme.preset.retroStudio',
}

/** Ordered theme preset options exposed in the shell theme switcher. */
export const QUIZ_THEME_OPTIONS: readonly QuizThemePresetOption[] = Object.values(PIXEL_THEME_PRESETS).map(
  (preset) => ({
    value: preset.id,
    labelKey: PRESET_LABEL_KEYS[preset.id] ?? preset.id,
    colorScheme: preset.colorScheme,
  }),
)

/**
 * Resolves the localized i18n key for a `@cobham/ui-core` theme preset ID.
 *
 * @param presetId Theme preset identifier.
 * @returns Translation key in `shared/i18n/vi.ts`.
 */
export function getThemePresetLabelKey(presetId: ThemePresetId): string {
  return PRESET_LABEL_KEYS[presetId] ?? presetId
}

