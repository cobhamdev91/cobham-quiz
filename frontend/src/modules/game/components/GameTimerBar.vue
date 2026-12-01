<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Clock } from 'lucide-vue-next'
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

const remainingMs = ref(0)
const totalMs = ref(0)
const lastEmittedDeadline = ref<string | null>(null)
let timerHandle: ReturnType<typeof setInterval> | null = null
let clockOffsetMs = 0

function stopTicker(): void {
  if (timerHandle !== null) {
    clearInterval(timerHandle)
    timerHandle = null
  }
}

function syncFromProps(): void {
  stopTicker()

  if (props.paused) {
    const rem = Math.max(0, props.pausedRemainingMs ?? 0)
    remainingMs.value = rem
    totalMs.value = computeTotalWindowMs(rem)
    return
  }

  if (!props.deadlineAt) {
    remainingMs.value = 0
    totalMs.value = 0
    return
  }

  const deadlineMs = Date.parse(props.deadlineAt)
  if (!Number.isFinite(deadlineMs)) {
    remainingMs.value = 0
    totalMs.value = 0
    return
  }

  const parsedServerNow = props.serverNow ? Date.parse(props.serverNow) : NaN
  clockOffsetMs = Number.isFinite(parsedServerNow) ? parsedServerNow - Date.now() : 0

  totalMs.value = computeTotalWindowMs(Math.max(0, deadlineMs - (Date.now() + clockOffsetMs)))
  updateRemaining(deadlineMs)

  if (lastEmittedDeadline.value !== props.deadlineAt) {
    timerHandle = setInterval(() => updateRemaining(deadlineMs), 100)
  }
}

function computeTotalWindowMs(fallbackRemMs: number): number {
  if (props.totalDurationSec && props.totalDurationSec > 0) {
    return props.totalDurationSec * 1000
  }
  if (props.startedAt && props.deadlineAt) {
    const span = Date.parse(props.deadlineAt) - Date.parse(props.startedAt)
    if (Number.isFinite(span) && span > 0) {
      return span
    }
  }
  return Math.max(fallbackRemMs, 1000)
}

function updateRemaining(deadlineMs: number): void {
  const correctedNow = Date.now() + clockOffsetMs
  const nextRem = Math.max(0, deadlineMs - correctedNow)
  remainingMs.value = nextRem
  const expireThreshold = deadlineMs + Math.max(0, props.graceMs ?? 1200)
  if (correctedNow >= expireThreshold) {
    stopTicker()
    if (props.deadlineAt && lastEmittedDeadline.value !== props.deadlineAt) {
      lastEmittedDeadline.value = props.deadlineAt
      emit('expired')
    }
  }
}

const percentRemaining = computed(() => {
  if (totalMs.value <= 0) {
    return 0
  }
  return Math.min(100, Math.max(0, Math.round((remainingMs.value / totalMs.value) * 100)))
})

const isDanger = computed(() => Boolean(props.deadlineAt) && !props.paused && percentRemaining.value < 25)
const isWarning = computed(
  () => Boolean(props.deadlineAt) && !props.paused && percentRemaining.value >= 25 && percentRemaining.value < 50,
)

const formattedTime = computed(() => {
  const totalSec = Math.ceil(remainingMs.value / 1000)
  const mins = Math.floor(totalSec / 60)
  const secs = totalSec % 60
  return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`
})

watch(
  () => [props.deadlineAt, props.startedAt, props.serverNow, props.paused, props.pausedRemainingMs, props.totalDurationSec],
  syncFromProps,
  { immediate: true },
)

onBeforeUnmount(stopTicker)
</script>

<template>
  <div v-if="deadlineAt || paused" class="space-y-1.5">
    <div class="flex items-center justify-between gap-2 text-xs font-bold uppercase tracking-wide text-[#475569]">
      <span class="inline-flex items-center gap-1.5">
        <Clock class="h-3.5 w-3.5" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ paused ? t('game.hud.pausedLabel') : label }}</span>
      </span>
      <span
        data-test="timer-display"
        class="font-mono text-sm font-extrabold"
        :class="isDanger ? 'text-[#991B1B]' : isWarning ? 'text-[#78350F]' : 'text-[#1E293B]'"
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
      class="gba-progress-track"
    >
      <div
        class="gba-progress-fill"
        :class="{
          'bg-[#DC2626]': isDanger,
          'bg-[#F59E0B]': isWarning,
        }"
        :style="{ width: `${percentRemaining}%` }"
      />
    </div>
  </div>
</template>

