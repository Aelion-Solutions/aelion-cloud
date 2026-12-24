import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen } from '@testing-library/react'
import { ServerStatus } from '@aelion/shared'
import GroupsPage from '@/app/(dashboard)/groups/page'
import { useAuthStore } from '@/stores/auth'
import { useUIPreferencesStore } from '@/stores/ui-preferences'
import { renderWithProviders } from '../utils/render'
import { makeServer, testAdmin } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'

describe('GroupsPage', () => {
  const { apiMocks } = getTestMocks()

  const sampleGroups = [
    {
      id: 'grp-1',
      name: 'Lobby Pool',
      description: 'Autoscaled lobbies',
      type: 'lobby',
      templateId: 'tpl-1',
      status: 'active',
      mode: 'autoscaled',
      servers: ['srv-1'],
      scaling: { enabled: true, minInstances: 1, maxInstances: 4, cooldownPeriod: 120 },
      serverConfig: { memory: 1024, maxPlayers: 40 },
      template: { id: 'tpl-1', name: 'Lobby Tpl', revision: 2, fileCount: 5 },
    },
    {
      id: 'grp-2',
      name: 'Static Event',
      description: 'Manual group',
      type: 'game',
      templateId: 'tpl-2',
      status: 'paused',
      mode: 'static',
      servers: [],
      scaling: { enabled: false, minInstances: 0, maxInstances: 2, cooldownPeriod: 120 },
      serverConfig: { memory: 2048, maxPlayers: 20 },
      template: { id: 'tpl-2', name: 'Event Tpl', revision: 1, fileCount: 3 },
    },
  ]

  beforeEach(() => {
    vi.clearAllMocks()
    useAuthStore.setState({
      user: testAdmin,
      isAuthenticated: true,
      isHydrated: true,
    })
    useUIPreferencesStore.setState({
      groupsViewMode: 'grid',
      groupsStatusFilter: 'all',
      groupsModeFilter: 'all',
    })
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups') return { data: { data: sampleGroups } }
      if (url === '/api/servers') {
        return {
          data: {
            data: [
              makeServer({ id: 'srv-1', groupId: 'grp-1', status: ServerStatus.RUNNING }),
              makeServer({ id: 'srv-2', groupId: 'grp-1', status: ServerStatus.CRASHED }),
            ],
          },
        }
      }
      if (url === '/api/roles') return { data: { data: [] } }
      return { data: { data: [] } }
    })
  })

  it('renders groups in grid & list views, filters by search, and clears filters', async () => {
    renderWithProviders(<GroupsPage />)

    expect(await screen.findByText('Lobby Pool')).toBeInTheDocument()
    expect(screen.getByText('Static Event')).toBeInTheDocument()

    // Switch to List view
    fireEvent.click(screen.getByRole('button', { name: 'List view' }))
    expect(screen.getByRole('table')).toBeInTheDocument()
    expect(screen.getByText('Lobby Pool')).toBeInTheDocument()

    // Filter with search
    const search = screen.getByPlaceholderText('Search groups...')
    fireEvent.change(search, { target: { value: 'Static' } })
    expect(screen.queryByText('Lobby Pool')).not.toBeInTheDocument()
    expect(screen.getByText('Static Event')).toBeInTheDocument()

    // No matches + Clear filters
    fireEvent.change(search, { target: { value: 'nomatch' } })
    expect(screen.getByText('No groups match your filters')).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole('button', { name: /Clear filters/i })[0]!)
    expect(screen.getByText('Lobby Pool')).toBeInTheDocument()

    // Switch back to Grid view
    fireEvent.click(screen.getByRole('button', { name: 'Grid view' }))
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
  })

  it('renders forbidden and error states', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups') throw { response: { status: 403 } }
      return { data: { data: [] } }
    })
    const { unmount } = renderWithProviders(<GroupsPage />)
    expect(
      await screen.findByText(/You don't have permission to view server groups/i),
    ).toBeInTheDocument()
    unmount()

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups') throw new Error('Backend down')
      return { data: { data: [] } }
    })
    renderWithProviders(<GroupsPage />)
    expect(await screen.findByText('Failed to load groups')).toBeInTheDocument()
  })
})
