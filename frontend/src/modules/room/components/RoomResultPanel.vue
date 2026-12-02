<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { RotateCcw, ShieldAlert, Trophy } from 'lucide-vue-next'
import AnswerRevealBox from '@/modules/game/components/AnswerRevealBox.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useRoomStore } from '@/shared/stores/roomStore'
import { t } from '@/shared/i18n/vi'
import type { AnswerSchema, QuestionContent, RoomResultDetail } from '@/shared/types/api'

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

function questionPrompt(content: Record<string, unknown>): string {
  const c = content as { text?: string; template?: string }
  return c.text ?? c.template ?? ''
}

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
    <!-- Hero Result Header -->
    <div class="gba-dialog space-y-4 p-6">
      <div class="flex flex-wrap items-center justify-between gap-4">
        <div class="flex items-center gap-3">
          <span
            class="flex h-12 w-12 shrink-0 items-center justify-center border-[3px] border-[#1E293B] bg-[#F59E0B] text-[#1E293B] shadow-[2px_2px_0_#1E293B]"
          >
            <Trophy class="h-6 w-6" :stroke-width="2.25" />
          </span>
          <div>
            <h1 class="font-pixel text-3xl font-extrabold text-[#1E293B]">{{ t('room.result.title') }}</h1>
            <p class="text-sm text-[#475569]">
              {{ result.quizTitle }} · {{ t(`room.mode.${result.mode}`) }}
            </p>
          </div>
        </div>

        <div class="flex flex-wrap gap-2">
          <button
            v-if="isHost"
            type="button"
            :disabled="resetting"
            class="gba-btn gba-btn-gold"
            @click="handlePlayAgain"
          >
            <RotateCcw class="h-4 w-4" />
            <span>{{ t('room.result.playAgainInRoom') }}</span>
          </button>
          <RouterLink to="/rooms" class="gba-btn gba-btn-secondary" @click="playNav">
            {{ t('room.result.backToDirectory') }}
          </RouterLink>
          <RouterLink to="/" class="gba-btn gba-btn-ghost" @click="playNav">
            {{ t('game.result.homeBtn') }}
          </RouterLink>
        </div>
      </div>

      <div v-if="forfeitName" class="gba-alert-warn flex items-center gap-2 p-3 text-sm font-bold">
        <ShieldAlert class="h-4 w-4 shrink-0 text-[#78350F]" />
        <span>{{ t('room.result.forfeitBanner', { name: forfeitName }) }}</span>
      </div>

      <div v-if="topTeam" class="border-[3px] border-[#1E293B] bg-[#FEF9E7] p-4" :style="{ borderLeftWidth: '10px', borderLeftColor: topTeam.color }">
        <p class="font-pixel text-2xl font-extrabold text-[#1E293B]">
          {{ t('room.result.teamWinnerTitle', { name: topTeam.name, score: topTeam.score }) }}
        </p>
        <p
          v-if="result.coopTargetMet !== undefined"
          class="mt-1 inline-block border-2 border-[#1E293B] px-2.5 py-0.5 text-xs font-bold"
          :class="result.coopTargetMet ? 'bg-[#DCFCE7] text-[#14532D]' : 'bg-[#FEE2E2] text-[#991B1B]'"
        >
          {{ result.coopTargetMet ? t('room.result.coopMet') : t('room.result.coopMissed') }}
        </p>
      </div>
    </div>

    <!-- Top 3 Podium & Full Rankings -->
    <div class="gba-panel p-5">
      <h2 class="mb-4 font-pixel text-2xl font-bold text-[#1E293B]">{{ t('room.arena.leaderboardTitle') }}</h2>
      <div class="space-y-2">
        <div
          v-for="row in result.rankings"
          :key="row.memberId"
          class="flex items-center justify-between gap-3 border-2 border-[#1E293B] p-3"
          :class="row.rank === 1 ? 'bg-[#FEF9E7] shadow-[3px_3px_0_#1E293B]' : 'bg-[#FFFDF5]'"
        >
          <div class="flex min-w-0 items-center gap-3">
            <span class="flex h-8 w-8 shrink-0 items-center justify-center border-2 border-[#1E293B] bg-[#2563EB] font-pixel text-lg font-extrabold text-white">
              #{{ row.rank }}
            </span>
            <div class="min-w-0">
              <p class="truncate font-bold text-[#1E293B]">{{ row.displayName }}</p>
              <p class="text-xs text-[#475569]">
                {{ t('room.result.answersSummary', { correct: row.correctCount, answered: row.answeredCount, ms: row.totalLatencyMs }) }}
              </p>
            </div>
          </div>
          <span class="shrink-0 font-pixel text-2xl font-extrabold text-[#1E293B]">
            {{ row.score }}
          </span>
        </div>
      </div>
    </div>

    <!-- Review Questions -->
    <div class="gba-panel space-y-4 p-5">
      <h2 class="font-pixel text-2xl font-bold text-[#1E293B]">
        {{ t('game.result.reviewsTitle', { count: result.questionReviews.length }) }}
      </h2>

      <div v-for="(item, idx) in result.questionReviews" :key="item.questionId" class="border-2 border-[#1E293B] bg-[#FFFDF5] p-4">
        <p class="mb-2 text-sm font-bold text-[#1E293B]">
          #{{ idx + 1 }} · {{ questionPrompt(item.content) }}
        </p>
        <AnswerRevealBox
          :type="item.type"
          :content="item.content as unknown as QuestionContent"
          :answer-schema="item.answerSchema as unknown as AnswerSchema"
          :explanation="item.explanation"
        />
      </div>
    </div>
  </div>
</template>
