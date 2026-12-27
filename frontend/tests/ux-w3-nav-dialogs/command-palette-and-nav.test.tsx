import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { QueryClient } from '@tanstack/react-query'
import { CommandPalette, openCommandPalette } from '@/components/layout/command-palette'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import { useUnsavedChangesStore } from '@/stores/unsaved-changes'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { testAdmin, testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import { ensureRadixDomMocks } from '../w2-admin/helpers'

const themeMocks = vi.hoisted(() => ({
  resolvedTheme: 'dark' as 'dark' | 'light',
  setTheme: vi.fn(),
}))

vi.mock('next-themes', () => ({
  ThemeProvider: ({ children }: { children: React.ReactNode }) => children,
  useTheme: () => ({
    resolvedTheme: themeMocks.resolvedTheme,
    theme: themeMocks.resolvedTheme,
    setTheme: themeMocks.setTheme,
  }),
}))

describe('HorizonBar discoverability, Administration nav, and CommandPalette with PlayerHead', () => {
  const { navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    themeMocks.resolvedTheme = 'dark'
    useUnsavedChangesStore.getState().clearUnsavedChanges()
    seedAuthUser(testAdmin)
  })

  it('shows Administration nav link in HorizonBar and opens CommandPalette from Search button', async () => {
    renderWithProviders(
      <>
        <LayoutSidebar>
          <div>Dashboard body</div>
        </LayoutSidebar>
        <CommandPalette />
      </>,
    )

    const adminLinks = screen.getAllByRole('link', { name: 'Administration' })
    expect(adminLinks).toHaveLength(1)
    expect(adminLinks[0]).toHaveAttribute('href', '/admin')

    const searchBtn = screen.getByRole('button', { name: 'Search (Cmd+K)' })
    expect(searchBtn).toBeInTheDocument()
    fireEvent.click(searchBtn)

    expect(
      await screen.findByPlaceholderText(/Search pages, players, servers, nodes, or actions/i),
    ).toBeInTheDocument()
  })

  it('hides Administration nav for non-admin users and shows it for scoped admin permissions', () => {
    seedAuthUser({ ...testUser, permissions: ['servers.read'] })
    const { unmount } = renderWithProviders(
      <LayoutSidebar>
        <div>Body</div>
      </LayoutSidebar>,
    )
    expect(screen.queryByRole('link', { name: 'Administration' })).not.toBeInTheDocument()
    unmount()

    seedAuthUser({ ...testUser, permissions: ['logs.audit'] })
    renderWithProviders(
      <LayoutSidebar>
        <div>Body</div>
      </LayoutSidebar>,
    )
    expect(screen.getByRole('link', { name: 'Administration' })).toHaveAttribute('href', '/admin')
  })

  it('opens with Ctrl+K / Cmd+K, indexes live cached entities & players with 20px PlayerHead, navigates, and toggles theme', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    queryClient.setQueryData(['servers'], [
      { id: 'srv-lobby', name: 'Lobby-01', software: 'paper', statusRaw: 'running' },
    ])
    queryClient.setQueryData(['nodes'], [
      { id: 'node-eu', name: 'EU-West-01', hostname: 'eu1.example.com', liveStatus: 'online' },
    ])
    queryClient.setQueryData(['groups'], [
      { id: 'grp-sky', name: 'Skywars Pool', type: 'minigame' },
    ])
    queryClient.setQueryData(['templates'], [
      { id: 'tpl-paper', name: 'Paper Base', type: 'java' },
    ])
    queryClient.setQueryData(['players'], {
      total: 1,
      players: [
        {
          uuid: '550e8400-e29b-41d4-a716-446655440000',
          username: 'AlexPvP',
          serverId: 'srv-lobby',
          serverName: 'Lobby-01',
          pingMs: 24,
        },
      ],
    })

    renderWithProviders(<CommandPalette />, { queryClient })

    fireEvent.keyDown(document, { key: 'k', ctrlKey: true })
    expect(await screen.findByText('Lobby-01')).toBeInTheDocument()
    expect(screen.getByText('EU-West-01')).toBeInTheDocument()
    expect(screen.getByText('Skywars Pool')).toBeInTheDocument()
    expect(screen.getByText('Paper Base')).toBeInTheDocument()
    expect(screen.getByText('AlexPvP')).toBeInTheDocument()
    expect(screen.getByText('Administration: Plugins')).toBeInTheDocument()

    // Player search result renders crisp 20px PlayerHead voxel avatar
    const playerHead = document.querySelector('[data-slot="player-head"]')
    expect(playerHead).not.toBeNull()
    expect(playerHead).toHaveAttribute('width', '20')

    fireEvent.click(screen.getByText('Lobby-01'))
    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/servers/srv-lobby')
    })

    fireEvent.keyDown(document, { key: 'k', metaKey: true })
    fireEvent.click(await screen.findByText('EU-West-01'))
    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/nodes/node-eu')
    })

    act(() => {
      openCommandPalette()
    })
    fireEvent.click(await screen.findByText('Skywars Pool'))
    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/servers?groupId=grp-sky')
    })

    act(() => {
      openCommandPalette()
    })
    fireEvent.click(await screen.findByText('Administration: Plugins'))
    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/admin?tab=plugins')
    })

    act(() => {
      openCommandPalette()
    })
    fireEvent.click(await screen.findByText('Toggle Theme'))
    expect(themeMocks.setTheme).toHaveBeenCalledWith('light')

    act(() => {
      openCommandPalette()
    })
    fireEvent.click(await screen.findByText('Dashboard'))
    expect(navigationMocks.push).toHaveBeenCalledWith('/dashboard')

    act(() => {
      openCommandPalette()
    })
    fireEvent.click(await screen.findByText('Paper Base'))
    expect(navigationMocks.push).toHaveBeenCalledWith('/templates')

    act(() => {
      openCommandPalette()
    })
    fireEvent.click(await screen.findByText('Documentation'))
    expect(navigationMocks.push).toHaveBeenCalledWith('/docs')

    act(() => {
      openCommandPalette()
    })
    fireEvent.click(await screen.findByText('Account Settings'))
    expect(navigationMocks.push).toHaveBeenCalledWith('/account')
  })

  it('strictly enforces RBAC filtering and unsaved-changes guard in CommandPalette', async () => {
    seedAuthUser({ ...testUser, permissions: ['servers.read'] })
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    queryClient.setQueryData(['servers'], [{ id: 'srv-1', name: 'AllowedServer' }])
    queryClient.setQueryData(['nodes'], [{ id: 'node-1', name: 'HiddenNode' }])
    queryClient.setQueryData(['groups'], [{ id: 'grp-1', name: 'HiddenGroup' }])
    queryClient.setQueryData(['templates'], [{ id: 'tpl-1', name: 'HiddenTemplate' }])

    renderWithProviders(<CommandPalette />, { queryClient })
    act(() => {
      openCommandPalette()
    })

    expect(await screen.findByText('AllowedServer')).toBeInTheDocument()
    expect(screen.queryByText('HiddenNode')).not.toBeInTheDocument()
    expect(screen.queryByText('HiddenGroup')).not.toBeInTheDocument()
    expect(screen.queryByText('HiddenTemplate')).not.toBeInTheDocument()
    expect(screen.queryByText('Administration: Plugins')).not.toBeInTheDocument()

    useUnsavedChangesStore.getState().setUnsavedChanges(true, ['Branding'])
    fireEvent.click(screen.getByText('AllowedServer'))
    expect(navigationMocks.push).not.toHaveBeenCalled()
  })

  it('filters with indexed search ("tog" matches Toggle Theme and never matches "chill" server) and uses frameless input', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    queryClient.setQueryData(['servers'], [
      { id: 'srv-chill', name: 'chill', software: 'paper', statusRaw: 'running' },
      { id: 'srv-lobby', name: 'lobby-eu-01', software: 'paper', statusRaw: 'running' },
    ])

    renderWithProviders(<CommandPalette />, { queryClient })
    act(() => {
      openCommandPalette()
    })

    const input = await screen.findByPlaceholderText(
      /Search pages, players, servers, nodes, or actions/i,
    )
    expect(input).toHaveAttribute('data-slot', 'command-input')
    expect(input.className).toContain('focus-visible:outline-none')

    // Type "tog" -> Toggle Theme matches, "chill" server MUST NOT match
    fireEvent.change(input, { target: { value: 'tog' } })
    expect(screen.getByText('Toggle Theme')).toBeInTheDocument()
    expect(screen.queryByText('chill')).not.toBeInTheDocument()
    expect(screen.queryByText('lobby-eu-01')).not.toBeInTheDocument()

    // Non-matching query displays empty state
    fireEvent.change(input, { target: { value: 'xyzzynomatch999' } })
    expect(screen.getByText('No matching results found')).toBeInTheDocument()
  })
})
