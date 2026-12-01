import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import QuizImportExportModal from './QuizImportExportModal.vue'
import QuizPreviewModal from './QuizPreviewModal.vue'
import { useAuthStore } from '@/shared/stores/authStore'
import type { EditorQuestionItem } from '@/shared/types/api'

describe('QuizBuilder modals', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('imports pasted JSON via quizStore and exports portable JSON file', async () => {
    const authStore = useAuthStore()
    authStore.accessToken = 'creator-jwt'

    let exportRequested = false
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = typeof input === 'string' ? input : input.toString()
        if (url === '/api/v1/quizzes/import' && init?.method === 'POST') {
          return new Response(
            JSON.stringify({
              quiz: {
                id: 'quiz-imported',
                categoryId: 'cat-1',
                categorySlug: 'study',
                categoryName: 'Học tập & Ôn thi',
                slug: 'bo-de-nhap',
                title: 'Bộ đề nhập',
                description: '',
                tags: [],
                visibility: 'private',
                allowClone: true,
                defaultRules: {},
                status: 'draft',
                topicCount: 0,
                questionCount: 1,
                topics: [],
                questions: [],
                createdAt: '2026-11-30T10:00:00Z',
                updatedAt: '2026-11-30T10:00:00Z',
              },
            }),
            { status: 201, headers: { 'Content-Type': 'application/json' } },
          )
        }
        if (url === '/api/v1/quizzes/quiz-99/export') {
          exportRequested = true
          return new Response(
            JSON.stringify({
              schemaVersion: 1,
              title: 'Bộ đề xuất',
              categorySlug: 'study',
              questions: [],
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
          )
        }
        return new Response('{}', { status: 404 })
      }),
    )

    const createObjectUrlSpy = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:mock-url')
    const revokeObjectUrlSpy = vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {})

    const wrapper = mount(QuizImportExportModal, {
      props: { open: true, quizId: 'quiz-99', quizTitle: 'Bộ đề xuất' },
    })

    await wrapper.find('[data-test="import-json-textarea"]').setValue(
      JSON.stringify({
        schemaVersion: 1,
        title: 'Bộ đề nhập',
        categorySlug: 'study',
        questions: [],
      }),
    )
    await wrapper.find('[data-test="import-submit-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.emitted('imported')?.[0]?.[0]).toMatchObject({ id: 'quiz-imported' })

    await wrapper.find('[data-test="export-download-btn"]').trigger('click')
    await flushPromises()
    expect(exportRequested).toBe(true)
    expect(createObjectUrlSpy).toHaveBeenCalledTimes(1)
    expect(revokeObjectUrlSpy).toHaveBeenCalledTimes(1)
  })

  it('evaluates preview submission via server and renders feedback banner', async () => {
    const authStore = useAuthStore()
    authStore.accessToken = 'creator-jwt'

    let sentSubmission: unknown = null
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = typeof input === 'string' ? input : input.toString()
        if (url === '/api/v1/quizzes/quiz-99/preview-evaluate' && init?.method === 'POST') {
          sentSubmission = JSON.parse(init.body as string)
          return new Response(
            JSON.stringify({
              questionId: 'q-1',
              evaluation: {
                isCorrect: true,
                correctnessRatio: 1,
                canonicalKey: 'a',
              },
              explanation: 'Giải thích chi tiết từ máy chủ.',
              answerSchema: { correctOptionId: 'a' },
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
          )
        }
        return new Response('{}', { status: 404 })
      }),
    )

    const questions: EditorQuestionItem[] = [
      {
        id: 'q-1',
        quizId: 'quiz-99',
        type: 'single_choice',
        content: {
          text: 'Thủ đô Việt Nam?',
          options: [
            { id: 'a', text: 'Hà Nội' },
            { id: 'b', text: 'Đà Nẵng' },
          ],
        },
        answerSchema: { correctOptionId: 'a' },
        settings: { difficulty: 'easy', basePoints: 100, timeLimit: 30, partialCredit: false },
        explanation: 'Giải thích chi tiết từ máy chủ.',
        orderIndex: 0,
        createdAt: '2026-11-30T10:00:00Z',
        updatedAt: '2026-11-30T10:00:00Z',
      },
    ]

    const wrapper = mount(QuizPreviewModal, {
      props: { open: true, quizId: 'quiz-99', questions },
    })

    await wrapper.findAll('button[role="radio"]')[0]!.trigger('click')
    await wrapper.find('[data-test="preview-check-btn"]').trigger('click')
    await flushPromises()

    expect(sentSubmission).toEqual({
      questionId: 'q-1',
      submission: { selectedOptionId: 'a' },
    })
    expect(wrapper.find('[data-test="question-feedback"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('Giải thích chi tiết từ máy chủ.')
  })
})

