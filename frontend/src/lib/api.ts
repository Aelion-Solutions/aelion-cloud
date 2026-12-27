import axios, { type AxiosError, type InternalAxiosRequestConfig } from 'axios'
import type { ApiResponse } from '@aelion/shared'
import { useAuthStore } from '@/stores/auth'
import { useConnectionStore } from '@/stores/connection'
import { useClientHealthStore } from '@/stores/client-health'
import { toast } from 'sonner'
import { config } from '@/config'
import { clearCsrfTokenCache, getCsrfToken } from '@/lib/csrf'
import { applyDebugSourceHeader } from '@/lib/debug-request-source'

export const api = axios.create({
  baseURL: config.api.baseUrl,
  headers: {
    'Content-Type': 'application/json',
  },
  timeout: config.api.timeout,
  withCredentials: true, // Include httpOnly cookies in requests
})

type RequestConfigWithMeta = InternalAxiosRequestConfig & {
  _retry?: boolean
  _startTime?: number
}

type ApiRequestError = AxiosError<ApiResponse<unknown>> & {
  config?: RequestConfigWithMeta
  isHandled?: boolean
}

function parsePositiveSeconds(value: unknown): number | null {
  if (typeof value === 'number' && Number.isFinite(value) && value > 0) {
    return Math.ceil(value)
  }
  if (typeof value === 'string') {
    const trimmed = value.trim()
    if (!trimmed) return null
    const asNumber = Number(trimmed)
    if (Number.isFinite(asNumber) && asNumber > 0) {
      return Math.ceil(asNumber)
    }
    const asDateMs = Date.parse(trimmed)
    if (!Number.isNaN(asDateMs)) {
      const diffSec = Math.ceil((asDateMs - Date.now()) / 1000)
      if (diffSec > 0) return diffSec
    }
  }
  return null
}

function readRetryAfterHeader(headers: unknown): unknown {
  if (!headers || typeof headers !== 'object') return undefined
  if ('get' in headers && typeof (headers as { get?: unknown }).get === 'function') {
    return (headers as { get: (name: string) => unknown }).get('retry-after')
  }
  for (const [key, value] of Object.entries(headers as Record<string, unknown>)) {
    if (key.toLowerCase() === 'retry-after') {
      return value
    }
  }
  return undefined
}

function getRetryAfterSeconds(error: ApiRequestError): number {
  const fromHeader = parsePositiveSeconds(readRetryAfterHeader(error.response?.headers))
  if (fromHeader !== null) {
    return fromHeader
  }

  const errorPayload = error.response?.data?.error as
    | { retryAfter?: unknown; details?: unknown }
    | undefined

  const fromTopLevel = parsePositiveSeconds(errorPayload?.retryAfter)
  if (fromTopLevel !== null) {
    return fromTopLevel
  }

  const details = errorPayload?.details
  if (details && typeof details === 'object' && 'retryAfter' in details) {
    const fromDetails = parsePositiveSeconds((details as { retryAfter?: unknown }).retryAfter)
    if (fromDetails !== null) {
      return fromDetails
    }
  }

  return 60
}

// Track if we're currently refreshing to prevent multiple refresh attempts
let isRefreshing = false
let failedQueue: Array<{
  resolve: (token: string) => void
  reject: (error: unknown) => void
}> = []

const processQueue = (error: unknown, token: string | null = null) => {
  failedQueue.forEach((prom) => {
    if (error) {
      prom.reject(error)
    } else {
      prom.resolve(token!)
    }
  })
  failedQueue = []
}

// Request interceptor to add auth token and track timing
api.interceptors.request.use(async (config) => {
  const token = useAuthStore.getState().accessToken
  applyDebugSourceHeader(config.headers)

  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }

  const method = config.method?.toUpperCase()
  const requestUrl = config.url || ''
  const needsCsrfToken = !!method
    && ['POST', 'PUT', 'PATCH', 'DELETE'].includes(method)
    && requestUrl.includes('/api/auth/')
    && !requestUrl.includes('/api/auth/csrf-token')

  if (needsCsrfToken && !config.headers['X-CSRF-Token']) {
    config.headers['X-CSRF-Token'] = await getCsrfToken()
  }

  // Let the browser set multipart boundary - never force Content-Type on FormData
  if (config.data instanceof FormData) {
    delete config.headers['Content-Type']
  }

  // Track request start time for duration measurement
  const requestConfig = config as RequestConfigWithMeta
  requestConfig._startTime = Date.now()
  return requestConfig
})

// Response interceptor for token refresh
api.interceptors.response.use(
  (response) => {
    // Record successful connection
    useConnectionStore.getState().recordSuccess()
    return response
  },
  async (error: ApiRequestError) => {
    const originalRequest = error.config

    // Handle network errors (no response) - don't spam console
    if (!error.response) {
      useConnectionStore.getState().recordFailure()
      
      useClientHealthStore.getState().trackNetworkError({
        endpoint: originalRequest?.url,
        errorMessage: error.message || 'Network error',
        duration: originalRequest?._startTime ? Date.now() - originalRequest._startTime : undefined,
      })
      
      // Only show toast for timeout, not for general network errors (handled by connection status)
      if (error.code === 'ECONNABORTED') {
        toast.error('Request timed out. Server may be slow or unreachable.')
      }
      // Suppress console logging for expected network errors
      error.isHandled = true
      return Promise.reject(error)
    }
    
    // Server responded - connection is working
    useConnectionStore.getState().recordSuccess()
    
    const statusCode = error.response?.status
    
    if (statusCode >= 500) {
      useClientHealthStore.getState().trackError({
        statusCode,
        endpoint: originalRequest?.url,
        errorCode: error.response?.data?.error?.code,
        errorMessage: error.response?.data?.error?.message || error.message,
        duration: originalRequest?._startTime ? Date.now() - originalRequest._startTime : undefined,
      })
    } else if (statusCode === 429 || statusCode === 403) {
      useClientHealthStore.getState().trackWarning({
        statusCode,
        endpoint: originalRequest?.url,
        errorCode: error.response?.data?.error?.code,
        errorMessage: error.response?.data?.error?.message,
      })
    }

    // Handle rate limiting
    if (error.response?.status === 429) {
      const retryAfter = getRetryAfterSeconds(error)
      toast.error(`Rate limited. Please wait ${retryAfter} seconds.`)
      error.isHandled = true
      return Promise.reject(error)
    }
    
    // Handle 403 Forbidden - user doesn't have permission
    if (error.response?.status === 403) {
      // Don't show toast for GET requests - pages handle these with ForbiddenState component
      // Only show toast for mutation attempts (POST, PUT, DELETE, PATCH)
      const method = originalRequest?.method?.toUpperCase()
      if (method && method !== 'GET') {
        const errorData = error.response?.data?.error
        toast.error(errorData?.message || 'You don\'t have permission to perform this action')
      }
      // Always reject so client health tracking picks it up
      return Promise.reject(error)
    }

    // Handle 401 - try to refresh token
    if (error.response?.status === 401 && originalRequest && !originalRequest._retry) {
      // Don't try to refresh for auth endpoints (except /me)
      if (originalRequest.url?.includes('/auth/') && !originalRequest.url?.includes('/auth/me')) {
        return Promise.reject(error)
      }

      if (isRefreshing) {
        // If already refreshing, queue this request
        return new Promise((resolve, reject) => {
          failedQueue.push({ resolve, reject })
        })
          .then((token) => {
            originalRequest.headers.Authorization = `Bearer ${token}`
            return api(originalRequest)
          })
          .catch((err) => Promise.reject(err))
      }

      originalRequest._retry = true
      isRefreshing = true

      // Refresh token is in httpOnly cookie - unify with useAuthStore single-flight refresh
      const store = useAuthStore.getState()
      const wasAuthenticated = store.isAuthenticated
      const refreshTokenExpiresAt = store.refreshTokenExpiresAt

      if (!refreshTokenExpiresAt || Date.now() > refreshTokenExpiresAt) {
        processQueue(error, null)
        isRefreshing = false
        handleSessionExpired(wasAuthenticated)
        return Promise.reject(error)
      }

      try {
        const refreshed = await store.refreshAccessToken()
        const accessToken = useAuthStore.getState().accessToken

        if (!refreshed || !accessToken) {
          processQueue(error, null)
          handleSessionExpired(wasAuthenticated)
          return Promise.reject(error)
        }

        processQueue(null, accessToken)

        originalRequest.headers.Authorization = `Bearer ${accessToken}`
        return api(originalRequest)
      } catch (refreshError: unknown) {
        processQueue(refreshError, null)
        handleSessionExpired(wasAuthenticated)
        return Promise.reject(refreshError)
      } finally {
        isRefreshing = false
      }
    }

    return Promise.reject(error)
  }
)

export function getApiErrorMessage(error: unknown, fallback: string): string {
  if (axios.isAxiosError<ApiResponse<unknown>>(error)) {
    if (!error.response) {
      if (error.code === 'ECONNABORTED') {
        return 'Request timed out. The server took too long to respond - please try again.'
      }
      return 'Could not reach the server. Check your connection and try again.'
    }
    return error.response?.data?.error?.message || error.message || fallback
  }

  if (error instanceof Error) {
    return error.message || fallback
  }

  return fallback
}

function handleSessionExpired(wasAuthenticated = false) {
  clearCsrfTokenCache()
  const store = useAuthStore.getState()
  if (store.isAuthenticated || wasAuthenticated) {
    toast.error('Your session has expired. Please log in again.')
    // logout() clears localStorage synchronously before its best-effort network call
    void store.logout()
    // Force redirect to login with current path
    if (typeof window !== 'undefined') {
      const currentPath = window.location.pathname
      const redirectUrl = currentPath !== '/login' && currentPath !== '/'
        ? `/login?redirect=${encodeURIComponent(currentPath)}&reason=session_expired`
        : '/login?reason=session_expired'
      window.location.href = redirectUrl
    }
  }
}

// Helper to redirect to error pages
export function redirectToError(
  type: 'forbidden' | 'unauthorized' | 'not-found' | 'bad-request' | 'server-error',
  options?: {
    path?: string
    message?: string
    details?: string
    role?: string
    permission?: string
    code?: string
    id?: string
    resourceType?: string
  }
) {
  if (typeof window === 'undefined') return
  
  const params = new URLSearchParams()
  if (options?.path) params.set('path', options.path)
  if (options?.message) params.set('message', options.message)
  if (options?.details) params.set('details', options.details)
  if (options?.role) params.set('role', options.role)
  if (options?.permission) params.set('permission', options.permission)
  if (options?.code) params.set('code', options.code)
  if (options?.id) params.set('id', options.id)
  if (options?.resourceType) params.set('type', options.resourceType)
  
  const queryString = params.toString()
  window.location.href = `/error/${type}${queryString ? `?${queryString}` : ''}`
}

// Snapshot API Helpers
export const snapshotApi = {
  getSettings: (serverId: string) =>
    api.get(`/api/servers/${serverId}/backups/settings`),

  updateSettings: (serverId: string, data: unknown) =>
    api.put(`/api/servers/${serverId}/backups/settings`, data),

  getSnapshots: (serverId: string) =>
    api.get(`/api/servers/${serverId}/backups`),

  createSnapshot: (serverId: string, data?: unknown) =>
    api.post(`/api/servers/${serverId}/backups`, data || {}),

  deleteSnapshot: (serverId: string, snapshotId: string) =>
    api.delete(`/api/servers/${serverId}/backups/${snapshotId}`),

  getSnapshotStats: (serverId: string) =>
    api.get(`/api/servers/${serverId}/backups/stats`),

  restoreSnapshot: (serverId: string, snapshotId: string, data: unknown) =>
    api.post(`/api/servers/${serverId}/backups/${snapshotId}/restore`, data),
}
