import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import '../utils/rpc-subscription-mock'
import { getRpcSubscriptionMocks } from '../utils/rpc-subscription-mock'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { makeNode, makeServer } from '../utils/fixtures'
import { seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import NodesPage from '@/app/(dashboard)/nodes/page'

const { apiMocks } = getTestMocks()
const { rpcMocks } = { rpcMocks: getRpcSubscriptionMocks() }

const permissionMocks = vi.hoisted(() => ({
  permissions: new Set(['nodes.create', 'nodes.update', 'nodes.delete', 'nodes.read']),
}))

vi.mock('@/hooks/use-permission', () => ({
  usePermission: () => ({
    checkPermission: (permission: string) =>
      permissionMocks.permissions.has('*') || permissionMocks.permissions.has(permission),
    hasAccess: true,
    isLoading: false,
    user: null,
    checkRole: () => true,
  }),
}))

function mockNodesPageApi(
  nodes: ReturnType<typeof makeNode>[],
  servers: ReturnType<typeof makeServer>[] = [],
) {
  apiMocks.get.mockImplementation((url: string) => {
    if (url.startsWith('/api/nodes')) {
      return Promise.resolve({ data: { data: nodes } })
    }
    if (url.startsWith('/api/servers')) {
      return Promise.resolve({ data: { data: servers } })
    }
    return Promise.reject(new Error(`unmocked GET ${url}`))
  })
}

describe('NodesPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    permissionMocks.permissions = new Set(['nodes.create', 'nodes.update', 'nodes.delete', 'nodes.read'])
    seedAuthUser(testAdmin)
    rpcMocks.lastOptions = null
    rpcMocks.lastCallbacks = null
    apiMocks.get.mockReset()
    apiMocks.post.mockReset()
  })

  it('renders nodes from the API with connection stats', async () => {
    mockNodesPageApi([
      makeNode({ id: 'node-1', name: 'Edge-01', isConnected: true }),
      makeNode({ id: 'node-2', name: 'Edge-02', isConnected: false, liveStatus: 'offline' }),
    ])

    renderWithProviders(<NodesPage />)

    expect(await screen.findByRole('heading', { name: 'Nodes' })).toBeInTheDocument()
    expect(await screen.findByText('1 of 2 nodes connected')).toBeInTheDocument()
    expect(screen.getByText('Edge-01')).toBeInTheDocument()
    expect(screen.getByText('Edge-02')).toBeInTheDocument()
  })

  it('filters nodes with the search box', async () => {
    mockNodesPageApi([
      makeNode({ id: 'node-1', name: 'Edge-01' }),
      makeNode({ id: 'node-2', name: 'West-02', hostname: '10.0.0.2' }),
    ])

    renderWithProviders(<NodesPage />)

    await screen.findByText('Edge-01')

    fireEvent.change(screen.getByPlaceholderText('Search nodes...'), {
      target: { value: 'west' },
    })

    expect(screen.queryByText('Edge-01')).not.toBeInTheDocument()
    expect(screen.getByText('West-02')).toBeInTheDocument()
  })

  it('disables Add Node when create permission is missing', async () => {
    permissionMocks.permissions = new Set(['nodes.read'])
    mockNodesPageApi([makeNode()])

    renderWithProviders(<NodesPage />)

    const addButton = await screen.findByRole('button', { name: /Add Node/i })
    expect(addButton).toBeDisabled()
  })

  it('associates servers with their node cards', async () => {
    mockNodesPageApi(
      [makeNode({ id: 'node-1', name: 'Edge-01' })],
      [makeServer({ id: 'srv-1', name: 'Lobby', nodeId: 'node-1' })],
    )

    renderWithProviders(<NodesPage />)

    expect(await screen.findByText('Lobby')).toBeInTheDocument()
    expect(screen.getByText('Servers (1)')).toBeInTheDocument()
  })

})
