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

function mapProtoNodeToPanelNode(node: ReturnType<typeof mapProtoNodeToRest>): NodeCardApiData {
  return {
    id: node.id,
    name: node.name,
    hostname: node.hostname,
    status: (node.status ?? null) as NodeCardApiData['status'],
    liveStatus: (node.liveStatus ?? 'offline') as NodeCardApiData['liveStatus'],
    resources: {
      cpu: node.resources?.cpu ?? 0,
      memory: node.resources?.memory ?? 0,
      disk: node.resources?.disk ?? 0,
    },
    allocatedResources: {
      cpu: node.allocatedResources?.cpu ?? 0,
      memory: node.allocatedResources?.memory ?? 0,
      disk: node.allocatedResources?.disk ?? 0,
    },
    location: node.location ?? undefined,
    tags: node.tags ?? [],
    reservedPorts: node.reservedPorts ?? [],
    lastHeartbeat: typeof node.lastHeartbeat === 'string' ? node.lastHeartbeat : undefined,
    createdAt: typeof node.createdAt === 'string' ? node.createdAt : new Date().toISOString(),
    updatedAt: typeof node.updatedAt === 'string' ? node.updatedAt : new Date().toISOString(),
    isRegistered: node.isRegistered,
    lastAuthAt: typeof node.lastAuthAt === 'string' ? node.lastAuthAt : null,
    authFailures: node.authFailures,
    isLocked: node.isLocked,
    isConnected: node.isConnected,
    hardware: node.hardware ?? undefined,
    hardwareUpdatedAt:
      typeof node.hardwareUpdatedAt === 'string' ? node.hardwareUpdatedAt : undefined,
  }
}

function restoreProvisioningSnapshot(
  server: ReturnType<typeof mapProtoServerToRest>,
): ReturnType<typeof mapProtoServerToRest> {
  // Proto ServerStatus has no PROVISIONING; create/update snapshots collapse it to STARTING.
  if (server.status !== 'starting') {
    return server
  }
  return { ...server, status: 'provisioning', liveStatus: 'provisioning' }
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
        let previousMembership: NormalizedServer<CloudServer> | undefined
        let nextNormalized: NormalizedServer<CloudServer> | undefined
        queryClient.setQueryData<NormalizedServer<CloudServer>[]>(['servers'], (current) => {
          previousMembership = current?.find((item) => item.id === rest.id)
          const snapshot =
            previousMembership?.statusRaw === 'provisioning'
              ? restoreProvisioningSnapshot(rest)
              : rest
          nextNormalized = normalizeServerFromApi(snapshot as unknown as CloudServer)
          return upsertServerInList(current, nextNormalized)
        })
        if (nextNormalized) {
          queryClient.setQueryData<RestServerGroup[]>(['groups'], (current) =>
            syncGroupMembershipOnServerChange(current, previousMembership, nextNormalized),
          )
        }
        queryClient.setQueryData<NormalizedServer<CloudServer> | undefined>(
          ['server', rest.id],
          (current) => {
            const snapshot =
              current?.statusRaw === 'provisioning' ? restoreProvisioningSnapshot(rest) : rest
            return mergeServerDetail(
              current,
              normalizeServerFromApi(snapshot as unknown as CloudServer),
            )
          },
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
        queryClient.removeQueries({ queryKey: ['server', serverId] })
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
        const mapped = mapProtoNodeToPanelNode(mapProtoNodeToRest(node))
        queryClient.setQueryData<NodeCardApiData[]>(['nodes'], (current) =>
          upsertNodeInList(current, mapped),
        )
        queryClient.setQueryData<NodeCardApiData | undefined>(['node', mapped.id], (current) =>
          current ? { ...current, ...mapped } : mapped,
        )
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
          ...(heartbeat.allocatedResources
            ? {
                allocatedResources: {
                  cpu: heartbeat.allocatedResources.cpu,
                  memory: heartbeat.allocatedResources.memory,
                  disk: heartbeat.allocatedResources.disk,
                },
              }
            : {}),
          ...(hardware ? { hardware } : {}),
        })
      },
      onNodeHardware: () => {
        void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      },
    },
  )
}
