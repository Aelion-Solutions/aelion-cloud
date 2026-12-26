import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { ServerStatus } from '@aelion/shared'
import { formatMemoryMiB, formatMemoryRatio } from '@/lib/format-memory'
import type { NodeApiResponse } from '@/types/api-responses'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { makeNode, makeServerCard, testAdmin } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import { createFastQueryClient, ensureRadixDomMocks, makeDetailedNode } from '../w2-admin/helpers'
import { makeDetailServer } from '../w2-servers/helpers'

const navState = vi.hoisted(() => ({
  params: { id: '__dynamic__' } as Record<string, string>,
  pathname: '/servers/__dynamic__',
  push: vi.fn(),
  replace: vi.fn(),
  back: vi.fn(),
}))

vi.mock('next/navigation', () => ({
  useRouter: () => ({
    push: navState.push,
    replace: navState.replace,
    back: navState.back,
    forward: vi.fn(),
    refresh: vi.fn(),
    prefetch: vi.fn(),
  }),
  useSearchParams: () => new URLSearchParams(),
  usePathname: () => navState.pathname,
  useParams: () => navState.params,
}))

vi.mock('@/lib/rpc', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/rpc')>()
  return {
    ...actual,
    useConsoleStream: vi.fn(() => ({ status: 'disconnected', reconnect: vi.fn() })),
    usePanelSubscription: vi.fn(),
    sendConsoleCommand: vi.fn(),
  }
})

vi.mock('@/app/(dashboard)/servers/[id]/_components/snapshots-tab', () => ({
  SnapshotsTab: () => <div data-testid="snapshots-tab" />,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/metrics-tab', () => ({
  MetricsTab: () => <div data-testid="metrics-tab" />,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/activity-tab', () => ({
  ActivityTab: () => <div data-testid="activity-tab" />,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/access-tab', () => ({
  AccessTab: () => <div data-testid="access-tab" />,
}))
vi.mock('@/app/(dashboard)/servers/[id]/_components/proxy-tab', () => ({
  ProxyTab: () => <div data-testid="proxy-tab" />,
}))

import { DYNAMIC_ROUTE_PLACEHOLDER, resolveDynamicRouteParam } from '@/lib/route-param'
import {
  getNodeAllocatableDiskMb,
  getNodeDiskWarningThreshold,
  getNodeHostDisk,
} from '@/lib/node-capacity'
import ServerDetailPage from '@/app/(dashboard)/servers/[id]/page'
import NodeDetailPage from '@/app/(dashboard)/nodes/[id]/page'
import LegacyNodeDetailRedirect from '@/app/(dashboard)/node/[id]/page'
import {
  NodeResourcesDialog,
  computeResourceSliderBounds,
} from '@/components/dialogs/node-resources-dialog'
import { NodeCard } from '@/app/(dashboard)/nodes/_components/node-card'
import { computeHostDisk } from '@/app/(dashboard)/dashboard/dashboard-helpers'
import { DashboardSecondaryColumn } from '@/app/(dashboard)/dashboard/dashboard-secondary-column'
import { useConsoleStream, usePanelSubscription } from '@/lib/rpc'

describe('resolveDynamicRouteParam', () => {
  afterEach(() => {
    window.history.replaceState({}, '', '/')
  })

  it('returns valid route params directly and rejects __dynamic__ placeholder', () => {
    expect(resolveDynamicRouteParam('srv-42', '/', 'servers')).toBe('srv-42')
    expect(resolveDynamicRouteParam(['node-9', 'extra'], '/', 'nodes')).toBe('node-9')
    expect(resolveDynamicRouteParam('  srv-trim  ', '/', 'servers')).toBe('srv-trim')
    expect(
      resolveDynamicRouteParam(DYNAMIC_ROUTE_PLACEHOLDER, '/servers/real-123/', 'servers'),
    ).toBe('real-123')
    expect(
      resolveDynamicRouteParam(DYNAMIC_ROUTE_PLACEHOLDER, '/servers/srv%20space?tab=console#top', 'servers'),
    ).toBe('srv space')
  })

  it('falls back to window.location.pathname when both params and pathname are __dynamic__', () => {
    window.history.replaceState({}, '', '/nodes/node-from-window?view=overview')
    expect(
      resolveDynamicRouteParam(DYNAMIC_ROUTE_PLACEHOLDER, '/nodes/__dynamic__', 'nodes'),
    ).toBe('node-from-window')

    window.history.replaceState({}, '', '/servers/__dynamic__')
    expect(
      resolveDynamicRouteParam(DYNAMIC_ROUTE_PLACEHOLDER, '/servers/__dynamic__', 'servers'),
    ).toBe('')

    window.history.replaceState({}, '', '/servers/%5F%5Fdynamic%5F%5F')
    expect(
      resolveDynamicRouteParam(DYNAMIC_ROUTE_PLACEHOLDER, '/', 'servers'),
    ).toBe('')
  })

  it('handles malformed percent encoding and mismatched segments safely', () => {
    expect(resolveDynamicRouteParam(undefined, '/servers/%E0%A4%A', 'servers')).toBe('%E0%A4%A')
    expect(resolveDynamicRouteParam(undefined, '/other/abc', 'servers')).toBe('')
    expect(resolveDynamicRouteParam(null, null, 'servers')).toBe('')
  })
})

describe('Static export __dynamic__ route recovery on detail pages', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    ensureRadixDomMocks()
    seedAuthUser(testAdmin)
    navState.params = { id: DYNAMIC_ROUTE_PLACEHOLDER }
    navState.pathname = '/servers/__dynamic__'
    window.history.replaceState({}, '', '/')
  })

  afterEach(() => {
    window.history.replaceState({}, '', '/')
  })

  it('ServerDetailPage recovers real server id from window.location.pathname and skips __dynamic__', async () => {
    window.history.replaceState({}, '', '/servers/srv-real-99')
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/servers/srv-real-99') {
        return {
          data: {
            data: makeDetailServer({ id: 'srv-real-99', name: 'Live Staging Survival' }),
          },
        }
      }
      return { data: { data: [] } }
    })

    renderWithProviders(<ServerDetailPage />, { queryClient: createFastQueryClient() })

    expect(await screen.findByRole('heading', { name: 'Live Staging Survival' })).toBeInTheDocument()
    expect(apiMocks.get).toHaveBeenCalledWith('/api/servers/srv-real-99')
    expect(apiMocks.get).not.toHaveBeenCalledWith('/api/servers/__dynamic__')
    expect(useConsoleStream).toHaveBeenCalledWith('srv-real-99', expect.any(Object), true)
    expect(usePanelSubscription).toHaveBeenCalledWith(
      { serverIds: ['srv-real-99'], enabled: true },
      expect.any(Object),
    )
  })

  it('ServerDetailPage renders loading skeleton instead of Server not found when id is unresolved', () => {
    window.history.replaceState({}, '', '/servers/__dynamic__')
    renderWithProviders(<ServerDetailPage />, { queryClient: createFastQueryClient() })

    expect(screen.queryByText('Server not found')).not.toBeInTheDocument()
    expect(apiMocks.get).not.toHaveBeenCalledWith(expect.stringContaining('/api/servers'))
    expect(useConsoleStream).toHaveBeenCalledWith('', expect.any(Object), false)
    expect(usePanelSubscription).toHaveBeenCalledWith(
      { serverIds: [], enabled: false },
      expect.any(Object),
    )
  })

  it('NodeDetailPage recovers real node id from window.location.pathname and avoids __dynamic__ fetch', async () => {
    navState.pathname = '/nodes/__dynamic__'
    window.history.replaceState({}, '', '/nodes/node-real-77')
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes/node-real-77') {
        return {
          data: {
            data: makeDetailedNode({
              id: 'node-real-77',
              name: 'Staging Edge Node',
              maxAllocatableDisk: 184320,
            }),
          },
        }
      }
      return { data: { data: [] } }
    })

    renderWithProviders(<NodeDetailPage />, { queryClient: createFastQueryClient() })

    expect(await screen.findByRole('heading', { name: 'Staging Edge Node' })).toBeInTheDocument()
    expect(apiMocks.get).toHaveBeenCalledWith('/api/nodes/node-real-77')
    expect(apiMocks.get).not.toHaveBeenCalledWith('/api/nodes/__dynamic__')
    expect(usePanelSubscription).toHaveBeenCalledWith(
      { nodeIds: ['node-real-77'], enabled: true },
      expect.any(Object),
    )
  })

  it('NodeDetailPage renders loading skeleton instead of Node not found when id is unresolved', () => {
    navState.pathname = '/nodes/__dynamic__'
    window.history.replaceState({}, '', '/nodes/__dynamic__')
    renderWithProviders(<NodeDetailPage />, { queryClient: createFastQueryClient() })

    expect(screen.queryByText('Node not found')).not.toBeInTheDocument()
    expect(apiMocks.get).not.toHaveBeenCalledWith(expect.stringContaining('/api/nodes'))
    expect(apiMocks.get).not.toHaveBeenCalledWith(expect.stringContaining('/api/servers'))
    expect(usePanelSubscription).toHaveBeenCalledWith(
      { nodeIds: [], enabled: false },
      expect.any(Object),
    )
  })

  it('LegacyNodeDetailRedirect resolves real id from pathname and never redirects to /nodes/__dynamic__', () => {
    navState.pathname = '/node/__dynamic__'
    window.history.replaceState({}, '', '/node/__dynamic__')
    const unresolved = renderWithProviders(<LegacyNodeDetailRedirect />)
    expect(navState.replace).not.toHaveBeenCalled()
    unresolved.unmount()

    window.history.replaceState({}, '', '/node/node-legacy-5')
    renderWithProviders(<LegacyNodeDetailRedirect />)
    expect(navState.replace).toHaveBeenCalledWith('/nodes/node-legacy-5')
  })
})

describe('NodeResourcesDialog overcommit sliders & /api/nodes PUT endpoint', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('computeResourceSliderBounds guarantees min <= max and exposes overcommit headroom', () => {
    expect(
      computeResourceSliderBounds({
        allocated: 112640,
        minFloor: 1024,
        physicalCap: 90506,
        hardwareTotal: 100746,
        effectiveMax: 184320,
        allowOvercommit: true,
        overcommitMultiplier: 4,
      }),
    ).toEqual({ min: 112640, max: 402984 })

    expect(
      computeResourceSliderBounds({
        allocated: 0,
        minFloor: 512,
        physicalCap: 15360,
        hardwareTotal: 16384,
        effectiveMax: 15360,
        allowOvercommit: false,
      }),
    ).toEqual({ min: 512, max: 15360 })

    // Already overcommitted even when toggle is off still keeps min <= value <= max
    expect(
      computeResourceSliderBounds({
        allocated: 6,
        minFloor: 0.5,
        physicalCap: 3,
        hardwareTotal: 4,
        effectiveMax: 8,
        allowOvercommit: false,
      }),
    ).toEqual({ min: 6, max: 8 })
  })

  it('renders un-wedged Disk/CPU sliders on overcommitted node, preserves fractional CPU, and submits to /api/nodes/:id', async () => {
    apiMocks.put.mockResolvedValueOnce({ data: { success: true } })
    const onOpenChange = vi.fn()
    const overcommittedNode = makeNode({
      id: 'node-overcommit',
      name: 'Overcommit-01',
      resources: { cpu: 8, memory: 16384, disk: 184320 },
      allocatedResources: { cpu: 6, memory: 4096, disk: 112640 },
      maxAllocatableRam: 15360,
      maxAllocatableDisk: 184320,
      maxAllocatableCores: 8,
      reservedRam: 1024,
      reservedDisk: 10240,
      reservedCores: 1,
      allowCpuOverallocation: true,
      allowMemoryOverallocation: false,
      hardware: {
        cpu: { model: 'Test CPU', cores: 4, threads: 8, speed: 3500 },
        memory: { total: 16384, available: 8192 },
        storage: { total: 100746, available: 70000 },
      },
    })

    renderWithProviders(
      <NodeResourcesDialog node={overcommittedNode} open onOpenChange={onOpenChange} />,
    )

    const diskInput = screen.getByLabelText('Max Disk') as HTMLInputElement
    const cpuInput = screen.getByLabelText('Max CPU') as HTMLInputElement

    expect(Number(diskInput.min)).toBe(112640)
    expect(Number(diskInput.max)).toBeGreaterThanOrEqual(184320)
    expect(Number(diskInput.min)).toBeLessThanOrEqual(Number(diskInput.max))
    expect(Number(diskInput.value)).toBe(184320)

    expect(Number(cpuInput.min)).toBe(6)
    expect(Number(cpuInput.max)).toBeGreaterThanOrEqual(8)
    expect(Number(cpuInput.value)).toBe(8)

    // Adjust Disk to 200000 MB and CPU to fractional 6.5 cores
    fireEvent.focus(diskInput)
    fireEvent.change(diskInput, { target: { value: '200000' } })
    fireEvent.blur(diskInput)
    expect(Number(diskInput.value)).toBe(200000)

    fireEvent.focus(cpuInput)
    fireEvent.change(cpuInput, { target: { value: '6.5' } })
    fireEvent.blur(cpuInput)
    expect(Number(cpuInput.value)).toBe(6.5)

    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/nodes/node-overcommit',
        expect.objectContaining({
          maxAllocatableDisk: 200000,
          maxAllocatableCores: 6.5,
        }),
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Node resources updated')
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})

describe('Host disk visibility (node-capacity, NodeCard, DashboardSecondaryColumn)', () => {
  it('computes host disk usage, allocatable disk ceiling, and warning threshold', () => {
    expect(getNodeHostDisk({})).toBeNull()
    expect(getNodeHostDisk({ hardware: { storage: { total: 100_000 } } })).toEqual({
      total: 100_000,
      available: null,
      used: null,
      usedPercent: null,
    })
    expect(
      getNodeHostDisk({ hardware: { storage: { total: 100_000, available: 70_000 } } }),
    ).toEqual({
      total: 100_000,
      available: 70_000,
      used: 30_000,
      usedPercent: 30,
    })

    expect(getNodeAllocatableDiskMb({ maxAllocatableDisk: 184320, resources: { disk: 100000 } })).toBe(184320)
    expect(getNodeAllocatableDiskMb({ resources: { disk: 100000 } })).toBe(100000)
    expect(getNodeAllocatableDiskMb({})).toBe(0)
    expect(getNodeDiskWarningThreshold({ resources: { diskWarningThreshold: 90 } })).toBe(90)
    expect(getNodeDiskWarningThreshold({})).toBe(85)
  })

  it('NodeCard renders Host disk bar and Disk free space alongside allocated disk quota', () => {
    const noop = vi.fn()
    const node = makeNode({
      id: 'node-disk-1',
      name: 'Disk-Edge-01',
      isConnected: true,
      resources: { cpu: 8, memory: 16384, disk: 100_000 },
      maxAllocatableDisk: 200_000,
      allocatedResources: { cpu: 2, memory: 4096, disk: 100_000 },
      hardware: {
        cpu: { model: 'CPU', cores: 8, threads: 16, speed: 3200 },
        memory: { total: 16384, available: 8192 },
        storage: { total: 100_000, available: 70_000 },
      },
    })

    const { unmount } = renderWithProviders(
      <NodeCard
        node={node}
        servers={[makeServerCard({ status: ServerStatus.RUNNING })]}
        canUpdate
        canDelete
        onInventory={noop}
        onEdit={noop}
        onDelete={noop}
        onAuth={noop}
        onRemoteConfig={noop}
        onResources={noop}
      />,
    )

    expect(screen.getByText('Host disk')).toBeInTheDocument()
    expect(screen.getByText('30%')).toBeInTheDocument()
    expect(screen.getByText('Disk free:')).toBeInTheDocument()
    unmount()

    // Pending host disk usage (total present, available missing) shows "-"
    const pendingNode = makeNode({
      id: 'node-disk-2',
      name: 'Disk-Edge-02',
      isConnected: true,
      hardware: {
        storage: { total: 100_000, available: Number.NaN },
      },
    })
    renderWithProviders(
      <NodeCard
        node={pendingNode}
        servers={[]}
        canUpdate
        canDelete
        onInventory={noop}
        onEdit={noop}
        onDelete={noop}
        onAuth={noop}
        onRemoteConfig={noop}
        onResources={noop}
      />,
    )
    expect(screen.getByText('Host disk')).toBeInTheDocument()
    expect(screen.getByText('-')).toBeInTheDocument()
  })

  it('computeHostDisk aggregates fleet storage and DashboardSecondaryColumn renders Host disk bars', () => {
    expect(computeHostDisk(undefined)).toBeNull()
    expect(computeHostDisk([{} as NodeApiResponse])).toBeNull()

    const pending = computeHostDisk([
      { hardware: { storage: { total: 100_000 } } } as NodeApiResponse,
    ])
    expect(pending).toEqual({ total: 100_000, used: null, available: null, usedPercent: null })

    const full = computeHostDisk([
      { hardware: { storage: { total: 100_000, available: 75_000 } } } as NodeApiResponse,
      { hardware: { storage: { total: 100_000, available: 25_000 } } } as NodeApiResponse,
    ])
    expect(full).toMatchObject({ total: 200_000, used: 100_000, available: 100_000, usedPercent: 50 })

    const baseProps = {
      permissions: {
        canReadServers: false,
        canReadNodes: true,
        canCreateNodes: false,
        canReadGroups: false,
        canReadUsers: false,
        canReadJobs: false,
      },
      nodesQuery: { isLoading: false, isError: false },
      jobsQuery: { isLoading: false, isError: false },
      jobStatsQuery: {},
      nodes: [makeNode()],
      activeJobs: [],
      recentFailedJobs: [],
      quickActions: [],
      stateBreakdown: [],
      softwareBreakdown: [] as Array<[string, number]>,
      serversPerNode: [],
    }

    const v1 = renderWithProviders(
      <DashboardSecondaryColumn
        {...baseProps}
        metrics={{
          allocatableMemory: 15360,
          allocatedMemory: 4096,
          memoryPercent: 26.7,
          memoryWarningAt: 85,
          memoryCriticalAt: 95,
          hostMemory: null,
          hostDisk: full,
          totalDisk: 200_000,
          allocatedDisk: 112_640,
          diskPercent: 56.3,
          nodeOnlinePercent: 100,
          onlineNodes: 1,
          serversRunningPercent: 0,
          runningServers: 0,
          playerPercent: 0,
          totalPlayers: 0,
          playerCapacity: 0,
        }}
      />,
    )
    expect(screen.getByText('Host disk')).toBeInTheDocument()
    expect(
      screen.getByText(`${formatMemoryRatio(100_000, 200_000)} used`),
    ).toBeInTheDocument()
    v1.unmount()

    renderWithProviders(
      <DashboardSecondaryColumn
        {...baseProps}
        metrics={{
          allocatableMemory: 15360,
          allocatedMemory: 4096,
          memoryPercent: 26.7,
          memoryWarningAt: 85,
          memoryCriticalAt: 95,
          hostMemory: null,
          hostDisk: pending,
          totalDisk: 200_000,
          allocatedDisk: 112_640,
          diskPercent: 56.3,
          nodeOnlinePercent: 100,
          onlineNodes: 1,
          serversRunningPercent: 0,
          runningServers: 0,
          playerPercent: 0,
          totalPlayers: 0,
          playerCapacity: 0,
        }}
      />,
    )
    expect(
      screen.getByText(`${formatMemoryMiB(100_000)} · usage pending`),
    ).toBeInTheDocument()
  })
})
