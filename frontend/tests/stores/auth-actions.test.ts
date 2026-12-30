import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { renderHook } from '@testing-library/react'
import axios from 'axios'
import { useAuthStore, useHasPermission, useHasRole } from '@/stores/auth'
import { clearCsrfTokenCache, getCsrfToken } from '@/lib/csrf'
import { testAdmin, testUser } from '../utils/fixtures'

describe('auth store actions and selectors', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    clearCsrfTokenCache()
    useAuthStore.getState().stopTokenRefreshTimer()
    useAuthStore.setState({
      user: null,
      accessToken: null,
      sessionId: null,
      accessTokenExpiresAt: null,
      refreshTokenExpiresAt: null,
      isAuthenticated: false,
      isHydrated: false,
      isValidating: false,
      isRefreshing: false,
      requiresTwoFactorSetup: false,
      _refreshTimerId: null,
      _refreshPromise: null,
    })
  })

  afterEach(() => {
    useAuthStore.getState().stopTokenRefreshTimer()
    vi.useRealTimers()
  })

  it('logs in, updates user/tokens/2FA requirement, schedules refresh timer, and logs out', async () => {
    vi.useFakeTimers()
    const now = new Date('2026-06-24T12:00:00.000Z').getTime()
    vi.setSystemTime(now)

    const accessExpiry = new Date(now + 10 * 60_000).toISOString()
    const refreshExpiry = new Date(now + 60 * 60_000).toISOString()

    useAuthStore.getState().login(testUser, 'access-1', accessExpiry, refreshExpiry, 'sess-1', true)

    expect(useAuthStore.getState().isAuthenticated).toBe(true)
    expect(useAuthStore.getState().sessionId).toBe('sess-1')
    expect(useAuthStore.getState().requiresTwoFactorSetup).toBe(true)
    expect(useAuthStore.getState()._refreshTimerId).not.toBeNull()

    useAuthStore.getState().clearTwoFactorSetupRequirement()
    expect(useAuthStore.getState().requiresTwoFactorSetup).toBe(false)

    useAuthStore.getState().setUser({ ...testUser, username: 'renamed' })
    expect(useAuthStore.getState().user?.username).toBe('renamed')

    useAuthStore.getState().setTokens('access-2', new Date(now + 20 * 60_000).toISOString())
    expect(useAuthStore.getState().accessToken).toBe('access-2')

    useAuthStore.getState().setHydrated(true)
    expect(useAuthStore.getState().isHydrated).toBe(true)

    vi.spyOn(axios, 'get').mockResolvedValue({ data: { data: { csrfToken: 'csrf-out' } } })
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response('{}', { status: 200 }))

    await useAuthStore.getState().logout()
    expect(fetchSpy).toHaveBeenCalledWith(
      expect.stringContaining('/api/auth/logout'),
      expect.objectContaining({ method: 'POST', credentials: 'include' }),
    )
    expect(useAuthStore.getState().isAuthenticated).toBe(false)
    expect(useAuthStore.getState().accessToken).toBeNull()
    expect(useAuthStore.getState()._refreshTimerId).toBeNull()

    // The next sign-in needs a fresh token, the logout deleted the cookie of the old one
    const tokenRequests = vi.mocked(axios.get).mock.calls.length
    await getCsrfToken()
    expect(vi.mocked(axios.get).mock.calls).toHaveLength(tokenRequests + 1)
  })

  it('renews a session whose stored end is out of date and takes over the new end', async () => {
    vi.spyOn(axios, 'get').mockResolvedValue({ data: { data: { csrfToken: 'csrf-ref' } } })
    const refreshExpiresAt = new Date(Date.now() + 20 * 60_000).toISOString()
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ data: { accessToken: 'renewed', refreshExpiresAt } }), { status: 200 }),
    )
    // Another tab renewed the session, so this tab still holds the old end
    useAuthStore.setState({
      user: testUser,
      accessToken: 'old',
      refreshTokenExpiresAt: Date.now() - 10_000,
      isAuthenticated: true,
    })

    expect(await useAuthStore.getState().refreshAccessToken()).toBe(true)
    expect(useAuthStore.getState().isAuthenticated).toBe(true)
    expect(useAuthStore.getState().refreshTokenExpiresAt).toBe(Date.parse(refreshExpiresAt))
  })

  it('refreshes tokens, joins in-flight refresh, handles expired refresh tokens and failures', async () => {
    vi.spyOn(console, 'log').mockImplementation(() => {})
    vi.spyOn(axios, 'get').mockResolvedValue({ data: { data: { csrfToken: 'csrf-ref' } } })

    // Refresh token that the panel rejects logs out
    useAuthStore.setState({
      user: testUser,
      accessToken: 'old',
      refreshTokenExpiresAt: Date.now() - 10_000,
      isAuthenticated: true,
    })
    const fetchSpy = vi.spyOn(globalThis, 'fetch')
      .mockResolvedValue(new Response('{}', { status: 200 }))
      .mockResolvedValueOnce(new Response('{}', { status: 401 }))
    expect(await useAuthStore.getState().refreshAccessToken()).toBe(false)
    await vi.waitFor(() => {
      expect(useAuthStore.getState().isAuthenticated).toBe(false)
    })

    // Successful concurrent refresh joins single in-flight promise
    let resolveFetch: ((r: Response) => void) | undefined
    fetchSpy.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveFetch = resolve
        }),
    )
    useAuthStore.setState({
      user: testUser,
      accessToken: 'old',
      refreshTokenExpiresAt: Date.now() + 60_000,
      isAuthenticated: true,
    })

    const p1 = useAuthStore.getState().refreshAccessToken()
    const p2 = useAuthStore.getState().refreshAccessToken()
    await vi.waitFor(() => {
      expect(resolveFetch).toBeDefined()
    })
    resolveFetch!(
      new Response(
        JSON.stringify({
          data: {
            accessToken: 'new-access',
            expiresAt: new Date(Date.now() + 15 * 60_000).toISOString(),
          },
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    )

    const [r1, r2] = await Promise.all([p1, p2])
    expect(r1).toBe(true)
    expect(r2).toBe(true)
    expect(useAuthStore.getState().accessToken).toBe('new-access')

    // Non-401 server error returns false without clearing auth
    fetchSpy.mockResolvedValueOnce(new Response('{}', { status: 503 }))
    expect(await useAuthStore.getState().refreshAccessToken()).toBe(false)
    expect(useAuthStore.getState().isAuthenticated).toBe(true)

    // Network failure returns false without clearing auth
    fetchSpy.mockRejectedValueOnce(new Error('offline'))
    expect(await useAuthStore.getState().refreshAccessToken()).toBe(false)
    expect(useAuthStore.getState().isAuthenticated).toBe(true)
  })

  it('triggers immediate refresh when token expiry is within the refresh margin', async () => {
    vi.spyOn(axios, 'get').mockResolvedValue({ data: { data: { csrfToken: 'csrf-now' } } })
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          data: {
            accessToken: 'soon-refreshed',
            expiresAt: new Date(Date.now() + 15 * 60_000).toISOString(),
          },
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    )

    useAuthStore.getState().login(
      testUser,
      'expiring-soon',
      new Date(Date.now() + 10_000).toISOString(),
      new Date(Date.now() + 60 * 60_000).toISOString(),
    )

    await vi.waitFor(() => {
      expect(useAuthStore.getState().accessToken).toBe('soon-refreshed')
    })
    expect(fetchSpy).toHaveBeenCalled()
  })

  it('evaluates useHasPermission and useHasRole selector hooks', () => {
    expect(renderHook(() => useHasPermission('servers.read')).result.current).toBe(false)
    expect(renderHook(() => useHasRole('admin')).result.current).toBe(false)

    useAuthStore.setState({ user: testUser })
    expect(renderHook(() => useHasPermission('servers.read')).result.current).toBe(true)
    expect(renderHook(() => useHasPermission('nodes.delete')).result.current).toBe(false)
    expect(renderHook(() => useHasRole('user')).result.current).toBe(true)

    useAuthStore.setState({ user: testAdmin })
    expect(renderHook(() => useHasPermission('anything.at.all')).result.current).toBe(true)
    expect(renderHook(() => useHasRole('admin')).result.current).toBe(true)
  })
})
