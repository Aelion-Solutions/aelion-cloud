import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { QueryClient } from '@tanstack/react-query'
import { CommandPalette, openCommandPalette } from '@/components/layout/command-palette'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { testAdmin, testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import { ensureRadixDomMocks } from '../w2-admin/helpers'

vi.mock('next-themes', () => ({
  ThemeProvider: ({ children }: { children: React.ReactNode }) => children,
  useTheme: () => ({
    resolvedTheme: 'dark',
    theme: 'dark',
    setTheme: vi.fn(),
  }),
}))

describe('CommandPalette live player search', () => {
  const { apiMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    seedAuthUser(testAdmin)
  })

  it('reads cached players and lets admins jump to /players?search=<name> or /servers/<serverId>', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    queryClient.setQueryData(['players'], {
      total: 1,
      players: [
        {
          uuid: 'player-uuid-1',
          username: 'NotchDev',
          serverId: 'srv-lobby-1',
          serverName: 'Lobby-01',
          groupName: 'Lobby',
          pingMs: 28,
        },
      ],
    })

    renderWithProviders(<CommandPalette />, { queryClient })
    act(() => {
      openCommandPalette()
    })

    expect(await screen.findByText('NotchDev')).toBeInTheDocument()
    expect(screen.getByText('NotchDev → Lobby-01')).toBeInTheDocument()

    // Jump to /players?search=<name>
    fireEvent.click(screen.getByText('NotchDev'))
    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/players?search=NotchDev')
    })

    // Reopen and jump straight to player's server
    act(() => {
      openCommandPalette()
    })
    fireEvent.click(await screen.findByText('NotchDev → Lobby-01'))
    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/servers/srv-lobby-1')
    })
  })

  it('fetches /api/players once when palette opens with empty cache and respects RBAC', async () => {
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          total: 1,
          players: [
            {
              uuid: 'player-uuid-2',
              username: 'FetchedHero',
              serverId: 'srv-2',
              serverName: 'Arena-02',
              pingMs: 42,
            },
          ],
        },
      },
    })

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const { unmount } = renderWithProviders(<CommandPalette />, { queryClient })
    act(() => {
      openCommandPalette()
    })

    expect(await screen.findByText('FetchedHero')).toBeInTheDocument()
    expect(apiMocks.get).toHaveBeenCalledWith('/api/players')
    unmount()

    // User without servers.read does not fetch or display players
    vi.clearAllMocks()
    seedAuthUser({ ...testUser, permissions: ['nodes.read'] })
    const restrictedClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    restrictedClient.setQueryData(['players'], {
      total: 1,
      players: [
        {
          uuid: 'player-uuid-3',
          username: 'SecretPlayer',
          serverId: 'srv-3',
          serverName: 'Secret-01',
        },
      ],
    })
    renderWithProviders(<CommandPalette />, { queryClient: restrictedClient })
    act(() => {
      openCommandPalette()
    })

    expect(await screen.findByText('Dashboard')).toBeInTheDocument()
    expect(screen.queryByText('SecretPlayer')).not.toBeInTheDocument()
    expect(apiMocks.get).not.toHaveBeenCalled()
  })
})
