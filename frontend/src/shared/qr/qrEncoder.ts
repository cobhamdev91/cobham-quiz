/**
 * Zero-dependency pure TypeScript ISO/IEC 18004 Byte-mode QR Code matrix & SVG encoder (Versions 1..10, EC Level M).
 */

interface VersionSpec {
  version: number
  size: number
  ecPerBlock: number
  g1Blocks: number
  g1DataCw: number
  g2Blocks: number
  g2DataCw: number
  alignCenters: number[]
}

// ISO/IEC 18004 Error Correction Level M parameters for Versions 1..10 (up to 213 UTF-8 bytes capacity).
const VERSION_TABLE: VersionSpec[] = [
  { version: 1, size: 21, ecPerBlock: 10, g1Blocks: 1, g1DataCw: 16, g2Blocks: 0, g2DataCw: 0, alignCenters: [] },
  { version: 2, size: 25, ecPerBlock: 16, g1Blocks: 1, g1DataCw: 28, g2Blocks: 0, g2DataCw: 0, alignCenters: [6, 18] },
  { version: 3, size: 29, ecPerBlock: 26, g1Blocks: 1, g1DataCw: 44, g2Blocks: 0, g2DataCw: 0, alignCenters: [6, 22] },
  { version: 4, size: 33, ecPerBlock: 18, g1Blocks: 2, g1DataCw: 32, g2Blocks: 0, g2DataCw: 0, alignCenters: [6, 26] },
  { version: 5, size: 37, ecPerBlock: 24, g1Blocks: 2, g1DataCw: 43, g2Blocks: 0, g2DataCw: 0, alignCenters: [6, 30] },
  { version: 6, size: 41, ecPerBlock: 16, g1Blocks: 4, g1DataCw: 27, g2Blocks: 0, g2DataCw: 0, alignCenters: [6, 34] },
  { version: 7, size: 45, ecPerBlock: 18, g1Blocks: 4, g1DataCw: 31, g2Blocks: 0, g2DataCw: 0, alignCenters: [6, 22, 38] },
  { version: 8, size: 49, ecPerBlock: 22, g1Blocks: 2, g1DataCw: 38, g2Blocks: 2, g2DataCw: 39, alignCenters: [6, 24, 42] },
  { version: 9, size: 53, ecPerBlock: 22, g1Blocks: 3, g1DataCw: 36, g2Blocks: 2, g2DataCw: 37, alignCenters: [6, 26, 46] },
  { version: 10, size: 57, ecPerBlock: 26, g1Blocks: 4, g1DataCw: 43, g2Blocks: 1, g2DataCw: 44, alignCenters: [6, 28, 50] },
]

// Precompute GF(256) tables modulo x^8 + x^4 + x^3 + x^2 + 1 (0x11d).
const GF_EXP = new Uint8Array(512)
const GF_LOG = new Uint8Array(256)
;(function initGaloisTables() {
  let x = 1
  for (let i = 0; i < 255; i++) {
    GF_EXP[i] = x
    GF_LOG[x] = i
    x <<= 1
    if (x & 0x100) x ^= 0x11d
  }
  for (let i = 255; i < 512; i++) {
    GF_EXP[i] = GF_EXP[i - 255]
  }
})()

function gfMul(a: number, b: number): number {
  if (a === 0 || b === 0) return 0
  return GF_EXP[GF_LOG[a]! + GF_LOG[b]!]!
}

function buildGeneratorPoly(degree: number): Uint8Array {
  let poly: Uint8Array = new Uint8Array([1])
  for (let i = 0; i < degree; i++) {
    const next = new Uint8Array(poly.length + 1)
    const factor = GF_EXP[i]!
    for (let j = 0; j < poly.length; j++) {
      next[j] = (next[j] ?? 0) ^ poly[j]!
      next[j + 1] = (next[j + 1] ?? 0) ^ gfMul(poly[j]!, factor)
    }
    poly = next
  }
  return poly
}

function computeReedSolomonEc(data: Uint8Array, ecCount: number): Uint8Array {
  const gen = buildGeneratorPoly(ecCount)
  const buffer = new Uint8Array(data.length + ecCount)
  buffer.set(data, 0)
  for (let i = 0; i < data.length; i++) {
    const coeff = buffer[i]!
    if (coeff === 0) continue
    for (let j = 0; j < gen.length; j++) {
      buffer[i + j] = (buffer[i + j] ?? 0) ^ gfMul(gen[j]!, coeff)
    }
  }
  return buffer.slice(data.length)
}

function encodeByteModeData(bytes: Uint8Array, spec: VersionSpec): Uint8Array {
  const totalDataCw = spec.g1Blocks * spec.g1DataCw + spec.g2Blocks * spec.g2DataCw
  const bits: number[] = []
  const pushBits = (val: number, len: number) => {
    for (let i = len - 1; i >= 0; i--) {
      bits.push((val >>> i) & 1)
    }
  }

  // Byte mode indicator (0100) + character count indicator (8 bits for V1..9, 16 bits for V10+).
  pushBits(0b0100, 4)
  pushBits(bytes.length, spec.version <= 9 ? 8 : 16)
  for (const b of bytes) {
    pushBits(b, 8)
  }

  const maxBits = totalDataCw * 8
  const terminatorLen = Math.min(4, maxBits - bits.length)
  for (let i = 0; i < terminatorLen; i++) bits.push(0)
  while (bits.length % 8 !== 0) bits.push(0)

  const out = new Uint8Array(totalDataCw)
  let cwIdx = 0
  for (let i = 0; i < bits.length; i += 8) {
    let val = 0
    for (let b = 0; b < 8; b++) {
      val = (val << 1) | bits[i + b]!
    }
    out[cwIdx++] = val
  }

  const pads = [0xec, 0x11]
  let p = 0
  while (cwIdx < totalDataCw) {
    out[cwIdx++] = pads[p & 1]!
    p++
  }

  // Split blocks, generate Reed-Solomon ECC, and interleave codewords.
  const dataBlocks: Uint8Array[] = []
  const ecBlocks: Uint8Array[] = []
  let offset = 0
  for (let b = 0; b < spec.g1Blocks; b++) {
    const slice = out.slice(offset, offset + spec.g1DataCw)
    dataBlocks.push(slice)
    ecBlocks.push(computeReedSolomonEc(slice, spec.ecPerBlock))
    offset += spec.g1DataCw
  }
  for (let b = 0; b < spec.g2Blocks; b++) {
    const slice = out.slice(offset, offset + spec.g2DataCw)
    dataBlocks.push(slice)
    ecBlocks.push(computeReedSolomonEc(slice, spec.ecPerBlock))
    offset += spec.g2DataCw
  }

  const finalCodewords: number[] = []
  const maxDataLen = Math.max(spec.g1DataCw, spec.g2DataCw)
  for (let i = 0; i < maxDataLen; i++) {
    for (const blk of dataBlocks) {
      if (i < blk.length) finalCodewords.push(blk[i]!)
    }
  }
  for (let i = 0; i < spec.ecPerBlock; i++) {
    for (const blk of ecBlocks) {
      finalCodewords.push(blk[i]!)
    }
  }

  return new Uint8Array(finalCodewords)
}

function buildFunctionGrid(spec: VersionSpec): { modules: Uint8Array; reserved: Uint8Array } {
  const n = spec.size
  const modules = new Uint8Array(n * n)
  const reserved = new Uint8Array(n * n)
  const setFunc = (r: number, c: number, dark: boolean) => {
    if (r < 0 || r >= n || c < 0 || c >= n) return
    const idx = r * n + c
    modules[idx] = dark ? 1 : 0
    reserved[idx] = 1
  }

  const drawFinder = (topR: number, leftC: number) => {
    for (let dr = -1; dr <= 7; dr++) {
      for (let dc = -1; dc <= 7; dc++) {
        const r = topR + dr
        const c = leftC + dc
        if (r < 0 || r >= n || c < 0 || c >= n) continue
        const inSeparator = dr === -1 || dr === 7 || dc === -1 || dc === 7
        const isDark =
          !inSeparator &&
          (dr === 0 ||
            dr === 6 ||
            dc === 0 ||
            dc === 6 ||
            (dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4))
        setFunc(r, c, isDark)
      }
    }
  }

  drawFinder(0, 0)
  drawFinder(0, n - 7)
  drawFinder(n - 7, 0)

  // Alignment patterns
  const centers = spec.alignCenters
  for (const cr of centers) {
    for (const cc of centers) {
      if ((cr === 6 && cc === 6) || (cr === 6 && cc === n - 7) || (cr === n - 7 && cc === 6)) {
        continue
      }
      for (let dr = -2; dr <= 2; dr++) {
        for (let dc = -2; dc <= 2; dc++) {
          const isDark = Math.max(Math.abs(dr), Math.abs(dc)) !== 1
          setFunc(cr + dr, cc + dc, isDark)
        }
      }
    }
  }

  // Timing patterns
  for (let i = 8; i < n - 8; i++) {
    setFunc(6, i, i % 2 === 0)
    setFunc(i, 6, i % 2 === 0)
  }

  // Dark module & reserve format/version areas cleanly
  setFunc(4 * spec.version + 9, 8, true)
  for (let i = 0; i < 9; i++) {
    if (i !== 6) {
      reserved[8 * n + i] = 1
      reserved[i * n + 8] = 1
    }
  }
  for (let i = 0; i < 8; i++) {
    reserved[8 * n + (n - 1 - i)] = 1
    if (n - 1 - i !== 4 * spec.version + 9) {
      reserved[(n - 1 - i) * n + 8] = 1
    }
  }
  if (spec.version >= 7) {
    const vBits = computeBchVersionInfo(spec.version)
    let bitIdx = 0
    for (let i = 0; i < 6; i++) {
      for (let j = 0; j < 3; j++) {
        const dark = ((vBits >>> bitIdx) & 1) === 1
        setFunc(i, n - 11 + j, dark)
        setFunc(n - 11 + j, i, dark)
        bitIdx++
      }
    }
  }

  return { modules, reserved }
}

function computeBchFormatInfo(maskId: number): number {
  // EC Level M = 0b00, combined with 3-bit maskId
  const data = (0b00 << 3) | maskId
  let rem = data << 10
  const gen = 0x537
  for (let i = 14; i >= 10; i--) {
    if ((rem >>> i) & 1) rem ^= gen << (i - 10)
  }
  return ((data << 10) | rem) ^ 0x5412
}

function computeBchVersionInfo(version: number): number {
  let rem = version << 12
  const gen = 0x1f25
  for (let i = 17; i >= 12; i--) {
    if ((rem >>> i) & 1) rem ^= gen << (i - 12)
  }
  return (version << 12) | rem
}

function applyMaskAndFormat(
  baseModules: Uint8Array,
  reserved: Uint8Array,
  codewords: Uint8Array,
  n: number,
  maskId: number,
): Uint8Array {
  const grid = new Uint8Array(baseModules)
  const maskFn = (r: number, c: number): boolean => {
    switch (maskId) {
      case 0:
        return (r + c) % 2 === 0
      case 1:
        return r % 2 === 0
      case 2:
        return c % 3 === 0
      case 3:
        return (r + c) % 3 === 0
      case 4:
        return (Math.floor(r / 2) + Math.floor(c / 3)) % 2 === 0
      case 5:
        return ((r * c) % 2) + ((r * c) % 3) === 0
      case 6:
        return (((r * c) % 2) + ((r * c) % 3)) % 2 === 0
      default:
        return (((r + c) % 2) + ((r * c) % 3)) % 2 === 0
    }
  }

  let cwIdx = 0
  let bitPos = 7
  const totalBits = codewords.length * 8
  let placedBits = 0
  let upward = true

  for (let col = n - 1; col > 0; col -= 2) {
    if (col === 6) col--
    for (let i = 0; i < n; i++) {
      const r = upward ? n - 1 - i : i
      for (const c of [col, col - 1]) {
        if (c < 0 || reserved[r * n + c]) continue
        let bit = 0
        if (placedBits < totalBits) {
          bit = ((codewords[cwIdx]! >>> bitPos) & 1)
          placedBits++
          if (bitPos === 0) {
            cwIdx++
            bitPos = 7
          } else {
            bitPos--
          }
        }
        grid[r * n + c] = bit ^ (maskFn(r, c) ? 1 : 0)
      }
    }
    upward = !upward
  }

  const fmt = computeBchFormatInfo(maskId)
  // Top-left copy: bits 14..9 across (8, 0..5), bit 8 at (8,7), bit 7 at (8,8), bit 6 at (7,8), bits 5..0 up (5..0, 8).
  for (let i = 0; i <= 5; i++) {
    grid[8 * n + i] = (fmt >>> (14 - i)) & 1
    grid[i * n + 8] = (fmt >>> i) & 1
  }
  grid[8 * n + 7] = (fmt >>> 8) & 1
  grid[8 * n + 8] = (fmt >>> 7) & 1
  grid[7 * n + 8] = (fmt >>> 6) & 1

  // Second copy: bits 14..8 down bottom-left col 8 (n-1 .. n-7), bits 7..0 across top-right row 8 (n-8 .. n-1).
  for (let i = 0; i <= 6; i++) {
    grid[(n - 1 - i) * n + 8] = (fmt >>> (14 - i)) & 1
  }
  for (let i = 0; i <= 7; i++) {
    grid[8 * n + (n - 8 + i)] = (fmt >>> (7 - i)) & 1
  }

  return grid
}

function penaltyScore(grid: Uint8Array, n: number): number {
  let score = 0
  // N1: 5+ consecutive same-color modules in row or column
  for (let r = 0; r < n; r++) {
    let runLen = 1
    let colRun = 1
    for (let c = 1; c < n; c++) {
      if (grid[r * n + c] === grid[r * n + c - 1]) runLen++
      else {
        if (runLen >= 5) score += 3 + (runLen - 5)
        runLen = 1
      }
      if (grid[c * n + r] === grid[(c - 1) * n + r]) colRun++
      else {
        if (colRun >= 5) score += 3 + (colRun - 5)
        colRun = 1
      }
    }
    if (runLen >= 5) score += 3 + (runLen - 5)
    if (colRun >= 5) score += 3 + (colRun - 5)
  }
  // N2: 2x2 blocks
  for (let r = 0; r < n - 1; r++) {
    for (let c = 0; c < n - 1; c++) {
      const v = grid[r * n + c]
      if (grid[r * n + c + 1] === v && grid[(r + 1) * n + c] === v && grid[(r + 1) * n + c + 1] === v) {
        score += 3
      }
    }
  }
  // N4: dark ratio balance
  let darkCount = 0
  for (let i = 0; i < grid.length; i++) darkCount += grid[i]!
  const pct = (darkCount * 100) / (n * n)
  const dev = Math.min(Math.abs(Math.floor(pct / 5) * 5 - 50), Math.abs(Math.ceil(pct / 5) * 5 - 50))
  score += Math.floor(dev / 5) * 10
  return score
}

/**
 * Generates an ISO/IEC 18004 Byte-mode QR matrix (1 = dark, 0 = light) using Error Correction Level M.
 */
export function encodeQrMatrix(text: string): { size: number; modules: Uint8Array } {
  const bytes = new TextEncoder().encode(text)
  const spec = VERSION_TABLE.find((v) => {
    const capBytes = v.g1Blocks * v.g1DataCw + v.g2Blocks * v.g2DataCw
    const overhead = v.version <= 9 ? 2 : 3
    return bytes.length + overhead <= capBytes
  }) ?? VERSION_TABLE[VERSION_TABLE.length - 1]!

  const overhead = spec.version <= 9 ? 2 : 3
  const cappedBytes = bytes.slice(0, spec.g1Blocks * spec.g1DataCw + spec.g2Blocks * spec.g2DataCw - overhead)
  const codewords = encodeByteModeData(cappedBytes, spec)
  const { modules: base, reserved } = buildFunctionGrid(spec)

  let bestMask = 0
  let bestGrid = applyMaskAndFormat(base, reserved, codewords, spec.size, 0)
  let bestScore = penaltyScore(bestGrid, spec.size)
  for (let m = 1; m < 8; m++) {
    const candidate = applyMaskAndFormat(base, reserved, codewords, spec.size, m)
    const sc = penaltyScore(candidate, spec.size)
    if (sc < bestScore) {
      bestScore = sc
      bestMask = m
      bestGrid = candidate
    }
  }
  void bestMask
  return { size: spec.size, modules: bestGrid }
}

/**
 * Encodes text into a crisp offline SVG string with 4-module quiet zone and GBA ink foreground (`#1E293B`).
 */
export function encodeQrSvg(text: string, quietZone = 4): string {
  const { size, modules } = encodeQrMatrix(text)
  const total = size + quietZone * 2
  const parts: string[] = []
  for (let r = 0; r < size; r++) {
    let runStart = -1
    for (let c = 0; c <= size; c++) {
      const dark = c < size && modules[r * size + c] === 1
      if (dark && runStart === -1) {
        runStart = c
      } else if (!dark && runStart !== -1) {
        const len = c - runStart
        parts.push(`M${runStart + quietZone},${r + quietZone}h${len}v1h-${len}z`)
        runStart = -1
      }
    }
  }
  return [
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${total} ${total}" shape-rendering="crispEdges" role="img" aria-label="QR Code">`,
    `<rect width="${total}" height="${total}" fill="#FFFFFF"/>`,
    `<path fill="#1E293B" d="${parts.join('')}"/>`,
    '</svg>',
  ].join('')
}
