import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter, resolveNavigationGuard } from './index'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'

describe('app router guards and sitemap routes', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('redirects unauthenticated users accessing /admin to /login', async () => {
    const systemStore = useSystemStore()
    systemStore.loaded = true

    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = null
    authStore.user = null

    const router = createAppRouter(createMemoryHistory())
    await router.push('/admin')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('login')
    expect(router.currentRoute.value.query.redirect).toBe('/admin')
  })

  it('blocks non-admin authenticated users from navigating to /admin', async () => {
    const systemStore = useSystemStore()
    systemStore.loaded = true

    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = 'player-jwt'
    authStore.user = {
      id: 'u-player',
      email: 'player@cobham.local',
      username: 'player1',
      role: 'player',
      status: 'active',
      isGuest: false,
      capabilities: { can_host_room: true, can_create_quiz: false, can_play_public_solo: true },
    }

    const router = createAppRouter(createMemoryHistory())
    await router.push('/admin')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('home')
    expect(router.currentRoute.value.query.error).toBe('forbidden')
  })

  it('allows admin users to access /admin', async () => {
    const systemStore = useSystemStore()
    systemStore.loaded = true

    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = 'admin-jwt'
    authStore.user = {
      id: 'u-admin',
      email: 'admin@cobham.local',
      username: 'admin',
      role: 'admin',
      status: 'active',
      isGuest: false,
      capabilities: { can_host_room: true, can_create_quiz: true, can_play_public_solo: true },
    }

    const router = createAppRouter(createMemoryHistory())
    await router.push('/admin')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('admin')
  })

  it('blocks player without can_create_quiz from /quizzes/new and /library', async () => {
    const systemStore = useSystemStore()
    systemStore.loaded = true

    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = 'player-jwt'
    authStore.user = {
      id: 'u-player',
      email: 'player@cobham.local',
      username: 'player1',
      role: 'player',
      status: 'active',
      isGuest: false,
      capabilities: { can_host_room: true, can_create_quiz: false, can_play_public_solo: true },
    }

    const router = createAppRouter(createMemoryHistory())
    await router.push('/quizzes/new')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('home')
    expect(router.currentRoute.value.query.error).toBe('forbidden')

    await router.push('/library')
    expect(router.currentRoute.value.name).toBe('home')
    expect(router.currentRoute.value.query.error).toBe('forbidden')
  })

  it('allows creator with can_create_quiz to access /quizzes/new and /library with expected layout metas', async () => {
    const systemStore = useSystemStore()
    systemStore.loaded = true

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

    const router = createAppRouter(createMemoryHistory())
    await router.push('/quizzes/new')
    await router.isReady()
    expect(router.currentRoute.value.name).toBe('quiz-new')
    expect(router.currentRoute.value.meta.layout).toBe('builder')

    await router.push('/library')
    expect(router.currentRoute.value.name).toBe('library')
    expect(router.currentRoute.value.meta.layout).toBe('dashboard')
  })

  it('resolves /explore, /quizzes/:id, /join, and /:pathMatch(.*)* not-found catch-all cleanly', async () => {
    const systemStore = useSystemStore()
    systemStore.loaded = true
    const authStore = useAuthStore()
    authStore.initialized = true

    const router = createAppRouter(createMemoryHistory())

    await router.push('/explore')
    await router.isReady()
    expect(router.currentRoute.value.name).toBe('explore')
    expect(router.currentRoute.value.meta.layout).toBe('public')

    await router.push('/quizzes/q-abc')
    expect(router.currentRoute.value.name).toBe('quiz-detail')
    expect(router.currentRoute.value.meta.layout).toBe('public')

    await router.push('/join')
    expect(router.currentRoute.value.name).toBe('join')
    expect(router.currentRoute.value.meta.layout).toBe('public')

    await router.push('/missing/unknown/route')
    expect(router.currentRoute.value.name).toBe('not-found')
    expect(router.currentRoute.value.meta.layout).toBe('public')
  })

  it('allows guest callers onto guestOnly /login and /register while redirecting signed-in non-guest users to home', () => {
    const authStore = useAuthStore()
    authStore.accessToken = 'guest-jwt'
    authStore.user = {
      id: 'g-1',
      role: 'guest',
      isGuest: true,
      guestName: 'Khách',
      capabilities: {},
    }

    expect(resolveNavigationGuard({ guestOnly: true }, '/login', authStore)).toBe(true)
    expect(resolveNavigationGuard({ guestOnly: true }, '/register', authStore)).toBe(true)

    authStore.user = {
      id: 'u-1',
      email: 'player@cobham.local',
      username: 'player1',
      role: 'player',
      status: 'active',
      isGuest: false,
      capabilities: {},
    }
    expect(resolveNavigationGuard({ guestOnly: true }, '/login', authStore)).toEqual({ name: 'home' })
  })
})
