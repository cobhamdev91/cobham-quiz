import type { MediaRef } from '@/shared/types/question'

/**
 * Broad media category rendered in question stems and builder previews.
 */
export type MediaKind = 'image' | 'audio' | 'video' | 'unknown'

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
 * Extracts validated media references from an arbitrary question content object.
 */
export function extractStemMedia(content: unknown): MediaRef[] {
  if (!content || typeof content !== 'object') {
    return []
  }
  const raw = (content as { media?: unknown }).media
  return Array.isArray(raw) ? (raw as MediaRef[]) : []
}

