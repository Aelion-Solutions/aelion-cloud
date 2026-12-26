import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen } from '@testing-library/react'
import { ServerStatus } from '@aelion/shared'
import '../utils/rpc-subscription-mock'
import { getRpcSubscriptionMocks } from '../utils/rpc-subscription-mock'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import {
  createFastQueryClient,
  ensureRadixDomMocks,
  makeDetailedNode,
  makeNodeServer,
} from './helpers'

const navExtras = vi.hoisted(() => ({
  back: vi.fn(),
  nodeId: 'node-1',
}))

vi.mock('next/navigation', () => {
  const { navigationMocks } = getTestMocks()
  return {
    useRouter: () => ({
      push: navigationMocks.push,
      replace: navigationMocks.replace,
      back: navExtras.back,
      forward: vi.fn(),
      refresh: vi.fn(),
      prefetch: vi.fn(),
    }),
    useSearchParams: () => navigationMocks.searchParams,
    usePathname: () => `/nodes/${navExtras.nodeId}`,
    useParams: () => ({ id: navExtras.nodeId }),
  }
})

import NodeDetailLayout, { generateStaticParams } from '@/app/(dashboard)/nodes/[id]/layout'
import NodeDetailPage from '@/app/(dashboard)/nodes/[id]/page'
import { buildNodeMetricStripItems } from '@/app/(dashboard)/nodes/[id]/node-metric-strip'
import NodesPage from '@/app/(dashboard)/nodes/page'
import { NodeInventoryDialog } from '@/app/(dashboard)/nodes/_components/node-inventory-dialog'
import { useUIPreferencesStore } from '@/stores/ui-preferences'

describe('NodeDetailLayout & buildNodeMetricStripItems', () => {
  it('exports static param placeholder and builds connected + offline metric items', () => {
    expect(generateStaticParams()).toEqual([{ id: '__dynamic__' }])
    const child = <span>ok</span>
    expect(NodeDetailLayout({ children: child })).toBe(child)

    const connectedNode = makeDetailedNode()
    const connectedItems = buildNodeMetricStripItems({
      node: connectedNode,
      serverStats: { total: 2, running: 1, stopped: 1, totalPlayers: 5, maxPlayers: 40 },
      resourceUsage: { cpu: 88 },
      liveMemoryUsage: 40,
      liveDiskUsage: 25,
    })
    expect(connectedItems.map((i) => i.key)).toEqual([
      'servers',
      'players',
      'memory',
      'session',
      'cpu',
      'ram',
      'disk',
      'sys-uptime',
      'java',
    ])
    expect(connectedItems.find((i) => i.key === 'cpu')?.tone).toBe('warning')

    const offlineNode = makeDetailedNode({
      isConnected: false,
      hardware: undefined,
      sessionConnectedAt: null,
      sessionUptimeSeconds: null,
      lastHeartbeat: undefined,
    })
    const offlineItems = buildNodeMetricStripItems({
      node: offlineNode,
      serverStats: { total: 0, running: 0, stopped: 0, totalPlayers: 0, maxPlayers: 0 },
      resourceUsage: { cpu: 0 },
      liveMemoryUsage: 0,
      liveDiskUsage: 0,
    })
    expect(offlineItems).toHaveLength(4)
    expect(offlineItems[3]?.value).toBe('Offline')
    expect(offlineItems[3]?.label).toBe('never connected')
  })
})

describe('NodeDetailPage', () => {
  const { apiMocks } = getTestMocks()
  const rpcMocks = getRpcSubscriptionMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    ensureRadixDomMocks()
    seedAuthUser(testAdmin)
    navExtras.nodeId = 'node-1'
    rpcMocks.lastCallbacks = null
  })

  it('renders Overview, Hardware, Servers, and Security tabs and handles RPC invalidations', async () => {
    const detailedNode = makeDetailedNode()
    const servers = [
      makeNodeServer({ id: 'srv-1', name: 'Lobby-01', nodeId: 'node-1', status: ServerStatus.RUNNING }),
      makeNodeServer({ id: 'srv-2', name: 'OtherNode', nodeId: 'node-2', status: ServerStatus.STOPPED }),
    ]

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes/node-1') return { data: { data: detailedNode } }
      if (url === '/api/servers') return { data: { data: servers } }
      return { data: { data: [] } }
    })

    renderWithProviders(<NodeDetailPage />, { queryClient: createFastQueryClient() })

    expect(await screen.findByRole('heading', { name: 'EU-West-01' })).toBeInTheDocument()
    expect(screen.getByText('Resource Allocation')).toBeInTheDocument()
    expect(screen.getByText('Listening on 2022')).toBeInTheDocument()
    expect(screen.getByText('production')).toBeInTheDocument()

    // Trigger RPC callbacks
    act(() => {
      rpcMocks.lastCallbacks?.onNodeStatus?.({ nodeId: 'node-1', status: 'online' } as never)
      rpcMocks.lastCallbacks?.onNodeHeartbeat?.({ nodeId: 'node-1' } as never)
      rpcMocks.lastCallbacks?.onNodeHardware?.()
      rpcMocks.lastCallbacks?.onNodeConnected?.('node-1')
      rpcMocks.lastCallbacks?.onNodeDisconnected?.('node-1')
      rpcMocks.lastCallbacks?.onServerStatus?.({} as never)
    })

    // Hardware tab
    const hwTab = screen.getByRole('tab', { name: 'Hardware' })
    fireEvent.mouseDown(hwTab)
    fireEvent.click(hwTab)
    expect(await screen.findByText('AMD Ryzen 9 7950X')).toBeInTheDocument()
    expect(screen.getByText('4.50 GHz')).toBeInTheDocument()
    expect(screen.getByText('203.0.113.10')).toBeInTheDocument()
    expect(screen.getByText('Java 21.0.3')).toBeInTheDocument()

    // Servers tab (filters out node-2) and renders status-line rows without redundant dots
    const srvTab = screen.getByRole('tab', { name: /Servers \(1\)/i })
    fireEvent.mouseDown(srvTab)
    fireEvent.click(srvTab)
    expect(await screen.findByText('Lobby-01')).toBeInTheDocument()
    expect(screen.queryByText('OtherNode')).not.toBeInTheDocument()
    expect(document.querySelector('[data-slot="sightline"][data-orientation="status-line"]')).toBeInTheDocument()

    // Security tab + open security action dialogs
    const secTab = screen.getByRole('tab', { name: 'Security' })
    fireEvent.mouseDown(secTab)
    fireEvent.click(secTab)
    expect(await screen.findByText('Authentication Status')).toBeInTheDocument()
    expect(screen.getByText('Registered')).toBeInTheDocument()
    expect(screen.getByText('Active')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Manage Authentication/i }))
    fireEvent.keyDown(document.body, { key: 'Escape' })
    fireEvent.click(screen.getByRole('button', { name: /Machine Migration/i }))
    fireEvent.keyDown(document.body, { key: 'Escape' })
    fireEvent.click(screen.getByRole('button', { name: /Remote Configuration/i }))
    fireEvent.keyDown(document.body, { key: 'Escape' })
  })

  it('renders offline hardware empty state, 403 forbidden, and generic error states', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes/node-1') {
        return {
          data: {
            data: makeDetailedNode({
              isConnected: false,
              isLocked: true,
              isRegistered: true,
              hardware: undefined,
              sftp: { enabled: false, listening: false, port: 2022 },
            }),
          },
        }
      }
      return { data: { data: [] } }
    })

    const { unmount } = renderWithProviders(<NodeDetailPage />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText('Disabled on daemon')).toBeInTheDocument()
    const hwTab = screen.getByRole('tab', { name: 'Hardware' })
    fireEvent.mouseDown(hwTab)
    fireEvent.click(hwTab)
    expect(await screen.findByText('Hardware information unavailable')).toBeInTheDocument()
    unmount()

    // Forbidden 403
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes/node-1') throw { response: { status: 403 } }
      return { data: { data: [] } }
    })
    const { unmount: unmount2 } = renderWithProviders(<NodeDetailPage />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText(/You don't have permission to view this node/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Back' }))
    expect(navExtras.back).toHaveBeenCalled()
    unmount2()

    // Generic error + Node not found
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes/node-1') throw new Error('timeout')
      return { data: { data: [] } }
    })
    const { unmount: unmount3 } = renderWithProviders(<NodeDetailPage />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText('Failed to load node details')).toBeInTheDocument()
    unmount3()

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes/node-1') return { data: { data: null } }
      return { data: { data: [] } }
    })
    const { unmount: unmount4 } = renderWithProviders(<NodeDetailPage />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText('Node not found')).toBeInTheDocument()
    unmount4()

    // Draining node with degraded servers + empty state + Cordon/Drain/Undrain menu actions
    apiMocks.post.mockResolvedValue({ data: { success: true } })
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes/node-1') {
        return {
          data: {
            data: makeDetailedNode({
              id: 'node-1',
              name: 'Drain-Detail-01',
              isDraining: true,
              liveStatus: 'maintenance',
            }),
          },
        }
      }
      if (url === '/api/servers') {
        return {
          data: {
            data: [
              makeNodeServer({ id: 's-crash', name: 'CrashSrv', nodeId: 'node-1', status: ServerStatus.CRASHED }),
              makeNodeServer({ id: 's-start', name: 'StartSrv', nodeId: 'node-1', status: ServerStatus.STARTING }),
              makeNodeServer({ id: 's-prov', name: 'ProvSrv', nodeId: 'node-1', status: 'provisioning' as never }),
              makeNodeServer({ id: 's-stop', name: 'StopSrv', nodeId: 'node-1', status: ServerStatus.STOPPED }),
            ],
          },
        }
      }
      return { data: { data: [] } }
    })

    const { unmount: unmount5 } = renderWithProviders(<NodeDetailPage />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByRole('heading', { name: 'Drain-Detail-01' })).toBeInTheDocument()

    const openActions = () => {
      const btn = screen.getByRole('button', { name: /Actions/i })
      fireEvent.pointerDown(btn, { button: 0, ctrlKey: false })
    }
    openActions()
    fireEvent.click(await screen.findByRole('menuitem', { name: /Cordon node/i }))
    fireEvent.keyDown(await screen.findByRole('dialog'), { key: 'Escape' })
    openActions()
    fireEvent.click(await screen.findByRole('menuitem', { name: /Drain \(evacuate\)/i }))
    fireEvent.keyDown(await screen.findByRole('dialog'), { key: 'Escape' })
    openActions()
    fireEvent.click(await screen.findByRole('menuitem', { name: /Undrain node/i }))

    const srvTab = screen.getByRole('tab', { name: /Servers \(4\)/i })
    fireEvent.mouseDown(srvTab)
    fireEvent.click(srvTab)
    expect(await screen.findByText('CrashSrv')).toBeInTheDocument()
    expect(screen.getByText('StartSrv')).toBeInTheDocument()
    expect(screen.getByText('ProvSrv')).toBeInTheDocument()
    expect(screen.getByText('StopSrv')).toBeInTheDocument()
    unmount5()
  })
})

describe('NodesPage list view, empty/error states & NodeInventoryDialog', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    seedAuthUser(testAdmin)
    useUIPreferencesStore.setState({ nodesViewMode: 'list', nodesStatusFilter: 'all' })
  })

  it('renders list table rows with registered/locked/unregistered badges, filters, empty, forbidden, and error states', async () => {
    const nodes = [
      makeDetailedNode({ id: 'n-1', name: 'EU-01', isConnected: true, isRegistered: true, isLocked: false }),
      makeDetailedNode({ id: 'n-2', name: 'US-02', isConnected: false, isRegistered: true, isLocked: true, authFailures: 5 }),
      makeDetailedNode({ id: 'n-3', name: 'AP-03', isConnected: false, isRegistered: false, isLocked: false }),
    ]
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes') return { data: { data: nodes } }
      if (url === '/api/servers') {
        return { data: { data: [makeNodeServer({ id: 's-1', nodeId: 'n-1' })] } }
      }
      return { data: { data: [] } }
    })

    const { unmount } = renderWithProviders(<NodesPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByRole('table')).toBeInTheDocument()
    expect(screen.getByText('EU-01')).toBeInTheDocument()
    expect(screen.getByText('US-02')).toBeInTheDocument()
    expect(screen.getByText('AP-03')).toBeInTheDocument()

    // Search -> no match -> Clear filters, then status filter branches & grid/list toggle
    fireEvent.change(screen.getByPlaceholderText('Filter nodes'), { target: { value: 'zzzz' } })
    expect(screen.getByText('No nodes match your filters')).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole('button', { name: /Clear filters/i })[0]!)
    expect(screen.getByText('EU-01')).toBeInTheDocument()

    act(() => {
      useUIPreferencesStore.setState({ nodesStatusFilter: 'connected' })
    })
    expect(screen.getByText('EU-01')).toBeInTheDocument()
    expect(screen.queryByText('US-02')).not.toBeInTheDocument()

    act(() => {
      useUIPreferencesStore.setState({ nodesStatusFilter: 'disconnected' })
    })
    expect(screen.getByText('US-02')).toBeInTheDocument()
    expect(screen.queryByText('EU-01')).not.toBeInTheDocument()

    act(() => {
      useUIPreferencesStore.setState({ nodesStatusFilter: 'locked' })
    })
    expect(screen.getByText('US-02')).toBeInTheDocument()
    expect(screen.queryByText('AP-03')).not.toBeInTheDocument()

    act(() => {
      useUIPreferencesStore.setState({ nodesStatusFilter: 'all' })
    })
    fireEvent.click(screen.getByRole('button', { name: 'Grid view' }))
    fireEvent.click(screen.getByRole('button', { name: 'List view' }))
    fireEvent.click(screen.getByRole('button', { name: /Add Node/i }))
    unmount()

    // Empty state
    apiMocks.get.mockResolvedValue({ data: { data: [] } })
    const { unmount: unmount2 } = renderWithProviders(<NodesPage />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText('No nodes registered')).toBeInTheDocument()
    unmount2()

    // Forbidden state
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes') throw { response: { status: 403 } }
      return { data: { data: [] } }
    })
    const { unmount: unmount3 } = renderWithProviders(<NodesPage />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText(/You don't have permission to view nodes/i)).toBeInTheDocument()
    unmount3()

    // Error state
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes') throw new Error('Nodes API down')
      return { data: { data: [] } }
    })
    renderWithProviders(<NodesPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Failed to load nodes')).toBeInTheDocument()
    expect(screen.getByText('Nodes API down')).toBeInTheDocument()
  })

  it('renders NodeInventoryDialog live servers, warning message, empty state, and error state', async () => {
    const node = makeDetailedNode()
    apiMocks.get
      .mockResolvedValueOnce({
        data: {
          data: {
            timestamp: '2026-06-24T10:00:00.000Z',
            allocated: { memory: 4096 },
            total: { memory: 32768 },
            message: 'Heartbeat slightly delayed',
            runningServers: [{ serverId: 'srv-1', serverName: 'Lobby-01', port: 25565 }],
          },
        },
      })
      .mockRejectedValueOnce(new Error('inventory err'))

    const { unmount } = renderWithProviders(
      <NodeInventoryDialog node={node} open onOpenChange={vi.fn()} />,
      { queryClient: createFastQueryClient() },
    )

    expect(await screen.findByText('Lobby-01')).toBeInTheDocument()
    expect(screen.getByText('Heartbeat slightly delayed')).toBeInTheDocument()
    expect(screen.getByText('Running: 1')).toBeInTheDocument()
    unmount()

    renderWithProviders(<NodeInventoryDialog node={node} open onOpenChange={vi.fn()} />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText('Failed to load inventory')).toBeInTheDocument()
  })
})
