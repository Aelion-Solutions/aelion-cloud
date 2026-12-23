

import type { PersistedNodeStatus } from '@aelion/shared'

export type NodeLiveStatusLabel = 'online' | 'offline' | 'maintenance' | 'error'

export interface NodeApiResponse {
  id: string
  name: string
  hostname: string
  status: PersistedNodeStatus | null
  liveStatus: NodeLiveStatusLabel
  resources: {
    cpu: number
    memory: number
    disk: number
    cpuWarningThreshold?: number
    memoryWarningThreshold?: number
    diskWarningThreshold?: number
  }
  allocatedResources: { cpu: number; memory: number; disk: number }
  location?: string
  tags: string[]
  lastHeartbeat?: string
  createdAt: string
  updatedAt: string
  maxAllocatableRam?: number
  maxAllocatableDisk?: number
  maxAllocatableCores?: number
  reservedRam?: number
  reservedDisk?: number
  reservedCores?: number
  allowCpuOverallocation?: boolean
  allowMemoryOverallocation?: boolean
  portRangeStart?: number
  portRangeEnd?: number
  reservedPorts: number[]
  isRegistered?: boolean
  lastAuthAt?: string | null
  authFailures?: number
  isLocked?: boolean
  isConnected?: boolean
  sessionConnectedAt?: string | null
  sessionUptimeSeconds?: number | null
  hardware?: NodeHardwareApiResponse
  hardwareUpdatedAt?: string
  sftp?: {
    enabled: boolean
    listening: boolean
    port: number
    fingerprint?: string
  }
}

export interface NodeHardwareApiResponse {
  cpu?: {
    model: string
    cores: number
    threads: number
    speed: number
    architecture?: string
  }
  memory?: {
    total: number
    available: number
    type?: string
    speed?: number
  }
  storage?: {
    total: number
    available: number
    type?: string
    path?: string
  }
  system?: {
    os: string
    kernel?: string
    hostname: string
    uptime: number
  }
  network?: {
    interfaces: Array<{
      name: string
      ip: string
      mac?: string
      isInternal: boolean
    }>
  }
  java?: Array<{
    version: string
    vendor: string
    path: string
    isDefault: boolean
  }>
  detectedAt?: string
}

export interface ServerApiResponse {
  id: string
  name: string
  status: number
  liveStatus?: string
  port: number
  nodeId: string
  memory: number
  maxPlayers: number
  onlinePlayers: number
  version?: string
  type?: string
  startedAt?: string
  createdAt: string
  updatedAt: string
}

export interface NodeCardApiData {
  id: string
  name: string
  hostname: string
  status: PersistedNodeStatus | null
  liveStatus: NodeLiveStatusLabel
  resources: {
    cpu: number
    memory: number
    disk: number
    cpuWarningThreshold?: number
    memoryWarningThreshold?: number
    diskWarningThreshold?: number
  }
  allocatedResources: { cpu: number; memory: number; disk: number }
  location?: string
  tags: string[]
  reservedPorts: number[]
  maxAllocatableRam?: number
  maxAllocatableDisk?: number
  maxAllocatableCores?: number
  reservedRam?: number
  reservedDisk?: number
  reservedCores?: number
  allowCpuOverallocation?: boolean
  allowMemoryOverallocation?: boolean
  portRangeStart?: number
  portRangeEnd?: number
  lastHeartbeat?: string
  heartbeatCount?: number
  missedHeartbeats?: number
  createdAt: string
  updatedAt: string
  isRegistered?: boolean
  lastAuthAt?: string | null
  authFailures?: number
  isLocked?: boolean
  isConnected?: boolean
  sessionConnectedAt?: string | null
  sessionUptimeSeconds?: number | null
  hardware?: NodeHardwareApiResponse
  hardwareUpdatedAt?: string
}

export interface ServerCardApiData {
  id: string
  name: string
  status: number
  liveStatus?: string
  port: number
  nodeId: string
  memory: number
  maxPlayers: number
  onlinePlayers: number
}

export interface NodeInventoryItemResponse {
  serverId: string
  serverName: string
  port: number | null
}

export interface NodeInventoryApiResponse {
  nodeId: string
  nodeName?: string
  runningServers: NodeInventoryItemResponse[]
  timestamp: string | null
  message?: string
  allocated?: { memory?: number }
  total?: { memory?: number }
}

export interface SnapshotApiItem {
  id: string
  serverId: string
  snapshotId?: string
  daemonSnapshotId?: string
  serverName?: string
  timestamp?: string
  size?: number
  sizeBytes?: number | string
  status?: string
  offsiteStatus?: string
  includeLogs?: boolean
  includeCache?: boolean
  includeWorlds?: boolean
  createdAt?: string
  description?: string
}
