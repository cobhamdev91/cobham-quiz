import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import QuizImportExportModal from './QuizImportExportModal.vue'
import QuizPreviewModal from './QuizPreviewModal.vue'
import { useAuthStore } from '@/shared/stores/authStore'
import { __resetRetroSfxForTests } from '@/shared/audio/useRetroSfx'
import type { EditorQuestionItem } from '@/shared/types/api'

describe('QuizBuilder CyberModals', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    __resetRetroSfxForTests()
    vi.unstubAllGlobals()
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
      attachTo: document.body,
      props: { open: true, quizId: 'quiz-99', quizTitle: 'Bộ đề xuất' },
      global: { stubs: { Teleport: { template: '<div><slot /></div>' } } },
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
    wrapper.unmount()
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
      attachTo: document.body,
      props: { open: true, quizId: 'quiz-99', questions },
      global: { stubs: { Teleport: { template: '<div><slot /></div>' } } },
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
    wrapper.unmount()
  })

  it('renders Cyber progress HUD inside CyberModal dialog and triggers success/error SFX on evaluation', async () => {
    const authStore = useAuthStore()
    authStore.accessToken = 'creator-jwt'

    const toneTypes: OscillatorType[] = []
    class MockAudioContext {
      state: AudioContextState = 'running'
      currentTime = 0
      destination = {} as AudioDestinationNode
      resume = vi.fn().mockResolvedValue(undefined)
      createOscillator() {
        const osc = {
          type: 'sine' as OscillatorType,
          frequency: { setValueAtTime: vi.fn(), linearRampToValueAtTime: vi.fn() },
          connect: vi.fn(),
          start: vi.fn(() => {
            toneTypes.push(osc.type)
          }),
          stop: vi.fn(),
        }
        return osc
      }
      createGain() {
        return {
          gain: { setValueAtTime: vi.fn(), linearRampToValueAtTime: vi.fn(), exponentialRampToValueAtTime: vi.fn() },
          connect: vi.fn(),
        }
      }
    }
    vi.stubGlobal('AudioContext', MockAudioContext)

    let evalCount = 0
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => {
        evalCount += 1
        const isRight = evalCount === 1
        return new Response(
          JSON.stringify({
            questionId: isRight ? 'q-1' : 'q-2',
            evaluation: {
              isCorrect: isRight,
              correctnessRatio: isRight ? 1 : 0,
              canonicalKey: 'a',
            },
            explanation: '',
            answerSchema: { correctOptionId: 'a' },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }),
    )

    const questions: EditorQuestionItem[] = [
      {
        id: 'q-1',
        quizId: 'quiz-99',
        type: 'single_choice',
        content: {
          text: 'Câu 1',
          options: [{ id: 'a', text: 'A' }, { id: 'b', text: 'B' }],
        },
        answerSchema: { correctOptionId: 'a' },
        settings: { difficulty: 'easy', basePoints: 100, timeLimit: 30, partialCredit: false },
        explanation: '',
        orderIndex: 0,
        createdAt: '2026-11-30T10:00:00Z',
        updatedAt: '2026-11-30T10:00:00Z',
      },
      {
        id: 'q-2',
        quizId: 'quiz-99',
        type: 'single_choice',
        content: {
          text: 'Câu 2',
          options: [{ id: 'a', text: 'A' }, { id: 'b', text: 'B' }],
        },
        answerSchema: { correctOptionId: 'a' },
        settings: { difficulty: 'easy', basePoints: 100, timeLimit: 30, partialCredit: false },
        explanation: '',
        orderIndex: 1,
        createdAt: '2026-11-30T10:00:00Z',
        updatedAt: '2026-11-30T10:00:00Z',
      },
    ]

    const wrapper = mount(QuizPreviewModal, {
      attachTo: document.body,
      props: { open: true, quizId: 'quiz-99', questions },
      global: { stubs: { Teleport: { template: '<div><slot /></div>' } } },
    })

    expect(wrapper.find('.cb-dialog').exists()).toBe(true)
    const track = wrapper.get('[role="progressbar"]')
    expect(track.attributes('aria-valuemin')).toBe('0')
    expect(track.attributes('aria-valuemax')).toBe('100')
    expect(track.attributes('aria-valuenow')).toBe('50')
    const bar = wrapper.get('[role="progressbar"] .cb-progress-fill')
    expect(bar.attributes('style')).toContain('50%')

    await wrapper.findAll('button[role="radio"]')[0]!.trigger('click')
    toneTypes.length = 0
    await wrapper.find('[data-test="preview-check-btn"]').trigger('click')
    await flushPromises()
    expect(toneTypes).toContain('triangle')

    const nextBtn = wrapper.findAll('button').find((b) => b.text().includes('Câu tiếp'))
    expect(nextBtn).toBeDefined()
    await nextBtn!.trigger('click')
    expect(wrapper.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('100')
    expect(wrapper.get('[role="progressbar"] .cb-progress-fill').attributes('style')).toContain('100%')

    await wrapper.findAll('button[role="radio"]')[1]!.trigger('click')
    toneTypes.length = 0
    await wrapper.find('[data-test="preview-check-btn"]').trigger('click')
    await flushPromises()
    expect(toneTypes).toContain('square')
    wrapper.unmount()
  })
})
