<script setup lang="ts">
import { Flag, Pause, Play } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import GameTimerBar from '@/shared/components/game/GameTimerBar.vue'
import { t } from '@/shared/i18n/vi'
import type { GameSessionSnapshot } from '@/shared/types/index'

export interface ActiveTimerConfig {
  label: string
  startedAt?: string
  deadlineAt?: string
  totalDurationSec: number
}

defineProps<{
  session: GameSessionSnapshot
  currentDisplayIndex: number
  progressPercent: number
  isFreeSheet: boolean
  isPaused: boolean
  mutating: boolean
  activeTimerConfig: ActiveTimerConfig | null
}>()

const emit = defineEmits<{
  togglePause: []
  requestFinish: []
  timerExpired: []
}>()
</script>

<template>
  <header class="cb-dialog space-y-3 p-3.5 sm:p-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0 flex-1 space-y-1">
        <div class="flex flex-wrap items-center gap-1.5">
          <span class="cb-badge cb-badge-cyan">{{ t(`game.mode.${session.mode}.name`) }}</span>
          <span class="cb-badge cb-badge-neutral cb-hud">
            {{
              t('game.hud.questionCounter', {
                current: Math.min(currentDisplayIndex + 1, session.totalQuestions),
                total: session.totalQuestions,
              })
            }}
          </span>
          <div
            v-if="(session.rules.maxLives ?? 0) > 0"
            data-test="survival-lives-hud"
            class="cb-badge cb-badge-crimson cb-hud flex items-center gap-1"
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
          <span v-if="session.player.streak >= 2" class="cb-badge cb-badge-amber cb-hud">
            <PixelIcon name="bolt" size="sm" />
            <span>{{ t('game.hud.streakLabel', { count: session.player.streak }) }}</span>
          </span>
        </div>

        <h1 class="truncate text-lg font-extrabold tracking-tight text-[var(--cb-px-text)] sm:text-xl">
          {{ session.quizTitle }}
        </h1>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <div class="cb-panel-muted px-3 py-1 text-right">
          <span class="cb-hud block text-[10px] font-bold uppercase text-[var(--cb-px-dim)]">
            {{ t('game.hud.scoreLabel') }}
          </span>
          <span class="cb-hud text-lg font-extrabold text-[var(--cb-px-amber)]">
            {{ session.player.score }}
          </span>
        </div>

        <button
          v-if="session.rules.allowPause && session.status !== 'completed'"
          type="button"
          data-test="game-pause-btn"
          :disabled="mutating"
          class="cb-btn cb-btn-secondary min-h-11 px-3"
          @click="emit('togglePause')"
        >
          <Play v-if="isPaused" class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <Pause v-else class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ isPaused ? t('game.hud.resumeBtn') : t('game.hud.pauseBtn') }}</span>
        </button>

        <button
          type="button"
          data-test="game-finish-btn"
          class="cb-btn cb-btn-ghost min-h-11 px-3"
          @click="emit('requestFinish')"
        >
          <Flag class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ isFreeSheet ? t('game.hud.finishExamBtn') : t('game.hud.finishEarlyBtn') }}</span>
        </button>
      </div>
    </div>

    <div
      role="progressbar"
      aria-valuemin="0"
      aria-valuemax="100"
      :aria-valuenow="progressPercent"
      :aria-label="
        t('game.hud.questionCounter', {
          current: Math.min(currentDisplayIndex + 1, session.totalQuestions),
          total: session.totalQuestions,
        })
      "
      class="cb-progress-track"
    >
      <div class="cb-progress-fill" :style="{ width: `${progressPercent}%` }" />
    </div>

    <GameTimerBar
      v-if="activeTimerConfig"
      :label="activeTimerConfig.label"
      :started-at="activeTimerConfig.startedAt"
      :deadline-at="activeTimerConfig.deadlineAt"
      :server-now="session.serverNow"
      :total-duration-sec="activeTimerConfig.totalDurationSec"
      :paused="isPaused"
      :paused-remaining-ms="session.pausedRemainingMs"
      @expired="emit('timerExpired')"
    />
    <div v-else class="cb-hud text-xs font-bold text-[var(--cb-px-emerald)]">
      {{ t('game.hud.untimedLabel') }}
    </div>
  </header>
</template>

