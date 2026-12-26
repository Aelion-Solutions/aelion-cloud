import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { ServerStatus } from '@aelion/shared'
import type { ConsoleMessage } from '@/lib/rpc'
import {
  ConsoleTab,
  buildConsoleLogFilename,
  findMatchRanges,
} from '@/app/(dashboard)/servers/[id]/_components/console-tab'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { ensureRadixDomMocks } from '../w2-admin/helpers'

describe('ConsoleTab power tools helpers', () => {
  it('finds non-overlapping match ranges linearly without regexes', () => {
    expect(findMatchRanges('Hello world hello', 'hello')).toEqual([
      { start: 0, end: 5 },
      { start: 12, end: 17 },
    ])
    expect(findMatchRanges('aaa', 'aa')).toEqual([{ start: 0, end: 2 }])
    expect(findMatchRanges('text', '')).toEqual([])
    expect(findMatchRanges('', 'a')).toEqual([])
  })

  it('builds sanitized console log filenames', () => {
    expect(buildConsoleLogFilename('Lobby #01 / EU')).toBe('Lobby-01-EU-console.log')
    expect(buildConsoleLogFilename('---')).toBe('server-console.log')
    expect(buildConsoleLogFilename(undefined)).toMatch(/^console-\d{4}-\d{2}-\d{2}T/)
  })
})

describe('ConsoleTab power tools UI', () => {
  const { apiMocks, toastMocks } = getTestMocks()
  const writeText = vi.fn()
  let lastDownloadName = ''

  const sampleMessages: ConsoleMessage[] = [
    {
      type: 'info',
      content: '\x1b[32mDone\x1b[0m \x1b[36mstarting\x1b[0m world lobby',
      timestamp: '2026-06-01T12:00:00.000Z',
    },
    {
      type: 'warn',
      content: '\x1b[33mSlow tick\x1b[0m warning on world',
      timestamp: '2026-06-01T12:00:01.000Z',
    },
    {
      type: 'error',
      content: '\x1b[31mDatabase connection failed\x1b[0m',
      timestamp: '2026-06-01T12:00:02.000Z',
    },
  ]

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    lastDownloadName = ''
    writeText.mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })
    vi.stubGlobal('URL', {
      createObjectURL: vi.fn(() => 'blob:console-export'),
      revokeObjectURL: vi.fn(),
    })
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      lastDownloadName = this.download
    })
    apiMocks.post.mockResolvedValue({ data: { data: { sent: true } } })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('highlights search matches across ANSI segments, toggles timestamps, copies errors, and downloads named log', async () => {
    renderWithProviders(
      <ConsoleTab
        serverId="srv-lobby-1"
        serverName="Lobby 01"
        serverStatus={ServerStatus.RUNNING}
        messages={sampleMessages}
        command=""
        onCommandChange={vi.fn()}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
      />,
    )

    // Timestamps visible by default and toggleable
    expect(screen.getAllByTestId('console-line-timestamp')).toHaveLength(3)
    const tsBtn = screen.getByRole('button', { name: 'Hide timestamps' })
    expect(tsBtn).toHaveAttribute('aria-pressed', 'true')
    fireEvent.click(tsBtn)
    expect(screen.queryAllByTestId('console-line-timestamp')).toHaveLength(0)
    expect(screen.getByRole('button', { name: 'Show timestamps' })).toHaveAttribute(
      'aria-pressed',
      'false',
    )

    // Search highlights match spanning two ANSI segments ("Done starting") while preserving colors
    const searchInput = screen.getByLabelText('Search console logs')
    fireEvent.change(searchInput, { target: { value: 'Done starting' } })
    const highlights = screen.getAllByTestId('console-search-highlight')
    expect(highlights.length).toBeGreaterThanOrEqual(2)
    expect(highlights.map((el) => el.textContent).join('')).toBe('Done starting')

    // Download Log uses sanitized <serverName>-console.log filename
    fireEvent.click(screen.getByRole('button', { name: 'Download logs' }))
    expect(lastDownloadName).toBe('Lobby-01-console.log')

    // Copy Errors copies only warn/error lines (timestamps off -> no brackets)
    fireEvent.click(screen.getByRole('button', { name: 'Copy errors' }))
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith(
        'Slow tick warning on world\nDatabase connection failed',
      )
      expect(toastMocks.success).toHaveBeenCalledWith('Copied 2 warning/error lines')
    })

    // Copy Errors failure toast
    writeText.mockRejectedValueOnce(new Error('denied'))
    fireEvent.click(screen.getByRole('button', { name: 'Copy errors' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to copy errors to clipboard')
    })
  })

  it('dispatches quick commands when running, disables when stopped, and submits server broadcasts', async () => {
    const onQuickCommand = vi.fn()
    const onCommandChange = vi.fn()

    const { rerender } = renderWithProviders(
      <ConsoleTab
        serverId="srv-lobby-1"
        serverName="Lobby 01"
        serverStatus={ServerStatus.RUNNING}
        messages={sampleMessages}
        command=""
        onCommandChange={onCommandChange}
        onQuickCommand={onQuickCommand}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: 'tps' }))
    expect(onQuickCommand).toHaveBeenCalledWith('tps')
    fireEvent.click(screen.getByRole('button', { name: 'whitelist list' }))
    expect(onQuickCommand).toHaveBeenCalledWith('whitelist list')

    // Open Broadcast modal and submit a Title broadcast with subtitle
    fireEvent.click(screen.getByRole('button', { name: 'Broadcast' }))
    expect(await screen.findByRole('heading', { name: 'Broadcast Message' })).toBeInTheDocument()

    fireEvent.click(screen.getByRole('combobox'))
    fireEvent.click(await screen.findByRole('option', { name: 'Screen Title' }))

    fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'Rebooting!' } })
    fireEvent.change(screen.getByLabelText('Subtitle (Optional)'), {
      target: { value: 'Back in 30s' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Send Broadcast' }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/servers/srv-lobby-1/broadcast', {
        type: 'title',
        message: 'Rebooting!',
        subtitle: 'Back in 30s',
      })
      expect(toastMocks.success).toHaveBeenCalledWith('Broadcast sent to Lobby 01')
    })

    // Broadcast error handling
    apiMocks.post.mockRejectedValueOnce(new Error('offline'))
    fireEvent.click(screen.getByRole('button', { name: 'Broadcast' }))
    fireEvent.change(await screen.findByLabelText('Message'), { target: { value: 'Hello all' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send Broadcast' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to send broadcast')
    })
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))

    // Fallback when onQuickCommand is omitted populates command input
    rerender(
      <ConsoleTab
        serverId="srv-lobby-1"
        serverName="Lobby 01"
        serverStatus={ServerStatus.RUNNING}
        messages={sampleMessages}
        command=""
        onCommandChange={onCommandChange}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: 'save-all' }))
    expect(onCommandChange).toHaveBeenCalledWith('save-all')

    // Stopped server disables quick commands and broadcast button
    rerender(
      <ConsoleTab
        serverId="srv-lobby-1"
        serverName="Lobby 01"
        serverStatus={ServerStatus.STOPPED}
        messages={[]}
        command=""
        onCommandChange={onCommandChange}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
      />,
    )

    expect(screen.getByRole('button', { name: 'tps' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Broadcast' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Copy errors' })).toBeDisabled()
  })
})
