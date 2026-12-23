/**
 * REST request bodies → v2 proto messages (via create) → service-layer records.
 * Enum strings use generated mappers; message wire shape uses @bufbuild/protobuf.
 */
import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import {
  CreateGroupRequestSchema,
  UpdateGroupRequestSchema,
  type CreateGroupRequest,
  type UpdateGroupRequest,
  type GroupScaling,
} from '../generated/aelion/cloud/v2/types/group_pb.js';
import {
  CreateTemplateRequestSchema,
  UpdateTemplateRequestSchema,
  type CreateTemplateRequest,
  type UpdateTemplateRequest,
} from '../generated/aelion/cloud/v2/types/template_pb.js';
import { JobSchema, type Job } from '../generated/aelion/cloud/v2/types/job_pb.js';
import type { RestCreateGroupRequest, RestUpdateGroupRequest } from '../types/rest/groups.js';
import type { RestCreateTemplateRequest, RestUpdateTemplateRequest } from '../types/rest/templates.js';
import type { JobData } from '../types/jobs.js';
import {
  serverTypeFromJSON,
  serverTypeToJSON,
  scalingMetricFromJSON,
  playerDistributionStrategyFromJSON,
  playerDistributionStrategyToJSON,
  groupStatusFromJSON,
  groupStatusToJSON,
  serverSoftwareFromJSON,
  serverSoftwareToJSON,
  templateCategoryFromJSON,
  templateCategoryToJSON,
  jobTypeToJSON,
  jobStatusToJSON,
  logLevelToJSON,
  logSourceToJSON,
  logLevelFromDb,
  logSourceFromDb,
} from '../generated/mappers.js';
import { protoMessageToJson } from '../rest-json.js';
import type { JsonValue } from '@bufbuild/protobuf';

function mapRestScalingToProto(scaling: RestCreateGroupRequest['scaling']) {
  const mapped = {
    enabled: scaling.enabled ?? false,
    minInstances: scaling.minInstances,
    maxInstances: scaling.maxInstances,
    minNonEmpty: scaling.minNonEmpty ?? 0,
    targetPlayersPerServer: scaling.targetPlayersPerServer,
    scalingMetric: scaling.scalingMetric
      ? scalingMetricFromJSON(scaling.scalingMetric)
      : scalingMetricFromJSON('utilization'),
    scaleUpThreshold: scaling.scaleUpThreshold ?? 75,
    scaleDownThreshold: scaling.scaleDownThreshold ?? 25,
    evaluationPeriod: scaling.evaluationPeriod ?? 60,
    cooldownPeriod: scaling.cooldownPeriod,
    scaleUpIncrement: scaling.scaleUpIncrement ?? 1,
    scaleDownIncrement: scaling.scaleDownIncrement ?? 1,
    // REST schedule shape differs from proto ScalingSchedule; preserved in service input below.
    schedule: [],
  };
  return mapped as unknown as GroupScaling;
}

export function restCreateGroupToProto(body: RestCreateGroupRequest): CreateGroupRequest {
  return create(CreateGroupRequestSchema, {
    name: body.name,
    description: body.description,
    type: serverTypeFromJSON(body.type),
    templateId: body.templateId,
    scaling: mapRestScalingToProto(body.scaling),
    serverConfig: {
      memory: body.serverConfig.memory,
      maxPlayers: body.serverConfig.maxPlayers,
      javaPath: body.serverConfig.javaPath,
      jvmArgs: body.serverConfig.jvmArgs ?? [],
      serverArgs: body.serverConfig.serverArgs ?? [],
      environment: body.serverConfig.environment ?? {},
      autoStart: body.serverConfig.autoStart ?? true,
      restartOnCrash: body.serverConfig.restartOnCrash ?? true,
      maxRestarts: body.serverConfig.maxRestarts ?? 3,
    },
    playerDistribution: body.playerDistribution
      ? playerDistributionStrategyFromJSON(body.playerDistribution)
      : undefined,
  });
}

export function restUpdateGroupToProto(body: RestUpdateGroupRequest): UpdateGroupRequest {
  return create(UpdateGroupRequestSchema, {
    name: body.name,
    description: body.description,
    type: body.type ? serverTypeFromJSON(body.type) : undefined,
    templateId: body.templateId,
    scaling: body.scaling ? mapRestScalingToProto(body.scaling) : undefined,
    serverConfig: body.serverConfig
      ? {
          memory: body.serverConfig.memory,
          maxPlayers: body.serverConfig.maxPlayers,
          javaPath: body.serverConfig.javaPath,
          jvmArgs: body.serverConfig.jvmArgs ?? [],
          serverArgs: body.serverConfig.serverArgs ?? [],
          environment: body.serverConfig.environment ?? {},
          autoStart: body.serverConfig.autoStart ?? true,
          restartOnCrash: body.serverConfig.restartOnCrash ?? true,
          maxRestarts: body.serverConfig.maxRestarts ?? 3,
        }
      : undefined,
    playerDistribution: body.playerDistribution
      ? playerDistributionStrategyFromJSON(body.playerDistribution)
      : undefined,
    status: body.status ? groupStatusFromJSON(body.status) : undefined,
  });
}

/** Service input record (DB-oriented strings) from a validated proto message. */
export function protoCreateGroupToServiceInput(proto: CreateGroupRequest) {
  return {
    name: proto.name,
    description: proto.description,
    type: serverTypeToJSON(proto.type),
    templateId: proto.templateId,
    scaling: {
      enabled: proto.scaling?.enabled ?? false,
      minInstances: proto.scaling?.minInstances ?? 1,
      maxInstances: proto.scaling?.maxInstances ?? 1,
      minNonEmpty: proto.scaling?.minNonEmpty ?? 0,
      targetPlayersPerServer: proto.scaling?.targetPlayersPerServer,
      scalingMetric: proto.scaling?.scalingMetric ?? scalingMetricFromJSON('utilization'),
      scaleUpThreshold: proto.scaling?.scaleUpThreshold ?? 75,
      scaleDownThreshold: proto.scaling?.scaleDownThreshold ?? 25,
      evaluationPeriod: proto.scaling?.evaluationPeriod ?? 60,
      cooldownPeriod: proto.scaling?.cooldownPeriod ?? 60,
      scaleUpIncrement: proto.scaling?.scaleUpIncrement ?? 1,
      scaleDownIncrement: proto.scaling?.scaleDownIncrement ?? 1,
      schedule: [],
    },
    serverConfig: proto.serverConfig ?? { memory: 512, maxPlayers: 20 },
    nodeSelector: undefined,
    playerDistribution: proto.playerDistribution !== undefined
      ? playerDistributionStrategyToJSON(proto.playerDistribution)
      : undefined,
  };
}

export function protoUpdateGroupToServiceInput(proto: UpdateGroupRequest) {
  const input: Record<string, unknown> = {};
  if (proto.name !== undefined) input.name = proto.name;
  if (proto.description !== undefined) input.description = proto.description;
  if (proto.type !== undefined) input.type = serverTypeToJSON(proto.type);
  if (proto.templateId !== undefined) input.templateId = proto.templateId;
  if (proto.scaling) {
    input.scaling = {
      enabled: proto.scaling.enabled,
      minInstances: proto.scaling.minInstances,
      maxInstances: proto.scaling.maxInstances,
      minNonEmpty: proto.scaling.minNonEmpty,
      targetPlayersPerServer: proto.scaling.targetPlayersPerServer,
      scalingMetric: proto.scaling.scalingMetric,
      scaleUpThreshold: proto.scaling.scaleUpThreshold,
      scaleDownThreshold: proto.scaling.scaleDownThreshold,
      evaluationPeriod: proto.scaling.evaluationPeriod,
      cooldownPeriod: proto.scaling.cooldownPeriod,
      scaleUpIncrement: proto.scaling.scaleUpIncrement,
      scaleDownIncrement: proto.scaling.scaleDownIncrement,
      schedule: proto.scaling.schedule,
    };
  }
  if (proto.serverConfig) {
    input.serverConfig = proto.serverConfig;
  }
  if (proto.playerDistribution !== undefined) {
    input.playerDistribution = playerDistributionStrategyToJSON(proto.playerDistribution);
  }
  if (proto.status !== undefined) {
    input.status = groupStatusToJSON(proto.status);
  }
  return input;
}

export function restCreateGroupToServiceInput(body: RestCreateGroupRequest) {
  const input = protoCreateGroupToServiceInput(restCreateGroupToProto(body));
  (input.scaling as unknown as { schedule: RestCreateGroupRequest['scaling']['schedule'] }).schedule =
    body.scaling.schedule ?? [];
  if (body.staticTemplatePolicy) {
    (input as { staticTemplatePolicy?: string }).staticTemplatePolicy = body.staticTemplatePolicy;
  }
  // Proto GroupServerConfig omits REST-only fields (proxyServerId, proxyRole, software, …).
  // Merge the original body so they persist in the stored JSON serverConfig.
  if (body.serverConfig) {
    input.serverConfig = {
      ...(input.serverConfig as Record<string, unknown>),
      ...body.serverConfig,
    } as typeof input.serverConfig;
  }
  return input;
}

export function restUpdateGroupToServiceInput(body: RestUpdateGroupRequest) {
  const input = protoUpdateGroupToServiceInput(restUpdateGroupToProto(body));
  if (body.scaling?.schedule && input.scaling) {
    (input.scaling as unknown as { schedule: RestCreateGroupRequest['scaling']['schedule'] }).schedule =
      body.scaling.schedule;
  }
  if (body.staticTemplatePolicy) {
    (input as { staticTemplatePolicy?: string }).staticTemplatePolicy = body.staticTemplatePolicy;
  }
  if (body.serverConfig) {
    input.serverConfig = {
      ...((input.serverConfig as Record<string, unknown> | undefined) ?? {}),
      ...body.serverConfig,
    } as typeof input.serverConfig;
  }
  return input;
}

function mapRestTemplateConfig(config: RestCreateTemplateRequest['defaultConfig']) {
  return {
    memory: config.memory,
    maxPlayers: config.maxPlayers,
    javaVersion: config.javaVersion,
    jvmArgs: config.jvmArgs ?? [],
    serverArgs: config.serverArgs ?? [],
    startCommand: config.startCommand,
    environment: config.environment ?? {},
  };
}

export function restCreateTemplateToProto(body: RestCreateTemplateRequest): CreateTemplateRequest {
  return create(CreateTemplateRequestSchema, {
    name: body.name,
    description: body.description,
    serverSoftware: body.serverSoftware ? serverSoftwareFromJSON(body.serverSoftware) : undefined,
    minecraftVersion: body.minecraftVersion,
    category: body.category ? templateCategoryFromJSON(body.category) : undefined,
    type: body.type ? serverTypeFromJSON(body.type) : undefined,
    version: body.version,
    allowedNodeIds: body.allowedNodeIds ?? [],
    defaultConfig: mapRestTemplateConfig(body.defaultConfig),
  });
}

export function restUpdateTemplateToProto(body: RestUpdateTemplateRequest): UpdateTemplateRequest {
  return create(UpdateTemplateRequestSchema, {
    name: body.name,
    description: body.description,
    serverSoftware: body.serverSoftware ? serverSoftwareFromJSON(body.serverSoftware) : undefined,
    minecraftVersion: body.minecraftVersion,
    category: body.category ? templateCategoryFromJSON(body.category) : undefined,
    type: body.type ? serverTypeFromJSON(body.type) : undefined,
    version: body.version,
    allowedNodeIds: body.allowedNodeIds,
    defaultConfig: body.defaultConfig ? mapRestTemplateConfig(body.defaultConfig) : undefined,
  });
}

export function protoCreateTemplateToServiceInput(proto: CreateTemplateRequest) {
  return {
    name: proto.name,
    description: proto.description,
    serverSoftware: proto.serverSoftware !== undefined ? serverSoftwareToJSON(proto.serverSoftware) : undefined,
    minecraftVersion: proto.minecraftVersion,
    category: proto.category !== undefined ? templateCategoryToJSON(proto.category) : undefined,
    type: proto.type !== undefined ? serverTypeToJSON(proto.type) : undefined,
    version: proto.version,
    allowedNodeIds: proto.allowedNodeIds,
    defaultConfig: proto.defaultConfig ?? { memory: 512 },
  };
}

export function protoUpdateTemplateToServiceInput(proto: UpdateTemplateRequest) {
  const input: Record<string, unknown> = {};
  if (proto.name !== undefined) input.name = proto.name;
  if (proto.description !== undefined) input.description = proto.description;
  if (proto.serverSoftware !== undefined) input.serverSoftware = serverSoftwareToJSON(proto.serverSoftware);
  if (proto.minecraftVersion !== undefined) input.minecraftVersion = proto.minecraftVersion;
  if (proto.category !== undefined) input.category = templateCategoryToJSON(proto.category);
  if (proto.type !== undefined) input.type = serverTypeToJSON(proto.type);
  if (proto.version !== undefined) input.version = proto.version;
  if (proto.allowedNodeIds !== undefined) input.allowedNodeIds = proto.allowedNodeIds;
  if (proto.defaultConfig !== undefined) input.defaultConfig = proto.defaultConfig;
  return input;
}

export function restCreateTemplateToServiceInput(body: RestCreateTemplateRequest) {
  return protoCreateTemplateToServiceInput(restCreateTemplateToProto(body));
}

export function restUpdateTemplateToServiceInput(body: RestUpdateTemplateRequest) {
  return protoUpdateTemplateToServiceInput(restUpdateTemplateToProto(body));
}

/** Build a v2 Job proto message from internal JobData. */
export function jobDataToProtoMessage(job: JobData): Job {
  return create(JobSchema, {
    id: job.id,
    type: job.type,
    status: job.status,
    priority: job.priority,
    progress: job.progress,
    error: job.error,
    createdBy: job.createdBy,
    resourceType: job.resourceType,
    resourceId: job.resourceId,
    attempts: job.attempts,
    maxAttempts: job.maxAttempts,
    queueName: job.queueName,
    createdAt: timestampFromDate(new Date(job.createdAt)),
    startedAt: job.startedAt ? timestampFromDate(new Date(job.startedAt)) : undefined,
    completedAt: job.completedAt ? timestampFromDate(new Date(job.completedAt)) : undefined,
  });
}

/** Serialize JobData through proto Job + toJson (canonical wire JSON). */
export function jobDataToRestJson(job: JobData): JsonValue {
  return protoMessageToJson(JobSchema, jobDataToProtoMessage(job));
}

/** REST-friendly job record: ISO timestamps + string enums (JobData shape). */
export function jobDataToRestRecord(job: JobData) {
  return {
    ...job,
    type: jobTypeToJSON(job.type),
    status: jobStatusToJSON(job.status),
  };
}

export interface SystemLogDbRow {
  id: string;
  source: string;
  level: string;
  message: string;
  context: string | null;
  stackTrace: string | null;
  nodeId: string | null;
  serverId: string | null;
  userId: string | null;
  sessionId: string | null;
  timestamp: Date;
}

/** REST-friendly system log row (ISO timestamp, normalized source aliases). */
export function systemLogToRestRecord(log: SystemLogDbRow) {
  const rawSource = log.source === 'socket' ? 'RPC' : log.source;
  let context: unknown = null;
  if (log.context) {
    try {
      context = JSON.parse(log.context) as unknown;
    } catch {
      context = log.context;
    }
  }

  return {
    id: log.id,
    source: logSourceToJSON(logSourceFromDb(rawSource)),
    level: logLevelToJSON(logLevelFromDb(log.level)),
    message: log.message,
    context,
    stackTrace: log.stackTrace,
    stack: log.stackTrace || undefined,
    nodeId: log.nodeId,
    serverId: log.serverId,
    userId: log.userId,
    sessionId: log.sessionId,
    timestamp: log.timestamp.toISOString(),
  };
}
