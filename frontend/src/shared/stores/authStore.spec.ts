import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useAuthStore } from './authStore'
import { apiClient } from '@/shared/api/client'
import { t } from '@/shared/i18n/vi'

describe('authStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('coalesces concurrent 401 responses into a single /auth/refresh request', async () => {
    const authStore = useAuthStore()
    authStore.accessToken = 'expired-token'

    let refreshCalls = 0
    let protectedCalls = 0

    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = typeof input === 'string' ? input : input.toString()
      const headers = new Headers(init?.headers)
      const authHeader = headers.get('Authorization')

      if (url === '/api/v1/auth/refresh') {
        refreshCalls++
        await new Promise((r) => setTimeout(r, 15))
        return new Response(
          JSON.stringify({
            accessToken: 'fresh-token',
            user: {
              id: 'u-1',
              email: 'player@cobham.local',
              username: 'player1',
              role: 'player',
              status: 'active',
              capabilities: { can_host_room: true, can_create_quiz: false, can_play_public_solo: true },
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }

      if (url.startsWith('/api/v1/protected-')) {
        protectedCalls++
        if (authHeader !== 'Bearer fresh-token') {
          return new Response(
            JSON.stringify({ error: { code: 'ERR_UNAUTHORIZED' } }),
            { status: 401, headers: { 'Content-Type': 'application/json' } },
          )
        }
        return new Response(JSON.stringify({ ok: true, path: url }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }

      return new Response('{}', { status: 404 })
    })

    vi.stubGlobal('fetch', fetchMock)

    const [r1, r2] = await Promise.all([
      apiClient.get<{ ok: boolean; path: string }>('/protected-one'),
      apiClient.get<{ ok: boolean; path: string }>('/protected-two'),
    ])

    expect(r1).toEqual({ ok: true, path: '/api/v1/protected-one' })
    expect(r2).toEqual({ ok: true, path: '/api/v1/protected-two' })
    expect(refreshCalls).toBe(1)
    expect(protectedCalls).toBe(4)
    expect(authStore.accessToken).toBe('fresh-token')
  })

  it('translates ERR_ACCOUNT_PENDING_APPROVAL to localized Vietnamese copy on login failure', async () => {
    const authStore = useAuthStore()

    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(
          JSON.stringify({ error: { code: 'ERR_ACCOUNT_PENDING_APPROVAL' } }),
          { status: 403, headers: { 'Content-Type': 'application/json' } },
        ),
      ),
    )

    const ok = await authStore.login('pendinguser', 'Password123!')
    expect(ok).toBe(false)
    expect(authStore.errorMessage).toBe(t('ERR_ACCOUNT_PENDING_APPROVAL'))
    expect(authStore.errorMessage).toContain('chờ')
  })

  it('maps guestJoin Principal user_id to user.id', async () => {
    const authStore = useAuthStore()

    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(
          JSON.stringify({
            accessToken: 'guest-jwt',
            user: {
              user_id: 'guest-uuid-42',
              role: 'guest',
              is_guest: true,
              guest_name: 'Minh Anh',
              room_code: 'ABCD12',
              capabilities: { can_play_public_solo: true },
            },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        ),
      ),
    )

    const ok = await authStore.guestJoin('Minh Anh', 'ABCD12')
    expect(ok).toBe(true)
    expect(authStore.isGuest).toBe(true)
    expect(authStore.user?.id).toBe('guest-uuid-42')
    expect(authStore.user?.guestName).toBe('Minh Anh')
  })
})

