<script setup lang="ts">
import { Badge, Button, PixelIcon, ProgressBar } from '@cobham/ui-vue'
import { Flag, Pause, Play } from 'lucide-vue-next'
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
          <Badge variant="info">{{ t(`game.mode.${session.mode}.name`) }}</Badge>
          <Badge variant="neutral" class="cb-mono">
            {{
              t('game.hud.questionCounter', {
                current: Math.min(currentDisplayIndex + 1, session.totalQuestions),
                total: session.totalQuestions,
              })
            }}
          </Badge>
          <Badge
            v-if="(session.rules.maxLives ?? 0) > 0"
            data-test="survival-lives-hud"
            variant="danger"
            class="cb-mono flex items-center gap-1"
            :aria-label="t('game.hud.livesLabel', { lives: session.player.remainingLives ?? 0, max: session.rules.maxLives })"
          >
            <PixelIcon
              v-for="n in (session.rules.maxLives ?? 0)"
              :key="n"
              name="heart"
              :size="16"
              :class="n <= (session.player.remainingLives ?? 0) ? '' : 'opacity-25 grayscale'"
            />
            <span>{{ session.player.remainingLives ?? 0 }}/{{ session.rules.maxLives }}</span>
          </Badge>
          <Badge v-if="session.player.streak >= 2" variant="warn" class="cb-mono">
            <PixelIcon name="bolt" :size="16" />
            <span>{{ t('game.hud.streakLabel', { count: session.player.streak }) }}</span>
          </Badge>
        </div>

        <h1 class="truncate text-lg font-extrabold tracking-tight text-[var(--cb-text)] sm:text-xl">
          {{ session.quizTitle }}
        </h1>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <div class="cb-panel-recessed px-3 py-1 text-right">
          <span class="cb-mono block text-[10px] font-bold uppercase text-[var(--cb-dim)]">
            {{ t('game.hud.scoreLabel') }}
          </span>
          <span class="cb-mono text-lg font-extrabold text-[var(--cb-warn-fg)]">
            {{ session.player.score }}
          </span>
        </div>

        <Button
          v-if="session.rules.allowPause && session.status !== 'completed'"
          data-test="game-pause-btn"
          variant="secondary"
          :disabled="mutating"
          class="min-h-11 px-3"
          @click="emit('togglePause')"
        >
          <Play v-if="isPaused" class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <Pause v-else class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ isPaused ? t('game.hud.resumeBtn') : t('game.hud.pauseBtn') }}</span>
        </Button>

        <Button
          data-test="game-finish-btn"
          variant="ghost"
          class="min-h-11 px-3"
          @click="emit('requestFinish')"
        >
          <Flag class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          <span>{{ isFreeSheet ? t('game.hud.finishExamBtn') : t('game.hud.finishEarlyBtn') }}</span>
        </Button>
      </div>
    </div>

    <ProgressBar
      :value="progressPercent"
      tone="primary"
      :label="
        t('game.hud.questionCounter', {
          current: Math.min(currentDisplayIndex + 1, session.totalQuestions),
          total: session.totalQuestions,
        })
      "
    />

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
    <div v-else class="cb-mono text-xs font-bold text-[var(--cb-primary-fg)]">
      {{ t('game.hud.untimedLabel') }}
    </div>
  </header>
</template>

