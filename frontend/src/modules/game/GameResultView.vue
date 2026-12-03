<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { Alert, Badge, Button, PixelIcon, ProgressBar, Skeleton } from '@cobham/ui-vue'
import { Bookmark, History, Home, RotateCcw, Sparkles } from 'lucide-vue-next'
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
      return 'border-[var(--cb-warn-border)] bg-[var(--cb-warn-solid)] text-[var(--cb-warn-solid-fg)]'
    case 'A':
      return 'border-[var(--cb-primary-border)] bg-[var(--cb-primary-solid)] text-[var(--cb-primary-solid-fg)]'
    case 'B':
      return 'border-[var(--cb-info-border)] bg-[var(--cb-info-solid)] text-[var(--cb-info-solid-fg)]'
    case 'C':
      return 'border-[var(--cb-border-hi)] bg-[var(--cb-bg-header)] text-[var(--cb-text)]'
    default:
      return 'border-[var(--cb-danger-border)] bg-[var(--cb-danger-bg)] text-[var(--cb-danger-fg)]'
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

function reviewStatusVariant(item: QuestionReviewItem): 'primary' | 'warn' | 'neutral' | 'danger' {
  if (item.isCorrect) return 'primary'
  if (item.correctnessRatio > 0) return 'warn'
  if (item.skipped || !item.answered) return 'neutral'
  return 'danger'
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
    <Alert v-if="gameStore.errorMessage" tone="danger" class="text-sm font-medium">
      {{ gameStore.errorMessage }}
    </Alert>

    <div v-if="gameStore.loading && !detail" class="cb-panel space-y-3 p-4" aria-hidden="true">
      <Skeleton width="35%" height="1rem" />
      <Skeleton width="90%" height="0.75rem" />
      <Skeleton width="82%" height="0.75rem" />
      <Skeleton width="74%" height="0.75rem" />
      <Skeleton width="60%" height="0.75rem" />
    </div>

    <template v-else-if="detail">
      <section class="cb-dialog p-5 sm:p-7">
        <div class="flex flex-wrap items-center justify-between gap-5">
          <div class="space-y-2">
            <div class="flex flex-wrap items-center gap-2">
              <Badge variant="info">{{ t(`game.mode.${detail.mode}.name`) }}</Badge>
              <Badge variant="neutral">{{ t('game.result.badge') }}</Badge>
              <Badge v-if="detail.summary.eliminated" data-test="eliminated-badge" variant="danger">
                {{ t('game.result.eliminatedBadge') }}
              </Badge>
            </div>
            <h1 class="text-2xl font-extrabold tracking-tight text-[var(--cb-text)] sm:text-3xl">
              {{ detail.quizTitle }}
            </h1>
            <p class="text-base font-bold text-[var(--cb-primary-fg)]">
              {{ t(`game.result.rankTitle.${detail.summary.rank}`) }}
            </p>
          </div>

          <div
            class="flex h-24 w-24 shrink-0 flex-col items-center justify-center gap-1 border-2 shadow-[3px_3px_0_var(--cb-border-lo)]"
            :class="rankBadgeClass"
          >
            <PixelIcon name="trophy" :size="24" />
            <span class="cb-mono text-xl font-extrabold leading-none">
              {{ t('game.result.rankLabel', { rank: detail.summary.rank }) }}
            </span>
          </div>
        </div>

        <div class="mt-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div class="cb-panel-recessed p-4">
            <span class="cb-mono text-[11px] font-bold uppercase text-[var(--cb-dim)]">{{ t('game.result.statScore') }}</span>
            <p class="cb-mono mt-1 text-3xl font-extrabold text-[var(--cb-warn-fg)]">{{ detail.summary.score }}</p>
            <p class="text-xs text-[var(--cb-muted)]">{{ t('game.result.statMaxScore', { max: detail.summary.maxPossibleScore }) }}</p>
          </div>
          <div class="cb-panel-recessed p-4">
            <span class="cb-mono text-[11px] font-bold uppercase text-[var(--cb-dim)]">{{ t('game.result.statAccuracy') }}</span>
            <p class="cb-mono mt-1 text-3xl font-extrabold text-[var(--cb-primary-fg)]">{{ detail.summary.accuracyPercent }}%</p>
            <p class="text-xs text-[var(--cb-muted)]">
              {{ t('game.result.statCorrectDetail', { correct: detail.summary.correctCount, partial: detail.summary.partialCount, wrong: detail.summary.incorrectCount }) }}
            </p>
          </div>
          <div class="cb-panel-recessed p-4">
            <span class="cb-mono text-[11px] font-bold uppercase text-[var(--cb-dim)]">{{ t('game.result.statBestStreak') }}</span>
            <p class="cb-mono mt-1 text-3xl font-extrabold text-[var(--cb-info-fg)]">x{{ detail.summary.bestStreak }}</p>
            <p class="text-xs text-[var(--cb-muted)]">
              {{ t('game.result.statSkipped', { skipped: detail.summary.skippedCount, timedOut: detail.summary.timedOutCount, unanswered: detail.summary.unansweredCount }) }}
            </p>
          </div>
          <div class="cb-panel-recessed p-4">
            <span class="cb-mono text-[11px] font-bold uppercase text-[var(--cb-dim)]">{{ t('game.result.statAvgLatency') }}</span>
            <p class="cb-mono mt-1 text-3xl font-extrabold text-[var(--cb-text)]">{{ detail.summary.avgLatencyMs }} ms</p>
            <p class="text-xs text-[var(--cb-muted)]">{{ t('game.result.statDuration', { sec: detail.summary.durationSec }) }}</p>
          </div>
        </div>

        <div class="mt-6 flex flex-wrap gap-2.5 border-t-2 border-[var(--cb-border-steel)] pt-4">
          <RouterLink
            v-if="detail.quizId"
            :to="{ path: `/play/${detail.quizId}`, query: { mode: detail.mode } }"
            class="cb-btn cb-btn-primary min-h-11 px-5"
            @click="playNav"
          >
            <RotateCcw class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('game.result.playAgainBtn') }}</span>
          </RouterLink>

          <Button
            v-if="canPracticeWrong"
            data-test="practice-wrong-btn"
            variant="warn"
            :disabled="gameStore.mutating"
            class="min-h-11 px-5"
            @click="handlePracticeWrong"
          >
            <Sparkles class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('game.result.practiceWrongBtn') }}</span>
          </Button>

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
        <h2 class="cb-mono text-sm font-extrabold uppercase tracking-wider text-[var(--cb-info-fg)]">
          {{ t('game.result.topicBreakdownTitle') }}
        </h2>
        <div class="space-y-3">
          <div
            v-for="(tb, idx) in detail.topicBreakdown"
            :key="tb.topicId || idx"
            class="cb-panel-recessed p-3.5"
          >
            <div class="flex flex-wrap items-center justify-between gap-2 text-sm font-bold text-[var(--cb-text)]">
              <span>{{ tb.topicTitle || t('game.result.topicGeneral') }}</span>
              <span class="cb-mono text-xs text-[var(--cb-muted)]">
                {{ t('game.result.topicStats', { correct: tb.correctCount, answered: tb.answeredCount, total: tb.totalQuestions, points: tb.pointsEarned, latency: tb.avgLatencyMs }) }}
              </span>
            </div>
            <div class="mt-2.5 flex items-center gap-3">
              <ProgressBar
                :value="Math.round(tb.accuracyPercent)"
                tone="primary"
                :label="tb.topicTitle || t('game.result.topicGeneral')"
                class="flex-1"
              />
              <span class="cb-mono w-14 text-right text-xs font-extrabold text-[var(--cb-text)]">{{ tb.accuracyPercent }}%</span>
            </div>
          </div>
        </div>
      </section>

      <section class="space-y-3">
        <h2 class="cb-mono text-sm font-extrabold uppercase tracking-wider text-[var(--cb-text)]">
          {{ t('game.result.reviewsTitle', { count: detail.questionReviews.length }) }}
        </h2>

        <div class="cb-scroll max-h-[640px] space-y-3 overflow-y-auto pr-1">
          <article
            v-for="item in detail.questionReviews"
            :key="item.sessionQuestionId"
            class="cb-panel space-y-3 p-4 sm:p-5"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex flex-wrap items-center gap-2">
                <Badge variant="neutral" class="cb-mono">#{{ item.orderIndex + 1 }}</Badge>
                <Badge :variant="reviewStatusVariant(item)">{{ reviewStatusLabel(item) }}</Badge>
                <Badge v-if="item.topicTitle" variant="info">{{ item.topicTitle }}</Badge>
              </div>

              <Button
                v-if="isRegisteredUser && item.sourceQuestionId"
                :variant="gameStore.flaggedQuestions[item.sourceQuestionId] ? 'warn' : 'ghost'"
                size="xs"
                class="min-h-9 px-3 text-xs"
                @click="handleToggleFlag(item.sourceQuestionId)"
              >
                <Bookmark class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
                <span>{{ gameStore.flaggedQuestions[item.sourceQuestionId] ? t('game.hud.flaggedQuestion') : t('game.hud.flagQuestion') }}</span>
              </Button>
            </div>

            <p class="text-sm font-bold text-[var(--cb-text)]">{{ extractQuestionPrompt(item.content) }}</p>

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
              class="border-l-2 border-[var(--cb-info-border)] bg-[var(--cb-bg-deep)] px-3 py-2 text-xs leading-relaxed text-[var(--cb-text)]"
            >
              {{ item.explanation }}
            </p>
          </article>
        </div>
      </section>
    </template>
  </div>
</template>
