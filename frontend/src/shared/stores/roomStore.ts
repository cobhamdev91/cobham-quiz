import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { apiClient, formatErrorMessage } from '@/shared/api/client'
import { t } from '@/shared/i18n/vi'
import { useAuthStore } from '@/shared/stores/authStore'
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
  RoomModeDescriptor,
  RoomResultDetail,
  RoomTeamRecord,
  RoomWSEnvelope,
  TeamDraftEntry,
  TeamSignalEventPayload,
} from '@/shared/types/api'

const TOKEN_STORAGE_PREFIX = 'cobham_room_token:'
const CODE_ROOM_MAP_PREFIX = 'cobham_room_id_by_code:'

function readSessionStorage(key: string): string | null {
  try {
    return typeof sessionStorage !== 'undefined' ? sessionStorage.getItem(key) : null
  } catch {
    return null
  }
}

function writeSessionStorage(key: string, val: string | null): void {
  try {
    if (typeof sessionStorage === 'undefined') return
    if (val === null) sessionStorage.removeItem(key)
    else sessionStorage.setItem(key, val)
  } catch {
    // Storage disabled cleanly ignored
  }
}

/**
 * Coordinates multiplayer room directory, per-tab scoped member tokens, WebSocket sync, and match actions.
 */
export const useRoomStore = defineStore('room', () => {
  const modes = ref<RoomModeDescriptor[]>([])
  const directory = ref<RoomDirectoryResult>({ items: [], total: 0, limit: 20, offset: 0 })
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
      const mappedId = readSessionStorage(`${CODE_ROOM_MAP_PREFIX}${roomIdOrCode.toUpperCase()}`) ?? roomIdOrCode
      tok = readSessionStorage(`${TOKEN_STORAGE_PREFIX}${mappedId}`)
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
    writeSessionStorage(`${TOKEN_STORAGE_PREFIX}${roomId}`, tok)
    if (code) {
      writeSessionStorage(`${CODE_ROOM_MAP_PREFIX}${code.toUpperCase()}`, roomId)
    }
  }

  function applySnapshot(snap: PublicRoomSnapshot): void {
    const serverMs = Date.parse(snap.serverTime)
    if (!Number.isNaN(serverMs)) {
      clockOffsetMs.value = serverMs - Date.now()
    }
    activeRoom.value = snap
    if (snap.room?.id && snap.room?.code) {
      writeSessionStorage(`${CODE_ROOM_MAP_PREFIX}${snap.room.code.toUpperCase()}`, snap.room.id)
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

  async function fetchModes(): Promise<RoomModeDescriptor[]> {
    const res = await apiClient.get<{ modes: RoomModeDescriptor[] }>('/rooms/modes')
    modes.value = res.modes
    return res.modes
  }

  async function fetchDirectory(status = '', limit = 20, offset = 0): Promise<RoomDirectoryResult> {
    loading.value = true
    errorMessage.value = null
    try {
      const qs = new URLSearchParams()
      if (status) qs.set('status', status)
      qs.set('limit', String(limit))
      qs.set('offset', String(offset))
      const res = await apiClient.get<RoomDirectoryResult>(`/rooms?${qs.toString()}`)
      directory.value = res
      return res
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      throw err
    } finally {
      loading.value = false
    }
  }

  async function createRoom(input: CreateRoomRequest): Promise<RoomAuthResponse> {
    loading.value = true
    errorMessage.value = null
    kickedBanner.value = null
    try {
      const res = await apiClient.post<RoomAuthResponse>('/rooms', input)
      persistTokenForRoom(res.room.room.id, res.room.room.code, res.memberToken)
      applySnapshot(res.room)
      connectSocket(res.room.room.id)
      return res
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      throw err
    } finally {
      loading.value = false
    }
  }

  async function joinRoom(input: JoinRoomRequest): Promise<RoomAuthResponse> {
    loading.value = true
    errorMessage.value = null
    kickedBanner.value = null
    const existingTok = input.memberToken ?? roomHeaders(input.code)?.['X-Room-Member-Token']
    try {
      const res = await apiClient.post<RoomAuthResponse>('/rooms/join', {
        ...input,
        memberToken: existingTok,
      })
      persistTokenForRoom(res.room.room.id, res.room.room.code, res.memberToken)
      applySnapshot(res.room)
      connectSocket(res.room.room.id)
      return res
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      throw err
    } finally {
      loading.value = false
    }
  }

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

  function disconnectSocket(): void {
    socketClient?.disconnect()
    socketClient = null
    wsStatus.value = 'disconnected'
  }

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

  async function updateRoom(
    roomId: string,
    body: { networkMode?: 'lan' | 'public'; passcode?: string; clearPasscode?: boolean },
  ): Promise<PublicRoomSnapshot> {
    errorMessage.value = null
    try {
      const snap = await apiClient.patch<PublicRoomSnapshot>(`/rooms/${roomId}`, body, { headers: roomHeaders(roomId) })
      applySnapshot(snap)
      return snap
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      throw err
    }
  }

  async function lockRoom(roomId: string, body: { isLocked?: boolean; allowLateJoin?: boolean; teamsLocked?: boolean }): Promise<void> {
    const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/lock`, body, { headers: roomHeaders(roomId) })
    applySnapshot(snap)
  }

  async function kickMember(roomId: string, memberId: string): Promise<void> {
    const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/kick`, { memberId }, { headers: roomHeaders(roomId) })
    applySnapshot(snap)
  }

  async function leaveRoom(roomId: string): Promise<void> {
    await apiClient.post(`/rooms/${roomId}/leave`, {}, { headers: roomHeaders(roomId) })
    writeSessionStorage(`${TOKEN_STORAGE_PREFIX}${roomId}`, null)
    memberToken.value = null
    disconnectSocket()
    activeRoom.value = null
  }

  async function manageTeams(roomId: string, body: ManageTeamsRequest): Promise<void> {
    const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/teams`, body, { headers: roomHeaders(roomId) })
    applySnapshot(snap)
  }

  async function startMatch(roomId: string): Promise<void> {
    errorMessage.value = null
    try {
      const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/start`, {}, { headers: roomHeaders(roomId) })
      applySnapshot(snap)
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      throw err
    }
  }

  async function submitAnswer(roomId: string, questionId: string, submission: unknown): Promise<void> {
    errorMessage.value = null
    const idempotencyKey = `room-${roomId}-${questionId}-${currentMember.value?.id ?? 'm'}`
    try {
      const snap = await apiClient.post<PublicRoomSnapshot>(
        `/rooms/${roomId}/answers`,
        { questionId, idempotencyKey, submission },
        { headers: roomHeaders(roomId) },
      )
      applySnapshot(snap)
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      throw err
    }
  }

  async function submitTeamDraft(roomId: string, questionId: string, submission: unknown): Promise<void> {
    errorMessage.value = null
    try {
      const snap = await apiClient.post<PublicRoomSnapshot>(
        `/rooms/${roomId}/team-draft`,
        { questionId, submission },
        { headers: roomHeaders(roomId) },
      )
      applySnapshot(snap)
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      throw err
    }
  }

  async function lockTeamAnswer(roomId: string, questionId: string, submission?: unknown): Promise<void> {
    errorMessage.value = null
    const idempotencyKey = `teamlock-${roomId}-${questionId}-${currentMember.value?.teamId ?? 't'}`
    try {
      const snap = await apiClient.post<PublicRoomSnapshot>(
        `/rooms/${roomId}/team-lock`,
        { questionId, idempotencyKey, submission },
        { headers: roomHeaders(roomId) },
      )
      applySnapshot(snap)
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      throw err
    }
  }

  function sendTeamSignal(signal: string): void {
    socketClient?.send('team:signal', { signal })
  }

  async function revealQuestion(roomId: string): Promise<void> {
    const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/reveal`, {}, { headers: roomHeaders(roomId) })
    applySnapshot(snap)
  }

  async function nextQuestion(roomId: string): Promise<void> {
    const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/next`, {}, { headers: roomHeaders(roomId) })
    applySnapshot(snap)
  }

  async function finishMatch(roomId: string): Promise<void> {
    const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/finish`, {}, { headers: roomHeaders(roomId) })
    applySnapshot(snap)
  }

  async function resetRoom(roomId: string): Promise<void> {
    lastResult.value = null
    const snap = await apiClient.post<PublicRoomSnapshot>(`/rooms/${roomId}/reset`, {}, { headers: roomHeaders(roomId) })
    applySnapshot(snap)
  }

  async function fetchResult(roomId: string, sessionId?: string): Promise<RoomResultDetail> {
    const qs = sessionId ? `?sessionId=${encodeURIComponent(sessionId)}` : ''
    const res = await apiClient.get<RoomResultDetail>(`/rooms/${roomId}/result${qs}`, { headers: roomHeaders(roomId) })
    lastResult.value = res
    return res
  }

  return {
    modes,
    directory,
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
    fetchModes,
    fetchDirectory,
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
