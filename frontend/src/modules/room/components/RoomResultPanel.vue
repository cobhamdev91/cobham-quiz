<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { RotateCcw, ShieldAlert, Trophy } from 'lucide-vue-next'
import AnswerRevealBox from '@/shared/components/game/AnswerRevealBox.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { ROUTE_PATHS } from '@/shared/constants/routes'
import { useRoomStore } from '@/shared/stores/roomStore'
import { extractQuestionPrompt } from '@/shared/utils/questionSubmission'
import { t, translateTeamName } from '@/shared/i18n/vi'
import type { AnswerSchema, QuestionContent, RoomResultDetail } from '@/shared/types/index'

const props = defineProps<{
  result: RoomResultDetail
}>()

const roomStore = useRoomStore()
const { playSuccess, playError, playNav } = useRetroSfx()
const resetting = ref(false)

const isHost = computed(() => roomStore.isHost)

const forfeitName = computed(() => {
  if (!props.result.forfeitedByMemberId) return ''
  return props.result.rankings.find((r) => r.memberId === props.result.forfeitedByMemberId)?.displayName ?? ''
})

const topTeam = computed(() => props.result.teamRankings?.[0] ?? null)

async function handlePlayAgain(): Promise<void> {
  if (resetting.value) return
  resetting.value = true
  try {
    await roomStore.resetRoom(props.result.roomId)
    playSuccess()
  } catch {
    playError()
  } finally {
    resetting.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <div class="cb-dialog space-y-4 p-5 sm:p-6">
      <div class="flex flex-wrap items-center justify-between gap-4">
        <div class="flex items-center gap-3.5">
          <span
            class="flex h-12 w-12 shrink-0 items-center justify-center border-2 border-[var(--cb-px-amber)] bg-[var(--cb-px-bg-header)] text-[var(--cb-px-amber)] shadow-[2px_2px_0_var(--cb-px-border-lo)]"
          >
            <Trophy class="h-6 w-6" :stroke-width="2.25" aria-hidden="true" />
          </span>
          <div>
            <h1 class="text-2xl font-extrabold tracking-tight text-[var(--cb-px-text)] sm:text-3xl">
              {{ t('room.result.title') }}
            </h1>
            <p class="mt-0.5 text-sm text-[var(--cb-px-muted)]">
              {{ result.quizTitle }} · {{ t(`room.mode.${result.mode}`) }}
            </p>
          </div>
        </div>

        <div class="flex flex-wrap gap-2">
          <button
            v-if="isHost"
            type="button"
            :disabled="resetting"
            class="cb-btn cb-btn-amber min-h-11"
            @click="handlePlayAgain"
          >
            <RotateCcw class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('room.result.playAgainInRoom') }}</span>
          </button>
          <RouterLink :to="ROUTE_PATHS.ROOM_DIRECTORY" class="cb-btn cb-btn-secondary min-h-11" @click="playNav">
            {{ t('room.result.backToDirectory') }}
          </RouterLink>
          <RouterLink :to="ROUTE_PATHS.HOME" class="cb-btn cb-btn-ghost min-h-11" @click="playNav">
            {{ t('game.result.homeBtn') }}
          </RouterLink>
        </div>
      </div>

      <div v-if="forfeitName" class="cb-alert-warn flex items-center gap-2 p-3 text-sm font-bold">
        <ShieldAlert class="h-4 w-4 shrink-0" aria-hidden="true" />
        <span>{{ t('room.result.forfeitBanner', { name: forfeitName }) }}</span>
      </div>

      <div
        v-if="topTeam"
        class="cb-panel-muted p-4"
        :style="{ borderLeftWidth: '8px', borderLeftColor: topTeam.color || 'var(--cb-px-cyan)' }"
      >
        <p class="text-xl font-extrabold text-[var(--cb-px-text)]">
          {{ t('room.result.teamWinnerTitle', { name: translateTeamName(topTeam.name), score: topTeam.score }) }}
        </p>
        <span
          v-if="result.coopTargetMet !== undefined"
          class="cb-badge mt-2"
          :class="result.coopTargetMet ? 'cb-badge-emerald' : 'cb-badge-crimson'"
        >
          {{ result.coopTargetMet ? t('room.result.coopMet') : t('room.result.coopMissed') }}
        </span>
      </div>
    </div>

    <div class="cb-panel p-5">
      <h2 class="mb-4 cb-hud text-sm font-extrabold uppercase tracking-wider text-[var(--cb-px-cyan)]">
        {{ t('room.arena.leaderboardTitle') }}
      </h2>
      <div class="max-h-96 space-y-2 overflow-y-auto pr-1">
        <div
          v-for="row in result.rankings"
          :key="row.memberId"
          class="flex items-center justify-between gap-3 border-2 p-3"
          :class="
            row.rank === 1
              ? 'border-[var(--cb-px-amber)] bg-[var(--cb-px-bg-active)] shadow-[3px_3px_0_var(--cb-px-border-lo)]'
              : 'border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-muted)]'
          "
        >
          <div class="flex min-w-0 items-center gap-3">
            <span
              class="cb-hud flex h-8 w-8 shrink-0 items-center justify-center border-2 text-sm font-extrabold"
              :class="
                row.rank === 1
                  ? 'border-[var(--cb-px-amber)] bg-[var(--cb-px-amber)] text-[var(--cb-px-bg-deep)]'
                  : 'border-[var(--cb-px-cyan)] bg-[var(--cb-px-bg-header)] text-[var(--cb-px-cyan)]'
              "
            >
              #{{ row.rank }}
            </span>
            <div class="min-w-0">
              <p class="truncate font-bold text-[var(--cb-px-text)]">{{ row.displayName }}</p>
              <p class="text-xs text-[var(--cb-px-muted)]">
                {{ t('room.result.answersSummary', { correct: row.correctCount, answered: row.answeredCount, ms: row.totalLatencyMs }) }}
              </p>
            </div>
          </div>
          <span class="cb-hud shrink-0 text-xl font-extrabold text-[var(--cb-px-amber)]">
            {{ row.score }}
          </span>
        </div>
      </div>
    </div>

    <div class="cb-panel space-y-4 p-5">
      <h2 class="cb-hud text-sm font-extrabold uppercase tracking-wider text-[var(--cb-px-text)]">
        {{ t('game.result.reviewsTitle', { count: result.questionReviews.length }) }}
      </h2>

      <div class="max-h-[640px] space-y-3 overflow-y-auto pr-1">
        <div
          v-for="(item, idx) in result.questionReviews"
          :key="item.questionId"
          class="cb-panel-muted space-y-2.5 p-4"
        >
          <p class="text-sm font-bold text-[var(--cb-px-text)]">
            #{{ idx + 1 }} · {{ extractQuestionPrompt(item.content) }}
          </p>
          <AnswerRevealBox
            :type="item.type"
            :content="item.content as unknown as QuestionContent"
            :answer-schema="item.answerSchema as unknown as AnswerSchema"
          />
          <p
            v-if="item.explanation"
            class="border-l-2 border-[var(--cb-px-cyan)] bg-[var(--cb-px-bg-panel)] px-3 py-2 text-xs leading-relaxed text-[var(--cb-px-text)]"
          >
            {{ item.explanation }}
          </p>
        </div>
      </div>
    </div>
  </div>
</template>
