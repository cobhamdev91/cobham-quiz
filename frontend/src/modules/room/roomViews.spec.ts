import { createPinia, setActivePinia } from 'pinia'
import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import RoomDirectoryView from './RoomDirectoryView.vue'
import RoomLobbyPanel from './components/RoomLobbyPanel.vue'
import MultiplayerArenaPanel from './components/MultiplayerArenaPanel.vue'
import RoomResultPanel from './components/RoomResultPanel.vue'
import { useAuthStore } from '@/shared/stores/authStore'
import { useRoomStore } from '@/shared/stores/roomStore'
import type { PublicRoomSnapshot, RoomResultDetail } from '@/shared/types/api'

function makeRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'home', component: { template: '<div />' } },
      { path: '/rooms', name: 'room-directory', component: { template: '<div />' } },
      { path: '/rooms/:code', name: 'room-play', component: { template: '<div />' } },
    ],
  })
}

function makeRoomSnapshot(overrides: Partial<PublicRoomSnapshot> = {}): PublicRoomSnapshot {
  return {
    serverTime: new Date().toISOString(),
    room: {
      id: 'room-1',
      code: 'AB12CD',
      quizId: 'quiz-1',
      quizTitle: 'Arena Geography',
      hasPasscode: false,
      networkMode: 'lan',
      hostUserId: 'u-host',
      hostParticipates: true,
      isLocked: false,
      allowLateJoin: true,
      teamsLocked: false,
      maxPlayers: 20,
      mode: 'team_coop',
      status: 'waiting',
      activeSessionId: 'sess-1',
      config: {
        rules: {
          questionTimeLimitSec: 20,
          shuffleQuestions: false,
          shuffleOptions: false,
          questionLimit: 0,
          speedBonusEnabled: true,
          speedBonusMax: 50,
          streakBonusEnabled: true,
          streakStepBonus: 10,
          streakMaxCap: 5,
          difficultyMultiplier: true,
          negativePenalty: 0,
          minScore: 0,
          maxLives: 2,
          stopOnLastSurvivor: true,
          earlyCloseOnAllSubmitted: true,
          navigationMode: 'sequential_locked',
          revealTiming: 'on_question_end',
        },
        teamConfig: {
          teamAnswerPolicy: 'consensus_coop',
          consensusRule: 'majority_vote',
          teamAggregation: 'sum',
          coopTargetScore: 200,
        },
      },
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
    },
    members: [
      {
        id: 'm-host',
        roomId: 'room-1',
        userId: 'u-host',
        displayName: 'HostCaptain',
        role: 'host',
        status: 'active',
        teamId: 'team-red',
        isReady: false,
        online: true,
        lastSeenAt: new Date().toISOString(),
        joinedAt: new Date().toISOString(),
      },
      {
        id: 'm-2',
        roomId: 'room-1',
        displayName: 'PlayerRed2',
        role: 'player',
        status: 'active',
        teamId: 'team-red',
        isReady: false,
        online: true,
        lastSeenAt: new Date().toISOString(),
        joinedAt: new Date().toISOString(),
      },
    ],
    teams: [
      {
        id: 'team-red',
        roomId: 'room-1',
        name: 'Đội Đỏ',
        color: '#DC2626',
        orderIndex: 0,
        captainMemberId: 'm-host',
        score: 0,
        streak: 0,
        remainingLives: 2,
        status: 'active',
        createdAt: new Date().toISOString(),
      },
    ],
    currentMember: {
      id: 'm-host',
      roomId: 'room-1',
      userId: 'u-host',
      displayName: 'HostCaptain',
      role: 'host',
      status: 'active',
      teamId: 'team-red',
      isReady: false,
      online: true,
      lastSeenAt: new Date().toISOString(),
      joinedAt: new Date().toISOString(),
    },
    submittedCount: 0,
    activePlayerCount: 2,
    mySubmitted: false,
    networkInfo: {
      networkMode: 'lan',
      joinBaseUrl: '',
      joinUrl: '/rooms/AB12CD',
      needsHostIpConfirmation: true,
    },
    ...overrides,
  }
}

describe('Phase 4 Multiplayer Room Views & Components', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    sessionStorage.clear()
    vi.restoreAllMocks()
  })

  it('lists open rooms in directory and joins by code cleanly', async () => {
    const auth = useAuthStore()
    auth.user = {
      id: 'u1',
      email: 'a@b.com',
      username: 'Minh',
      role: 'player',
      status: 'active',
      isGuest: false,
      capabilities: { can_host_room: true },
    }
    const store = useRoomStore()
    vi.spyOn(store, 'fetchDirectory').mockResolvedValue({
      items: [
        {
          id: 'room-1',
          code: 'LIVE88',
          quizTitle: 'Lịch sử 12',
          mode: 'speed_race',
          hostName: 'Thầy Nam',
          status: 'waiting',
          memberCount: 3,
          maxPlayers: 30,
          hasPasscode: false,
          allowLateJoin: true,
          createdAt: new Date().toISOString(),
        },
      ],
      total: 1,
      limit: 20,
      offset: 0,
    })
    store.directory = {
      items: [
        {
          id: 'room-1',
          code: 'LIVE88',
          quizTitle: 'Lịch sử 12',
          mode: 'speed_race',
          hostName: 'Thầy Nam',
          status: 'waiting',
          memberCount: 3,
          maxPlayers: 30,
          hasPasscode: false,
          allowLateJoin: true,
          createdAt: new Date().toISOString(),
        },
      ],
      total: 1,
      limit: 20,
      offset: 0,
    }
    const joinSpy = vi.spyOn(store, 'joinRoom').mockResolvedValue({
      room: makeRoomSnapshot(),
      member: makeRoomSnapshot().members[0]!,
      memberToken: 'tok',
    })

    const router = makeRouter()
    const wrapper = mount(RoomDirectoryView, { global: { plugins: [router] } })
    await flushPromises()
    expect(wrapper.text()).toContain('LIVE88')
    expect(wrapper.text()).toContain('Lịch sử 12')

    await wrapper.find('#dir-code').setValue('live88')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()
    expect(joinSpy).toHaveBeenCalledWith(expect.objectContaining({ code: 'LIVE88' }))
  })

  it('renders offline QR SVG modal with custom LAN IP override inside RoomLobbyPanel', async () => {
    const store = useRoomStore()
    store.activeRoom = makeRoomSnapshot()

    const wrapper = mount(RoomLobbyPanel)
    expect(wrapper.text()).toContain('AB12CD')

    const qrBtn = wrapper.findAll('button').find((b) => b.text().includes('Hiện mã QR'))!
    await qrBtn.trigger('click')
    expect(wrapper.html()).toContain('shape-rendering="crispEdges"')
    expect(wrapper.text()).toContain('localhost/127.0.0.1')

    await wrapper.find('#lan-override').setValue('192.168.1.99')
    expect(wrapper.text()).toContain('http://192.168.1.99/rooms/AB12CD')
  })

  it('supports teammate drafts, signals, and captain lock inside MultiplayerArenaPanel', async () => {
    const store = useRoomStore()
    store.activeRoom = makeRoomSnapshot({
      room: { ...makeRoomSnapshot().room, status: 'playing' },
      session: {
        id: 'sess-1',
        roomId: 'room-1',
        quizTitle: 'Arena Geography',
        mode: 'team_coop',
        rules: makeRoomSnapshot().room.config,
        status: 'in_progress',
        roundPhase: 'question_active',
        version: 2,
        currentQuestionIndex: 0,
        totalQuestions: 5,
        questionStartedAt: new Date().toISOString(),
        questionDeadlineAt: new Date(Date.now() + 20000).toISOString(),
      },
      currentQuestion: {
        id: 'q1',
        topicTitle: 'Địa lý',
        orderIndex: 0,
        type: 'single_choice',
        content: {
          text: 'Thủ đô Việt Nam?',
          options: [
            { id: 'hn', text: 'Hà Nội' },
            { id: 'hcm', text: 'TP.HCM' },
          ],
        },
        settings: { difficulty: 'easy', basePoints: 100, timeLimit: 20, partialCredit: false },
      },
      teamDrafts: [
        {
          memberId: 'm-2',
          displayName: 'PlayerRed2',
          teamId: 'team-red',
          submission: { selectedOptionId: 'hn' },
          canonicalKey: 'hn',
          updatedAt: new Date().toISOString(),
        },
      ],
    })

    const sigSpy = vi.spyOn(store, 'sendTeamSignal').mockImplementation(() => undefined)
    const lockSpy = vi.spyOn(store, 'lockTeamAnswer').mockResolvedValue(undefined)

    const wrapper = mount(MultiplayerArenaPanel)
    expect(wrapper.text()).toContain('PlayerRed2: hn')
    expect(wrapper.text()).toContain('Thời gian câu này')
    expect(wrapper.text()).toContain('Kết thúc sớm')
    expect(wrapper.findAll('button').find((b) => b.text().includes('Hiện đáp án'))).toBeUndefined()

    const sigBtn = wrapper.findAll('button').find((b) => b.text().trim() === 'Chắc chắn')!
    await sigBtn.trigger('click')
    expect(sigSpy).toHaveBeenCalledWith('Chắc chắn')

    const lockBtn = wrapper.findAll('button').find((b) => b.text().includes('Chốt đáp án chung'))!
    await lockBtn.trigger('click')
    expect(lockSpy).toHaveBeenCalledWith('room-1', 'q1', undefined)

    // Once team locks (`mySubmitted = true`), Captain Lock hides and locked notice renders cleanly!
    store.activeRoom = { ...store.activeRoom, mySubmitted: true }
    await flushPromises()
    expect(wrapper.text()).toContain('Bạn đã khóa đáp án')
    expect(wrapper.findAll('button').find((b) => b.text().includes('Chốt đáp án chung'))).toBeUndefined()
  })

  it('displays forfeit banner, co-op target achievement, and Reset replay CTA in RoomResultPanel', async () => {
    const store = useRoomStore()
    store.activeRoom = makeRoomSnapshot()
    const resetSpy = vi.spyOn(store, 'resetRoom').mockResolvedValue(undefined)

    const result: RoomResultDetail = {
      roomId: 'room-1',
      roomCode: 'AB12CD',
      sessionId: 'sess-1',
      quizTitle: 'Arena Geography',
      mode: 'team_coop',
      hostParticipates: true,
      completedAt: new Date().toISOString(),
      forfeitedByMemberId: 'm-2',
      coopTargetMet: true,
      summary: {
        totalQuestions: 1,
        answeredCount: 1,
        correctCount: 1,
        partialCount: 0,
        incorrectCount: 0,
        skippedCount: 0,
        timedOutCount: 0,
        unansweredCount: 0,
        score: 250,
        maxPossibleScore: 300,
        accuracyPercent: 100,
        bestStreak: 1,
        totalLatencyMs: 1200,
        avgLatencyMs: 1200,
        durationSec: 12,
        rank: 'S',
        eliminated: false,
      },
      rankings: [
        {
          rank: 1,
          memberId: 'm-host',
          displayName: 'HostCaptain',
          score: 250,
          streak: 1,
          bestStreak: 1,
          remainingLives: 2,
          status: 'active',
          correctCount: 1,
          answeredCount: 1,
          totalLatencyMs: 1200,
          hasSubmitted: true,
        },
        {
          rank: 2,
          memberId: 'm-2',
          displayName: 'PlayerRed2',
          score: 0,
          streak: 0,
          bestStreak: 0,
          remainingLives: 0,
          status: 'active',
          correctCount: 0,
          answeredCount: 0,
          totalLatencyMs: 0,
          hasSubmitted: false,
        },
      ],
      teamRankings: [
        {
          rank: 1,
          teamId: 'team-red',
          name: 'Đội Đỏ',
          color: '#DC2626',
          score: 250,
          streak: 1,
          remainingLives: 2,
          status: 'active',
          memberCount: 2,
          submittedCount: 2,
        },
      ],
      topicBreakdown: [],
      questionReviews: [],
    }

    const router = makeRouter()
    const wrapper = mount(RoomResultPanel, {
      props: { result },
      global: { plugins: [router] },
    })

    expect(wrapper.text()).toContain('PlayerRed2 rời trận')
    expect(wrapper.text()).toContain('ĐẠT MỤC TIÊU ĐỒNG ĐỘI')
    const replayBtn = wrapper.findAll('button').find((b) => b.text().includes('Chơi lại trong phòng'))!
    await replayBtn.trigger('click')
    expect(resetSpy).toHaveBeenCalledWith('room-1')
  })
})
