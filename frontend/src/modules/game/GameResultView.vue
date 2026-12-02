<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { Bookmark, History, Home, RotateCcw, Sparkles } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import CyberSkeleton from '@/shared/components/CyberSkeleton.vue'
import AnswerRevealBox from '@/shared/components/game/AnswerRevealBox.vue'
import ScoreDeltaBanner from '@/shared/components/game/ScoreDeltaBanner.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { ROUTE_PATHS } from '@/shared/constants/routes'
import { useAuthStore } from '@/shared/stores/authStore'
import { useGameStore } from '@/shared/stores/gameStore'
import { extractQuestionPrompt } from '@/shared/utils/questionSubmission'
import { t } from '@/shared/i18n/vi'
import type { QuestionReviewItem } from '@/shared/types/index'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const gameStore = useGameStore()
const { playSelect, playSuccess, playError, playNav } = useRetroSfx()

const sessionId = computed(() => String(route.params.id ?? ''))
const isRegisteredUser = computed(() => authStore.isAuthenticated && !authStore.isGuest)
const detail = computed(() => gameStore.result)

const canPracticeWrong = computed(() => {
  if (!detail.value?.quizId || !isRegisteredUser.value) {
    return false
  }
  const s = detail.value.summary
  return s.incorrectCount + s.partialCount > 0
})

const rankBadgeClass = computed(() => {
  switch (detail.value?.summary.rank) {
    case 'S':
      return 'border-[var(--cb-px-amber)] bg-[var(--cb-px-amber)] text-[var(--cb-px-bg-deep)]'
    case 'A':
      return 'border-[var(--cb-px-emerald)] bg-[var(--cb-px-emerald)] text-[var(--cb-px-bg-deep)]'
    case 'B':
      return 'border-[var(--cb-px-cyan)] bg-[var(--cb-px-cyan)] text-[var(--cb-px-bg-deep)]'
    case 'C':
      return 'border-[var(--cb-px-steel-hi)] bg-[var(--cb-px-bg-header)] text-[var(--cb-px-text)]'
    default:
      return 'border-[var(--cb-px-crimson-border)] bg-[var(--cb-px-crimson-bg)] text-[var(--cb-px-crimson)]'
  }
})

function reviewStatusLabel(item: QuestionReviewItem): string {
  if (item.skipped) return t('game.result.status.skipped')
  if (item.timedOut) return t('game.result.status.timed_out')
  if (!item.answered) return t('game.result.status.unanswered')
  if (item.isCorrect) return t('game.result.status.correct')
  if (item.correctnessRatio > 0) {
    return t('game.result.status.partial', { percent: Math.round(item.correctnessRatio * 100) })
  }
  return t('game.result.status.incorrect')
}

function reviewStatusClass(item: QuestionReviewItem): string {
  if (item.isCorrect) return 'cb-badge-emerald'
  if (item.correctnessRatio > 0) return 'cb-badge-amber'
  if (item.skipped || !item.answered) return 'cb-badge-neutral'
  return 'cb-badge-crimson'
}

async function handlePracticeWrong(): Promise<void> {
  if (!detail.value?.quizId) {
    return
  }
  playSelect()
  try {
    const res = await gameStore.startSession({
      quizId: detail.value.quizId,
      mode: 'practice',
      rules: {
        reviewFilter: 'wrong',
      },
    })
    playSuccess()
    await router.push(`/sessions/${res.session.id}`)
  } catch {
    playError()
  }
}

async function handleToggleFlag(sourceQuestionId?: string): Promise<void> {
  if (!sourceQuestionId || !isRegisteredUser.value) {
    return
  }
  playSelect()
  try {
    const next = !gameStore.flaggedQuestions[sourceQuestionId]
    await gameStore.setQuestionFlag(sourceQuestionId, next)
  } catch {
    playError()
  }
}

onMounted(async () => {
  gameStore.clearError()
  try {
    await gameStore.fetchResult(sessionId.value)
  } catch {
    playError()
  }
})
</script>

<template>
  <div class="mx-auto max-w-5xl space-y-6">
    <div v-if="gameStore.errorMessage" role="alert" class="cb-alert-error px-4 py-3 text-sm font-medium">
      {{ gameStore.errorMessage }}
    </div>

    <CyberSkeleton v-if="gameStore.loading && !detail" :rows="5" />

    <template v-else-if="detail">
      <section class="cb-dialog p-5 sm:p-7">
        <div class="flex flex-wrap items-center justify-between gap-5">
          <div class="space-y-2">
            <div class="flex flex-wrap items-center gap-2">
              <span class="cb-badge cb-badge-cyan">{{ t(`game.mode.${detail.mode}.name`) }}</span>
              <span class="cb-badge cb-badge-neutral">{{ t('game.result.badge') }}</span>
              <span v-if="detail.summary.eliminated" data-test="eliminated-badge" class="cb-badge cb-badge-crimson">
                {{ t('game.result.eliminatedBadge') }}
              </span>
            </div>
            <h1 class="text-2xl font-extrabold tracking-tight text-[var(--cb-px-text)] sm:text-3xl">
              {{ detail.quizTitle }}
            </h1>
            <p class="text-base font-bold text-[var(--cb-px-emerald)]">
              {{ t(`game.result.rankTitle.${detail.summary.rank}`) }}
            </p>
          </div>

          <div
            class="flex h-24 w-24 shrink-0 flex-col items-center justify-center gap-1 border-2 shadow-[3px_3px_0_var(--cb-px-border-lo)]"
            :class="rankBadgeClass"
          >
            <PixelIcon name="trophy" size="md" />
            <span class="cb-hud text-xl font-extrabold leading-none">
              {{ t('game.result.rankLabel', { rank: detail.summary.rank }) }}
            </span>
          </div>
        </div>

        <div class="mt-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div class="cb-panel-muted p-4">
            <span class="cb-hud text-[11px] font-bold uppercase text-[var(--cb-px-dim)]">{{ t('game.result.statScore') }}</span>
            <p class="cb-hud mt-1 text-3xl font-extrabold text-[var(--cb-px-amber)]">{{ detail.summary.score }}</p>
            <p class="text-xs text-[var(--cb-px-muted)]">{{ t('game.result.statMaxScore', { max: detail.summary.maxPossibleScore }) }}</p>
          </div>
          <div class="cb-panel-muted p-4">
            <span class="cb-hud text-[11px] font-bold uppercase text-[var(--cb-px-dim)]">{{ t('game.result.statAccuracy') }}</span>
            <p class="cb-hud mt-1 text-3xl font-extrabold text-[var(--cb-px-emerald)]">{{ detail.summary.accuracyPercent }}%</p>
            <p class="text-xs text-[var(--cb-px-muted)]">
              {{ t('game.result.statCorrectDetail', { correct: detail.summary.correctCount, partial: detail.summary.partialCount, wrong: detail.summary.incorrectCount }) }}
            </p>
          </div>
          <div class="cb-panel-muted p-4">
            <span class="cb-hud text-[11px] font-bold uppercase text-[var(--cb-px-dim)]">{{ t('game.result.statBestStreak') }}</span>
            <p class="cb-hud mt-1 text-3xl font-extrabold text-[var(--cb-px-cyan)]">x{{ detail.summary.bestStreak }}</p>
            <p class="text-xs text-[var(--cb-px-muted)]">
              {{ t('game.result.statSkipped', { skipped: detail.summary.skippedCount, timedOut: detail.summary.timedOutCount, unanswered: detail.summary.unansweredCount }) }}
            </p>
          </div>
          <div class="cb-panel-muted p-4">
            <span class="cb-hud text-[11px] font-bold uppercase text-[var(--cb-px-dim)]">{{ t('game.result.statAvgLatency') }}</span>
            <p class="cb-hud mt-1 text-3xl font-extrabold text-[var(--cb-px-text)]">{{ detail.summary.avgLatencyMs }} ms</p>
            <p class="text-xs text-[var(--cb-px-muted)]">{{ t('game.result.statDuration', { sec: detail.summary.durationSec }) }}</p>
          </div>
        </div>

        <div class="mt-6 flex flex-wrap gap-2.5 border-t-2 border-[var(--cb-px-border-steel)] pt-4">
          <RouterLink
            v-if="detail.quizId"
            :to="{ path: `/play/${detail.quizId}`, query: { mode: detail.mode } }"
            class="cb-btn cb-btn-primary min-h-11 px-5"
            @click="playNav"
          >
            <RotateCcw class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('game.result.playAgainBtn') }}</span>
          </RouterLink>

          <button
            v-if="canPracticeWrong"
            type="button"
            data-test="practice-wrong-btn"
            :disabled="gameStore.mutating"
            class="cb-btn cb-btn-amber min-h-11 px-5"
            @click="handlePracticeWrong"
          >
            <Sparkles class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('game.result.practiceWrongBtn') }}</span>
          </button>

          <RouterLink
            v-if="isRegisteredUser"
            :to="ROUTE_PATHS.GAME_HISTORY"
            class="cb-btn cb-btn-secondary min-h-11 px-4"
            @click="playNav"
          >
            <History class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('game.result.historyBtn') }}</span>
          </RouterLink>

          <RouterLink :to="ROUTE_PATHS.HOME" class="cb-btn cb-btn-ghost min-h-11 px-4" @click="playNav">
            <Home class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('game.result.homeBtn') }}</span>
          </RouterLink>
        </div>
      </section>

      <section v-if="detail.topicBreakdown.length > 0" class="cb-panel space-y-4 p-5 sm:p-6">
        <h2 class="cb-hud text-sm font-extrabold uppercase tracking-wider text-[var(--cb-px-cyan)]">
          {{ t('game.result.topicBreakdownTitle') }}
        </h2>
        <div class="space-y-3">
          <div
            v-for="(tb, idx) in detail.topicBreakdown"
            :key="tb.topicId || idx"
            class="cb-panel-muted p-3.5"
          >
            <div class="flex flex-wrap items-center justify-between gap-2 text-sm font-bold text-[var(--cb-px-text)]">
              <span>{{ tb.topicTitle || t('game.result.topicGeneral') }}</span>
              <span class="cb-hud text-xs text-[var(--cb-px-muted)]">
                {{ t('game.result.topicStats', { correct: tb.correctCount, answered: tb.answeredCount, total: tb.totalQuestions, points: tb.pointsEarned, latency: tb.avgLatencyMs }) }}
              </span>
            </div>
            <div class="mt-2.5 flex items-center gap-3">
              <div
                role="progressbar"
                aria-valuemin="0"
                aria-valuemax="100"
                :aria-valuenow="Math.round(tb.accuracyPercent)"
                :aria-label="tb.topicTitle || t('game.result.topicGeneral')"
                class="cb-progress-track flex-1"
              >
                <div class="cb-progress-fill" :style="{ width: `${tb.accuracyPercent}%` }" />
              </div>
              <span class="cb-hud w-14 text-right text-xs font-extrabold text-[var(--cb-px-text)]">{{ tb.accuracyPercent }}%</span>
            </div>
          </div>
        </div>
      </section>

      <section class="space-y-3">
        <h2 class="cb-hud text-sm font-extrabold uppercase tracking-wider text-[var(--cb-px-text)]">
          {{ t('game.result.reviewsTitle', { count: detail.questionReviews.length }) }}
        </h2>

        <div class="max-h-[640px] space-y-3 overflow-y-auto pr-1">
          <article
            v-for="item in detail.questionReviews"
            :key="item.sessionQuestionId"
            class="cb-panel space-y-3 p-4 sm:p-5"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex flex-wrap items-center gap-2">
                <span class="cb-badge cb-badge-neutral cb-hud">#{{ item.orderIndex + 1 }}</span>
                <span class="cb-badge" :class="reviewStatusClass(item)">{{ reviewStatusLabel(item) }}</span>
                <span v-if="item.topicTitle" class="cb-badge cb-badge-cyan">{{ item.topicTitle }}</span>
              </div>

              <button
                v-if="isRegisteredUser && item.sourceQuestionId"
                type="button"
                class="cb-btn min-h-9 px-3 text-xs"
                :class="gameStore.flaggedQuestions[item.sourceQuestionId] ? 'cb-btn-amber' : 'cb-btn-ghost'"
                @click="handleToggleFlag(item.sourceQuestionId)"
              >
                <Bookmark class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
                <span>{{ gameStore.flaggedQuestions[item.sourceQuestionId] ? t('game.hud.flaggedQuestion') : t('game.hud.flagQuestion') }}</span>
              </button>
            </div>

            <p class="text-sm font-bold text-[var(--cb-px-text)]">{{ extractQuestionPrompt(item.content) }}</p>

            <ScoreDeltaBanner
              v-if="item.answered"
              :points-awarded="item.pointsAwarded"
              :breakdown="item.scoreBreakdown"
            />

            <AnswerRevealBox
              :type="item.type"
              :content="item.content"
              :answer-schema="item.answerSchema"
              :submission="item.submission"
              :show-user-answer="item.answered"
            />

            <p
              v-if="item.explanation"
              class="border-l-2 border-[var(--cb-px-cyan)] bg-[var(--cb-px-bg-muted)] px-3 py-2 text-xs leading-relaxed text-[var(--cb-px-text)]"
            >
              {{ item.explanation }}
            </p>
          </article>
        </div>
      </section>
    </template>
  </div>
</template>
