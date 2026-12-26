import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { QueryClient } from '@tanstack/react-query'
import { CommandPalette, openCommandPalette } from '@/components/layout/command-palette'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import { useUILayoutStore } from '@/stores/ui-layout'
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

describe('Sidebar discoverability, labeled Administration nav, and CommandPalette', () => {
  const { navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    themeMocks.resolvedTheme = 'dark'
    useUILayoutStore.setState({ compact: false })
    useUnsavedChangesStore.getState().clearUnsavedChanges()
    seedAuthUser(testAdmin)
  })

  it('shows labeled Administration nav under Management, removes footer icon-only wrench, and opens palette from Search button', async () => {
    renderWithProviders(
      <>
        <LayoutSidebar>
          <div>Dashboard body</div>
        </LayoutSidebar>
        <CommandPalette />
      </>,
    )

    // Labeled Administration link exists once inside nav (not duplicated in footer tools)
    const adminLinks = screen.getAllByRole('link', { name: 'Administration' })
    expect(adminLinks).toHaveLength(1)
    expect(adminLinks[0]).toHaveAttribute('href', '/admin')

    // Search trigger button opens the Command Palette
    const searchBtn = screen.getByRole('button', { name: 'Search (Cmd+K)' })
    expect(searchBtn).toBeInTheDocument()
    fireEvent.click(searchBtn)

    expect(
      await screen.findByPlaceholderText(/Jump to page, server, node, admin tab, or action/i),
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

  it('opens with Ctrl+K / Cmd+K, indexes live cached entities & admin tabs, navigates, and toggles theme', async () => {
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

    renderWithProviders(<CommandPalette />, { queryClient })

    // Open via Ctrl+K
    fireEvent.keyDown(document, { key: 'k', ctrlKey: true })
    expect(await screen.findByText('Lobby-01')).toBeInTheDocument()
    expect(screen.getByText('EU-West-01')).toBeInTheDocument()
    expect(screen.getByText('Skywars Pool')).toBeInTheDocument()
    expect(screen.getByText('Paper Base')).toBeInTheDocument()
    expect(screen.getByText('Administration: Plugins')).toBeInTheDocument()

    // Navigate to a cached server
    fireEvent.click(screen.getByText('Lobby-01'))
    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/servers/srv-lobby')
    })

    // Reopen via Cmd+K and navigate to a cached node
    fireEvent.keyDown(document, { key: 'k', metaKey: true })
    fireEvent.click(await screen.findByText('EU-West-01'))
    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/nodes/node-eu')
    })

    // Reopen via helper and navigate to a group
    act(() => {
      openCommandPalette()
    })
    fireEvent.click(await screen.findByText('Skywars Pool'))
    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/servers?groupId=grp-sky')
    })

    // Reopen and navigate to an Admin tab deep link
    act(() => {
      openCommandPalette()
    })
    fireEvent.click(await screen.findByText('Administration: Plugins'))
    await waitFor(() => {
      expect(navigationMocks.push).toHaveBeenCalledWith('/admin?tab=plugins')
    })

    // Reopen and toggle theme
    act(() => {
      openCommandPalette()
    })
    fireEvent.click(await screen.findByText('Toggle Theme'))
    expect(themeMocks.setTheme).toHaveBeenCalledWith('light')

    // Exercise navigation item, template item, Documentation, and Account Settings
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

  it('opens CommandPalette from compact sidebar Search button', async () => {
    useUILayoutStore.setState({ compact: true })
    renderWithProviders(
      <>
        <LayoutSidebar>
          <div>Compact body</div>
        </LayoutSidebar>
        <CommandPalette />
      </>,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Search (Cmd+K)' }))
    expect(
      await screen.findByPlaceholderText(/Jump to page, server, node, admin tab, or action/i),
    ).toBeInTheDocument()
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

    // Unsaved changes guard prevents navigation
    useUnsavedChangesStore.getState().setUnsavedChanges(true, ['Branding'])
    fireEvent.click(screen.getByText('AllowedServer'))
    expect(navigationMocks.push).not.toHaveBeenCalled()
  })
})
