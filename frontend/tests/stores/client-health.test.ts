import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const authState = vi.hoisted(() => ({
  accessToken: null as string | null,
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: {
    getState: () => authState,
  },
}))

vi.mock('@/lib/api-url', () => ({
  buildApiUrl: (path: string) => path,
}))

describe('client-health store', () => {
  let beforeUnloadHandler: EventListener | null = null
  let fetchMock: ReturnType<typeof vi.fn>

  beforeEach(async () => {
    vi.clearAllMocks()
    authState.accessToken = null
    beforeUnloadHandler = null
    fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 201 }))
    vi.stubGlobal('fetch', fetchMock)

    vi.spyOn(window, 'addEventListener').mockImplementation((type, listener) => {
      if (type === 'beforeunload') {
        beforeUnloadHandler = listener as EventListener
      }
    })

    vi.resetModules()
    const { useClientHealthStore } = await import('@/stores/client-health')
    useClientHealthStore.setState({
      pendingEvents: [],
      sessionId: 'test-session',
      isEnabled: true,
      lastFlush: Date.now(),
    })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('queues tracked errors and does not flush without an access token', async () => {
    const { useClientHealthStore } = await import('@/stores/client-health')

    useClientHealthStore.getState().trackError({
      statusCode: 500,
      endpoint: '/api/servers',
      errorCode: 'SERVER_ERROR',
      errorMessage: 'boom',
    })

    expect(useClientHealthStore.getState().pendingEvents).toHaveLength(1)
    await useClientHealthStore.getState().flush()
    expect(fetchMock).not.toHaveBeenCalled()
    expect(useClientHealthStore.getState().pendingEvents).toHaveLength(1)
  })

  it('ignores tracking when disabled', async () => {
    const { useClientHealthStore } = await import('@/stores/client-health')
    useClientHealthStore.getState().setEnabled(false)

    useClientHealthStore.getState().trackError({ statusCode: 500 })
    useClientHealthStore.getState().trackWarning({ statusCode: 400 })
    useClientHealthStore.getState().trackNetworkError({ endpoint: '/api/x' })

    expect(useClientHealthStore.getState().pendingEvents).toHaveLength(0)
  })

  it('flushes pending events with sessionId when authenticated', async () => {
    authState.accessToken = 'access-token'
    fetchMock.mockResolvedValue(new Response(null, { status: 201 }))
    const { useClientHealthStore } = await import('@/stores/client-health')

    useClientHealthStore.getState().trackWarning({
      statusCode: 429,
      endpoint: '/api/auth/refresh',
      errorCode: 'RATE_LIMIT',
    })

    await useClientHealthStore.getState().flush()

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/client-health/batch',
      expect.objectContaining({
        method: 'POST',
        credentials: 'include',
        headers: {
          'Content-Type': 'application/json',
          Authorization: 'Bearer access-token',
        },
      }),
    )
    const sentPayload = JSON.parse(String((fetchMock.mock.calls[0]?.[1] as RequestInit).body))
    expect(sentPayload).toEqual({
      events: [
        expect.objectContaining({
          eventType: 'warning',
          statusCode: 429,
          endpoint: '/api/auth/refresh',
          sessionId: 'test-session',
        }),
      ],
    })
    expect(useClientHealthStore.getState().pendingEvents).toHaveLength(0)
  })

  it('auto-flushes once 10 pending errors are queued while authenticated', async () => {
    authState.accessToken = 'access-token'
    fetchMock.mockResolvedValue(new Response(null, { status: 201 }))
    const { useClientHealthStore } = await import('@/stores/client-health')

    for (let i = 0; i < 10; i += 1) {
      useClientHealthStore.getState().trackError({
        statusCode: 500,
        endpoint: `/api/item-${i}`,
      })
    }

    await vi.waitFor(() => {
      expect(fetchMock).toHaveBeenCalled()
    })
    expect(useClientHealthStore.getState().pendingEvents).toHaveLength(0)
  })

  it('requeues events when the flush request fails', async () => {
    authState.accessToken = 'access-token'
    fetchMock.mockRejectedValue(new Error('network'))
    const { useClientHealthStore } = await import('@/stores/client-health')

    useClientHealthStore.getState().trackNetworkError({
      endpoint: '/api/nodes',
      errorMessage: 'offline',
    })

    await useClientHealthStore.getState().flush()

    expect(fetchMock).toHaveBeenCalled()
    expect(useClientHealthStore.getState().pendingEvents).toEqual([
      expect.objectContaining({
        eventType: 'network',
        endpoint: '/api/nodes',
      }),
    ])
  })

  it('does not send keepalive fetch on beforeunload without a token', async () => {
    const { useClientHealthStore } = await import('@/stores/client-health')
    useClientHealthStore.setState({
      pendingEvents: [{ eventType: 'error', statusCode: 500 }],
      sessionId: 'test-session',
    })

    expect(beforeUnloadHandler).toBeTruthy()
    beforeUnloadHandler?.(new Event('beforeunload'))

    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('does not send keepalive fetch on beforeunload with an empty queue', async () => {
    authState.accessToken = 'access-token'
    expect(beforeUnloadHandler).toBeTruthy()
    beforeUnloadHandler?.(new Event('beforeunload'))

    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('sends authenticated keepalive fetch on beforeunload with pending events', async () => {
    authState.accessToken = 'access-token'
    const { useClientHealthStore } = await import('@/stores/client-health')
    useClientHealthStore.setState({
      pendingEvents: [{
        eventType: 'error',
        statusCode: 500,
        endpoint: '/api/servers',
      }],
      sessionId: 'test-session',
    })

    expect(beforeUnloadHandler).toBeTruthy()
    beforeUnloadHandler?.(new Event('beforeunload'))

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/client-health/batch',
      expect.objectContaining({
        method: 'POST',
        keepalive: true,
        credentials: 'include',
        headers: {
          'Content-Type': 'application/json',
          Authorization: 'Bearer access-token',
        },
        body: JSON.stringify({
          events: [{
            eventType: 'error',
            statusCode: 500,
            endpoint: '/api/servers',
            sessionId: 'test-session',
          }],
        }),
      }),
    )
  })
})
