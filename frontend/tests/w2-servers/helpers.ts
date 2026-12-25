import { vi } from 'vitest'

export const TEST_PUBLIC_HOST = 'node.example.com'
export const TEST_PUBLIC_IP = '203.0.113.10'
export const TEST_SECONDARY_IP = '203.0.113.20'

export interface DetailServerFixture {
  id: string
  name: string
  status: string | number
  statusRaw?: string
  managementType: string | number
  type: string | number
  software: string | number
  version?: string
  memory: number
  port: number
  hostname?: string
  nodeId: string
  groupId: string | null
  currentPlayers: number
  maxPlayers: number
  autoStart?: boolean
  autoStartOnBoot?: boolean
  restartOnCrash?: boolean
  proxyMode?: boolean
  jvmArgs?: string[]
  lastBootDurationMs?: number | null
  createdAt: string
  updatedAt: string
  template?: { id?: string; name: string } | null
  group?: { id?: string; name: string } | null
  liveStats?: {
    serverId: string
    cpu: number
    memory: number
    memoryMax: number
    players: number
    uptime: number
    tps?: number | null
    timestamp: string
  } | null
}

export function makeDetailServer(overrides: Partial<DetailServerFixture> = {}): DetailServerFixture {
  return {
    id: 'srv-1',
    name: 'Lobby-01',
    status: 'running',
    managementType: 'standalone',
    type: 'java',
    software: 'paper',
    version: '1.21.4',
    memory: 4096,
    port: 25565,
    hostname: TEST_PUBLIC_HOST,
    nodeId: 'node-1',
    groupId: null,
    currentPlayers: 4,
    maxPlayers: 40,
    autoStart: true,
    autoStartOnBoot: false,
    restartOnCrash: true,
    proxyMode: false,
    jvmArgs: ['-Xms1G', '-XX:+UseG1GC'],
    lastBootDurationMs: 4200,
    createdAt: '2026-06-01T10:00:00.000Z',
    updatedAt: '2026-06-24T10:00:00.000Z',
    template: { id: 'tpl-1', name: 'Paper Base' },
    group: null,
    liveStats: null,
    ...overrides,
  }
}

export interface MockHttpError {
  isAxiosError: boolean
  name: string
  message: string
  response: {
    status: number
    data: Record<string, unknown>
    headers: Record<string, string>
  }
}

export function makeAxiosHttpError(
  status: number,
  message = 'Request failed',
  requestId?: string,
): MockHttpError {
  const headers: Record<string, string> = requestId ? { 'x-request-id': requestId } : {}
  return {
    isAxiosError: true,
    name: 'AxiosError',
    message,
    response: {
      status,
      data: { error: { message, ...(requestId ? { requestId } : {}) }, message },
      headers,
    },
  }
}

export function makeProxyRelation(overrides: Record<string, unknown> = {}) {
  return {
    id: 'rel-1',
    parentId: 'px-1',
    childId: 'srv-1',
    role: 'lobby',
    configName: 'lobby',
    registryName: 'lobby',
    addressOverride: null,
    address: `${TEST_PUBLIC_IP}:25565`,
    childName: 'Lobby-01',
    childStatus: 'running',
    parentName: 'Edge-Proxy',
    createdAt: '2026-06-24T10:00:00.000Z',
    ...overrides,
  }
}

export function installRadixDomPolyfills(): void {
  if (typeof Element !== 'undefined') {
    if (!Element.prototype.hasPointerCapture) {
      Element.prototype.hasPointerCapture = () => false
    }
    if (!Element.prototype.releasePointerCapture) {
      Element.prototype.releasePointerCapture = () => {}
    }
    if (!Element.prototype.setPointerCapture) {
      Element.prototype.setPointerCapture = () => {}
    }
    if (!Element.prototype.scrollIntoView) {
      Element.prototype.scrollIntoView = vi.fn()
    }
  }
  if (typeof document !== 'undefined' && !document.elementFromPoint) {
    document.elementFromPoint = () => null
  }
}

export async function* createAsyncStream<T>(
  items: T[],
  options: { errorAfter?: Error; waitForAbort?: AbortSignal } = {},
): AsyncGenerator<T> {
  for (const item of items) {
    yield item
  }
  if (options.errorAfter) {
    throw options.errorAfter
  }
  if (options.waitForAbort) {
    await new Promise<void>((resolve) => {
      if (options.waitForAbort?.aborted) {
        resolve()
        return
      }
      options.waitForAbort?.addEventListener('abort', () => resolve(), { once: true })
    })
  }
}
