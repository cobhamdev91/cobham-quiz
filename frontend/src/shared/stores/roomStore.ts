import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { apiClient, formatErrorMessage } from '@/shared/api/client'
import { t } from '@/shared/i18n/vi'
import { useAuthStore } from '@/shared/stores/authStore'
import { runAsync } from '@/shared/stores/storeHelpers'
import { readStorage, writeStorage } from '@/shared/utils/storage'
import { RoomWebSocketClient, type SocketConnectionState } from '@/shared/ws/roomSocket'
import type {
  CreateRoomRequest,
  JoinRoomRequest,
  ManageTeamsRequest,
  PublicLeaderboardEntry,
  PublicRoomSnapshot,
  PublicTeamLeaderboardEntry,
  QuestionRevealPayload,
  RoomAuthResponse,
  RoomDirectoryResult,
  RoomHistoryItem,
  RoomHistoryResult,
  RoomModeDescriptor,
  RoomResultDetail,
  RoomTeamRecord,
  RoomWSEnvelope,
  TeamDraftEntry,
  TeamSignalEventPayload,
} from '@/shared/types/index'

const TOKEN_STORAGE_PREFIX = 'cobham_room_token:'
const CODE_ROOM_MAP_PREFIX = 'cobham_room_id_by_code:'

/**
 * Coordinates multiplayer room directory, per-tab scoped member tokens, WebSocket sync, match history, and arena actions.
 */
export const useRoomStore = defineStore('room', () => {
  const modes = ref<RoomModeDescriptor[]>([])
  const directory = ref<RoomDirectoryResult>({ items: [], total: 0, limit: 20, offset: 0 })
  const roomHistory = ref<RoomHistoryItem[]>([])
  const roomHistoryTotal = ref(0)
  const activeRoom = ref<PublicRoomSnapshot | null>(null)
  const memberToken = ref<string | null>(null)
  const lastResult = ref<RoomResultDetail | null>(null)
  const clockOffsetMs = ref(0)
  const wsStatus = ref<SocketConnectionState>('disconnected')
  const loading = ref(false)
  const errorMessage = ref<string | null>(null)
  const kickedBanner = ref<string | null>(null)
  const opponentSubmitted = ref(false)
  const recentSignals = ref<TeamSignalEventPayload[]>([])

  let socketClient: RoomWebSocketClient | null = null

  const currentMember = computed(() => activeRoom.value?.currentMember ?? null)
  const isHost = computed(() => currentMember.value?.role === 'host')

  function roomHeaders(roomIdOrCode?: string): Record<string, string> | undefined {
    let tok: string | null = null
    if (roomIdOrCode) {
      const mappedId = readStorage(`${CODE_ROOM_MAP_PREFIX}${roomIdOrCode.toUpperCase()}`) ?? roomIdOrCode
      tok = readStorage(`${TOKEN_STORAGE_PREFIX}${mappedId}`)
      if (tok) {
        memberToken.value = tok
      }
    }
    if (
      !tok &&
      (!roomIdOrCode ||
        activeRoom.value?.room?.id === roomIdOrCode ||
        activeRoom.value?.room?.code?.toUpperCase() === roomIdOrCode.toUpperCase())
    ) {
      tok = memberToken.value
    }
    return tok ? { 'X-Room-Member-Token': tok } : undefined
  }

  function persistTokenForRoom(roomId: string, code: string, tok: string): void {
    memberToken.value = tok
    writeStorage(`${TOKEN_STORAGE_PREFIX}${roomId}`, tok)
    if (code) {
      writeStorage(`${CODE_ROOM_MAP_PREFIX}${code.toUpperCase()}`, roomId)
    }
  }

  function applySnapshot(snap: PublicRoomSnapshot): void {
    const serverMs = Date.parse(snap.serverTime)
    if (!Number.isNaN(serverMs)) {
      clockOffsetMs.value = serverMs - Date.now()
    }
    activeRoom.value = snap
    if (snap.room?.id && snap.room?.code) {
      writeStorage(`${CODE_ROOM_MAP_PREFIX}${snap.room.code.toUpperCase()}`, snap.room.id)
    }
    if (snap.room?.status === 'waiting') {
      lastResult.value = null
      opponentSubmitted.value = false
      recentSignals.value = []
    } else if (snap.room?.mode === 'one_vs_one' && snap.currentMember && snap.leaderboard) {
      opponentSubmitted.value = snap.leaderboard.some(
        (entry) => entry.memberId !== snap.currentMember!.id && entry.hasSubmitted,
      )
    }
  }

  /** Clears the active room error banner. */
  function clearError(): void {
    errorMessage.value = null
  }

  /** Fetches available multiplayer game mode defaults from GET /api/v1/rooms/modes. */
  async function fetchModes(): Promise<RoomModeDescriptor[]> {
    const res = await apiClient.get<{ modes: RoomModeDescriptor[] }>('/rooms/modes')
    modes.value = res.modes
    return res.modes
  }

  /** Queries open LAN/Public rooms for the public Room Directory. */
  async function fetchDirectory(status = '', limit = 20, offset = 0): Promise<RoomDirectoryResult> {
    return runAsync({ loading, errorMessage }, async () => {
      const qs = new URLSearchParams()
      if (status) qs.set('status', status)
      qs.set('limit', String(limit))
      qs.set('offset', String(offset))
      const res = await apiClient.get<RoomDirectoryResult>(`/rooms?${qs.toString()}`)
      directory.value = res
      return res
    })
  }

  /** Fetches paginated multiplayer match history for the signed-in user from GET /api/v1/rooms/history. */
  async function fetchRoomHistory(
    filter: { mode?: string; limit?: number; offset?: number } = {},
  ): Promise<RoomHistoryResult> {
    return runAsync({ loading, errorMessage }, async () => {
      const qs = new URLSearchParams()
      if (filter.mode) qs.set('mode', filter.mode)
      if (filter.limit !== undefined) qs.set('limit', String(filter.limit))
      if (filter.offset !== undefined) qs.set('offset', String(filter.offset))
      const query = qs.toString() ? `?${qs.toString()}` : ''
      const res = await apiClient.get<RoomHistoryResult>(`/rooms/history${query}`)
      roomHistory.value = res.items ?? []
      roomHistoryTotal.value = res.total ?? 0
      return res
    })
  }

  /** Creates a new multiplayer room, stores the host member token, and opens WebSocket sync. */
  async function createRoom(input: CreateRoomRequest): Promise<RoomAuthResponse> {
    kickedBanner.value = null
    return runAsync({ loading, errorMessage }, async () => {
      const res = await apiClient.post<RoomAuthResponse>('/rooms', input)
      persistTokenForRoom(res.room.room.id, res.room.room.code, res.memberToken)
      applySnapshot(res.room)
      connectSocket(res.room.room.id)
      return res
    })
  }

  /** Joins a multiplayer room by code, caches scoped member token, and opens WebSocket sync. */
  async function joinRoom(input: JoinRoomRequest): Promise<RoomAuthResponse> {
    kickedBanner.value = null
    const existingTok = input.memberToken ?? roomHeaders(input.code)?.['X-Room-Member-Token']
    return runAsync({ loading, errorMessage }, async () => {
      const res = await apiClient.post<RoomAuthResponse>('/rooms/join', {
        ...input,
        memberToken: existingTok,
      })
      persistTokenForRoom(res.room.room.id, res.room.room.code, res.memberToken)
      applySnapshot(res.room)
      connectSocket(res.room.room.id)
      return res
    })
  }

  /** Fetches the synchronized room snapshot for idOrCode and connects WebSocket if joined. */
  async function fetchRoom(idOrCode: string): Promise<PublicRoomSnapshot> {
    errorMessage.value = null
    try {
      const snap = await apiClient.get<PublicRoomSnapshot>(`/rooms/${encodeURIComponent(idOrCode)}`, {
        headers: roomHeaders(idOrCode),
      })
      applySnapshot(snap)
      if (snap.currentMember && !socketClient) {
        connectSocket(snap.room.id)
      }
      return snap
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      throw err
    }
  }

  /** Connects the WebSocket client for roomId using dual bearer + member tokens. */
  function connectSocket(roomId: string): void {
    const authStore = useAuthStore()
    if (socketClient) {
      socketClient.disconnect()
      socketClient = null
    }
    socketClient = new RoomWebSocketClient({
      roomId,
      getAccessToken: () => authStore.accessToken,
      getMemberToken: () => roomHeaders(roomId)?.['X-Room-Member-Token'] ?? memberToken.value,
      onStateChange: (status) => {
        wsStatus.value = status
      },
      onEvent: handleWSEvent,
    })
    socketClient.connect()
  }

  /** Cleanly disconnects the active WebSocket connection. */
  function disconnectSocket(): void {
    socketClient?.disconnect()
    socketClient = null
    wsStatus.value = 'disconnected'
  }

  /** Applies an incoming server WebSocket frame onto local reactive room state. */
  function handleWSEvent(env: RoomWSEnvelope): void {
    const serverMs = Date.parse(env.serverTime)
    if (!Number.isNaN(serverMs)) {
      clockOffsetMs.value = serverMs - Date.now()
    }
    switch (env.event) {
      case 'room:state': {
        applySnapshot(env.payload as PublicRoomSnapshot)
        break
      }
      case 'room:kicked': {
        kickedBanner.value = t('ERR_MEMBER_KICKED')
        disconnectSocket()
        break
      }
      case 'team:update': {
        if (activeRoom.value) {
          const p = env.payload as { teams: RoomTeamRecord[] }
          activeRoom.value = { ...activeRoom.value, teams: p.teams }
        }
        break
      }
      case 'team:draft_update': {
        if (activeRoom.value) {
          const p = env.payload as { drafts: TeamDraftEntry[] }
          activeRoom.value = { ...activeRoom.value, teamDrafts: p.drafts }
        }
        break
      }
      case 'team:signal': {
        const sig = env.payload as TeamSignalEventPayload
        recentSignals.value = [sig, ...recentSignals.value].slice(0, 6)
        break
      }
      case 'game:start': {
        opponentSubmitted.value = false
        lastResult.value = null
        recentSignals.value = []
        socketClient?.send('room:resync')
        break
      }
      case 'question:show': {
        opponentSubmitted.value = false
        recentSignals.value = []
        const p = env.payload as {
          questionIndex: number
          totalQuestions: number
          questionStartedAt?: string
          questionDeadlineAt?: string
          question: PublicRoomSnapshot['currentQuestion']
        }
        if (activeRoom.value && activeRoom.value.session) {
          activeRoom.value = {
            ...activeRoom.value,
            currentQuestion: p.question,
            mySubmitted: false,
            submittedCount: 0,
            lastReveal: undefined,
            teamDrafts: [],
            session: {
              ...activeRoom.value.session,
              roundPhase: 'question_active',
              currentQuestionIndex: p.questionIndex,
              totalQuestions: p.totalQuestions,
              questionStartedAt: p.questionStartedAt,
              questionDeadlineAt: p.questionDeadlineAt,
            },
          }
        }
        break
      }
      case 'answer:accepted': {
        if (activeRoom.value) {
          activeRoom.value = { ...activeRoom.value, mySubmitted: true }
        }
        break
      }
      case 'opponent:status': {
        const p = env.payload as { memberId: string; submitted: boolean }
        if (currentMember.value && p.memberId !== currentMember.value.id) {
          opponentSubmitted.value = p.submitted
        }
        break
      }
      case 'answer:result': {
        const rev = env.payload as QuestionRevealPayload
        if (activeRoom.value && activeRoom.value.session) {
          activeRoom.value = {
            ...activeRoom.value,
            lastReveal: rev,
            session: {
              ...activeRoom.value.session,
              roundPhase: 'question_ended',
            },
          }
        }
        break
      }
      case 'leaderboard:update': {
        if (activeRoom.value) {
          const p = env.payload as {
            leaderboard: PublicLeaderboardEntry[]
            teamLeaderboard?: PublicTeamLeaderboardEntry[]
          }
          activeRoom.value = {
            ...activeRoom.value,
            leaderboard: p.leaderboard,
            teamLeaderboard: p.teamLeaderboard,
          }
        }
        break
      }
      case 'game:finish': {
        lastResult.value = env.payload as RoomResultDetail
        if (activeRoom.value) {
          activeRoom.value = {
            ...activeRoom.value,
            room: { ...activeRoom.value.room, status: 'completed' },
          }
        }
        break
      }
      case 'error': {
        const p = env.payload as { code: string; params?: Record<string, unknown> }
        errorMessage.value = t(p.code, p.params)
        break
      }
    }
  }

  async function executeRoomAction<T>(action: () => Promise<T>): Promise<T> {
    errorMessage.value = null
    try {
      return await action()
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      throw err
    }
  }

  /** Updates room networkMode or passcode settings while waiting in lobby. */
  async function updateRoom(
    roomId: string,
    body: { networkMode?: 'lan' | 'public'; passcode?: string; clearPasscode?: boolean },
  ): Promise<PublicRoomSnapshot> {
    return executeRoomAction(async () => {
      const snap = await apiClient.patch<PublicRoomSnapshot>(`/rooms/${roomId}`, body, { headers: roomHeaders(roomId) })
      applySnapshot(snap)
      return snap
    })
  }

  /** Toggles room lock, late join, or team swap locks. */
  async function lockRoom(
    roomId: string,
    body: { isLocked?: boolean; allowLateJoin?: boolean; teamsLocked?: boolean },
  ): Promise<void> {
    await executeRoomAction(async () => {
      const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/lock`, body, { headers: roomHeaders(roomId) })
      applySnapshot(snap)
    })
  }

  /** Kicks a participant out of roomId cleanly. */
  async function kickMember(roomId: string, memberId: string): Promise<void> {
    await executeRoomAction(async () => {
      const snap = await apiClient.post<PublicRoomSnapshot>(
        `/rooms/${roomId}/kick`,
        { memberId },
        { headers: roomHeaders(roomId) },
      )
      applySnapshot(snap)
    })
  }

  /** Leaves the active room and clears stored room member token. */
  async function leaveRoom(roomId: string): Promise<void> {
    await executeRoomAction(async () => {
      await apiClient.post(`/rooms/${roomId}/leave`, {}, { headers: roomHeaders(roomId) })
      writeStorage(`${TOKEN_STORAGE_PREFIX}${roomId}`, null)
      memberToken.value = null
      disconnectSocket()
      activeRoom.value = null
    })
  }

  /** Dispatches team creation, assignment, auto-balancing, or captain selection. */
  async function manageTeams(roomId: string, body: ManageTeamsRequest): Promise<void> {
    await executeRoomAction(async () => {
      const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/teams`, body, { headers: roomHeaders(roomId) })
      applySnapshot(snap)
    })
  }

  /** Starts the multiplayer match from the lobby. */
  async function startMatch(roomId: string): Promise<void> {
    await executeRoomAction(async () => {
      const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/start`, {}, { headers: roomHeaders(roomId) })
      applySnapshot(snap)
    })
  }

  /** Submits an individual player answer for the current round. */
  async function submitAnswer(roomId: string, questionId: string, submission: unknown): Promise<void> {
    const idempotencyKey = `room-${roomId}-${questionId}-${currentMember.value?.id ?? 'm'}`
    await executeRoomAction(async () => {
      const snap = await apiClient.post<PublicRoomSnapshot>(
        `/rooms/${roomId}/answers`,
        { questionId, idempotencyKey, submission },
        { headers: roomHeaders(roomId) },
      )
      applySnapshot(snap)
    })
  }

  /** Broadcasts an ephemeral teammate draft during consensus rounds. */
  async function submitTeamDraft(roomId: string, questionId: string, submission: unknown): Promise<void> {
    await executeRoomAction(async () => {
      const snap = await apiClient.post<PublicRoomSnapshot>(
        `/rooms/${roomId}/team-draft`,
        { questionId, submission },
        { headers: roomHeaders(roomId) },
      )
      applySnapshot(snap)
    })
  }

  /** Locks in the consensus answer on behalf of the player's team. */
  async function lockTeamAnswer(roomId: string, questionId: string, submission?: unknown): Promise<void> {
    const idempotencyKey = `teamlock-${roomId}-${questionId}-${currentMember.value?.teamId ?? 't'}`
    await executeRoomAction(async () => {
      const snap = await apiClient.post<PublicRoomSnapshot>(
        `/rooms/${roomId}/team-lock`,
        { questionId, idempotencyKey, submission },
        { headers: roomHeaders(roomId) },
      )
      applySnapshot(snap)
    })
  }

  /** Emits a canonical quick teammate signal (`signal_sure`, `signal_unsure`, `signal_wait`, `signal_agree`) over WebSocket. */
  function sendTeamSignal(signal: string): void {
    socketClient?.send('team:signal', { signal })
  }

  /** Forces immediate reveal of the active question results (host action). */
  async function revealQuestion(roomId: string): Promise<void> {
    await executeRoomAction(async () => {
      const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/reveal`, {}, { headers: roomHeaders(roomId) })
      applySnapshot(snap)
    })
  }

  /** Advances the room to the next question or final screen (host action). */
  async function nextQuestion(roomId: string): Promise<void> {
    await executeRoomAction(async () => {
      const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/next`, {}, { headers: roomHeaders(roomId) })
      applySnapshot(snap)
    })
  }

  /** Terminates the match immediately and computes rankings (host action). */
  async function finishMatch(roomId: string): Promise<void> {
    await executeRoomAction(async () => {
      const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/finish`, {}, { headers: roomHeaders(roomId) })
      applySnapshot(snap)
    })
  }

  /** Resets a completed room back to waiting lobby state for replay (host action). */
  async function resetRoom(roomId: string): Promise<void> {
    await executeRoomAction(async () => {
      lastResult.value = null
      const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/reset`, {}, { headers: roomHeaders(roomId) })
      applySnapshot(snap)
    })
  }

  /** Fetches the detailed match leaderboard and question review summary. */
  async function fetchResult(roomId: string, sessionId?: string): Promise<RoomResultDetail> {
    const qs = sessionId ? `?sessionId=${encodeURIComponent(sessionId)}` : ''
    const res = await apiClient.get<RoomResultDetail>(`/rooms/${roomId}/result${qs}`, { headers: roomHeaders(roomId) })
    lastResult.value = res
    return res
  }

  return {
    modes,
    directory,
    roomHistory,
    roomHistoryTotal,
    activeRoom,
    memberToken,
    lastResult,
    clockOffsetMs,
    wsStatus,
    loading,
    errorMessage,
    kickedBanner,
    opponentSubmitted,
    recentSignals,
    currentMember,
    isHost,
    clearError,
    fetchModes,
    fetchDirectory,
    fetchRoomHistory,
    createRoom,
    joinRoom,
    fetchRoom,
    updateRoom,
    connectSocket,
    disconnectSocket,
    lockRoom,
    kickMember,
    leaveRoom,
    manageTeams,
    startMatch,
    submitAnswer,
    submitTeamDraft,
    lockTeamAnswer,
    sendTeamSignal,
    revealQuestion,
    nextQuestion,
    finishMatch,
    resetRoom,
    fetchResult,
    handleWSEvent,
  }
})
