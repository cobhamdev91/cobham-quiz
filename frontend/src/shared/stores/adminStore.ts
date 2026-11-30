import { defineStore } from 'pinia'
import { ref } from 'vue'
import { apiClient, formatErrorMessage } from '@/shared/api/client'
import { useSystemStore } from '@/shared/stores/systemStore'
import { t } from '@/shared/i18n/vi'
import {
  type AccessPolicy,
  type AccessPolicyWire,
  type AccountRole,
  type AccountStatus,
  type AdminUserItem,
  type AuditLogItem,
  type CategoryItem,
  createDefaultAccessPolicy,
  mapAccessPolicyFromWire,
  mapAccessPolicyToWire,
} from '@/shared/types/api'

/**
 * Query filters supported by GET /api/v1/admin/users.
 */
export interface AdminUserFilter {
  search?: string
  role?: string
  status?: string
  limit?: number
  offset?: number
}

/**
 * Payload for manual account creation via POST /api/v1/admin/users.
 */
export interface AdminCreateUserPayload {
  email: string
  username: string
  password: string
  role: AccountRole
  status: AccountStatus
}

/**
 * Payload for category creation via POST /api/v1/admin/categories.
 */
export interface AdminCreateCategoryPayload {
  slug: string
  name: string
  description: string
  orderIndex: number
  isActive: boolean
}

/**
 * Pinia store coordinating all Admin Dashboard governance endpoints and error/feedback state.
 */
export const useAdminStore = defineStore('admin', () => {
  const systemStore = useSystemStore()

  const policy = ref<AccessPolicy>(createDefaultAccessPolicy())
  const users = ref<AdminUserItem[]>([])
  const usersTotal = ref(0)
  const categories = ref<CategoryItem[]>([])
  const auditLogs = ref<AuditLogItem[]>([])
  const loading = ref(false)
  const savingPolicy = ref(false)
  const errorMessage = ref<string | null>(null)
  const successMessage = ref<string | null>(null)

  function clearFeedback(): void {
    errorMessage.value = null
    successMessage.value = null
  }

  /**
   * Loads current AccessPolicy settings from GET /api/v1/admin/settings.
   */
  async function loadSettings(): Promise<void> {
    errorMessage.value = null
    try {
      const res = await apiClient.get<{ access_policy: AccessPolicyWire }>('/admin/settings')
      const mapped = mapAccessPolicyFromWire(res.access_policy)
      policy.value = mapped
      systemStore.setCapabilities(mapped)
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
    }
  }

  /**
   * Saves updated AccessPolicy via PATCH /api/v1/admin/settings/access-policy and refreshes systemStore.
   */
  async function savePolicy(nextPolicy: AccessPolicy): Promise<boolean> {
    savingPolicy.value = true
    clearFeedback()
    try {
      const res = await apiClient.patch<{ access_policy: AccessPolicyWire }>(
        '/admin/settings/access-policy',
        mapAccessPolicyToWire(nextPolicy),
      )
      const mapped = mapAccessPolicyFromWire(res.access_policy)
      policy.value = mapped
      systemStore.setCapabilities(mapped)
      successMessage.value = t('admin.policy.saved')
      return true
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      return false
    } finally {
      savingPolicy.value = false
    }
  }

  /**
   * Queries filtered user accounts from GET /api/v1/admin/users.
   */
  async function fetchUsers(filter: AdminUserFilter = {}): Promise<void> {
    loading.value = true
    errorMessage.value = null
    try {
      const params = new URLSearchParams()
      if (filter.search?.trim()) params.set('search', filter.search.trim())
      if (filter.role) params.set('role', filter.role)
      if (filter.status) params.set('status', filter.status)
      if (filter.limit) params.set('limit', String(filter.limit))
      if (filter.offset) params.set('offset', String(filter.offset))
      const qs = params.toString()
      const path = qs ? `/admin/users?${qs}` : '/admin/users'
      const res = await apiClient.get<{ users: AdminUserItem[]; total: number }>(path)
      users.value = res.users ?? []
      usersTotal.value = res.total ?? users.value.length
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
    } finally {
      loading.value = false
    }
  }

  /**
   * Creates an account manually via POST /api/v1/admin/users.
   */
  async function createUser(input: AdminCreateUserPayload): Promise<boolean> {
    clearFeedback()
    try {
      const res = await apiClient.post<{ user: AdminUserItem }>('/admin/users', input)
      if (res.user) {
        users.value = [res.user, ...users.value]
        usersTotal.value += 1
      }
      return true
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      return false
    }
  }

  /**
   * Updates user role or status via PATCH /api/v1/admin/users/:id.
   */
  async function updateUser(
    id: string,
    patch: { role?: AccountRole; status?: AccountStatus },
  ): Promise<boolean> {
    clearFeedback()
    try {
      const res = await apiClient.patch<{ user: AdminUserItem }>(`/admin/users/${id}`, patch)
      if (res.user) {
        users.value = users.value.map((u) => (u.id === id ? { ...u, ...res.user } : u))
      }
      return true
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      return false
    }
  }

  /**
   * Resets a user's password via POST /api/v1/admin/users/:id/reset-password.
   */
  async function resetUserPassword(id: string, password: string): Promise<boolean> {
    clearFeedback()
    try {
      await apiClient.post(`/admin/users/${id}/reset-password`, { password })
      return true
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      return false
    }
  }

  /**
   * Revokes active refresh/access sessions via DELETE /api/v1/admin/users/:id/sessions.
   */
  async function revokeUserSessions(id: string): Promise<boolean> {
    clearFeedback()
    try {
      await apiClient.delete(`/admin/users/${id}/sessions`)
      return true
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      return false
    }
  }

  /**
   * Loads all categories (including retired) from GET /api/v1/admin/categories.
   */
  async function fetchCategories(): Promise<void> {
    errorMessage.value = null
    try {
      const res = await apiClient.get<{ categories: CategoryItem[] }>('/admin/categories')
      categories.value = res.categories ?? []
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
    }
  }

  /**
   * Creates a category via POST /api/v1/admin/categories.
   */
  async function createCategory(input: AdminCreateCategoryPayload): Promise<boolean> {
    clearFeedback()
    try {
      const res = await apiClient.post<{ category: CategoryItem }>('/admin/categories', input)
      if (res.category) {
        categories.value = [...categories.value, res.category]
      }
      return true
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      return false
    }
  }

  /**
   * Updates category metadata or active flag via PATCH /api/v1/admin/categories/:id.
   */
  async function updateCategory(
    id: string,
    patch: Partial<AdminCreateCategoryPayload>,
  ): Promise<boolean> {
    clearFeedback()
    try {
      const res = await apiClient.patch<{ category: CategoryItem }>(`/admin/categories/${id}`, patch)
      if (res.category) {
        categories.value = categories.value.map((c) => (c.id === id ? res.category : c))
      }
      return true
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      return false
    }
  }

  /**
   * Deletes an unused category via DELETE /api/v1/admin/categories/:id.
   */
  async function deleteCategory(id: string): Promise<boolean> {
    clearFeedback()
    try {
      await apiClient.delete(`/admin/categories/${id}`)
      categories.value = categories.value.filter((c) => c.id !== id)
      return true
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      return false
    }
  }

  /**
   * Fetches latest admin audit events from GET /api/v1/admin/audit-logs.
   */
  async function fetchAuditLogs(limit = 50, offset = 0): Promise<void> {
    errorMessage.value = null
    try {
      const res = await apiClient.get<{ logs: AuditLogItem[] }>(
        `/admin/audit-logs?limit=${limit}&offset=${offset}`,
      )
      auditLogs.value = res.logs ?? []
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
    }
  }

  return {
    policy,
    users,
    usersTotal,
    categories,
    auditLogs,
    loading,
    savingPolicy,
    errorMessage,
    successMessage,
    clearFeedback,
    loadSettings,
    savePolicy,
    fetchUsers,
    createUser,
    updateUser,
    resetUserPassword,
    revokeUserSessions,
    fetchCategories,
    createCategory,
    updateCategory,
    deleteCategory,
    fetchAuditLogs,
  }
})

