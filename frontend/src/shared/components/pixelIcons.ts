/**
 * Union of supported 16x16 crisp-pixel sprite icon identifiers.
 */
export const PIXEL_ICON_NAMES = [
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
] as const

/**
 * Supported sprite keys inside `PIXEL_ICON_SPRITES`.
 */
export type PixelIconName = (typeof PIXEL_ICON_NAMES)[number]

/**
 * Single integer rectangle primitive within a 16x16 pixel sprite grid.
 */
export interface PixelRect {
  x: number
  y: number
  w: number
  h: number
  /** Fill color hex/keyword; defaults to `currentColor` when omitted. */
  fill?: string
  opacity?: number
}

const INK = 'var(--cb-px-border-lo)'
const CREAM = 'var(--cb-px-text)'
const SAND = 'var(--cb-px-border-steel)'
const GOLD = 'var(--cb-px-amber)'
const GOLD_SHADE = 'var(--cb-px-orange)'
const GOLD_SHINE = 'var(--cb-px-text)'
const COBALT = 'var(--cb-px-cyan)'
const SKY_SCREEN = 'var(--cb-px-cyan-bg)'
const CRIMSON = 'var(--cb-px-crimson-border)'
const EMERALD = 'var(--cb-px-emerald)'

/**
 * 16x16 coordinate sprite table styled for the 16-Bit Cyber Arcade Grid palette.
 */
export const PIXEL_ICON_SPRITES: Record<PixelIconName, PixelRect[]> = {
  controller: [
    // GBA handheld outer dark outline & shell
    { x: 2, y: 3, w: 12, h: 1, fill: INK },
    { x: 1, y: 4, w: 1, h: 8, fill: INK },
    { x: 14, y: 4, w: 1, h: 8, fill: INK },
    { x: 2, y: 12, w: 12, h: 1, fill: INK },
    { x: 2, y: 4, w: 12, h: 8, fill: CREAM },
    // Recessed screen bezel & LCD panel
    { x: 5, y: 5, w: 6, h: 6, fill: INK },
    { x: 6, y: 6, w: 4, h: 4, fill: SKY_SCREEN },
    { x: 6, y: 6, w: 2, h: 1, fill: CREAM },
    // Left D-pad
    { x: 3, y: 6, w: 1, h: 3, fill: INK },
    { x: 2, y: 7, w: 3, h: 1, fill: INK },
    // Right A/B buttons
    { x: 12, y: 6, w: 1, h: 1, fill: CRIMSON },
    { x: 11, y: 8, w: 1, h: 1, fill: GOLD },
  ],
  star: [
    { x: 7, y: 1, w: 2, h: 2, fill: INK },
    { x: 6, y: 3, w: 4, h: 2, fill: INK },
    { x: 1, y: 5, w: 14, h: 2, fill: INK },
    { x: 2, y: 7, w: 12, h: 2, fill: INK },
    { x: 4, y: 9, w: 8, h: 2, fill: INK },
    { x: 3, y: 11, w: 4, h: 2, fill: INK },
    { x: 9, y: 11, w: 4, h: 2, fill: INK },
    { x: 2, y: 13, w: 3, h: 1, fill: INK },
    { x: 11, y: 13, w: 3, h: 1, fill: INK },
    // Inner gold core
    { x: 7, y: 2, w: 2, h: 3, fill: GOLD },
    { x: 2, y: 6, w: 12, h: 1, fill: GOLD },
    { x: 4, y: 7, w: 8, h: 2, fill: GOLD },
    { x: 5, y: 9, w: 6, h: 1, fill: GOLD },
    { x: 4, y: 10, w: 2, h: 2, fill: GOLD },
    { x: 10, y: 10, w: 2, h: 2, fill: GOLD },
    { x: 3, y: 12, w: 2, h: 1, fill: GOLD },
    { x: 11, y: 12, w: 2, h: 1, fill: GOLD },
    // Shine highlight
    { x: 7, y: 3, w: 1, h: 3, fill: GOLD_SHINE },
    { x: 5, y: 6, w: 2, h: 1, fill: GOLD_SHINE },
  ],
  coin: [
    { x: 5, y: 1, w: 6, h: 1, fill: INK },
    { x: 4, y: 2, w: 1, h: 2, fill: INK },
    { x: 11, y: 2, w: 1, h: 2, fill: INK },
    { x: 3, y: 4, w: 1, h: 8, fill: INK },
    { x: 12, y: 4, w: 1, h: 8, fill: INK },
    { x: 4, y: 12, w: 1, h: 2, fill: INK },
    { x: 11, y: 12, w: 1, h: 2, fill: INK },
    { x: 5, y: 14, w: 6, h: 1, fill: INK },
    { x: 5, y: 2, w: 6, h: 2, fill: GOLD },
    { x: 4, y: 4, w: 8, h: 8, fill: GOLD },
    { x: 5, y: 12, w: 6, h: 2, fill: GOLD },
    // Inner shine and vertical slot
    { x: 5, y: 3, w: 2, h: 3, fill: GOLD_SHINE },
    { x: 7, y: 4, w: 2, h: 8, fill: GOLD_SHADE },
    { x: 7, y: 4, w: 1, h: 7, fill: GOLD_SHINE },
  ],
  heart: [
    { x: 2, y: 2, w: 4, h: 1, fill: INK },
    { x: 10, y: 2, w: 4, h: 1, fill: INK },
    { x: 1, y: 3, w: 1, h: 4, fill: INK },
    { x: 6, y: 3, w: 1, h: 1, fill: INK },
    { x: 9, y: 3, w: 1, h: 1, fill: INK },
    { x: 7, y: 4, w: 2, h: 1, fill: INK },
    { x: 14, y: 3, w: 1, h: 4, fill: INK },
    { x: 2, y: 7, w: 1, h: 2, fill: INK },
    { x: 13, y: 7, w: 1, h: 2, fill: INK },
    { x: 3, y: 9, w: 1, h: 2, fill: INK },
    { x: 12, y: 9, w: 1, h: 2, fill: INK },
    { x: 4, y: 11, w: 2, h: 1, fill: INK },
    { x: 10, y: 11, w: 2, h: 1, fill: INK },
    { x: 6, y: 12, w: 1, h: 1, fill: INK },
    { x: 9, y: 12, w: 1, h: 1, fill: INK },
    { x: 7, y: 13, w: 2, h: 1, fill: INK },
    // Red core
    { x: 2, y: 3, w: 4, h: 4, fill: CRIMSON },
    { x: 10, y: 3, w: 4, h: 4, fill: CRIMSON },
    { x: 6, y: 4, w: 1, h: 3, fill: CRIMSON },
    { x: 9, y: 4, w: 1, h: 3, fill: CRIMSON },
    { x: 7, y: 5, w: 2, h: 8, fill: CRIMSON },
    { x: 3, y: 7, w: 10, h: 2, fill: CRIMSON },
    { x: 4, y: 9, w: 8, h: 2, fill: CRIMSON },
    { x: 6, y: 11, w: 4, h: 1, fill: CRIMSON },
    // Pixel glint
    { x: 3, y: 4, w: 2, h: 1, fill: CREAM },
    { x: 3, y: 5, w: 1, h: 1, fill: CREAM },
  ],
  trophy: [
    // Bowl outline & handles
    { x: 4, y: 2, w: 8, h: 1, fill: INK },
    { x: 3, y: 3, w: 1, h: 5, fill: INK },
    { x: 12, y: 3, w: 1, h: 5, fill: INK },
    { x: 1, y: 3, w: 2, h: 1, fill: INK },
    { x: 13, y: 3, w: 2, h: 1, fill: INK },
    { x: 1, y: 4, w: 1, h: 2, fill: INK },
    { x: 14, y: 4, w: 1, h: 2, fill: INK },
    { x: 2, y: 6, w: 1, h: 1, fill: INK },
    { x: 13, y: 6, w: 1, h: 1, fill: INK },
    { x: 4, y: 8, w: 8, h: 1, fill: INK },
    // Stem & pedestal
    { x: 7, y: 9, w: 2, h: 2, fill: INK },
    { x: 5, y: 11, w: 6, h: 1, fill: INK },
    { x: 4, y: 12, w: 8, h: 2, fill: INK },
    // Gold fill
    { x: 4, y: 3, w: 8, h: 5, fill: GOLD },
    { x: 5, y: 4, w: 2, h: 3, fill: GOLD_SHINE },
    { x: 2, y: 4, w: 1, h: 2, fill: GOLD },
    { x: 13, y: 4, w: 1, h: 2, fill: GOLD },
    { x: 5, y: 12, w: 6, h: 1, fill: GOLD_SHADE },
  ],
  scroll: [
    { x: 3, y: 1, w: 11, h: 1, fill: INK },
    { x: 2, y: 2, w: 1, h: 11, fill: INK },
    { x: 13, y: 2, w: 1, h: 11, fill: INK },
    { x: 3, y: 13, w: 10, h: 1, fill: INK },
    // Roll curls top & bottom
    { x: 3, y: 2, w: 10, h: 2, fill: SAND },
    { x: 3, y: 4, w: 10, h: 8, fill: CREAM },
    { x: 3, y: 11, w: 10, h: 2, fill: SAND },
    { x: 1, y: 11, w: 1, h: 2, fill: INK },
    { x: 14, y: 2, w: 1, h: 2, fill: INK },
    // Writing lines
    { x: 5, y: 5, w: 6, h: 1, fill: COBALT },
    { x: 5, y: 7, w: 6, h: 1, fill: INK },
    { x: 5, y: 9, w: 4, h: 1, fill: INK },
  ],
  shield: [
    { x: 3, y: 1, w: 10, h: 1, fill: INK },
    { x: 2, y: 2, w: 1, h: 6, fill: INK },
    { x: 13, y: 2, w: 1, h: 6, fill: INK },
    { x: 3, y: 8, w: 1, h: 3, fill: INK },
    { x: 12, y: 8, w: 1, h: 3, fill: INK },
    { x: 4, y: 11, w: 2, h: 2, fill: INK },
    { x: 10, y: 11, w: 2, h: 2, fill: INK },
    { x: 6, y: 13, w: 4, h: 1, fill: INK },
    { x: 7, y: 14, w: 2, h: 1, fill: INK },
    // Cobalt face + gold crest cross
    { x: 3, y: 2, w: 10, h: 6, fill: COBALT },
    { x: 4, y: 8, w: 8, h: 3, fill: COBALT },
    { x: 6, y: 11, w: 4, h: 2, fill: COBALT },
    { x: 7, y: 3, w: 2, h: 8, fill: GOLD },
    { x: 4, y: 5, w: 8, h: 2, fill: GOLD },
    { x: 7, y: 4, w: 1, h: 2, fill: GOLD_SHINE },
  ],
  book: [
    { x: 1, y: 3, w: 14, h: 1, fill: INK },
    { x: 1, y: 4, w: 1, h: 9, fill: INK },
    { x: 14, y: 4, w: 1, h: 9, fill: INK },
    { x: 2, y: 12, w: 12, h: 1, fill: INK },
    { x: 7, y: 4, w: 2, h: 9, fill: INK },
    // Left & right pages
    { x: 2, y: 4, w: 5, h: 8, fill: CREAM },
    { x: 9, y: 4, w: 5, h: 8, fill: SAND },
    // Lines + emerald ribbon
    { x: 3, y: 5, w: 3, h: 1, fill: COBALT },
    { x: 3, y: 7, w: 3, h: 1, fill: INK },
    { x: 10, y: 5, w: 3, h: 1, fill: INK },
    { x: 10, y: 7, w: 3, h: 1, fill: INK },
    { x: 11, y: 9, w: 2, h: 4, fill: EMERALD },
  ],
  bolt: [
    { x: 8, y: 1, w: 4, h: 1, fill: INK },
    { x: 7, y: 2, w: 1, h: 2, fill: INK },
    { x: 11, y: 2, w: 1, h: 2, fill: INK },
    { x: 5, y: 4, w: 2, h: 2, fill: INK },
    { x: 9, y: 4, w: 2, h: 2, fill: INK },
    { x: 3, y: 6, w: 2, h: 3, fill: INK },
    { x: 10, y: 6, w: 3, h: 1, fill: INK },
    { x: 12, y: 7, w: 1, h: 2, fill: INK },
    { x: 5, y: 9, w: 2, h: 1, fill: INK },
    { x: 10, y: 9, w: 2, h: 2, fill: INK },
    { x: 5, y: 10, w: 1, h: 4, fill: INK },
    { x: 8, y: 11, w: 2, h: 2, fill: INK },
    { x: 6, y: 13, w: 2, h: 2, fill: INK },
    // Gold bolt interior
    { x: 8, y: 2, w: 3, h: 2, fill: GOLD },
    { x: 7, y: 4, w: 2, h: 2, fill: GOLD },
    { x: 5, y: 6, w: 5, h: 3, fill: GOLD },
    { x: 7, y: 7, w: 5, h: 2, fill: GOLD_SHINE },
    { x: 7, y: 9, w: 3, h: 2, fill: GOLD },
    { x: 6, y: 10, w: 2, h: 3, fill: GOLD },
  ],
  'sound-on': [
    // Speaker body (inherits currentColor)
    { x: 2, y: 6, w: 2, h: 4 },
    { x: 4, y: 5, w: 2, h: 6 },
    { x: 6, y: 3, w: 2, h: 10 },
    // Sound arcs
    { x: 10, y: 5, w: 1, h: 6 },
    { x: 12, y: 3, w: 1, h: 2 },
    { x: 13, y: 5, w: 1, h: 6 },
    { x: 12, y: 11, w: 1, h: 2 },
  ],
  'sound-off': [
    // Speaker body (inherits currentColor)
    { x: 2, y: 6, w: 2, h: 4 },
    { x: 4, y: 5, w: 2, h: 6 },
    { x: 6, y: 3, w: 2, h: 10 },
    // Crisp crimson mute X
    { x: 10, y: 5, w: 1, h: 1, fill: CRIMSON },
    { x: 14, y: 5, w: 1, h: 1, fill: CRIMSON },
    { x: 11, y: 6, w: 1, h: 1, fill: CRIMSON },
    { x: 13, y: 6, w: 1, h: 1, fill: CRIMSON },
    { x: 12, y: 7, w: 1, h: 2, fill: CRIMSON },
    { x: 11, y: 9, w: 1, h: 1, fill: CRIMSON },
    { x: 13, y: 9, w: 1, h: 1, fill: CRIMSON },
    { x: 10, y: 10, w: 1, h: 1, fill: CRIMSON },
    { x: 14, y: 10, w: 1, h: 1, fill: CRIMSON },
  ],
  cursor: [
    // Classic RPG right-pointing triangle (inherits currentColor)
    { x: 4, y: 2, w: 2, h: 12 },
    { x: 6, y: 3, w: 2, h: 10 },
    { x: 8, y: 5, w: 2, h: 6 },
    { x: 10, y: 7, w: 2, h: 2 },
  ],
}
