import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import axios, { AxiosError, AxiosHeaders, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios'

vi.unmock('@/lib/api')

import { api, getApiErrorMessage, redirectToError, snapshotApi } from '@/lib/api'
import { useAuthStore } from '@/stores/auth'
import { useConnectionStore } from '@/stores/connection'
import { useClientHealthStore } from '@/stores/client-health'
import { clearCsrfTokenCache } from '@/lib/csrf'
import { getTestMocks } from '../vitest.mocks'

function makeAxiosResponse<T>(
  data: T,
  config: InternalAxiosRequestConfig,
  status = 200,
): AxiosResponse<T> {
  return {
    data,
    status,
    statusText: status === 200 ? 'OK' : 'ERR',
    headers: {},
    config,
  }
}

describe('lib/api', () => {
  const { toastMocks } = getTestMocks()
  const originalAdapter = api.defaults.adapter
  const originalLocation = window.location

  beforeEach(() => {
    vi.clearAllMocks()
    clearCsrfTokenCache()
    useAuthStore.setState({
      user: null,
      accessToken: null,
      accessTokenExpiresAt: null,
      refreshTokenExpiresAt: null,
      isAuthenticated: false,
    })
    useConnectionStore.setState({
      status: 'connected',
      consecutiveFailures: 0,
      lastChecked: null,
      errorMessage: null,
      isRetrying: false,
    })
  })

  afterEach(() => {
    api.defaults.adapter = originalAdapter
    vi.restoreAllMocks()
    Object.defineProperty(window, 'location', {
      configurable: true,
      writable: true,
      value: originalLocation,
    })
  })

  it('fetches a new CSRF token once when the panel no longer accepts the cached one', async () => {
    const csrfSpy = vi.spyOn(axios, 'get')
      .mockResolvedValueOnce({ data: { data: { csrfToken: 'stale' } } })
      .mockResolvedValue({ data: { data: { csrfToken: 'fresh' } } })
    const seen: unknown[] = []
    let accepted = 'fresh'
    api.defaults.adapter = async (config) => {
      const token = config.headers['X-CSRF-Token']
      seen.push([token, config.data])
      if (token === accepted) return makeAxiosResponse({ ok: true }, config)
      throw new AxiosError('Forbidden', 'ERR_BAD_REQUEST', config, null, makeAxiosResponse(
        { success: false, error: { code: 'FORBIDDEN', message: 'Missing CSRF token' } }, config, 403,
      ))
    }

    const response = await api.post('/api/auth/login', { username: 'admin' })
    expect(response.data).toEqual({ ok: true })
    expect(seen).toEqual([['stale', '{"username":"admin"}'], ['fresh', '{"username":"admin"}']])
    expect(toastMocks.error).not.toHaveBeenCalled()

    accepted = 'never'
    seen.length = 0
    await expect(api.post('/api/auth/login', {})).rejects.toMatchObject({ response: { status: 403 } })
    expect(seen).toHaveLength(2)
    expect(csrfSpy).toHaveBeenCalledTimes(3)
  })

  it('attaches Bearer token, CSRF token for auth mutations, and strips Content-Type for FormData', async () => {
    useAuthStore.setState({ accessToken: 'tok-abc' })

    const csrfSpy = vi.spyOn(axios, 'get').mockResolvedValue({
      data: { data: { csrfToken: 'csrf-xyz' } },
    })

    const seenConfigs: InternalAxiosRequestConfig[] = []
    api.defaults.adapter = async (cfg) => {
      seenConfigs.push(cfg)
      return makeAxiosResponse({ success: true, data: { ok: true } }, cfg)
    }

    await api.post('/api/auth/logout', {})
    expect(csrfSpy).toHaveBeenCalledTimes(1)
    expect(seenConfigs[0]?.headers.Authorization).toBe('Bearer tok-abc')
    expect(seenConfigs[0]?.headers['X-CSRF-Token']).toBe('csrf-xyz')

    const formData = new FormData()
    formData.append('file', new Blob(['hi']), 'a.txt')
    await api.post('/api/templates/t1/files', formData)
    expect(seenConfigs[1]?.headers['Content-Type']).not.toBe('application/json')
    expect(useConnectionStore.getState().status).toBe('connected')
  })

  it('tracks network failures and toasts on request timeout', async () => {
    const trackNetworkError = vi.spyOn(useClientHealthStore.getState(), 'trackNetworkError')

    api.defaults.adapter = async (cfg) => {
      throw new AxiosError('timeout exceeded', 'ECONNABORTED', cfg)
    }

    await expect(api.get('/api/slow')).rejects.toMatchObject({
      code: 'ECONNABORTED',
      isHandled: true,
    })
    expect(toastMocks.error).toHaveBeenCalledWith(
      'Request timed out. Server may be slow or unreachable.',
    )
    expect(useConnectionStore.getState().consecutiveFailures).toBe(1)
    expect(trackNetworkError).toHaveBeenCalledWith(
      expect.objectContaining({ endpoint: '/api/slow', errorMessage: 'timeout exceeded' }),
    )
  })

  it('tracks 5xx errors, rate-limit 429 toasts, and 403 GET vs mutation behavior', async () => {
    const trackError = vi.spyOn(useClientHealthStore.getState(), 'trackError')
    const trackWarning = vi.spyOn(useClientHealthStore.getState(), 'trackWarning')

    api.defaults.adapter = async (cfg) => {
      if (cfg.url === '/api/fail500') {
        throw new AxiosError(
          'Server Error',
          'ERR_BAD_RESPONSE',
          cfg,
          undefined,
          makeAxiosResponse({ success: false, error: { code: 'INTERNAL', message: 'boom' } }, cfg, 500),
        )
      }
      if (cfg.url === '/api/limited') {
        throw new AxiosError(
          'Too Many Requests',
          'ERR_BAD_REQUEST',
          cfg,
          undefined,
          makeAxiosResponse(
            { success: false, error: { code: 'RATE_LIMIT', message: 'slow down', details: { retryAfter: 15 } } },
            cfg,
            429,
          ),
        )
      }
      if (cfg.url === '/api/limited-header') {
        const res = makeAxiosResponse(
          { success: false, error: { code: 'RATE_LIMIT', message: 'slow' } },
          cfg,
          429,
        )
        res.headers = { 'retry-after': '12' }
        throw new AxiosError('Too Many Requests', 'ERR_BAD_REQUEST', cfg, undefined, res)
      }
      if (cfg.url === '/api/limited-http-date') {
        const res = makeAxiosResponse(
          { success: false, error: { code: 'RATE_LIMIT', message: 'slow' } },
          cfg,
          429,
        )
        res.headers = { 'Retry-After': new Date(Date.now() + 25_000).toUTCString() }
        throw new AxiosError('Too Many Requests', 'ERR_BAD_REQUEST', cfg, undefined, res)
      }
      if (cfg.url === '/api/limited-top-level') {
        throw new AxiosError(
          'Too Many Requests',
          'ERR_BAD_REQUEST',
          cfg,
          undefined,
          makeAxiosResponse(
            { success: false, error: { code: 'RATE_LIMIT', message: 'slow', retryAfter: 9 } as unknown as { code: string; message: string } },
            cfg,
            429,
          ),
        )
      }
      if (cfg.url === '/api/limited-axios-headers') {
        const res = makeAxiosResponse(
          { success: false, error: { code: 'RATE_LIMIT', message: 'slow' } },
          cfg,
          429,
        )
        res.headers = new AxiosHeaders({ 'Retry-After': '18' })
        throw new AxiosError('Too Many Requests', 'ERR_BAD_REQUEST', cfg, undefined, res)
      }
      if (cfg.url === '/api/limited-invalid-header') {
        const res = makeAxiosResponse(
          { success: false, error: { code: 'RATE_LIMIT', message: 'slow' } },
          cfg,
          429,
        )
        res.headers = { 'retry-after': 'not-a-number' }
        throw new AxiosError('Too Many Requests', 'ERR_BAD_REQUEST', cfg, undefined, res)
      }
      if (cfg.url === '/api/limited-default') {
        throw new AxiosError(
          'Too Many Requests',
          'ERR_BAD_REQUEST',
          cfg,
          undefined,
          makeAxiosResponse({ success: false, error: { code: 'RATE_LIMIT', message: 'slow' } }, cfg, 429),
        )
      }
      throw new AxiosError(
        'Forbidden',
        'ERR_BAD_REQUEST',
        cfg,
        undefined,
        makeAxiosResponse({ success: false, error: { code: 'FORBIDDEN', message: 'No access' } }, cfg, 403),
      )
    }

    await expect(api.get('/api/fail500')).rejects.toThrow()
    expect(trackError).toHaveBeenCalledWith(
      expect.objectContaining({ statusCode: 500, endpoint: '/api/fail500', errorCode: 'INTERNAL' }),
    )

    await expect(api.get('/api/limited')).rejects.toMatchObject({ isHandled: true })
    expect(toastMocks.error).toHaveBeenCalledWith('Rate limited. Please wait 15 seconds.')
    expect(trackWarning).toHaveBeenCalledWith(
      expect.objectContaining({ statusCode: 429, endpoint: '/api/limited' }),
    )

    await expect(api.get('/api/limited-header')).rejects.toMatchObject({ isHandled: true })
    expect(toastMocks.error).toHaveBeenCalledWith('Rate limited. Please wait 12 seconds.')

    await expect(api.get('/api/limited-http-date')).rejects.toMatchObject({ isHandled: true })
    expect(toastMocks.error).toHaveBeenCalledWith(expect.stringMatching(/^Rate limited\. Please wait (2[0-6]) seconds\.$/))

    await expect(api.get('/api/limited-top-level')).rejects.toMatchObject({ isHandled: true })
    expect(toastMocks.error).toHaveBeenCalledWith('Rate limited. Please wait 9 seconds.')

    await expect(api.get('/api/limited-axios-headers')).rejects.toMatchObject({ isHandled: true })
    expect(toastMocks.error).toHaveBeenCalledWith('Rate limited. Please wait 18 seconds.')

    await expect(api.get('/api/limited-invalid-header')).rejects.toMatchObject({ isHandled: true })
    expect(toastMocks.error).toHaveBeenCalledWith('Rate limited. Please wait 60 seconds.')

    await expect(api.get('/api/limited-default')).rejects.toMatchObject({ isHandled: true })
    expect(toastMocks.error).toHaveBeenCalledWith('Rate limited. Please wait 60 seconds.')

    toastMocks.error.mockClear()
    await expect(api.get('/api/secret')).rejects.toThrow()
    expect(toastMocks.error).not.toHaveBeenCalled()

    await expect(api.delete('/api/secret')).rejects.toThrow()
    expect(toastMocks.error).toHaveBeenCalledWith('No access')
  })

  it('refreshes access token on 401 and replays queued concurrent requests', async () => {
    useAuthStore.setState({
      accessToken: 'expired-tok',
      refreshTokenExpiresAt: Date.now() + 60_000,
      isAuthenticated: true,
    })

    vi.spyOn(axios, 'get').mockResolvedValue({
      data: { data: { csrfToken: 'csrf-refresh' } },
    })

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          data: {
            accessToken: 'fresh-tok',
            expiresAt: new Date(Date.now() + 300_000).toISOString(),
          },
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    )

    api.defaults.adapter = async (cfg) => {
      if (cfg.headers.Authorization === 'Bearer fresh-tok') {
        return makeAxiosResponse({ success: true, data: { url: cfg.url } }, cfg)
      }
      throw new AxiosError(
        'Unauthorized',
        'ERR_BAD_REQUEST',
        cfg,
        undefined,
        makeAxiosResponse({ success: false }, cfg, 401),
      )
    }

    const [res1, res2] = await Promise.all([api.get('/api/servers'), api.get('/api/nodes')])
    expect(fetchSpy).toHaveBeenCalledTimes(1)
    expect(res1.data.data).toEqual({ url: '/api/servers' })
    expect(res2.data.data).toEqual({ url: '/api/nodes' })
    expect(useAuthStore.getState().accessToken).toBe('fresh-tok')
  })

  it('skips refresh on auth login 401 and expires session when refresh token is missing or fails', async () => {
    const logoutSpy = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(window, 'location', {
      configurable: true,
      writable: true,
      value: { pathname: '/servers', href: 'http://localhost/servers' },
    })

    api.defaults.adapter = async (cfg) => {
      throw new AxiosError(
        'Unauthorized',
        'ERR_BAD_REQUEST',
        cfg,
        undefined,
        makeAxiosResponse({ success: false }, cfg, 401),
      )
    }

    // Auth login endpoint does not trigger refresh (skip CSRF fetch by setting header)
    await expect(
      api.post('/api/auth/login', {}, { headers: { 'X-CSRF-Token': 'preset' } }),
    ).rejects.toThrow()

    // Missing refreshTokenExpiresAt expires authenticated session
    useAuthStore.setState({
      isAuthenticated: true,
      refreshTokenExpiresAt: null,
      logout: logoutSpy,
    })
    await expect(api.get('/api/auth/me')).rejects.toThrow()
    expect(logoutSpy).toHaveBeenCalledTimes(1)
    expect(window.location.href).toBe('/login?redirect=%2Fservers&reason=session_expired')

    // A failed refresh rejects the calls, but only a rejected one ends the session
    logoutSpy.mockClear()
    useAuthStore.setState({
      isAuthenticated: true,
      refreshTokenExpiresAt: Date.now() + 60_000,
      logout: logoutSpy,
    })
    vi.spyOn(axios, 'get').mockResolvedValue({
      data: { data: { csrfToken: 'csrf-1' } },
    })
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockRejectedValue(new Error('refresh failed'))

    // The refresh got no answer, which says nothing about the session
    await expect(api.get('/api/servers')).rejects.toThrow('Unauthorized')
    expect(logoutSpy).not.toHaveBeenCalled()

    fetchSpy.mockResolvedValue(new Response(null, { status: 401 }))
    window.location.href = 'http://localhost/servers'
    await expect(api.get('/api/servers')).rejects.toThrow('Unauthorized')
    expect(logoutSpy).toHaveBeenCalled()
    expect(window.location.href).toBe('/login?redirect=%2Fservers&reason=session_expired')
  })

  describe('while the refresh is rate limited', () => {
    const logoutSpy = vi.fn().mockResolvedValue(undefined)

    beforeEach(() => {
      vi.spyOn(Math, 'random').mockReturnValue(0)
      Object.defineProperty(window, 'location', {
        configurable: true,
        writable: true,
        value: { pathname: '/servers', href: 'http://localhost/servers' },
      })
      useAuthStore.setState({
        accessToken: 'expired-tok',
        refreshTokenExpiresAt: Date.now() + 60 * 60_000,
        isAuthenticated: true,
      })
      vi.spyOn(axios, 'get').mockResolvedValue({ data: { data: { csrfToken: 'csrf-1' } } })
    })

    afterEach(() => {
      vi.useRealTimers()
      useAuthStore.setState(useAuthStore.getInitialState(), true)
    })

    function acceptOnlyFreshToken() {
      const accepted: Array<string | undefined> = []
      api.defaults.adapter = async (cfg) => {
        if (cfg.headers.Authorization === 'Bearer fresh-tok') {
          accepted.push(cfg.url)
          return makeAxiosResponse({ success: true, data: {} }, cfg)
        }
        throw new AxiosError(
          'Unauthorized', 'ERR_BAD_REQUEST', cfg, undefined,
          makeAxiosResponse({ success: false }, cfg, 401),
        )
      }
      return accepted
    }

    it('keeps the user logged in when the refresh is given up', async () => {
      useAuthStore.setState({ logout: logoutSpy })
      acceptOnlyFreshToken()
      vi.useFakeTimers()
      vi.spyOn(globalThis, 'fetch').mockImplementation(
        async () => new Response(null, { status: 429, headers: { 'Retry-After': '10' } }),
      )

      const results = Promise.allSettled([api.get('/api/servers'), api.get('/api/nodes')])
      await vi.advanceTimersByTimeAsync(60_000)

      expect((await results).map((r) => r.status)).toEqual(['rejected', 'rejected'])
      expect(logoutSpy).not.toHaveBeenCalled()
      expect(useAuthStore.getState().isAuthenticated).toBe(true)
      expect(window.location.href).toBe('http://localhost/servers')
    })

    it('keeps the user logged in when validation shares the given-up refresh', async () => {
      useAuthStore.setState({ logout: logoutSpy, accessTokenExpiresAt: Date.now() - 1_000 })
      acceptOnlyFreshToken()
      vi.useFakeTimers()
      let refreshCalls = 0
      vi.spyOn(globalThis, 'fetch').mockImplementation(async (url) => {
        if (String(url).includes('/api/auth/me')) return new Response(null, { status: 401 })
        refreshCalls += 1
        return new Response(null, { status: 429, headers: { 'Retry-After': '10' } })
      })

      const results = Promise.allSettled([
        useAuthStore.getState().validateSession(),
        api.get('/api/servers'),
      ])
      await vi.advanceTimersByTimeAsync(60_000)
      await results

      expect(refreshCalls).toBe(3)
      expect(logoutSpy).not.toHaveBeenCalled()
      expect(useAuthStore.getState().isAuthenticated).toBe(true)
    })

    it('replays reads after the wait but not writes', async () => {
      const accepted = acceptOnlyFreshToken()
      vi.useFakeTimers()
      vi.spyOn(globalThis, 'fetch')
        .mockResolvedValueOnce(new Response(null, { status: 429, headers: { 'Retry-After': '30' } }))
        .mockResolvedValueOnce(
          new Response(JSON.stringify({ data: { accessToken: 'fresh-tok' } }), { status: 200 }),
        )

      const results = Promise.allSettled([
        api.get('/api/servers'),
        api.post('/api/servers/s1/restart', {}),
      ])
      await vi.advanceTimersByTimeAsync(30_000)

      expect((await results).map((r) => r.status)).toEqual(['fulfilled', 'rejected'])
      expect(accepted).toEqual(['/api/servers'])
      expect(toastMocks.error).toHaveBeenCalledWith('Your change was not applied. Please try again.')
      expect(useAuthStore.getState().isAuthenticated).toBe(true)
    })
  })

  it('extracts friendly API error messages across Axios and non-Axios errors', () => {
    const baseCfg = { headers: new AxiosHeaders() } as InternalAxiosRequestConfig
    const timeoutErr = new AxiosError('timeout', 'ECONNABORTED', baseCfg)
    const timeoutMsg = getApiErrorMessage(timeoutErr, 'fallback')
    expect(timeoutMsg).toContain('Request timed out')
    expect(timeoutMsg).not.toContain('Import ZIP')

    const networkErr = new AxiosError('Network Error', 'ERR_NETWORK', baseCfg)
    expect(getApiErrorMessage(networkErr, 'fallback')).toContain('Could not reach the server')

    const apiMsgErr = new AxiosError(
      'Bad Request',
      'ERR_BAD_REQUEST',
      baseCfg,
      undefined,
      makeAxiosResponse({ success: false, error: { code: 'BAD', message: 'Invalid port' } }, baseCfg, 400),
    )
    expect(getApiErrorMessage(apiMsgErr, 'fallback')).toBe('Invalid port')

    expect(getApiErrorMessage(new Error('Disk full'), 'fallback')).toBe('Disk full')
    expect(getApiErrorMessage(new Error(''), 'fallback')).toBe('fallback')
    expect(getApiErrorMessage('unknown', 'fallback')).toBe('fallback')
  })

  it('builds redirectToError URLs and exposes snapshotApi routes', async () => {
    Object.defineProperty(window, 'location', {
      configurable: true,
      writable: true,
      value: { pathname: '/', href: '' },
    })

    redirectToError('forbidden', {
      path: '/admin',
      message: 'Denied',
      details: 'Missing perm',
      role: 'user',
      permission: 'admin.read',
      code: 'E403',
      id: 'srv-1',
      resourceType: 'server',
    })
    expect(window.location.href).toContain('/error/forbidden?')
    expect(window.location.href).toContain('permission=admin.read')
    expect(window.location.href).toContain('type=server')

    redirectToError('not-found')
    expect(window.location.href).toBe('/error/not-found')

    const requests: Array<{ method?: string; url?: string }> = []
    api.defaults.adapter = async (cfg) => {
      requests.push({ method: cfg.method, url: cfg.url })
      return makeAxiosResponse({ success: true, data: {} }, cfg)
    }

    await snapshotApi.getSettings('s1')
    await snapshotApi.updateSettings('s1', { enabled: true })
    await snapshotApi.getSnapshots('s1')
    await snapshotApi.createSnapshot('s1')
    await snapshotApi.deleteSnapshot('s1', 'b1')
    await snapshotApi.getSnapshotStats('s1')
    await snapshotApi.restoreSnapshot('s1', 'b1', { wipe: true })

    expect(requests).toEqual([
      { method: 'get', url: '/api/servers/s1/backups/settings' },
      { method: 'put', url: '/api/servers/s1/backups/settings' },
      { method: 'get', url: '/api/servers/s1/backups' },
      { method: 'post', url: '/api/servers/s1/backups' },
      { method: 'delete', url: '/api/servers/s1/backups/b1' },
      { method: 'get', url: '/api/servers/s1/backups/stats' },
      { method: 'post', url: '/api/servers/s1/backups/b1/restore' },
    ])
  })
})
