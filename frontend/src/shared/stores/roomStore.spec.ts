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
      if (url.endsWith('/api/v1/rooms/OTHER9')) {
        return new Response(
          JSON.stringify({
            serverTime: new Date().toISOString(),
            room: { id: 'r-other', code: 'OTHER9', mode: 'speed_race', status: 'waiting', quizTitle: 'Other Quiz', hasPasscode: false, hostParticipates: true, allowLateJoin: true, isLocked: false, teamsLocked: false, maxPlayers: 50, networkMode: 'lan', config: { rules: {}, teamConfig: {} } },
            members: [],
            teams: [],
            submittedCount: 0,
            activePlayerCount: 1,
            mySubmitted: false,
            networkInfo: { networkMode: 'lan', joinBaseUrl: '', joinUrl: '/rooms/OTHER9', needsHostIpConfirmation: true },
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

    // Switching to another room in the same tab MUST NOT leak r1's token header!
    await store.fetchRoom('OTHER9')
    const thirdCallInit = mockFetch.mock.calls[2]?.[1] as RequestInit
    const thirdHdrs = thirdCallInit.headers as Headers
    expect(thirdHdrs.has('X-Room-Member-Token')).toBe(false)

    // Receiving a waiting snapshot after ResetRoom clears lastResult for non-host clients too!
    store.lastResult = {
      roomId: 'r1',
      roomCode: 'CODE12',
      sessionId: 's1',
      quizTitle: 'Quiz 1',
      mode: 'speed_race',
      hostParticipates: true,
      completedAt: new Date().toISOString(),
      summary: {
        totalQuestions: 1,
        answeredCount: 1,
        correctCount: 1,
        partialCount: 0,
        incorrectCount: 0,
        skippedCount: 0,
        timedOutCount: 0,
        unansweredCount: 0,
        score: 100,
        maxPossibleScore: 100,
        accuracyPercent: 100,
        bestStreak: 1,
        totalLatencyMs: 1000,
        avgLatencyMs: 1000,
        durationSec: 10,
        rank: 'S',
        eliminated: false,
      },
      rankings: [],
      topicBreakdown: [],
      questionReviews: [],
    }
    store.handleWSEvent({
      event: 'room:state',
      version: 3,
      roomId: 'r1',
      sequence: 6,
      serverTime: new Date().toISOString(),
      payload: {
        serverTime: new Date().toISOString(),
        room: {
          id: 'r1',
          code: 'CODE12',
          mode: 'one_vs_one',
          status: 'waiting',
          quizTitle: 'Quiz 1',
          hasPasscode: false,
          hostParticipates: true,
          allowLateJoin: false,
          isLocked: false,
          teamsLocked: false,
          maxPlayers: 2,
          networkMode: 'lan',
          config: { rules: {}, teamConfig: {} },
          createdAt: new Date().toISOString(),
          updatedAt: new Date().toISOString(),
        },
        members: [],
        teams: [],
        submittedCount: 0,
        activePlayerCount: 1,
        mySubmitted: false,
        networkInfo: { networkMode: 'lan', joinBaseUrl: '', joinUrl: '/rooms/CODE12', needsHostIpConfirmation: true },
      },
    })
    expect(store.lastResult).toBeNull()
  })

  it('populates localized errorMessage on lock, kick, teams, and presenter/round action failures', async () => {
    const mockFetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ error: { code: 'ERR_FORBIDDEN' } }), { status: 403 }),
    )
    vi.stubGlobal('fetch', mockFetch)

    const store = useRoomStore()
    const actions: Array<() => Promise<unknown>> = [
      () => store.lockRoom('r1', { isLocked: true }),
      () => store.kickMember('r1', 'm2'),
      () => store.leaveRoom('r1'),
      () => store.manageTeams('r1', { action: 'create' }),
      () => store.revealQuestion('r1'),
      () => store.nextQuestion('r1'),
      () => store.finishMatch('r1'),
      () => store.resetRoom('r1'),
    ]

    for (const run of actions) {
      store.errorMessage = null
      await expect(run()).rejects.toThrow()
      expect(store.errorMessage).toBeTruthy()
    }
  })
})
