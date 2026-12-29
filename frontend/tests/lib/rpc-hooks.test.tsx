import { beforeEach, describe, expect, it, vi } from 'vitest'

vi.unmock('@/lib/rpc')

import { renderHook, waitFor } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import {
  ActionResultSchema,
  ConsoleEventSchema,
  ConsoleLineSchema,
  ConsoleLineType,
  JobSchema,
  JobStatus as V2JobStatus,
  JobType,
  PanelEventSchema,
  ServerStatus,
  type ConsoleOpenRequest,
  type Job,
  type PanelEvent,
  type PanelSubscribeRequest,
} from '@aelion/shared'
import { Code, ConnectError } from '@connectrpc/connect'

const {
  mockSubscribe,
  mockOpenConsole,
  mockSubscribeLogs,
  mockSendConsoleCommand,
  authState,
} = vi.hoisted(() => ({
  mockSubscribe: vi.fn(),
  mockOpenConsole: vi.fn(),
  mockSubscribeLogs: vi.fn(),
  mockSendConsoleCommand: vi.fn(),
  authState: {
    accessToken: 'test-token' as string | null,
    refreshDeferred: false,
    user: { id: 'user-1' },
    refreshAccessToken: vi.fn<() => Promise<boolean>>(),
  },
}))

vi.mock('@connectrpc/connect-web', () => ({
  createConnectTransport: () => ({}),
}))

vi.mock('@connectrpc/connect', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@connectrpc/connect')>()
  return {
    ...actual,
    createClient: () => ({
      subscribe: mockSubscribe,
      openConsole: mockOpenConsole,
      subscribeLogs: mockSubscribeLogs,
      sendConsoleCommand: mockSendConsoleCommand,
    }),
  }
})

vi.mock('@/config', () => ({
  config: {
    rpcUrl: '/rpc',
    dev: { debug: false },
  },
}))

vi.mock('@/stores/auth', () => {
  const useAuthStore = Object.assign(
    (selector?: (value: typeof authState) => unknown) =>
      selector ? selector(authState) : authState,
    { getState: () => authState },
  )
  return { useAuthStore }
})

import {
  disconnectRpc,
  sendConsoleCommand,
  useConsoleStream,
  usePanelSubscription,
} from '@/lib/rpc'

function panelEvent(init: Record<string, unknown>): PanelEvent {
  return create(PanelEventSchema, init) as PanelEvent
}

function panelStream(...events: PanelEvent[]) {
  return async function* () {
    for (const event of events) {
      yield event
    }
  }
}

describe('usePanelSubscription', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    authState.accessToken = 'test-token'
  })

  it('routes panel stream events to the correct dashboard callbacks', async () => {
    mockSubscribe.mockReturnValue(
      panelStream(
        panelEvent({
          event: {
            case: 'serverStatusChanged',
            value: { serverId: 'srv-1', status: ServerStatus.RUNNING },
          },
        }),
        panelEvent({
          event: {
            case: 'serverDeleted',
            value: 'srv-deleted',
          },
        }),
        panelEvent({
          event: {
            case: 'jobUpdated',
            value: create(JobSchema, {
              id: 'job-1',
              type: JobType.SERVER_START,
              status: V2JobStatus.PROCESSING,
              progress: 25,
              attempts: 1,
              maxAttempts: 1,
              queueName: 'jobs.tracking',
            }) as Job,
          },
        }),
        panelEvent({
          event: { case: 'nodeDisconnected', value: 'node-1' },
        }),
      )(),
    )

    const onConnect = vi.fn()
    const onServerStatus = vi.fn()
    const onServerDeleted = vi.fn()
    const onJobUpdated = vi.fn()
    const onNodeDisconnected = vi.fn()

    renderHook(() =>
      usePanelSubscription(
        { includeJobs: true },
        { onConnect, onServerStatus, onServerDeleted, onJobUpdated, onNodeDisconnected },
      ),
    )

    await waitFor(() => {
      expect(onConnect).toHaveBeenCalled()
      expect(onServerStatus).toHaveBeenCalledWith({
        serverId: 'srv-1',
        status: ServerStatus.RUNNING,
      })
      expect(onServerDeleted).toHaveBeenCalledWith('srv-deleted')
      expect(onJobUpdated).toHaveBeenCalledWith(
        expect.objectContaining({ id: 'job-1', type: 'server.start', progress: 25 }),
      )
      expect(onNodeDisconnected).toHaveBeenCalledWith('node-1')
    })
  })

  it('sends filtered subscribe options used by pages and the jobs drawer', async () => {
    mockSubscribe.mockReturnValue(panelStream()())

    renderHook(() =>
      usePanelSubscription(
        {
          serverIds: ['srv-1'],
          nodeIds: ['node-1'],
          includeJobs: true,
          includeAllJobs: true,
        },
        {},
      ),
    )

    await waitFor(() => expect(mockSubscribe).toHaveBeenCalled())

    const [request] = mockSubscribe.mock.calls[0] as [PanelSubscribeRequest]
    expect(request.serverIds).toEqual(['srv-1'])
    expect(request.nodeIds).toEqual(['node-1'])
    expect(request.includeJobs).toBe(true)
    expect(request.includeAllJobs).toBe(true)
  })

  it('does not open a stream when disabled or unauthenticated', async () => {
    renderHook(() =>
      usePanelSubscription({ enabled: false, includeJobs: true }, {}),
    )
    expect(mockSubscribe).not.toHaveBeenCalled()

    authState.accessToken = null
    renderHook(() => usePanelSubscription({ includeJobs: true }, {}))
    expect(mockSubscribe).not.toHaveBeenCalled()
  })

  it('surfaces stream failures to callers', async () => {
    mockSubscribe.mockImplementation(() => {
      throw new Error('subscribe failed')
    })

    const onError = vi.fn()
    renderHook(() => usePanelSubscription({}, { onError }))

    await waitFor(() => {
      expect(onError).toHaveBeenCalledWith(expect.objectContaining({ message: 'subscribe failed' }))
    })
  })

  it.each([
    { refreshDeferred: true, reconnects: true },
    { refreshDeferred: false, reconnects: false },
  ])('after a failed refresh, reconnects only if it was rate limited: $reconnects', async ({ refreshDeferred, reconnects }) => {
    vi.useFakeTimers()
    authState.refreshDeferred = refreshDeferred
    authState.refreshAccessToken.mockResolvedValue(false)
    mockSubscribe.mockImplementation(() => {
      throw new ConnectError('expired', Code.Unauthenticated)
    })

    const { unmount } = renderHook(() => usePanelSubscription({}, {}))
    await vi.advanceTimersByTimeAsync(600)

    expect(mockSubscribe).toHaveBeenCalledTimes(reconnects ? 2 : 1)
    unmount()
    vi.useRealTimers()
  })
})

describe('shared panel stream', () => {
  /** Streams that stay open until aborted, with a handle to push events into each. */
  function openStreams() {
    const opened: Array<{
      request: PanelSubscribeRequest
      signal: AbortSignal
      push: (event: PanelEvent) => void
    }> = []
    mockSubscribe.mockImplementation(
      (request: PanelSubscribeRequest, options: { signal: AbortSignal; onHeader?: () => void }) => {
        const queue: PanelEvent[] = []
        let wake = () => {}
        options.signal.addEventListener('abort', () => wake(), { once: true })
        opened.push({
          request,
          signal: options.signal,
          push: (event) => {
            queue.push(event)
            wake()
          },
        })
        options.onHeader?.()
        return (async function* () {
          while (!options.signal.aborted) {
            while (queue.length > 0) yield queue.shift()!
            await new Promise<void>((resolve) => {
              wake = resolve
            })
          }
        })()
      },
    )
    const live = () => opened.filter((stream) => !stream.signal.aborted)
    return { opened, live }
  }

  const stats = (serverId: string) =>
    panelEvent({ event: { case: 'serverStats', value: { serverId, players: 3 } } })

  beforeEach(() => {
    vi.clearAllMocks()
    authState.accessToken = 'test-token'
  })

  it('serves everything on a server page over one stream and filters per subscriber', async () => {
    const { opened, live } = openStreams()
    const dashboard = { onServerStats: vi.fn(), onJobUpdated: vi.fn(), onNodeConnected: vi.fn() }
    const jobs = { onJobUpdated: vi.fn() }
    const page = { onServerStats: vi.fn(), onJobUpdated: vi.fn(), onNodeConnected: vi.fn() }

    renderHook(() => {
      usePanelSubscription({}, dashboard)
      usePanelSubscription({ includeJobs: true }, jobs)
      usePanelSubscription({ serverIds: ['srv-1'] }, page)
    })
    await waitFor(() => expect(opened).toHaveLength(1))
    expect(opened[0]!.request).toMatchObject({ serverIds: [], nodeIds: [], includeJobs: true })

    opened[0]!.push(stats('srv-1'))
    opened[0]!.push(stats('srv-2'))
    opened[0]!.push(panelEvent({ event: { case: 'nodeConnected', value: 'node-1' } }))
    opened[0]!.push(panelEvent({ event: { case: 'jobUpdated', value: create(JobSchema, { id: 'job-1', createdBy: 'user-1' }) } }))

    await waitFor(() => expect(jobs.onJobUpdated).toHaveBeenCalledTimes(1))
    expect(dashboard.onServerStats).toHaveBeenCalledTimes(2)
    expect(dashboard.onNodeConnected).toHaveBeenCalledWith('node-1')
    expect(dashboard.onJobUpdated).not.toHaveBeenCalled()
    expect(page.onServerStats).toHaveBeenCalledTimes(1)
    expect(page.onServerStats).toHaveBeenCalledWith(expect.objectContaining({ serverId: 'srv-1' }))
    expect(page.onNodeConnected).not.toHaveBeenCalled()
    expect(page.onJobUpdated).not.toHaveBeenCalled()
    expect(live()).toHaveLength(1)
  })

  it('replays the latest stats to a late subscriber without reopening the stream', async () => {
    const { opened, live } = openStreams()
    const dashboard = renderHook(() => usePanelSubscription({}, {}))
    await waitFor(() => expect(opened).toHaveLength(1))
    opened[0]!.push(stats('srv-1'))
    opened[0]!.push(stats('srv-2'))
    opened[0]!.push(stats('srv-3'))
    opened[0]!.push(
      panelEvent({
        event: {
          case: 'serverStatusChanged',
          value: { serverId: 'srv-3', status: ServerStatus.STOPPED },
        },
      }),
    )
    await new Promise((resolve) => setTimeout(resolve, 0))

    const late = { onConnect: vi.fn(), onServerStats: vi.fn() }
    const page = renderHook(() => usePanelSubscription({ serverIds: ['srv-1'] }, late))
    await waitFor(() => expect(late.onConnect).toHaveBeenCalledTimes(1))
    expect(late.onServerStats).toHaveBeenCalledTimes(1)
    expect(late.onServerStats).toHaveBeenCalledWith(expect.objectContaining({ serverId: 'srv-1' }))

    // The panel forgets the stats of a stopped server, so they must not come back here.
    const stopped = { onConnect: vi.fn(), onServerStats: vi.fn() }
    renderHook(() => usePanelSubscription({ serverIds: ['srv-3'] }, stopped)).unmount()
    const stoppedPage = renderHook(() => usePanelSubscription({ serverIds: ['srv-3'] }, stopped))
    await waitFor(() => expect(stopped.onConnect).toHaveBeenCalledTimes(1))
    expect(stopped.onServerStats).not.toHaveBeenCalled()
    stoppedPage.unmount()

    page.unmount()
    expect(live()).toHaveLength(1)
    dashboard.unmount()
    expect(live()).toHaveLength(0)
    expect(opened).toHaveLength(1)
  })

  it('reopens with a wider filter when a subscriber needs more', async () => {
    const { opened, live } = openStreams()
    renderHook(() => usePanelSubscription({ serverIds: ['srv-1'] }, {}))
    await waitFor(() => expect(opened).toHaveLength(1))
    renderHook(() => usePanelSubscription({ serverIds: ['srv-2'], includeJobs: true }, {}))
    await waitFor(() => expect(opened).toHaveLength(2))

    expect(live()).toHaveLength(1)
    expect(live()[0]!.request).toMatchObject({ serverIds: ['srv-1', 'srv-2'], includeJobs: true })
  })

  it('keeps status events flowing when only the jobs permission is missing', async () => {
    vi.useFakeTimers()
    mockSubscribe.mockImplementationOnce(() => {
      throw new ConnectError('jobs.read required', Code.PermissionDenied)
    })
    const { unmount } = renderHook(() => {
      usePanelSubscription({}, {})
      usePanelSubscription({ includeJobs: true }, {})
    })
    mockSubscribe.mockImplementation(panelStream())
    await vi.advanceTimersByTimeAsync(600)

    expect(mockSubscribe).toHaveBeenCalledTimes(2)
    expect((mockSubscribe.mock.calls[1] as [PanelSubscribeRequest])[0].includeJobs).toBe(false)
    unmount()
    vi.useRealTimers()
  })
})

describe('useConsoleStream', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    authState.accessToken = 'test-token'
  })

  it('maps history and live console lines for the server page', async () => {
    async function* stream() {
      yield create(ConsoleEventSchema, {
        event: {
          case: 'history',
          value: {
            lines: [
              create(ConsoleLineSchema, {
                serverId: 'srv-1',
                type: ConsoleLineType.CONSOLE_LINE_STDOUT,
                content: 'Done (1.234s)!',
              }),
            ],
          },
        },
      })
      yield create(ConsoleEventSchema, {
        event: {
          case: 'line',
          value: create(ConsoleLineSchema, {
            serverId: 'srv-1',
            type: ConsoleLineType.CONSOLE_LINE_COMMAND,
            content: '> say hello',
          }),
        },
      })
    }

    mockOpenConsole.mockImplementation(
      (request: ConsoleOpenRequest) => {
        expect(request.serverId).toBe('srv-1')
        return stream()
      },
    )

    const onHistory = vi.fn()
    const onOutput = vi.fn()

    renderHook(() => useConsoleStream('srv-1', { onHistory, onOutput }))

    await waitFor(() => {
      expect(onHistory).toHaveBeenCalledWith([
        expect.objectContaining({ type: 'info', content: 'Done (1.234s)!' }),
      ])
      expect(onOutput).toHaveBeenCalledWith(
        expect.objectContaining({ type: 'command', content: '> say hello' }),
      )
    })
  })
})

describe('several consoles in one tab', () => {
  it('opens one stream and routes history, lines and errors by server', async () => {
    vi.clearAllMocks()
    authState.accessToken = 'test-token'
    const line = (serverId: string, content: string) =>
      create(ConsoleLineSchema, { serverId, content, type: ConsoleLineType.CONSOLE_LINE_STDOUT })
    mockOpenConsole.mockImplementation((_request, options: { signal: AbortSignal }) =>
      (async function* () {
        yield create(ConsoleEventSchema, {
          serverId: 'srv-3',
          event: { case: 'error', value: { code: 'FORBIDDEN', message: 'denied' } },
        })
        yield create(ConsoleEventSchema, {
          serverId: 'srv-1',
          event: { case: 'history', value: { lines: [line('srv-1', 'old')] } },
        })
        yield create(ConsoleEventSchema, {
          serverId: 'srv-2',
          event: { case: 'history', value: { lines: [] } },
        })
        yield create(ConsoleEventSchema, { event: { case: 'line', value: line('srv-2', 'live') } })
        await new Promise<void>((resolve) => {
          options.signal.addEventListener('abort', () => resolve(), { once: true })
        })
      })(),
    )
    const callbacks = ['srv-1', 'srv-2', 'srv-3'].map((id) => ({
      id,
      onHistory: vi.fn(),
      onOutput: vi.fn(),
      onError: vi.fn(),
    }))

    const { unmount } = renderHook(() => {
      useConsoleStream('srv-1', callbacks[0]!)
      useConsoleStream('srv-2', callbacks[1]!)
      useConsoleStream('srv-3', callbacks[2]!)
    })

    await waitFor(() => expect(callbacks[1]!.onOutput).toHaveBeenCalledTimes(1))
    expect(mockOpenConsole).toHaveBeenCalledTimes(1)
    expect((mockOpenConsole.mock.calls[0] as [ConsoleOpenRequest])[0].serverIds).toEqual([
      'srv-1',
      'srv-2',
      'srv-3',
    ])
    expect(callbacks[0]!.onHistory).toHaveBeenCalledWith([expect.objectContaining({ content: 'old' })])
    expect(callbacks[0]!.onOutput).not.toHaveBeenCalled()
    expect(callbacks[1]!.onHistory).toHaveBeenCalledWith([])
    expect(callbacks[0]!.onError).not.toHaveBeenCalled()
    expect(callbacks[2]!.onError).toHaveBeenCalledWith(expect.objectContaining({ message: 'denied' }))
    unmount()
  })
})

describe('sendConsoleCommand', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('throws ConnectError when daemon rejects command', async () => {
    mockSendConsoleCommand.mockResolvedValue(
      create(ActionResultSchema, { success: false, error: 'denied' }),
    )

    await expect(sendConsoleCommand('srv-1', 'say hello')).rejects.toBeInstanceOf(ConnectError)
  })

  it('resolves when command succeeds', async () => {
    mockSendConsoleCommand.mockResolvedValue(
      create(ActionResultSchema, { success: true }),
    )

    await expect(sendConsoleCommand('srv-1', 'say hello')).resolves.toBeUndefined()
  })
})

describe('disconnectRpc', () => {
  beforeEach(() => {
    authState.accessToken = 'test-token'
  })

  it('aborts active panel subscriptions on logout', async () => {
    let abortSignal: AbortSignal | undefined

    mockSubscribe.mockImplementation((_request, options: { signal: AbortSignal }) => {
      abortSignal = options.signal
      return (async function* () {
        yield create(PanelEventSchema, {
          event: { case: 'nodeConnected', value: 'node-1' },
        })
        await new Promise<void>((resolve) => {
          options.signal.addEventListener('abort', () => resolve(), { once: true })
        })
      })()
    })

    renderHook(() => usePanelSubscription({}, { onNodeConnected: vi.fn() }))

    await waitFor(() => expect(abortSignal).toBeDefined())

    disconnectRpc()

    expect(abortSignal?.aborted).toBe(true)
  })
})
