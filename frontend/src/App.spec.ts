import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import App from './App.vue'
import AppShell from '@/shared/layouts/AppShell.vue'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { __resetRetroSfxForTests, SFX_STORAGE_KEY } from '@/shared/audio/useRetroSfx'
import { QUIZ_THEME_STORAGE_KEY } from '@/shared/constants/theme'
import { t } from '@/shared/i18n/vi'

function createTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'home', component: { template: '<div data-testid="view-home">Home</div>' }, meta: { layout: 'public' } },
      { path: '/explore', name: 'explore', component: { template: '<div>Explore</div>' }, meta: { layout: 'public' } },
      { path: '/join', name: 'join', component: { template: '<div>Join</div>' }, meta: { layout: 'public' } },
      { path: '/library', name: 'library', component: { template: '<div>Library</div>' }, meta: { layout: 'dashboard' } },
      { path: '/login', name: 'login', component: { template: '<div data-testid="view-login">Login</div>' }, meta: { layout: 'auth' } },
      { path: '/register', name: 'register', component: { template: '<div>Register</div>' }, meta: { layout: 'auth' } },
      { path: '/guest', name: 'guest', component: { template: '<div>Guest</div>' }, meta: { layout: 'auth' } },
      { path: '/history', name: 'game-history', component: { template: '<div>History</div>' }, meta: { layout: 'dashboard' } },
      { path: '/rooms', name: 'room-directory', component: { template: '<div>Rooms</div>' }, meta: { layout: 'public' } },
      { path: '/rooms/:code', name: 'room', component: { template: '<div data-testid="view-room">Room</div>' }, meta: { layout: 'gameplay' } },
      { path: '/sessions/:id', name: 'game-session', component: { template: '<div data-testid="view-session">Session</div>' }, meta: { layout: 'gameplay' } },
      { path: '/quizzes/new', name: 'quiz-new', component: { template: '<div data-testid="view-builder">Builder</div>' }, meta: { layout: 'builder' } },
      { path: '/admin', name: 'admin', component: { template: '<div>Admin</div>' }, meta: { layout: 'admin' } },
      { path: '/:pathMatch(.*)*', name: 'not-found', component: { template: '<div data-testid="view-not-found">404</div>' }, meta: { layout: 'error' } },
    ],
  })
}

describe('App 5-layout dispatch and Cyber Arcade shells', () => {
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

  it('renders AppShell with skip-to-main link, Cyber Rail sidebar nav, Quick-Join input, and default-enabled SFX toggle', async () => {
    const router = createTestRouter()
    await router.push('/')
    await router.isReady()

    const wrapper = mount(App, {
      global: { plugins: [router] },
    })

    const skipLink = wrapper.get('a[href="#main-content"]')
    expect(skipLink.text()).toContain(t('nav.skipToMain'))
    expect(wrapper.find('[data-testid="cyber-sidebar"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="quick-join-input"]').exists()).toBe(true)
    expect(wrapper.text()).toContain(t('app.name'))

    const sfxBtn = wrapper.get('[data-testid="sfx-toggle"]')
    expect(sfxBtn.attributes('aria-pressed')).toBe('true')
    expect(sfxBtn.attributes('aria-label')).toBe(t('nav.soundOn'))

    await wrapper.get('[data-testid="quick-join-input"]').setValue('ab12cd')
    await wrapper.get('[data-testid="quick-join-submit"]').trigger('submit')
    await new Promise((r) => setTimeout(r, 0))
    expect(router.currentRoute.value.fullPath).toBe('/rooms/AB12CD')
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

  it('renders authenticated creator role badge and triggers logout redirect cleanly', async () => {
    const authStore = useAuthStore()
    authStore.accessToken = 'test-jwt'
    authStore.user = {
      id: 'u-1',
      email: 'minh@cobham.local',
      username: 'minh_anh',
      role: 'creator',
      status: 'active',
      isGuest: false,
      capabilities: { can_create_quiz: true },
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

  it('dispatches fullscreen GameplayShell without AppShell sidebar for gameplay routes', async () => {
    const router = createTestRouter()
    await router.push('/sessions/sess-1')
    await router.isReady()

    const wrapper = mount(App, {
      global: { plugins: [router] },
    })

    expect(wrapper.find('[data-testid="gameplay-shell"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="cyber-sidebar"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="mobile-bottom-nav"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="view-session"]').exists()).toBe(true)
  })

  it('dispatches centered AuthShell without AppShell sidebar for auth routes', async () => {
    const router = createTestRouter()
    await router.push('/login')
    await router.isReady()

    const wrapper = mount(App, {
      global: { plugins: [router] },
    })

    expect(wrapper.find('[data-testid="auth-shell"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="cyber-sidebar"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="view-login"]').exists()).toBe(true)
  })

  it('hides empty Workspace section heading from room-locked guest callers in AppShell', async () => {
    const authStore = useAuthStore()
    authStore.accessToken = 'guest-jwt'
    authStore.user = {
      id: 'g-1',
      role: 'guest',
      isGuest: true,
      roomCode: 'AB12CD',
      guestName: 'Khách',
      capabilities: {},
    }

    const router = createTestRouter()
    await router.push('/')
    await router.isReady()

    const wrapper = mount(App, {
      global: { plugins: [router] },
    })

    expect(wrapper.find('[data-testid="cyber-sidebar"]').exists()).toBe(true)
    expect(wrapper.text()).not.toContain(t('nav.section.workspace'))
  })

  it('dispatches minimal ErrorShell without sidebar or bottom nav for error/not-found routes', async () => {
    const router = createTestRouter()
    await router.push('/no-such-route')
    await router.isReady()

    const wrapper = mount(App, {
      global: { plugins: [router] },
    })

    expect(wrapper.find('[data-testid="error-shell"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="cyber-sidebar"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="mobile-bottom-nav"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="view-not-found"]').exists()).toBe(true)
  })

  it('applies responsive hidden classes to LAN header pill and concise mobile nav label', async () => {
    const systemStore = useSystemStore()
    systemStore.networkInfo = {
      networkMode: 'lan',
      joinBaseUrl: 'http://192.168.1.50',
      needsHostIpConfirmation: false,
      wanEnabled: false,
      clientIsPrivateLan: true,
    }
    const router = createTestRouter()
    await router.push('/')
    await router.isReady()

    const wrapper = mount(App, {
      global: { plugins: [router] },
    })

    const headerPill = wrapper.get('header').find('.cb-badge')
    expect(headerPill.classes()).toContain('hidden')
    expect(headerPill.classes()).toContain('md:inline-flex')
    expect(wrapper.get('[data-testid="mobile-bottom-nav"]').text()).toContain(t('nav.joinShort'))
  })

  it('separates independent scroll containers across AppShell, BuilderShell, and GameplayShell on desktop', async () => {
    const router = createTestRouter()
    await router.push('/')
    await router.isReady()

    const appWrapper = mount(App, { global: { plugins: [router] } })
    expect(appWrapper.get('[data-testid="cyber-sidebar"]').classes()).toContain('md:overflow-hidden')
    expect(appWrapper.get('[data-testid="sidebar-nav-scroll"]').classes()).toContain('overflow-y-auto')
    expect(appWrapper.get('main#main-content').classes()).toContain('md:overflow-y-auto')

    await router.push('/sessions/sess-1')
    expect(appWrapper.get('[data-testid="gameplay-shell"]').classes()).toContain('md:overflow-hidden')
    expect(appWrapper.get('main#main-content').classes()).toContain('md:overflow-y-auto')

    const authStore = useAuthStore()
    authStore.accessToken = 'creator-jwt'
    authStore.user = {
      id: 'u-creator',
      email: 'c@cobham.local',
      username: 'creator1',
      role: 'creator',
      status: 'active',
      isGuest: false,
      capabilities: { can_create_quiz: true },
    }
    await router.push('/quizzes/new')
    expect(appWrapper.get('[data-testid="builder-shell"]').classes()).toContain('lg:overflow-hidden')
    expect(appWrapper.get('main#main-content').classes()).toContain('lg:overflow-hidden')
  })

  it('wires CobhamUiProvider defaults, switches theme presets, persists localStorage, and recovers from corrupt storage', async () => {
    localStorage.setItem(QUIZ_THEME_STORAGE_KEY, '{invalid-json')
    const router = createTestRouter()
    await router.push('/')
    await router.isReady()

    const wrapper = mount(App, {
      global: { plugins: [router] },
    })

    expect(document.documentElement.getAttribute('data-cb-kit')).toBe('pixel')
    expect(document.documentElement.getAttribute('data-cb-theme')).toBe('cyber-dark')
    expect(document.documentElement.getAttribute('data-cb-perf')).toBe('balanced')

    const themeSelect = wrapper.get('[data-testid="theme-preset-select"]')
    expect(themeSelect.element.closest('[role="group"]')?.getAttribute('aria-label')).toBe(t('theme.label'))
    await themeSelect.get('[data-testid="cb-select-trigger"]').trigger('click')
    const lightOpt = themeSelect.findAll('[role="option"]').find((b) => b.text().includes(t('theme.preset.cyberLight')))
    expect(lightOpt).toBeDefined()
    await lightOpt!.trigger('click')

    expect(document.documentElement.getAttribute('data-cb-theme')).toBe('cyber-light')
    const saved = JSON.parse(localStorage.getItem(QUIZ_THEME_STORAGE_KEY) || '{}') as { theme?: string }
    expect(saved.theme).toBe('cyber-light')

    // Mobile drawer also exposes theme preset switcher below md breakpoint
    await wrapper.get(`button[aria-label="${t('nav.openMenu')}"]`).trigger('click')
    const mobileThemeSelect = wrapper.get('[data-testid="mobile-theme-preset-select"]')
    await mobileThemeSelect.get('[data-testid="cb-select-trigger"]').trigger('click')
    const creamOpt = mobileThemeSelect.findAll('[role="option"]').find((b) => b.text().includes(t('theme.preset.gbaCream')))
    expect(creamOpt).toBeDefined()
    await creamOpt!.trigger('click')
    expect(document.documentElement.getAttribute('data-cb-theme')).toBe('gba-cream')

    wrapper.unmount()

    // Remount restores saved preset cleanly
    const remounted = mount(App, { global: { plugins: [router] } })
    expect(document.documentElement.getAttribute('data-cb-theme')).toBe('gba-cream')
    remounted.unmount()
  })

  it('mounts AppShell standalone without CobhamUiProvider without throwing', async () => {
    const router = createTestRouter()
    await router.push('/')
    await router.isReady()

    const shellWrapper = mount(AppShell, {
      global: { plugins: [router] },
      slots: { default: '<p>Standalone</p>' },
    })
    expect(shellWrapper.find('[data-testid="cyber-sidebar"]').exists()).toBe(true)
    expect(shellWrapper.find('[data-testid="theme-preset-select"]').exists()).toBe(false)
    shellWrapper.unmount()
  })
})
