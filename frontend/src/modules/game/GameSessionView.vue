<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Bookmark, Check, ChevronLeft, ChevronRight, Flag, Pause, Play, SkipForward } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import QuestionRenderer from '@/shared/components/question/QuestionRenderer.vue'
import GameTimerBar from '@/shared/components/game/GameTimerBar.vue'
import ScoreDeltaBanner from '@/shared/components/game/ScoreDeltaBanner.vue'
import AnswerRevealBox from '@/shared/components/game/AnswerRevealBox.vue'
import { ApiError } from '@/shared/api/client'
import { useAuthStore } from '@/shared/stores/authStore'
import { useGameStore } from '@/shared/stores/gameStore'
import { t } from '@/shared/i18n/vi'
import type { PublicQuestionItem, QuestionSubmission } from '@/shared/types/api'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const gameStore = useGameStore()
const { playSelect, playSuccess, playError, playNav } = useRetroSfx()

const sessionId = computed(() => String(route.params.id ?? ''))
const isRegisteredUser = computed(() => authStore.isAuthenticated && !authStore.isGuest)

const submission = ref<QuestionSubmission | undefined>(undefined)
const showFinishModal = ref(false)
const expiredNotice = ref<string | null>(null)
const activeSheetIndex = ref(0)
const localDrafts = reactive<Record<string, QuestionSubmission>>({})
const hydratingSheet = ref(false)
const draftStatusLabel = ref('')
let expiredRetryTimer: ReturnType<typeof setTimeout> | null = null
let draftSaveTimer: ReturnType<typeof setTimeout> | null = null

function clearExpiredRetryTimer(): void {
  if (expiredRetryTimer !== null) {
    clearTimeout(expiredRetryTimer)
    expiredRetryTimer = null
  }
}

function clearDraftSaveTimer(): void {
  if (draftSaveTimer !== null) {
    clearTimeout(draftSaveTimer)
    draftSaveTimer = null
  }
}

const session = computed(() => gameStore.activeSession)

const isFreeSheet = computed(
  () => session.value?.rules.navigationMode === 'free_sheet' && (session.value?.questions?.length ?? 0) > 0,
)

const activeQuestionDTO = computed(() => {
  const s = session.value
  if (!s) {
    return null
  }
  if (isFreeSheet.value && s.questions && s.questions.length > 0) {
    const idx = Math.max(0, Math.min(activeSheetIndex.value, s.questions.length - 1))
    return s.questions[idx] ?? null
  }
  return s.currentQuestion ?? null
})

function isSubmissionComplete(qType: string | undefined, sub: QuestionSubmission | undefined): boolean {
  const raw = sub as Record<string, unknown> | undefined
  if (!raw || !qType) {
    return false
  }
  switch (qType) {
    case 'single_choice':
      return typeof raw.selectedOptionId === 'string' && raw.selectedOptionId.trim().length > 0
    case 'multiple_choice':
      return Array.isArray(raw.selectedOptionIds) && raw.selectedOptionIds.length > 0
    case 'true_false':
      return typeof raw.value === 'boolean'
    case 'short_answer':
      return typeof raw.text === 'string' && raw.text.trim().length > 0
    case 'fill_blank': {
      const blanks = (raw.blanks as Record<string, string> | undefined) ?? {}
      const values = Object.values(blanks)
      return values.length > 0 && values.every((v) => typeof v === 'string' && v.trim().length > 0)
    }
    case 'matching': {
      const pairs = (raw.pairs as Record<string, string> | undefined) ?? {}
      return Object.keys(pairs).length > 0
    }
    default:
      return true
  }
}

const hasValidSubmission = computed(() => isSubmissionComplete(currentQuestionProp.value?.type, submission.value))

const currentQuestionProp = computed<PublicQuestionItem | null>(() => {
  const s = session.value
  const q = activeQuestionDTO.value
  if (!s || !q) {
    return null
  }
  return {
    id: q.id,
    quizId: s.quizId ?? '',
    topicId: q.topicId,
    type: q.type,
    content: q.content,
    settings: q.settings,
    orderIndex: q.orderIndex,
  }
})

const settledAnswerIds = computed(() => {
  const set = new Set<string>()
  for (const item of session.value?.answeredHistory ?? []) {
    set.add(item.sessionQuestionId)
  }
  return set
})

const draftedQuestionCount = computed(() => {
  const qs = session.value?.questions ?? []
  let count = 0
  for (const q of qs) {
    if (settledAnswerIds.value.has(q.id) || localDrafts[q.id] || session.value?.drafts?.[q.id]) {
      count++
    }
  }
  return count
})

const currentDisplayIndex = computed(() =>
  isFreeSheet.value ? activeSheetIndex.value : (session.value?.currentQuestionIndex ?? 0),
)

const progressPercent = computed(() => {
  const s = session.value
  if (!s || s.totalQuestions <= 0) {
    return 0
  }
  if (isFreeSheet.value) {
    return Math.min(100, Math.round((draftedQuestionCount.value / s.totalQuestions) * 100))
  }
  return Math.min(100, Math.round(((s.currentQuestionIndex + 1) / s.totalQuestions) * 100))
})

const feedbackInfo = computed(() => {
  const s = session.value
  const q = activeQuestionDTO.value
  if (!s || !q) {
    return null
  }
  if (isFreeSheet.value && s.checkedFeedback?.[q.id]) {
    return s.checkedFeedback[q.id]
  }
  if (s.currentQuestionFeedback && s.currentQuestionFeedback.sessionQuestionId === q.id) {
    return s.currentQuestionFeedback
  }
  const out = gameStore.lastOutcome
  if (out && out.sessionQuestionId === q.id && out.evaluation) {
    return {
      sessionQuestionId: out.sessionQuestionId,
      evaluation: out.evaluation,
      pointsAwarded: out.pointsAwarded,
      scoreBreakdown: out.scoreBreakdown ?? [],
      answerSchema: out.answerSchema,
      explanation: out.explanation,
    }
  }
  return null
})

const isCurrentSheetLocked = computed(() => {
  const q = activeQuestionDTO.value
  if (!q) {
    return false
  }
  return Boolean(feedbackInfo.value) || (isFreeSheet.value && settledAnswerIds.value.has(q.id))
})

const isPaused = computed(() => session.value?.status === 'paused')

const currentSourceQuestionId = computed(() => activeQuestionDTO.value?.sourceQuestionId ?? '')

const isFlagged = computed(() =>
  Boolean(currentSourceQuestionId.value && gameStore.flaggedQuestions[currentSourceQuestionId.value]),
)

const activeTimerConfig = computed(() => {
  const s = session.value
  if (!s) {
    return null
  }
  if (s.questionDeadlineAt || (isPaused.value && s.capabilities.usesPerQuestionTimer)) {
    return {
      label: t('game.hud.questionTimerLabel'),
      startedAt: s.questionStartedAt,
      deadlineAt: s.questionDeadlineAt,
      totalDurationSec: s.rules.questionTimeLimitSec > 0
        ? s.rules.questionTimeLimitSec
        : Math.max(s.currentQuestion?.settings.timeLimit ?? 20, 5),
    }
  }
  if (s.sessionDeadlineAt || (isPaused.value && s.capabilities.usesGlobalTimer)) {
    return {
      label: t('game.hud.globalTimerLabel'),
      startedAt: s.startedAt,
      deadlineAt: s.sessionDeadlineAt,
      totalDurationSec: s.rules.globalTimeLimitSec || 180,
    }
  }
  return null
})

async function flushDraftSave(questionId?: string, sub?: QuestionSubmission): Promise<void> {
  clearDraftSaveTimer()
  const s = session.value
  const q = questionId
    ? s?.questions?.find((item) => item.id === questionId)
    : activeQuestionDTO.value
  const payload = sub ?? submission.value
  if (!s || !q || !isFreeSheet.value || s.status !== 'in_progress') {
    return
  }
  if (settledAnswerIds.value.has(q.id) || !isSubmissionComplete(q.type, payload)) {
    return
  }
  try {
    draftStatusLabel.value = t('game.hud.draftSaving')
    await gameStore.putDraft(s.id, q.id, payload!)
    draftStatusLabel.value = t('game.hud.draftSaved')
  } catch {
    draftStatusLabel.value = ''
  }
}

function hydrateCurrentSheetQuestion(): void {
  if (!isFreeSheet.value || !activeQuestionDTO.value) {
    return
  }
  const qId = activeQuestionDTO.value.id
  hydratingSheet.value = true
  submission.value = localDrafts[qId] ?? session.value?.drafts?.[qId] ?? undefined
  hydratingSheet.value = false
}

async function selectSheetQuestion(targetIdx: number): Promise<void> {
  const qs = session.value?.questions ?? []
  if (targetIdx < 0 || targetIdx >= qs.length || targetIdx === activeSheetIndex.value) {
    return
  }
  playSelect()
  const prevQ = activeQuestionDTO.value
  const prevSub = submission.value
  if (prevQ && !isCurrentSheetLocked.value && isSubmissionComplete(prevQ.type, prevSub)) {
    localDrafts[prevQ.id] = prevSub!
    await flushDraftSave(prevQ.id, prevSub)
  } else {
    clearDraftSaveTimer()
  }
  activeSheetIndex.value = targetIdx
  hydrateCurrentSheetQuestion()
}

async function syncAndRouteIfCompleted(): Promise<void> {
  clearExpiredRetryTimer()
  try {
    const snap = await gameStore.fetchSession(sessionId.value)
    if (snap.drafts) {
      for (const [k, v] of Object.entries(snap.drafts)) {
        if (!localDrafts[k]) {
          localDrafts[k] = v
        }
      }
    }
    if (snap.rules.navigationMode === 'free_sheet') {
      hydrateCurrentSheetQuestion()
    }
    if (snap.status === 'completed') {
      await router.replace(`/sessions/${sessionId.value}/result`)
      return
    }
    if (snap.status === 'in_progress') {
      const serverMs = Date.parse(snap.serverNow)
      const qDead = snap.questionDeadlineAt ? Date.parse(snap.questionDeadlineAt) : NaN
      const sDead = snap.sessionDeadlineAt ? Date.parse(snap.sessionDeadlineAt) : NaN
      const activeDead = Number.isFinite(qDead) ? qDead : sDead
      if (Number.isFinite(serverMs) && Number.isFinite(activeDead) && serverMs >= activeDead - 100) {
        expiredRetryTimer = setTimeout(() => {
          void syncAndRouteIfCompleted()
        }, 1200)
      }
    }
  } catch {
    // Store error message handles banner display cleanly
  }
}

async function handleSubmit(): Promise<void> {
  const s = session.value
  const q = activeQuestionDTO.value
  if (!s || !q || !submission.value) {
    return
  }
  clearDraftSaveTimer()
  expiredNotice.value = null
  try {
    const outcome = await gameStore.submitAnswer(s.id, q.id, submission.value)
    delete localDrafts[q.id]
    if (outcome.evaluation) {
      if (outcome.evaluation.isCorrect) {
        playSuccess()
      } else {
        playError()
      }
    } else {
      playSelect()
    }
    if (outcome.session.status === 'completed') {
      await router.push(`/sessions/${s.id}/result`)
    }
  } catch (err) {
    playError()
    if (err instanceof ApiError && err.code === 'ERR_PLAYER_ELIMINATED') {
      expiredNotice.value = t('game.hud.eliminatedNotice')
      await router.replace(`/sessions/${s.id}/result`)
    } else if (err instanceof ApiError && err.code === 'ERR_QUESTION_EXPIRED') {
      expiredNotice.value = t('game.hud.questionExpiredNotice')
      await syncAndRouteIfCompleted()
    } else if (err instanceof ApiError && err.code === 'ERR_SESSION_COMPLETED') {
      expiredNotice.value = t('game.hud.sessionExpiredRedirect')
      await router.replace(`/sessions/${s.id}/result`)
    }
  }
}

async function handleNext(skip = false): Promise<void> {
  if (!session.value) {
    return
  }
  playSelect()
  expiredNotice.value = null
  try {
    const snap = await gameStore.nextOrSkip(session.value.id, skip)
    if (snap.status === 'completed') {
      await router.push(`/sessions/${snap.id}/result`)
    }
  } catch (err) {
    playError()
    if (err instanceof ApiError && (err.code === 'ERR_SESSION_COMPLETED' || err.code === 'ERR_PLAYER_ELIMINATED')) {
      await router.replace(`/sessions/${session.value.id}/result`)
    }
  }
}

async function handlePauseToggle(): Promise<void> {
  if (!session.value) {
    return
  }
  playSelect()
  try {
    if (isPaused.value) {
      await gameStore.resumeSession(session.value.id)
    } else {
      await flushDraftSave()
      await gameStore.pauseSession(session.value.id)
    }
  } catch {
    playError()
  }
}

async function handleConfirmFinish(): Promise<void> {
  if (!session.value) {
    return
  }
  playNav()
  showFinishModal.value = false
  try {
    await flushDraftSave()
    const snap = await gameStore.finishSession(session.value.id)
    await router.push(`/sessions/${snap.id}/result`)
  } catch {
    playError()
  }
}

async function handleToggleFlag(): Promise<void> {
  if (!isRegisteredUser.value || !currentSourceQuestionId.value) {
    return
  }
  playSelect()
  try {
    await gameStore.setQuestionFlag(currentSourceQuestionId.value, !isFlagged.value)
  } catch {
    playError()
  }
}

async function handleTimerExpired(): Promise<void> {
  await syncAndRouteIfCompleted()
}

watch(
  () => sessionId.value,
  (newId) => {
    clearExpiredRetryTimer()
    clearDraftSaveTimer()
    submission.value = undefined
    activeSheetIndex.value = 0
    for (const k of Object.keys(localDrafts)) {
      delete localDrafts[k]
    }
    draftStatusLabel.value = ''
    expiredNotice.value = null
    if (gameStore.activeSession && gameStore.activeSession.id !== newId) {
      gameStore.clearActiveSession()
    }
    void syncAndRouteIfCompleted()
  },
)

watch(
  () => session.value?.currentQuestion?.id,
  (newId, oldId) => {
    if (!isFreeSheet.value && newId !== oldId) {
      submission.value = undefined
    }
  },
)

watch(
  submission,
  (newSub) => {
    if (hydratingSheet.value || !isFreeSheet.value || isCurrentSheetLocked.value || isPaused.value) {
      return
    }
    const q = activeQuestionDTO.value
    if (!q) {
      return
    }
    if (isSubmissionComplete(q.type, newSub)) {
      localDrafts[q.id] = newSub!
      clearDraftSaveTimer()
      draftSaveTimer = setTimeout(() => {
        void flushDraftSave(q.id, newSub)
      }, 300)
    }
  },
  { deep: true },
)

onBeforeUnmount(() => {
  clearExpiredRetryTimer()
  clearDraftSaveTimer()
})

onMounted(async () => {
  gameStore.clearError()
  if (gameStore.activeSession && gameStore.activeSession.id !== sessionId.value) {
    gameStore.clearActiveSession()
  }
  await syncAndRouteIfCompleted()
})
</script>

<template>
  <div class="mx-auto max-w-4xl space-y-5 px-4 py-6 sm:px-6">
    <div v-if="gameStore.errorMessage" role="alert" class="gba-alert-error px-4 py-3 text-sm font-medium">
      {{ gameStore.errorMessage }}
    </div>

    <div v-if="expiredNotice" role="status" class="gba-alert-warn px-4 py-3 text-sm font-semibold">
      {{ expiredNotice }}
    </div>

    <div v-if="gameStore.loading && !session" class="gba-panel p-8 text-center text-sm font-medium text-[#475569]">
      {{ t('game.hud.loadingSession') }}
    </div>

    <template v-else-if="session">
      <!-- GBA Top RPG HUD -->
      <header class="gba-dialog space-y-3 bg-[#E7DEC0] p-4 sm:p-5">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="space-y-1">
            <div class="flex flex-wrap items-center gap-2">
              <span class="gba-badge gba-badge-cobalt">{{ t(`game.mode.${session.mode}.name`) }}</span>
              <span class="gba-badge gba-badge-neutral">
                {{ t('game.hud.questionCounter', { current: Math.min(currentDisplayIndex + 1, session.totalQuestions), total: session.totalQuestions }) }}
              </span>
              <div
                v-if="(session.rules.maxLives ?? 0) > 0"
                data-test="survival-lives-hud"
                class="gba-badge gba-badge-danger flex items-center gap-1"
                :aria-label="t('game.hud.livesLabel', { lives: session.player.remainingLives ?? 0, max: session.rules.maxLives })"
              >
                <PixelIcon
                  v-for="n in (session.rules.maxLives ?? 0)"
                  :key="n"
                  name="heart"
                  size="sm"
                  :class="n <= (session.player.remainingLives ?? 0) ? '' : 'opacity-25 grayscale'"
                />
                <span>{{ session.player.remainingLives ?? 0 }}/{{ session.rules.maxLives }}</span>
              </div>
              <span v-if="session.player.streak >= 2" class="gba-badge gba-badge-gold">
                <PixelIcon name="bolt" size="sm" />
                <span>{{ t('game.hud.streakLabel', { count: session.player.streak }) }}</span>
              </span>
            </div>
            <h1 class="font-pixel text-2xl font-extrabold tracking-[0.02em] text-[#1E293B]">
              {{ session.quizTitle }}
            </h1>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <div class="border-[3px] border-[#1E293B] bg-[#FFFDF5] px-3.5 py-1.5 text-right shadow-[2px_2px_0_#1E293B]">
              <span class="block text-[10px] font-bold uppercase text-[#475569]">{{ t('game.hud.scoreLabel') }}</span>
              <span class="font-pixel text-xl font-extrabold text-[#1E293B]">{{ session.player.score }}</span>
            </div>

            <button
              v-if="session.rules.allowPause && session.status !== 'completed'"
              type="button"
              data-test="game-pause-btn"
              :disabled="gameStore.mutating"
              class="gba-btn gba-btn-secondary gba-btn-compact px-3.5 py-2"
              @click="handlePauseToggle"
            >
              <Play v-if="isPaused" class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <Pause v-else class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ isPaused ? t('game.hud.resumeBtn') : t('game.hud.pauseBtn') }}</span>
            </button>

            <button
              type="button"
              data-test="game-finish-btn"
              class="gba-btn gba-btn-ghost gba-btn-compact px-3.5 py-2"
              @click="showFinishModal = true; playSelect()"
            >
              <Flag class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ isFreeSheet ? t('game.hud.finishExamBtn') : t('game.hud.finishEarlyBtn') }}</span>
            </button>
          </div>
        </div>

        <!-- Question Progression Track -->
        <div
          role="progressbar"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-valuenow="progressPercent"
          :aria-label="t('game.hud.questionCounter', { current: Math.min(currentDisplayIndex + 1, session.totalQuestions), total: session.totalQuestions })"
          class="gba-progress-track"
        >
          <div class="gba-progress-fill bg-[#2563EB]" :style="{ width: `${progressPercent}%` }" />
        </div>

        <!-- Isolated Server-Synchronized Timer Bar -->
        <GameTimerBar
          v-if="activeTimerConfig"
          :label="activeTimerConfig.label"
          :started-at="activeTimerConfig.startedAt"
          :deadline-at="activeTimerConfig.deadlineAt"
          :server-now="session.serverNow"
          :total-duration-sec="activeTimerConfig.totalDurationSec"
          :paused="isPaused"
          :paused-remaining-ms="session.pausedRemainingMs"
          @expired="handleTimerExpired"
        />
        <div v-else class="text-xs font-bold text-[#14532D]">
          {{ t('game.hud.untimedLabel') }}
        </div>
      </header>

      <!-- Free-Sheet Question Grid Navigator -->
      <section v-if="isFreeSheet && !isPaused" class="gba-panel space-y-3 p-4">
        <div class="flex flex-wrap items-center justify-between gap-2 text-xs font-bold text-[#1E293B]">
          <span>{{ t('game.hud.freeSheetGridTitle', { drafted: draftedQuestionCount, total: session.totalQuestions }) }}</span>
          <span v-if="draftStatusLabel" class="text-[#14532D]">{{ draftStatusLabel }}</span>
        </div>
        <div class="flex flex-wrap gap-2">
          <button
            v-for="(qItem, idx) in session.questions"
            :key="qItem.id"
            type="button"
            :data-test="`sheet-nav-${idx}`"
            class="gba-btn gba-btn-compact min-w-10 px-2.5 py-1.5"
            :class="
              idx === activeSheetIndex
                ? 'gba-btn-primary'
                : session.checkedFeedback?.[qItem.id]?.evaluation.isCorrect
                  ? 'border-[#16A34A] bg-[#DCFCE7] text-[#14532D]'
                  : session.checkedFeedback?.[qItem.id]
                    ? 'border-[#DC2626] bg-[#FEE2E2] text-[#991B1B]'
                    : (localDrafts[qItem.id] || session.drafts?.[qItem.id])
                      ? 'gba-btn-gold'
                      : 'gba-btn-secondary'
            "
            @click="selectSheetQuestion(idx)"
          >
            <span>{{ idx + 1 }}</span>
            <Bookmark
              v-if="qItem.sourceQuestionId && gameStore.flaggedQuestions[qItem.sourceQuestionId]"
              class="h-3 w-3"
              aria-hidden="true"
            />
          </button>
        </div>
      </section>

      <!-- Paused Overlay Mask -->
      <section v-if="isPaused" class="gba-dialog space-y-4 p-8 text-center">
        <PixelIcon name="controller" size="lg" class="mx-auto" />
        <h2 class="font-pixel text-2xl font-extrabold text-[#1E293B]">{{ t('game.hud.pausedOverlayTitle') }}</h2>
        <p class="mx-auto max-w-md text-sm text-[#475569]">{{ t('game.hud.pausedOverlayDesc') }}</p>
        <button type="button" class="gba-btn gba-btn-gold px-6 py-2.5" @click="handlePauseToggle">
          <Play class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('game.hud.resumeBtn') }}</span>
        </button>
      </section>

      <!-- Active Question Stage -->
      <section v-else-if="currentQuestionProp" class="gba-panel space-y-5 p-6">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b-2 border-[#E7DEC0] pb-3">
          <div class="flex flex-wrap items-center gap-2">
            <span v-if="activeQuestionDTO?.topicTitle" class="gba-badge bg-[#DBEAFE] text-[#1E3A8A]">
              {{ activeQuestionDTO.topicTitle }}
            </span>
            <span class="gba-badge gba-badge-neutral">
              {{ t(`question.type.${currentQuestionProp.type}`) }}
            </span>
          </div>

          <button
            v-if="isRegisteredUser && currentSourceQuestionId"
            type="button"
            data-test="game-flag-btn"
            class="gba-btn gba-btn-compact px-3 py-1.5"
            :class="isFlagged ? 'gba-btn-gold' : 'gba-btn-ghost'"
            @click="handleToggleFlag"
          >
            <Bookmark class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ isFlagged ? t('game.hud.flaggedQuestion') : t('game.hud.flagQuestion') }}</span>
          </button>
        </div>

        <QuestionRenderer
          :key="currentQuestionProp.id"
          v-model="submission"
          :question="currentQuestionProp"
          :disabled="isCurrentSheetLocked || gameStore.mutating"
          :result="feedbackInfo?.evaluation ?? null"
          :explanation="feedbackInfo?.explanation"
        />

        <template v-if="feedbackInfo">
          <ScoreDeltaBanner
            :points-awarded="feedbackInfo.pointsAwarded"
            :breakdown="feedbackInfo.scoreBreakdown"
          />
          <AnswerRevealBox
            v-if="feedbackInfo.answerSchema"
            :type="currentQuestionProp.type"
            :content="currentQuestionProp.content"
            :answer-schema="feedbackInfo.answerSchema"
          />
        </template>

        <div v-if="isFreeSheet" class="flex flex-wrap items-center justify-between gap-3 border-t-2 border-[#E7DEC0] pt-4">
          <button
            type="button"
            data-test="sheet-prev-btn"
            :disabled="activeSheetIndex === 0"
            class="gba-btn gba-btn-secondary px-4 py-2.5"
            @click="selectSheetQuestion(activeSheetIndex - 1)"
          >
            <ChevronLeft class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('game.hud.prevQuestionBtn') }}</span>
          </button>

          <div class="flex flex-wrap gap-2">
            <button
              v-if="session.rules.immediateFeedback && !isCurrentSheetLocked"
              type="button"
              data-test="game-submit-btn"
              :disabled="!hasValidSubmission || gameStore.mutating"
              class="gba-btn gba-btn-primary px-5 py-2.5"
              @click="handleSubmit"
            >
              <Check class="h-4 w-4" :stroke-width="2.5" aria-hidden="true" />
              <span>{{ t('game.hud.checkQuestionBtn') }}</span>
            </button>

            <button
              v-if="activeSheetIndex + 1 < session.totalQuestions"
              type="button"
              data-test="sheet-next-btn"
              class="gba-btn gba-btn-gold px-5 py-2.5"
              @click="selectSheetQuestion(activeSheetIndex + 1)"
            >
              <span>{{ t('game.hud.nextBtn') }}</span>
              <ChevronRight class="h-4 w-4" :stroke-width="2.5" aria-hidden="true" />
            </button>
            <button
              v-else
              type="button"
              data-test="sheet-finish-btn"
              class="gba-btn gba-btn-gold px-5 py-2.5"
              @click="showFinishModal = true; playSelect()"
            >
              <Flag class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('game.hud.finishExamBtn') }}</span>
            </button>
          </div>
        </div>

        <div v-else class="flex flex-wrap items-center justify-between gap-3 border-t-2 border-[#E7DEC0] pt-4">
          <button
            v-if="!session.awaitingNext && session.rules.allowSkip"
            type="button"
            data-test="game-skip-btn"
            :disabled="gameStore.mutating"
            class="gba-btn gba-btn-secondary px-4 py-2.5"
            @click="handleNext(true)"
          >
            <SkipForward class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('game.hud.skipBtn') }}</span>
          </button>
          <span v-else />

          <button
            v-if="!session.awaitingNext"
            type="button"
            data-test="game-submit-btn"
            :disabled="!hasValidSubmission || gameStore.mutating"
            class="gba-btn gba-btn-primary px-6 py-2.5"
            @click="handleSubmit"
          >
            <Check class="h-4 w-4" :stroke-width="2.5" aria-hidden="true" />
            <span>{{ gameStore.mutating ? t('game.hud.submittingBtn') : t('game.hud.submitBtn') }}</span>
          </button>

          <button
            v-else
            type="button"
            data-test="game-next-btn"
            :disabled="gameStore.mutating"
            class="gba-btn gba-btn-gold px-6 py-2.5"
            @click="handleNext(false)"
          >
            <span>{{ session.hasMoreQuestions ? t('game.hud.nextBtn') : t('game.hud.viewResultBtn') }}</span>
            <ChevronRight class="h-4 w-4" :stroke-width="2.5" aria-hidden="true" />
          </button>
        </div>
      </section>

      <div v-else class="gba-panel p-8 text-center text-sm text-[#475569]">
        {{ t('game.hud.noActiveQuestion') }}
      </div>
    </template>

    <!-- Finish Early Confirmation Dialog -->
    <div
      v-if="showFinishModal"
      role="dialog"
      aria-modal="true"
      class="fixed inset-0 z-50 flex items-center justify-center bg-[#1E293B]/65 p-4"
    >
      <div class="gba-dialog w-full max-w-md space-y-4 p-6">
        <h2 class="font-pixel text-2xl font-extrabold text-[#1E293B]">{{ t('game.hud.confirmFinishTitle') }}</h2>
        <p class="text-sm text-[#475569]">
          {{
            isFreeSheet && session
              ? t('game.hud.confirmFinishFreeSheetDesc', {
                  answered: draftedQuestionCount,
                  total: session.totalQuestions,
                  unanswered: Math.max(0, session.totalQuestions - draftedQuestionCount),
                })
              : t('game.hud.confirmFinishDesc')
          }}
        </p>
        <div class="flex flex-wrap justify-end gap-2 pt-2">
          <button type="button" class="gba-btn gba-btn-secondary gba-btn-compact px-4 py-2" @click="showFinishModal = false">
            {{ t('game.hud.confirmFinishCancel') }}
          </button>
          <button type="button" class="gba-btn gba-btn-danger gba-btn-compact px-4 py-2" @click="handleConfirmFinish">
            {{ t('game.hud.confirmFinishYes') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

