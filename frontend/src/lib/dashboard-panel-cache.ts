import type { QueryClient } from '@tanstack/react-query';
import {
  type RestCapacityDrain,
  type RestGroupScaling,
  type RestServerGroup,
  type ServerStatus,
} from '@aelion/shared';
import {
  patchServerDesiredStatus,
  type NormalizedServer,
} from '@/lib/server-normalize';
import type { NodeCardApiData } from '@/types/api-responses';

type ServerLike = { id: string; status: unknown };

/** Minimal server fields needed to keep group membership lists in sync. */
export type GroupMembershipServer = {
  id: string;
  groupId?: string | null;
  managementType?: unknown;
};

/**
 * Keep capacityDrain visible across panel pushes. Proto/live events historically
 * omitted the field while still carrying drain lastScaleEvent messages.
 */
export function resolveCapacityDrainForMerge(
  existing: RestGroupScaling | undefined,
  incoming: RestGroupScaling | undefined,
): RestCapacityDrain | undefined {
  const msg = incoming?.lastScaleEvent?.message ?? '';
  const finished =
    /Capacity drain complete/i.test(msg) || /Capacity drain cancelled/i.test(msg);
  if (finished) {
    return undefined;
  }

  if (incoming?.capacityDrain?.startedAt) {
    return {
      startedAt: incoming.capacityDrain.startedAt,
      ...(incoming.capacityDrain.kickMessage
        ? { kickMessage: incoming.capacityDrain.kickMessage }
        : existing?.capacityDrain?.kickMessage
          ? { kickMessage: existing.capacityDrain.kickMessage }
          : {}),
    };
  }

  if (existing?.capacityDrain?.startedAt) {
    if (!incoming?.lastScaleEvent || /Capacity drain/i.test(msg)) {
      return existing.capacityDrain;
    }
    return undefined;
  }

  if (/Capacity drain/i.test(msg) && incoming?.lastScaleEvent?.at) {
    return {
      startedAt: incoming.lastScaleEvent.at,
      ...(existing?.capacityDrain?.kickMessage
        ? { kickMessage: existing.capacityDrain.kickMessage }
        : {}),
    };
  }

  return undefined;
}

export function mergeGroupUpdate(
  existing: RestServerGroup,
  incoming: RestServerGroup,
): RestServerGroup {
  const merged: RestServerGroup = { ...existing, ...incoming };
  if (existing.scaling || incoming.scaling) {
    merged.scaling = {
      minInstances: incoming.scaling?.minInstances ?? existing.scaling?.minInstances ?? 0,
      maxInstances: incoming.scaling?.maxInstances ?? existing.scaling?.maxInstances ?? 1,
      cooldownPeriod: incoming.scaling?.cooldownPeriod ?? existing.scaling?.cooldownPeriod ?? 0,
      ...existing.scaling,
      ...incoming.scaling,
      capacityDrain: resolveCapacityDrainForMerge(existing.scaling, incoming.scaling),
    };
  }
  if (
    (incoming.template == null || incoming.template === undefined) &&
    existing.template &&
    (!incoming.templateId || incoming.templateId === existing.templateId)
  ) {
    merged.template = existing.template;
  }
  if (incoming.templateDeploy == null && existing.templateDeploy) {
    merged.templateDeploy = existing.templateDeploy;
  }
  if (incoming.templateDrift == null && existing.templateDrift) {
    merged.templateDrift = existing.templateDrift;
  }
  if (incoming.templateSync == null && existing.templateSync) {
    merged.templateSync = existing.templateSync;
  }
  return merged;
}

function withServerInGroup(
  group: RestServerGroup,
  serverId: string,
): RestServerGroup {
  const servers = group.servers ?? [];
  if (servers.includes(serverId)) return group;
  return {
    ...group,
    servers: [...servers, serverId],
  };
}

function withoutServerInGroup(
  group: RestServerGroup,
  serverId: string,
): RestServerGroup {
  const servers = group.servers ?? [];
  if (!servers.includes(serverId)) return group;
  return {
    ...group,
    servers: servers.filter((id) => id !== serverId),
  };
}

function ensureServerInSameGroup(
  group: RestServerGroup,
  next: GroupMembershipServer,
): RestServerGroup {
  const servers = group.servers ?? [];
  if (servers.includes(next.id)) return group;
  return {
    ...group,
    servers: [...servers, next.id],
  };
}

function moveServerBetweenGroups(
  groups: RestServerGroup[],
  serverId: string,
  previous: GroupMembershipServer | undefined,
  next: GroupMembershipServer | undefined,
): RestServerGroup[] {
  const prevGroupId = previous?.groupId ?? null;
  const nextGroupId = next?.groupId ?? null;
  return groups.map((group) => {
    if (prevGroupId && group.id === prevGroupId && previous) {
      return withoutServerInGroup(group, serverId);
    }
    if (nextGroupId && group.id === nextGroupId && next) {
      return withServerInGroup(group, serverId);
    }
    return group;
  });
}

/** Keep `group.servers` aligned when panel server events fire. */
export function syncGroupMembershipOnServerChange(
  current: RestServerGroup[] | undefined,
  previous: GroupMembershipServer | undefined,
  next: GroupMembershipServer | undefined,
): RestServerGroup[] | undefined {
  if (!Array.isArray(current)) return current;

  const prevGroupId = previous?.groupId ?? null;
  const nextGroupId = next?.groupId ?? null;
  const serverId = next?.id ?? previous?.id;
  if (!serverId) return current;

  if (prevGroupId === nextGroupId) {
    if (!nextGroupId || !next) return current;
    return current.map((group) =>
      group.id === nextGroupId ? ensureServerInSameGroup(group, next) : group,
    );
  }

  return moveServerBetweenGroups(current, serverId, previous, next);
}

export function upsertServerInList<T extends ServerLike>(
  current: NormalizedServer<T>[] | undefined,
  server: NormalizedServer<T>,
): NormalizedServer<T>[] | undefined {
  if (!Array.isArray(current)) {
    return current;
  }
  const index = current.findIndex((item) => item.id === server.id);
  if (index === -1) {
    return [...current, server];
  }
  const next = [...current];
  next[index] = { ...next[index], ...server };
  return next;
}

export function removeServerFromList<T extends ServerLike>(
  current: NormalizedServer<T>[] | undefined,
  serverId: string,
): NormalizedServer<T>[] | undefined {
  if (!Array.isArray(current)) return current;
  return current.filter((server) => server.id !== serverId);
}

export function mergeServerDetail<T extends ServerLike>(
  current: NormalizedServer<T> | undefined,
  server: NormalizedServer<T>,
): NormalizedServer<T> | undefined {
  if (!current) return current;
  return { ...current, ...server };
}

export function upsertGroupInList(
  current: RestServerGroup[] | undefined,
  group: RestServerGroup,
): RestServerGroup[] | undefined {
  if (!Array.isArray(current)) {
    return current;
  }
  const index = current.findIndex((item) => item.id === group.id);
  if (index === -1) {
    return [...current, group];
  }
  const next = [...current];
  next[index] = mergeGroupUpdate(next[index], group);
  return next;
}

export function removeGroupFromList(
  current: RestServerGroup[] | undefined,
  groupId: string,
): RestServerGroup[] | undefined {
  if (!Array.isArray(current)) return current;
  return current.filter((group) => group.id !== groupId);
}

export function upsertNodeInList(
  current: NodeCardApiData[] | undefined,
  node: NodeCardApiData,
): NodeCardApiData[] | undefined {
  if (!Array.isArray(current)) {
    return current;
  }
  const index = current.findIndex((item) => item.id === node.id);
  if (index === -1) {
    return [...current, node];
  }
  const existing = current[index];
  const next = [...current];
  next[index] = {
    ...existing,
    ...node,
    resources: { ...existing.resources, ...node.resources },
    allocatedResources: { ...existing.allocatedResources, ...node.allocatedResources },
  };
  return next;
}

export function patchDashboardServerStatus<T extends ServerLike>(
  queryClient: QueryClient,
  serverId: string,
  status: ServerStatus,
): void {
  queryClient.setQueryData<NormalizedServer<T>[]>(['servers'], (current) => {
    if (!Array.isArray(current)) return current;
    return current.map((server) =>
      server.id === serverId ? patchServerDesiredStatus(server, status) : server,
    );
  });
  queryClient.setQueryData<NormalizedServer<T> | undefined>(['server', serverId], (current) => {
    if (!current) return current;
    return patchServerDesiredStatus(current, status);
  });
}

export type NodeLiveFieldsPatch = Omit<
  Partial<NodeCardApiData>,
  'resources' | 'allocatedResources'
> & {
  resources?: Partial<NodeCardApiData['resources']>
  allocatedResources?: Partial<NodeCardApiData['allocatedResources']>
}

/**
 * Builds a safe partial allocatedResources patch from a live heartbeat.
 * Prevents raw daemon heartbeats (which report cpu=0, disk=0 while memory>0)
 * from zeroing out panel-booked CPU and disk allocations.
 */
export function buildHeartbeatAllocatedResourcesPatch(
  allocated: { cpu: number; memory: number; disk: number } | undefined,
  runningServerCount = 0,
): Partial<NodeCardApiData['allocatedResources']> | undefined {
  if (!allocated) return undefined
  const hasActiveLoad = allocated.memory > 0 || runningServerCount > 0
  if (!hasActiveLoad) {
    return {
      cpu: allocated.cpu,
      memory: allocated.memory,
      disk: allocated.disk,
    }
  }
  return {
    memory: allocated.memory,
    ...(allocated.cpu > 0 ? { cpu: allocated.cpu } : {}),
    ...(allocated.disk > 0 ? { disk: allocated.disk } : {}),
  }
}

export function patchDashboardNodeLiveFields(
  queryClient: QueryClient,
  nodeId: string,
  patch: NodeLiveFieldsPatch,
): void {
  const cleanPatch = Object.fromEntries(
    Object.entries(patch).filter(([, value]) => value !== undefined),
  ) as NodeLiveFieldsPatch

  if (Object.keys(cleanPatch).length === 0) return

  queryClient.setQueryData<NodeCardApiData[]>(['nodes'], (current) => {
    if (!Array.isArray(current)) return current
    return current.map((node) => {
      if (node.id !== nodeId) return node
      return {
        ...node,
        ...cleanPatch,
        resources: cleanPatch.resources
          ? { ...node.resources, ...cleanPatch.resources }
          : node.resources,
        allocatedResources: cleanPatch.allocatedResources
          ? { ...node.allocatedResources, ...cleanPatch.allocatedResources }
          : node.allocatedResources,
      }
    })
  })
  queryClient.setQueryData<NodeCardApiData | undefined>(['node', nodeId], (current) => {
    if (!current) return current
    return {
      ...current,
      ...cleanPatch,
      resources: cleanPatch.resources
        ? { ...current.resources, ...cleanPatch.resources }
        : current.resources,
      allocatedResources: cleanPatch.allocatedResources
        ? { ...current.allocatedResources, ...cleanPatch.allocatedResources }
        : current.allocatedResources,
    }
  })
}

export function invalidateDashboardEntityQueries(queryClient: QueryClient): void {
  void queryClient.invalidateQueries({ queryKey: ['servers'] });
  void queryClient.invalidateQueries({ queryKey: ['server'] });
  void queryClient.invalidateQueries({ queryKey: ['groups'] });
  void queryClient.invalidateQueries({ queryKey: ['group'] });
  void queryClient.invalidateQueries({ queryKey: ['nodes'] });
  void queryClient.invalidateQueries({ queryKey: ['node'] });
}
