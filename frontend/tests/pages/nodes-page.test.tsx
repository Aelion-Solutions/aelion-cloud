import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { ServerStatus } from '@aelion/shared'
import '../utils/rpc-subscription-mock'
import { getRpcSubscriptionMocks } from '../utils/rpc-subscription-mock'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { makeNode, makeServer } from '../utils/fixtures'
import { seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { ensureRadixDomMocks } from '../w2-admin/helpers'
import NodesPage from '@/app/(dashboard)/nodes/page'
import { NodeInventoryDialog } from '@/app/(dashboard)/nodes/_components/node-inventory-dialog'
import LegacyNodeDetailLayout, { generateStaticParams as legacyStaticParams } from '@/app/(dashboard)/node/[id]/layout'
import { useUIPreferencesStore } from '@/stores/ui-preferences'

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

  it('renders nodes from the API with inline online header pill, status filter counts, and zero green status dots', async () => {
    mockNodesPageApi([
      makeNode({ id: 'node-1', name: 'Edge-01', isConnected: true }),
      makeNode({
        id: 'node-2',
        name: 'Edge-02',
        isConnected: false,
        liveStatus: 'offline',
        isLocked: true,
      }),
    ])

    const { container } = renderWithProviders(<NodesPage />)

    expect(await screen.findByRole('heading', { name: 'Nodes' })).toBeInTheDocument()
    expect(await screen.findByText('1 online')).toBeInTheDocument()
    expect(screen.getByText('1 locked')).toBeInTheDocument()
    expect(screen.getByRole('combobox', { name: 'Filter by status' })).toHaveTextContent(
      'All nodes (2)',
    )
    expect(container.querySelectorAll('[data-slot="status-mark"][data-tone="live"]').length).toBe(0)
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

    fireEvent.change(screen.getByPlaceholderText('Filter nodes'), {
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

  it('triggers cordon, drain, and undrain actions from both card and list views', async () => {
    ensureRadixDomMocks()
    useUIPreferencesStore.setState({ nodesViewMode: 'grid', nodesStatusFilter: 'all' })
    const drainingNode = makeNode({
      id: 'node-drain-1',
      name: 'Edge-Drain',
      isConnected: true,
      isDraining: true,
      liveStatus: 'maintenance',
    })
    mockNodesPageApi(
      [drainingNode],
      [
        makeServer({ id: 'srv-a', name: 'A', nodeId: 'node-drain-1', status: ServerStatus.CRASHED }),
        makeServer({ id: 'srv-b', name: 'B', nodeId: 'node-drain-1', status: ServerStatus.STARTING }),
        makeServer({ id: 'srv-c', name: 'C', nodeId: 'node-drain-1', status: ServerStatus.STOPPED }),
        makeServer({ id: 'srv-d', name: 'D', nodeId: 'node-drain-1', status: ServerStatus.RUNNING }),
      ],
    )
    apiMocks.post.mockResolvedValue({ data: { success: true } })

    const { unmount } = renderWithProviders(<NodesPage />)
    expect(await screen.findByText('Edge-Drain')).toBeInTheDocument()
    expect(screen.getByText('+1 more servers')).toBeInTheDocument()

    // Cordon via card menu
    const cardMenuBtn = screen.getByRole('button', { name: 'Actions for Edge-Drain' })
    fireEvent.pointerDown(cardMenuBtn, { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /Cordon node/i }))
    const cordonDialog = await screen.findByRole('dialog')
    fireEvent.keyDown(cordonDialog, { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    // Drain via card menu
    fireEvent.pointerDown(cardMenuBtn, { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /Drain \(evacuate\)/i }))
    const drainDialog = await screen.findByRole('dialog')
    fireEvent.keyDown(drainDialog, { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    // Undrain via card menu
    fireEvent.pointerDown(cardMenuBtn, { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /Undrain node/i }))
    await waitFor(() =>
      expect(apiMocks.post).toHaveBeenCalledWith('/api/nodes/node-drain-1/drain/stop'),
    )

    // Switch to list view and trigger Cordon / Drain / Undrain from row menu
    fireEvent.click(screen.getByRole('button', { name: 'List view' }))
    const listMenuBtn = await screen.findByRole('button', { name: 'Actions for Edge-Drain' })
    fireEvent.pointerDown(listMenuBtn, { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /Cordon node/i }))
    fireEvent.keyDown(await screen.findByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    fireEvent.pointerDown(listMenuBtn, { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /Drain \(evacuate\)/i }))
    fireEvent.keyDown(await screen.findByRole('dialog'), { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    fireEvent.pointerDown(listMenuBtn, { button: 0, ctrlKey: false })
    fireEvent.click(await screen.findByRole('menuitem', { name: /Undrain node/i }))
    await waitFor(() => expect(apiMocks.post).toHaveBeenCalledTimes(2))
    unmount()
  })

  it('handles NodeInventoryDialog empty state, refresh, close, and legacy node layout export', async () => {
    expect(legacyStaticParams()).toEqual([{ id: '__dynamic__' }])
    const child = <span>ok</span>
    expect(LegacyNodeDetailLayout({ children: child })).toBe(child)

    const onOpenChange = vi.fn()
    apiMocks.get.mockResolvedValue({ data: { data: { runningServers: [] } } })

    renderWithProviders(
      <NodeInventoryDialog node={makeNode()} open onOpenChange={onOpenChange} />,
    )

    expect(await screen.findByText('No running servers reported')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))
    const closeBtns = screen.getAllByRole('button', { name: 'Close' })
    fireEvent.click(closeBtns[closeBtns.length - 1]!)
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

})
