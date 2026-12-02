import { defineStore } from 'pinia'
import { ref } from 'vue'
import { apiClient } from '@/shared/api/client'
import { runSafe } from '@/shared/stores/storeHelpers'
import {
  createDefaultAccessPolicy,
  mapAccessPolicyFromWire,
  type AccessPolicy,
  type AccessPolicyWire,
  type CategoryItem,
  type NetworkInfo,
} from '@/shared/types/index'

/**
 * Pinia store managing platform-wide capabilities, LAN/Public network discovery, and public categories.
 */
export const useSystemStore = defineStore('system', () => {
  const capabilities = ref<AccessPolicy>(createDefaultAccessPolicy())
  const networkInfo = ref<NetworkInfo | null>(null)
  const categories = ref<CategoryItem[]>([])
  const loaded = ref(false)
  const loading = ref(false)
  const errorMessage = ref<string | null>(null)

  let inFlightBootstrap: Promise<void> | null = null

  /**
   * Loads live registration and capability flags from GET /api/v1/system/capabilities.
   */
  async function fetchCapabilities(): Promise<AccessPolicy> {
    const wire = await apiClient.get<AccessPolicyWire>('/system/capabilities', { skipAuthRefresh: true })
    const mapped = mapAccessPolicyFromWire(wire)
    capabilities.value = mapped
    return mapped
  }

  /**
   * Loads LAN/Public join URL metadata from GET /api/v1/system/network-info.
   */
  async function fetchNetworkInfo(): Promise<NetworkInfo> {
    const info = await apiClient.get<NetworkInfo>('/system/network-info', { skipAuthRefresh: true })
    networkInfo.value = info
    return info
  }

  /**
   * Loads active public quiz categories from GET /api/v1/categories.
   */
  async function fetchCategories(): Promise<CategoryItem[]> {
    const res = await apiClient.get<{ categories: CategoryItem[] }>('/categories', { skipAuthRefresh: true })
    categories.value = res.categories ?? []
    return categories.value
  }

  /**
   * Applies an updated AccessPolicy immediately after admin mutations.
   */
  function setCapabilities(policy: AccessPolicy): void {
    capabilities.value = policy
  }

  /**
   * Hydrates capabilities, network info, and public categories using single-flight deduplication.
   */
  async function bootstrap(force = false): Promise<void> {
    if (loaded.value && !force) {
      return
    }
    if (inFlightBootstrap) {
      return inFlightBootstrap
    }
    inFlightBootstrap = (async () => {
      try {
        const ok = await runSafe({ loading, errorMessage }, async () => {
          await Promise.all([fetchCapabilities(), fetchNetworkInfo(), fetchCategories()])
        })
        if (ok) {
          loaded.value = true
        }
      } finally {
        inFlightBootstrap = null
      }
    })()
    return inFlightBootstrap
  }

  return {
    capabilities,
    networkInfo,
    categories,
    loaded,
    loading,
    errorMessage,
    fetchCapabilities,
    fetchNetworkInfo,
    fetchCategories,
    setCapabilities,
    bootstrap,
  }
})
