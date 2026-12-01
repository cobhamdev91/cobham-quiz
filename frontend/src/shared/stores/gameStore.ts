import { ref } from 'vue'
import { defineStore } from 'pinia'
import { apiClient, formatErrorMessage } from '@/shared/api/client'
import type {
  CreateSessionPayload,
  CreateSessionResponse,
  GameHistoryItem,
  GameHistoryResult,
  GameModeDescriptor,
  GameResultDetail,
  GameSessionSnapshot,
  QuestionSubmission,
  QuizProgressSummary,
  SubmitAnswerOutcome,
} from '@/shared/types/api'

const SOLO_TOKENS_STORAGE_KEY = 'cobham_solo_tokens'

function readTokenMap(): Record<string, string> {
  if (typeof sessionStorage === 'undefined') {
    return {}
  }
  try {
    const raw = sessionStorage.getItem(SOLO_TOKENS_STORAGE_KEY)
    if (!raw) {
      return {}
    }
    const parsed = JSON.parse(raw) as unknown
    if (parsed && typeof parsed === 'object') {
      return parsed as Record<string, string>
    }
  } catch {
    // Ignore storage corruption
  }
  return {}
}

function saveSessionToken(sessionId: string, token: string): void {
  if (!token || typeof sessionStorage === 'undefined') {
    return
  }
  try {
    const map = readTokenMap()
    map[sessionId] = token
    sessionStorage.setItem(SOLO_TOKENS_STORAGE_KEY, JSON.stringify(map))
  } catch {
    // Fallback gracefully to cookie-only auth if storage unavailable
  }
}

function getSessionTokenHeaders(sessionId: string): { headers: Record<string, string> } | undefined {
  const tok = readTokenMap()[sessionId]
  if (!tok) {
    return undefined
  }
  return {
    headers: {
      'X-Session-Player-Token': tok,
    },
  }
}

/**
 * Generates a compact unique idempotency key for answer submission retries.
 */
export function createIdempotencyKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `idemp-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`
}

/**
 * Pinia store managing Solo game mode discovery, server-authoritative session mutations, results, practice progress, and history.
 */
export const useGameStore = defineStore('game', () => {
  const modes = ref<GameModeDescriptor[]>([])
  const activeSession = ref<GameSessionSnapshot | null>(null)
  const lastOutcome = ref<SubmitAnswerOutcome | null>(null)
  const result = ref<GameResultDetail | null>(null)
  const historyItems = ref<GameHistoryItem[]>([])
  const historyTotal = ref(0)
  const progressSummary = ref<QuizProgressSummary | null>(null)
  const flaggedQuestions = ref<Record<string, boolean>>({})
  const loading = ref(false)
  const mutating = ref(false)
  const savingDraft = ref(false)
  const errorMessage = ref<string | null>(null)

  async function runWithBusy<T>(flag: { value: boolean }, fn: () => Promise<T>): Promise<T> {
    flag.value = true
    errorMessage.value = null
    try {
      return await fn()
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      throw err
    } finally {
      flag.value = false
    }
  }

  function syncFlagFromSession(snap: GameSessionSnapshot | null): void {
    const nextFlags: Record<string, boolean> = { ...flaggedQuestions.value }
    let changed = false
    if (snap?.currentQuestion?.sourceQuestionId && typeof snap.currentQuestion.isFlagged === 'boolean') {
      nextFlags[snap.currentQuestion.sourceQuestionId] = snap.currentQuestion.isFlagged
      changed = true
    }
    for (const q of snap?.questions ?? []) {
      if (q.sourceQuestionId && typeof q.isFlagged === 'boolean') {
        nextFlags[q.sourceQuestionId] = q.isFlagged
        changed = true
      }
    }
    if (changed) {
      flaggedQuestions.value = nextFlags
    }
  }

  function syncFlagsFromResult(detail: GameResultDetail | null): void {
    if (!detail?.questionReviews?.length) {
      return
    }
    const next = { ...flaggedQuestions.value }
    let changed = false
    for (const item of detail.questionReviews) {
      if (item.sourceQuestionId && typeof item.isFlagged === 'boolean') {
        next[item.sourceQuestionId] = item.isFlagged
        changed = true
      }
    }
    if (changed) {
      flaggedQuestions.value = next
    }
  }

  /**
   * Clears active session snapshot safely when switching routes/sessions.
   */
  function clearActiveSession(): void {
    activeSession.value = null
    lastOutcome.value = null
  }

  /**
   * Clears any visible error banner in game flows.
   */
  function clearError(): void {
    errorMessage.value = null
  }

  /**
   * Loads registered Solo game mode descriptors from GET /api/v1/game-modes (cached once populated).
   */
  async function fetchModes(force = false): Promise<GameModeDescriptor[]> {
    if (!force && modes.value.length > 0) {
      return modes.value
    }
    const res = await apiClient.get<{ modes: GameModeDescriptor[] }>('/game-modes')
    modes.value = res.modes ?? []
    return modes.value
  }

  /**
   * Starts a new Solo game session and caches anonymous/guest ownership token when returned.
   */
  async function startSession(payload: CreateSessionPayload): Promise<CreateSessionResponse> {
    return runWithBusy(mutating, async () => {
      const res = await apiClient.post<CreateSessionResponse>('/sessions', payload)
      if (res.playerToken && res.session?.id) {
        saveSessionToken(res.session.id, res.playerToken)
      }
      activeSession.value = res.session
      syncFlagFromSession(res.session)
      lastOutcome.value = null
      result.value = null
      return res
    })
  }

  /**
   * Fetches latest authoritative state for sessionId (attaching stored solo token if present).
   */
  async function fetchSession(sessionId: string): Promise<GameSessionSnapshot> {
    return runWithBusy(loading, async () => {
      const opts = getSessionTokenHeaders(sessionId)
      const res = await apiClient.get<{ session: GameSessionSnapshot }>(`/sessions/${sessionId}`, opts)
      activeSession.value = res.session
      syncFlagFromSession(res.session)
      return res.session
    })
  }

  /**
   * Saves or updates an editable free-sheet draft without revealing answer correctness.
   */
  async function putDraft(
    sessionId: string,
    sessionQuestionId: string,
    submission: QuestionSubmission | null,
  ): Promise<GameSessionSnapshot> {
    return runWithBusy(savingDraft, async () => {
      const opts = getSessionTokenHeaders(sessionId)
      const res = await apiClient.put<{ session: GameSessionSnapshot }>(
        `/sessions/${sessionId}/drafts`,
        { sessionQuestionId, submission },
        opts,
      )
      activeSession.value = res.session
      syncFlagFromSession(res.session)
      return res.session
    })
  }

  /**
   * Submits an answer for the active question idempotently and updates score/feedback state.
   */
  async function submitAnswer(
    sessionId: string,
    sessionQuestionId: string,
    submission: QuestionSubmission,
    idempotencyKey: string = createIdempotencyKey(),
  ): Promise<SubmitAnswerOutcome> {
    return runWithBusy(mutating, async () => {
      const opts = getSessionTokenHeaders(sessionId)
      const res = await apiClient.post<SubmitAnswerOutcome>(
        `/sessions/${sessionId}/answers`,
        {
          sessionQuestionId,
          idempotencyKey,
          submission,
        },
        opts,
      )
      activeSession.value = res.session
      syncFlagFromSession(res.session)
      lastOutcome.value = res
      return res
    })
  }

  /**
   * Advances past immediate feedback or permanently skips the current unanswered question.
   */
  async function nextOrSkip(sessionId: string, skip = false): Promise<GameSessionSnapshot> {
    return runWithBusy(mutating, async () => {
      const opts = getSessionTokenHeaders(sessionId)
      const res = await apiClient.post<{ session: GameSessionSnapshot }>(`/sessions/${sessionId}/next`, { skip }, opts)
      activeSession.value = res.session
      syncFlagFromSession(res.session)
      lastOutcome.value = null
      return res.session
    })
  }

  /**
   * Pauses an active session when the mode rules allow pausing.
   */
  async function pauseSession(sessionId: string): Promise<GameSessionSnapshot> {
    return runWithBusy(mutating, async () => {
      const opts = getSessionTokenHeaders(sessionId)
      const res = await apiClient.post<{ session: GameSessionSnapshot }>(`/sessions/${sessionId}/pause`, {}, opts)
      activeSession.value = res.session
      syncFlagFromSession(res.session)
      return res.session
    })
  }

  /**
   * Resumes a paused session and syncs restored deadlines from serverNow.
   */
  async function resumeSession(sessionId: string): Promise<GameSessionSnapshot> {
    return runWithBusy(mutating, async () => {
      const opts = getSessionTokenHeaders(sessionId)
      const res = await apiClient.post<{ session: GameSessionSnapshot }>(`/sessions/${sessionId}/resume`, {}, opts)
      activeSession.value = res.session
      syncFlagFromSession(res.session)
      return res.session
    })
  }

  /**
   * Completes an active or paused session early and persists finalized analytics.
   */
  async function finishSession(sessionId: string): Promise<GameSessionSnapshot> {
    return runWithBusy(mutating, async () => {
      const opts = getSessionTokenHeaders(sessionId)
      const res = await apiClient.post<{ session: GameSessionSnapshot }>(`/sessions/${sessionId}/finish`, {}, opts)
      activeSession.value = res.session
      syncFlagFromSession(res.session)
      return res.session
    })
  }

  /**
   * Fetches completed session analytics, topic breakdown, and ordered question reviews.
   */
  async function fetchResult(sessionId: string): Promise<GameResultDetail> {
    return runWithBusy(loading, async () => {
      const opts = getSessionTokenHeaders(sessionId)
      const res = await apiClient.get<{ result: GameResultDetail }>(`/sessions/${sessionId}/result`, opts)
      result.value = res.result
      syncFlagsFromResult(res.result)
      return res.result
    })
  }

  /**
   * Loads paginated solo session history for the authenticated registered user.
   */
  async function fetchHistory(filter: { mode?: string; status?: string; limit?: number; offset?: number } = {}): Promise<GameHistoryResult> {
    return runWithBusy(loading, async () => {
      const params = new URLSearchParams()
      if (filter.mode) params.set('mode', filter.mode)
      if (filter.status) params.set('status', filter.status)
      if (filter.limit !== undefined) params.set('limit', String(filter.limit))
      if (filter.offset !== undefined) params.set('offset', String(filter.offset))
      const qs = params.toString() ? `?${params.toString()}` : ''
      const res = await apiClient.get<GameHistoryResult>(`/sessions/history${qs}`)
      historyItems.value = res.items ?? []
      historyTotal.value = res.total ?? 0
      return res
    })
  }

  /**
   * Loads per-quiz wrong/flagged/mastered question counts for Practice setup.
   */
  async function fetchQuizProgress(quizId: string): Promise<QuizProgressSummary> {
    const res = await apiClient.get<{ summary: QuizProgressSummary }>(`/quizzes/${quizId}/progress-summary`)
    progressSummary.value = res.summary
    return res.summary
  }

  /**
   * Toggles bookmark flag state for sourceQuestionId in user_question_progress.
   */
  async function setQuestionFlag(sourceQuestionId: string, flagged: boolean): Promise<boolean> {
    const res = await apiClient.post<{ questionId: string; flagged: boolean }>(
      `/progress/questions/${sourceQuestionId}/flag`,
      { flagged },
    )
    flaggedQuestions.value = {
      ...flaggedQuestions.value,
      [sourceQuestionId]: res.flagged,
    }
    return res.flagged
  }

  return {
    modes,
    activeSession,
    lastOutcome,
    result,
    historyItems,
    historyTotal,
    progressSummary,
    flaggedQuestions,
    loading,
    mutating,
    savingDraft,
    errorMessage,
    clearActiveSession,
    clearError,
    fetchModes,
    startSession,
    fetchSession,
    putDraft,
    submitAnswer,
    nextOrSkip,
    pauseSession,
    resumeSession,
    finishSession,
    fetchResult,
    fetchHistory,
    fetchQuizProgress,
    setQuestionFlag,
  }
})

