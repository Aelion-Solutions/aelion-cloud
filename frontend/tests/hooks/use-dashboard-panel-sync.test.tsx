import { beforeEach, describe, expect, it, vi } from 'vitest'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { create } from '@bufbuild/protobuf'
import { timestampFromDate } from '@bufbuild/protobuf/wkt'
import {
  CpuInfoSchema,
  DetectedHardwareSchema,
  NodeLiveStatus,
  NodeResourcesSchema,
  NodeSchema,
  ServerGroupSchema,
  ServerSchema,
  ServerStatus,
  ServerType,
  SystemInfoSchema,
  type RestServerGroup,
} from '@aelion/shared'
import type { NodeCardApiData } from '@/types/api-responses'
import { useDashboardPanelSync } from '@/hooks/use-dashboard-panel-sync'
import type { usePanelSubscription } from '@/lib/rpc'

type PanelHandlers = Parameters<typeof usePanelSubscription>[1]

const panelMock = vi.hoisted(() => {
  let latestHandlers: PanelHandlers | undefined
  const usePanelSubscriptionMock = vi.fn(
    (_options?: unknown, handlers?: PanelHandlers) => {
      latestHandlers = handlers
      return { status: 'connected' as const }
    },
  )
  return {
    usePanelSubscription: usePanelSubscriptionMock,
    getHandlers: () => latestHandlers,
    reset: () => {
      latestHandlers = undefined
      usePanelSubscriptionMock.mockClear()
    },
  }
})

vi.mock('@/lib/rpc', () => ({
  usePanelSubscription: panelMock.usePanelSubscription,
}))

describe('useDashboardPanelSync', () => {
  let queryClient: QueryClient

  beforeEach(() => {
    vi.clearAllMocks()
    panelMock.reset()
    queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, gcTime: 0 } },
    })
  })

  function mountSync() {
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    )
    return renderHook(() => useDashboardPanelSync(true), { wrapper })
  }

  it('syncs server create/update/status/delete events across PROVISIONING -> STARTING -> RUNNING', () => {
    queryClient.setQueryData<RestServerGroup[]>(['groups'], [
      {
        id: 'grp-1',
        name: 'Lobby',
        type: 'lobby',
        templateId: 'tpl-1',
        servers: [],
      } as unknown as RestServerGroup,
    ])
    queryClient.setQueryData(['servers'], [])

    mountSync()
    const handlers = panelMock.getHandlers()!

    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries')
    handlers.onConnect?.()
    expect(invalidateSpy).toHaveBeenCalled()

    // Server created in STARTING starts in provisioning snapshot
    const createdProto = create(ServerSchema, {
      id: 'srv-1',
      name: 'Lobby-1',
      groupId: 'grp-1',
      nodeId: 'node-1',
      type: ServerType.LOBBY,
      status: ServerStatus.STARTING,
      memory: 1024,
    })
    handlers.onServerCreated?.(createdProto)

    const serversAfterCreate = queryClient.getQueryData<Array<{ id: string; statusRaw: string }>>(['servers'])
    expect(serversAfterCreate).toHaveLength(1)
    expect(serversAfterCreate?.[0]?.statusRaw).toBe('provisioning')

    const groupsAfterCreate = queryClient.getQueryData<RestServerGroup[]>(['groups'])
    expect(groupsAfterCreate?.[0]?.servers).toContain('srv-1')

    // Subsequent onServerUpdated with STARTING displays real STARTING transition (does not snap back to provisioning)
    queryClient.setQueryData(['server', 'srv-1'], serversAfterCreate?.[0])
    handlers.onServerUpdated?.(
      create(ServerSchema, {
        ...createdProto,
        name: 'Lobby-1-renamed',
        status: ServerStatus.STARTING,
      }),
    )
    expect(
      queryClient.getQueryData<Array<{ name: string; statusRaw: string }>>(['servers'])?.[0],
    ).toMatchObject({ name: 'Lobby-1-renamed', statusRaw: 'starting' })
    expect(
      queryClient.getQueryData<{ name: string; statusRaw: string }>(['server', 'srv-1']),
    ).toMatchObject({ name: 'Lobby-1-renamed', statusRaw: 'starting' })

    // Live status patch updates server to RUNNING
    handlers.onServerStatus?.({ serverId: 'srv-1', status: ServerStatus.RUNNING })
    expect(
      queryClient.getQueryData<{ status: ServerStatus }>(['server', 'srv-1'])?.status,
    ).toBe(ServerStatus.RUNNING)

    // Delete removes server from list, inactive detail cache, and group membership
    handlers.onServerDeleted?.('srv-1')
    expect(queryClient.getQueryData<unknown[]>(['servers'])).toEqual([])
    expect(queryClient.getQueryData(['server', 'srv-1'])).toBeUndefined()
    expect(queryClient.getQueryData<RestServerGroup[]>(['groups'])?.[0]?.servers).toEqual([])
  })

  it('does not trigger a refetch on an actively observed server detail query when ServerDeleted arrives', async () => {
    const fetchSpy = vi.fn().mockResolvedValue({ id: 'srv-active', name: 'Active' })
    queryClient.setQueryData(['servers'], [{ id: 'srv-active', name: 'Active' }])
    queryClient.setQueryData(['server', 'srv-active'], { id: 'srv-active', name: 'Active' })

    const { useQuery } = await import('@tanstack/react-query')
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    )
    renderHook(
      () => {
        useDashboardPanelSync(true)
        return useQuery({
          queryKey: ['server', 'srv-active'],
          queryFn: fetchSpy,
          staleTime: Infinity,
        })
      },
      { wrapper },
    )

    const handlers = panelMock.getHandlers()!
    handlers.onServerDeleted?.('srv-active')

    // Give React Query a microtask tick to ensure no spurious 404 refetch starts
    await Promise.resolve()
    expect(fetchSpy).not.toHaveBeenCalled()
    expect(queryClient.getQueryData<unknown[]>(['servers'])).toEqual([])
  })

  it('syncs group and node lifecycle, heartbeat, and hardware events', () => {
    queryClient.setQueryData<RestServerGroup[]>(['groups'], [])
    queryClient.setQueryData<NodeCardApiData[]>(['nodes'], [])

    mountSync()
    const handlers = panelMock.getHandlers()!

    const groupProto = create(ServerGroupSchema, {
      id: 'grp-2',
      name: 'Minigames',
      type: ServerType.GAME,
      templateId: 'tpl-2',
    })
    handlers.onGroupCreated?.(groupProto)
    expect(queryClient.getQueryData<RestServerGroup[]>(['groups'])).toHaveLength(1)

    handlers.onGroupUpdated?.(create(ServerGroupSchema, { ...groupProto, name: 'Minigames v2' }))
    expect(queryClient.getQueryData<RestServerGroup>(['group', 'grp-2'])?.name).toBe('Minigames v2')

    handlers.onGroupDeleted?.('grp-2')
    expect(queryClient.getQueryData<RestServerGroup[]>(['groups'])).toEqual([])
    expect(queryClient.getQueryData(['group', 'grp-2'])).toBeUndefined()

    // Node events
    const nodeProto = create(NodeSchema, {
      id: 'node-1',
      name: 'Edge-1',
      hostname: 'edge-1.example.test',
      resources: create(NodeResourcesSchema, { cpu: 8, memory: 16384, disk: 500000 }),
      allocatedResources: create(NodeResourcesSchema, { cpu: 2, memory: 4096, disk: 10000 }),
      isConnected: false,
    })
    handlers.onNodeUpdated?.(nodeProto)
    expect(queryClient.getQueryData<NodeCardApiData[]>(['nodes'])).toHaveLength(1)
    expect(queryClient.getQueryData<NodeCardApiData>(['node', 'node-1'])?.name).toBe('Edge-1')

    handlers.onNodeConnected?.('node-1')
    expect(queryClient.getQueryData<NodeCardApiData>(['node', 'node-1'])?.isConnected).toBe(true)

    handlers.onNodeStatus?.({ nodeId: 'node-1', status: NodeLiveStatus.MAINTENANCE })
    expect(queryClient.getQueryData<NodeCardApiData>(['node', 'node-1'])?.liveStatus).toBe('maintenance')

    handlers.onNodeHeartbeat?.({
      nodeId: 'node-1',
      timestamp: timestampFromDate(new Date('2026-06-24T12:00:00.000Z')),
      resources: create(NodeResourcesSchema, { cpu: 16, memory: 32768, disk: 1000000 }),
      allocatedResources: create(NodeResourcesSchema, { cpu: 4, memory: 8192, disk: 20000 }),
    } as never)
    expect(queryClient.getQueryData<NodeCardApiData>(['node', 'node-1'])?.resources.cpu).toBe(16)

    handlers.onNodeDisconnected?.('node-1')
    expect(queryClient.getQueryData<NodeCardApiData>(['node', 'node-1'])?.isConnected).toBe(false)

    const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries')
    const detectedHw = create(DetectedHardwareSchema, {
      cpu: create(CpuInfoSchema, { model: 'AMD EPYC 9354', cores: 32, threads: 64, speed: 3250 }),
      system: create(SystemInfoSchema, {
        os: 'Linux',
        hostname: 'edge-1.example.test',
        uptime: 12345,
      }),
      detectedAt: '2026-06-24T12:05:00.000Z',
    })
    handlers.onNodeHardware?.(detectedHw)
    expect(invalidateSpy).not.toHaveBeenCalled()
    expect(queryClient.getQueryData<NodeCardApiData[]>(['nodes'])?.[0]?.hardware?.cpu?.model).toBe(
      'AMD EPYC 9354',
    )
    expect(queryClient.getQueryData<NodeCardApiData>(['node', 'node-1'])?.hardwareUpdatedAt).toBe(
      '2026-06-24T12:05:00.000Z',
    )

    // Undefined or unmatched hardware event never invalidates the nodes query
    handlers.onNodeHardware?.()
    handlers.onNodeHardware?.(
      create(DetectedHardwareSchema, {
        system: create(SystemInfoSchema, { hostname: 'unknown-host.example.test' }),
      }),
    )
    expect(invalidateSpy).not.toHaveBeenCalled()
  })

  it('preserves cached CPU and disk allocations when heartbeat omits them or sends daemon zeroes', () => {
    const initialNode: NodeCardApiData = {
      id: 'node-1',
      name: 'Edge-1',
      hostname: 'edge-1.example.test',
      status: null,
      liveStatus: 'online',
      resources: { cpu: 16, memory: 32768, disk: 204800, memoryWarningThreshold: 85 },
      allocatedResources: { cpu: 22, memory: 12288, disk: 112640 },
      maxAllocatableRam: 30720,
      maxAllocatableDisk: 184320,
      tags: [],
      reservedPorts: [],
      createdAt: '2026-06-24T00:00:00.000Z',
      updatedAt: '2026-06-24T00:00:00.000Z',
      isConnected: true,
    }
    queryClient.setQueryData<NodeCardApiData[]>(['nodes'], [initialNode])
    queryClient.setQueryData<NodeCardApiData>(['node', 'node-1'], initialNode)

    mountSync()
    const handlers = panelMock.getHandlers()!

    // Raw daemon-style heartbeat (cpu=0, disk=0, memory=12288) must not zero out cpu or disk.
    handlers.onNodeHeartbeat?.({
      nodeId: 'node-1',
      timestamp: timestampFromDate(new Date('2026-06-24T12:01:00.000Z')),
      resources: create(NodeResourcesSchema, { cpu: 16, memory: 32768, disk: 204800 }),
      allocatedResources: create(NodeResourcesSchema, { cpu: 0, memory: 12288, disk: 0 }),
      runningServers: ['srv-1'],
    } as never)

    expect(queryClient.getQueryData<NodeCardApiData[]>(['nodes'])?.[0]?.allocatedResources).toEqual({
      cpu: 22,
      memory: 12288,
      disk: 112640,
    })
    expect(queryClient.getQueryData<NodeCardApiData>(['node', 'node-1'])?.allocatedResources).toEqual({
      cpu: 22,
      memory: 12288,
      disk: 112640,
    })

    // Heartbeat without allocatedResources (e.g. backend DB miss) preserves all cached allocations.
    handlers.onNodeHeartbeat?.({
      nodeId: 'node-1',
      timestamp: timestampFromDate(new Date('2026-06-24T12:02:00.000Z')),
    } as never)
    expect(queryClient.getQueryData<NodeCardApiData>(['node', 'node-1'])?.allocatedResources).toEqual({
      cpu: 22,
      memory: 12288,
      disk: 112640,
    })

    // NodeUpdated without allocatedResources preserves cached allocations and capacity ceilings.
    handlers.onNodeUpdated?.(
      create(NodeSchema, {
        id: 'node-1',
        name: 'Edge-1',
        hostname: 'edge-1.example.test',
        resources: create(NodeResourcesSchema, { cpu: 16, memory: 32768, disk: 204800 }),
        isConnected: true,
      }),
    )
    const afterUpdate = queryClient.getQueryData<NodeCardApiData>(['node', 'node-1'])
    expect(afterUpdate?.allocatedResources).toEqual({ cpu: 22, memory: 12288, disk: 112640 })
    expect(afterUpdate?.maxAllocatableDisk).toBe(184320)
    expect(afterUpdate?.resources.memoryWarningThreshold).toBe(85)

    // Legitimate empty node (memory=0 and 0 running servers) resets allocations to 0.
    handlers.onNodeHeartbeat?.({
      nodeId: 'node-1',
      timestamp: timestampFromDate(new Date('2026-06-24T12:03:00.000Z')),
      allocatedResources: create(NodeResourcesSchema, { cpu: 0, memory: 0, disk: 0 }),
      runningServers: [],
    } as never)
    expect(queryClient.getQueryData<NodeCardApiData>(['node', 'node-1'])?.allocatedResources).toEqual({
      cpu: 0,
      memory: 0,
      disk: 0,
    })
  })

  it('refreshes the templates when a group reports a new template version or sync state', () => {
    mountSync()
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries')
    const group = (currentRevision: number, status: string) =>
      create(ServerGroupSchema, {
        id: 'grp-1',
        name: 'Lobby',
        templateId: 'tpl-1',
        templateDrift: { currentRevision, deployedRevision: 1 },
        templateSync: { ready: status === 'synced', nodes: [{ nodeId: 'n1', status }] },
      })
    const handlers = panelMock.getHandlers()!
    queryClient.setQueryData<RestServerGroup[]>(['groups'], [])
    handlers.onGroupCreated?.(group(1, 'synced'))
    handlers.onGroupUpdated?.(group(1, 'synced'))
    expect(invalidate).not.toHaveBeenCalled()

    handlers.onGroupUpdated?.(group(2, 'outdated'))
    handlers.onGroupUpdated?.(group(2, 'synced'))
    expect(invalidate).toHaveBeenCalledTimes(2)
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['templates'] })
  })
})
