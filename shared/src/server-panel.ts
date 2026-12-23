/**
 * REST server API responses ↔ Server proto mappers for panel push sync.
 */
import { create } from '@bufbuild/protobuf';
import { timestampDate, timestampFromDate } from '@bufbuild/protobuf/wkt';
import {
  ServerManagementType,
  ServerSchema,
  type Server,
} from './generated/aelion/cloud/v2/types/server_pb.js';
import {
  serverManagementTypeFromJSON,
  serverManagementTypeToJSON,
  serverSoftwareFromJSON,
  serverSoftwareToJSON,
  serverStatusFromJSON,
  serverStatusToJSON,
  serverTypeFromJSON,
  serverTypeToJSON,
} from './generated/mappers.js';

export interface RestServerPanelSnapshot {
  id: string;
  name: string;
  groupId?: string | null;
  nodeId?: string | null;
  type: string;
  software?: string;
  version?: string;
  proxyMode?: boolean;
  status: string;
  liveStatus?: string;
  managementType?: string;
  port?: number | null;
  memory: number;
  disk?: number | null;
  cores?: number | null;
  maxPlayers?: number | null;
  currentPlayers?: number;
  templateId?: string | null;
  javaPath?: string | null;
  jvmArgs?: string[];
  serverArgs?: string[];
  environment?: Record<string, string>;
  autoStart?: boolean;
  autoStartOnBoot?: boolean;
  restartOnCrash?: boolean;
  maxRestarts?: number;
  createdAt?: string | Date;
  updatedAt?: string | Date;
  startedAt?: string | Date | null;
  stoppedAt?: string | Date | null;
  lastBootDurationMs?: number | null;
}

function toDate(value: string | Date | null | undefined): Date | undefined {
  if (value === undefined || value === null) return undefined;
  return value instanceof Date ? value : new Date(value);
}

export function mapRestServerToProto(server: RestServerPanelSnapshot): Server {
  return create(ServerSchema, {
    id: server.id,
    name: server.name,
    groupId: server.groupId ?? undefined,
    nodeId: server.nodeId ?? '',
    type: serverTypeFromJSON(server.type),
    software: server.software ? serverSoftwareFromJSON(server.software) : undefined,
    version: server.version ?? '',
    proxyMode: server.proxyMode ?? false,
    status: serverStatusFromJSON(server.status),
    managementType: server.managementType
      ? serverManagementTypeFromJSON(server.managementType)
      : ServerManagementType.STANDALONE,
    port: server.port ?? 0,
    memory: server.memory,
    disk: server.disk ?? undefined,
    cores: server.cores ?? undefined,
    maxPlayers: server.maxPlayers ?? 0,
    currentPlayers: server.currentPlayers ?? 0,
    templateId: server.templateId ?? undefined,
    javaPath: server.javaPath ?? undefined,
    jvmArgs: server.jvmArgs ?? [],
    serverArgs: server.serverArgs ?? [],
    environment: server.environment ?? {},
    autoStart: server.autoStart ?? true,
    restartOnCrash: server.restartOnCrash ?? true,
    maxRestarts: server.maxRestarts ?? 3,
    createdAt: timestampFromDate(toDate(server.createdAt) ?? new Date()),
    updatedAt: timestampFromDate(toDate(server.updatedAt) ?? new Date()),
    startedAt: server.startedAt ? timestampFromDate(toDate(server.startedAt) ?? new Date()) : undefined,
    stoppedAt: server.stoppedAt ? timestampFromDate(toDate(server.stoppedAt) ?? new Date()) : undefined,
  });
}

export function mapProtoServerToRest(server: Server): RestServerPanelSnapshot {
  const status = serverStatusToJSON(server.status);
  return {
    id: server.id,
    name: server.name,
    groupId: server.groupId,
    nodeId: server.nodeId,
    type: serverTypeToJSON(server.type),
    software: server.software !== undefined ? serverSoftwareToJSON(server.software) : undefined,
    version: server.version,
    proxyMode: server.proxyMode,
    status,
    liveStatus: status,
    managementType: serverManagementTypeToJSON(server.managementType),
    port: server.port,
    memory: server.memory,
    disk: server.disk,
    cores: server.cores,
    maxPlayers: server.maxPlayers,
    currentPlayers: server.currentPlayers,
    templateId: server.templateId,
    javaPath: server.javaPath,
    jvmArgs: server.jvmArgs,
    serverArgs: server.serverArgs,
    environment: server.environment,
    autoStart: server.autoStart,
    restartOnCrash: server.restartOnCrash,
    maxRestarts: server.maxRestarts,
    createdAt: server.createdAt ? timestampDate(server.createdAt).toISOString() : undefined,
    updatedAt: server.updatedAt ? timestampDate(server.updatedAt).toISOString() : undefined,
    startedAt: server.startedAt ? timestampDate(server.startedAt).toISOString() : null,
    stoppedAt: server.stoppedAt ? timestampDate(server.stoppedAt).toISOString() : null,
  };
}
