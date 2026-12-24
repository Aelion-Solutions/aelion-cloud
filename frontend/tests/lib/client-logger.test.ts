import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { clientLogger, setupGlobalErrorHandler } from '@/lib/client-logger'
import { getTestMocks } from '../vitest.mocks'

describe('client-logger', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    vi.spyOn(console, 'warn').mockImplementation(() => {})
    vi.spyOn(console, 'error').mockImplementation(() => {})
    apiMocks.post.mockResolvedValue({ data: { success: true } })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('sends warn, error, and fatal logs with a persisted sessionId', async () => {
    clientLogger.warn('Slow frame', { ms: 400 })
    clientLogger.error('Boom', { panel: 'files' }, new Error('disk'))
    clientLogger.fatal('Unrecoverable', { area: 'boot' }, new Error('crash'))

    await vi.waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledTimes(3)
    })

    const [firstUrl, firstBody] = apiMocks.post.mock.calls[0] as [string, Record<string, unknown>]
    expect(firstUrl).toBe('/api/logs/client')
    expect(firstBody.level).toBe('warn')
    expect(firstBody.message).toBe('Slow frame')
    expect(typeof firstBody.sessionId).toBe('string')
    expect((firstBody.sessionId as string).length).toBeGreaterThan(0)

    const [, secondBody] = apiMocks.post.mock.calls[1] as [string, Record<string, unknown>]
    expect(secondBody.level).toBe('error')
    expect(secondBody.stackTrace).toContain('disk')
    expect(secondBody.sessionId).toBe(firstBody.sessionId)

    const [, thirdBody] = apiMocks.post.mock.calls[2] as [string, Record<string, unknown>]
    expect(thirdBody.level).toBe('fatal')
    expect(thirdBody.stackTrace).toContain('crash')
  })

  it('swallows backend logging errors without throwing', async () => {
    apiMocks.post.mockRejectedValueOnce(new Error('offline'))
    clientLogger.warn('Will fail to send')

    await vi.waitFor(() => {
      expect(console.error).toHaveBeenCalledWith('Failed to send client log:', expect.any(Error))
    })
  })

  it('registers global error and rejection listeners while filtering expected errors', async () => {
    const addSpy = vi.spyOn(window, 'addEventListener')
    setupGlobalErrorHandler()

    const errorHandler = addSpy.mock.calls.find(([type]) => type === 'error')?.[1] as EventListener
    const rejectionHandler = addSpy.mock.calls.find(
      ([type]) => type === 'unhandledrejection',
    )?.[1] as EventListener

    expect(errorHandler).toBeDefined()
    expect(rejectionHandler).toBeDefined()

    // Filtered out: chunk error & expected Axios errors
    errorHandler({ message: 'Loading chunk 12 failed', error: new Error('ChunkLoadError') } as ErrorEvent)
    errorHandler({ message: 'Net', error: { code: 'ERR_NETWORK' } } as ErrorEvent)
    rejectionHandler({ reason: { response: { status: 401 } } } as PromiseRejectionEvent)
    rejectionHandler({ reason: { response: { status: 429 } } } as PromiseRejectionEvent)
    rejectionHandler({ reason: { code: 'ERR_CANCELED' } } as PromiseRejectionEvent)
    rejectionHandler({ reason: { message: 'ChunkLoadError: failed' } } as PromiseRejectionEvent)
    expect(apiMocks.post).not.toHaveBeenCalled()

    // Unexpected errors ARE logged
    errorHandler({
      message: 'Null ref',
      filename: 'app.js',
      lineno: 10,
      colno: 5,
      error: new Error('Null ref'),
    } as ErrorEvent)
    rejectionHandler({ reason: 'string failure' } as PromiseRejectionEvent)

    await vi.waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledTimes(2)
    })
  })
})
