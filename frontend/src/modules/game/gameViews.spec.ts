import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import AnswerRevealBox from './components/AnswerRevealBox.vue'
import GameTimerBar from './components/GameTimerBar.vue'
import PlaySetupView from './PlaySetupView.vue'
import GameSessionView from './GameSessionView.vue'
import GameResultView from './GameResultView.vue'
import { __resetRetroSfxForTests } from '@/shared/audio/useRetroSfx'
import { ApiError, apiClient } from '@/shared/api/client'
import { useAuthStore } from '@/shared/stores/authStore'
import { useGameStore } from '@/shared/stores/gameStore'
import { useQuizStore } from '@/shared/stores/quizStore'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'
import type { GameModeDescriptor, GameResultDetail, GameSessionSnapshot, PublicQuizDetail } from '@/shared/types/api'

function makeModes(): GameModeDescriptor[] {
  const baseRules = {
    questionLimit: 0,
    reviewFilter: 'all' as const,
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
  }
  return [
    {
      id: 'classic',
      group: 'solo',
      nameKey: 'game.mode.classic.name',
      descriptionKey: 'game.mode.classic.desc',
      defaultRules: baseRules,
      capabilities: {
        usesPerQuestionTimer: true,
        usesGlobalTimer: false,
        supportsTopicFilter: true,
        supportsReviewFilter: false,
        supportsPause: true,
        supportsSkip: true,
        supportsImmediateReview: true,
      },
    },
    {
      id: 'practice',
      group: 'solo',
      nameKey: 'game.mode.practice.name',
      descriptionKey: 'game.mode.practice.desc',
      defaultRules: {
        ...baseRules,
        shuffleOptions: false,
        speedBonusEnabled: false,
        speedBonusMax: 0,
        streakBonusEnabled: false,
        streakStepBonus: 0,
        difficultyMultiplier: false,
        immediateFeedback: true,
      },
      capabilities: {
        usesPerQuestionTimer: false,
        usesGlobalTimer: false,
        supportsTopicFilter: true,
        supportsReviewFilter: true,
        supportsPause: true,
        supportsSkip: true,
        supportsImmediateReview: true,
      },
    },
    {
      id: 'time_attack',
      group: 'solo',
      nameKey: 'game.mode.time_attack.name',
      descriptionKey: 'game.mode.time_attack.desc',
      defaultRules: {
        ...baseRules,
        globalTimeLimitSec: 180,
        immediateFeedback: false,
        allowPause: false,
      },
      capabilities: {
        usesPerQuestionTimer: false,
        usesGlobalTimer: true,
        supportsTopicFilter: true,
        supportsReviewFilter: false,
        supportsPause: false,
        supportsSkip: true,
        supportsImmediateReview: false,
      },
    },
  ]
}

describe('Phase 3 GBA Game UI Components & Views', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.useRealTimers()
    vi.restoreAllMocks()
    __resetRetroSfxForTests()
  })

  it('AnswerRevealBox formats canonical correct answers across all 6 MVP question types', () => {
    const cases: Array<{ type: any; content: any; schema: any; expectText: string }> = [
      {
        type: 'single_choice',
        content: { text: 'Capital?', options: [{ id: 'a', text: 'Hà Nội' }, { id: 'b', text: 'Huế' }] },
        schema: { correctOptionId: 'a' },
        expectText: 'Hà Nội',
      },
      {
        type: 'multiple_choice',
        content: { text: 'Evens?', options: [{ id: 'a', text: '2' }, { id: 'b', text: '3' }, { id: 'c', text: '4' }] },
        schema: { correctOptionIds: ['a', 'c'] },
        expectText: '2, 4',
      },
      {
        type: 'true_false',
        content: { text: 'True?' },
        schema: { correctValue: true },
        expectText: t('game.reveal.trueVal'),
      },
      {
        type: 'short_answer',
        content: { text: 'Currency?' },
        schema: { acceptedAnswers: ['VND', 'Dong'], caseSensitive: false },
        expectText: 'VND / Dong',
      },
      {
        type: 'fill_blank',
        content: { template: 'A {{b1}} C' },
        schema: { blanks: { b1: { acceptedAnswers: ['B'], caseSensitive: false } } },
        expectText: 'B',
      },
      {
        type: 'matching',
        content: {
          text: 'Match',
          leftItems: [{ id: 'l1', text: 'VN' }],
          rightItems: [{ id: 'r1', text: 'Hà Nội' }],
        },
        schema: { pairs: { l1: 'r1' } },
        expectText: 'Hà Nội',
      },
    ]

    for (const c of cases) {
      const wrapper = mount(AnswerRevealBox, {
        props: {
          type: c.type,
          content: c.content,
          answerSchema: c.schema,
        },
      })
      expect(wrapper.text()).toContain(c.expectText)
    }
  })

  it('GameTimerBar renders accessible progressbar, danger state below 25%, and emits expired after grace window', async () => {
    vi.useFakeTimers()
    const baseMs = Date.UTC(2026, 11, 1, 10, 0, 0)
    vi.setSystemTime(baseMs)

    const wrapper = mount(GameTimerBar, {
      props: {
        label: 'Timer',
        startedAt: new Date(baseMs - 17_000).toISOString(),
        deadlineAt: new Date(baseMs + 3_000).toISOString(),
        serverNow: new Date(baseMs).toISOString(),
        totalDurationSec: 20,
      },
    })

    const bar = wrapper.get('[role="progressbar"]')
    expect(bar.attributes('aria-valuenow')).toBe('15')
    expect(wrapper.text()).toContain('00:03')
    expect(wrapper.html()).toContain('bg-[#DC2626]')

    // At +3100ms (past deadline, inside server 1000ms submissionGrace), timer shows 00:00 and has NOT prematurely emitted expired
    vi.advanceTimersByTime(3_100)
    await flushPromises()
    expect(wrapper.text()).toContain('00:00')
    expect(wrapper.emitted('expired')).toBeFalsy()

    // Past 1200ms client grace window (+4400ms total), expired fires cleanly once
    vi.advanceTimersByTime(1_300)
    await flushPromises()
    expect(wrapper.emitted('expired')).toBeTruthy()
    expect(wrapper.emitted('expired')?.length).toBe(1)
  })

  it('PlaySetupView filters practice topics/review options and starts a session', async () => {
    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = 'jwt'
    authStore.user = {
      id: 'u1',
      role: 'player',
      isGuest: false,
      username: 'learner',
      capabilities: { can_play_public_solo: true },
    }
    const systemStore = useSystemStore()
    systemStore.loaded = true

    const quizDetail: PublicQuizDetail = {
      id: 'quiz-1',
      slug: 'quiz-1',
      categoryId: 'c1',
      categorySlug: 'study',
      categoryName: 'Học tập',
      title: 'Bộ đề Ôn tập',
      description: 'Mô tả',
      tags: [],
      visibility: 'public',
      allowClone: true,
      defaultRules: {},
      status: 'published',
      topicCount: 1,
      questionCount: 5,
      createdAt: '2026-12-01T00:00:00Z',
      updatedAt: '2026-12-01T00:00:00Z',
      topics: [{ id: 'top-1', quizId: 'quiz-1', orderIndex: 0, title: 'Chuyên đề 1', description: '', createdAt: '' }],
      questions: [],
    }
    const quizStore = useQuizStore()
    vi.spyOn(quizStore, 'fetchQuizPublic').mockImplementation(async () => {
      quizStore.currentPublicQuiz = quizDetail
      return quizDetail
    })

    const gameStore = useGameStore()
    const modes = makeModes()
    vi.spyOn(gameStore, 'fetchModes').mockImplementation(async () => {
      gameStore.modes = modes
      return modes
    })
    const progSummary = {
      quizId: 'quiz-1',
      wrongCount: 2,
      flaggedCount: 2,
      wrongOrFlaggedCount: 3,
      masteredCount: 2,
    }
    vi.spyOn(gameStore, 'fetchQuizProgress').mockImplementation(async () => {
      gameStore.progressSummary = progSummary
      return progSummary
    })
    const startSpy = vi.spyOn(gameStore, 'startSession').mockResolvedValue({
      session: { id: 'sess-new' } as GameSessionSnapshot,
    })

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/', name: 'home', component: { template: '<div>Home</div>' } },
        { path: '/play/:quizId', name: 'play-setup', component: PlaySetupView },
        { path: '/sessions/:id', name: 'game-session', component: { template: '<div>Session</div>' } },
      ],
    })
    await router.push('/play/quiz-1')
    await router.isReady()

    const wrapper = mount(PlaySetupView, { global: { plugins: [router] } })
    await flushPromises()

    // Select Practice mode card
    const practiceBtn = wrapper.get('[data-test="mode-card-practice"]')
    await practiceBtn.trigger('click')
    expect(wrapper.text()).toContain('Chuyên đề 1')
    expect(wrapper.text()).toContain(t('game.setup.reviewFilter.wrong_or_flagged', { count: 3 }))

    // Select wrong_or_flagged radio and submit start
    await wrapper.get('[data-test="review-filter-wrong_or_flagged"]').setValue(true)
    await wrapper.get('[data-test="start-session-btn"]').trigger('click')
    await flushPromises()

    expect(startSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        quizId: 'quiz-1',
        mode: 'practice',
        rules: expect.objectContaining({ reviewFilter: 'wrong_or_flagged' }),
      }),
    )
    expect(router.currentRoute.value.path).toBe('/sessions/sess-new')
  })

  it('GameSessionView submits answer, shows feedback + breakdown, flags question, and handles 409 expired gracefully', async () => {
    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = 'jwt'
    authStore.user = { id: 'u1', role: 'player', isGuest: false, capabilities: { can_play_public_solo: true } }

    const snap: GameSessionSnapshot = {
      id: 'sess-1',
      quizId: 'quiz-1',
      quizTitle: 'Classic RPG',
      mode: 'classic',
      status: 'in_progress',
      version: 1,
      currentQuestionIndex: 0,
      totalQuestions: 2,
      awaitingNext: false,
      hasMoreQuestions: true,
      serverNow: '2026-12-01T10:00:00Z',
      questionStartedAt: '2026-12-01T10:00:00Z',
      questionDeadlineAt: '2026-12-01T10:00:20Z',
      pausedRemainingMs: 0,
      capabilities: makeModes()[0].capabilities,
      rules: makeModes()[0].defaultRules,
      player: {
        id: 'p1',
        displayName: 'Hero',
        score: 0,
        streak: 0,
        bestStreak: 0,
        correctCount: 0,
        answeredCount: 0,
        totalLatencyMs: 0,
      },
      currentQuestion: {
        id: 'sq-1',
        sourceQuestionId: 'src-q1',
        topicTitle: 'Topic 1',
        orderIndex: 0,
        type: 'true_false',
        content: { text: 'Water boils at 100C?' },
        settings: { difficulty: 'easy', basePoints: 100, timeLimit: 20, partialCredit: false },
      },
      answeredHistory: [],
    }

    const gameStore = useGameStore()
    const fetchSpy = vi.spyOn(gameStore, 'fetchSession').mockImplementation(async () => {
      gameStore.activeSession = snap
      return snap
    })
    const submitSpy = vi.spyOn(gameStore, 'submitAnswer').mockResolvedValueOnce({
      idempotentReplay: false,
      sessionQuestionId: 'sq-1',
      pointsAwarded: 140,
      scoreBreakdown: [{ component: 'base', delta: 100 }, { component: 'speed', delta: 40 }],
      evaluation: { isCorrect: true, correctnessRatio: 1, canonicalKey: 'true' },
      answerSchema: { correctValue: true },
      explanation: 'At 1 atm.',
      session: {
        ...snap,
        awaitingNext: true,
        player: { ...snap.player, score: 140, streak: 1, bestStreak: 1, correctCount: 1, answeredCount: 1 },
        currentQuestionFeedback: {
          sessionQuestionId: 'sq-1',
          evaluation: { isCorrect: true, correctnessRatio: 1, canonicalKey: 'true' },
          pointsAwarded: 140,
          scoreBreakdown: [{ component: 'base', delta: 100 }, { component: 'speed', delta: 40 }],
          answerSchema: { correctValue: true },
          explanation: 'At 1 atm.',
        },
      },
    })
    const flagSpy = vi.spyOn(gameStore, 'setQuestionFlag').mockResolvedValueOnce(true)

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/sessions/:id', name: 'game-session', component: GameSessionView },
        { path: '/sessions/:id/result', name: 'game-result', component: { template: '<div>Result</div>' } },
      ],
    })
    await router.push('/sessions/sess-1')
    await router.isReady()

    const wrapper = mount(GameSessionView, { global: { plugins: [router] } })
    await flushPromises()

    expect(wrapper.text()).toContain('Classic RPG')
    // Select True option inside TrueFalseRenderer and click Submit
    await wrapper.get('[data-test="tf-true"]').trigger('click')
    await wrapper.get('[data-test="game-submit-btn"]').trigger('click')
    await flushPromises()

    // Simulate updated session state stored by store mock
    expect(submitSpy).toHaveBeenCalled()
    gameStore.activeSession = await submitSpy.mock.results[0].value.then((r: any) => r.session)
    await flushPromises()

    expect(wrapper.text()).toContain('+140')
    expect(wrapper.text()).toContain('At 1 atm.')
    await wrapper.get('[data-test="game-flag-btn"]').trigger('click')
    expect(flagSpy).toHaveBeenCalledWith('src-q1', true)

    // Verify 409 ERR_QUESTION_EXPIRED refreshes session cleanly & short-answer cleared submission disables submit button
    submitSpy.mockRejectedValueOnce(new ApiError(409, 'ERR_QUESTION_EXPIRED'))
    gameStore.activeSession = snap
    await flushPromises()
    await wrapper.get('[data-test="game-submit-btn"]').trigger('click')
    await flushPromises()
    expect(fetchSpy.mock.calls.length).toBeGreaterThanOrEqual(2)

    // Hydrated initial flag + empty short_answer guards
    const shortQSnap: GameSessionSnapshot = {
      ...snap,
      id: 'sess-short',
      currentQuestion: {
        id: 'sq-short',
        sourceQuestionId: 'src-short',
        topicTitle: 'Short',
        orderIndex: 0,
        type: 'short_answer',
        content: { text: 'Enter ISO code' },
        settings: { difficulty: 'easy', basePoints: 100, timeLimit: 20, partialCredit: false },
        isFlagged: true,
      },
    }
    fetchSpy.mockRestore()
    vi.spyOn(apiClient, 'get').mockResolvedValueOnce({ session: shortQSnap })
    await router.push('/sessions/sess-short')
    await flushPromises()
    expect(wrapper.get('[data-test="game-flag-btn"]').text()).toContain(t('game.hud.flaggedQuestion'))
    await wrapper.get('input[type="text"]').setValue('   ')
    expect((wrapper.get('[data-test="game-submit-btn"]').element as HTMLButtonElement).disabled).toBe(true)
  })

  it('GameResultView renders rank crest, topic breakdown bars, question reviews, and wrong-question practice launch', async () => {
    const authStore = useAuthStore()
    authStore.initialized = true
    authStore.accessToken = 'jwt'
    authStore.user = { id: 'u1', role: 'player', isGuest: false, capabilities: { can_play_public_solo: true } }

    const detail: GameResultDetail = {
      sessionId: 'sess-1',
      quizId: 'quiz-1',
      quizTitle: 'TTTDQT Final',
      mode: 'classic',
      rules: makeModes()[0].defaultRules,
      status: 'completed',
      summary: {
        totalQuestions: 2,
        answeredCount: 2,
        correctCount: 1,
        partialCount: 0,
        incorrectCount: 1,
        skippedCount: 0,
        timedOutCount: 0,
        unansweredCount: 0,
        score: 140,
        maxPossibleScore: 300,
        accuracyPercent: 50,
        bestStreak: 1,
        totalLatencyMs: 6000,
        avgLatencyMs: 3000,
        durationSec: 20,
        rank: 'C',
      },
      topicBreakdown: [
        {
          topicTitle: 'Thanh toán L/C',
          totalQuestions: 2,
          answeredCount: 2,
          correctCount: 1,
          accuracyPercent: 50,
          avgLatencyMs: 3000,
          pointsEarned: 140,
        },
      ],
      questionReviews: [
        {
          sessionQuestionId: 'sq1',
          sourceQuestionId: 'q1',
          orderIndex: 0,
          topicTitle: 'Thanh toán L/C',
          type: 'true_false',
          content: { text: 'Q1?' },
          answerSchema: { correctValue: true },
          settings: { difficulty: 'easy', basePoints: 100, timeLimit: 20, partialCredit: false },
          explanation: 'Because true.',
          answered: true,
          skipped: false,
          timedOut: false,
          submission: { value: true },
          isCorrect: true,
          correctnessRatio: 1,
          latencyMs: 2500,
          pointsAwarded: 140,
        },
      ],
    }

    const gameStore = useGameStore()
    vi.spyOn(gameStore, 'fetchResult').mockImplementation(async () => {
      gameStore.result = detail
      return detail
    })
    const startSpy = vi.spyOn(gameStore, 'startSession').mockResolvedValue({
      session: { id: 'sess-practice' } as GameSessionSnapshot,
    })

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/', name: 'home', component: { template: '<div>Home</div>' } },
        { path: '/play/:quizId', name: 'play-setup', component: { template: '<div>Setup</div>' } },
        { path: '/history', name: 'game-history', component: { template: '<div>History</div>' } },
        { path: '/sessions/:id/result', name: 'game-result', component: GameResultView },
        { path: '/sessions/:id', name: 'game-session', component: { template: '<div>Session</div>' } },
      ],
    })
    await router.push('/sessions/sess-1/result')
    await router.isReady()

    const wrapper = mount(GameResultView, { global: { plugins: [router] } })
    await flushPromises()

    expect(wrapper.text()).toContain('Thanh toán L/C')
    expect(wrapper.text()).toContain('Because true.')
    expect(wrapper.text()).toContain('140')

    await wrapper.get('[data-test="practice-wrong-btn"]').trigger('click')
    await flushPromises()
    expect(startSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        quizId: 'quiz-1',
        mode: 'practice',
        rules: expect.objectContaining({ reviewFilter: 'wrong' }),
      }),
    )
    expect(router.currentRoute.value.path).toBe('/sessions/sess-practice')
  })
})
