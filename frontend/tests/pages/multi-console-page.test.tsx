import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { makeServer } from '../utils/fixtures'
import { MultiConsoleContent } from '@/app/(dashboard)/servers/multi-console/multi-console-content'

const { apiMocks, navigationMocks } = getTestMocks()

const consoleMocks = vi.hoisted(() => ({
  useConsoleStream: vi.fn(),
  sendConsoleCommand: vi.fn(),
  lastStreams: [] as Array<{
    serverId: string
    callbacks: {
      onOutput?: (line: { type: string; content: string; timestamp: string }) => void
      onHistory?: (lines: Array<{ type: string; content: string; timestamp: string }>) => void
      onError?: (error: unknown) => void
    }
  }>,
}))

vi.mock('@/lib/rpc', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/rpc')>()
  return {
    ...actual,
    usePanelSubscription: vi.fn(),
    useConsoleStream: (
      serverId: string,
      callbacks: {
        onOutput?: (line: { type: string; content: string; timestamp: string }) => void
        onHistory?: (lines: Array<{ type: string; content: string; timestamp: string }>) => void
        onError?: (error: unknown) => void
      },
    ) => {
      consoleMocks.lastStreams.push({ serverId, callbacks })
      consoleMocks.useConsoleStream(serverId, callbacks)
    },
    sendConsoleCommand: consoleMocks.sendConsoleCommand,
    disconnectRpc: vi.fn(),
  }
})

describe('MultiConsoleContent', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    consoleMocks.lastStreams = []
    navigationMocks.searchParams = new URLSearchParams('ids=srv-1,srv-2')
    consoleMocks.sendConsoleCommand.mockResolvedValue(undefined)
    apiMocks.get.mockImplementation((url: string) => {
      if (url.startsWith('/api/servers')) {
        return Promise.resolve({
          data: {
            data: [
              makeServer({ id: 'srv-1', name: 'Lobby', status: 'running', managementType: 'standalone' }),
              makeServer({ id: 'srv-2', name: 'Survival', status: 'stopped', managementType: 'standalone' }),
              makeServer({ id: 'srv-3', name: 'Skyblock', status: 'running', managementType: 'group' }),
            ],
          },
        })
      }
      return Promise.reject(new Error(`unmocked GET ${url}`))
    })
  })

  it('opens streams, merges tagged output, and fans out only to running servers', async () => {
    renderWithProviders(<MultiConsoleContent />)

    expect(await screen.findByRole('heading', { name: 'Multi Console' })).toBeInTheDocument()
    await waitFor(() => {
      expect(consoleMocks.lastStreams.map((stream) => stream.serverId).sort()).toEqual(['srv-1', 'srv-2'])
    })

    const lobbyStream = consoleMocks.lastStreams.find((stream) => stream.serverId === 'srv-1')
    act(() => {
      lobbyStream?.callbacks.onOutput?.({
        type: 'info',
        content: 'Hello from Lobby',
        timestamp: '2026-01-01T00:00:00.000Z',
      })
    })

    expect(await screen.findByText('Hello from Lobby')).toBeInTheDocument()
    expect(screen.getByText('[Lobby]')).toBeInTheDocument()

    fireEvent.change(screen.getByPlaceholderText(/Enter command/), {
      target: { value: 'say hi' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Send command' }))

    await waitFor(() => {
      expect(consoleMocks.sendConsoleCommand).toHaveBeenCalledTimes(1)
      expect(consoleMocks.sendConsoleCommand).toHaveBeenCalledWith('srv-1', 'say hi')
    })
  })

  it('focuses a single server pane and defaults command target to that server only', async () => {
    navigationMocks.searchParams = new URLSearchParams('ids=srv-1,srv-3')
    renderWithProviders(<MultiConsoleContent />)

    expect(await screen.findByRole('button', { name: /Skyblock/i })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Skyblock/i }))

    expect(await screen.findByText(/Focused: Skyblock/)).toBeInTheDocument()
    expect(screen.getByText(/Commands send only to Skyblock/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Broadcast all \(2\)/i })).toBeInTheDocument()
  })
})
