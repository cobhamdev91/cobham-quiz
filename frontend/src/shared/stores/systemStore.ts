import { defineStore } from 'pinia'
import { ref } from 'vue'
import { apiClient, formatErrorMessage } from '@/shared/api/client'
import {
  type AccessPolicy,
  type AccessPolicyWire,
  type CategoryItem,
  type NetworkInfo,
  createDefaultAccessPolicy,
  mapAccessPolicyFromWire,
} from '@/shared/types/api'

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
   * Hydrates capabilities, network info, and public categories in parallel.
   */
  async function bootstrap(): Promise<void> {
    loading.value = true
    errorMessage.value = null
    try {
      await Promise.all([fetchCapabilities(), fetchNetworkInfo(), fetchCategories()])
      loaded.value = true
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
    } finally {
      loading.value = false
    }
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

