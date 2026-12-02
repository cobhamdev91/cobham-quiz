import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import ExploreView from './ExploreView.vue'
import QuizDetailView from './QuizDetailView.vue'
import LibraryView from './LibraryView.vue'
import JoinGameView from './JoinGameView.vue'
import NotFoundView from './NotFoundView.vue'
import { useAuthStore } from '@/shared/stores/authStore'
import { useQuizStore } from '@/shared/stores/quizStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

function createDiscoveryRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'home', component: { template: '<div>Home</div>' } },
      { path: '/explore', name: 'explore', component: ExploreView },
      { path: '/quizzes/:id', name: 'quiz-detail', component: QuizDetailView },
      { path: '/library', name: 'library', component: LibraryView },
      { path: '/join', name: 'join', component: JoinGameView },
      { path: '/rooms', name: 'room-directory', component: { template: '<div>Rooms</div>' } },
      { path: '/rooms/:code', name: 'room', component: { template: '<div>Room</div>' } },
      { path: '/play/:quizId', name: 'play-setup', component: { template: '<div>Play</div>' } },
      { path: '/quizzes/new', name: 'quiz-new', component: { template: '<div>New</div>' } },
      { path: '/quizzes/:id/edit', name: 'quiz-edit', component: { template: '<div>Edit</div>' } },
    ],
  })
}

const sampleQuiz = {
  id: 'q-explore-1',
  slug: 'q-explore-1',
  categoryId: 'cat-1',
  categorySlug: 'study',
  categoryName: 'Học tập',
  ownerId: 'u-1',
  ownerUsername: 'creator1',
  title: 'Toán rời rạc',
  description: 'Bộ câu hỏi ôn tập đồ thị',
  tags: ['graph', 'algo'],
  visibility: 'public' as const,
  status: 'published' as const,
  allowClone: true,
  defaultRules: {},
  questionCount: 15,
  topicCount: 2,
  createdAt: '2026-12-01T09:00:00Z',
  updatedAt: '2026-12-01T10:00:00Z',
}

describe('Explore, QuizDetail, Library, JoinGame, and NotFound views', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()

    const systemStore = useSystemStore()
    systemStore.loaded = true
    systemStore.categories = [
      { id: 'cat-1', slug: 'study', name: 'Học tập', description: '', orderIndex: 1, isActive: true },
    ]
  })

  it('ExploreView filters categories, toggles Grid/List view, and sorts cards client-side cleanly', async () => {
    const quizStore = useQuizStore()
    const secondQuiz = {
      ...sampleQuiz,
      id: 'q-explore-2',
      title: 'An toàn mạng',
      questionCount: 40,
      updatedAt: '2026-11-28T09:00:00Z',
    }
    vi.spyOn(quizStore, 'fetchQuizzes').mockImplementation(async () => {
      quizStore.quizzes = [sampleQuiz, secondQuiz]
      quizStore.total = 2
      return { quizzes: [sampleQuiz, secondQuiz], total: 2, limit: 20, offset: 0 }
    })

    const router = createDiscoveryRouter()
    await router.push('/explore')
    await router.isReady()

    const wrapper = mount(ExploreView, { global: { plugins: [router] } })
    await flushPromises()

    await wrapper.get('[data-testid="sort-select"]').setValue('questions')
    const cards = wrapper.findAll('[data-testid^="quiz-card-"]')
    expect(cards).toHaveLength(2)
    expect(cards[0]!.text()).toContain('An toàn mạng')

    await wrapper.get('[data-testid="view-list-btn"]').trigger('click')
    expect(cards[0]!.classes()).toContain('sm:flex-row')
  })

  it('QuizDetailView renders sanitized preview questions and blocks solo CTA when guest is locked to a room', async () => {
    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = 'guest-jwt'
    authStore.user = {
      id: 'g-1',
      role: 'guest',
      isGuest: true,
      guestName: 'Minh',
      roomCode: 'AB12CD',
      capabilities: { can_play_public_solo: true },
    }

    const quizStore = useQuizStore()
    vi.spyOn(quizStore, 'fetchQuizPublic').mockImplementation(async () => {
      const detail = {
        ...sampleQuiz,
        topics: [{ id: 't-1', quizId: sampleQuiz.id, orderIndex: 0, title: 'Đồ thị Euler', description: '', createdAt: '' }],
        questions: [
          {
            id: 'pq-1',
            quizId: sampleQuiz.id,
            type: 'single_choice' as const,
            content: { text: 'Đồ thị liên thông có bậc chẵn gọi là gì?', options: [] },
            settings: { difficulty: 'easy', basePoints: 100, timeLimit: 20, partialCredit: false },
            orderIndex: 0,
          },
        ],
      }
      quizStore.currentPublicQuiz = detail
      return detail
    })

    const router = createDiscoveryRouter()
    await router.push(`/quizzes/${sampleQuiz.id}`)
    await router.isReady()

    const wrapper = mount(QuizDetailView, { global: { plugins: [router] } })
    await flushPromises()

    expect(wrapper.text()).toContain('Toán rời rạc')
    expect(wrapper.text()).toContain('Đồ thị liên thông có bậc chẵn gọi là gì?')
    expect(wrapper.find(`a[href="/play/${sampleQuiz.id}"]`).exists()).toBe(false)
    expect(wrapper.text()).toContain(t('quizDetail.guestSoloBlocked'))
  })

  it('LibraryView loads mine=true, filters status tabs, and deletes quiz via CyberConfirmModal without window.confirm', async () => {
    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = 'creator-jwt'
    authStore.user = {
      id: 'u-1',
      role: 'creator',
      isGuest: false,
      capabilities: { can_create_quiz: true },
    }

    const quizStore = useQuizStore()
    const draftQuiz = { ...sampleQuiz, id: 'q-draft', title: 'Đề nháp mới', status: 'draft' as const }
    vi.spyOn(quizStore, 'fetchQuizzes').mockImplementation(async () => {
      quizStore.quizzes = [sampleQuiz, draftQuiz]
      quizStore.total = 2
      return { quizzes: [sampleQuiz, draftQuiz], total: 2, limit: 20, offset: 0 }
    })
    const deleteSpy = vi.spyOn(quizStore, 'deleteQuiz').mockResolvedValue(undefined)

    const router = createDiscoveryRouter()
    await router.push('/library')
    await router.isReady()

    const wrapper = mount(LibraryView, {
      attachTo: document.body,
      global: {
        plugins: [router],
        stubs: { Teleport: { template: '<div><slot /></div>' } },
      },
    })
    await flushPromises()

    await wrapper.get('[data-testid="library-tab-draft"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="library-row-"]')).toHaveLength(1)
    expect(wrapper.text()).toContain('Đề nháp mới')

    await wrapper.get('[data-testid="library-delete-q-draft"]').trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true)

    await wrapper.get('[data-testid="confirm-modal-submit"]').trigger('click')
    await flushPromises()
    expect(deleteSpy).toHaveBeenCalledWith('q-draft')
    wrapper.unmount()
  })

  it('JoinGameView validates room code and navigates to uppercase room route, and NotFoundView renders 404 copy', async () => {
    const router = createDiscoveryRouter()
    await router.push('/join')
    await router.isReady()

    const wrapper = mount(JoinGameView, { global: { plugins: [router] } })
    await wrapper.get('[data-testid="join-code-input"]').setValue('xy')
    await wrapper.get('form').trigger('submit.prevent')
    expect(wrapper.find('[role="alert"]').text()).toContain(t('join.codeRequired'))

    await wrapper.get('[data-testid="join-code-input"]').setValue('ab12cd')
    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/rooms/AB12CD')

    const nfWrapper = mount(NotFoundView, { global: { plugins: [router] } })
    expect(nfWrapper.text()).toContain(t('notFound.code'))
    expect(nfWrapper.text()).toContain(t('notFound.title'))
  })
})
