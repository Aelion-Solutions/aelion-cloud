import { describe, expect, it } from 'vitest'
import type { QueryClient } from '@tanstack/react-query'
import {
  buildHeartbeatAllocatedResourcesPatch,
  patchDashboardNodeLiveFields,
  removeGroupFromList,
  removeServerFromList,
  syncGroupMembershipOnServerChange,
  upsertGroupInList,
  upsertServerInList,
} from '@/lib/dashboard-panel-cache'
import { ServerManagementType } from '@aelion/shared'
import { normalizeServerFromApi } from '@/lib/server-normalize'
import type { RestServerGroup } from '@aelion/shared'
import type { NodeCardApiData } from '@/types/api-responses'

function createMemoryQueryClient(initialNodes: NodeCardApiData[]): QueryClient & {
  getNodes: () => NodeCardApiData[]
  getDetail: () => NodeCardApiData | undefined
} {
  let nodes = initialNodes
  let detail: NodeCardApiData | undefined = initialNodes[0]
  return {
    setQueryData: (_key: unknown, updater: unknown) => {
      if (typeof updater !== 'function') return
      const key = _key as unknown[]
      if (Array.isArray(key) && key[0] === 'nodes') {
        nodes = (updater as (current: NodeCardApiData[]) => NodeCardApiData[])(nodes)
      }
      if (Array.isArray(key) && key[0] === 'node') {
        detail = (updater as (current: NodeCardApiData | undefined) => NodeCardApiData | undefined)(
          detail,
        )
      }
    },
    getNodes: () => nodes,
    getDetail: () => detail,
  } as QueryClient & {
    getNodes: () => NodeCardApiData[]
    getDetail: () => NodeCardApiData | undefined
  }
}

describe('dashboard-panel-cache', () => {
  const serverA = normalizeServerFromApi({
    id: 'a',
    name: 'A',
    type: 'java',
    status: 'stopped',
    memory: 512,
  })

  const serverB = normalizeServerFromApi({
    id: 'b',
    name: 'B',
    type: 'java',
    status: 'running',
    memory: 1024,
  })

  it('upserts servers by id and leaves unfetched caches undefined', () => {
    expect(upsertServerInList(undefined, serverA)).toBeUndefined()
    const initial = [serverA]
    const updated = normalizeServerFromApi({
      id: serverA.id,
      name: serverA.name,
      type: 'java',
      status: 'running',
      memory: serverA.memory,
    })
    const result = upsertServerInList(initial, updated)
    expect(result).toHaveLength(1)
    expect(result?.[0]?.statusRaw).toBe('running')
  })

  it('appends new servers', () => {
    const result = upsertServerInList([serverA], serverB)
    expect(result?.map((s) => s.id)).toEqual(['a', 'b'])
  })

  it('removes servers by id', () => {
    const result = removeServerFromList([serverA, serverB], 'a')
    expect(result?.map((s) => s.id)).toEqual(['b'])
  })

  it('upserts and removes groups', () => {
    const group: RestServerGroup = {
      id: 'g1',
      name: 'Group',
      type: 'lobby',
      templateId: 't1',
      scaling: { minInstances: 1, maxInstances: 2, cooldownPeriod: 300 },
    }
    expect(upsertGroupInList(undefined, group)).toBeUndefined()
    const list = upsertGroupInList([], group)
    expect(list).toHaveLength(1)

    const updated = upsertGroupInList(list, { ...group, name: 'Renamed' })
    expect(updated?.[0]?.name).toBe('Renamed')

    const filtered = removeGroupFromList(updated, 'g1')
    expect(filtered).toEqual([])
  })

  it('preserves capacityDrain across panel updates that omit it', () => {
    const draining: RestServerGroup = {
      id: 'g1',
      name: 'lobbies',
      type: 'lobby',
      templateId: 't1',
      scaling: {
        minInstances: 1,
        maxInstances: 5,
        cooldownPeriod: 300,
        capacityDrain: { startedAt: '2026-07-27T19:00:00.000Z' },
        lastScaleEvent: {
          at: '2026-07-27T19:00:00.000Z',
          action: 'hold',
          message: 'Capacity drain started - waiting for ephemeral group servers to empty',
        },
      },
    }
    const list = upsertGroupInList([], draining)
    const stripped: RestServerGroup = {
      ...draining,
      scaling: {
        minInstances: 1,
        maxInstances: 5,
        cooldownPeriod: 300,
        lastScaleEvent: {
          at: '2026-07-27T19:09:15.000Z',
          action: 'hold',
          message: 'Capacity drain: waiting for 1 server(s) with players to drain',
          currentInstances: 1,
          desiredInstances: 0,
        },
      },
    }
    const merged = upsertGroupInList(list, stripped)
    expect(merged?.[0]?.scaling?.capacityDrain?.startedAt).toBe('2026-07-27T19:00:00.000Z')
  })

  it('preserves nested template when live update omits it', () => {
    const withTemplate: RestServerGroup = {
      id: 'g1',
      name: 'lobbies',
      type: 'lobby',
      templateId: 't1',
      template: { id: 't1', name: 'Lobby Template', revision: 3, fileCount: 12 },
      scaling: { minInstances: 1, maxInstances: 5, cooldownPeriod: 300 },
    }
    const list = upsertGroupInList([], withTemplate)
    const stripped: RestServerGroup = {
      ...withTemplate,
      template: null,
      name: 'lobbies-renamed',
    }
    const merged = upsertGroupInList(list, stripped)
    expect(merged?.[0]?.name).toBe('lobbies-renamed')
    expect(merged?.[0]?.template?.name).toBe('Lobby Template')
  })

  it('reconstructs capacityDrain from active drain lastScaleEvent', () => {
    const base: RestServerGroup = {
      id: 'g1',
      name: 'lobbies',
      type: 'lobby',
      templateId: 't1',
      scaling: { minInstances: 1, maxInstances: 5, cooldownPeriod: 300 },
    }
    const hold: RestServerGroup = {
      ...base,
      scaling: {
        minInstances: 1,
        maxInstances: 5,
        cooldownPeriod: 300,
        lastScaleEvent: {
          at: '2026-07-27T19:09:15.000Z',
          action: 'hold',
          message: 'Capacity drain: waiting for 1 server(s) with players to drain',
        },
      },
    }
    const merged = upsertGroupInList([base], hold)
    expect(merged?.[0]?.scaling?.capacityDrain?.startedAt).toBe('2026-07-27T19:09:15.000Z')
  })

  it('clears capacityDrain when drain completes', () => {
    const draining: RestServerGroup = {
      id: 'g1',
      name: 'lobbies',
      type: 'lobby',
      templateId: 't1',
      scaling: {
        minInstances: 1,
        maxInstances: 5,
        cooldownPeriod: 300,
        capacityDrain: { startedAt: '2026-07-27T19:00:00.000Z' },
      },
    }
    const done: RestServerGroup = {
      ...draining,
      scaling: {
        minInstances: 1,
        maxInstances: 5,
        cooldownPeriod: 300,
        lastScaleEvent: {
          at: '2026-07-27T19:10:00.000Z',
          action: 'scale_down',
          message: 'Capacity drain complete - all ephemeral group servers removed',
        },
      },
    }
    const merged = upsertGroupInList([draining], done)
    expect(merged?.[0]?.scaling?.capacityDrain).toBeUndefined()
  })

  it('syncs group.servers on create, move, and delete', () => {
    const groups: RestServerGroup[] = [
      {
        id: 'g1',
        name: 'A',
        type: 'lobby',
        templateId: 't1',
        servers: [],
        staticMemberCount: 0,
      },
      {
        id: 'g2',
        name: 'B',
        type: 'lobby',
        templateId: 't1',
        servers: [],
        staticMemberCount: 0,
      },
    ]

    const afterCreate = syncGroupMembershipOnServerChange(groups, undefined, {
      id: 's1',
      groupId: 'g1',
      managementType: ServerManagementType.GROUP,
    })
    expect(afterCreate?.find((g) => g.id === 'g1')?.servers).toEqual(['s1'])

    const afterMove = syncGroupMembershipOnServerChange(
      afterCreate,
      { id: 's1', groupId: 'g1', managementType: ServerManagementType.GROUP },
      { id: 's1', groupId: 'g2', managementType: ServerManagementType.STANDALONE },
    )
    expect(afterMove?.find((g) => g.id === 'g1')?.servers).toEqual([])
    expect(afterMove?.find((g) => g.id === 'g2')?.servers).toEqual(['s1'])
    expect(afterMove?.find((g) => g.id === 'g2')?.staticMemberCount).toBe(0)

    const afterDelete = syncGroupMembershipOnServerChange(
      afterMove,
      { id: 's1', groupId: 'g2', managementType: ServerManagementType.STANDALONE },
      undefined,
    )
    expect(afterDelete?.find((g) => g.id === 'g2')?.servers).toEqual([])
    expect(afterDelete?.find((g) => g.id === 'g2')?.staticMemberCount).toBe(0)
  })

  it('preserves cached hardware when heartbeat patch omits it', () => {
    const node: NodeCardApiData = {
      id: 'n1',
      name: 'Node',
      hostname: 'host',
      status: null,
      liveStatus: 'online',
      resources: { cpu: 8, memory: 8192, disk: 100000, memoryWarningThreshold: 85 },
      allocatedResources: { cpu: 2, memory: 2048, disk: 1000 },
      tags: [],
      reservedPorts: [],
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
      isConnected: true,
      hardware: {
        memory: { total: 32768, available: 16000 },
      },
    }

    const client = createMemoryQueryClient([node])

    patchDashboardNodeLiveFields(client, 'n1', {
      lastHeartbeat: new Date().toISOString(),
      resources: { cpu: 8, memory: 8192, disk: 100000 },
      allocatedResources: { cpu: 2, memory: 3072, disk: 1000 },
      hardware: undefined,
    })

    const patched = client.getNodes()[0]
    expect(patched?.hardware?.memory?.total).toBe(32768)
    expect(patched?.allocatedResources.memory).toBe(3072)
    expect(patched?.resources.memoryWarningThreshold).toBe(85)
    expect(client.getDetail()?.hardware?.memory?.available).toBe(16000)
  })

  it('builds safe heartbeat allocatedResources patches without zeroing cached cpu/disk', () => {
    expect(buildHeartbeatAllocatedResourcesPatch(undefined, 0)).toBeUndefined()
    expect(buildHeartbeatAllocatedResourcesPatch({ cpu: 0, memory: 12288, disk: 0 }, 2)).toEqual({
      memory: 12288,
    })
    expect(buildHeartbeatAllocatedResourcesPatch({ cpu: 0, memory: 0, disk: 0 }, 1)).toEqual({
      memory: 0,
    })
    expect(buildHeartbeatAllocatedResourcesPatch({ cpu: 22, memory: 12288, disk: 112640 }, 2)).toEqual({
      cpu: 22,
      memory: 12288,
      disk: 112640,
    })
    expect(buildHeartbeatAllocatedResourcesPatch({ cpu: 0, memory: 0, disk: 0 }, 0)).toEqual({
      cpu: 0,
      memory: 0,
      disk: 0,
    })

    const node: NodeCardApiData = {
      id: 'n1',
      name: 'Node',
      hostname: 'host',
      status: null,
      liveStatus: 'online',
      resources: { cpu: 16, memory: 32768, disk: 204800 },
      allocatedResources: { cpu: 22, memory: 12288, disk: 112640 },
      tags: [],
      reservedPorts: [],
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
      isConnected: true,
    }
    const client = createMemoryQueryClient([node])
    patchDashboardNodeLiveFields(client, 'n1', {
      allocatedResources: buildHeartbeatAllocatedResourcesPatch(
        { cpu: 0, memory: 14336, disk: 0 },
        3,
      ),
    })
    expect(client.getNodes()[0]?.allocatedResources).toEqual({
      cpu: 22,
      memory: 14336,
      disk: 112640,
    })
  })
})
