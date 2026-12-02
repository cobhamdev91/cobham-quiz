import type { FillBlankSegment } from '@/shared/types/question'

const BLANK_TOKEN_RE = /\{\{([a-zA-Z0-9_-]+)\}\}/g

/**
 * Extracts ordered, deduplicated blank identifiers from a fill_blank template string.
 */
export function extractBlankTokens(template: string): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const match of template.matchAll(BLANK_TOKEN_RE)) {
    const id = match[1]?.trim()
    if (id && !seen.has(id)) {
      seen.add(id)
      out.push(id)
    }
  }
  return out
}

/**
 * Splits a fill_blank template string into ordered literal text and blank input segments.
 */
export function parseBlankSegments(template: string): FillBlankSegment[] {
  const out: FillBlankSegment[] = []
  let lastIdx = 0
  for (const match of template.matchAll(BLANK_TOKEN_RE)) {
    const start = match.index ?? 0
    if (start > lastIdx) {
      out.push({ type: 'text', value: template.slice(lastIdx, start) })
    }
    out.push({ type: 'blank', blankId: match[1] })
    lastIdx = start + match[0].length
  }
  if (lastIdx < template.length) {
    out.push({ type: 'text', value: template.slice(lastIdx) })
  }
  return out
}

