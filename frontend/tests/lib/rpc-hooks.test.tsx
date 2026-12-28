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
