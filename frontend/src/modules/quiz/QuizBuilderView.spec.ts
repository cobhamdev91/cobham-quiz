import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory } from 'vue-router'
import { flushPromises, mount } from '@vue/test-utils'
import { createAppRouter } from '@/app/router'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import QuizBuilderView from './QuizBuilderView.vue'

describe('QuizBuilderView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('creates draft quiz, adds topic, authors multiple question types, reorders, and publishes', async () => {
    const systemStore = useSystemStore()
    systemStore.loaded = true
    systemStore.categories = [
      { id: 'cat-1', slug: 'study', name: 'Học tập & Ôn thi', description: 'Ôn thi', orderIndex: 1 },
    ]

    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = 'creator-jwt'
    authStore.user = {
      id: 'u-creator',
      email: 'creator@cobham.local',
      username: 'creator1',
      role: 'creator',
      status: 'active',
      isGuest: false,
      capabilities: { can_create_quiz: true, can_host_room: true, can_play_public_solo: true },
    }

    const createdQuestions: Array<Record<string, unknown>> = []
    let reorderCalledWith: string[] = []
    let publishCalled = false

    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = typeof input === 'string' ? input : input.toString()
      const method = init?.method ?? 'GET'
      const body = init?.body ? JSON.parse(init.body as string) : null

      if (url === '/api/v1/quizzes' && method === 'POST') {
        return new Response(
          JSON.stringify({
            quiz: {
              id: 'quiz-99',
              ownerId: 'u-creator',
              categoryId: 'cat-1',
              categorySlug: 'study',
              categoryName: 'Học tập & Ôn thi',
              slug: 'de-moi',
              title: body.title,
              description: body.description ?? '',
              tags: body.tags ?? [],
              visibility: body.visibility ?? 'private',
              allowClone: body.allowClone ?? true,
              defaultRules: {},
              status: 'draft',
              topicCount: 0,
              questionCount: 0,
              createdAt: '2026-11-30T10:00:00Z',
              updatedAt: '2026-11-30T10:00:00Z',
            },
          }),
          { status: 201, headers: { 'Content-Type': 'application/json' } },
        )
      }

      if (url === '/api/v1/quizzes/quiz-99?view=editor' && method === 'GET') {
        return new Response(
          JSON.stringify({
            quiz: {
              id: 'quiz-99',
              ownerId: 'u-creator',
              categoryId: 'cat-1',
              categorySlug: 'study',
              categoryName: 'Học tập & Ôn thi',
              slug: 'de-moi',
              title: 'Bộ đề mới',
              description: '',
              tags: [],
              visibility: 'private',
              allowClone: true,
              defaultRules: {},
              status: publishCalled ? 'published' : 'draft',
              topicCount: 1,
              questionCount: createdQuestions.length,
              topics: [{ id: 'top-1', quizId: 'quiz-99', orderIndex: 0, title: 'Chương 1', description: '', createdAt: '2026-11-30T10:00:00Z' }],
              questions: createdQuestions,
              createdAt: '2026-11-30T10:00:00Z',
              updatedAt: '2026-11-30T10:00:00Z',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }

      if (url === '/api/v1/quizzes/quiz-99/topics' && method === 'POST') {
        return new Response(
          JSON.stringify({
            topic: {
              id: 'top-1',
              quizId: 'quiz-99',
              orderIndex: 0,
              title: body.title,
              description: body.description ?? '',
              createdAt: '2026-11-30T10:00:00Z',
            },
          }),
          { status: 201, headers: { 'Content-Type': 'application/json' } },
        )
      }

      if (url === '/api/v1/quizzes/quiz-99/questions' && method === 'POST') {
        const qItem = {
          id: `q-${createdQuestions.length + 1}`,
          quizId: 'quiz-99',
          topicId: body.topicId,
          type: body.type,
          content: body.content,
          answerSchema: body.answerSchema,
          settings: body.settings,
          explanation: body.explanation ?? '',
          orderIndex: createdQuestions.length,
          createdAt: '2026-11-30T10:00:00Z',
          updatedAt: '2026-11-30T10:00:00Z',
        }
        createdQuestions.push(qItem)
        return new Response(JSON.stringify({ question: qItem }), {
          status: 201,
          headers: { 'Content-Type': 'application/json' },
        })
      }

      if (url === '/api/v1/quizzes/quiz-99/questions/reorder' && method === 'PUT') {
        reorderCalledWith = body.questionIds
        const reordered = body.questionIds.map((id: string, idx: number) => {
          const found = createdQuestions.find((q) => q.id === id)!
          return { ...found, orderIndex: idx }
        })
        return new Response(JSON.stringify({ questions: reordered }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }

      if (url === '/api/v1/quizzes/quiz-99/publish' && method === 'POST') {
        publishCalled = true
        return new Response(
          JSON.stringify({
            quiz: {
              id: 'quiz-99',
              categoryId: 'cat-1',
              categorySlug: 'study',
              categoryName: 'Học tập & Ôn thi',
              slug: 'de-moi',
              title: 'Bộ đề mới',
              description: '',
              tags: [],
              visibility: 'public',
              allowClone: true,
              defaultRules: {},
              status: 'published',
              topicCount: 1,
              questionCount: createdQuestions.length,
              createdAt: '2026-11-30T10:00:00Z',
              updatedAt: '2026-11-30T10:00:00Z',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }

      return new Response('{}', { status: 404 })
    })
    vi.stubGlobal('fetch', fetchMock)

    const router = createAppRouter(createMemoryHistory())
    await router.push('/quizzes/new')
    await router.isReady()

    const wrapper = mount(QuizBuilderView, {
      attachTo: document.body,
      global: {
        plugins: [router],
        stubs: { Teleport: { template: '<div><slot /></div>' } },
      },
    })
    await flushPromises()

    // Step 1: Save quiz metadata to create draft.
    await wrapper.find('[data-test="quiz-title-input"]').setValue('Bộ đề mới')
    await wrapper.find('[data-test="metadata-form"]').trigger('submit.prevent')
    await flushPromises()

    // Step 2: Add topic.
    await wrapper.find('[data-test="topic-title-input"]').setValue('Chương 1')
    await wrapper.find('[data-test="topic-form"]').trigger('submit.prevent')
    await flushPromises()

    // Step 3: Save a single_choice question.
    await wrapper.find('[data-test="question-text-input"]').setValue('Câu hỏi trắc nghiệm 1?')
    await wrapper.find('[data-test="question-form"]').trigger('submit.prevent')
    await flushPromises()

    // Step 4: Switch to fill_blank and verify auto-detected blank input + save.
    await wrapper.find('[data-test="add-question-btn"]').trigger('click')
    await wrapper.find('[data-test="question-type-select"]').setValue('fill_blank')
    await wrapper.find('[data-test="fill-template-input"]').setValue('Thủ đô là {{blank_1}}.')
    await flushPromises()
    await wrapper.find('[data-test="fill-blank-answer-blank_1"]').setValue('Hà Nội')
    await wrapper.find('[data-test="question-form"]').trigger('submit.prevent')
    await flushPromises()

    // Step 5: Switch to matching, save a matching question.
    await wrapper.find('[data-test="add-question-btn"]').trigger('click')
    await wrapper.find('[data-test="question-type-select"]').setValue('matching')
    await wrapper.find('[data-test="question-text-input"]').setValue('Ghép cặp mẫu')
    await wrapper.find('[data-test="question-form"]').trigger('submit.prevent')
    await flushPromises()

    expect(createdQuestions.map((q) => q.type)).toEqual(['single_choice', 'fill_blank', 'matching'])

    // Step 6: Reorder question 0 down.
    await wrapper.find('[data-test="move-down-btn-0"]').trigger('click')
    await flushPromises()
    expect(reorderCalledWith).toEqual(['q-2', 'q-1', 'q-3'])

    // Step 7: Publish quiz.
    await wrapper.find('[data-test="publish-quiz-btn"]').trigger('click')
    await flushPromises()
    expect(publishCalled).toBe(true)

    // Step 8: Delete uses CyberConfirmModal (never window.confirm)
    const confirmSpy = vi.spyOn(window, 'confirm')
    await wrapper.find('[data-test="delete-quiz-btn"]').trigger('click')
    expect(confirmSpy).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="confirm-modal-submit"]').exists()).toBe(true)
    await wrapper.find('[data-testid="confirm-modal-cancel"]').trigger('click')

    // Navigating back to /quizzes/new resets title instead of retaining previous quiz metadata.
    await router.push('/quizzes/new')
    await flushPromises()
    expect((wrapper.find('[data-test="quiz-title-input"]').element as HTMLInputElement).value).toBe('')
    wrapper.unmount()
  })

  it('catches API failures cleanly in alert banner without unhandled rejection', async () => {
    const systemStore = useSystemStore()
    systemStore.loaded = true
    systemStore.categories = [{ id: 'cat-1', slug: 'study', name: 'Study', description: '', orderIndex: 1 }]

    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = 'creator-jwt'
    authStore.user = {
      id: 'u-creator',
      email: 'creator@cobham.local',
      username: 'creator1',
      role: 'creator',
      status: 'active',
      isGuest: false,
      capabilities: { can_host_room: true, can_create_quiz: true, can_play_public_solo: true },
    }

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = typeof input === 'string' ? input : input.toString()
        if (url === '/api/v1/quizzes/quiz-50/topics' && init?.method === 'POST') {
          return new Response(JSON.stringify({ error: { code: 'ERR_FORBIDDEN' } }), {
            status: 403,
            headers: { 'Content-Type': 'application/json' },
          })
        }
        return new Response(
          JSON.stringify({
            quiz: {
              id: 'quiz-50',
              ownerId: 'u-creator',
              categoryId: 'cat-1',
              categorySlug: 'study',
              categoryName: 'Study',
              slug: 'q50',
              title: 'Existing',
              description: '',
              tags: [],
              visibility: 'private',
              allowClone: true,
              defaultRules: {},
              status: 'draft',
              topicCount: 0,
              questionCount: 0,
              topics: [],
              questions: [],
              createdAt: '2026-11-30T10:00:00Z',
              updatedAt: '2026-11-30T10:00:00Z',
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }),
    )

    const router = createAppRouter(createMemoryHistory())
    await router.push('/quizzes/quiz-50/edit')
    await router.isReady()

    const wrapper = mount(QuizBuilderView, { global: { plugins: [router] } })
    await flushPromises()

    expect(wrapper.get('[data-testid="builder-studio-grid"]').classes()).toContain('grid-cols-1')
    expect(wrapper.get('[data-testid="builder-left-rail"]').classes()).toEqual(
      expect.arrayContaining(['min-w-0', 'lg:overflow-hidden']),
    )
    expect(wrapper.get('[data-testid="builder-question-list"]').classes()).toContain('overflow-y-auto')
    expect(wrapper.get('[data-testid="builder-main-canvas"]').classes()).toEqual(
      expect.arrayContaining(['min-w-0', 'lg:overflow-y-auto']),
    )
    expect(wrapper.get('[data-testid="builder-settings-panel"]').classes()).toEqual(
      expect.arrayContaining(['min-w-0', 'xl:overflow-y-auto']),
    )

    await wrapper.find('[data-test="topic-title-input"]').setValue('Restricted')
    await wrapper.find('[data-test="topic-form"]').trigger('submit.prevent')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
  })
})
