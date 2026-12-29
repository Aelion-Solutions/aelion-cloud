import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, within } from '@testing-library/react'
import { ServerStatus } from '@aelion/shared'
import GroupsPage from '@/app/(dashboard)/groups/page'
import {
  formatGroupMemory,
  groupRowStatus,
  groupBadgeTone,
  groupStatusToTone,
  hasNoRunningServer,
} from '@/app/(dashboard)/groups/_components/group-helpers'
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
    expect(screen.getByText('2 groups')).toBeInTheDocument()
    expect(screen.getByRole('combobox', { name: 'Filter by status' })).toHaveTextContent(
      'All statuses (2)',
    )
    expect(screen.getByText('Static Event')).toBeInTheDocument()

    // Switch to List view
    fireEvent.click(screen.getByRole('button', { name: 'List view' }))
    const table = screen.getByRole('table')
    expect(table).toBeInTheDocument()
    expect(within(table).getByText('Lobby Pool')).toBeInTheDocument()

    // Filter with search
    const search = screen.getByPlaceholderText('Filter groups')
    fireEvent.change(search, { target: { value: 'Static' } })
    expect(within(screen.getByRole('table')).queryByText('Lobby Pool')).not.toBeInTheDocument()
    expect(within(screen.getByRole('table')).getByText('Static Event')).toBeInTheDocument()

    // No matches + Clear filters
    fireEvent.change(search, { target: { value: 'nomatch' } })
    expect(screen.getByText('No groups match your filters')).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole('button', { name: /Clear filters/i })[0]!)
    expect(within(screen.getByRole('table')).getByText('Lobby Pool')).toBeInTheDocument()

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

  it('computes Vantage status tones, row statuses, and binary IEC memory labels cleanly', () => {
    expect(groupStatusToTone('active')).toBe('live')
    expect(groupStatusToTone('scaling')).toBe('active')
    expect(groupStatusToTone('error')).toBe('fault')
    expect(groupStatusToTone('paused')).toBe('neutral')

    expect(groupRowStatus({ status: 'scaling' } as never, 0)).toBe('active')
    expect(groupRowStatus({ status: 'paused' } as never, 0)).toBe('muted')
    expect(groupRowStatus({ status: 'active' } as never, 0)).toBe('live')
    expect(groupRowStatus({ status: 'active' } as never, 1)).toBe('fault')
    expect(groupRowStatus({ status: 'active' } as never, 0, true)).toBe('warn')

    expect(formatGroupMemory({ serverConfig: { memory: 2048 } } as never)).toBe('2.0 GiB')
    expect(formatGroupMemory({ serverConfig: { memory: 512 } } as never)).toBe('512 MiB')
    expect(formatGroupMemory({} as never)).toBe('—')
  })

  it('shows an active group as healthy only while a server is running', () => {
    const active = { status: 'active', scaling: { enabled: true, minInstances: 2 } } as never
    expect(hasNoRunningServer(active, 2, 0)).toBe(true)
    expect(hasNoRunningServer(active, 0, 0)).toBe(true)
    expect(hasNoRunningServer(active, 2, 1)).toBe(false)
    expect(hasNoRunningServer(active, 2, undefined)).toBe(false)
    expect(hasNoRunningServer({ status: 'paused' } as never, 2, 0)).toBe(false)
    expect(hasNoRunningServer({ status: 'active', scaling: {} } as never, 0, 0)).toBe(false)

    expect(groupBadgeTone(active, 0, false)).toBe('live')
    expect(groupBadgeTone(active, 0, true)).toBe('warn')
    expect(groupBadgeTone(active, 1, true)).toBe('fault')
  })
})
