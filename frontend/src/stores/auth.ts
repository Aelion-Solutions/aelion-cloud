import { isAxiosError } from 'axios'
import { toast } from 'sonner'
import { create } from 'zustand'
import { persist, createJSONStorage } from 'zustand/middleware'
import { config } from '@/config'
import { buildApiUrl } from '@/lib/api-url'
import { clearCsrfTokenCache, getCsrfToken } from '@/lib/csrf'
import { mergeDebugHeaders } from '@/lib/debug-request-source'
import { getRetryAfterSeconds, hasRetryAfter } from '@/lib/retry-after'

/**
 * Authentication Store
 * 
 * SECURITY IMPLEMENTATION:
 * - Access tokens are stored in memory/sessionStorage (short-lived, 15min)
 * - Refresh tokens are stored in httpOnly cookies by the backend (XSS-protected)
 * - CSRF tokens are required for cookie-authenticated auth routes
 * - All auth requests use credentials: 'include' for cookie transmission
 */

interface User {
  id: string
  username: string
  email: string
  firstName?: string | null
  lastName?: string | null
  avatarUrl?: string | null
  role: string
  roleDetails?: {
    id: string
    slug: string
    name: string
    color?: string | null
    hierarchy?: number | null
  } | null
  permissions: string[]
  twoFactorEnabled?: boolean
  twoFactorVerifiedAt?: string | null
}

interface AuthState {
  user: User | null
  accessToken: string | null
  // refreshToken is no longer stored client-side - it's in an httpOnly cookie
  sessionId: string | null // Current session ID
  accessTokenExpiresAt: number | null // Unix timestamp in ms
  refreshTokenExpiresAt: number | null // Unix timestamp in ms
  isAuthenticated: boolean
  isHydrated: boolean
  isValidating: boolean
  isRefreshing: boolean
  refreshDeferred: boolean // True if the last refresh ended without a verdict on the session (rate limited, network or server error)
  requiresTwoFactorSetup: boolean // True if 2FA is enforced but user hasn't set it up
  
  // Actions
  login: (
    user: User,
    accessToken: string,
    expiresAt?: string,
    refreshExpiresAt?: string,
    sessionId?: string,
    requiresTwoFactorSetup?: boolean
  ) => void
  logout: () => Promise<void>
  setTokens: (accessToken: string, expiresAt?: string) => void
  setUser: (user: User) => void
  setHydrated: (hydrated: boolean) => void
  clearTwoFactorSetupRequirement: () => void
  validateSession: () => Promise<boolean>
  refreshAccessToken: () => Promise<boolean>
  startTokenRefreshTimer: () => void
  stopTokenRefreshTimer: () => void
  
  // Internal
  _refreshTimerId: ReturnType<typeof setTimeout> | null
  _refreshPromise: Promise<boolean> | null
}

interface AuthEnvelope<T> {
  data?: T
}

// Refresh the token 1 minute before it expires
const TOKEN_REFRESH_MARGIN_MS = 60 * 1000

const MAX_REFRESH_ATTEMPTS = 3
const MAX_REFRESH_WAIT_SECONDS = 60
const REFRESH_RETRY_JITTER_MS = 3_000

// The rate limiter answers before the panel looks at the session, with a 429, or
// a 503 with Retry-After when Redis is down. Neither means the session is invalid.
function isRateLimited(status: number | undefined, headers: unknown): boolean {
  return status === 429 || (status === 503 && hasRetryAfter(headers))
}

// Refresh tokens are single use, and the panel revokes the session when one is
// sent twice. Tabs share the cookie, so only one of them may refresh at a time.
// Web Locks need HTTPS or localhost; elsewhere the retry jitter has to do.
async function withRefreshLock(request: () => Promise<Response>): Promise<Response> {
  if (typeof navigator === 'undefined' || !navigator.locks) return request()
  return await navigator.locks.request('aelion-auth-refresh', request)
}

type RefreshOutcome =
  | { kind: 'refreshed' | 'rejected' | 'unknown' }
  | { kind: 'deferred'; retryAfterSeconds: number }

function deferredOutcome(headers: unknown): RefreshOutcome {
  return {
    kind: 'deferred',
    retryAfterSeconds: Math.min(getRetryAfterSeconds(headers), MAX_REFRESH_WAIT_SECONDS),
  }
}

function parseExpiresAt(expiresAt: string | undefined): number | null {
  if (!expiresAt) return null
  const date = new Date(expiresAt)
  return Number.isNaN(date.getTime()) ? null : date.getTime()
}

async function parseAuthResponse<T>(response: Response): Promise<T> {
  const payload = await response.json() as AuthEnvelope<T>

  if (!payload.data) {
    throw new Error('Authentication response did not include a data payload')
  }

  return payload.data
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set, get) => ({
      user: null,
      accessToken: null,
      sessionId: null,
      accessTokenExpiresAt: null,
      refreshTokenExpiresAt: null,
      isAuthenticated: false,
      isHydrated: false,
      isValidating: false,
      isRefreshing: false,
      refreshDeferred: false,
      requiresTwoFactorSetup: false,
      _refreshTimerId: null,
      _refreshPromise: null,

      login: (user, accessToken, expiresAt, refreshExpiresAt, sessionId, requiresTwoFactorSetup) => {
        set({
          user,
          accessToken,
          sessionId: sessionId || null,
          accessTokenExpiresAt: parseExpiresAt(expiresAt),
          refreshTokenExpiresAt: parseExpiresAt(refreshExpiresAt),
          isAuthenticated: true,
          requiresTwoFactorSetup: requiresTwoFactorSetup || false,
        })
        
        get().startTokenRefreshTimer()
      },

      logout: async () => {
        const { accessToken, stopTokenRefreshTimer } = get()

        stopTokenRefreshTimer()
        clearCsrfTokenCache()

        // Clear local auth state & persisted storage synchronously before any async
        // network call or page navigation so a redirect cannot abort storage cleanup.
        set({
          user: null,
          accessToken: null,
          sessionId: null,
          accessTokenExpiresAt: null,
          refreshTokenExpiresAt: null,
          isAuthenticated: false,
          requiresTwoFactorSetup: false,
        })

        try {
          const csrfToken = await getCsrfToken()
          const headers: Record<string, string> = {
            'Content-Type': 'application/json',
            'X-CSRF-Token': csrfToken,
          }
          if (accessToken) {
            headers.Authorization = `Bearer ${accessToken}`
          }
          await fetch(buildApiUrl('/api/auth/logout'), {
            method: 'POST',
            headers: mergeDebugHeaders(headers, 'auth-store-logout'),
            credentials: 'include', // Include httpOnly cookie
            keepalive: true,
          })
        } catch {
          // Ignore logout errors
        } finally {
          // The panel deleted the cookie that belongs to this token.
          clearCsrfTokenCache()
        }
      },

      setTokens: (accessToken, expiresAt) => {
        set({ 
          accessToken,
          accessTokenExpiresAt: parseExpiresAt(expiresAt),
        })
        
        // Restart refresh timer with new expiry
        get().startTokenRefreshTimer()
      },

      setUser: (user) => {
        set({ user })
      },

      clearTwoFactorSetupRequirement: () => {
        set({ requiresTwoFactorSetup: false })
      },

      setHydrated: (hydrated) => {
        set({ isHydrated: hydrated })
        
        // When rehydrated, start the refresh timer if authenticated
        if (hydrated && get().isAuthenticated) {
          get().startTokenRefreshTimer()
        }
      },

      // Proactively refresh the access token before it expires
      // Refresh token is stored in httpOnly cookie, sent automatically
      refreshAccessToken: async () => {
        const { isRefreshing, _refreshPromise } = get()

        // Join the in-flight refresh instead of spuriously failing
        if (isRefreshing && _refreshPromise) return _refreshPromise

        // Always ask the panel: another tab may have renewed the session, so the
        // expiry stored in this one can be out of date.
        const attemptRefresh = async (): Promise<RefreshOutcome> => {
          try {
            const csrfToken = await getCsrfToken()
            // Refresh token is in httpOnly cookie, sent automatically with credentials: 'include'
            const response = await withRefreshLock(() => fetch(buildApiUrl('/api/auth/refresh'), {
              method: 'POST',
              headers: mergeDebugHeaders({
                'Content-Type': 'application/json',
                'X-CSRF-Token': csrfToken,
              }, 'auth-store-refresh'),
              credentials: 'include', // Include httpOnly cookie
            }))

            if (response.ok) {
              const data = await parseAuthResponse<{
                accessToken: string
                expiresAt?: string
                refreshExpiresAt?: string
              }>(response)
              const { accessToken, expiresAt, refreshExpiresAt } = data

              set({
                accessToken,
                accessTokenExpiresAt: parseExpiresAt(expiresAt),
                refreshTokenExpiresAt: parseExpiresAt(refreshExpiresAt) ?? get().refreshTokenExpiresAt,
              })

              // Schedule next refresh
              get().startTokenRefreshTimer()

              return { kind: 'refreshed' }
            }

            if (isRateLimited(response.status, response.headers)) {
              return deferredOutcome(response.headers)
            }

            // Refresh failed - token might be revoked
            console.log('Token refresh failed:', response.status)

            if (response.status === 401 || response.status === 400) {
              // Token is invalid, or the cookie is gone (400), log out
              void get().logout()
              return { kind: 'rejected' }
            }

            // The CSRF token may be out of date, so fetch a new one next time
            if (response.status === 403) clearCsrfTokenCache()

            return { kind: 'unknown' }
          } catch (error) {
            // Fetching the CSRF token is rate limited too
            if (isAxiosError(error) && isRateLimited(error.response?.status, error.response?.headers)) {
              return deferredOutcome(error.response?.headers)
            }
            if (config.dev.debug) {
              console.debug('Token refresh error:', error)
            }
            // Don't logout on network errors - might be temporary
            return { kind: 'unknown' }
          }
        }

        const promise = (async () => {
          const initialToken = get().accessToken

          for (let attempt = 1; ; attempt++) {
            const outcome = await attemptRefresh()
            if (outcome.kind !== 'deferred') {
              // Cleared only here: callers of the previous refresh may still read it
              set({ refreshDeferred: outcome.kind === 'unknown' })
              return outcome.kind === 'refreshed'
            }
            if (attempt === MAX_REFRESH_ATTEMPTS) {
              set({ refreshDeferred: true })
              return false
            }

            const { accessTokenExpiresAt } = get()
            if (accessTokenExpiresAt && accessTokenExpiresAt <= Date.now()) {
              toast.info(
                `The panel is busy. Reconnecting in ${outcome.retryAfterSeconds} seconds.`,
                { id: 'auth-refresh-deferred' },
              )
            }
            const waitMs = outcome.retryAfterSeconds * 1000 + Math.random() * REFRESH_RETRY_JITTER_MS
            await new Promise((resolve) => setTimeout(resolve, waitMs))

            // Logged out while waiting. Not a verdict on the session either, so
            // callers must not report it as expired.
            if (!get().isAuthenticated) {
              set({ refreshDeferred: true })
              return false
            }
            // Logged in again while waiting
            if (get().accessToken !== initialToken) return true
          }
        })()

        set({ isRefreshing: true, _refreshPromise: promise })
        try {
          return await promise
        } finally {
          set({ isRefreshing: false, _refreshPromise: null })
        }
      },

      startTokenRefreshTimer: () => {
        const state = get()
        
        if (state._refreshTimerId) {
          clearTimeout(state._refreshTimerId)
        }
        
        const { accessTokenExpiresAt, isAuthenticated, refreshTokenExpiresAt } = state
        
        // Don't start timer if not authenticated or no access token expiry
        if (!isAuthenticated || !accessTokenExpiresAt) {
          return
        }
        
        // Calculate when to refresh (1 minute before expiry)
        const now = Date.now()
        const refreshAt = accessTokenExpiresAt - TOKEN_REFRESH_MARGIN_MS
        const delay = refreshAt - now
        
        if (delay <= 0) {
          // Token already needs refresh, do it now
          void state.refreshAccessToken()
          return
        }
        
        // Schedule refresh (clamp to 32-bit signed int max to avoid immediate timer overflow)
        const clampedDelay = Math.min(delay, 2_147_483_647)
        const timerId = setTimeout(() => {
          if (get().isAuthenticated) {
            void get().refreshAccessToken()
          }
        }, clampedDelay)
        
        set({ _refreshTimerId: timerId })
        
        if (config.dev.debug) {
          const minutes = Math.round(delay / 60000)
          console.log(`Token refresh scheduled in ${minutes} minutes`)
        }
      },

      stopTokenRefreshTimer: () => {
        const { _refreshTimerId } = get()
        if (_refreshTimerId) {
          clearTimeout(_refreshTimerId)
          set({ _refreshTimerId: null })
        }
      },

      // Validate current session and refresh tokens if needed
      validateSession: async () => {
        const { accessToken, isAuthenticated } = get()
        
        if (!accessToken || !isAuthenticated) {
          set({ isValidating: false })
          return false
        }

        set({ isValidating: true })

        const fetchCurrentUser = async (token: string | null) => {
          if (!token) {
            return null
          }

          return fetch(buildApiUrl('/api/auth/me'), {
            headers: mergeDebugHeaders({
              Authorization: `Bearer ${token}`,
            }, 'auth-store-session'),
          })
        }

        const invalidate = () => {
          set({
            user: null,
            accessToken: null,
            sessionId: null,
            accessTokenExpiresAt: null,
            refreshTokenExpiresAt: null,
            isAuthenticated: false,
            isValidating: false,
          })
        }

        try {
          let response = await fetchCurrentUser(get().accessToken)

          if (response && !response.ok && response.status === 401) {
            const refreshed = await get().refreshAccessToken()
            if (refreshed) {
              response = await fetchCurrentUser(get().accessToken)
            }
          }

          if (response?.ok) {
            const data = await parseAuthResponse<User>(response)
            set({
              user: data,
              isValidating: false,
            })

            get().startTokenRefreshTimer()

            return true
          }

          // Only a 401 rejects the session. Keep it on a rate limit or server error,
          // and when the refresh got no verdict; the next 401 starts a new refresh.
          const rejected = !response || response.status === 401
          if (!rejected || get().refreshDeferred) {
            set({ isValidating: false })
            if (!rejected) get().startTokenRefreshTimer()
            return false
          }

          invalidate()
          return false
        } catch (error) {
          // The panel did not answer, or the page was left while it did
          console.error('Session validation error:', error)
          set({ isValidating: false })
          get().startTokenRefreshTimer()
          return false
        }
      },
    }),
    {
      name: 'aelion-auth',
      storage: createJSONStorage(() => localStorage),
      partialize: (state) => ({
        // Only persist these fields - refresh token is in httpOnly cookie
        user: state.user,
        accessToken: state.accessToken,
        sessionId: state.sessionId,
        accessTokenExpiresAt: state.accessTokenExpiresAt,
        refreshTokenExpiresAt: state.refreshTokenExpiresAt,
        isAuthenticated: state.isAuthenticated,
      }),
      onRehydrateStorage: () => (state) => {
        // Called when store is rehydrated from storage
        state?.setHydrated(true)
      },
    }
  )
)

// Helper hook to check if user has a specific permission
export function useHasPermission(permission: string): boolean {
  const user = useAuthStore((state) => state.user)
  if (!user) return false
  if (user.role === 'admin') return true // Admin has all permissions
  return user.permissions?.includes(permission) ?? false
}

// Helper hook to check if user has a specific role
export function useHasRole(role: string): boolean {
  const user = useAuthStore((state) => state.user)
  return user?.role === role
}
