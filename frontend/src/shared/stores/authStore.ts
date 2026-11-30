import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { apiClient, formatErrorMessage } from '@/shared/api/client'
import type { AuthUser, SessionRole } from '@/shared/types/api'

interface AuthPayloadWire {
  pendingApproval?: boolean
  accessToken?: string
  user: {
    id: string
    email?: string
    username?: string
    role: SessionRole
    status?: 'active' | 'pending' | 'disabled'
    is_guest?: boolean
    isGuest?: boolean
    guest_name?: string
    guestName?: string
    room_code?: string
    roomCode?: string
    capabilities?: Record<string, boolean>
  }
}

function mapUserFromWire(raw: AuthPayloadWire['user']): AuthUser {
  return {
    id: raw.id,
    email: raw.email,
    username: raw.username,
    role: raw.role,
    status: raw.status,
    isGuest: raw.isGuest ?? raw.is_guest ?? raw.role === 'guest',
    guestName: raw.guestName ?? raw.guest_name,
    roomCode: raw.roomCode ?? raw.room_code,
    capabilities: raw.capabilities ?? {},
  }
}

/**
 * Pinia store managing JWT access tokens, single-flight refresh rotation, and user capabilities.
 */
export const useAuthStore = defineStore('auth', () => {
  const accessToken = ref<string | null>(null)
  const user = ref<AuthUser | null>(null)
  const pendingApproval = ref(false)
  const initialized = ref(false)
  const loading = ref(false)
  const errorMessage = ref<string | null>(null)

  let inFlightRefresh: Promise<string | null> | null = null

  const isAuthenticated = computed(() => Boolean(accessToken.value && user.value))
  const isAdmin = computed(() => Boolean(isAuthenticated.value && user.value?.role === 'admin'))
  const isGuest = computed(() => Boolean(isAuthenticated.value && user.value?.isGuest))

  /**
   * Checks whether the authenticated user holds a specific live capability flag.
   */
  function hasCapability(cap: string): boolean {
    if (!isAuthenticated.value || !user.value) {
      return false
    }
    if (user.value.role === 'admin') {
      return true
    }
    return Boolean(user.value.capabilities[cap])
  }

  /**
   * Executes a single-flight POST /api/v1/auth/refresh call coalescing concurrent callers.
   */
  async function refreshSession(): Promise<string | null> {
    if (inFlightRefresh) {
      return inFlightRefresh
    }

    inFlightRefresh = (async () => {
      try {
        const res = await apiClient.post<AuthPayloadWire>('/auth/refresh', undefined, {
          skipAuthRefresh: true,
        })
        if (!res.accessToken) {
          clearSession()
          return null
        }
        accessToken.value = res.accessToken
        user.value = mapUserFromWire(res.user)
        return res.accessToken
      } catch {
        clearSession()
        return null
      } finally {
        inFlightRefresh = null
      }
    })()

    return inFlightRefresh
  }

  apiClient.configureAuth({
    getAccessToken: () => accessToken.value,
    refreshAccessToken: refreshSession,
  })

  function clearSession(): void {
    accessToken.value = null
    user.value = null
  }

  /**
   * Restores session silently on application startup using the HttpOnly refresh cookie.
   */
  async function initSession(): Promise<void> {
    if (initialized.value) {
      return
    }
    await refreshSession()
    initialized.value = true
  }

  /**
   * Authenticates with email/username and password. Returns true on success.
   */
  async function login(identifier: string, password: string): Promise<boolean> {
    loading.value = true
    errorMessage.value = null
    pendingApproval.value = false
    try {
      const res = await apiClient.post<AuthPayloadWire>(
        '/auth/login',
        { identifier, password },
        { skipAuthRefresh: true },
      )
      accessToken.value = res.accessToken ?? null
      user.value = mapUserFromWire(res.user)
      initialized.value = true
      return true
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      return false
    } finally {
      loading.value = false
    }
  }

  /**
   * Registers a new account, handling both immediate login (`open`) and pending status (`approval`).
   */
  async function register(
    email: string,
    username: string,
    password: string,
  ): Promise<{ ok: boolean; pendingApproval: boolean }> {
    loading.value = true
    errorMessage.value = null
    pendingApproval.value = false
    try {
      const res = await apiClient.post<AuthPayloadWire>(
        '/auth/register',
        { email, username, password },
        { skipAuthRefresh: true },
      )
      if (res.pendingApproval) {
        pendingApproval.value = true
        clearSession()
        return { ok: true, pendingApproval: true }
      }
      accessToken.value = res.accessToken ?? null
      user.value = mapUserFromWire(res.user)
      initialized.value = true
      return { ok: true, pendingApproval: false }
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      return { ok: false, pendingApproval: false }
    } finally {
      loading.value = false
    }
  }

  /**
   * Issues an ephemeral guest session token when allow_guest_join is enabled.
   */
  async function guestJoin(nickname: string, roomCode?: string): Promise<boolean> {
    loading.value = true
    errorMessage.value = null
    try {
      const res = await apiClient.post<AuthPayloadWire>(
        '/auth/guest',
        { nickname, roomCode: roomCode || undefined },
        { skipAuthRefresh: true },
      )
      accessToken.value = res.accessToken ?? null
      user.value = mapUserFromWire(res.user)
      initialized.value = true
      return true
    } catch (err) {
      errorMessage.value = formatErrorMessage(err)
      return false
    } finally {
      loading.value = false
    }
  }

  /**
   * Fetches the authenticated principal and refreshed capabilities from GET /api/v1/auth/me.
   */
  async function fetchMe(): Promise<AuthUser | null> {
    const raw = await apiClient.get<AuthPayloadWire['user']>('/auth/me')
    const mapped = mapUserFromWire({
      ...raw,
      id: (raw as unknown as { user_id?: string }).user_id ?? raw.id,
    })
    user.value = mapped
    return mapped
  }

  /**
   * Revokes the current refresh cookie on the backend and clears client auth state.
   */
  async function logout(): Promise<void> {
    try {
      await apiClient.post('/auth/logout', undefined, { skipAuthRefresh: true })
    } finally {
      clearSession()
      pendingApproval.value = false
      errorMessage.value = null
    }
  }

  return {
    accessToken,
    user,
    pendingApproval,
    initialized,
    loading,
    errorMessage,
    isAuthenticated,
    isAdmin,
    isGuest,
    hasCapability,
    refreshSession,
    initSession,
    login,
    register,
    guestJoin,
    fetchMe,
    logout,
    clearSession,
  }
})

