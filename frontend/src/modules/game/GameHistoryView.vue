<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { ArrowRight, Play } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useGameStore } from '@/shared/stores/gameStore'
import { t } from '@/shared/i18n/vi'

const gameStore = useGameStore()
const { playSelect, playNav } = useRetroSfx()
const selectedMode = ref('')

async function loadHistory(modeFilter = selectedMode.value): Promise<void> {
  selectedMode.value = modeFilter
  await gameStore.fetchHistory({ mode: modeFilter || undefined, limit: 30 })
}

function handleFilter(modeFilter: string): void {
  playSelect()
  void loadHistory(modeFilter)
}

onMounted(async () => {
  await loadHistory('')
})
</script>

<template>
  <div class="mx-auto max-w-5xl space-y-6 px-4 py-8 sm:px-6">
    <section class="gba-dialog flex flex-wrap items-center justify-between gap-4 p-6">
      <div class="space-y-1">
        <div class="flex items-center gap-2">
          <PixelIcon name="scroll" size="md" />
          <h1 class="font-pixel text-2xl font-extrabold tracking-[0.02em] text-[#1E293B] sm:text-3xl">
            {{ t('game.history.title') }}
          </h1>
        </div>
        <p class="text-sm text-[#475569]">{{ t('game.history.subtitle') }}</p>
      </div>

      <div class="flex flex-wrap gap-2">
        <button
          v-for="opt in [
            { id: '', label: t('game.history.filterAll') },
            { id: 'classic', label: t('game.mode.classic.name') },
            { id: 'practice', label: t('game.mode.practice.name') },
            { id: 'time_attack', label: t('game.mode.time_attack.name') },
          ]"
          :key="opt.id"
          type="button"
          class="gba-btn gba-btn-compact px-3.5 py-2"
          :class="selectedMode === opt.id ? 'gba-btn-primary' : 'gba-btn-secondary'"
          @click="handleFilter(opt.id)"
        >
          {{ opt.label }}
        </button>
      </div>
    </section>

    <div v-if="gameStore.errorMessage" role="alert" class="gba-alert-error px-4 py-3 text-sm font-medium">
      {{ gameStore.errorMessage }}
    </div>

    <div v-if="!gameStore.loading && gameStore.historyItems.length === 0" class="gba-panel p-8 text-center text-sm text-[#475569]">
      {{ t('game.history.empty') }}
    </div>

    <div v-else class="space-y-3">
      <article
        v-for="item in gameStore.historyItems"
        :key="item.sessionId"
        class="gba-panel flex flex-wrap items-center justify-between gap-4 p-5"
      >
        <div class="space-y-1.5">
          <div class="flex flex-wrap items-center gap-2">
            <span class="gba-badge gba-badge-cobalt">{{ t(`game.mode.${item.mode}.name`) }}</span>
            <span
              class="gba-badge"
              :class="item.status === 'completed' ? 'gba-badge-emerald' : item.status === 'paused' ? 'gba-badge-gold' : 'gba-badge-neutral'"
            >
              {{ t(`game.history.status.${item.status}`) }}
            </span>
            <span v-if="item.rank" class="gba-badge gba-badge-gold">
              {{ t('game.result.rankLabel', { rank: item.rank }) }} · {{ item.accuracyPercent }}%
            </span>
          </div>
          <h2 class="font-sans text-base font-bold text-[#1E293B]">{{ item.quizTitle }}</h2>
          <p class="text-xs text-[#475569]">
            {{ t('game.history.metaSummary', { correct: item.correctCount, answered: item.answeredCount, total: item.totalQuestions, score: item.score }) }}
          </p>
        </div>

        <RouterLink
          v-if="item.status === 'completed'"
          :to="`/sessions/${item.sessionId}/result`"
          class="gba-btn gba-btn-primary gba-btn-compact px-4 py-2"
          @click="playNav"
        >
          <span>{{ t('game.history.viewResultBtn') }}</span>
          <ArrowRight class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
        </RouterLink>
        <RouterLink
          v-else
          :to="`/sessions/${item.sessionId}`"
          class="gba-btn gba-btn-gold gba-btn-compact px-4 py-2"
          @click="playNav"
        >
          <Play class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ t('game.history.resumeBtn') }}</span>
        </RouterLink>
      </article>
    </div>
  </div>
</template>

