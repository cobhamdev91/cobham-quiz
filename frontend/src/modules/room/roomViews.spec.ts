import { createPinia, setActivePinia } from 'pinia'
import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import RoomDirectoryView from './RoomDirectoryView.vue'
import HostRoomModal from '@/shared/components/room/HostRoomModal.vue'
import RoomLobbyPanel from './components/RoomLobbyPanel.vue'
import MultiplayerArenaPanel from './components/MultiplayerArenaPanel.vue'
import RoomResultPanel from './components/RoomResultPanel.vue'
import { useAuthStore } from '@/shared/stores/authStore'
import { useRoomStore } from '@/shared/stores/roomStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { ApiError } from '@/shared/api/client'
import { t } from '@/shared/i18n/vi'
import type { PublicRoomSnapshot, QuizSummary, RoomResultDetail } from '@/shared/types/api'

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
          networkMode: 'public',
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
          networkMode: 'public',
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
    expect(wrapper.html()).not.toContain('gba-')

    await wrapper.find('#dir-code').setValue('live88')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()
    expect(joinSpy).toHaveBeenCalledWith(expect.objectContaining({ code: 'LIVE88' }))
  })

  it('renders offline QR SVG modal with custom LAN IP override inside RoomLobbyPanel', async () => {
    const store = useRoomStore()
    store.activeRoom = makeRoomSnapshot({
      teams: [
        {
          id: 'team-red',
          roomId: 'room-1',
          name: 'team_red',
          color: '#DC2626',
          orderIndex: 0,
          captainMemberId: 'm-host',
          score: 0,
          streak: 0,
          remainingLives: 2,
          status: 'active',
          createdAt: new Date().toISOString(),
        },
        {
          id: 'team-custom',
          roomId: 'room-1',
          name: 'Siêu Sao',
          color: '#38BDF8',
          orderIndex: 1,
          score: 0,
          streak: 0,
          remainingLives: 2,
          status: 'active',
          createdAt: new Date().toISOString(),
        },
      ],
    })

    const wrapper = mount(RoomLobbyPanel, {
      attachTo: document.body,
      global: { stubs: { Teleport: { template: '<div><slot /></div>' } } },
    })
    expect(wrapper.text()).toContain('AB12CD')
    expect(wrapper.text()).toContain('Đội Đỏ')
    expect(wrapper.text()).toContain('Siêu Sao')
    expect(wrapper.html()).not.toContain('gba-')
    expect(wrapper.get('[data-testid="lobby-members-scroll"]').classes()).toContain('overflow-y-auto')

    const qrBtn = wrapper.findAll('button').find((b) => b.text().includes('Hiện mã QR'))!
    expect(qrBtn.classes()).toContain('min-h-11')
    await qrBtn.trigger('click')
    await flushPromises()
    expect(wrapper.html()).toContain('shape-rendering="crispEdges"')
    expect(wrapper.find('svg .cb-qr-bg').exists()).toBe(true)
    expect(wrapper.find('svg .cb-qr-fg').exists()).toBe(true)
    expect(wrapper.text()).toContain('localhost/127.0.0.1')

    await wrapper.find('#lan-override').setValue('192.168.1.99')
    expect(wrapper.text()).toContain('http://192.168.1.99/rooms/AB12CD')
    wrapper.unmount()
  })

  it('uses CyberConfirmModal before kicking a member and shows clipboard copy feedback banner cleanly', async () => {
    const store = useRoomStore()
    store.activeRoom = makeRoomSnapshot()
    const kickSpy = vi.spyOn(store, 'kickMember').mockResolvedValue(undefined)
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(true)

    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    })

    const wrapper = mount(RoomLobbyPanel, {
      attachTo: document.body,
      global: { stubs: { Teleport: { template: '<div><slot /></div>' } } },
    })

    // Trigger copy share link -> updates clipboard + displays visible feedback
    await wrapper.get('[data-test="copy-share-btn"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalled()
    expect(wrapper.text()).toContain(t('room.lobby.copyJoinUrlSuccess'))

    // Trigger kick -> opens CyberConfirmModal instead of window.confirm
    await wrapper.get('[data-test="kick-member-m-2"]').trigger('click')
    await flushPromises()
    expect(confirmSpy).not.toHaveBeenCalled()
    expect(kickSpy).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain(t('room.lobby.confirmKickTitle'))
    expect(wrapper.text()).toContain('PlayerRed2')

    await wrapper.get('[data-testid="confirm-modal-submit"]').trigger('click')
    await flushPromises()
    expect(kickSpy).toHaveBeenCalledWith('room-1', 'm-2')
    wrapper.unmount()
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

    store.recentSignals = [
      {
        teamId: 'team-red',
        memberId: 'm-2',
        displayName: 'PlayerRed2',
        signal: 'signal_agree',
      },
    ]

    const sigSpy = vi.spyOn(store, 'sendTeamSignal').mockImplementation(() => undefined)
    const lockSpy = vi.spyOn(store, 'lockTeamAnswer').mockResolvedValue(undefined)

    const wrapper = mount(MultiplayerArenaPanel)
    expect(wrapper.html()).not.toContain('gba-')
    expect(wrapper.get('[data-testid="arena-leaderboard-list"]').classes()).toContain('overflow-y-auto')
    expect(wrapper.text()).toContain('PlayerRed2: hn')
    expect(wrapper.text()).toContain('Thời gian câu này')
    expect(wrapper.text()).toContain('Kết thúc sớm')
    expect(wrapper.text()).toContain('Đồng ý')
    expect(wrapper.findAll('button').find((b) => b.text().includes('Hiện đáp án'))).toBeUndefined()

    const sigBtn = wrapper.findAll('button').find((b) => b.text().trim() === 'Chắc chắn')!
    await sigBtn.trigger('click')
    expect(sigSpy).toHaveBeenCalledWith('signal_sure')

    const lockBtn = wrapper.findAll('button').find((b) => b.text().includes('Chốt đáp án chung'))!
    await lockBtn.trigger('click')
    expect(lockSpy).toHaveBeenCalledWith('room-1', 'q1', undefined)

    // Eliminated leaderboard badge check
    store.activeRoom = {
      ...store.activeRoom,
      mySubmitted: true,
      leaderboard: [
        {
          rank: 1,
          memberId: 'm-2',
          displayName: 'PlayerRed2',
          score: 100,
          streak: 0,
          bestStreak: 1,
          remainingLives: 0,
          status: 'eliminated',
          correctCount: 1,
          answeredCount: 1,
          totalLatencyMs: 500,
          hasSubmitted: true,
        },
      ],
    }
    await flushPromises()
    expect(wrapper.text()).toContain('Bạn đã khóa đáp án')
    expect(wrapper.find('.cb-badge-crimson').text()).toContain('(LOẠI)')
    expect(wrapper.findAll('button').find((b) => b.text().includes('Chốt đáp án chung'))).toBeUndefined()
    wrapper.unmount()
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
          name: 'team_red',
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

    expect(wrapper.html()).not.toContain('gba-')
    expect(wrapper.text()).toContain('Đội Đỏ')
    expect(wrapper.text()).toContain('PlayerRed2 rời trận')
    expect(wrapper.text()).toContain('ĐẠT MỤC TIÊU ĐỒNG ĐỘI')
    const replayBtn = wrapper.findAll('button').find((b) => b.text().includes('Chơi lại trong phòng'))!
    await replayBtn.trigger('click')
    expect(resetSpy).toHaveBeenCalledWith('room-1')
  })

  it('shows WAN/LAN room badges in directory and lets Host configure WAN checkbox in HostRoomModal', async () => {
    const systemStore = useSystemStore()
    systemStore.networkInfo = {
      networkMode: 'hybrid',
      joinBaseUrl: 'https://quiz.example.com',
      needsHostIpConfirmation: false,
      wanEnabled: true,
      clientIsPrivateLan: true,
      lanBaseUrl: 'http://192.168.1.50',
      publicBaseUrl: 'https://quiz.example.com',
    }
    systemStore.capabilities.allowWanRooms = true

    const roomStore = useRoomStore()
    roomStore.directory = {
      items: [
        {
          id: 'r-lan',
          code: 'LAN111',
          quizTitle: 'Quiz LAN',
          mode: 'speed_race',
          networkMode: 'lan',
          hostName: 'Host',
          status: 'waiting',
          memberCount: 1,
          maxPlayers: 20,
          hasPasscode: false,
          allowLateJoin: true,
          createdAt: new Date().toISOString(),
        },
        {
          id: 'r-wan',
          code: 'WAN222',
          quizTitle: 'Quiz WAN',
          mode: 'speed_race',
          networkMode: 'public',
          hostName: 'Host',
          status: 'waiting',
          memberCount: 2,
          maxPlayers: 20,
          hasPasscode: false,
          allowLateJoin: true,
          createdAt: new Date().toISOString(),
        },
      ],
      total: 2,
      limit: 20,
      offset: 0,
    }
    vi.spyOn(roomStore, 'fetchDirectory').mockResolvedValue(roomStore.directory)
    vi.spyOn(roomStore, 'fetchModes').mockResolvedValue([])
    const createSpy = vi.spyOn(roomStore, 'createRoom').mockResolvedValue({
      room: makeRoomSnapshot(),
      member: makeRoomSnapshot().members[0],
      memberToken: 'tok',
    })

    const dirWrapper = mount(RoomDirectoryView, { global: { plugins: [makeRouter()] } })
    await flushPromises()
    expect(dirWrapper.text()).toContain('Chỉ LAN nội bộ')
    expect(dirWrapper.text()).toContain('LAN + WAN (Public)')

    const quiz: QuizSummary = {
      id: 'q1',
      categoryId: 'c1',
      categorySlug: 'study',
      categoryName: 'Study',
      slug: 's',
      title: 'Quiz 1',
      description: 'Quiz 1 desc',
      tags: [],
      visibility: 'public',
      allowClone: true,
      defaultRules: {
        timerScope: 'none',
        revealTiming: 'immediate',
        navigationMode: 'sequential_locked',
        allowAnswerChange: true,
      },
      status: 'published',
      topicCount: 1,
      questionCount: 5,
      createdAt: '',
      updatedAt: '',
    }

    const modalWrapper = mount(HostRoomModal, { attachTo: document.body, props: { open: true, quiz }, global: { stubs: { Teleport: { template: '<div><slot /></div>' } } } })
    const wanCheckbox = modalWrapper.get('input[name="allowWanRoom"]')
    expect((wanCheckbox.element as HTMLInputElement).checked).toBe(false)
    await wanCheckbox.setValue(true)
    await modalWrapper.get('form').trigger('submit.prevent')
    await flushPromises()
    expect(createSpy).toHaveBeenCalledWith(expect.objectContaining({ networkMode: 'public' }))
    modalWrapper.unmount()

    // When admin disables allowWanRooms, checkbox becomes disabled with reason
    systemStore.capabilities.allowWanRooms = false
    const disabledWrapper = mount(HostRoomModal, { attachTo: document.body, props: { open: true, quiz }, global: { stubs: { Teleport: { template: '<div><slot /></div>' } } } })
    expect((disabledWrapper.get('input[name="allowWanRoom"]').element as HTMLInputElement).disabled).toBe(true)
    disabledWrapper.unmount()

    // When host is on WAN IP while WAN enabled, checkbox is checked & locked to public
    systemStore.capabilities.allowWanRooms = true
    systemStore.networkInfo = { ...systemStore.networkInfo, clientIsPrivateLan: false }
    const wanHostWrapper = mount(HostRoomModal, { attachTo: document.body, props: { open: true, quiz }, global: { stubs: { Teleport: { template: '<div><slot /></div>' } } } })
    const wanHostChk = wanHostWrapper.get('input[name="allowWanRoom"]').element as HTMLInputElement
    expect(wanHostChk.checked).toBe(true)
    expect(wanHostChk.disabled).toBe(true)
    wanHostWrapper.unmount()

    // When host is on WAN IP AND admin disabled WAN, create button is disabled cleanly
    systemStore.capabilities.allowWanRooms = false
    const wanBlockedWrapper = mount(HostRoomModal, { attachTo: document.body, props: { open: true, quiz }, global: { stubs: { Teleport: { template: '<div><slot /></div>' } } } })
    expect((wanBlockedWrapper.get('button[type="submit"]').element as HTMLButtonElement).disabled).toBe(true)
    wanBlockedWrapper.unmount()
  })

  it('toggles WAN mode in RoomLobbyPanel (surfacing 409 ERR_ROOM_HAS_WAN_MEMBERS) and switches WAN/LAN QR URLs', async () => {
    const systemStore = useSystemStore()
    systemStore.networkInfo = {
      networkMode: 'hybrid',
      joinBaseUrl: 'https://quiz.example.com',
      needsHostIpConfirmation: false,
      wanEnabled: true,
      clientIsPrivateLan: true,
      lanBaseUrl: 'http://192.168.1.50',
      publicBaseUrl: 'https://quiz.example.com',
    }
    systemStore.capabilities.allowWanRooms = true

    const store = useRoomStore()
    const snap = makeRoomSnapshot({
      room: { ...makeRoomSnapshot().room, networkMode: 'public' },
      networkInfo: {
        networkMode: 'public',
        joinBaseUrl: 'https://quiz.example.com',
        joinUrl: 'https://quiz.example.com/rooms/AB12CD',
        lanJoinUrl: 'http://192.168.1.50/rooms/AB12CD',
        publicJoinUrl: 'https://quiz.example.com/rooms/AB12CD',
        needsHostIpConfirmation: false,
      },
    })
    store.activeRoom = snap

    const updateSpy = vi.spyOn(store, 'updateRoom').mockImplementation(async () => {
      store.errorMessage = 'Không thể tắt WAN vì trong phòng vẫn còn người chơi từ Internet. Hãy mời họ ra trước.'
      throw new ApiError(409, 'ERR_ROOM_HAS_WAN_MEMBERS')
    })

    const wrapper = mount(RoomLobbyPanel, {
      attachTo: document.body,
      global: { stubs: { Teleport: { template: '<div><slot /></div>' } } },
    })
    await wrapper.get('input[name="lobbyAllowWanRoom"]').setValue(false)
    await flushPromises()
    expect(updateSpy).toHaveBeenCalledWith('room-1', { networkMode: 'lan' })
    expect(wrapper.text()).toContain('vẫn còn người chơi từ Internet')

    // Open QR modal -> defaults to public WAN URL, switching tab changes to LAN URL!
    const qrBtn = wrapper.findAll('button').find((b) => b.text().includes('Hiện mã QR'))!
    await qrBtn.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('https://quiz.example.com/rooms/AB12CD')
    const lanTab = wrapper.findAll('button').find((b) => b.text().includes('Link LAN nội bộ'))!
    await lanTab.trigger('click')
    expect(wrapper.text()).toContain('http://192.168.1.50/rooms/AB12CD')
    wrapper.unmount()
  })
})
