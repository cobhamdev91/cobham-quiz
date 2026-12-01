import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import GuestJoinView from './GuestJoinView.vue'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'

function createTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'home', component: { template: '<div>Home</div>' } },
      { path: '/login', name: 'login', component: { template: '<div>Login</div>' } },
      { path: '/guest', name: 'guest', component: GuestJoinView },
    ],
  })
}

describe('GuestJoinView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('renders localized loading copy when submitting guest join', async () => {
    const systemStore = useSystemStore()
    systemStore.loaded = true
    systemStore.capabilities.allowGuestJoin = true

    const authStore = useAuthStore()
    authStore.loading = true

    const router = createTestRouter()
    await router.push('/guest')
    await router.isReady()

    const wrapper = mount(GuestJoinView, {
      global: { plugins: [router] },
    })

    const submitBtn = wrapper.get('button[type="submit"]')
    expect(submitBtn.text()).not.toBe('auth.guestLoading')
    expect(submitBtn.text()).toBe(t('auth.guestLoading'))
    expect(submitBtn.text()).toContain('Đang')
  })
})
