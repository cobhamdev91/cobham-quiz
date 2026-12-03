<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { Alert, Badge, Button } from '@cobham/ui-vue'
import { RotateCcw, Trophy } from 'lucide-vue-next'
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
            class="flex h-12 w-12 shrink-0 items-center justify-center border-2 border-[var(--cb-warn-border)] bg-[var(--cb-bg-header)] text-[var(--cb-warn-fg)] shadow-[2px_2px_0_var(--cb-border-lo)]"
          >
            <Trophy class="h-6 w-6" :stroke-width="2.25" aria-hidden="true" />
          </span>
          <div>
            <h1 class="text-2xl font-extrabold tracking-tight text-[var(--cb-text)] sm:text-3xl">
              {{ t('room.result.title') }}
            </h1>
            <p class="mt-0.5 text-sm text-[var(--cb-muted)]">
              {{ result.quizTitle }} · {{ t(`room.mode.${result.mode}`) }}
            </p>
          </div>
        </div>

        <div class="flex flex-wrap gap-2">
          <Button
            v-if="isHost"
            variant="warn"
            :disabled="resetting"
            class="min-h-11"
            @click="handlePlayAgain"
          >
            <RotateCcw class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('room.result.playAgainInRoom') }}</span>
          </Button>
          <RouterLink :to="ROUTE_PATHS.ROOM_DIRECTORY" class="cb-btn cb-btn-secondary min-h-11" @click="playNav">
            {{ t('room.result.backToDirectory') }}
          </RouterLink>
          <RouterLink :to="ROUTE_PATHS.HOME" class="cb-btn cb-btn-ghost min-h-11" @click="playNav">
            {{ t('game.result.homeBtn') }}
          </RouterLink>
        </div>
      </div>

      <Alert v-if="forfeitName" tone="warn" class="text-sm font-bold">
        {{ t('room.result.forfeitBanner', { name: forfeitName }) }}
      </Alert>

      <div
        v-if="topTeam"
        class="cb-panel-recessed p-4"
        :style="{ borderLeftWidth: '8px', borderLeftColor: topTeam.color || 'var(--cb-info-solid)' }"
      >
        <p class="text-xl font-extrabold text-[var(--cb-text)]">
          {{ t('room.result.teamWinnerTitle', { name: translateTeamName(topTeam.name), score: topTeam.score }) }}
        </p>
        <Badge
          v-if="result.coopTargetMet !== undefined"
          :variant="result.coopTargetMet ? 'primary' : 'danger'"
          class="mt-2"
        >
          {{ result.coopTargetMet ? t('room.result.coopMet') : t('room.result.coopMissed') }}
        </Badge>
      </div>
    </div>

    <div class="cb-panel p-5">
      <h2 class="mb-4 cb-mono text-sm font-extrabold uppercase tracking-wider text-[var(--cb-info-fg)]">
        {{ t('room.arena.leaderboardTitle') }}
      </h2>
      <div class="cb-scroll max-h-96 space-y-2 overflow-y-auto pr-1">
        <div
          v-for="row in result.rankings"
          :key="row.memberId"
          class="flex items-center justify-between gap-3 border-2 p-3"
          :class="
            row.rank === 1
              ? 'border-[var(--cb-warn-border)] bg-[var(--cb-bg-active)] shadow-[3px_3px_0_var(--cb-border-lo)]'
              : 'border-[var(--cb-border-steel)] bg-[var(--cb-bg-deep)]'
          "
        >
          <div class="flex min-w-0 items-center gap-3">
            <span
              class="cb-mono flex h-8 w-8 shrink-0 items-center justify-center border-2 text-sm font-extrabold"
              :class="
                row.rank === 1
                  ? 'border-[var(--cb-warn-border)] bg-[var(--cb-warn-solid)] text-[var(--cb-warn-solid-fg)]'
                  : 'border-[var(--cb-info-border)] bg-[var(--cb-bg-header)] text-[var(--cb-info-fg)]'
              "
            >
              #{{ row.rank }}
            </span>
            <div class="min-w-0">
              <p class="truncate font-bold text-[var(--cb-text)]">{{ row.displayName }}</p>
              <p class="text-xs text-[var(--cb-muted)]">
                {{ t('room.result.answersSummary', { correct: row.correctCount, answered: row.answeredCount, ms: row.totalLatencyMs }) }}
              </p>
            </div>
          </div>
          <span class="cb-mono shrink-0 text-xl font-extrabold text-[var(--cb-warn-fg)]">
            {{ row.score }}
          </span>
        </div>
      </div>
    </div>

    <div class="cb-panel space-y-4 p-5">
      <h2 class="cb-mono text-sm font-extrabold uppercase tracking-wider text-[var(--cb-text)]">
        {{ t('game.result.reviewsTitle', { count: result.questionReviews.length }) }}
      </h2>

      <div class="cb-scroll max-h-[640px] space-y-3 overflow-y-auto pr-1">
        <div
          v-for="(item, idx) in result.questionReviews"
          :key="item.questionId"
          class="cb-panel-recessed space-y-2.5 p-4"
        >
          <p class="text-sm font-bold text-[var(--cb-text)]">
            #{{ idx + 1 }} · {{ extractQuestionPrompt(item.content) }}
          </p>
          <AnswerRevealBox
            :type="item.type"
            :content="item.content as unknown as QuestionContent"
            :answer-schema="item.answerSchema as unknown as AnswerSchema"
          />
          <p
            v-if="item.explanation"
            class="border-l-2 border-[var(--cb-info-border)] bg-[var(--cb-bg-panel)] px-3 py-2 text-xs leading-relaxed text-[var(--cb-text)]"
          >
            {{ item.explanation }}
          </p>
        </div>
      </div>
    </div>
  </div>
</template>
