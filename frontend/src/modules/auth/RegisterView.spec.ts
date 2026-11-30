import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import RegisterView from './RegisterView.vue'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

function createTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'home', component: { template: '<div>Home</div>' } },
      { path: '/login', name: 'login', component: { template: '<div>Login</div>' } },
      { path: '/register', name: 'register', component: RegisterView },
    ],
  })
}

describe('RegisterView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('renders closed-registration notice when registrationMode is closed', async () => {
    const systemStore = useSystemStore()
    systemStore.loaded = true
    systemStore.capabilities.registrationMode = 'closed'

    const router = createTestRouter()
    await router.push('/register')
    await router.isReady()

    const wrapper = mount(RegisterView, {
      global: { plugins: [router] },
    })

    expect(wrapper.text()).toContain(t('auth.registerClosedTitle'))
    expect(wrapper.find('form').exists()).toBe(false)
  })

  it('renders pending-approval message after signup when registrationMode is approval', async () => {
    const systemStore = useSystemStore()
    systemStore.loaded = true
    systemStore.capabilities.registrationMode = 'approval'

    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(
          JSON.stringify({
            pendingApproval: true,
            user: {
              id: 'u-pending',
              email: 'student@cobham.local',
              username: 'student1',
              role: 'player',
              status: 'pending',
              capabilities: {},
            },
          }),
          { status: 201, headers: { 'Content-Type': 'application/json' } },
        ),
      ),
    )

    const router = createTestRouter()
    await router.push('/register')
    await router.isReady()

    const wrapper = mount(RegisterView, {
      global: { plugins: [router] },
    })

    await wrapper.get('input[name="email"]').setValue('student@cobham.local')
    await wrapper.get('input[name="username"]').setValue('student1')
    await wrapper.get('input[name="password"]').setValue('Password123!')
    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()

    expect(wrapper.text()).toContain(t('auth.registerPendingSuccess'))
    expect(router.currentRoute.value.name).toBe('register')
  })

  it('submits and redirects to home when registrationMode is open', async () => {
    const systemStore = useSystemStore()
    systemStore.loaded = true
    systemStore.capabilities.registrationMode = 'open'

    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(
          JSON.stringify({
            pendingApproval: false,
            accessToken: 'new-jwt',
            user: {
              id: 'u-open',
              email: 'open@cobham.local',
              username: 'openuser',
              role: 'player',
              status: 'active',
              capabilities: { can_host_room: true, can_create_quiz: false, can_play_public_solo: true },
            },
          }),
          { status: 201, headers: { 'Content-Type': 'application/json' } },
        ),
      ),
    )

    const router = createTestRouter()
    await router.push('/register')
    await router.isReady()

    const wrapper = mount(RegisterView, {
      global: { plugins: [router] },
    })

    await wrapper.get('input[name="email"]').setValue('open@cobham.local')
    await wrapper.get('input[name="username"]').setValue('openuser')
    await wrapper.get('input[name="password"]').setValue('Password123!')
    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()

    expect(router.currentRoute.value.name).toBe('home')
  })
})

