import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import '../utils/rpc-subscription-mock'
import { getRpcSubscriptionMocks } from '../utils/rpc-subscription-mock'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { makeServer, testAdmin } from '../utils/fixtures'
import ServersPage from '@/app/(dashboard)/servers/page'

const { apiMocks, toastMocks, navigationMocks } = getTestMocks()
const { rpcMocks } = { rpcMocks: getRpcSubscriptionMocks() }

function mockServersPageApi(servers: ReturnType<typeof makeServer>[]) {
  apiMocks.get.mockImplementation((url: string) => {
    if (url === '/api/servers/proxy-relations' || url.startsWith('/api/servers/proxy-relations')) {
      return Promise.resolve({ data: { data: [] } })
    }
    if (url.startsWith('/api/servers')) {
      return Promise.resolve({ data: { data: servers } })
    }
    if (url.startsWith('/api/groups')) {
      return Promise.resolve({ data: { data: [] } })
    }
    return Promise.reject(new Error(`unmocked GET ${url}`))
  })
}

describe('ServersPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    seedAuthUser(testAdmin)
    rpcMocks.lastOptions = null
    rpcMocks.lastCallbacks = null
    apiMocks.get.mockReset()
    apiMocks.post.mockReset()
    apiMocks.delete.mockReset()
    navigationMocks.searchParams = new URLSearchParams()
  })

  it('renders servers from the API in the grouped view', async () => {
    mockServersPageApi([
      makeServer({ id: 'srv-1', name: 'Lobby', status: 'running' }),
      makeServer({ id: 'srv-2', name: 'Survival', status: 'stopped' }),
    ])

    renderWithProviders(<ServersPage />)

    expect(await screen.findByRole('heading', { name: 'Servers' })).toBeInTheDocument()
    expect(await screen.findByText(/2 servers across 1 groups/)).toBeInTheDocument()
    expect(await screen.findByText('Lobby')).toBeInTheDocument()
    expect(await screen.findByText('Survival')).toBeInTheDocument()
    expect(await screen.findByText('Ungrouped Servers')).toBeInTheDocument()
  })

  it('shows provisioning status from statusRaw instead of generic starting', async () => {
    mockServersPageApi([
      makeServer({ id: 'srv-new', name: 'Deploying', status: 'provisioning' }),
    ])

    renderWithProviders(<ServersPage />)

    expect(await screen.findByText('Deploying')).toBeInTheDocument()
    expect(screen.getByText('Provisioning')).toBeInTheDocument()
  })

  it('filters servers with the search box', async () => {
    mockServersPageApi([
      makeServer({ id: 'srv-1', name: 'Lobby', status: 'running' }),
      makeServer({ id: 'srv-2', name: 'Survival', status: 'stopped' }),
    ])

    renderWithProviders(<ServersPage />)

    await screen.findByText('Lobby')

    fireEvent.change(screen.getByPlaceholderText('Filter servers'), {
      target: { value: 'survival' },
    })

    expect(screen.queryByText('Lobby')).not.toBeInTheDocument()
    expect(screen.getByText('Survival')).toBeInTheDocument()
  })

  it('shows bulk toolbar and skips group-managed servers for stop', async () => {
    mockServersPageApi([
      makeServer({ id: 'srv-1', name: 'Lobby', status: 'running', managementType: 'standalone' }),
      makeServer({ id: 'srv-2', name: 'AutoNode', status: 'running', managementType: 'group' }),
    ])
    apiMocks.post.mockResolvedValue({ data: { success: true } })

    renderWithProviders(<ServersPage />)

    await screen.findByText('Lobby')
    fireEvent.click(screen.getByLabelText('Select Lobby'))
    fireEvent.click(screen.getByLabelText('Select AutoNode'))

    expect(await screen.findByText('2 selected')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Stop' }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledTimes(1)
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/servers/srv-1/stop',
        undefined,
        expect.objectContaining({
          headers: expect.objectContaining({ 'Idempotency-Key': expect.any(String) }),
        }),
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith(
      expect.stringContaining('skipped 1 (1 group-managed)'),
    )
  })

  it('opens multi console for running selected servers', async () => {
    mockServersPageApi([
      makeServer({ id: 'srv-1', name: 'Lobby', status: 'running', managementType: 'standalone' }),
      makeServer({ id: 'srv-2', name: 'Survival', status: 'stopped', managementType: 'standalone' }),
    ])

    renderWithProviders(<ServersPage />)

    await screen.findByText('Lobby')
    fireEvent.click(screen.getByLabelText('Select Lobby'))
    fireEvent.click(screen.getByLabelText('Select Survival'))
    fireEvent.click(screen.getByRole('button', { name: 'Multi Console' }))

    expect(navigationMocks.push).toHaveBeenCalledWith('/servers/multi-console?ids=srv-1')
  })

  it('selects all servers in a group bucket', async () => {
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/servers/proxy-relations' || url.startsWith('/api/servers/proxy-relations')) {
        return Promise.resolve({ data: { data: [] } })
      }
      if (url.startsWith('/api/servers')) {
        return Promise.resolve({
          data: {
            data: [
              makeServer({ id: 'srv-1', name: 'Lobby', status: 'running', groupId: 'grp-1' }),
              makeServer({ id: 'srv-2', name: 'Survival', status: 'stopped', groupId: 'grp-1' }),
            ],
          },
        })
      }
      if (url.startsWith('/api/groups')) {
        return Promise.resolve({ data: { data: [{ id: 'grp-1', name: 'Network' }] } })
      }
      return Promise.reject(new Error(`unmocked GET ${url}`))
    })

    renderWithProviders(<ServersPage />)

    expect(await screen.findByText('Network')).toBeInTheDocument()
    fireEvent.click(screen.getByLabelText('Select all servers in Network'))
    expect(await screen.findByText('2 selected')).toBeInTheDocument()
  })

  it('groups servers by proxy with a Standalone bucket', async () => {
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/servers/proxy-relations' || url.startsWith('/api/servers/proxy-relations')) {
        return Promise.resolve({
          data: {
            data: [{ parentId: 'px-1', childId: 'srv-lobby', parentName: 'Velocity-Main' }],
          },
        })
      }
      if (url.startsWith('/api/servers')) {
        return Promise.resolve({
          data: {
            data: [
              makeServer({ id: 'px-1', name: 'Velocity-Main', software: 'velocity', status: 'running' }),
              makeServer({ id: 'srv-lobby', name: 'Lobby', software: 'paper', status: 'running' }),
              makeServer({ id: 'srv-solo', name: 'Creative', software: 'paper', status: 'stopped' }),
            ],
          },
        })
      }
      if (url.startsWith('/api/groups')) {
        return Promise.resolve({ data: { data: [] } })
      }
      return Promise.reject(new Error(`unmocked GET ${url}`))
    })

    renderWithProviders(<ServersPage />)

    await screen.findByText('Lobby')
    fireEvent.click(screen.getByRole('button', { name: /By Proxy/i }))

    expect(await screen.findByText('Standalone')).toBeInTheDocument()
    expect(screen.getAllByText('Velocity-Main').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByLabelText('Main proxy').length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText('Creative')).toBeInTheDocument()
  })

  it('hides Create Server actions across populated, empty, and error states without servers.create permission', async () => {
    seedAuthUser({
      ...testAdmin,
      role: 'viewer',
      permissions: ['servers.read', 'groups.read'],
    })

    // Populated state
    mockServersPageApi([makeServer({ id: 'srv-1', name: 'Lobby', status: 'running' })])
    const populated = renderWithProviders(<ServersPage />)
    expect(await screen.findByText('Lobby')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Create Server/i })).not.toBeInTheDocument()
    populated.unmount()

    // Empty state
    mockServersPageApi([])
    const empty = renderWithProviders(<ServersPage />)
    expect(await screen.findByText('No servers found')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Create Server/i })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Create your first server/i })).not.toBeInTheDocument()
    empty.unmount()

    // Error state
    apiMocks.get.mockImplementation((url: string) => {
      if (url.startsWith('/api/servers')) {
        return Promise.reject(new Error('backend down'))
      }
      return Promise.resolve({ data: { data: [] } })
    })
    const errored = renderWithProviders(<ServersPage />)
    expect(
      await screen.findByText('Failed to load servers', undefined, { timeout: 4000 }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Create Server/i })).not.toBeInTheDocument()
    errored.unmount()
  })

})
