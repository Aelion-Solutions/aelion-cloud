/**
 * REST node API responses ↔ Node proto mappers for panel push sync.
 */
import { create } from '@bufbuild/protobuf';
import { timestampDate, timestampFromDate } from '@bufbuild/protobuf/wkt';
import {
  CpuInfoSchema,
  DetectedHardwareSchema,
  JavaInstallationSchema,
  MemoryInfoSchema,
  NetworkInfoSchema,
  NetworkInterfaceSchema,
  NodeResourcesSchema,
  NodeSchema,
  StorageInfoSchema,
  SystemInfoSchema,
  type DetectedHardware,
  type Node,
} from './generated/aelion/cloud/v2/types/node_pb.js';
import {
  persistedNodeStatusFromJSON,
  persistedNodeStatusToJSON,
  nodeLiveStatusFromJSON,
  nodeLiveStatusToJSON,
} from './generated/mappers.js';

export interface RestNodeHardwareSnapshot {
  cpu?: {
    model: string;
    cores: number;
    threads: number;
    speed: number;
    architecture?: string;
  };
  memory?: {
    total: number;
    available: number;
    type?: string;
    speed?: number;
  };
  storage?: {
    total: number;
    available: number;
    type?: string;
    path?: string;
  };
  system?: {
    os: string;
    kernel?: string;
    hostname: string;
    uptime: number;
  };
  network?: {
    interfaces: Array<{
      name: string;
      ip: string;
      mac?: string;
      isInternal: boolean;
    }>;
  };
  java?: Array<{
    version: string;
    vendor: string;
    path: string;
    isDefault: boolean;
  }>;
  detectedAt?: string;
}

export interface RestNodePanelSnapshot {
  id: string;
  name: string;
  hostname: string;
  status?: string | null;
  liveStatus?: string;
  resources?: { cpu?: number; memory?: number; disk?: number };
  allocatedResources?: { cpu?: number; memory?: number; disk?: number };
  location?: string | null;
  tags?: string[];
  lastHeartbeat?: string | Date | null;
  createdAt?: string | Date;
  updatedAt?: string | Date;
  maxAllocatableRam?: number | null;
  maxAllocatableDisk?: number | null;
  maxAllocatableCores?: number | null;
  reservedRam?: number;
  reservedDisk?: number;
  reservedCores?: number;
  portRangeStart?: number;
  portRangeEnd?: number;
  reservedPorts?: number[];
  isRegistered?: boolean;
  lastAuthAt?: string | Date | null;
  authFailures?: number;
  isLocked?: boolean;
  isConnected?: boolean;
  hardware?: RestNodeHardwareSnapshot | null;
  hardwareUpdatedAt?: string | Date | null;
}

function toDate(value: string | Date | null | undefined): Date | undefined {
  if (value === undefined || value === null) return undefined;
  return value instanceof Date ? value : new Date(value);
}

function mapResourcesToProto(resources: RestNodePanelSnapshot['resources']) {
  return create(NodeResourcesSchema, {
    cpu: resources?.cpu ?? 0,
    memory: resources?.memory ?? 0,
    disk: resources?.disk ?? 0,
  });
}

function parseJavaMajorVersion(version: string): number {
  const match = /^(\d+)/.exec(version.trim());
  return match ? Number.parseInt(match[1], 10) : 0;
}

export function mapRestHardwareToProto(
  hardware: RestNodeHardwareSnapshot | null | undefined,
): DetectedHardware | undefined {
  if (!hardware) return undefined;

  return create(DetectedHardwareSchema, {
    cpu: hardware.cpu
      ? create(CpuInfoSchema, {
          model: hardware.cpu.model,
          cores: hardware.cpu.cores,
          threads: hardware.cpu.threads,
          speed: hardware.cpu.speed,
          architecture: hardware.cpu.architecture ?? 'unknown',
        })
      : undefined,
    memory: hardware.memory
      ? create(MemoryInfoSchema, {
          total: hardware.memory.total,
          available: hardware.memory.available,
          type: hardware.memory.type,
          speed: hardware.memory.speed,
        })
      : undefined,
    storage: hardware.storage
      ? create(StorageInfoSchema, {
          total: hardware.storage.total,
          available: hardware.storage.available,
          type: hardware.storage.type,
          path: hardware.storage.path ?? '',
        })
      : undefined,
    network: hardware.network
      ? create(NetworkInfoSchema, {
          interfaces: hardware.network.interfaces.map((iface) =>
            create(NetworkInterfaceSchema, {
              name: iface.name,
              ip: iface.ip,
              mac: iface.mac,
              isInternal: iface.isInternal,
            }),
          ),
        })
      : undefined,
    system: hardware.system
      ? create(SystemInfoSchema, {
          os: hardware.system.os,
          kernel: hardware.system.kernel ?? '',
          hostname: hardware.system.hostname,
          uptime: hardware.system.uptime,
        })
      : undefined,
    java: (hardware.java ?? []).map((java) =>
      create(JavaInstallationSchema, {
        version: java.version,
        vendor: java.vendor,
        path: java.path,
        isDefault: java.isDefault,
        majorVersion: parseJavaMajorVersion(java.version),
      }),
    ),
    detectedAt: hardware.detectedAt ?? '',
  });
}

export function mapProtoHardwareToRest(
  hardware: DetectedHardware | undefined,
): RestNodeHardwareSnapshot | undefined {
  if (!hardware) return undefined;

  const memory = hardware.memory
    ? {
        total: hardware.memory.total,
        available: hardware.memory.available,
        ...(hardware.memory.type ? { type: hardware.memory.type } : {}),
        ...(hardware.memory.speed !== undefined ? { speed: hardware.memory.speed } : {}),
      }
    : undefined;

  const storage = hardware.storage
    ? {
        total: hardware.storage.total,
        available: hardware.storage.available,
        ...(hardware.storage.type ? { type: hardware.storage.type } : {}),
        ...(hardware.storage.path ? { path: hardware.storage.path } : {}),
      }
    : undefined;

  const java = hardware.java.map((entry) => ({
    version: entry.version,
    vendor: entry.vendor,
    path: entry.path,
    isDefault: entry.isDefault,
  }));

  return {
    ...(hardware.cpu
      ? {
          cpu: {
            model: hardware.cpu.model,
            cores: hardware.cpu.cores,
            threads: hardware.cpu.threads,
            speed: hardware.cpu.speed,
            ...(hardware.cpu.architecture ? { architecture: hardware.cpu.architecture } : {}),
          },
        }
      : {}),
    ...(memory ? { memory } : {}),
    ...(storage ? { storage } : {}),
    ...(hardware.system
      ? {
          system: {
            os: hardware.system.os,
            ...(hardware.system.kernel ? { kernel: hardware.system.kernel } : {}),
            hostname: hardware.system.hostname,
            uptime: hardware.system.uptime,
          },
        }
      : {}),
    ...(hardware.network && hardware.network.interfaces.length > 0
      ? {
          network: {
            interfaces: hardware.network.interfaces.map((iface) => ({
              name: iface.name,
              ip: iface.ip,
              ...(iface.mac ? { mac: iface.mac } : {}),
              isInternal: iface.isInternal,
            })),
          },
        }
      : {}),
    ...(java.length > 0 ? { java } : {}),
    ...(hardware.detectedAt ? { detectedAt: hardware.detectedAt } : {}),
  };
}

export function mapRestNodeToProto(node: RestNodePanelSnapshot): Node {
  return create(NodeSchema, {
    id: node.id,
    name: node.name,
    hostname: node.hostname,
    status: node.status
      ? persistedNodeStatusFromJSON(node.status)
      : undefined,
    liveStatus: node.liveStatus
      ? nodeLiveStatusFromJSON(node.liveStatus)
      : undefined,
    resources: mapResourcesToProto(node.resources),
    allocatedResources: mapResourcesToProto(node.allocatedResources),
    location: node.location ?? undefined,
    tags: node.tags ?? [],
    lastHeartbeat: node.lastHeartbeat
      ? timestampFromDate(toDate(node.lastHeartbeat) ?? new Date())
      : undefined,
    createdAt: timestampFromDate(toDate(node.createdAt) ?? new Date()),
    updatedAt: timestampFromDate(toDate(node.updatedAt) ?? new Date()),
    maxAllocatableRam: node.maxAllocatableRam ?? undefined,
    maxAllocatableDisk: node.maxAllocatableDisk ?? undefined,
    maxAllocatableCores: node.maxAllocatableCores ?? undefined,
    reservedRam: node.reservedRam ?? 0,
    reservedDisk: node.reservedDisk ?? 0,
    reservedCores: node.reservedCores ?? 0,
    portRangeStart: node.portRangeStart ?? 25565,
    portRangeEnd: node.portRangeEnd ?? 25665,
    reservedPorts: node.reservedPorts ?? [],
    isRegistered: node.isRegistered,
    lastAuthAt: node.lastAuthAt
      ? timestampFromDate(toDate(node.lastAuthAt) ?? new Date())
      : undefined,
    authFailures: node.authFailures,
    isLocked: node.isLocked,
    isConnected: node.isConnected,
    hardware: mapRestHardwareToProto(node.hardware),
    hardwareUpdatedAt: node.hardwareUpdatedAt
      ? timestampFromDate(toDate(node.hardwareUpdatedAt) ?? new Date())
      : undefined,
  });
}

export function mapProtoNodeToRest(node: Node): RestNodePanelSnapshot {
  return {
    id: node.id,
    name: node.name,
    hostname: node.hostname,
    status: node.status !== undefined
      ? persistedNodeStatusToJSON(node.status)
      : null,
    liveStatus: node.liveStatus !== undefined
      ? nodeLiveStatusToJSON(node.liveStatus)
      : undefined,
    resources: node.resources
      ? { cpu: node.resources.cpu, memory: node.resources.memory, disk: node.resources.disk }
      : undefined,
    allocatedResources: node.allocatedResources
      ? {
          cpu: node.allocatedResources.cpu,
          memory: node.allocatedResources.memory,
          disk: node.allocatedResources.disk,
        }
      : undefined,
    location: node.location,
    tags: node.tags,
    lastHeartbeat: node.lastHeartbeat
      ? timestampDate(node.lastHeartbeat).toISOString()
      : null,
    createdAt: node.createdAt ? timestampDate(node.createdAt).toISOString() : undefined,
    updatedAt: node.updatedAt ? timestampDate(node.updatedAt).toISOString() : undefined,
    maxAllocatableRam: node.maxAllocatableRam,
    maxAllocatableDisk: node.maxAllocatableDisk,
    maxAllocatableCores: node.maxAllocatableCores,
    reservedRam: node.reservedRam,
    reservedDisk: node.reservedDisk,
    reservedCores: node.reservedCores,
    portRangeStart: node.portRangeStart,
    portRangeEnd: node.portRangeEnd,
    reservedPorts: node.reservedPorts,
    isRegistered: node.isRegistered,
    lastAuthAt: node.lastAuthAt ? timestampDate(node.lastAuthAt).toISOString() : null,
    authFailures: node.authFailures,
    isLocked: node.isLocked,
    isConnected: node.isConnected,
    hardware: mapProtoHardwareToRest(node.hardware) ?? null,
    hardwareUpdatedAt: node.hardwareUpdatedAt
      ? timestampDate(node.hardwareUpdatedAt).toISOString()
      : null,
  };
}
