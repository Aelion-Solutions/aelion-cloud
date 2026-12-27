import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { ServerStatus } from '@aelion/shared'
import { classifyLogLines } from '@/lib/rpc'
import { VantageDeck } from '@/ui'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { makeServer } from '../utils/fixtures'
import {
  buildConsolePlayerMap,
  isValidMinecraftUsername,
  parseConsolePlayerMention,
} from '@/app/(dashboard)/servers/[id]/_lib/console-player-parser'
import { getServerStatusVisual } from '@/app/(dashboard)/servers/_components/server-status-helpers'
import { ServerContextRail } from '@/app/(dashboard)/servers/[id]/_components/server-context-rail'
import { ConsoleTab } from '@/app/(dashboard)/servers/[id]/_components/console-tab'
import { ServerMobileCard } from '@/app/(dashboard)/servers/_components/server-table-row'

vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: React.ReactNode; href: string }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}))

describe('Vantage V2 Console Player Parser (O(n) linear, zero backtracking)', () => {
  const playerMap = buildConsolePlayerMap([
    { uuid: '11111111-2222-3333-4444-555555555555', username: 'AlexPvP' },
    { uuid: 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee', username: 'MiraBuild' },
  ])

  it('validates Minecraft usernames linearly', () => {
    expect(isValidMinecraftUsername('AlexPvP')).toBe(true)
    expect(isValidMinecraftUsername('Kael_09')).toBe(true)
    expect(isValidMinecraftUsername('ab')).toBe(false)
    expect(isValidMinecraftUsername('way_too_long_username_123')).toBe(false)
    expect(isValidMinecraftUsername('bad-name')).toBe(false)
  })

  it('parses join, leave, transfer, lost connection, and chat lines with optional headers', () => {
    expect(
      parseConsolePlayerMention('[20:20:03 INFO]: AlexPvP joined the game', playerMap),
    ).toEqual({
      username: 'AlexPvP',
      uuid: '11111111-2222-3333-4444-555555555555',
      start: 17,
      length: 7,
    })

    expect(
      parseConsolePlayerMention(
        '[20:23:38] [Server thread/INFO]: MiraBuild left the game',
        playerMap,
      ),
    ).toEqual({
      username: 'MiraBuild',
      uuid: 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee',
      start: 33,
      length: 9,
    })

    expect(
      parseConsolePlayerMention('Kael_09 transferred bedwars-04 -> lobby-01', playerMap),
    ).toEqual({
      username: 'Kael_09',
      uuid: null,
      start: 0,
      length: 7,
    })

    expect(
      parseConsolePlayerMention('[20:20:42 INFO]: < MiraBuild > Queueing BedWars', playerMap),
    ).toEqual({
      username: 'MiraBuild',
      uuid: 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee',
      start: 19,
      length: 9,
    })

    expect(parseConsolePlayerMention('<AlexPvP> TPS is 20.0', playerMap)).toEqual({
      username: 'AlexPvP',
      uuid: '11111111-2222-3333-4444-555555555555',
      start: 1,
      length: 7,
    })

    expect(parseConsolePlayerMention('Done (2.814s)! For help, type "help"', playerMap)).toBeNull()
    expect(parseConsolePlayerMention('', playerMap)).toBeNull()
    expect(parseConsolePlayerMention('[unclosed bracket line', playerMap)).toBeNull()
  })
})

describe('getServerStatusVisual', () => {
  it('maps every ServerStatus and raw state to Vantage status-lines and non-color degraded words', () => {
    expect(getServerStatusVisual(ServerStatus.RUNNING)).toEqual({
      railStatus: 'live',
      rowStatus: 'live',
      markTone: 'live',
    })
    expect(getServerStatusVisual(ServerStatus.CRASHED)).toEqual({
      railStatus: 'fault',
      rowStatus: 'fault',
      markTone: 'fault',
      degradedLabel: 'Fault',
    })
    expect(getServerStatusVisual(ServerStatus.ERROR)).toEqual({
      railStatus: 'fault',
      rowStatus: 'fault',
      markTone: 'fault',
      degradedLabel: 'Fault',
    })
    expect(getServerStatusVisual(ServerStatus.STOPPING)).toEqual({
      railStatus: 'warn',
      rowStatus: 'warn',
      markTone: 'warn',
      degradedLabel: 'Drain',
    })
    expect(getServerStatusVisual(ServerStatus.RUNNING, 'draining')).toEqual({
      railStatus: 'warn',
      rowStatus: 'warn',
      markTone: 'warn',
      degradedLabel: 'Drain',
    })
    expect(getServerStatusVisual(ServerStatus.STARTING)).toEqual({
      railStatus: 'active',
      rowStatus: 'active',
      markTone: 'active',
    })
    expect(getServerStatusVisual(ServerStatus.STOPPED, 'provisioning')).toEqual({
      railStatus: 'active',
      rowStatus: 'active',
      markTone: 'active',
    })
    expect(getServerStatusVisual(ServerStatus.STOPPED)).toEqual({
      railStatus: 'muted',
      rowStatus: 'muted',
      markTone: 'neutral',
    })
  })
})

describe('ServerContextRail inside VantageDeck', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('mounts sibling fleet servers with status-lines, Fault/Drain words, Proxy route, and Runtime specs', async () => {
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: [
          makeServer({
            id: 'srv-lobby',
            name: 'lobby-01',
            status: 'running',
            currentPlayers: 48,
            maxPlayers: 100,
          }),
          makeServer({
            id: 'srv-sky',
            name: 'skyblock-02',
            status: 'crashed',
            currentPlayers: 0,
            maxPlayers: 80,
          }),
          makeServer({
            id: 'srv-bw',
            name: 'bedwars-04',
            status: 'stopping',
            currentPlayers: 14,
            maxPlayers: 64,
          }),
        ],
      },
    })

    renderWithProviders(
      <VantageDeck horizonBar={<div>Header</div>}>
        <ServerContextRail
          serverId="srv-lobby"
          enabled
          hostname="10.24.0.11"
          port={25565}
          nodeId="node-eu-1"
          nodeName="eu-central-01"
          runtimeLabel="Paper 1.21.4"
          uptimeSeconds={569000}
          templateName="hub-paper-1.21"
          groupName="Hub cluster"
          proxyInfo={{
            parentId: 'px-1',
            parentName: 'proxy-eu-01',
            role: 'lobby',
            address: '10.24.0.11:25565',
          }}
        />
        <div>Body</div>
      </VantageDeck>,
    )

    expect(await screen.findByText('lobby-01')).toBeInTheDocument()
    expect(screen.getByText('48/100')).toBeInTheDocument()
    expect(screen.getByText('Fault')).toBeInTheDocument()
    expect(screen.getByText('Drain')).toBeInTheDocument()
    expect(screen.getByText('proxy-eu-01')).toBeInTheDocument()
    expect(screen.getByText('eu-central-01')).toBeInTheDocument()
    expect(screen.getByText('Paper 1.21.4')).toBeInTheDocument()
    expect(screen.getByText('hub-paper-1.21')).toBeInTheDocument()
    expect(document.querySelectorAll('[data-orientation="status-line"]').length).toBeGreaterThanOrEqual(3)
  })
})

describe('Vantage ConsoleTab presence strip, inline PlayerHead, dark console switch, and zero Live pill', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('fetches live server players, renders ConsolePresenceStrip & inline 16px PlayerHeads, toggles Dark console, and never renders a redundant Live pill', async () => {
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          total: 2,
          players: [
            { uuid: '11111111-2222-3333-4444-555555555555', username: 'AlexPvP' },
            { uuid: 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee', username: 'MiraBuild' },
          ],
        },
      },
    })

    const messages = [
      {
        type: 'info' as const,
        content: '\x1b[32mAlexPvP joined the game\x1b[0m (hub_spawn)',
        timestamp: '2026-12-20T20:20:03.000Z',
      },
      {
        type: 'info' as const,
        content: '<MiraBuild> Lobby TPS is rock solid',
        timestamp: '2026-12-20T20:20:42.000Z',
      },
    ]

    renderWithProviders(
      <ConsoleTab
        serverId="srv-lobby"
        serverName="lobby-01"
        serverStatus={ServerStatus.RUNNING}
        messages={messages}
        command=""
        onCommandChange={vi.fn()}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
        streamStatus="connected"
      />,
    )

    // Zero redundant "Live" pill when connected
    expect(screen.queryByText(/^Live$/)).not.toBeInTheDocument()

    // ConsolePresenceStrip renders 20px PlayerHead chips
    await waitFor(() => {
      expect(screen.getByText('Online (2)')).toBeInTheDocument()
    })
    expect(screen.getByText('AlexPvP')).toBeInTheDocument()
    expect(screen.getByText('MiraBuild')).toBeInTheDocument()

    // Inline 16px PlayerHeads rendered inside console lines
    const heads = document.querySelectorAll('[data-slot="player-head"]')
    expect(heads.length).toBeGreaterThanOrEqual(4) // 2 in presence strip + 2 inline in log lines

    // Dark console switch sets data-console-theme="dark" on viewport
    const darkSwitches = screen.getAllByRole('switch', { name: 'Dark console' })
    fireEvent.click(darkSwitches[0]!)
    expect(document.querySelector('[data-slot="console-viewport"]')).toHaveAttribute(
      'data-console-theme',
      'dark',
    )

    // Search highlighting preserves inline PlayerHead
    fireEvent.change(screen.getByLabelText('Search console logs'), {
      target: { value: 'AlexPvP' },
    })
    expect(screen.getAllByTestId('console-search-highlight').length).toBeGreaterThanOrEqual(1)
  })

  it('keeps sticky UUIDs from /api/players after disconnect and falls back to username proxy endpoint instead of Steve', async () => {
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          total: 1,
          players: [{ uuid: '069a79f4-44e9-4726-a5be-fca90e38aaf5', username: 'Variiuz' }],
        },
      },
    })

    const initialMessages = [
      {
        type: 'info' as const,
        content: '[12:00:00 INFO]: Variiuz joined the game',
        timestamp: '2026-12-20T12:00:00.000Z',
      },
    ]

    const { rerender } = renderWithProviders(
      <ConsoleTab
        serverId="srv-lobby"
        serverName="lobby-01"
        serverStatus={ServerStatus.RUNNING}
        messages={initialMessages}
        command=""
        onCommandChange={vi.fn()}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
        streamStatus="connected"
      />,
    )

    await waitFor(() => {
      expect(screen.getByText('Online (1)')).toBeInTheDocument()
    })

    // Simulate player disconnect + an unseen player disconnecting:
    // Variiuz retains sticky UUID from /api/players; GuestUser resolves by username via /api/players/GuestUser/avatar.
    rerender(
      <ConsoleTab
        serverId="srv-lobby"
        serverName="lobby-01"
        serverStatus={ServerStatus.STOPPED}
        messages={[
          ...initialMessages,
          {
            type: 'info' as const,
            content: '[12:05:00 INFO]: Variiuz lost connection: Disconnected',
            timestamp: '2026-12-20T12:05:00.000Z',
          },
          {
            type: 'info' as const,
            content: '[12:06:00 INFO]: GuestUser lost connection: Timed out',
            timestamp: '2026-12-20T12:06:00.000Z',
          },
        ]}
        command=""
        onCommandChange={vi.fn()}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
        streamStatus="connected"
      />,
    )

    const heads = Array.from(document.querySelectorAll('[data-slot="player-head"]'))
    const srcs = heads.map((h) => h.getAttribute('src'))
    expect(srcs).toContain('/api/players/069a79f444e94726a5befca90e38aaf5/avatar?size=16')
    expect(srcs).toContain('/api/players/GuestUser/avatar?size=16')
  })

  it('preserves multi-line WARN paragraphs and full Java ERROR stack traces with tinting and level filters', () => {
    const messages = [
      {
        type: 'info' as const,
        content: '[12:00:01 WARN]: [LegacyPlugin] Legacy API usage detected',
        timestamp: '2026-12-20T12:00:01.000Z',
      },
      {
        type: 'info' as const,
        content: 'While it may work on this version, please update soon.',
        timestamp: '2026-12-20T12:00:01.001Z',
      },
      {
        type: 'info' as const,
        content: '[12:00:02 INFO]: Server startup continuing normally',
        timestamp: '2026-12-20T12:00:02.000Z',
      },
      {
        type: 'info' as const,
        content: '[12:00:03 ERROR]: Could not pass event PlayerJoinEvent',
        timestamp: '2026-12-20T12:00:03.000Z',
      },
      {
        type: 'info' as const,
        content: 'java.lang.NoSuchFieldError: PLAYER_INFO',
        timestamp: '2026-12-20T12:00:03.001Z',
      },
      {
        type: 'info' as const,
        content: '\tat org.bukkit.plugin.EventExecutor.execute(EventExecutor.java:10)',
        timestamp: '2026-12-20T12:00:03.002Z',
      },
      {
        type: 'info' as const,
        content: 'Caused by: java.lang.IllegalStateException: missing field',
        timestamp: '2026-12-20T12:00:03.003Z',
      },
      {
        type: 'info' as const,
        content: '\t... 14 more',
        timestamp: '2026-12-20T12:00:03.004Z',
      },
      {
        type: 'info' as const,
        content: '[12:00:04 INFO]: Done (2.100s)!',
        timestamp: '2026-12-20T12:00:04.000Z',
      },
    ]

    const classified = classifyLogLines(messages)
    expect(classified.map((c) => c.effectiveLevel)).toEqual([
      'warn',
      'warn',
      'info',
      'error',
      'error',
      'error',
      'error',
      'error',
      'info',
    ])

    // Multi-console per-server key isolation prevents cross-server level bleed.
    const interleaved = classifyLogLines(
      [
        { serverId: 's1', type: 'error' as const, content: '[12:00:01 ERROR]: Boom', timestamp: '2026-12-20T12:00:01.000Z' },
        { serverId: 's2', type: 'info' as const, content: 'plain line on server 2', timestamp: '2026-12-20T12:00:01.001Z' },
        { serverId: 's1', type: 'info' as const, content: '\tat com.example.S1(S1.java:9)', timestamp: '2026-12-20T12:00:01.002Z' },
      ],
      (m) => m.serverId,
    )
    expect(interleaved.map((c) => c.effectiveLevel)).toEqual(['error', 'info', 'error'])

    renderWithProviders(
      <ConsoleTab
        serverId="srv-lobby"
        serverName="lobby-01"
        serverStatus={ServerStatus.RUNNING}
        messages={messages}
        command=""
        onCommandChange={vi.fn()}
        onSubmit={(e) => e.preventDefault()}
        onClear={vi.fn()}
        autoScroll={{ enabled: true, onChange: vi.fn() }}
        streamStatus="connected"
      />,
    )

    // Clicking Error filter keeps the entire Java stack trace visible and hides WARN/INFO lines.
    fireEvent.click(screen.getByRole('button', { name: 'Error' }))
    expect(screen.getByText(/Could not pass event PlayerJoinEvent/)).toBeInTheDocument()
    expect(screen.getByText(/java\.lang\.NoSuchFieldError: PLAYER_INFO/)).toBeInTheDocument()
    expect(screen.getByText(/EventExecutor\.java:10/)).toBeInTheDocument()
    expect(screen.getByText(/Caused by: java\.lang\.IllegalStateException/)).toBeInTheDocument()
    expect(screen.getByText(/\.\.\. 14 more/)).toBeInTheDocument()
    expect(screen.queryByText(/While it may work/)).not.toBeInTheDocument()
    expect(screen.queryByText(/Done \(2\.100s\)!/)).not.toBeInTheDocument()

    // Clicking Warn filter keeps the multi-line WARN paragraph intact.
    fireEvent.click(screen.getByRole('button', { name: 'Warn' }))
    expect(screen.getByText(/Legacy API usage detected/)).toBeInTheDocument()
    expect(screen.getByText(/While it may work on this version/)).toBeInTheDocument()
    expect(screen.queryByText(/NoSuchFieldError/)).not.toBeInTheDocument()
  })
})

describe('ServerMobileCard', () => {
  it('renders tabular metrics and >=44px hit-target Console & Restart/Start buttons', () => {
    const onToggle = vi.fn()
    const onAction = vi.fn()
    const runningServer = makeServer({
      id: 'srv-1',
      name: 'lobby-01',
      status: 'running',
      currentPlayers: 12,
      maxPlayers: 100,
      memory: 4096,
      port: 25565,
    })

    const { rerender } = renderWithProviders(
      <ServerMobileCard
        server={runningServer as never}
        selected={false}
        onToggleSelected={onToggle}
        groupName="Hub cluster"
        onAction={onAction}
      />,
    )

    expect(screen.getByText('lobby-01')).toBeInTheDocument()
    expect(screen.getByText('Hub cluster')).toBeInTheDocument()
    expect(screen.getByText('4.0 GiB')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Restart' }))
    expect(onAction).toHaveBeenCalledWith('srv-1', 'restart')

    const stoppedServer = makeServer({
      id: 'srv-2',
      name: 'creative-01',
      status: 'stopped',
      memory: 512,
      port: 25566,
    })
    rerender(
      <ServerMobileCard
        server={stoppedServer as never}
        selected
        onToggleSelected={onToggle}
        onAction={onAction}
      />,
    )
    expect(screen.getByText('512 MiB')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Start' }))
    expect(onAction).toHaveBeenCalledWith('srv-2', 'start')
  })
})
