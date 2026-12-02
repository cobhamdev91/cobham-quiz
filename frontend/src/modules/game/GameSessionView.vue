<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Bookmark, Check, ChevronLeft, ChevronRight, Flag, Play, SkipForward } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import CyberConfirmModal from '@/shared/components/CyberConfirmModal.vue'
import CyberSkeleton from '@/shared/components/CyberSkeleton.vue'
import AnswerRevealBox from '@/shared/components/game/AnswerRevealBox.vue'
import ScoreDeltaBanner from '@/shared/components/game/ScoreDeltaBanner.vue'
import QuestionRenderer from '@/shared/components/question/QuestionRenderer.vue'
import SessionHudBar, { type ActiveTimerConfig } from './components/SessionHudBar.vue'
import SessionFreeSheetNav from './components/SessionFreeSheetNav.vue'
import { useFreeSheetDrafts } from './composables/useFreeSheetDrafts'
import { useGameTimers } from './composables/useGameTimers'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { ApiError } from '@/shared/api/client'
import { useAuthStore } from '@/shared/stores/authStore'
import { useGameStore } from '@/shared/stores/gameStore'
import { isSubmissionComplete } from '@/shared/utils/questionSubmission'
import { t } from '@/shared/i18n/vi'
import type { PublicQuestionItem, QuestionSubmission } from '@/shared/types/index'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const gameStore = useGameStore()
const { playSelect, playSuccess, playError, playNav } = useRetroSfx()
const { clearExpiredRetryTimer, scheduleExpiredSync } = useGameTimers()

const sessionId = computed(() => String(route.params.id ?? ''))
const isRegisteredUser = computed(() => authStore.isAuthenticated && !authStore.isGuest)

const submission = ref<QuestionSubmission | undefined>(undefined)
const showFinishModal = ref(false)
const expiredNotice = ref<string | null>(null)

const session = computed(() => gameStore.activeSession)
const isFreeSheet = computed(
  () => session.value?.rules.navigationMode === 'free_sheet' && (session.value?.questions?.length ?? 0) > 0,
)
const isPaused = computed(() => session.value?.status === 'paused')

const settledAnswerIds = computed(() => {
  const set = new Set<string>()
  for (const item of session.value?.answeredHistory ?? []) {
    set.add(item.sessionQuestionId)
  }
  return set
})

// Declared before useFreeSheetDrafts so activeQuestionDTO can index cleanly
const activeQuestionDTO = computed(() => {
  const s = session.value
  if (!s) {
    return null
  }
  if (isFreeSheet.value && s.questions && s.questions.length > 0) {
    const idx = Math.max(0, Math.min(freeSheet.activeSheetIndex.value, s.questions.length - 1))
    return s.questions[idx] ?? null
  }
  return s.currentQuestion ?? null
})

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

const hasValidSubmission = computed(() =>
  isSubmissionComplete(currentQuestionProp.value?.type, submission.value),
)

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

const freeSheet = useFreeSheetDrafts({
  session,
  isFreeSheet,
  activeQuestionDTO,
  isCurrentSheetLocked,
  isPaused,
  settledAnswerIds,
  submission,
  onQuestionSwitch: playSelect,
})

const draftedQuestionCount = computed(() => {
  const qs = session.value?.questions ?? []
  let count = 0
  for (const q of qs) {
    if (
      settledAnswerIds.value.has(q.id) ||
      freeSheet.localDrafts[q.id] ||
      session.value?.drafts?.[q.id]
    ) {
      count++
    }
  }
  return count
})

const currentDisplayIndex = computed(() =>
  isFreeSheet.value ? freeSheet.activeSheetIndex.value : (session.value?.currentQuestionIndex ?? 0),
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

const currentSourceQuestionId = computed(() => activeQuestionDTO.value?.sourceQuestionId ?? '')

const isFlagged = computed(() =>
  Boolean(currentSourceQuestionId.value && gameStore.flaggedQuestions[currentSourceQuestionId.value]),
)

const activeTimerConfig = computed<ActiveTimerConfig | null>(() => {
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

async function syncAndRouteIfCompleted(): Promise<void> {
  clearExpiredRetryTimer()
  try {
    const snap = await gameStore.fetchSession(sessionId.value)
    freeSheet.mergeServerDrafts(snap.drafts)
    if (snap.rules.navigationMode === 'free_sheet') {
      freeSheet.hydrateCurrentSheetQuestion()
    }
    if (snap.status === 'completed') {
      await router.replace(`/sessions/${sessionId.value}/result`)
      return
    }
    if (snap.status === 'in_progress') {
      scheduleExpiredSync(snap.questionDeadlineAt ?? snap.sessionDeadlineAt, snap.serverNow, () => {
        void syncAndRouteIfCompleted()
      })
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
  freeSheet.clearDraftSaveTimer()
  expiredNotice.value = null
  try {
    const outcome = await gameStore.submitAnswer(s.id, q.id, submission.value)
    delete freeSheet.localDrafts[q.id]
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
      await freeSheet.flushDraftSave()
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
    await freeSheet.flushDraftSave()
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

const finishConfirmMessage = computed(() =>
  isFreeSheet.value && session.value
    ? t('game.hud.confirmFinishFreeSheetDesc', {
        answered: draftedQuestionCount.value,
        total: session.value.totalQuestions,
        unanswered: Math.max(0, session.value.totalQuestions - draftedQuestionCount.value),
      })
    : t('game.hud.confirmFinishDesc'),
)

watch(
  () => sessionId.value,
  (newId) => {
    clearExpiredRetryTimer()
    freeSheet.resetDraftState()
    submission.value = undefined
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

onMounted(async () => {
  gameStore.clearError()
  if (gameStore.activeSession && gameStore.activeSession.id !== sessionId.value) {
    gameStore.clearActiveSession()
  }
  await syncAndRouteIfCompleted()
})
</script>

<template>
  <div class="mx-auto max-w-4xl space-y-4">
    <div v-if="gameStore.errorMessage" role="alert" class="cb-alert-error px-4 py-3 text-sm font-medium">
      {{ gameStore.errorMessage }}
    </div>

    <div v-if="expiredNotice" role="status" class="cb-alert-warn px-4 py-3 text-sm font-semibold">
      {{ expiredNotice }}
    </div>

    <CyberSkeleton v-if="gameStore.loading && !session" :rows="4" />

    <template v-else-if="session">
      <SessionHudBar
        :session="session"
        :current-display-index="currentDisplayIndex"
        :progress-percent="progressPercent"
        :is-free-sheet="isFreeSheet"
        :is-paused="isPaused"
        :mutating="gameStore.mutating"
        :active-timer-config="activeTimerConfig"
        @toggle-pause="handlePauseToggle"
        @request-finish="showFinishModal = true; playSelect()"
        @timer-expired="syncAndRouteIfCompleted"
      />

      <SessionFreeSheetNav
        v-if="isFreeSheet && !isPaused"
        :session="session"
        :active-sheet-index="freeSheet.activeSheetIndex.value"
        :drafted-question-count="draftedQuestionCount"
        :draft-status-label="freeSheet.draftStatusLabel.value"
        :local-drafts="freeSheet.localDrafts"
        :flagged-questions="gameStore.flaggedQuestions"
        @select-question="freeSheet.selectSheetQuestion"
      />

      <section v-if="isPaused" class="cb-dialog space-y-4 p-7 text-center">
        <PixelIcon name="controller" size="lg" class="mx-auto" />
        <h2 class="text-xl font-extrabold text-[var(--cb-px-text)]">{{ t('game.hud.pausedOverlayTitle') }}</h2>
        <p class="mx-auto max-w-md text-sm text-[var(--cb-px-muted)]">{{ t('game.hud.pausedOverlayDesc') }}</p>
        <button type="button" class="cb-btn cb-btn-amber min-h-11 px-6" @click="handlePauseToggle">
          <Play class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('game.hud.resumeBtn') }}</span>
        </button>
      </section>

      <section v-else-if="currentQuestionProp" class="cb-panel space-y-4 p-4 sm:p-5">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b-2 border-[var(--cb-px-border-steel)] pb-2.5">
          <div class="flex flex-wrap items-center gap-2">
            <span v-if="activeQuestionDTO?.topicTitle" class="cb-badge cb-badge-cyan">
              {{ activeQuestionDTO.topicTitle }}
            </span>
            <span class="cb-badge cb-badge-neutral">
              {{ t(`question.type.${currentQuestionProp.type}`) }}
            </span>
          </div>

          <button
            v-if="isRegisteredUser && currentSourceQuestionId"
            type="button"
            data-test="game-flag-btn"
            class="cb-btn min-h-9 px-3 text-xs"
            :class="isFlagged ? 'cb-btn-amber' : 'cb-btn-ghost'"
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

        <div
          v-if="isFreeSheet"
          class="flex flex-wrap items-center justify-between gap-3 border-t-2 border-[var(--cb-px-border-steel)] pt-3.5"
        >
          <button
            type="button"
            data-test="sheet-prev-btn"
            :disabled="freeSheet.activeSheetIndex.value === 0"
            class="cb-btn cb-btn-secondary min-h-11 px-4"
            @click="freeSheet.selectSheetQuestion(freeSheet.activeSheetIndex.value - 1)"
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
              class="cb-btn cb-btn-primary min-h-11 px-5"
              @click="handleSubmit"
            >
              <Check class="h-4 w-4" :stroke-width="2.5" aria-hidden="true" />
              <span>{{ t('game.hud.checkQuestionBtn') }}</span>
            </button>

            <button
              v-if="freeSheet.activeSheetIndex.value + 1 < session.totalQuestions"
              type="button"
              data-test="sheet-next-btn"
              class="cb-btn cb-btn-cyan min-h-11 px-5"
              @click="freeSheet.selectSheetQuestion(freeSheet.activeSheetIndex.value + 1)"
            >
              <span>{{ t('game.hud.nextBtn') }}</span>
              <ChevronRight class="h-4 w-4" :stroke-width="2.5" aria-hidden="true" />
            </button>
            <button
              v-else
              type="button"
              data-test="sheet-finish-btn"
              class="cb-btn cb-btn-amber min-h-11 px-5"
              @click="showFinishModal = true; playSelect()"
            >
              <Flag class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('game.hud.finishExamBtn') }}</span>
            </button>
          </div>
        </div>

        <div
          v-else
          class="flex flex-wrap items-center justify-between gap-3 border-t-2 border-[var(--cb-px-border-steel)] pt-3.5"
        >
          <button
            v-if="!session.awaitingNext && session.rules.allowSkip"
            type="button"
            data-test="game-skip-btn"
            :disabled="gameStore.mutating"
            class="cb-btn cb-btn-secondary min-h-11 px-4"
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
            class="cb-btn cb-btn-primary min-h-11 px-6"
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
            class="cb-btn cb-btn-amber min-h-11 px-6"
            @click="handleNext(false)"
          >
            <span>{{ session.hasMoreQuestions ? t('game.hud.nextBtn') : t('game.hud.viewResultBtn') }}</span>
            <ChevronRight class="h-4 w-4" :stroke-width="2.5" aria-hidden="true" />
          </button>
        </div>
      </section>

      <div v-else class="cb-panel p-8 text-center text-sm text-[var(--cb-px-muted)]">
        {{ t('game.hud.noActiveQuestion') }}
      </div>
    </template>

    <CyberConfirmModal
      :open="showFinishModal"
      :title="t('game.hud.confirmFinishTitle')"
      :message="finishConfirmMessage"
      :confirm-label="t('game.hud.confirmFinishYes')"
      :cancel-label="t('game.hud.confirmFinishCancel')"
      :busy="gameStore.mutating"
      danger
      @update:open="showFinishModal = $event"
      @confirm="handleConfirmFinish"
    />
  </div>
</template>
