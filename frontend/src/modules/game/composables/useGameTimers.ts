import { onBeforeUnmount } from 'vue'

/**
 * Coordinates delayed expiry sync retries during active timed solo sessions with unmount cleanup.
 */
export function useGameTimers() {
  let expiredRetryTimer: ReturnType<typeof setTimeout> | null = null

  function clearExpiredRetryTimer(): void {
    if (expiredRetryTimer !== null) {
      clearTimeout(expiredRetryTimer)
      expiredRetryTimer = null
    }
  }

  function scheduleExpiredSync(deadlineIso: string | undefined, serverNowIso: string, callback: () => void): void {
    clearExpiredRetryTimer()
    if (!deadlineIso) {
      return
    }
    const serverMs = Date.parse(serverNowIso)
    const activeDead = Date.parse(deadlineIso)
    if (Number.isFinite(serverMs) && Number.isFinite(activeDead) && serverMs >= activeDead - 100) {
      expiredRetryTimer = setTimeout(() => {
        expiredRetryTimer = null
        callback()
      }, 1200)
    }
  }

  onBeforeUnmount(() => {
    clearExpiredRetryTimer()
  })

  return {
    clearExpiredRetryTimer,
    scheduleExpiredSync,
  }
}

