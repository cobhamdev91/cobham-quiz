import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useAuthStore } from './authStore'
import { useQuizStore } from './quizStore'
import { t } from '@/shared/i18n/vi'

describe('quizStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('fetches quizzes with category and search query params and populates quizzes', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = typeof input === 'string' ? input : input.toString()
      if (url === '/api/v1/quizzes?category=study&search=FTS702047') {
        return new Response(
          JSON.stringify({
            quizzes: [
              {
                id: 'quiz-1',
                categoryId: 'cat-1',
                categorySlug: 'study',
                categoryName: 'Học tập & Ôn thi',
                slug: 'tu-tuong-ho-chi-minh',
                title: 'FTS702047 - Tư tưởng Hồ Chí Minh',
                description: 'Ngân hàng câu hỏi chuẩn',
                tags: ['FTS702047'],
                visibility: 'public',
                allowClone: true,
                defaultRules: {},
                status: 'published',
                topicCount: 6,
                questionCount: 256,
                createdAt: '2026-11-30T10:00:00Z',
                updatedAt: '2026-11-30T10:00:00Z',
              },
            ],
            total: 1,
            limit: 20,
            offset: 0,
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      return new Response('{}', { status: 404 })
    })
    vi.stubGlobal('fetch', fetchMock)

    const quizStore = useQuizStore()
    await quizStore.fetchQuizzes({ category: 'study', search: 'FTS702047' })

    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(quizStore.quizzes).toHaveLength(1)
    expect(quizStore.quizzes[0]?.slug).toBe('tu-tuong-ho-chi-minh')
    expect(quizStore.total).toBe(1)
  })

  it('uploads media using FormData without JSON serialization and returns relative /media/{id}', async () => {
    const authStore = useAuthStore()
    authStore.accessToken = 'creator-jwt'

    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = typeof input === 'string' ? input : input.toString()
      const headers = new Headers(init?.headers)
      expect(url).toBe('/api/v1/media/upload')
      expect(init?.method).toBe('POST')
      expect(headers.get('Authorization')).toBe('Bearer creator-jwt')
      expect(headers.get('Content-Type')).toBeNull()
      expect(init?.body).toBeInstanceOf(FormData)

      return new Response(
        JSON.stringify({
          asset: {
            id: 'media-123',
            contentType: 'image/png',
            sizeBytes: 128,
            url: '/media/media-123',
            createdAt: '2026-11-30T10:00:00Z',
          },
        }),
        { status: 201, headers: { 'Content-Type': 'application/json' } },
      )
    })
    vi.stubGlobal('fetch', fetchMock)

    const quizStore = useQuizStore()
    const sampleFile = new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], 'diagram.png', { type: 'image/png' })
    const uploaded = await quizStore.uploadMedia(sampleFile)

    expect(uploaded.url).toBe('/media/media-123')
    expect(uploaded.contentType).toBe('image/png')
  })

  it('translates backend ERR_QUESTION_INVALID via t() during importQuiz', async () => {
    const authStore = useAuthStore()
    authStore.accessToken = 'creator-jwt'

    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        return new Response(
          JSON.stringify({
            error: {
              code: 'ERR_QUESTION_INVALID',
              params: { field: 'content.options', reason: 'min_options' },
            },
          }),
          { status: 400, headers: { 'Content-Type': 'application/json' } },
        )
      }),
    )

    const quizStore = useQuizStore()
    await expect(quizStore.importQuiz({ title: 'Broken', questions: [] })).rejects.toThrow()
    expect(quizStore.errorMessage).toBe(t('ERR_QUESTION_INVALID', { field: 'content.options', reason: 'min_options' }))
    expect(quizStore.errorMessage).not.toBe('ERR_QUESTION_INVALID')
  })
})

