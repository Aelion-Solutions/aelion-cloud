import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { ServerStatus } from '@aelion/shared'
import type { ConsoleMessage } from '@/lib/rpc'
import { ConsoleTab } from '@/app/(dashboard)/servers/[id]/_components/console-tab'
import { MultiConsoleContent } from '@/app/(dashboard)/servers/multi-console/multi-console-content'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { makeServer } from '../utils/fixtures'

const multiMocks = vi.hoisted(() => ({
  sendConsoleCommand: vi.fn(),
  streams: [] as Array<{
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
      callbacks: (typeof multiMocks.streams)[number]['callbacks'],
    ) => {
      multiMocks.streams.push({ serverId, callbacks })
    },
    sendConsoleCommand: multiMocks.sendConsoleCommand,
    disconnectRpc: vi.fn(),
  }
})

describe('Operator-grade ANSI ConsoleTab', () => {
  const { toastMocks } = getTestMocks()
  const writeText = vi.fn()

  const sampleMessages: ConsoleMessage[] = [
    {
      type: 'info',
      content: '\x1b[32mDone!\x1b[0m Listening on \x1b[1;36m25565\x1b[0m',
      timestamp: '2026-06-01T12:00:00.000Z',
    },
    {
      type: 'warn',
      content: '\x1b[33mSlow tick detected\x1b[0m (120ms)',
      timestamp: '2026-06-01T12:00:01.000Z',
    },
    {
      type: 'error',
      content: '\x1b[38;2;255;100;100mFatal plugin crash\x1b[0m',
      timestamp: '2026-06-01T12:00:02.000Z',
    },
    {
      type: 'command',
      content: '/stop',
      timestamp: '2026-06-01T12:00:03.000Z',
    },
  ]

  beforeEach(() => {
    vi.clearAllMocks()
    writeText.mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })
    vi.stubGlobal('URL', {
      createObjectURL: vi.fn(() => 'blob:console-log'),
      revokeObjectURL: vi.fn(),
    })
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('renders ANSI segments safely, filters by level and search with match counter, copies and downloads .log, and toggles wrap', async () => {
    const onReconnect = vi.fn()
    renderWithProviders(
      <ConsoleTab
        serverStatus={ServerStatus.RUNNING}
        messages={sampleMessages}
        command=""
        onCommandChange={vi.fn()}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
        streamStatus="reconnecting"
        streamError="Stream interrupted"
        onReconnect={onReconnect}
      />,
    )

    // Wave 1 status pill + reconnect banner preserved
    expect(screen.getByText('Reconnecting…')).toBeInTheDocument()
    expect(screen.getByText('Stream interrupted')).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole('button', { name: /Reconnect/i })[0]!)
    expect(onReconnect).toHaveBeenCalledTimes(1)

    // ANSI styles rendered as pure React spans with no raw escape sequences
    const doneSpan = screen.getByText('Done!')
    expect(doneSpan.className).toContain('text-emerald-400')
    const portSpan = screen.getByText('25565')
    expect(portSpan.className).toContain('text-cyan-400')
    expect(portSpan.className).toContain('font-semibold')
    const rgbSpan = screen.getByText('Fatal plugin crash')
    expect(rgbSpan).toHaveStyle({ color: 'rgb(255, 100, 100)' })

    // Level filter buttons + match counter
    fireEvent.click(screen.getByRole('button', { name: 'Warn' }))
    expect(screen.getByTestId('console-match-count')).toHaveTextContent('1 / 4 match')
    expect(screen.getByText('Slow tick detected')).toBeInTheDocument()
    expect(screen.queryByText('Fatal plugin crash')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Error' }))
    expect(screen.getByText('Fatal plugin crash')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Info' }))
    expect(screen.getByText('/stop')).toBeInTheDocument()
    expect(screen.getByText('Done!')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'All' }))

    // Search filters against ANSI-stripped content
    const searchInput = screen.getByLabelText('Search console logs')
    fireEvent.change(searchInput, { target: { value: '25565' } })
    expect(screen.getByTestId('console-match-count')).toHaveTextContent('1 / 4 match')

    // Copy filtered logs (strips ANSI)
    fireEvent.click(screen.getByRole('button', { name: 'Copy logs' }))
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith(expect.stringContaining('Done! Listening on 25565'))
      expect(toastMocks.success).toHaveBeenCalledWith('Copied 1 log line')
    })

    // Clipboard failure branch
    writeText.mockRejectedValueOnce(new Error('denied'))
    fireEvent.click(screen.getByRole('button', { name: 'Copy logs' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to copy logs to clipboard')
    })

    // Download .log
    fireEvent.click(screen.getByRole('button', { name: 'Download logs' }))
    expect(URL.createObjectURL).toHaveBeenCalled()
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:console-log')

    // Unmatched search + Reset filters
    fireEvent.change(searchInput, { target: { value: 'missing-needle' } })
    expect(screen.getByText(/No log lines match/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Reset filters' }))
    expect(screen.getByText('Fatal plugin crash')).toBeInTheDocument()

    // Clear search icon button
    fireEvent.change(searchInput, { target: { value: 'Slow' } })
    fireEvent.click(screen.getByRole('button', { name: 'Clear log search' }))
    expect(searchInput).toHaveValue('')

    // Line-wrap toggle
    const wrapBtn = screen.getByRole('button', { name: 'Disable line wrap' })
    expect(wrapBtn).toHaveAttribute('aria-pressed', 'true')
    fireEvent.click(wrapBtn)
    expect(screen.getByRole('button', { name: 'Enable line wrap' })).toHaveAttribute(
      'aria-pressed',
      'false',
    )
  })

  it('pauses auto-scroll when scrolled up, shows Jump to latest button, and re-enables when clicked or scrolled to bottom', () => {
    const onAutoScrollChange = vi.fn()
    const { container, rerender } = renderWithProviders(
      <ConsoleTab
        serverStatus={ServerStatus.RUNNING}
        messages={sampleMessages}
        command=""
        onCommandChange={vi.fn()}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: onAutoScrollChange }}
      />,
    )

    const viewport = container.querySelector(
      '[data-slot="scroll-area-viewport"]',
    ) as HTMLDivElement
    expect(viewport).not.toBeNull()

    Object.defineProperty(viewport, 'scrollHeight', { value: 1000, configurable: true })
    Object.defineProperty(viewport, 'clientHeight', { value: 300, configurable: true })

    // Simulate user scrolling up to inspect a stacktrace
    viewport.scrollTop = 200
    fireEvent.scroll(viewport)
    expect(onAutoScrollChange).toHaveBeenCalledWith(false)

    // Rerender with autoScroll disabled -> floating "Jump to latest" button appears
    rerender(
      <ConsoleTab
        serverStatus={ServerStatus.RUNNING}
        messages={sampleMessages}
        command=""
        onCommandChange={vi.fn()}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: false, onChange: onAutoScrollChange }}
      />,
    )

    const jumpBtn = screen.getByRole('button', { name: /Jump to latest/i })
    expect(jumpBtn).toBeInTheDocument()
    fireEvent.click(jumpBtn)
    expect(onAutoScrollChange).toHaveBeenCalledWith(true)
    expect(viewport.scrollTop).toBe(1000)

    // Scrolling back to bottom while paused also re-enables auto-scroll
    onAutoScrollChange.mockClear()
    viewport.scrollTop = 690
    fireEvent.scroll(viewport)
    expect(onAutoScrollChange).toHaveBeenCalledWith(true)
  })
})

describe('MultiConsoleContent ANSI, search, wrap, copy, and smart auto-scroll', () => {
  const { apiMocks, toastMocks, navigationMocks } = getTestMocks()
  const writeText = vi.fn()

  beforeEach(() => {
    vi.clearAllMocks()
    multiMocks.streams = []
    writeText.mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })
    navigationMocks.searchParams = new URLSearchParams('ids=srv-1')
    apiMocks.get.mockResolvedValue({
      data: {
        data: [
          makeServer({ id: 'srv-1', name: 'Lobby', status: 'running', managementType: 'standalone' }),
        ],
      },
    })
  })

  it('renders ANSI output and supports search, wrap toggle, copy logs, and Jump to latest', async () => {
    const { container } = renderWithProviders(<MultiConsoleContent />)
    expect(await screen.findByRole('heading', { name: 'Multi Console' })).toBeInTheDocument()

    await waitFor(() => {
      expect(multiMocks.streams.length).toBeGreaterThanOrEqual(1)
    })

    const lobbyStream = multiMocks.streams.find((s) => s.serverId === 'srv-1')
    act(() => {
      lobbyStream?.callbacks.onOutput?.({
        type: 'info',
        content: '\x1b[36mPlayer joined\x1b[0m',
        timestamp: '2026-06-01T12:00:00.000Z',
      })
      lobbyStream?.callbacks.onOutput?.({
        type: 'error',
        content: '\x1b[31mTimeout error\x1b[0m',
        timestamp: '2026-06-01T12:00:01.000Z',
      })
    })

    const joinedSpan = await screen.findByText('Player joined')
    expect(joinedSpan.className).toContain('text-cyan-400')

    // Search filters visible lines
    const searchInput = screen.getByLabelText('Search console logs')
    fireEvent.change(searchInput, { target: { value: 'Timeout' } })
    expect(screen.getByText('1 / 2')).toBeInTheDocument()
    expect(screen.queryByText('Player joined')).not.toBeInTheDocument()

    // Copy filtered visible line
    fireEvent.click(screen.getByRole('button', { name: 'Copy logs' }))
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith(expect.stringContaining('[Lobby] Timeout error'))
      expect(toastMocks.success).toHaveBeenCalledWith('Copied 1 log line')
    })

    // No match state + Clear search button
    fireEvent.change(searchInput, { target: { value: 'nope' } })
    expect(screen.getByText(/No log lines match/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }))
    expect(screen.getByText('Player joined')).toBeInTheDocument()

    // Wrap toggle
    fireEvent.click(screen.getByRole('button', { name: 'Disable line wrap' }))
    expect(screen.getByRole('button', { name: 'Enable line wrap' })).toHaveAttribute(
      'aria-pressed',
      'false',
    )

    // Smart auto-scroll pauses on scroll up and shows Jump to latest
    const viewport = container.querySelector(
      '[data-slot="scroll-area-viewport"]',
    ) as HTMLDivElement
    Object.defineProperty(viewport, 'scrollHeight', { value: 900, configurable: true })
    Object.defineProperty(viewport, 'clientHeight', { value: 300, configurable: true })
    viewport.scrollTop = 100
    fireEvent.scroll(viewport)

    const jumpBtn = await screen.findByRole('button', { name: /Jump to latest/i })
    fireEvent.click(jumpBtn)
    expect(screen.queryByRole('button', { name: /Jump to latest/i })).not.toBeInTheDocument()
  })
})
