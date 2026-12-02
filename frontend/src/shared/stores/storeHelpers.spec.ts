import { ref } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { apiClient, ApiError } from '@/shared/api/client'
import { createDefaultAccessPolicy, mapAccessPolicyToWire } from '@/shared/types/index'
import { runAsync, runSafe } from './storeHelpers'
import { useSystemStore } from './systemStore'
import { t } from '@/shared/i18n/vi'

describe('storeHelpers and useSystemStore single-flight bootstrap', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('runAsync toggles loading, clears feedback, and formats thrown ApiError', async () => {
    const loading = ref(false)
    const errorMessage = ref<string | null>('stale-error')
    const successMessage = ref<string | null>('stale-ok')

    const result = await runAsync({ loading, errorMessage, successMessage }, async () => {
      expect(loading.value).toBe(true)
      expect(errorMessage.value).toBeNull()
      expect(successMessage.value).toBeNull()
      return 42
    })
    expect(result).toBe(42)
    expect(loading.value).toBe(false)

    await expect(
      runAsync({ loading, errorMessage }, async () => {
        throw new ApiError(409, 'ERR_ROOM_HAS_WAN_MEMBERS')
      }),
    ).rejects.toBeInstanceOf(ApiError)
    expect(loading.value).toBe(false)
    expect(errorMessage.value).toBe(t('ERR_ROOM_HAS_WAN_MEMBERS'))
  })

  it('runSafe returns false without rethrowing on rejection', async () => {
    const loading = ref(false)
    const errorMessage = ref<string | null>(null)

    const ok = await runSafe({ loading, errorMessage }, async () => {
      throw new ApiError(403, 'ERR_FORBIDDEN')
    })
    expect(ok).toBe(false)
    expect(loading.value).toBe(false)
    expect(errorMessage.value).toBe(t('ERR_FORBIDDEN'))

    const ok2 = await runSafe({ loading, errorMessage }, async () => 'done')
    expect(ok2).toBe(true)
    expect(errorMessage.value).toBeNull()
  })

  it('deduplicates concurrent useSystemStore.bootstrap calls into one network roundtrip', async () => {
    const getSpy = vi.spyOn(apiClient, 'get').mockImplementation(async (path: string) => {
      await new Promise((resolve) => setTimeout(resolve, 10))
      if (path === '/system/capabilities') {
        return mapAccessPolicyToWire(createDefaultAccessPolicy())
      }
      if (path === '/system/network-info') {
        return { networkMode: 'lan', joinBaseUrl: 'http://192.168.1.10', needsHostIpConfirmation: false }
      }
      if (path === '/categories') {
        return { categories: [] }
      }
      return {}
    })

    const store = useSystemStore()
    await Promise.all([store.bootstrap(), store.bootstrap(), store.bootstrap()])

    expect(store.loaded).toBe(true)
    expect(getSpy).toHaveBeenCalledTimes(3)

    // Subsequent call after loaded=true without force should reuse hydrated state
    await store.bootstrap()
    expect(getSpy).toHaveBeenCalledTimes(3)

    // Force reload clears cached gate
    await store.bootstrap(true)
    expect(getSpy).toHaveBeenCalledTimes(6)
  })
})
