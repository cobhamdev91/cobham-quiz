import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useRoomStore } from './roomStore'

describe('useRoomStore multi-tab tokens, WS dispatch, and clock sync', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    sessionStorage.clear()
    vi.restoreAllMocks()
  })

  it('calculates clockOffsetMs cleanly and scopes member tokens per roomId', async () => {
    const mockFetch = vi.fn().mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.endsWith('/api/v1/rooms/join')) {
        return new Response(
          JSON.stringify({
            memberToken: 'tab-token-r1',
            member: { id: 'm1', roomId: 'r1', displayName: 'Alice', role: 'player', status: 'active', online: true },
            room: {
              serverTime: new Date(Date.now() + 5000).toISOString(),
              room: { id: 'r1', code: 'CODE12', mode: 'speed_race', status: 'waiting', quizTitle: 'Quiz 1', hasPasscode: false, hostParticipates: true, allowLateJoin: true, isLocked: false, teamsLocked: false, maxPlayers: 50, networkMode: 'lan', config: { rules: {}, teamConfig: {} } },
              members: [],
              teams: [],
              currentMember: { id: 'm1', roomId: 'r1', displayName: 'Alice', role: 'player', status: 'active', online: true },
              submittedCount: 0,
              activePlayerCount: 1,
              mySubmitted: false,
              networkInfo: { networkMode: 'lan', joinBaseUrl: 'http://localhost', joinUrl: 'http://localhost/rooms/CODE12', needsHostIpConfirmation: true },
            },
          }),
          { status: 200 },
        )
      }
      return new Response(JSON.stringify({}), { status: 200 })
    })
    vi.stubGlobal('fetch', mockFetch)
    vi.stubGlobal(
      'WebSocket',
      vi.fn().mockImplementation(() => ({
        readyState: 1,
        send: vi.fn(),
        close: vi.fn(),
      })),
    )

    const store = useRoomStore()
    await store.joinRoom({ code: 'CODE12', nickname: 'Alice' })

    expect(store.memberToken).toBe('tab-token-r1')
    expect(sessionStorage.getItem('cobham_room_token:r1')).toBe('tab-token-r1')
    expect(sessionStorage.getItem('cobham_room_id_by_code:CODE12')).toBe('r1')
    expect(store.clockOffsetMs).toBeGreaterThan(3500)
    expect(store.clockOffsetMs).toBeLessThan(6500)

    await store.fetchRoom('CODE12')
    const secondCallInit = mockFetch.mock.calls[1]?.[1] as RequestInit
    const hdrs = secondCallInit.headers as Headers
    expect(hdrs.get('X-Room-Member-Token')).toBe('tab-token-r1')

    // Handle kick notification cleanly
    store.handleWSEvent({
      event: 'room:kicked',
      version: 2,
      roomId: 'r1',
      sequence: 5,
      serverTime: new Date().toISOString(),
      payload: { memberId: 'm1' },
    })
    expect(store.kickedBanner).toBeTruthy()
    expect(store.wsStatus).toBe('disconnected')
  })
})
