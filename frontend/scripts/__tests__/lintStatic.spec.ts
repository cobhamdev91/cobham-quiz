import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

const FRONTEND_ROOT = path.resolve(__dirname, '../..')

describe('CSS cascade layering, FPS guardrails, and legacy deletion verification', () => {
  it('removes legacy cyber-theme.css and custom wrappers from disk', () => {
    const removed = [
      'src/shared/styles/cyber-theme.css',
      'src/shared/components/CyberModal.vue',
      'src/shared/components/CyberConfirmModal.vue',
      'src/shared/components/CyberModal.spec.ts',
      'src/shared/components/CyberEmptyState.vue',
      'src/shared/components/CyberSkeleton.vue',
      'src/shared/components/PixelIcon.vue',
      'src/shared/components/pixelIcons.ts',
      'src/shared/components/PixelIcon.spec.ts',
    ]
    for (const rel of removed) {
      expect(fs.existsSync(path.join(FRONTEND_ROOT, rel)), `${rel} must be deleted`).toBe(false)
    }
  })

  it('layers @cobham/ui-core core primitives inside @layer components so Tailwind utilities win', () => {
    const styleCss = fs.readFileSync(path.join(FRONTEND_ROOT, 'src/style.css'), 'utf8')
    expect(styleCss).toContain('@source "../node_modules/@cobham/ui-vue/dist";')
    expect(styleCss).toContain('@import "@cobham/ui-core/core.css" layer(components);')
    expect(styleCss).toContain('@import "@cobham/ui-core/kits/pixel.css";')
    expect(styleCss).toContain('@import "@cobham/ui-core/perf.css";')
    expect(styleCss).toContain('@import "@cobham/ui-vue/tailwind-preset.css";')
    expect(styleCss).not.toContain('@import "@cobham/ui-vue/style.css";')
  })

  it('enforces white QR frame fill/background and reduced-motion / lite-perf cursor disablement in quiz-theme.css', () => {
    const quizThemeCss = fs.readFileSync(path.join(FRONTEND_ROOT, 'src/shared/styles/quiz-theme.css'), 'utf8')
    expect(quizThemeCss).not.toMatch(/--cb-px-/)
    expect(quizThemeCss).not.toMatch(/::-webkit-scrollbar/)
    expect(quizThemeCss).toMatch(/\.cb-qr-bg\s*\{[^}]*fill:\s*#ffffff/)
    expect(quizThemeCss).toMatch(/\.cb-qr-bg\s*\{[^}]*background-color:\s*#ffffff/)
    expect(quizThemeCss).toContain("[data-cb-perf='lite'] .cb-cursor-blink")
    expect(quizThemeCss).toMatch(/@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{[^}]*\.cb-cursor-blink/)

    // Verify comment-stripped reduced-motion wildcard regex ignores subsequent /* comments */
    const withComment = `${quizThemeCss}\n/* comment after media block */`
    const uncommented = withComment.replace(/\/\*[\s\S]*?\*\//g, '')
    expect(uncommented).not.toMatch(/@media[^{]*prefers-reduced-motion[^{]*\{[^}]*\*/)
  })
})

