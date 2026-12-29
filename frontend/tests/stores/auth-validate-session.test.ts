import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('@/lib/api-url', () => ({
  buildApiUrl: (path: string) => path,
}))

vi.mock('@/lib/csrf', () => ({
  getCsrfToken: vi.fn().mockResolvedValue('test-csrf-token'),
  clearCsrfTokenCache: vi.fn(),
}))

const testUser = {
  id: '1',
  username: 'admin',
  email: 'admin@example.com',
  role: 'admin',
  permissions: [],
}

describe('auth store validateSession', () => {
  let fetchMock: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.clearAllMocks()
    vi.resetModules()
    fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  async function primeAuthenticatedState() {
    const { useAuthStore } = await import('@/stores/auth')
    useAuthStore.setState({
      user: testUser,
      accessToken: 'stale-token',
      isAuthenticated: true,
      accessTokenExpiresAt: Date.now() + 60_000,
      refreshTokenExpiresAt: Date.now() + 60_000,
    })
    return useAuthStore
  }

  it('keeps the session when the panel does not answer', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))
    const useAuthStore = await primeAuthenticatedState()

    expect(await useAuthStore.getState().validateSession()).toBe(false)
    expect(useAuthStore.getState().isAuthenticated).toBe(true)
    expect(useAuthStore.getState().accessToken).toBe('stale-token')
    expect(useAuthStore.getState().isValidating).toBe(false)
    useAuthStore.getState().stopTokenRefreshTimer()
  })

  it('keeps the session on a server error', async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 500 }))
    const useAuthStore = await primeAuthenticatedState()

    expect(await useAuthStore.getState().validateSession()).toBe(false)
    expect(useAuthStore.getState().isAuthenticated).toBe(true)
    expect(useAuthStore.getState().isValidating).toBe(false)
    useAuthStore.getState().stopTokenRefreshTimer()
  })

  it.each([
    ['is lost on the way', () => { throw new TypeError('Failed to fetch') }, 0],
    ['fails on the panel', () => new Response(null, { status: 500 }), 0],
    ['is refused for its CSRF token', () => new Response(null, { status: 403 }), 1],
  ])('keeps the session when the refresh %s, and logs out once it is rejected', async (_name, refresh, csrfResets) => {
    vi.spyOn(console, 'log').mockImplementation(() => {})
    let answerRefresh: () => Response = refresh
    fetchMock.mockImplementation(async (url: string) =>
      url === '/api/auth/refresh' ? answerRefresh() : new Response(null, { status: 401 }))
    const { clearCsrfTokenCache } = await import('@/lib/csrf')
    const useAuthStore = await primeAuthenticatedState()

    expect(await useAuthStore.getState().validateSession()).toBe(false)
    expect(useAuthStore.getState().isAuthenticated).toBe(true)
    expect(useAuthStore.getState().refreshDeferred).toBe(true)
    expect(clearCsrfTokenCache).toHaveBeenCalledTimes(csrfResets)

    answerRefresh = () => new Response(null, { status: 401 })
    expect(await useAuthStore.getState().validateSession()).toBe(false)
    expect(useAuthStore.getState().isAuthenticated).toBe(false)
    expect(useAuthStore.getState().refreshDeferred).toBe(false)
  })

  it('logs out on an explicit 401', async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 401 }))
    const useAuthStore = await primeAuthenticatedState()

    const result = await useAuthStore.getState().validateSession()

    expect(result).toBe(false)
    expect(useAuthStore.getState().isAuthenticated).toBe(false)
  })

  it('keeps the session and refreshes the user on a successful validation', async () => {
    fetchMock.mockResolvedValue(
      new Response(JSON.stringify({ data: testUser }), { status: 200 })
    )
    const useAuthStore = await primeAuthenticatedState()

    const result = await useAuthStore.getState().validateSession()

    expect(result).toBe(true)
    expect(useAuthStore.getState().isAuthenticated).toBe(true)
    expect(useAuthStore.getState().user).toEqual(testUser)
  })

  it.each([429, 503])('keeps the session when validation is rate limited (%i)', async (status) => {
    fetchMock.mockResolvedValue(new Response(null, { status, headers: { 'Retry-After': '5' } }))
    const useAuthStore = await primeAuthenticatedState()

    await useAuthStore.getState().validateSession()

    expect(useAuthStore.getState().isAuthenticated).toBe(true)
    expect(useAuthStore.getState().user).toEqual(testUser)
    expect(useAuthStore.getState().isValidating).toBe(false)
    useAuthStore.getState().stopTokenRefreshTimer()
  })

  describe('with a rate-limited refresh', () => {
    const limited = () => new Response(null, { status: 429, headers: { 'Retry-After': '20' } })
    let refreshResponses: Array<() => Response>
    let refreshCalls: number

    beforeEach(() => {
      vi.useFakeTimers()
      vi.spyOn(Math, 'random').mockReturnValue(0)
      vi.spyOn(console, 'log').mockImplementation(() => {})
      refreshResponses = []
      refreshCalls = 0
      fetchMock.mockImplementation(async (url: string, init?: RequestInit) => {
        if (url === '/api/auth/refresh') {
          refreshCalls += 1
          return (refreshResponses.shift() ?? limited)()
        }
        if (url === '/api/auth/me') {
          const auth = new Headers(init?.headers).get('Authorization')
          return auth === 'Bearer fresh-token'
            ? new Response(JSON.stringify({ data: testUser }), { status: 200 })
            : new Response(null, { status: 401 })
        }
        return new Response('{}', { status: 200 })
      })
    })

    afterEach(() => {
      vi.useRealTimers()
    })

    const refreshed = () =>
      new Response(JSON.stringify({ data: { accessToken: 'fresh-token' } }), { status: 200 })

    it('waits for Retry-After, then refreshes and validates', async () => {
      refreshResponses = [limited, refreshed]
      const useAuthStore = await primeAuthenticatedState()

      const validation = useAuthStore.getState().validateSession()
      await vi.advanceTimersByTimeAsync(19_000)
      expect(refreshCalls).toBe(1)
      expect(useAuthStore.getState().isAuthenticated).toBe(true)

      await vi.advanceTimersByTimeAsync(1_000)
      expect(await validation).toBe(true)
      expect(refreshCalls).toBe(2)
      expect(useAuthStore.getState().accessToken).toBe('fresh-token')
    })

    it('logs out when the session turns out to be revoked after the wait', async () => {
      refreshResponses = [limited, () => new Response(null, { status: 401 })]
      const useAuthStore = await primeAuthenticatedState()

      const validation = useAuthStore.getState().validateSession()
      await vi.advanceTimersByTimeAsync(20_000)

      expect(await validation).toBe(false)
      expect(useAuthStore.getState().isAuthenticated).toBe(false)
      expect(useAuthStore.getState().accessToken).toBeNull()
    })

    it('logs out when the refresh cookie is gone', async () => {
      refreshResponses = [() => new Response(null, { status: 400 })]
      const useAuthStore = await primeAuthenticatedState()

      expect(await useAuthStore.getState().refreshAccessToken()).toBe(false)
      expect(useAuthStore.getState().isAuthenticated).toBe(false)
    })

    it('stops after three attempts and keeps the session', async () => {
      const useAuthStore = await primeAuthenticatedState()

      const refresh = useAuthStore.getState().refreshAccessToken()
      await vi.advanceTimersByTimeAsync(10 * 60_000)

      expect(await refresh).toBe(false)
      expect(refreshCalls).toBe(3)
      expect(useAuthStore.getState().refreshDeferred).toBe(true)
      expect(useAuthStore.getState().isAuthenticated).toBe(true)
    })

    it('does not refresh again once the user logged out while waiting', async () => {
      const useAuthStore = await primeAuthenticatedState()

      const refresh = useAuthStore.getState().refreshAccessToken()
      await vi.advanceTimersByTimeAsync(5_000)
      await useAuthStore.getState().logout()
      await vi.advanceTimersByTimeAsync(60_000)

      expect(await refresh).toBe(false)
      expect(refreshCalls).toBe(1)
      expect(useAuthStore.getState().accessToken).toBeNull()
    })

    it('sends the refresh under a lock shared by all tabs', async () => {
      const request = vi.fn((_name: string, run: () => Promise<Response>) => run())
      vi.stubGlobal('navigator', { locks: { request } })
      refreshResponses = [refreshed]
      const useAuthStore = await primeAuthenticatedState()

      expect(await useAuthStore.getState().refreshAccessToken()).toBe(true)
      expect(request).toHaveBeenCalledWith('aelion-auth-refresh', expect.any(Function))
    })

    it('waits when fetching the CSRF token is rate limited', async () => {
      const { getCsrfToken } = await import('@/lib/csrf')
      const { AxiosError, AxiosHeaders } = await import('axios')
      const axiosConfig = { headers: new AxiosHeaders() }
      vi.mocked(getCsrfToken).mockRejectedValueOnce(
        new AxiosError('Too Many Requests', 'ERR_BAD_REQUEST', axiosConfig, undefined, {
          status: 429, statusText: '', data: {}, headers: { 'retry-after': '20' }, config: axiosConfig,
        }),
      )
      refreshResponses = [refreshed]
      const useAuthStore = await primeAuthenticatedState()

      const refresh = useAuthStore.getState().refreshAccessToken()
      await vi.advanceTimersByTimeAsync(20_000)

      expect(await refresh).toBe(true)
    })
  })
})
