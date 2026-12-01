import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { apiClient } from '@/shared/api/client'
import { resolveNavigationGuard } from '@/app/router'
import { useAuthStore } from '@/shared/stores/authStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { useGameStore } from '@/shared/stores/gameStore'
import { t } from '@/shared/i18n/vi'

describe('useGameStore and Phase 3 router guards', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    sessionStorage.clear()
    vi.restoreAllMocks()
  })

  it('caches game mode descriptors after fetchModes', async () => {
    const getSpy = vi.spyOn(apiClient, 'get').mockResolvedValueOnce({
      modes: [
        {
          id: 'classic',
          group: 'solo',
          nameKey: 'game.mode.classic.name',
          descriptionKey: 'game.mode.classic.desc',
          capabilities: {
            usesPerQuestionTimer: true,
            usesGlobalTimer: false,
            supportsTopicFilter: true,
            supportsReviewFilter: false,
            supportsPause: true,
            supportsSkip: true,
            supportsImmediateReview: true,
            supportsScoring: true,
            supportsSurvival: true,
            supportsFreeSheet: true,
          },
          defaultRules: {
            questionLimit: 0,
            reviewFilter: 'all',
            shuffleQuestions: false,
            shuffleOptions: true,
            questionTimeLimitSec: 0,
            globalTimeLimitSec: 0,
            speedBonusEnabled: true,
            speedBonusMax: 50,
            streakBonusEnabled: true,
            streakStepBonus: 10,
            streakMaxCap: 5,
            difficultyMultiplier: true,
            negativePenalty: 0,
            minScore: 0,
            immediateFeedback: true,
            allowPause: true,
            allowSkip: true,
          },
        },
      ],
    })

    const store = useGameStore()
    const first = await store.fetchModes()
    const second = await store.fetchModes()

    expect(first).toHaveLength(1)
    expect(second).toHaveLength(1)
    expect(getSpy).toHaveBeenCalledTimes(1)
    expect(getSpy).toHaveBeenCalledWith('/game-modes')
  })

  it('persists anonymous playerToken in sessionStorage and attaches X-Session-Player-Token across session calls', async () => {
    const sampleSession = {
      id: 'sess-123',
      quizTitle: 'Quiz 1',
      mode: 'classic',
      status: 'in_progress',
      version: 1,
      currentQuestionIndex: 0,
      totalQuestions: 1,
      awaitingNext: false,
      hasMoreQuestions: false,
      serverNow: '2026-12-01T10:00:00Z',
      pausedRemainingMs: 0,
      capabilities: {
        usesPerQuestionTimer: true,
        usesGlobalTimer: false,
        supportsTopicFilter: true,
        supportsReviewFilter: false,
        supportsPause: true,
        supportsSkip: true,
        supportsImmediateReview: true,
        supportsScoring: true,
        supportsSurvival: true,
        supportsFreeSheet: true,
      },
      rules: {
        questionLimit: 0,
        reviewFilter: 'all',
        shuffleQuestions: false,
        shuffleOptions: false,
        questionTimeLimitSec: 0,
        globalTimeLimitSec: 0,
        speedBonusEnabled: true,
        speedBonusMax: 50,
        streakBonusEnabled: true,
        streakStepBonus: 10,
        streakMaxCap: 5,
        difficultyMultiplier: true,
        negativePenalty: 0,
        minScore: 0,
        immediateFeedback: true,
        allowPause: true,
        allowSkip: true,
      },
      player: {
        id: 'p1',
        displayName: 'Khách',
        score: 0,
        streak: 0,
        bestStreak: 0,
        correctCount: 0,
        answeredCount: 0,
        totalLatencyMs: 0,
      },
      answeredHistory: [],
    }

    const postSpy = vi.spyOn(apiClient, 'post')
      .mockResolvedValueOnce({ session: sampleSession, playerToken: 'secret-tok-abc' })
      .mockResolvedValueOnce({
        idempotentReplay: false,
        sessionQuestionId: 'q1',
        pointsAwarded: 120,
        scoreBreakdown: [{ component: 'base', delta: 100 }],
        session: { ...sampleSession, awaitingNext: true, player: { ...sampleSession.player, score: 120 } },
      })
      .mockResolvedValueOnce({ session: { ...sampleSession, status: 'paused' } })
      .mockResolvedValueOnce({ session: { ...sampleSession, status: 'in_progress' } })
      .mockResolvedValueOnce({ session: { ...sampleSession, status: 'completed' } })
      .mockResolvedValueOnce({ session: { ...sampleSession, status: 'completed' } })

    const getSpy = vi.spyOn(apiClient, 'get')
      .mockResolvedValueOnce({ session: sampleSession })
      .mockResolvedValueOnce({ result: { sessionId: 'sess-123', summary: { rank: 'S' } } })

    const putSpy = vi.spyOn(apiClient, 'put')
      .mockResolvedValueOnce({ session: { ...sampleSession, drafts: { q1: { value: true } } } })

    const store = useGameStore()
    await store.startSession({ quizId: 'quiz-1', mode: 'classic', displayName: 'Khách' })
    expect(postSpy).toHaveBeenNthCalledWith(1, '/sessions', { quizId: 'quiz-1', mode: 'classic', displayName: 'Khách' })

    const expectedHeaders = { headers: { 'X-Session-Player-Token': 'secret-tok-abc' } }
    await store.fetchSession('sess-123')
    expect(getSpy).toHaveBeenNthCalledWith(1, '/sessions/sess-123', expectedHeaders)

    await store.putDraft('sess-123', 'q1', { value: true })
    expect(putSpy).toHaveBeenCalledWith(
      '/sessions/sess-123/drafts',
      { sessionQuestionId: 'q1', submission: { value: true } },
      expectedHeaders,
    )

    await store.submitAnswer('sess-123', 'q1', { value: true }, 'idemp-1')
    expect(postSpy).toHaveBeenNthCalledWith(
      2,
      '/sessions/sess-123/answers',
      { sessionQuestionId: 'q1', idempotencyKey: 'idemp-1', submission: { value: true } },
      expectedHeaders,
    )

    await store.pauseSession('sess-123')
    expect(postSpy).toHaveBeenNthCalledWith(3, '/sessions/sess-123/pause', {}, expectedHeaders)

    await store.resumeSession('sess-123')
    expect(postSpy).toHaveBeenNthCalledWith(4, '/sessions/sess-123/resume', {}, expectedHeaders)

    await store.nextOrSkip('sess-123', false)
    expect(postSpy).toHaveBeenNthCalledWith(5, '/sessions/sess-123/next', { skip: false }, expectedHeaders)

    await store.finishSession('sess-123')
    expect(postSpy).toHaveBeenNthCalledWith(6, '/sessions/sess-123/finish', {}, expectedHeaders)

    await store.fetchResult('sess-123')
    expect(getSpy).toHaveBeenNthCalledWith(2, '/sessions/sess-123/result', expectedHeaders)
  })

  it('maps Phase 3 error codes cleanly in vi dictionary and redirects guest or anon away from /history', async () => {
    expect(t('ERR_QUESTION_EXPIRED')).not.toBe('ERR_QUESTION_EXPIRED')
    expect(t('ERR_SESSION_COMPLETED')).not.toBe('ERR_SESSION_COMPLETED')
    expect(t('ERR_GAME_MODE_NOT_FOUND')).not.toBe('ERR_GAME_MODE_NOT_FOUND')
    expect(t('ERR_NO_MATCHING_QUESTIONS')).not.toBe('ERR_NO_MATCHING_QUESTIONS')
    expect(t('ERR_PLAYER_ELIMINATED')).not.toBe('ERR_PLAYER_ELIMINATED')

    const systemStore = useSystemStore()
    systemStore.loaded = true
    const authStore = useAuthStore()
    authStore.initialized = true

    // Unauthenticated blocked from /history -> redirected to /login
    expect(resolveNavigationGuard({ requiresAuth: true, requiresRegisteredUser: true }, '/history', authStore)).toEqual({
      name: 'login',
      query: { redirect: '/history' },
    })

    // Guest JWT caller blocked from /history -> redirected to home forbidden
    authStore.accessToken = 'guest-jwt'
    authStore.user = {
      id: 'guest-id',
      role: 'guest',
      isGuest: true,
      guestName: 'Khách',
      capabilities: { can_play_public_solo: true },
    }
    expect(resolveNavigationGuard({ requiresAuth: true, requiresRegisteredUser: true }, '/history', authStore)).toEqual({
      name: 'home',
      query: { error: 'forbidden' },
    })

    // Registered player allowed
    authStore.user = {
      id: 'user-1',
      role: 'player',
      isGuest: false,
      capabilities: { can_play_public_solo: true },
    }
    expect(resolveNavigationGuard({ requiresAuth: true, requiresRegisteredUser: true }, '/history', authStore)).toBe(true)
  })
})
