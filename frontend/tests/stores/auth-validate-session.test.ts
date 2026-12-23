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

  it('invalidates a stale session when the backend is unreachable', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))
    const useAuthStore = await primeAuthenticatedState()

    const result = await useAuthStore.getState().validateSession()

    expect(result).toBe(false)
    expect(useAuthStore.getState().isAuthenticated).toBe(false)
    expect(useAuthStore.getState().user).toBeNull()
    expect(useAuthStore.getState().accessToken).toBeNull()
  })

  it('invalidates a stale session on a non-401 error response', async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 500 }))
    const useAuthStore = await primeAuthenticatedState()

    const result = await useAuthStore.getState().validateSession()

    expect(result).toBe(false)
    expect(useAuthStore.getState().isAuthenticated).toBe(false)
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
})
