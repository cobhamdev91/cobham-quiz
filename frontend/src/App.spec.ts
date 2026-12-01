import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from './App.vue'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { __resetRetroSfxForTests, SFX_STORAGE_KEY } from '@/shared/audio/useRetroSfx'
import { t } from '@/shared/i18n/vi'

function createTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'home', component: { template: '<div>Home</div>' } },
      { path: '/login', name: 'login', component: { template: '<div>Login</div>' } },
      { path: '/register', name: 'register', component: { template: '<div>Register</div>' } },
      { path: '/guest', name: 'guest', component: { template: '<div>Guest</div>' } },
      { path: '/history', name: 'game-history', component: { template: '<div>History</div>' } },
      { path: '/rooms', name: 'room-directory', component: { template: '<div>Rooms</div>' } },
      { path: '/admin', name: 'admin', component: { template: '<div>Admin</div>' } },
    ],
  })
}

describe('App', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    __resetRetroSfxForTests()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()

    const systemStore = useSystemStore()
    systemStore.loaded = true
    const authStore = useAuthStore()
    authStore.initialized = true
  })

  it('renders skip-to-main link, brand header, and default-enabled SFX toggle', async () => {
    const router = createTestRouter()
    await router.push('/')
    await router.isReady()

    const wrapper = mount(App, {
      global: { plugins: [router] },
    })

    const skipLink = wrapper.get('a[href="#main-content"]')
    expect(skipLink.text()).toContain(t('nav.skipToMain'))
    expect(wrapper.text()).toContain(t('app.name'))

    const sfxBtn = wrapper.get('[data-testid="sfx-toggle"]')
    expect(sfxBtn.attributes('aria-pressed')).toBe('true')
    expect(sfxBtn.attributes('aria-label')).toBe(t('nav.soundOn'))
  })

  it('toggles SFX mute state, updates aria-label/icon, and persists localStorage without Web Audio errors', async () => {
    vi.stubGlobal('AudioContext', undefined)
    vi.stubGlobal('webkitAudioContext', undefined)

    const router = createTestRouter()
    await router.push('/')
    await router.isReady()

    const wrapper = mount(App, {
      global: { plugins: [router] },
    })

    const sfxBtn = wrapper.get('[data-testid="sfx-toggle"]')
    await sfxBtn.trigger('click')

    expect(sfxBtn.attributes('aria-pressed')).toBe('false')
    expect(sfxBtn.attributes('aria-label')).toBe(t('nav.soundOff'))
    expect(localStorage.getItem(SFX_STORAGE_KEY)).toBe('1')
    expect(sfxBtn.attributes('data-sfx-state')).toBe('muted')

    await sfxBtn.trigger('click')
    expect(sfxBtn.attributes('aria-pressed')).toBe('true')
    expect(sfxBtn.attributes('aria-label')).toBe(t('nav.soundOn'))
    expect(localStorage.getItem(SFX_STORAGE_KEY)).toBe('0')
    expect(sfxBtn.attributes('data-sfx-state')).toBe('active')
  })

  it('renders authenticated player role badge and triggers logout redirect cleanly', async () => {
    const authStore = useAuthStore()
    authStore.accessToken = 'test-jwt'
    authStore.user = {
      id: 'u-1',
      email: 'minh@cobham.local',
      username: 'minh_anh',
      role: 'creator',
      status: 'active',
      isGuest: false,
      capabilities: {},
    }
    vi.spyOn(authStore, 'logout').mockResolvedValue(undefined)

    const router = createTestRouter()
    await router.push('/')
    await router.isReady()

    const wrapper = mount(App, {
      global: { plugins: [router] },
    })

    expect(wrapper.text()).toContain('minh_anh')
    expect(wrapper.text()).toContain(t('nav.role.creator'))

    const logoutBtn = wrapper.findAll('button').find((b) => b.text().includes(t('nav.logout')))
    expect(logoutBtn).toBeDefined()
    await logoutBtn!.trigger('click')
    expect(authStore.logout).toHaveBeenCalledTimes(1)
  })
})
