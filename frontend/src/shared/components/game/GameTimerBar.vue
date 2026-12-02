<script setup lang="ts">
import { Clock } from 'lucide-vue-next'
import { useCountdownClock } from '@/shared/composables/useCountdownClock'
import { t } from '@/shared/i18n/vi'

const props = withDefaults(
  defineProps<{
    label: string
    startedAt?: string
    deadlineAt?: string
    serverNow?: string
    totalDurationSec?: number
    paused?: boolean
    pausedRemainingMs?: number
    graceMs?: number
  }>(),
  {
    startedAt: undefined,
    deadlineAt: undefined,
    serverNow: undefined,
    totalDurationSec: 0,
    paused: false,
    pausedRemainingMs: 0,
    graceMs: 1200,
  },
)

const emit = defineEmits<{
  expired: []
}>()

const { percentRemaining, isWarning, isDanger, formattedTime } = useCountdownClock({
  startedAt: () => props.startedAt,
  deadlineAt: () => props.deadlineAt,
  serverNow: () => props.serverNow,
  totalDurationSec: () => props.totalDurationSec ?? 0,
  paused: () => Boolean(props.paused),
  pausedRemainingMs: () => props.pausedRemainingMs ?? 0,
  graceMs: () => props.graceMs ?? 1200,
  onExpired: () => emit('expired'),
})
</script>

<template>
  <div v-if="deadlineAt || paused" class="space-y-1.5">
    <div class="flex items-center justify-between gap-2 text-xs font-bold uppercase tracking-wide text-[var(--cb-px-muted)]">
      <span class="inline-flex items-center gap-1.5">
        <Clock class="h-3.5 w-3.5 text-[var(--cb-px-cyan)]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ paused ? t('game.hud.pausedLabel') : label }}</span>
      </span>
      <span
        data-test="timer-display"
        class="cb-hud text-sm font-extrabold"
        :class="
          isDanger
            ? 'text-[var(--cb-px-crimson)]'
            : isWarning
              ? 'text-[var(--cb-px-amber)]'
              : 'text-[var(--cb-px-emerald)]'
        "
      >
        {{ formattedTime }}
      </span>
    </div>
    <div
      role="progressbar"
      aria-valuemin="0"
      aria-valuemax="100"
      :aria-valuenow="percentRemaining"
      :aria-label="label"
      class="cb-progress-track"
    >
      <div
        class="cb-progress-fill"
        :class="{
          'cb-progress-fill-danger': isDanger,
          'cb-progress-fill-warn': isWarning,
        }"
        :style="{ width: `${percentRemaining}%` }"
      />
    </div>
  </div>
</template>

