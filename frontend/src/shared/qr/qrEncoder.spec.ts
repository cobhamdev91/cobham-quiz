import { describe, expect, it } from 'vitest'
import { encodeQrMatrix, encodeQrSvg } from './qrEncoder'

describe('pure TS ISO/IEC 18004 QR encoder', () => {
  it('encodes LAN join URLs with deterministic matrix dimensions and corner finder signatures', () => {
    const { size, modules } = encodeQrMatrix('http://192.168.1.50/rooms/AB12CD')
    expect(size).toBeGreaterThanOrEqual(25)
    expect(modules.length).toBe(size * size)

    // Verify top-left 7x7 finder outer border and 3x3 solid dark core.
    for (let i = 0; i < 7; i++) {
      expect(modules[i]).toBe(1)
      expect(modules[6 * size + i]).toBe(1)
      expect(modules[i * size]).toBe(1)
      expect(modules[i * size + 6]).toBe(1)
    }
    expect(modules[2 * size + 2]).toBe(1)
    expect(modules[3 * size + 3]).toBe(1)
    // Verify separator ring right outside top-left finder is white (0).
    for (let i = 0; i < 8; i++) {
      expect(modules[7 * size + i]).toBe(0)
      expect(modules[i * size + 7]).toBe(0)
    }
    // Verify dark module exists at bottom-left left of version/format band.
    expect(modules[(size - 8) * size + 8]).toBe(1)
  })

  it('produces valid crispEdges SVG markup across Version 1 to multi-block URLs', () => {
    const shortSvg = encodeQrSvg('HI')
    expect(shortSvg).toContain('viewBox="0 0 29 29"')
    expect(shortSvg).toContain('shape-rendering="crispEdges"')
    expect(shortSvg).toContain('<path fill="#1E293B"')

    const longSvg = encodeQrSvg('https://quiz.cobham.local/rooms/ABCDEF?invite=long-room-session-parameter-1234567890')
    expect(longSvg).toContain('<svg ')
    expect(longSvg.endsWith('</svg>')).toBe(true)
  })

  it('preserves final byte cleanly at ISO Version 1-9 exact capacity boundaries (14, 26, 42 bytes)', () => {
    for (const prefixLen of [13, 25, 41]) {
      const a = 'A'.repeat(prefixLen) + '1'
      const b = 'A'.repeat(prefixLen) + '2'
      const mA = encodeQrMatrix(a)
      const mB = encodeQrMatrix(b)
      expect(mA.modules.some((val, idx) => val !== mB.modules[idx])).toBe(true)
    }
  })
})
