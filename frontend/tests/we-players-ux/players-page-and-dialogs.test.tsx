import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import PlayersPage from '@/app/(dashboard)/players/page'
import { TransferPlayerDialog } from '@/app/(dashboard)/players/_components/transfer-player-dialog'
import { KickPlayerDialog } from '@/app/(dashboard)/players/_components/kick-player-dialog'
import {
  computePlayerStats,
  formatConnectedDuration,
  getPingPresentation,
  getPlayerInitials,
  shortUuid,
} from '@/app/(dashboard)/players/_components/player-helpers'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import type { LivePlayer } from '@/types/api-responses'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { testAdmin, testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import { ensureRadixDomMocks } from '../w2-admin/helpers'

const samplePlayers: LivePlayer[] = [
  {
    uuid: '550e8400-e29b-41d4-a716-446655440000',
    username: 'AlexCraft',
    serverId: 'srv-lobby-1',
    serverName: 'Lobby-01',
    groupId: 'grp-lobby',
    groupName: 'Lobby Pool',
    proxyServerId: 'srv-proxy-1',
    proxyServerName: 'Velocity-EU',
    pingMs: 32,
    protocolVersion: 767,
    connectedAt: new Date(Date.now() - 18 * 60 * 1000).toISOString(),
  },
  {
    uuid: '660e8400-e29b-41d4-a716-446655440111',
    username: 'SkyRunner',
    serverId: 'srv-sky-1',
    serverName: 'Skywars-01',
    groupId: 'grp-sky',
    groupName: 'Skywars',
    proxyServerName: 'Velocity-NA',
    pingMs: 112,
    connectedAt: new Date(Date.now() - 95 * 60 * 1000).toISOString(),
  },
  {
    uuid: '770e8400-e29b-41d4-a716-446655440222',
    username: 'LagKnight',
    serverId: 'srv-surv-1',
    serverName: 'Survival-01',
    pingMs: 210,
    connectedAt: null,
  },
]

describe('player-helpers', () => {
  it('computes ping badges across green, amber, red, and unavailable ranges', () => {
    expect(getPingPresentation(25)).toMatchObject({ label: '25ms', available: true })
    expect(getPingPresentation(25).className).toContain('emerald')

    expect(getPingPresentation(60).className).toContain('amber')
    expect(getPingPresentation(150).className).toContain('amber')

    expect(getPingPresentation(151).className).toContain('red')

    expect(getPingPresentation(-1)).toMatchObject({ label: '—', available: false })
    expect(getPingPresentation(null)).toMatchObject({ label: '—', available: false })
    expect(getPingPresentation(undefined)).toMatchObject({ label: '—', available: false })
  })

  it('formats connected durations, short UUIDs, initials, and overview stats cleanly', () => {
    const now = Date.parse('2026-12-26T12:00:00.000Z')
    expect(formatConnectedDuration(null, now)).toBe('—')
    expect(formatConnectedDuration('not-a-date', now)).toBe('—')
    expect(formatConnectedDuration('2026-12-26T11:59:30.000Z', now)).toBe('<1m')
    expect(formatConnectedDuration('2026-12-26T11:45:00.000Z', now)).toBe('15m')
    expect(formatConnectedDuration('2026-12-26T10:00:00.000Z', now)).toBe('2h')
    expect(formatConnectedDuration('2026-12-26T09:30:00.000Z', now)).toBe('2h 30m')
    expect(formatConnectedDuration('2026-12-24T12:00:00.000Z', now)).toBe('2d')
    expect(formatConnectedDuration('2026-12-24T09:00:00.000Z', now)).toBe('2d 3h')

    expect(shortUuid('550e8400-e29b-41d4-a716-446655440000')).toBe('550e8400…')
    expect(shortUuid('short')).toBe('short')
    expect(shortUuid('')).toBe('—')

    expect(getPlayerInitials('AlexCraft')).toBe('AL')
    expect(getPlayerInitials('  ')).toBe('?')

    expect(computePlayerStats(samplePlayers, 3)).toEqual({
      totalOnline: 3,
      activeServers: 3,
      activeGroups: 2,
      averagePingMs: 118,
    })
    expect(computePlayerStats([], 0)).toEqual({
      totalOnline: 0,
      activeServers: 0,
      activeGroups: 0,
      averagePingMs: null,
    })
  })
})

describe('PlayersPage, sidebar navigation, and Transfer/Kick dialogs', () => {
  const { apiMocks, toastMocks, navigationMocks } = getTestMocks()
  const writeText = vi.fn()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    navigationMocks.searchParams = new URLSearchParams()
    seedAuthUser(testAdmin)
    writeText.mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/players')) {
        return { data: { data: { total: samplePlayers.length, players: samplePlayers } } }
      }
      if (url === '/api/servers') {
        return {
          data: {
            data: [
              { id: 'srv-lobby-1', name: 'Lobby-01' },
              { id: 'srv-sky-1', name: 'Skywars-01' },
            ],
          },
        }
      }
      if (url === '/api/groups') {
        return {
          data: {
            data: [
              { id: 'grp-lobby', name: 'Lobby Pool' },
              { id: 'grp-sky', name: 'Skywars' },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })
    apiMocks.post.mockResolvedValue({ data: { data: { transferred: true, target: 'Skywars-01', kicked: true } } })
  })

  it('shows Players link under Infrastructure in sidebar', () => {
    renderWithProviders(
      <LayoutSidebar>
        <div>content</div>
      </LayoutSidebar>,
    )

    const links = screen.getAllByRole('link', { name: 'Players' })
    expect(links.length).toBeGreaterThanOrEqual(1)
    for (const link of links) {
      expect(link).toHaveAttribute('href', '/players')
    }
  })

  it('renders live players directory, online counter, ping badges, UUID copy, search/filter query params, and modals', async () => {
    renderWithProviders(<PlayersPage />)

    expect(await screen.findByText('3 online')).toBeInTheDocument()
    expect(screen.getAllByText('AlexCraft').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('Lobby-01').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('Lobby Pool').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('Velocity-EU').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('32ms').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('112ms').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('210ms').length).toBeGreaterThanOrEqual(1)

    // Copy UUID button
    const copyBtns = screen.getAllByRole('button', { name: 'Copy UUID for AlexCraft' })
    fireEvent.click(copyBtns[0]!)
    expect(writeText).toHaveBeenCalledWith('550e8400-e29b-41d4-a716-446655440000')

    // Search triggers filtered /api/players?search=... and uses concise 'matching' metric label
    const searchInput = screen.getByLabelText('Search players')
    fireEvent.change(searchInput, { target: { value: 'Alex' } })
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/players?search=Alex')
    })
    expect(screen.getByText('matching')).toBeInTheDocument()
    expect(screen.queryByText(/matching \(\d+\)/)).not.toBeInTheDocument()

    // Filter by server and group dropdowns
    fireEvent.click(screen.getByRole('combobox', { name: 'Filter by server' }))
    fireEvent.click(await screen.findByRole('option', { name: 'Lobby-01' }))
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/players?search=Alex&serverId=srv-lobby-1')
    })

    fireEvent.click(screen.getByRole('combobox', { name: 'Filter by group' }))
    fireEvent.click(await screen.findByRole('option', { name: 'Lobby Pool' }))
    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith(
        '/api/players?search=Alex&serverId=srv-lobby-1&groupId=grp-lobby',
      )
    })

    // Clear all filters
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }))
    expect(searchInput).toHaveValue('')

    // Refresh button triggers refetch
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    // Open Transfer modal from row button
    const transferButtons = await screen.findAllByRole('button', { name: 'Transfer' })
    fireEvent.click(transferButtons[0]!)
    expect(await screen.findByRole('heading', { name: 'Transfer Player' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))

    // Also open Transfer & Kick from mobile card buttons (second instance)
    if (transferButtons.length > 1) {
      fireEvent.click(transferButtons[transferButtons.length - 1]!)
      expect(await screen.findByRole('heading', { name: 'Transfer Player' })).toBeInTheDocument()
      fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    }

    // Open Kick modal from row button
    const kickButtons = await screen.findAllByRole('button', { name: 'Kick' })
    fireEvent.click(kickButtons[0]!)
    expect(await screen.findByRole('heading', { name: 'Kick Player' })).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Reason (Optional)'), {
      target: { value: 'Maintenance' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Kick Player' }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/players/550e8400-e29b-41d4-a716-446655440000/kick',
        { reason: 'Maintenance' },
      )
      expect(toastMocks.success).toHaveBeenCalledWith('Kicked AlexCraft from the network')
    })
  })

  it('pre-fills search from URL ?search= parameter and renders graceful empty states for 0 players and 404', async () => {
    navigationMocks.searchParams = new URLSearchParams('search=GhostPlayer')
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/players')) {
        return { data: { data: { total: 0, players: [] } } }
      }
      return { data: { data: [] } }
    })

    const { unmount } = renderWithProviders(<PlayersPage />)
    expect(await screen.findByText('No matching players')).toBeInTheDocument()
    expect(screen.getByLabelText('Search players')).toHaveValue('GhostPlayer')
    const zeroOnlineBadge = screen.getByText('0 online')
    expect(zeroOnlineBadge.className).toContain('text-muted-foreground')
    expect(zeroOnlineBadge.className).not.toContain('emerald')

    fireEvent.click(screen.getAllByRole('button', { name: 'Clear filters' })[0]!)
    expect(await screen.findByText('No players online')).toBeInTheDocument()
    unmount()

    // 404 from /api/players renders graceful empty state instead of error screen
    navigationMocks.searchParams = new URLSearchParams()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/players')) {
        throw { response: { status: 404 } }
      }
      return { data: { data: [] } }
    })

    renderWithProviders(<PlayersPage />)
    expect(await screen.findByText('No players online')).toBeInTheDocument()
  })

  it('handles 403 forbidden, permission denied, read-only user, and API error states', async () => {
    // Missing servers.read permission
    seedAuthUser({ ...testUser, permissions: [] })
    const { unmount } = renderWithProviders(<PlayersPage />)
    expect(
      await screen.findByText(/You don't have permission to view online players/i),
    ).toBeInTheDocument()
    unmount()

    // User with servers.read but NOT servers.execute sees disabled Transfer & Kick buttons
    seedAuthUser({ ...testUser, permissions: ['servers.read'] })
    const { unmount: unmount2 } = renderWithProviders(<PlayersPage />)
    expect(await screen.findByText('3 online')).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Transfer' })[0]).toBeDisabled()
    expect(screen.getAllByRole('button', { name: 'Kick' })[0]).toBeDisabled()
    unmount2()

    // Non-admin operator with servers.read + servers.execute sees enabled Transfer & Kick buttons
    seedAuthUser({ ...testUser, permissions: ['servers.read', 'servers.execute'] })
    const { unmount: unmount3 } = renderWithProviders(<PlayersPage />)
    const onlineBadge = await screen.findByText('3 online')
    expect(onlineBadge.className).toContain('emerald')
    for (const btn of screen.getAllByRole('button', { name: 'Transfer' })) {
      expect(btn).toBeEnabled()
    }
    for (const btn of screen.getAllByRole('button', { name: 'Kick' })) {
      expect(btn).toBeEnabled()
    }
    unmount3()

    // 500 error shows error panel
    seedAuthUser(testAdmin)
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/players')) {
        throw new Error('Upstream failure')
      }
      return { data: { data: [] } }
    })
    renderWithProviders(<PlayersPage />)
    expect(await screen.findByText('Failed to load players')).toBeInTheDocument()
  })

  it('transfers a player to a Target Server or Target Group and handles API errors', async () => {
    const onOpenChange = vi.fn()
    const { rerender } = renderWithProviders(
      <TransferPlayerDialog
        open
        onOpenChange={onOpenChange}
        player={samplePlayers[0]!}
        servers={[
          { id: 'srv-lobby-1', name: 'Lobby-01' },
          { id: 'srv-sky-1', name: 'Skywars-01' },
        ]}
        groups={[
          { id: 'grp-lobby', name: 'Lobby Pool' },
          { id: 'grp-sky', name: 'Skywars' },
        ]}
      />,
    )

    // Submit disabled until target selected
    expect(screen.getByRole('button', { name: 'Transfer Player' })).toBeDisabled()

    // Select Target Server
    fireEvent.click(screen.getByRole('combobox'))
    fireEvent.click(await screen.findByRole('option', { name: 'Skywars-01' }))
    fireEvent.click(screen.getByRole('button', { name: 'Transfer Player' }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/players/550e8400-e29b-41d4-a716-446655440000/transfer',
        { targetServerId: 'srv-sky-1' },
      )
      expect(toastMocks.success).toHaveBeenCalledWith('Transferred AlexCraft to Skywars-01')
    })

    // Switch to Target Group mode and test error branch
    apiMocks.post.mockRejectedValueOnce(new Error('Target offline'))
    rerender(
      <TransferPlayerDialog
        open
        onOpenChange={onOpenChange}
        player={samplePlayers[1]!}
        servers={[]}
        groups={[{ id: 'grp-lobby', name: 'Lobby Pool' }]}
      />,
    )

    fireEvent.click(screen.getByRole('radio', { name: 'Target Group' }))
    fireEvent.click(screen.getByRole('combobox'))
    fireEvent.click(await screen.findByRole('option', { name: 'Lobby Pool' }))
    fireEvent.click(screen.getByRole('button', { name: 'Transfer Player' }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/players/660e8400-e29b-41d4-a716-446655440111/transfer',
        { targetGroupId: 'grp-lobby' },
      )
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to transfer SkyRunner')
    })
  })

  it('kicks a player without optional reason and handles kick failure', async () => {
    const onOpenChange = vi.fn()
    apiMocks.post.mockRejectedValueOnce(new Error('Player left'))

    renderWithProviders(
      <KickPlayerDialog
        open
        onOpenChange={onOpenChange}
        player={samplePlayers[2]!}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Kick Player' }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/players/770e8400-e29b-41d4-a716-446655440222/kick',
        {},
      )
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to kick LagKnight')
    })
  })
})
