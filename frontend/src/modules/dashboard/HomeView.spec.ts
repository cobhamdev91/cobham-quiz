import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import HomeView from './HomeView.vue'
import { __resetRetroSfxForTests } from '@/shared/audio/useRetroSfx'
import { useAuthStore } from '@/shared/stores/authStore'
import { useQuizStore } from '@/shared/stores/quizStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

function createTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'home', component: HomeView },
      { path: '/explore', name: 'explore', component: { template: '<div>Explore</div>' } },
      { path: '/join', name: 'join', component: { template: '<div>Join</div>' } },
      { path: '/quizzes/:id', name: 'quiz-detail', component: { template: '<div>Detail</div>' } },
      { path: '/play/:quizId', name: 'play-setup', component: { template: '<div>Play</div>' } },
      { path: '/quizzes/new', name: 'quiz-new', component: { template: '<div>New</div>' } },
      { path: '/quizzes/:id/edit', name: 'quiz-edit', component: { template: '<div>Edit</div>' } },
      { path: '/guest', name: 'guest', component: { template: '<div>Guest</div>' } },
      { path: '/rooms', name: 'room-directory', component: { template: '<div>Rooms</div>' } },
      { path: '/rooms/:code', name: 'room', component: { template: '<div>Room</div>' } },
      { path: '/admin', name: 'admin', component: { template: '<div>Admin</div>' } },
    ],
  })
}

describe('HomeView Cyber Arcade Hub', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    __resetRetroSfxForTests()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()

    const systemStore = useSystemStore()
    systemStore.loaded = true
    systemStore.categories = [
      { id: 'cat-1', slug: 'study', name: 'Học tập', description: 'Ôn thi nhanh', orderIndex: 1, isActive: true },
    ]
    systemStore.networkInfo = {
      networkMode: 'lan',
      joinBaseUrl: 'http://192.168.1.252',
      needsHostIpConfirmation: false,
    }

    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = 'creator-jwt'
    authStore.user = {
      id: 'u-1',
      email: 'creator@cobham.local',
      username: 'creator1',
      role: 'creator',
      status: 'active',
      isGuest: false,
      capabilities: { can_create_quiz: true, can_play_public_solo: true },
    }

    const quizStore = useQuizStore()
    const sampleQuizzes = [
      {
        id: 'quiz-1',
        slug: 'quiz-1',
        categoryId: 'cat-1',
        categorySlug: 'study',
        categoryName: 'Học tập',
        ownerId: 'u-1',
        ownerUsername: 'creator1',
        title: 'Bộ đề Cyber mẫu',
        description: 'Kiểm tra hiển thị thẻ bộ đề',
        tags: ['cyber'],
        visibility: 'public' as const,
        status: 'published' as const,
        allowClone: true,
        defaultRules: {},
        questionCount: 10,
        topicCount: 2,
        createdAt: '2026-12-01T09:00:00Z',
        updatedAt: '2026-12-01T10:00:00Z',
      },
    ]
    quizStore.quizzes = sampleQuizzes
    vi.spyOn(quizStore, 'fetchQuizzes').mockResolvedValue({
      quizzes: sampleQuizzes,
      total: 1,
      limit: 20,
      offset: 0,
    })
  })

  it('renders Cyber hero dialog, primary CTAs, LAN indicator, categories, 4 modes, and QuizCard actions without Delete', async () => {
    const router = createTestRouter()
    await router.push('/')
    await router.isReady()

    const wrapper = mount(HomeView, {
      global: { plugins: [router] },
    })
    await flushPromises()

    expect(wrapper.find('.cb-dialog').exists()).toBe(true)
    expect(wrapper.text()).toContain('http://192.168.1.252')
    expect(wrapper.find('a[href="/explore"]').exists()).toBe(true)
    expect(wrapper.find('a[href="/join"]').exists()).toBe(true)
    expect(wrapper.find('a[href="/quizzes/new"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="modes-showcase"]').exists()).toBe(true)

    const card = wrapper.get('[data-testid="quiz-card-quiz-1"]')
    expect(card.text()).toContain(t('home.playSoloBtn'))
    expect(card.text()).toContain(t('home.duplicateQuizBtn'))
    expect(card.text()).toContain(t('home.editQuizBtn'))
    expect(card.text()).not.toContain(t('builder.deleteQuizBtn'))
  })

  it('enforces can_play_public_solo for signed-in accounts independently from allowAnonymousSolo', async () => {
    const authStore = useAuthStore()
    const systemStore = useSystemStore()
    systemStore.capabilities.allowAnonymousSolo = true
    authStore.accessToken = 'player-jwt'
    authStore.user = {
      id: 'u-player',
      role: 'player',
      isGuest: false,
      capabilities: { can_play_public_solo: false },
    }

    const router = createTestRouter()
    await router.push('/')
    await router.isReady()

    const wrapper = mount(HomeView, { global: { plugins: [router] } })
    await flushPromises()

    const card = wrapper.get('[data-testid="quiz-card-quiz-1"]')
    expect(card.find('a[href="/play/quiz-1"]').exists()).toBe(false)
    expect(wrapper.text()).toContain(t('game.setup.soloDisabledNotice'))
  })

  it('shows anonymous solo disabled notice when allowAnonymousSolo is false for anonymous callers', async () => {
    const authStore = useAuthStore()
    const systemStore = useSystemStore()
    systemStore.capabilities.allowAnonymousSolo = false
    authStore.accessToken = null
    authStore.user = null

    const router = createTestRouter()
    await router.push('/')
    await router.isReady()

    const wrapper = mount(HomeView, { global: { plugins: [router] } })
    await flushPromises()

    const card = wrapper.get('[data-testid="quiz-card-quiz-1"]')
    expect(card.find('a[href="/play/quiz-1"]').exists()).toBe(false)
    expect(wrapper.text()).toContain(t('home.anonymousSoloDisabled'))
  })
})
