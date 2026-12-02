import type { MediaRef } from '@/shared/types/question'

/**
 * Broad media category rendered in question stems and builder previews.
 */
export type MediaKind = 'image' | 'audio' | 'video' | 'unknown'

const RELATIVE_MEDIA_PREFIXES = ['/media/', '/api/v1/media/'] as const

/**
 * Classifies an uploaded MIME content type into its UI renderer bucket.
 */
export function getMediaKind(contentType: string): MediaKind {
  const normalized = contentType.trim().toLowerCase()
  if (normalized.startsWith('image/')) return 'image'
  if (normalized.startsWith('audio/')) return 'audio'
  if (normalized.startsWith('video/')) return 'video'
  return 'unknown'
}

/**
 * Validates and normalizes a media URL against safe first-party media paths and HTTP(S) origins.
 */
export function sanitizeMediaUrl(rawUrl: unknown): string | null {
  if (typeof rawUrl !== 'string') {
    return null
  }
  const trimmed = rawUrl.trim()
  if (!trimmed || trimmed.startsWith('//') || trimmed.includes('\\')) {
    return null
  }
  for (let i = 0; i < trimmed.length; i++) {
    const code = trimmed.charCodeAt(i)
    if (code < 0x20 || code === 0x7f) {
      return null
    }
  }

  try {
    const isRelative = trimmed.startsWith('/')
    const parsed = isRelative ? new URL(trimmed, 'https://media-placeholder.invalid') : new URL(trimmed)
    if (isRelative) {
      const segments = parsed.pathname.split('/')
      if (segments.includes('..') || parsed.hostname !== 'media-placeholder.invalid') {
        return null
      }
      const matchesPrefix = RELATIVE_MEDIA_PREFIXES.some(
        (prefix) => parsed.pathname.startsWith(prefix) && parsed.pathname.length > prefix.length,
      )
      return matchesPrefix ? trimmed : null
    }
    if ((parsed.protocol === 'https:' || parsed.protocol === 'http:') && parsed.hostname.length > 0) {
      return trimmed
    }
  } catch {
    return null
  }
  return null
}

/**
 * Extracts validated media references from an arbitrary question content object.
 */
export function extractStemMedia(content: unknown): MediaRef[] {
  if (!content || typeof content !== 'object') {
    return []
  }
  const raw = (content as { media?: unknown }).media
  if (!Array.isArray(raw)) {
    return []
  }
  const sanitized: MediaRef[] = []
  for (const entry of raw) {
    const safe = resolveSafeOptionMedia(entry as MediaRef | undefined)
    if (safe) {
      sanitized.push(safe)
    }
  }
  return sanitized
}

/**
 * Validates an optional single MediaRef (for choice options or uploader thumbnails) before DOM binding.
 */
export function resolveSafeOptionMedia(media: MediaRef | undefined | null): MediaRef | null {
  if (!media || typeof media !== 'object') {
    return null
  }
  const kind = typeof media.type === 'string' ? getMediaKind(media.type) : 'unknown'
  const safeUrl = sanitizeMediaUrl(media.url)
  if (kind === 'unknown' || !safeUrl) {
    return null
  }
  return {
    ...media,
    url: safeUrl,
  }
}
