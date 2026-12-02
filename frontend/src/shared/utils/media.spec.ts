import { describe, expect, it } from 'vitest'
import { extractStemMedia, getMediaKind, resolveSafeOptionMedia, sanitizeMediaUrl } from './media'

describe('media sanitization helpers', () => {
  it('allows relative /media/, /api/v1/media/, and http(s) URLs while rejecting unsafe schemes', () => {
    expect(sanitizeMediaUrl('/media/550e8400-e29b-41d4-a716-446655440000')).toBe(
      '/media/550e8400-e29b-41d4-a716-446655440000',
    )
    expect(sanitizeMediaUrl('/api/v1/media/asset-1')).toBe('/api/v1/media/asset-1')
    expect(sanitizeMediaUrl('https://cdn.example.com/a.png')).toBe('https://cdn.example.com/a.png')

    expect(sanitizeMediaUrl('javascript:alert(1)')).toBeNull()
    expect(sanitizeMediaUrl('data:image/svg+xml,<svg onload=alert(1)>')).toBeNull()
    expect(sanitizeMediaUrl('data:text/html,<script>alert(1)</script>')).toBeNull()
    expect(sanitizeMediaUrl('//evil.example/img.png')).toBeNull()
    expect(sanitizeMediaUrl('/media/../../etc/passwd')).toBeNull()
    expect(sanitizeMediaUrl('  ')).toBeNull()
  })

  it('filters invalid media entries inside extractStemMedia and resolveSafeOptionMedia', () => {
    const stemMedia = extractStemMedia({
      media: [
        { type: 'image/png', url: '/media/valid-1', alt: 'OK' },
        { type: 'image/png', url: 'javascript:alert(1)', alt: 'XSS' },
        { type: 'application/pdf', url: 'https://cdn.example.com/doc.pdf' },
      ],
    })
    expect(stemMedia).toHaveLength(1)
    expect(stemMedia[0]?.url).toBe('/media/valid-1')

    expect(resolveSafeOptionMedia({ type: 'image/jpeg', url: 'data:text/html,bad' })).toBeNull()
    expect(resolveSafeOptionMedia({ type: 'image/jpeg', url: 'https://cdn.example.com/opt.jpg' })?.url).toBe(
      'https://cdn.example.com/opt.jpg',
    )
    expect(getMediaKind('AUDIO/mpeg')).toBe('audio')
  })
})

