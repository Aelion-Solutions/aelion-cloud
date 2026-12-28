'use client'

import { useQueryClient } from '@tanstack/react-query'
import type { RestServerGroup, Server as CloudServer } from '@aelion/shared'
import {
  mapProtoHardwareToRest,
  mapProtoNodeToRest,
  mapProtoServerGroupToRest,
  mapProtoServerToRest,
  nodeLiveStatusToJSON,
} from '@aelion/shared'
import { timestampDate } from '@bufbuild/protobuf/wkt'
import { usePanelSubscription } from '@/lib/rpc'
import {
  buildHeartbeatAllocatedResourcesPatch,
  invalidateDashboardEntityQueries,
  mergeGroupUpdate,
  mergeServerDetail,
  patchDashboardNodeLiveFields,
  patchDashboardServerStatus,
  removeGroupFromList,
  removeServerFromList,
  syncGroupMembershipOnServerChange,
  upsertGroupInList,
  upsertNodeInList,
  upsertServerInList,
} from '@/lib/dashboard-panel-cache'
import { normalizeServerFromApi, type NormalizedServer } from '@/lib/server-normalize'
import type { NodeCardApiData } from '@/types/api-responses'

function mapProtoNodeToPanelNode(
  node: ReturnType<typeof mapProtoNodeToRest>,
  existing?: NodeCardApiData,
): NodeCardApiData {
  return {
    id: node.id,
    name: node.name,
    hostname: node.hostname,
    status: (node.status ?? null) as NodeCardApiData['status'],
    liveStatus: (node.liveStatus ?? 'offline') as NodeCardApiData['liveStatus'],
    resources: {
      ...(existing?.resources ?? {}),
      cpu: node.resources?.cpu ?? existing?.resources?.cpu ?? 0,
      memory: node.resources?.memory ?? existing?.resources?.memory ?? 0,
      disk: node.resources?.disk ?? existing?.resources?.disk ?? 0,
    },
    allocatedResources: node.allocatedResources
      ? {
          cpu: node.allocatedResources.cpu ?? existing?.allocatedResources.cpu ?? 0,
          memory: node.allocatedResources.memory ?? existing?.allocatedResources.memory ?? 0,
          disk: node.allocatedResources.disk ?? existing?.allocatedResources.disk ?? 0,
        }
      : (existing?.allocatedResources ?? { cpu: 0, memory: 0, disk: 0 }),
    ...(node.maxAllocatableRam != null
      ? { maxAllocatableRam: node.maxAllocatableRam }
      : existing?.maxAllocatableRam !== undefined
        ? { maxAllocatableRam: existing.maxAllocatableRam }
        : {}),
    ...(node.maxAllocatableDisk != null
      ? { maxAllocatableDisk: node.maxAllocatableDisk }
      : existing?.maxAllocatableDisk !== undefined
        ? { maxAllocatableDisk: existing.maxAllocatableDisk }
        : {}),
    ...(node.maxAllocatableCores != null
      ? { maxAllocatableCores: node.maxAllocatableCores }
      : existing?.maxAllocatableCores !== undefined
        ? { maxAllocatableCores: existing.maxAllocatableCores }
        : {}),
    ...(node.reservedRam && node.reservedRam > 0
      ? { reservedRam: node.reservedRam }
      : existing?.reservedRam !== undefined
        ? { reservedRam: existing.reservedRam }
        : {}),
    ...(node.reservedDisk && node.reservedDisk > 0
      ? { reservedDisk: node.reservedDisk }
      : existing?.reservedDisk !== undefined
        ? { reservedDisk: existing.reservedDisk }
        : {}),
    ...(node.reservedCores && node.reservedCores > 0
      ? { reservedCores: node.reservedCores }
      : existing?.reservedCores !== undefined
        ? { reservedCores: existing.reservedCores }
        : {}),
    location: node.location ?? undefined,
    tags: node.tags ?? [],
    reservedPorts: node.reservedPorts?.length
      ? node.reservedPorts
      : (existing?.reservedPorts ?? []),
    lastHeartbeat: typeof node.lastHeartbeat === 'string' ? node.lastHeartbeat : undefined,
    createdAt: typeof node.createdAt === 'string' ? node.createdAt : new Date().toISOString(),
    updatedAt: typeof node.updatedAt === 'string' ? node.updatedAt : new Date().toISOString(),
    isRegistered: node.isRegistered,
    lastAuthAt: typeof node.lastAuthAt === 'string' ? node.lastAuthAt : null,
    authFailures: node.authFailures,
    isLocked: node.isLocked,
    isConnected: node.isConnected,
    hardware: node.hardware ?? existing?.hardware ?? undefined,
    hardwareUpdatedAt:
      typeof node.hardwareUpdatedAt === 'string'
        ? node.hardwareUpdatedAt
        : existing?.hardwareUpdatedAt,
  }
}

function restoreProvisioningSnapshot(
  server: ReturnType<typeof mapProtoServerToRest>,
): ReturnType<typeof mapProtoServerToRest> {
  // Proto ServerStatus has no PROVISIONING; initial serverCreated snapshots collapse it to STARTING.
  if (server.status !== 'starting') {
    return server
  }
  return { ...server, status: 'provisioning', liveStatus: 'provisioning' }
}

function findNodeMatchingHardware(
  nodes: NodeCardApiData[] | undefined,
  targetHostname: string | undefined,
): NodeCardApiData | undefined {
  if (!Array.isArray(nodes) || nodes.length === 0) return undefined
  const normalizedHost = targetHostname?.trim().toLowerCase()
  if (normalizedHost) {
    return nodes.find(
      (node) =>
        node.hostname?.trim().toLowerCase() === normalizedHost ||
        node.hardware?.system?.hostname?.trim().toLowerCase() === normalizedHost ||
        node.name?.trim().toLowerCase() === normalizedHost,
    )
  }
  return nodes.length === 1 ? nodes[0] : undefined
}

export function useDashboardPanelSync(enabled = true): void {
  const queryClient = useQueryClient()

  usePanelSubscription(
    { enabled, includeJobs: false },
    {
      onConnect: () => {
        invalidateDashboardEntityQueries(queryClient)
      },
      onServerCreated: (server) => {
        const normalized = normalizeServerFromApi(
          restoreProvisioningSnapshot(mapProtoServerToRest(server)) as unknown as CloudServer,
        )
        queryClient.setQueryData<NormalizedServer<CloudServer>[]>(['servers'], (current) =>
          upsertServerInList(current, normalized),
        )
        queryClient.setQueryData<RestServerGroup[]>(['groups'], (current) =>
          syncGroupMembershipOnServerChange(current, undefined, normalized),
        )
      },
      onServerUpdated: (server) => {
        const rest = mapProtoServerToRest(server)
        const normalized = normalizeServerFromApi(rest as unknown as CloudServer)
        let previousMembership: NormalizedServer<CloudServer> | undefined
        queryClient.setQueryData<NormalizedServer<CloudServer>[]>(['servers'], (current) => {
          previousMembership = current?.find((item) => item.id === rest.id)
          return upsertServerInList(current, normalized)
        })
        queryClient.setQueryData<RestServerGroup[]>(['groups'], (current) =>
          syncGroupMembershipOnServerChange(current, previousMembership, normalized),
        )
        queryClient.setQueryData<NormalizedServer<CloudServer> | undefined>(
          ['server', rest.id],
          (current) => mergeServerDetail(current, normalized),
        )
      },
      onServerDeleted: (serverId) => {
        let previousMembership: NormalizedServer<CloudServer> | undefined
        queryClient.setQueryData<NormalizedServer<CloudServer>[]>(['servers'], (current) => {
          previousMembership = current?.find((item) => item.id === serverId)
          return removeServerFromList(current, serverId)
        })
        queryClient.setQueryData<RestServerGroup[]>(['groups'], (current) =>
          syncGroupMembershipOnServerChange(current, previousMembership, undefined),
        )
        void queryClient.cancelQueries({ queryKey: ['server', serverId] })
        void queryClient.cancelQueries({ queryKey: ['servers', serverId] })
        void queryClient.cancelQueries({ queryKey: ['proxy-parents', serverId] })
        queryClient.removeQueries({ queryKey: ['server', serverId], type: 'inactive' })
        queryClient.removeQueries({ queryKey: ['servers', serverId], type: 'inactive' })
        queryClient.removeQueries({ queryKey: ['proxy-parents', serverId], type: 'inactive' })
      },
      onServerStatus: ({ serverId, status }) => {
        patchDashboardServerStatus(queryClient, serverId, status)
      },
      onGroupCreated: (group) => {
        const restGroup = mapProtoServerGroupToRest(group) as RestServerGroup
        queryClient.setQueryData<RestServerGroup[]>(['groups'], (current) =>
          upsertGroupInList(current, restGroup),
        )
      },
      onGroupUpdated: (group) => {
        const restGroup = mapProtoServerGroupToRest(group) as RestServerGroup
        queryClient.setQueryData<RestServerGroup[]>(['groups'], (current) =>
          upsertGroupInList(current, restGroup),
        )
        queryClient.setQueryData<RestServerGroup | undefined>(['group', restGroup.id], (current) =>
          current ? mergeGroupUpdate(current, restGroup) : restGroup,
        )
      },
      onGroupDeleted: (groupId) => {
        queryClient.setQueryData<RestServerGroup[]>(['groups'], (current) =>
          removeGroupFromList(current, groupId),
        )
        queryClient.removeQueries({ queryKey: ['group', groupId] })
      },
      onNodeUpdated: (node) => {
        const rest = mapProtoNodeToRest(node)
        queryClient.setQueryData<NodeCardApiData[]>(['nodes'], (current) => {
          const existing = current?.find((item) => item.id === rest.id)
          return upsertNodeInList(current, mapProtoNodeToPanelNode(rest, existing))
        })
        queryClient.setQueryData<NodeCardApiData | undefined>(['node', rest.id], (current) => {
          const mapped = mapProtoNodeToPanelNode(rest, current)
          return current ? { ...current, ...mapped } : mapped
        })
      },
      onNodeConnected: (nodeId) => {
        patchDashboardNodeLiveFields(queryClient, nodeId, {
          isConnected: true,
          liveStatus: 'online',
        })
      },
      onNodeDisconnected: (nodeId) => {
        patchDashboardNodeLiveFields(queryClient, nodeId, {
          isConnected: false,
          liveStatus: 'offline',
        })
      },
      onNodeStatus: ({ nodeId, status }) => {
        patchDashboardNodeLiveFields(queryClient, nodeId, {
          liveStatus: nodeLiveStatusToJSON(status) as NodeCardApiData['liveStatus'],
        })
      },
      onNodeHeartbeat: (heartbeat) => {
        // Heartbeats usually omit hardware; never wipe a cached snapshot with undefined.
        const hardware = mapProtoHardwareToRest(heartbeat.hardware)
        const allocatedResources = buildHeartbeatAllocatedResourcesPatch(
          heartbeat.allocatedResources,
          heartbeat.runningServers?.length ?? 0,
        )
        patchDashboardNodeLiveFields(queryClient, heartbeat.nodeId, {
          lastHeartbeat: heartbeat.timestamp
            ? timestampDate(heartbeat.timestamp).toISOString()
            : new Date().toISOString(),
          ...(heartbeat.resources
            ? {
                resources: {
                  cpu: heartbeat.resources.cpu,
                  memory: heartbeat.resources.memory,
                  disk: heartbeat.resources.disk,
                },
              }
            : {}),
          ...(allocatedResources ? { allocatedResources } : {}),
          ...(hardware ? { hardware } : {}),
        })
      },
      onNodeHardware: (protoHardware) => {
        const hardware = mapProtoHardwareToRest(protoHardware)
        if (!hardware) return
        const cachedNodes = queryClient.getQueryData<NodeCardApiData[]>(['nodes'])
        const matched = findNodeMatchingHardware(cachedNodes, hardware.system?.hostname)
        if (!matched) return
        patchDashboardNodeLiveFields(queryClient, matched.id, {
          hardware,
          hardwareUpdatedAt: hardware.detectedAt ?? new Date().toISOString(),
        })
      },
    },
  )
}
