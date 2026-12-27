import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import {
  ConsolePresenceStrip,
  ConsolePrompt,
  ConsoleToolbar,
  ConsoleViewport,
  type ConsoleLogLine,
} from '@/ui'

const sampleLines: ConsoleLogLine[] = [
  {
    id: '1',
    timestamp: '20:21:49',
    level: 'info',
    message: 'AlexPvP joined the game',
    playerUuid: '550e8400-e29b-41d4-a716-446655440000',
    playerName: 'AlexPvP',
  },
  {
    id: '2',
    timestamp: '20:22:10',
    level: 'warn',
    message: 'Server overloaded: running 48 ticks behind',
  },
  {
    id: '3',
    timestamp: '20:22:30',
    level: 'error',
    message: 'Chunk write failed on region r.0.0.mca',
  },
  {
    id: '4',
    timestamp: '20:22:45',
    level: 'ok',
    message: 'World save completed',
  },
]

describe('@/ui console components', () => {
  it('renders ConsoleViewport with inline PlayerHead, Chalk/Obsidian data-console-theme override, and degraded-only InlineNotice', () => {
    const onReconnect = vi.fn()
    const { rerender } = render(
      <ConsoleViewport
        lines={sampleLines}
        consoleTheme="auto"
        connectionState="connected"
      />,
    )

    const viewport = document.querySelector('[data-slot="console-viewport"]')
    expect(viewport).not.toHaveAttribute('data-console-theme')
    expect(screen.getByText('AlexPvP joined the game')).toBeInTheDocument()
    expect(screen.getByText('20:21:49')).toBeInTheDocument()
    expect(screen.getByText('INFO')).toBeInTheDocument()
    expect(screen.getByText('WARN')).toBeInTheDocument()
    expect(screen.getByText('ERR')).toBeInTheDocument()
    expect(screen.getByText('OK')).toBeInTheDocument()

    // Inline 16px PlayerHead rendered for player log line
    const head = document.querySelector('[data-slot="player-head"]')
    expect(head).toHaveAttribute('width', '16')

    // Zero redundant "Live" pill when connected
    expect(screen.queryByText(/Live/i)).not.toBeInTheDocument()
    expect(document.querySelector('[data-slot="inline-notice"]')).toBeNull()

    // Force-dark console override + reconnecting notice with Retry CTA
    rerender(
      <ConsoleViewport
        lines={[]}
        consoleTheme="dark"
        connectionState="reconnecting"
        onReconnect={onReconnect}
        wrapLines
        showTimestamps={false}
      />,
    )
    expect(viewport).toHaveAttribute('data-console-theme', 'dark')
    expect(screen.getByText('Reconnecting console stream')).toBeInTheDocument()
    expect(screen.getByText('Waiting for server output')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
    expect(onReconnect).toHaveBeenCalledTimes(1)

    // Error & disconnected notice variants
    rerender(<ConsoleViewport lines={sampleLines} connectionState="error" />)
    expect(screen.getByText('Console stream error')).toBeInTheDocument()

    rerender(<ConsoleViewport lines={sampleLines} connectionState="disconnected" />)
    expect(screen.getByText('Console stream disconnected')).toBeInTheDocument()
  })

  it('renders ConsoleToolbar with level filters, search, Broadcast, bordered view toggles, Dark console switch, and mobile overflow', () => {
    const onLevelChange = vi.fn()
    const onSearchChange = vi.fn()
    const onTimestamps = vi.fn()
    const onWrap = vi.fn()
    const onAutoScroll = vi.fn()
    const onBroadcast = vi.fn()
    const onDarkConsole = vi.fn()

    render(
      <ConsoleToolbar
        levelFilter="all"
        onLevelFilterChange={onLevelChange}
        searchQuery=""
        onSearchQueryChange={onSearchChange}
        showTimestamps
        onShowTimestampsChange={onTimestamps}
        wrapLines={false}
        onWrapLinesChange={onWrap}
        autoScroll
        onAutoScrollChange={onAutoScroll}
        onBroadcast={onBroadcast}
        darkConsole={false}
        onDarkConsoleChange={onDarkConsole}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Warn' }))
    expect(onLevelChange).toHaveBeenCalledWith('warn')

    fireEvent.change(screen.getByLabelText('Filter logs'), { target: { value: 'overloaded' } })
    expect(onSearchChange).toHaveBeenCalledWith('overloaded')

    fireEvent.click(screen.getByRole('button', { name: 'Broadcast' }))
    expect(onBroadcast).toHaveBeenCalledTimes(1)

    // Consistently bordered toggles
    const wrapBtn = screen.getByRole('button', { name: 'Wrap' })
    expect(wrapBtn.className).toContain('border')
    fireEvent.click(wrapBtn)
    expect(onWrap).toHaveBeenCalledWith(true)

    fireEvent.click(screen.getByRole('button', { name: 'Timestamps' }))
    expect(onTimestamps).toHaveBeenCalledWith(false)

    fireEvent.click(screen.getByRole('button', { name: 'Auto-scroll' }))
    expect(onAutoScroll).toHaveBeenCalledWith(false)

    // Dark console switch
    fireEvent.click(screen.getByRole('switch', { name: 'Dark console' }))
    expect(onDarkConsole).toHaveBeenCalledWith(true)

    // Mobile overflow popover opens & closes on Escape
    fireEvent.click(screen.getByRole('button', { name: 'Console view options' }))
    expect(screen.getByRole('dialog', { name: 'Console display options' })).toBeInTheDocument()
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(screen.queryByRole('dialog', { name: 'Console display options' })).not.toBeInTheDocument()
  })

  it('renders ConsolePresenceStrip with 20px PlayerHead chips, +N overflow, click callback, and empty state', () => {
    const onSelect = vi.fn()
    const players = [
      { uuid: '550e8400-e29b-41d4-a716-446655440000', username: 'AlexPvP' },
      { uuid: '660e8400-e29b-41d4-a716-446655440111', username: 'NoraMC' },
      { uuid: '770e8400-e29b-41d4-a716-446655440222', username: 'Kael' },
    ]

    const { rerender } = render(
      <ConsolePresenceStrip
        players={players}
        totalCount={48}
        maxVisible={2}
        onSelectPlayer={onSelect}
      />,
    )

    expect(screen.getByText('Online (48)')).toBeInTheDocument()
    expect(screen.getByText('+46')).toBeInTheDocument()
    const heads = document.querySelectorAll('[data-slot="player-head"]')
    expect(heads).toHaveLength(2)
    expect(heads[0]).toHaveAttribute('width', '20')

    fireEvent.click(screen.getByRole('button', { name: 'AlexPvP' }))
    expect(onSelect).toHaveBeenCalledWith(players[0])

    // Read-only chips (no click handler) + empty state
    rerender(<ConsolePresenceStrip players={players.slice(0, 1)} />)
    expect(screen.getByText('Online (1)')).toBeInTheDocument()

    rerender(<ConsolePresenceStrip players={[]} />)
    expect(screen.getByText('No players connected')).toBeInTheDocument()
  })

  it('submits commands, fires quick-command chips, and navigates ArrowUp/ArrowDown history in ConsolePrompt', () => {
    const onSubmit = vi.fn()
    const onChange = vi.fn()

    const { rerender } = render(
      <ConsolePrompt
        value="say hello"
        onChange={onChange}
        onSubmit={onSubmit}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    expect(onSubmit).toHaveBeenCalledWith('say hello')

    fireEvent.click(screen.getByRole('button', { name: 'tps' }))
    expect(onSubmit).toHaveBeenCalledWith('tps')

    // ArrowUp recalls most recent submitted command ("tps"), ArrowDown clears back
    const input = screen.getByLabelText('Server command')
    fireEvent.keyDown(input, { key: 'ArrowUp' })
    expect(onChange).toHaveBeenCalledWith('tps')

    fireEvent.keyDown(input, { key: 'ArrowUp' })
    expect(onChange).toHaveBeenCalledWith('say hello')

    fireEvent.keyDown(input, { key: 'ArrowDown' })
    expect(onChange).toHaveBeenCalledWith('tps')

    fireEvent.keyDown(input, { key: 'ArrowDown' })
    expect(onChange).toHaveBeenCalledWith('')

    // Disabled state prevents empty submit
    rerender(<ConsolePrompt value="" onChange={onChange} onSubmit={onSubmit} disabled />)
    expect(screen.getByRole('button', { name: 'Send' })).toBeDisabled()
  })
})
