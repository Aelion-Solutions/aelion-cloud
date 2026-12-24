import { beforeEach, describe, expect, it } from 'vitest'
import { JobStatus, ServerSoftware, ServerStatus, type RestServerGroup, type Server as CloudServer } from '@aelion/shared'
import type { NormalizedServer } from '@/lib/server-normalize'
import type { NodeApiResponse } from '@/types/api-responses'
import {
  buildAttentionHealthyDetail,
  buildAttentionItems,
  buildServersPerNode,
  buildSoftwareBreakdown,
  buildStateBreakdown,
  computeHostMemory,
  formatAuditMessage,
  getMemoryThresholds,
  getPlatformStatus,
  openAdminTab,
  rankServerForOverview,
} from '@/app/(dashboard)/dashboard/dashboard-helpers'

function makeNormalizedServer(overrides: Record<string, unknown> = {}): NormalizedServer<CloudServer> {
  return {
    id: 'srv-1',
    name: 'Lobby',
    status: ServerStatus.RUNNING,
    statusRaw: 'running',
    liveStatus: ServerStatus.RUNNING,
    liveStatusRaw: 'running',
    software: ServerSoftware.PAPER,
    nodeId: 'node-1',
    ...overrides,
  } as unknown as NormalizedServer<CloudServer>
}

describe('dashboard-helpers', () => {
  beforeEach(() => {
    sessionStorage.clear()
  })

  it('computes platform status across healthy, warning, degraded, and unhealthy states', () => {
    expect(
      getPlatformStatus({
        onlineNodes: 2,
        totalNodes: 2,
        memoryPercent: 50,
        hostMemoryPercent: 40,
        crashedCount: 0,
        hasNodeData: true,
      }),
    ).toEqual({ label: 'Operational', stripStatus: 'healthy', issues: [] })

    const warning = getPlatformStatus({
      onlineNodes: 2,
      totalNodes: 3,
      memoryPercent: 88,
      hostMemoryPercent: 86,
      crashedCount: 0,
      hasNodeData: true,
    })
    expect(warning.label).toBe('Attention needed')
    expect(warning.stripStatus).toBe('warning')
    expect(warning.issues).toHaveLength(3)

    const degraded = getPlatformStatus({
      onlineNodes: 1,
      totalNodes: 4,
      memoryPercent: 96,
      hostMemoryPercent: 97,
      crashedCount: 0,
      hasNodeData: true,
    })
    expect(degraded.label).toBe('Degraded')
    expect(degraded.stripStatus).toBe('degraded')

    const unhealthy = getPlatformStatus({
      onlineNodes: 2,
      totalNodes: 2,
      memoryPercent: 40,
      crashedCount: 2,
      errorGroupCount: 1,
      hasNodeData: true,
    })
    expect(unhealthy.label).toBe('Degraded')
    expect(unhealthy.stripStatus).toBe('unhealthy')
    expect(unhealthy.issues.some((i) => i.includes('2 servers crashed'))).toBe(true)
    expect(unhealthy.issues.some((i) => i.includes('1 server group unhealthy'))).toBe(true)
  })

  it('formats audit log messages and stores active admin tab', () => {
    expect(
      formatAuditMessage({
        id: 'a1',
        action: 'create_server',
        resource: 'game_server',
        details: { name: 'Survival' },
        createdAt: '2026-06-24T00:00:00Z',
      }),
    ).toBe('create server: Survival')

    expect(
      formatAuditMessage({
        id: 'a2',
        action: 'restart',
        resource: 'server',
        details: { serverName: 'Lobby' },
        createdAt: '2026-06-24T00:00:00Z',
      }),
    ).toBe('restart: Lobby')

    expect(
      formatAuditMessage({
        id: 'a3',
        action: 'delete',
        resource: 'node',
        resourceId: 'node-1234567890',
        createdAt: '2026-06-24T00:00:00Z',
      }),
    ).toBe('delete: node node-123')

    expect(
      formatAuditMessage({
        id: 'a4',
        action: '',
        resource: '',
        createdAt: '2026-06-24T00:00:00Z',
      }),
    ).toBe('updated: resource')

    openAdminTab('jobs')
    expect(sessionStorage.getItem('settings-tab')).toBe('jobs')
  })

  it('aggregates host memory across nodes and computes thresholds', () => {
    expect(computeHostMemory(undefined)).toBeNull()
    expect(computeHostMemory([{} as NodeApiResponse])).toBeNull()

    const partial = computeHostMemory([
      { hardware: { memory: { total: 16384 } } } as unknown as NodeApiResponse,
    ])
    expect(partial).toEqual({ total: 16384, used: null, available: null, usedPercent: null })

    const full = computeHostMemory([
      {
        hardware: { memory: { total: 16384, available: 8192 } },
        resources: { memoryWarningThreshold: 80 },
      } as unknown as NodeApiResponse,
      {
        hardware: { memory: { total: 16384, available: 4096 } },
        resources: { memoryWarningThreshold: 90 },
      } as unknown as NodeApiResponse,
    ])
    expect(full).toMatchObject({ total: 32768, used: 20480, available: 12288 })
    expect(full?.usedPercent).toBeCloseTo(62.5)

    expect(getMemoryThresholds(undefined)).toEqual({ memoryWarningAt: 85, memoryCriticalAt: 95 })
    expect(
      getMemoryThresholds([
        { resources: { memoryWarningThreshold: 80 } } as unknown as NodeApiResponse,
      ]),
    ).toEqual({ memoryWarningAt: 80, memoryCriticalAt: 90 })
  })

  it('builds attention items covering crashed servers, offline/locked nodes, memory, disk, and failed jobs', () => {
    const items = buildAttentionItems({
      servers: [
        makeNormalizedServer({ id: 's-crash', status: ServerStatus.CRASHED, liveStatus: ServerStatus.CRASHED }),
        makeNormalizedServer({ id: 's-restart', status: ServerStatus.RESTARTING, liveStatus: ServerStatus.RESTARTING }),
        makeNormalizedServer({
          id: 's-prov',
          status: ServerStatus.STARTING,
          statusRaw: 'provisioning',
          liveStatus: ServerStatus.STARTING,
          liveStatusRaw: 'provisioning',
        }),
      ],
      groups: [{ id: 'g1', name: 'Broken', status: 'error' } as unknown as RestServerGroup],
      nodes: [{} as NodeApiResponse, {} as NodeApiResponse],
      jobs: [{ id: 'j1', status: JobStatus.FAILED } as never],
      onlineNodes: 1,
      lockedNodes: 1,
      memoryPercent: 96,
      memoryWarningAt: 85,
      memoryCriticalAt: 95,
      hostMemory: { total: 16384, used: 14746, available: 1638, usedPercent: 90 },
      diskPercent: 92,
      canReadNodes: true,
      canReadJobs: true,
      canReadGroups: true,
    })

    const ids = items.map((i) => i.id)
    expect(ids).toContain('nodes-offline')
    expect(ids).toContain('nodes-locked')
    expect(ids).toContain('restarting')
    expect(ids).toContain('provisioning')
    expect(ids).toContain('memory-critical')
    expect(ids).toContain('host-memory-high')
    expect(ids).toContain('disk-high')
    expect(ids).toContain('jobs-failed')

    // Invoke jobs-failed action callback
    items.find((i) => i.id === 'jobs-failed')?.onAction?.()
    expect(sessionStorage.getItem('settings-tab')).toBe('jobs')

    // Warning alloc + critical host memory branches
    const memOnly = buildAttentionItems({
      onlineNodes: 1,
      lockedNodes: 0,
      memoryPercent: 87,
      memoryWarningAt: 85,
      memoryCriticalAt: 95,
      hostMemory: { total: 16384, used: 16000, available: 384, usedPercent: 97 },
      diskPercent: 20,
      canReadNodes: false,
      canReadJobs: false,
      canReadGroups: false,
    })
    expect(memOnly.map((i) => i.id)).toEqual(['memory-high', 'host-memory-critical'])
  })

  it('builds healthy summary text, server rankings, software/state/node breakdowns', () => {
    expect(buildAttentionHealthyDetail(false, false, [], [])).toBe('Nothing currently requires attention')
    expect(buildAttentionHealthyDetail(true, false, [{} as NodeApiResponse], [])).toBe('All nodes connected')
    expect(
      buildAttentionHealthyDetail(true, true, [{} as NodeApiResponse], [makeNormalizedServer()]),
    ).toBe('All nodes connected and all servers healthy')
    expect(
      buildAttentionHealthyDetail(
        true,
        true,
        [{} as NodeApiResponse],
        [makeNormalizedServer()],
        true,
        [{ id: 'g1', status: 'active' } as unknown as RestServerGroup],
      ),
    ).toBe('All nodes connected, all servers healthy, and all groups healthy')

    expect(
      rankServerForOverview(makeNormalizedServer({ status: ServerStatus.CRASHED, liveStatus: ServerStatus.CRASHED })),
    ).toBe(0)
    expect(
      rankServerForOverview(makeNormalizedServer({ status: ServerStatus.STARTING, liveStatus: ServerStatus.STARTING })),
    ).toBe(1)
    expect(rankServerForOverview(makeNormalizedServer())).toBe(2)
    expect(
      rankServerForOverview(makeNormalizedServer({ status: ServerStatus.STOPPED, liveStatus: ServerStatus.STOPPED })),
    ).toBe(3)

    expect(buildSoftwareBreakdown(undefined)).toEqual([])
    expect(
      buildSoftwareBreakdown([
        makeNormalizedServer({ software: ServerSoftware.PAPER }),
        makeNormalizedServer({ software: ServerSoftware.PAPER }),
        makeNormalizedServer({ software: ServerSoftware.VELOCITY }),
      ]),
    ).toEqual([
      ['Paper', 2],
      ['Velocity (Proxy)', 1],
    ])

    expect(
      buildStateBreakdown({ runningServers: 3, stoppedServers: 0, startingServers: 1, crashedServers: 0 }),
    ).toEqual([
      { label: 'Running', count: 3 },
      { label: 'Transitioning', count: 1 },
    ])

    expect(buildServersPerNode(undefined, new Map())).toEqual([])
    expect(
      buildServersPerNode(
        [
          makeNormalizedServer({ nodeId: 'node-1' }),
          makeNormalizedServer({ nodeId: 'node-1' }),
          makeNormalizedServer({ nodeId: 'node-22222222' }),
          makeNormalizedServer({ nodeId: '' }),
        ],
        new Map([['node-1', 'Edge-01']]),
      ),
    ).toEqual([
      { id: 'node-1', name: 'Edge-01', count: 2 },
      { id: 'node-22222222', name: 'node-222', count: 1 },
      { id: 'unassigned', name: 'Unassigned', count: 1 },
    ])
  })
})
