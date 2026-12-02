import { computed, onBeforeUnmount, ref, watch, type Ref } from 'vue'

/**
 * Input signals driving an authoritative server-offset countdown timer.
 */
export interface CountdownClockSource {
  startedAt: () => string | undefined
  deadlineAt: () => string | undefined
  serverNow: () => string | undefined
  totalDurationSec: () => number
  paused: () => boolean
  pausedRemainingMs: () => number
  graceMs: () => number
  onExpired?: () => void
}

/**
 * Synchronizes UI countdown bars and formatted mm:ss counters with server deadlines and pause snapshots.
 */
export function useCountdownClock(source: CountdownClockSource): {
  remainingMs: Ref<number>
  totalMs: Ref<number>
  percentRemaining: Ref<number>
  isWarning: Ref<boolean>
  isDanger: Ref<boolean>
  formattedTime: Ref<string>
} {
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

  function computeTotalWindowMs(fallbackRemMs: number): number {
    const durationSec = source.totalDurationSec()
    if (durationSec && durationSec > 0) {
      return durationSec * 1000
    }
    const startedAt = source.startedAt()
    const deadlineAt = source.deadlineAt()
    if (startedAt && deadlineAt) {
      const span = Date.parse(deadlineAt) - Date.parse(startedAt)
      if (Number.isFinite(span) && span > 0) {
        return span
      }
    }
    return Math.max(fallbackRemMs, 1000)
  }

  function updateRemaining(deadlineMs: number, deadlineAt: string): void {
    const correctedNow = Date.now() + clockOffsetMs
    const nextRem = Math.max(0, deadlineMs - correctedNow)
    remainingMs.value = nextRem
    const expireThreshold = deadlineMs + Math.max(0, source.graceMs())
    if (correctedNow >= expireThreshold) {
      stopTicker()
      if (lastEmittedDeadline.value !== deadlineAt) {
        lastEmittedDeadline.value = deadlineAt
        source.onExpired?.()
      }
    }
  }

  function syncFromSource(): void {
    stopTicker()

    if (source.paused()) {
      const rem = Math.max(0, source.pausedRemainingMs() ?? 0)
      remainingMs.value = rem
      totalMs.value = computeTotalWindowMs(rem)
      return
    }

    const deadlineAt = source.deadlineAt()
    if (!deadlineAt) {
      remainingMs.value = 0
      totalMs.value = 0
      return
    }

    const deadlineMs = Date.parse(deadlineAt)
    if (!Number.isFinite(deadlineMs)) {
      remainingMs.value = 0
      totalMs.value = 0
      return
    }

    const serverNowStr = source.serverNow()
    const parsedServerNow = serverNowStr ? Date.parse(serverNowStr) : NaN
    clockOffsetMs = Number.isFinite(parsedServerNow) ? parsedServerNow - Date.now() : 0

    totalMs.value = computeTotalWindowMs(Math.max(0, deadlineMs - (Date.now() + clockOffsetMs)))
    updateRemaining(deadlineMs, deadlineAt)

    if (lastEmittedDeadline.value !== deadlineAt) {
      timerHandle = setInterval(() => updateRemaining(deadlineMs, deadlineAt), 100)
    }
  }

  const percentRemaining = computed(() => {
    if (totalMs.value <= 0) {
      return 0
    }
    return Math.min(100, Math.max(0, Math.round((remainingMs.value / totalMs.value) * 100)))
  })

  const isDanger = computed(() => Boolean(source.deadlineAt()) && !source.paused() && percentRemaining.value < 25)
  const isWarning = computed(
    () => Boolean(source.deadlineAt()) && !source.paused() && percentRemaining.value >= 25 && percentRemaining.value < 50,
  )

  const formattedTime = computed(() => {
    const totalSec = Math.ceil(remainingMs.value / 1000)
    const mins = Math.floor(totalSec / 60)
    const secs = totalSec % 60
    return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`
  })

  watch(
    () => [
      source.deadlineAt(),
      source.startedAt(),
      source.serverNow(),
      source.paused(),
      source.pausedRemainingMs(),
      source.totalDurationSec(),
    ],
    syncFromSource,
    { immediate: true },
  )

  onBeforeUnmount(stopTicker)

  return {
    remainingMs,
    totalMs,
    percentRemaining,
    isWarning,
    isDanger,
    formattedTime,
  }
}

