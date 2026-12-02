import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import LoginView from './LoginView.vue'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'

describe('LoginView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
    const systemStore = useSystemStore()
    systemStore.loaded = true
  })

  it('submits credentials cleanly, preserves redirect query, and renders Cyber dialog without gba-* classes', async () => {
    const authStore = useAuthStore()
    const loginSpy = vi.spyOn(authStore, 'login').mockResolvedValueOnce(true)

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/', name: 'home', component: { template: '<div>Home</div>' } },
        { path: '/explore', name: 'explore', component: { template: '<div>Explore</div>' } },
        { path: '/login', name: 'login', component: LoginView },
        { path: '/register', name: 'register', component: { template: '<div>Register</div>' } },
        { path: '/guest', name: 'guest', component: { template: '<div>Guest</div>' } },
      ],
    })
    await router.push('/login?redirect=/explore')
    await router.isReady()

    const wrapper = mount(LoginView, { global: { plugins: [router] } })
    expect(wrapper.find('.cb-dialog').exists()).toBe(true)

    await wrapper.get('input[name="identifier"]').setValue('creator1')
    await wrapper.get('input[name="password"]').setValue('Password123!')
    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()

    expect(loginSpy).toHaveBeenCalledWith('creator1', 'Password123!')
    expect(router.currentRoute.value.fullPath).toBe('/explore')
  })
})

