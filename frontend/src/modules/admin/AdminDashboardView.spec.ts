import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import AdminDashboardView from './AdminDashboardView.vue'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { __resetRetroSfxForTests } from '@/shared/audio/useRetroSfx'
import { t } from '@/shared/i18n/vi'

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(body === null ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

describe('AdminDashboardView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    __resetRetroSfxForTests()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()

    const authStore = useAuthStore()
    authStore.accessToken = 'admin-jwt'
    authStore.user = {
      id: 'admin-1',
      email: 'admin@cobham.local',
      username: 'admin',
      role: 'admin',
      status: 'active',
      isGuest: false,
      capabilities: { can_create_quiz: true, can_host_room: true, can_play_public_solo: true },
    }
  })

  it('renders access policy controls, saves changes via PATCH, and updates systemStore', async () => {
    const systemStore = useSystemStore()
    const calls: Array<{ url: string; method: string; body?: unknown }> = []

    const currentPolicy = {
      registration_mode: 'open',
      default_registered_role: 'player',
      allow_guest_join: true,
      allow_anonymous_solo: true,
      role_capabilities: {
        player: { can_create_quiz: false, can_host_room: true, can_play_public_solo: true },
        creator: { can_create_quiz: true, can_host_room: true, can_play_public_solo: true },
      },
    }

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = typeof input === 'string' ? input : input.toString()
        const method = init?.method ?? 'GET'
        const parsedBody = init?.body ? JSON.parse(String(init.body)) : undefined
        calls.push({ url, method, body: parsedBody })

        if (url === '/api/v1/admin/settings' && method === 'GET') {
          return jsonResponse({ access_policy: currentPolicy })
        }
        if (url === '/api/v1/admin/settings/access-policy' && method === 'PATCH') {
          return jsonResponse({ access_policy: parsedBody })
        }
        if (url.startsWith('/api/v1/admin/users')) {
          return jsonResponse({ users: [], total: 0 })
        }
        if (url === '/api/v1/admin/categories') {
          return jsonResponse({ categories: [] })
        }
        if (url.startsWith('/api/v1/admin/audit-logs')) {
          return jsonResponse({ logs: [] })
        }
        return jsonResponse({}, 404)
      }),
    )

    const wrapper = mount(AdminDashboardView)
    await flushPromises()

    await wrapper.get('input[name="registrationMode"][value="closed"]').setValue(true)
    await wrapper.get('input[name="allowGuestJoin"]').setValue(false)
    await wrapper.get('input[name="allowAnonymousSolo"]').setValue(false)
    await wrapper.get('input[name="allowWanRooms"]').setValue(false)
    await wrapper.get('input[name="playerCanCreateQuiz"]').setValue(true)
    await wrapper.get('form[data-testid="access-policy-form"]').trigger('submit.prevent')
    await flushPromises()

    const patchCall = calls.find((c) => c.url === '/api/v1/admin/settings/access-policy' && c.method === 'PATCH')
    expect(patchCall).toBeDefined()
    expect(patchCall?.body).toMatchObject({
      registration_mode: 'closed',
      allow_guest_join: false,
      allow_anonymous_solo: false,
      allow_wan_rooms: false,
      role_capabilities: {
        player: { can_create_quiz: true },
      },
    })
    expect(systemStore.capabilities.registrationMode).toBe('closed')
    expect(systemStore.capabilities.allowGuestJoin).toBe(false)
    expect(systemStore.capabilities.allowAnonymousSolo).toBe(false)
    expect(systemStore.capabilities.allowWanRooms).toBe(false)
  })

  it('filters users, creates a user via modal, disables user, and displays ERR_CANNOT_DEMOTE_LAST_ADMIN', async () => {
    const users = [
      {
        id: 'admin-1',
        email: 'admin@cobham.local',
        username: 'admin',
        role: 'admin',
        status: 'active',
        quizzesOwned: 0,
        sessionsPlayed: 0,
        createdAt: '2026-11-30T10:00:00Z',
        updatedAt: '2026-11-30T10:00:00Z',
      },
      {
        id: 'user-2',
        email: 'player@cobham.local',
        username: 'player1',
        role: 'player',
        status: 'active',
        quizzesOwned: 1,
        sessionsPlayed: 3,
        createdAt: '2026-11-30T10:05:00Z',
        updatedAt: '2026-11-30T10:05:00Z',
      },
    ]

    const calls: Array<{ url: string; method: string; body?: unknown }> = []

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = typeof input === 'string' ? input : input.toString()
        const method = init?.method ?? 'GET'
        const parsedBody = init?.body ? JSON.parse(String(init.body)) : undefined
        calls.push({ url, method, body: parsedBody })

        if (url === '/api/v1/admin/settings') {
          return jsonResponse({
            access_policy: {
              registration_mode: 'open',
              default_registered_role: 'player',
              allow_guest_join: true,
              allow_anonymous_solo: true,
              role_capabilities: {
                player: { can_create_quiz: false, can_host_room: true, can_play_public_solo: true },
                creator: { can_create_quiz: true, can_host_room: true, can_play_public_solo: true },
              },
            },
          })
        }
        if (url.startsWith('/api/v1/admin/users') && method === 'GET') {
          return jsonResponse({ users, total: users.length })
        }
        if (url === '/api/v1/admin/users' && method === 'POST') {
          const created = {
            id: 'user-3',
            email: parsedBody.email,
            username: parsedBody.username,
            role: parsedBody.role,
            status: parsedBody.status,
            quizzesOwned: 0,
            sessionsPlayed: 0,
            createdAt: '2026-11-30T10:10:00Z',
            updatedAt: '2026-11-30T10:10:00Z',
          }
          users.push(created)
          return jsonResponse({ user: created }, 201)
        }
        if (url === '/api/v1/admin/users/user-2' && method === 'PATCH') {
          users[1].status = parsedBody.status ?? users[1].status
          return jsonResponse({ user: users[1] })
        }
        if (url === '/api/v1/admin/users/admin-1' && method === 'PATCH') {
          return jsonResponse({ error: { code: 'ERR_CANNOT_DEMOTE_LAST_ADMIN' } }, 409)
        }
        if (url === '/api/v1/admin/categories') {
          return jsonResponse({ categories: [] })
        }
        if (url.startsWith('/api/v1/admin/audit-logs')) {
          return jsonResponse({ logs: [] })
        }
        return jsonResponse({}, 404)
      }),
    )

    const wrapper = mount(AdminDashboardView, {
      attachTo: document.body,
      global: { stubs: { Teleport: { template: '<div><slot /></div>' } } },
    })
    await flushPromises()

    await wrapper.get('[data-testid="tab-users"]').trigger('click')
    await flushPromises()

    // Filter by role
    await wrapper.get('[data-testid="filter-role"]').setValue('player')
    await flushPromises()
    expect(calls.some((c) => c.url.includes('/api/v1/admin/users') && c.url.includes('role=player'))).toBe(true)

    // Create user via modal (Modal must NOT be trapped inside .cb-panel CSS containment)
    await wrapper.get('[data-testid="open-create-user"]').trigger('click')
    const createModalDialog = wrapper.get('[role="dialog"]')
    expect(createModalDialog.element.closest('.cb-panel')).toBeNull()
    await wrapper.get('[data-testid="create-user-email"]').setValue('creator@cobham.local')
    await wrapper.get('[data-testid="create-user-username"]').setValue('creator1')
    await wrapper.get('[data-testid="create-user-password"]').setValue('Password123!')
    await wrapper.get('[data-testid="create-user-form"]').trigger('submit.prevent')
    await flushPromises()
    expect(wrapper.text()).toContain('creator1')

    // Disable player1
    await wrapper.get('[data-testid="toggle-status-user-2"]').trigger('click')
    await flushPromises()
    expect(calls.some((c) => c.url === '/api/v1/admin/users/user-2' && c.method === 'PATCH')).toBe(true)

    // Attempt to disable sole admin -> displays localized ERR_CANNOT_DEMOTE_LAST_ADMIN
    await wrapper.get('[data-testid="toggle-status-admin-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain(t('ERR_CANNOT_DEMOTE_LAST_ADMIN'))

    // Mobile cards (<md) include revokeSessions and resetPassword parity
    expect(wrapper.find('[data-testid="mobile-revoke-user-2"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mobile-reset-user-2"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('supports creating with orderIndex and renaming/reordering categories', async () => {
    const categories = [
      {
        id: 'cat-1',
        slug: 'study',
        name: 'Học tập',
        description: 'Ôn thi',
        orderIndex: 1,
        isActive: true,
      },
    ]
    const calls: Array<{ url: string; method: string; body?: unknown }> = []

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = typeof input === 'string' ? input : input.toString()
        const method = init?.method ?? 'GET'
        const parsedBody = init?.body ? JSON.parse(String(init.body)) : undefined
        calls.push({ url, method, body: parsedBody })

        if (url === '/api/v1/admin/settings') {
          return jsonResponse({
            access_policy: {
              registration_mode: 'open',
              default_registered_role: 'player',
              allow_guest_join: true,
              allow_anonymous_solo: true,
              role_capabilities: {
                player: { can_create_quiz: false, can_host_room: true, can_play_public_solo: true },
                creator: { can_create_quiz: true, can_host_room: true, can_play_public_solo: true },
              },
            },
          })
        }
        if (url.startsWith('/api/v1/admin/users')) return jsonResponse({ users: [], total: 0 })
        if (url === '/api/v1/admin/categories' && method === 'GET') return jsonResponse({ categories })
        if (url === '/api/v1/admin/categories/cat-1' && method === 'PATCH') {
          Object.assign(categories[0], parsedBody)
          return jsonResponse({ category: categories[0] })
        }
        if (url.startsWith('/api/v1/admin/audit-logs')) return jsonResponse({ logs: [] })
        return jsonResponse({}, 404)
      }),
    )

    const wrapper = mount(AdminDashboardView, {
      attachTo: document.body,
      global: { stubs: { Teleport: { template: '<div><slot /></div>' } } },
    })
    await flushPromises()

    await wrapper.get('[data-testid="tab-categories"]').trigger('click')
    await flushPromises()

    await wrapper.get('td .cb-btn-danger').trigger('click')
    const catDeleteDialog = wrapper.get('[role="dialog"]')
    expect(catDeleteDialog.element.closest('.cb-panel')).toBeNull()
    await wrapper.get('[data-testid="cb-confirm-cancel"]').trigger('click')

    await wrapper.get('[data-testid="edit-category-cat-1"]').trigger('click')
    await wrapper.get('[data-testid="edit-category-name-cat-1"]').setValue('Học tập & Nghiên cứu')
    await wrapper.get('[data-testid="edit-category-order-cat-1"]').setValue('5')
    await wrapper.get('[data-testid="save-category-cat-1"]').trigger('click')
    await flushPromises()

    const patchCall = calls.find((c) => c.url === '/api/v1/admin/categories/cat-1' && c.method === 'PATCH')
    expect(patchCall?.body).toMatchObject({
      name: 'Học tập & Nghiên cứu',
      orderIndex: 5,
    })
    expect(wrapper.find('[data-testid="mobile-edit-category-cat-1"]').exists()).toBe(true)
  })

  it('applies .cb-tab-active on selected tabs with SFX and keeps reset-password inline (.cb-panel-recessed) while create-user uses Modal (.cb-dialog)', async () => {
    const oscStarts = vi.fn()
    class MockAudioContext {
      state: AudioContextState = 'running'
      currentTime = 0
      destination = {} as AudioDestinationNode
      resume = vi.fn().mockResolvedValue(undefined)
      createOscillator() {
        return {
          type: 'square' as OscillatorType,
          frequency: { setValueAtTime: vi.fn(), linearRampToValueAtTime: vi.fn() },
          connect: vi.fn(),
          start: oscStarts,
          stop: vi.fn(),
        }
      }
      createGain() {
        return {
          gain: { setValueAtTime: vi.fn(), linearRampToValueAtTime: vi.fn(), exponentialRampToValueAtTime: vi.fn() },
          connect: vi.fn(),
        }
      }
    }

    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const url = typeof input === 'string' ? input : input.toString()
        if (url === '/api/v1/admin/settings') {
          return jsonResponse({
            access_policy: {
              registration_mode: 'open',
              default_registered_role: 'player',
              allow_guest_join: true,
              allow_anonymous_solo: true,
              role_capabilities: {
                player: { can_create_quiz: false, can_host_room: true, can_play_public_solo: true },
                creator: { can_create_quiz: true, can_host_room: true, can_play_public_solo: true },
              },
            },
          })
        }
        if (url.startsWith('/api/v1/admin/users')) {
          return jsonResponse({
            users: [
              { id: 'user-2', email: 'p@cobham.local', username: 'player1', role: 'player', status: 'active' },
            ],
            total: 1,
          })
        }
        if (url === '/api/v1/admin/categories') return jsonResponse({ categories: [] })
        if (url.startsWith('/api/v1/admin/audit-logs')) return jsonResponse({ logs: [] })
        return jsonResponse({}, 404)
      }),
    )
    vi.stubGlobal('AudioContext', MockAudioContext)

    const wrapper = mount(AdminDashboardView, {
      attachTo: document.body,
      global: { stubs: { Teleport: { template: '<div><slot /></div>' } } },
    })
    await flushPromises()

    expect(wrapper.get('[data-testid="tab-policy"]').classes()).toContain('cb-tab-active')

    await wrapper.get('[data-testid="tab-users"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="tab-users"]').classes()).toContain('cb-tab-active')
    expect(oscStarts).toHaveBeenCalled()

    await wrapper.get('[data-testid="open-create-user"]').trigger('click')
    expect(wrapper.find('[role="dialog"].cb-dialog').exists()).toBe(true)
    await wrapper.find('button[aria-label="Đóng"]').trigger('click')

    const resetBtn = wrapper.findAll('button').find((b) => b.text().includes(t('admin.users.resetPassword')))
    expect(resetBtn).toBeDefined()
    await resetBtn!.trigger('click')

    expect(wrapper.findAll('[role="dialog"]')).toHaveLength(0)
    expect(wrapper.find('td form.cb-panel-recessed').exists()).toBe(true)
    wrapper.unmount()
  })
})

