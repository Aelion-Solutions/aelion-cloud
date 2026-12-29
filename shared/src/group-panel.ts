/**
 * RestServerGroup ↔ ServerGroup proto mappers for panel push sync.
 */
import { create } from '@bufbuild/protobuf';
import { timestampDate, timestampFromDate } from '@bufbuild/protobuf/wkt';
import {
  GroupScaleAction,
  GroupScaleEventSchema,
  GroupCapacityDrainSchema,
  GroupTemplateDeployRolloutSchema,
  GroupTemplateDeploySchema,
  GroupTemplateDriftReason,
  GroupTemplateDriftSchema,
  GroupTemplatePendingRolloutSchema,
  GroupTemplateSummarySchema,
  GroupTemplateSyncNodeSchema,
  GroupTemplateSyncSchema,
  GroupMode as ProtoGroupMode,
  GroupScalingSchema,
  GroupServerConfigSchema,
  GroupStatus,
  NodeSelectorSchema,
  PlayerDistributionStrategy,
  ScalingMetric,
  ServerGroupSchema,
  StaticTemplatePolicy as ProtoStaticTemplatePolicy,
  TemplateRolloutMode,
  type GroupScaleEvent,
  type ServerGroup,
} from './generated/aelion/cloud/v2/types/group_pb.js';
import {
  groupModeFromJSON,
  groupModeToJSON,
  groupScaleActionFromJSON,
  groupScaleActionToJSON,
  groupStatusFromJSON,
  groupStatusToJSON,
  groupTemplateDriftReasonFromJSON,
  groupTemplateDriftReasonToJSON,
  playerDistributionStrategyFromJSON,
  playerDistributionStrategyToJSON,
  scalingMetricFromJSON,
  scalingMetricToJSON,
  serverTypeFromJSON,
  serverTypeToJSON,
  staticTemplatePolicyFromJSON,
  staticTemplatePolicyToJSON,
  templateRolloutModeFromJSON,
  templateRolloutModeToJSON,
} from './generated/mappers.js';
import type {
  GroupMode,
  RestGroupScaleEvent,
  RestGroupScaling,
  RestGroupServerConfig,
  RestGroupTemplateDeploy,
  RestGroupTemplateDrift,
  RestGroupTemplateSync,
  RestServerGroup,
  StaticTemplatePolicy,
} from './types/rest/groups.js';

type RestGroupInput = Omit<RestServerGroup, 'createdAt' | 'updatedAt'> & {
  createdAt?: string | Date;
  updatedAt?: string | Date;
};


function toDate(value: string | Date | undefined): Date | undefined {
  if (value === undefined) return undefined;
  return value instanceof Date ? value : new Date(value);
}

function groupScaleActionFromRest(action: RestGroupScaleEvent['action']): GroupScaleAction {
  return groupScaleActionFromJSON(action);
}

function groupScaleActionToRest(action: GroupScaleAction): RestGroupScaleEvent['action'] {
  return groupScaleActionToJSON(action) as RestGroupScaleEvent['action'];
}

function staticTemplatePolicyFromRest(policy: StaticTemplatePolicy | undefined): ProtoStaticTemplatePolicy {
  return staticTemplatePolicyFromJSON(policy ?? 'none');
}

function staticTemplatePolicyToRest(policy: ProtoStaticTemplatePolicy): StaticTemplatePolicy {
  return staticTemplatePolicyToJSON(policy) as StaticTemplatePolicy;
}

function groupModeFromRest(mode: GroupMode | undefined): ProtoGroupMode {
  return groupModeFromJSON(mode ?? 'static');
}

function groupModeToRest(mode: ProtoGroupMode): GroupMode {
  return groupModeToJSON(mode) as GroupMode;
}

function rolloutModeFromRest(mode: 'gradual' | 'full' | undefined): TemplateRolloutMode {
  return templateRolloutModeFromJSON(mode ?? 'gradual');
}

function rolloutModeToRest(mode: TemplateRolloutMode): 'gradual' | 'full' {
  return templateRolloutModeToJSON(mode) as 'gradual' | 'full';
}

function driftReasonFromRest(reason: RestGroupTemplateDrift['reason']): GroupTemplateDriftReason | undefined {
  if (!reason) return undefined;
  const parsed = groupTemplateDriftReasonFromJSON(reason);
  return parsed === GroupTemplateDriftReason.UNSPECIFIED ? undefined : parsed;
}

function driftReasonToRest(reason: GroupTemplateDriftReason | undefined): RestGroupTemplateDrift['reason'] {
  if (reason == null || reason === GroupTemplateDriftReason.UNSPECIFIED) return undefined;
  return groupTemplateDriftReasonToJSON(reason) as RestGroupTemplateDrift['reason'];
}

function mapRestScaleEventToProto(event: RestGroupScaleEvent): GroupScaleEvent {
  return create(GroupScaleEventSchema, {
    action: groupScaleActionFromRest(event.action),
    message: event.message,
    utilization: event.utilization,
    currentInstances: event.currentInstances,
    desiredInstances: event.desiredInstances,
    timestamp: timestampFromDate(toDate(event.at) ?? new Date()),
  });
}

function mapProtoScaleEventToRest(event: GroupScaleEvent): RestGroupScaleEvent {
  return {
    action: groupScaleActionToRest(event.action),
    message: event.message,
    utilization: event.utilization,
    currentInstances: event.currentInstances,
    desiredInstances: event.desiredInstances,
    at: event.timestamp ? timestampDate(event.timestamp).toISOString() : new Date().toISOString(),
  };
}

function mapRestScalingToProto(scaling: RestGroupScaling | undefined) {
  if (!scaling) return undefined;
  return create(GroupScalingSchema, {
    enabled: scaling.enabled ?? false,
    minInstances: scaling.minInstances,
    maxInstances: scaling.maxInstances,
    minNonEmpty: scaling.minNonEmpty ?? 0,
    targetPlayersPerServer: scaling.targetPlayersPerServer,
    scalingMetric: scaling.scalingMetric
      ? scalingMetricFromJSON(scaling.scalingMetric)
      : ScalingMetric.UTILIZATION,
    scaleUpThreshold: scaling.scaleUpThreshold ?? 75,
    scaleDownThreshold: scaling.scaleDownThreshold ?? 25,
    evaluationPeriod: scaling.evaluationPeriod ?? 120,
    cooldownPeriod: scaling.cooldownPeriod,
    scaleUpIncrement: scaling.scaleUpIncrement ?? 1,
    scaleDownIncrement: scaling.scaleDownIncrement ?? 1,
    schedule: [],
    lastScaleEvent: scaling.lastScaleEvent
      ? mapRestScaleEventToProto(scaling.lastScaleEvent)
      : undefined,
    capacityDrain: scaling.capacityDrain?.startedAt
      ? create(GroupCapacityDrainSchema, {
          startedAt: timestampFromDate(toDate(scaling.capacityDrain.startedAt) ?? new Date()),
          kickMessage: scaling.capacityDrain.kickMessage,
        })
      : undefined,
    healCircuitOpen: scaling.healCircuitOpen ?? false,
  });
}

function mapProtoScalingToRest(scaling: ServerGroup['scaling']): RestGroupScaling | undefined {
  if (!scaling) return undefined;
  return {
    enabled: scaling.enabled,
    minInstances: scaling.minInstances,
    maxInstances: scaling.maxInstances,
    minNonEmpty: scaling.minNonEmpty,
    targetPlayersPerServer: scaling.targetPlayersPerServer,
    scalingMetric: scalingMetricToJSON(scaling.scalingMetric),
    scaleUpThreshold: scaling.scaleUpThreshold,
    scaleDownThreshold: scaling.scaleDownThreshold,
    evaluationPeriod: scaling.evaluationPeriod,
    cooldownPeriod: scaling.cooldownPeriod,
    scaleUpIncrement: scaling.scaleUpIncrement,
    scaleDownIncrement: scaling.scaleDownIncrement,
    schedule: [],
    lastScaleEvent: scaling.lastScaleEvent
      ? mapProtoScaleEventToRest(scaling.lastScaleEvent)
      : undefined,
    capacityDrain: scaling.capacityDrain?.startedAt
      ? {
          startedAt: timestampDate(scaling.capacityDrain.startedAt).toISOString(),
          ...(scaling.capacityDrain.kickMessage
            ? { kickMessage: scaling.capacityDrain.kickMessage }
            : {}),
        }
      : undefined,
    healCircuitOpen: scaling.healCircuitOpen,
  };
}

function mapRestServerConfigToProto(config: RestGroupServerConfig | undefined) {
  if (!config) return undefined;
  return create(GroupServerConfigSchema, {
    memory: config.memory,
    maxPlayers: config.maxPlayers,
    javaPath: config.javaPath,
    jvmArgs: config.jvmArgs ?? [],
    serverArgs: config.serverArgs ?? [],
    environment: config.environment ?? {},
    autoStart: config.autoStart ?? true,
    restartOnCrash: config.restartOnCrash ?? true,
    maxRestarts: config.maxRestarts ?? 3,
  });
}

function mapProtoServerConfigToRest(config: ServerGroup['serverConfig']): RestGroupServerConfig | undefined {
  if (!config) return undefined;
  return {
    memory: config.memory,
    maxPlayers: config.maxPlayers,
    javaPath: config.javaPath,
    jvmArgs: config.jvmArgs,
    serverArgs: config.serverArgs,
    environment: config.environment,
    autoStart: config.autoStart,
    restartOnCrash: config.restartOnCrash,
    maxRestarts: config.maxRestarts,
  };
}

function mapRestTemplateDeployToProto(deploy: RestGroupTemplateDeploy | undefined) {
  if (!deploy) return undefined;
  return create(GroupTemplateDeploySchema, {
    templateId: deploy.templateId,
    revision: deploy.revision,
    rollout: deploy.rollout
      ? create(GroupTemplateDeployRolloutSchema, {
          mode: rolloutModeFromRest(deploy.rollout.mode),
          targetTemplateId: deploy.rollout.targetTemplateId,
          targetRevision: deploy.rollout.targetRevision,
          startedAt: timestampFromDate(toDate(deploy.rollout.startedAt) ?? new Date()),
        })
      : undefined,
    pendingRollout: deploy.pendingRollout
      ? create(GroupTemplatePendingRolloutSchema, {
          mode: rolloutModeFromRest(deploy.pendingRollout.mode),
          targetTemplateId: deploy.pendingRollout.targetTemplateId,
          targetRevision: deploy.pendingRollout.targetRevision,
          requestedAt: timestampFromDate(toDate(deploy.pendingRollout.requestedAt) ?? new Date()),
        })
      : undefined,
  });
}

function mapProtoTemplateDeployToRest(deploy: ServerGroup['templateDeploy']): RestGroupTemplateDeploy | undefined {
  if (!deploy) return undefined;
  return {
    templateId: deploy.templateId,
    revision: deploy.revision,
    rollout: deploy.rollout
      ? {
          mode: rolloutModeToRest(deploy.rollout.mode),
          targetTemplateId: deploy.rollout.targetTemplateId,
          targetRevision: deploy.rollout.targetRevision,
          startedAt: deploy.rollout.startedAt
            ? timestampDate(deploy.rollout.startedAt).toISOString()
            : new Date().toISOString(),
        }
      : undefined,
    pendingRollout: deploy.pendingRollout
      ? {
          mode: rolloutModeToRest(deploy.pendingRollout.mode),
          targetTemplateId: deploy.pendingRollout.targetTemplateId,
          targetRevision: deploy.pendingRollout.targetRevision,
          requestedAt: deploy.pendingRollout.requestedAt
            ? timestampDate(deploy.pendingRollout.requestedAt).toISOString()
            : new Date().toISOString(),
        }
      : undefined,
  };
}

function mapRestTemplateDriftToProto(drift: RestGroupTemplateDrift | undefined) {
  if (!drift) return undefined;
  return create(GroupTemplateDriftSchema, {
    detected: drift.detected,
    reason: driftReasonFromRest(drift.reason),
    currentTemplateId: drift.currentTemplateId,
    currentRevision: drift.currentRevision,
    deployedTemplateId: drift.deployedTemplateId,
    deployedRevision: drift.deployedRevision,
    staleServerCount: drift.staleServerCount,
    rolloutActive: drift.rolloutActive,
    rolloutMode: drift.rolloutMode ? rolloutModeFromRest(drift.rolloutMode) : undefined,
    templateFileCount: drift.templateFileCount,
    templateEmpty: drift.templateEmpty,
  });
}

function mapProtoTemplateDriftToRest(drift: ServerGroup['templateDrift']): RestGroupTemplateDrift | undefined {
  if (!drift) return undefined;
  return {
    detected: drift.detected,
    reason: driftReasonToRest(drift.reason),
    currentTemplateId: drift.currentTemplateId,
    currentRevision: drift.currentRevision,
    deployedTemplateId: drift.deployedTemplateId,
    deployedRevision: drift.deployedRevision,
    staleServerCount: drift.staleServerCount,
    rolloutActive: drift.rolloutActive,
    rolloutMode: drift.rolloutMode ? rolloutModeToRest(drift.rolloutMode) : undefined,
    templateFileCount: drift.templateFileCount,
    templateEmpty: drift.templateEmpty,
  };
}

function mapRestTemplateSyncToProto(sync: RestGroupTemplateSync | undefined) {
  if (!sync) return undefined;
  return create(GroupTemplateSyncSchema, {
    ready: sync.ready,
    requiredNodeIds: sync.requiredNodeIds,
    nodes: sync.nodes.map((node) =>
      create(GroupTemplateSyncNodeSchema, {
        nodeId: node.nodeId,
        nodeName: node.nodeName,
        status: node.status,
        progress: node.progress,
        error: node.error ?? undefined,
      }),
    ),
  });
}

function mapProtoTemplateSyncToRest(sync: ServerGroup['templateSync']): RestGroupTemplateSync | undefined {
  if (!sync) return undefined;
  return {
    ready: sync.ready,
    requiredNodeIds: sync.requiredNodeIds,
    nodes: sync.nodes.map((node) => ({
      nodeId: node.nodeId,
      nodeName: node.nodeName,
      status: node.status,
      progress: node.progress,
      error: node.error ?? null,
    })),
  };
}

export function mapRestServerGroupToProto(group: RestGroupInput): ServerGroup {
  const nodeSelector = group.nodeSelector as { tags?: string[]; excludeNodes?: string[]; preferredNodes?: string[] } | undefined;
  return create(ServerGroupSchema, {
    id: group.id,
    name: group.name,
    description: group.description,
    type: serverTypeFromJSON(group.type),
    templateId: group.templateId,
    scaling: mapRestScalingToProto(group.scaling),
    serverConfig: mapRestServerConfigToProto(group.serverConfig),
    nodeSelector: nodeSelector
      ? create(NodeSelectorSchema, {
          tags: nodeSelector.tags ?? [],
          excludeNodes: nodeSelector.excludeNodes ?? [],
          preferredNodes: nodeSelector.preferredNodes ?? [],
        })
      : undefined,
    playerDistribution: group.playerDistribution
      ? playerDistributionStrategyFromJSON(group.playerDistribution)
      : PlayerDistributionStrategy.BALANCE,
    status: group.status ? groupStatusFromJSON(String(group.status)) : GroupStatus.ACTIVE,
    servers: group.servers ?? [],
    createdAt: timestampFromDate(toDate(group.createdAt) ?? new Date()),
    updatedAt: timestampFromDate(toDate(group.updatedAt) ?? new Date()),
    staticTemplatePolicy: staticTemplatePolicyFromRest(group.staticTemplatePolicy),
    groupMode: groupModeFromRest(group.mode),
    staticMemberCount: group.staticMemberCount,
    template: group.template
      ? create(GroupTemplateSummarySchema, {
          id: group.template.id,
          name: group.template.name,
          revision: group.template.revision,
          fileCount: group.template.fileCount,
        })
      : undefined,
    templateDeploy: mapRestTemplateDeployToProto(group.templateDeploy),
    templateDrift: mapRestTemplateDriftToProto(group.templateDrift),
    templateSync: mapRestTemplateSyncToProto(group.templateSync),
  });
}

export function mapProtoServerGroupToRest(group: ServerGroup): RestServerGroup {
  return {
    id: group.id,
    name: group.name,
    description: group.description,
    type: serverTypeToJSON(group.type),
    templateId: group.templateId,
    scaling: mapProtoScalingToRest(group.scaling),
    serverConfig: mapProtoServerConfigToRest(group.serverConfig),
    nodeSelector: group.nodeSelector
      ? {
          tags: group.nodeSelector.tags,
          excludeNodes: group.nodeSelector.excludeNodes,
          preferredNodes: group.nodeSelector.preferredNodes,
        }
      : undefined,
    playerDistribution: playerDistributionStrategyToJSON(group.playerDistribution),
    status: groupStatusToJSON(group.status),
    servers: group.servers,
    createdAt: group.createdAt ? timestampDate(group.createdAt).toISOString() : undefined,
    updatedAt: group.updatedAt ? timestampDate(group.updatedAt).toISOString() : undefined,
    mode: groupModeToRest(group.groupMode),
    staticMemberCount: group.staticMemberCount,
    staticTemplatePolicy: staticTemplatePolicyToRest(group.staticTemplatePolicy),
    template: group.template
      ? {
          id: group.template.id,
          name: group.template.name,
          revision: group.template.revision,
          fileCount: group.template.fileCount,
        }
      : null,
    templateDeploy: mapProtoTemplateDeployToRest(group.templateDeploy),
    templateDrift: mapProtoTemplateDriftToRest(group.templateDrift),
    templateSync: mapProtoTemplateSyncToRest(group.templateSync),
  };
}
