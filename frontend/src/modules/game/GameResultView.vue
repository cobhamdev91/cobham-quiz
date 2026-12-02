<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { Bookmark, History, Home, RotateCcw, Sparkles } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import AnswerRevealBox from '@/shared/components/game/AnswerRevealBox.vue'
import ScoreDeltaBanner from '@/shared/components/game/ScoreDeltaBanner.vue'
import { useAuthStore } from '@/shared/stores/authStore'
import { useGameStore } from '@/shared/stores/gameStore'
import { t } from '@/shared/i18n/vi'
import type { FillBlankContent, QuestionContent, QuestionReviewItem } from '@/shared/types/api'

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
      return 'bg-[#F59E0B] text-[#1E293B]'
    case 'A':
      return 'bg-[#15803D] text-white'
    case 'B':
      return 'bg-[#2563EB] text-white'
    case 'C':
      return 'bg-[#E7DEC0] text-[#1E293B]'
    default:
      return 'bg-[#FEE2E2] text-[#991B1B]'
  }
})

function promptText(content: QuestionContent): string {
  const c = content as { text?: string; template?: string }
  if (c.text) return c.text
  return (content as FillBlankContent).template ?? ''
}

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
  if (item.isCorrect) return 'gba-badge-emerald'
  if (item.correctnessRatio > 0) return 'gba-badge-gold'
  if (item.skipped || !item.answered) return 'gba-badge-neutral'
  return 'gba-badge-crimson'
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
  <div class="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-6">
    <div v-if="gameStore.errorMessage" role="alert" class="gba-alert-error px-4 py-3 text-sm font-medium">
      {{ gameStore.errorMessage }}
    </div>

    <div v-if="gameStore.loading && !detail" class="gba-panel p-8 text-center text-sm text-[#475569]">
      {{ t('game.hud.loadingSession') }}
    </div>

    <template v-else-if="detail">
      <!-- Rank Crest Hero Dialog -->
      <section class="gba-dialog p-6 sm:p-8">
        <div class="flex flex-wrap items-center justify-between gap-6">
          <div class="space-y-2">
            <div class="flex flex-wrap items-center gap-2">
              <span class="gba-badge gba-badge-cobalt">{{ t(`game.mode.${detail.mode}.name`) }}</span>
              <span class="gba-badge gba-badge-neutral">{{ t('game.result.badge') }}</span>
              <span v-if="detail.summary.eliminated" data-test="eliminated-badge" class="gba-badge gba-badge-danger">
                {{ t('game.result.eliminatedBadge') }}
              </span>
            </div>
            <h1 class="font-pixel text-3xl font-extrabold tracking-[0.02em] text-[#1E293B]">
              {{ detail.quizTitle }}
            </h1>
            <p class="font-pixel text-xl font-bold text-[#14532D]">
              {{ t(`game.result.rankTitle.${detail.summary.rank}`) }}
            </p>
          </div>

          <div
            class="flex h-24 w-24 shrink-0 flex-col items-center justify-center border-[4px] border-[#1E293B] shadow-[4px_4px_0_#1E293B]"
            :class="rankBadgeClass"
          >
            <PixelIcon name="trophy" size="md" />
            <span class="font-pixel text-2xl font-extrabold leading-none">
              {{ t('game.result.rankLabel', { rank: detail.summary.rank }) }}
            </span>
          </div>
        </div>

        <!-- KPI Stats Grid -->
        <div class="mt-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div class="gba-panel-muted p-4">
            <span class="text-xs font-bold uppercase text-[#475569]">{{ t('game.result.statScore') }}</span>
            <p class="mt-1 font-pixel text-3xl font-extrabold text-[#1E293B]">{{ detail.summary.score }}</p>
            <p class="text-xs text-[#475569]">{{ t('game.result.statMaxScore', { max: detail.summary.maxPossibleScore }) }}</p>
          </div>
          <div class="gba-panel-muted p-4">
            <span class="text-xs font-bold uppercase text-[#475569]">{{ t('game.result.statAccuracy') }}</span>
            <p class="mt-1 font-pixel text-3xl font-extrabold text-[#1E293B]">{{ detail.summary.accuracyPercent }}%</p>
            <p class="text-xs text-[#475569]">
              {{ t('game.result.statCorrectDetail', { correct: detail.summary.correctCount, partial: detail.summary.partialCount, wrong: detail.summary.incorrectCount }) }}
            </p>
          </div>
          <div class="gba-panel-muted p-4">
            <span class="text-xs font-bold uppercase text-[#475569]">{{ t('game.result.statBestStreak') }}</span>
            <p class="mt-1 font-pixel text-3xl font-extrabold text-[#1E293B]">x{{ detail.summary.bestStreak }}</p>
            <p class="text-xs text-[#475569]">
              {{ t('game.result.statSkipped', { skipped: detail.summary.skippedCount, timedOut: detail.summary.timedOutCount, unanswered: detail.summary.unansweredCount }) }}
            </p>
          </div>
          <div class="gba-panel-muted p-4">
            <span class="text-xs font-bold uppercase text-[#475569]">{{ t('game.result.statAvgLatency') }}</span>
            <p class="mt-1 font-pixel text-3xl font-extrabold text-[#1E293B]">{{ detail.summary.avgLatencyMs }} ms</p>
            <p class="text-xs text-[#475569]">{{ t('game.result.statDuration', { sec: detail.summary.durationSec }) }}</p>
          </div>
        </div>

        <div class="mt-6 flex flex-wrap gap-3">
          <RouterLink
            v-if="detail.quizId"
            :to="{ path: `/play/${detail.quizId}`, query: { mode: detail.mode } }"
            class="gba-btn gba-btn-primary px-5 py-2.5"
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
            class="gba-btn gba-btn-gold px-5 py-2.5"
            @click="handlePracticeWrong"
          >
            <Sparkles class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('game.result.practiceWrongBtn') }}</span>
          </button>

          <RouterLink
            v-if="isRegisteredUser"
            to="/history"
            class="gba-btn gba-btn-secondary px-4 py-2.5"
            @click="playNav"
          >
            <History class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('game.result.historyBtn') }}</span>
          </RouterLink>

          <RouterLink to="/" class="gba-btn gba-btn-ghost px-4 py-2.5" @click="playNav">
            <Home class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('game.result.homeBtn') }}</span>
          </RouterLink>
        </div>
      </section>

      <!-- Per-Topic Analytics -->
      <section v-if="detail.topicBreakdown.length > 0" class="gba-panel space-y-4 p-6">
        <h2 class="font-pixel text-xl font-bold uppercase tracking-[0.02em] text-[#1E293B]">
          {{ t('game.result.topicBreakdownTitle') }}
        </h2>
        <div class="space-y-3">
          <div
            v-for="(tb, idx) in detail.topicBreakdown"
            :key="tb.topicId || idx"
            class="border-2 border-[#1E293B] bg-[#FFFDF5] p-3.5"
          >
            <div class="flex flex-wrap items-center justify-between gap-2 text-sm font-bold text-[#1E293B]">
              <span>{{ tb.topicTitle || t('game.result.topicGeneral') }}</span>
              <span class="font-mono text-xs text-[#475569]">
                {{ t('game.result.topicStats', { correct: tb.correctCount, answered: tb.answeredCount, total: tb.totalQuestions, points: tb.pointsEarned, latency: tb.avgLatencyMs }) }}
              </span>
            </div>
            <div class="mt-2 flex items-center gap-3">
              <div
                role="progressbar"
                aria-valuemin="0"
                aria-valuemax="100"
                :aria-valuenow="Math.round(tb.accuracyPercent)"
                :aria-label="tb.topicTitle || t('game.result.topicGeneral')"
                class="gba-progress-track flex-1"
              >
                <div class="gba-progress-fill" :style="{ width: `${tb.accuracyPercent}%` }" />
              </div>
              <span class="w-14 text-right font-mono text-xs font-bold text-[#1E293B]">{{ tb.accuracyPercent }}%</span>
            </div>
          </div>
        </div>
      </section>

      <!-- Full Ordered Question Review -->
      <section class="space-y-3">
        <h2 class="font-pixel text-xl font-bold uppercase tracking-[0.02em] text-[#1E293B]">
          {{ t('game.result.reviewsTitle', { count: detail.questionReviews.length }) }}
        </h2>

        <article
          v-for="item in detail.questionReviews"
          :key="item.sessionQuestionId"
          class="gba-panel space-y-3 p-5"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <span class="gba-badge gba-badge-neutral">#{{ item.orderIndex + 1 }}</span>
              <span class="gba-badge" :class="reviewStatusClass(item)">{{ reviewStatusLabel(item) }}</span>
              <span v-if="item.topicTitle" class="gba-badge bg-[#DBEAFE] text-[#1E3A8A]">{{ item.topicTitle }}</span>
            </div>

            <button
              v-if="isRegisteredUser && item.sourceQuestionId"
              type="button"
              class="gba-btn gba-btn-compact px-3 py-1"
              :class="gameStore.flaggedQuestions[item.sourceQuestionId] ? 'gba-btn-gold' : 'gba-btn-ghost'"
              @click="handleToggleFlag(item.sourceQuestionId)"
            >
              <Bookmark class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ gameStore.flaggedQuestions[item.sourceQuestionId] ? t('game.hud.flaggedQuestion') : t('game.hud.flagQuestion') }}</span>
            </button>
          </div>

          <p class="font-sans text-sm font-bold text-[#1E293B]">{{ promptText(item.content) }}</p>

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

          <p v-if="item.explanation" class="border-l-4 border-[#2563EB] bg-[#EFF6FF] px-3 py-2 text-xs leading-relaxed text-[#1E293B]">
            {{ item.explanation }}
          </p>
        </article>
      </section>
    </template>
  </div>
</template>

