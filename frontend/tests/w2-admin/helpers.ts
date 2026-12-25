import { QueryClient } from '@tanstack/react-query'
import { createElement, type ReactElement } from 'react'
import { vi } from 'vitest'
import { ServerStatus } from '@aelion/shared'
import { SettingsProvider } from '@/app/(dashboard)/admin/_components/settings-context'
import type { DatabaseInfo, SystemHealth } from '@/app/(dashboard)/admin/_components/types'
import type { PermissionCategory } from '@/components/permission-checklist'
import type { NodeApiResponse } from '@/types/api-responses'
import { renderWithProviders } from '../utils/render'

export function createFastQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        retryDelay: 0,
        gcTime: 0,
      },
      mutations: {
        retry: false,
      },
    },
  })
}

export function renderWithSettings(ui: ReactElement) {
  return renderWithProviders(createElement(SettingsProvider, null, ui), {
    queryClient: createFastQueryClient(),
  })
}

export function ensureRadixDomMocks(): void {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false
  }
  if (!Element.prototype.setPointerCapture) {
    Element.prototype.setPointerCapture = () => {}
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {}
  }
  if (!Element.prototype.scrollIntoView) {
    Element.prototype.scrollIntoView = () => {}
  }
}

export function stubClipboard(impl: (text: string) => Promise<void> = async () => {}) {
  const writeText = vi.fn(impl)
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { writeText },
  })
  return writeText
}

export function stubBlobDownload() {
  const createObjectURL = vi.fn(() => 'blob:download-url')
  const revokeObjectURL = vi.fn()
  vi.stubGlobal('URL', { createObjectURL, revokeObjectURL })
  const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  return { createObjectURL, revokeObjectURL, clickSpy }
}

export function makePermissionCategories(): PermissionCategory[] {
  return [
    {
      slug: 'servers',
      name: 'Servers',
      description: 'Manage Minecraft servers',
      icon: 'Server',
      sortOrder: 1,
      permissions: [
        { key: 'servers.read', label: 'Read Servers', description: 'View server list' },
        { key: 'servers.start', label: 'Start Servers', description: 'Start and stop servers' },
      ],
    },
    {
      slug: 'nodes',
      name: 'Nodes',
      description: 'Manage infrastructure nodes',
      icon: 'Network',
      sortOrder: 2,
      permissions: [
        { key: 'nodes.read', label: 'Read Nodes', description: 'View nodes' },
      ],
    },
  ]
}

export function makeSystemHealthData(overrides: Partial<SystemHealth> = {}): SystemHealth {
  return {
    status: 'healthy',
    statusIssues: [],
    uptime: 7265,
    version: '0.8.0-nightly.1',
    nodeVersion: 'go1.24.2',
    serverInfo: {
      hostname: 'panel.example.com',
      platform: 'linux',
      arch: 'amd64',
      osRelease: '6.8.0',
      cpus: 8,
      cpuModel: 'AMD EPYC 7763',
    },
    memoryUsage: {
      system: { used: 4_294_967_296, total: 17_179_869_184, percentage: 25 },
      process: { used: 134_217_728, total: 536_870_912, percentage: 25 },
    },
    networkInterfaces: [
      { name: 'lo', address: '::1', family: 'IPv6', internal: true },
    ],
    database: {
      connected: true,
      responseTime: 4,
    },
    connectedNodes: 2,
    totalNodes: 2,
    activeServers: 3,
    totalServers: 5,
    ...overrides,
  } as SystemHealth
}

export function makeDatabaseInfoData(overrides: Partial<DatabaseInfo> = {}): DatabaseInfo {
  return {
    type: 'postgresql',
    connected: true,
    stats: {
      servers: 5,
      nodes: 2,
      templates: 4,
      users: 7,
      groups: 3,
    },
    ...overrides,
  } as DatabaseInfo
}

export function makeDetailedNode(overrides: Partial<NodeApiResponse> = {}): NodeApiResponse {
  return {
    id: 'node-1',
    name: 'EU-West-01',
    hostname: 'node-eu.example.com',
    location: 'Frankfurt',
    status: null,
    liveStatus: 'online',
    resources: { cpu: 16, memory: 32768, disk: 512000 },
    allocatedResources: { cpu: 8, memory: 12288, disk: 128000 },
    tags: ['production', 'eu'],
    reservedPorts: [25565],
    createdAt: '2026-01-15T10:00:00.000Z',
    updatedAt: '2026-06-24T10:00:00.000Z',
    isRegistered: true,
    isLocked: false,
    isConnected: true,
    authFailures: 0,
    lastAuthAt: '2026-06-24T09:00:00.000Z',
    sessionConnectedAt: '2026-06-24T08:00:00.000Z',
    sessionUptimeSeconds: 7200,
    sftp: {
      enabled: true,
      listening: true,
      port: 2022,
      fingerprint: 'SHA256:testfingerprintvalue',
    },
    hardware: {
      cpu: {
        model: 'AMD Ryzen 9 7950X',
        cores: 16,
        threads: 32,
        speed: 4500,
        architecture: 'x86_64',
      },
      memory: {
        total: 32768,
        available: 20480,
        type: 'DDR5',
      },
      storage: {
        total: 512000,
        available: 384000,
        type: 'NVMe',
        path: '/var/lib/aelion',
      },
      system: {
        os: 'Ubuntu 24.04 LTS',
        kernel: '6.8.0-45-generic',
        hostname: 'node-eu.example.com',
        uptime: 86400,
      },
      network: {
        interfaces: [
          { name: 'eth0', ip: '203.0.113.10', mac: '02:00:5e:00:53:01', isInternal: false },
          { name: 'lo', ip: '::1', isInternal: true },
        ],
      },
      java: [
        { version: '21.0.3', vendor: 'Temurin', path: '/usr/lib/jvm/java-21', isDefault: true },
        { version: '17.0.11', vendor: 'Temurin', path: '/usr/lib/jvm/java-17', isDefault: false },
      ],
      detectedAt: '2026-06-24T09:30:00.000Z',
    },
    ...overrides,
  }
}

export function makeNodeServer(overrides: Record<string, unknown> = {}) {
  return {
    id: 'srv-1',
    name: 'Lobby-01',
    status: ServerStatus.RUNNING,
    liveStatus: 'running',
    port: 25565,
    nodeId: 'node-1',
    memory: 4096,
    maxPlayers: 50,
    onlinePlayers: 12,
    currentPlayers: 12,
    type: 'paper',
    serverSoftware: 'paper',
    version: '1.21.4',
    createdAt: '2026-02-01T10:00:00.000Z',
    updatedAt: '2026-06-24T10:00:00.000Z',
    ...overrides,
  }
}
