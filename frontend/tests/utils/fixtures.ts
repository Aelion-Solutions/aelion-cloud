import { JobStatus, ServerStatus } from '@aelion/shared'
import type { PanelJobUpdate } from '@/lib/rpc'
import type { NodeCardApiData, ServerCardApiData } from '@/types'

export const testUser = {
  id: 'user-1',
  username: 'tester',
  email: 'tester@example.com',
  role: 'user',
  permissions: ['jobs.read', 'servers.read'],
}

export const testAdmin = {
  id: 'admin-1',
  username: 'admin',
  email: 'admin@example.com',
  role: 'admin',
  permissions: ['*'],
}

export const jobManagerUser = {
  ...testUser,
  permissions: ['jobs.read', 'jobs.delete'],
}

export function makeJob(overrides: Partial<PanelJobUpdate> = {}): PanelJobUpdate {
  return {
    id: 'job-1',
    type: 'server.start',
    status: JobStatus.PROCESSING,
    progress: 40,
    createdAt: '2026-06-24T10:00:00.000Z',
    createdBy: testUser.id,
    resourceType: 'server',
    resourceId: 'srv-1',
    result: { stage: 'start_requested', action: 'start' },
    ...overrides,
  }
}

export function makeServer(overrides: Record<string, unknown> = {}) {
  return {
    id: 'srv-1',
    name: 'Lobby',
    status: 'running',
    managementType: 'managed',
    type: 'java',
    software: 'paper',
    memory: 2048,
    port: 25565,
    nodeId: 'node-1',
    groupId: null,
    currentPlayers: 3,
    maxPlayers: 20,
    ...overrides,
  }
}

export function makeNode(overrides: Partial<NodeCardApiData> = {}): NodeCardApiData {
  return {
    id: 'node-1',
    name: 'Edge-01',
    hostname: '10.0.0.1',
    status: null,
    liveStatus: 'online',
    resources: { cpu: 8, memory: 16384, disk: 500_000 },
    allocatedResources: { cpu: 4, memory: 8192, disk: 100_000 },
    tags: [],
    reservedPorts: [],
    createdAt: '2026-01-01T00:00:00.000Z',
    updatedAt: '2026-06-24T00:00:00.000Z',
    isRegistered: true,
    isConnected: true,
    sessionUptimeSeconds: 3665,
    ...overrides,
  }
}

export function makeServerCard(overrides: Partial<ServerCardApiData> = {}): ServerCardApiData {
  return {
    id: 'srv-1',
    name: 'Lobby',
    status: ServerStatus.RUNNING,
    port: 25565,
    nodeId: 'node-1',
    memory: 2048,
    maxPlayers: 20,
    onlinePlayers: 3,
    ...overrides,
  }
}

export const nodeManagerUser = {
  ...testAdmin,
  permissions: ['nodes.create', 'nodes.update', 'nodes.delete', 'nodes.read'],
}
