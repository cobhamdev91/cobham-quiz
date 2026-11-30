import { t } from '@/shared/i18n/vi'

/**
 * Structured HTTP error parsed from backend `{ error: { code, params } }` responses.
 */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly params?: Record<string, unknown>

  constructor(status: number, code: string, params?: Record<string, unknown>) {
    super(t(code, params))
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.params = params
  }
}

/**
 * Formats an unknown thrown error into localized Vietnamese user-facing copy.
 */
export function formatErrorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    return t(err.code, err.params)
  }
  if (err instanceof Error && err.message) {
    return t(err.message)
  }
  return t('ERR_INTERNAL')
}

export interface RequestOptions {
  method?: string
  body?: unknown
  skipAuthRefresh?: boolean
  headers?: Record<string, string>
}

interface AuthBridge {
  getAccessToken: () => string | null
  refreshAccessToken: () => Promise<string | null>
}

const NON_REFRESHABLE_PATHS = new Set(['/auth/login', '/auth/register', '/auth/refresh', '/auth/guest'])

/**
 * Shared same-origin HTTP client talking exclusively to relative `/api/v1/*` routes.
 */
class ApiClient {
  private bridge: AuthBridge | null = null

  /**
   * Registers the auth store callbacks used to attach Bearer tokens and coalesce 401 refreshes.
   */
  configureAuth(bridge: AuthBridge): void {
    this.bridge = bridge
  }

  /**
   * Issues a GET request against `/api/v1{path}`.
   */
  get<T>(path: string, options?: Omit<RequestOptions, 'method' | 'body'>): Promise<T> {
    return this.request<T>(path, { ...options, method: 'GET' })
  }

  /**
   * Issues a POST request against `/api/v1{path}`.
   */
  post<T>(path: string, body?: unknown, options?: Omit<RequestOptions, 'method' | 'body'>): Promise<T> {
    return this.request<T>(path, { ...options, method: 'POST', body })
  }

  /**
   * Issues a PATCH request against `/api/v1{path}`.
   */
  patch<T>(path: string, body?: unknown, options?: Omit<RequestOptions, 'method' | 'body'>): Promise<T> {
    return this.request<T>(path, { ...options, method: 'PATCH', body })
  }

  /**
   * Issues a DELETE request against `/api/v1{path}`.
   */
  delete<T>(path: string, options?: Omit<RequestOptions, 'method' | 'body'>): Promise<T> {
    return this.request<T>(path, { ...options, method: 'DELETE' })
  }

  /**
   * Executes a JSON fetch call with single-flight 401 token refresh retry.
   */
  async request<T>(path: string, options: RequestOptions = {}, hasRetried = false): Promise<T> {
    const normalizedPath = path.startsWith('/') ? path : `/${path}`
    const url = normalizedPath.startsWith('/api/v1') ? normalizedPath : `/api/v1${normalizedPath}`

    const headers = new Headers(options.headers)
    if (options.body !== undefined && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json')
    }

    const token = this.bridge?.getAccessToken()
    if (token && !headers.has('Authorization')) {
      headers.set('Authorization', `Bearer ${token}`)
    }

    const res = await fetch(url, {
      method: options.method ?? 'GET',
      credentials: 'include',
      headers,
      body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
    })

    if (
      res.status === 401 &&
      !hasRetried &&
      !options.skipAuthRefresh &&
      !NON_REFRESHABLE_PATHS.has(normalizedPath) &&
      this.bridge
    ) {
      const freshToken = await this.bridge.refreshAccessToken()
      if (freshToken) {
        return this.request<T>(path, options, true)
      }
    }

    if (!res.ok) {
      let code = 'ERR_INTERNAL'
      let params: Record<string, unknown> | undefined
      try {
        const errBody = (await res.json()) as { error?: { code?: string; params?: Record<string, unknown> } }
        if (errBody?.error?.code) {
          code = errBody.error.code
          params = errBody.error.params
        }
      } catch {
        // Response body is not JSON; retain fallback code
      }
      throw new ApiError(res.status, code, params)
    }

    if (res.status === 204) {
      return undefined as T
    }

    const text = await res.text()
    if (!text) {
      return undefined as T
    }
    return JSON.parse(text) as T
  }
}

/**
 * Singleton relative-URL API client instance used across Pinia stores.
 */
export const apiClient = new ApiClient()

