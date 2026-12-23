'use client'

import { useEffect, useRef } from 'react'
import { ConnectError, createClient, type Interceptor } from '@connectrpc/connect'
import { createConnectTransport } from '@connectrpc/connect-web'
import { create } from '@bufbuild/protobuf'
import { timestampDate } from '@bufbuild/protobuf/wkt'
import {
  PanelService,
  PanelSubscribeRequestSchema,
  ConsoleOpenRequestSchema,
  ConsoleCommandSchema,
  SubscribeLogsRequestSchema,
  type PanelEvent,
  type PanelSubscribeRequest,
  type ConsoleLine,
  type ConsoleEvent,
  type LogEntry,
  ConsoleLineType,
  JobType as V2JobType,
  LogLevel as V2LogLevel,
  LogSource as V2LogSource,
  type Job,
  type ActionResult,
  type ServerStats,
  type Server as ProtoServer,
  type ServerGroup as ProtoServerGroup,
  type Node as ProtoNode,
  type NodeHeartbeat as ProtoNodeHeartbeat,
} from '@aelion/shared'
import {
  type JobStatus,
  type ServerStatus,
  type NodeLiveStatus,
} from '@aelion/shared'
import { config } from '@/config'
import { useAuthStore } from '@/stores/auth'

const activeAbortControllers = new Set<AbortController>()

const jwtInterceptor: Interceptor = (next) => async (req) => {
  const token = useAuthStore.getState().accessToken
  if (token) {
    req.header.set('Authorization', `Bearer ${token}`)
  }
  return next(req)
}

function resolveRpcBaseUrl(): string {
  const configured = config.rpcUrl.trim()
  if (typeof window === 'undefined') {
    return configured
  }

  try {
    const resolved = new URL(configured, window.location.origin)
    if (resolved.origin === window.location.origin) {
      return resolved.pathname.replace(/\/$/, '') || '/rpc'
    }
    return resolved.toString().replace(/\/$/, '')
  } catch {
    return '/rpc'
  }
}

const transport = createConnectTransport({
  baseUrl: resolveRpcBaseUrl(),
  interceptors: [jwtInterceptor],
})

export const panelClient = createClient(PanelService, transport)

export interface ConsoleMessage {
  type: 'info' | 'error' | 'warn' | 'command' | 'system'
  content: string
  timestamp: string
}

export interface PanelJobUpdate {
  id: string
  type: string
  status: JobStatus
  progress: number
  error?: string
  result?: unknown
  resourceType?: string
  resourceId?: string
  createdAt: string
  completedAt?: string
  createdBy?: string
}

export interface ServerStatsPoint {
  serverId: string
  cpu: number
  memory: number
  memoryMax: number
  players: number
  uptime: number
  tps?: number
  timestamp: string
}

export interface PanelSubscriptionCallbacks {
  onConnect?: () => void
  onServerStatus?: (data: {
    serverId: string
    status: ServerStatus
    bootDurationMs?: number
  }) => void
  onServerStats?: (stats: ServerStatsPoint) => void
  onServerUpdated?: (server: ProtoServer) => void
  onServerCreated?: (server: ProtoServer) => void
  onServerDeleted?: (serverId: string) => void
  onGroupCreated?: (group: ProtoServerGroup) => void
  onGroupUpdated?: (group: ProtoServerGroup) => void
  onGroupDeleted?: (groupId: string) => void
  onNodeUpdated?: (node: ProtoNode) => void
  onJobUpdated?: (job: PanelJobUpdate) => void
  onNodeStatus?: (data: { nodeId: string; status: NodeLiveStatus }) => void
  onNodeHeartbeat?: (heartbeat: ProtoNodeHeartbeat) => void
  onNodeHardware?: () => void
  onNodeConnected?: (nodeId: string) => void
  onNodeDisconnected?: (nodeId: string) => void
  onNodeRegistered?: (data: { nodeId: string }) => void
  onNodeLocked?: (data: { nodeId: string }) => void
  onError?: (error: unknown) => void
}

export interface PanelSubscriptionOptions {
  serverIds?: string[]
  nodeIds?: string[]
  includeJobs?: boolean
  includeAllJobs?: boolean
  enabled?: boolean
}

function trackAbort(controller: AbortController): void {
  activeAbortControllers.add(controller)
}

function untrackAbort(controller: AbortController): void {
  activeAbortControllers.delete(controller)
}

function consoleLineMessageType(type: ConsoleLineType): ConsoleMessage['type'] {
  switch (type) {
    case ConsoleLineType.CONSOLE_LINE_STDERR: return 'error'
    case ConsoleLineType.CONSOLE_LINE_SYSTEM: return 'system'
    case ConsoleLineType.CONSOLE_LINE_COMMAND: return 'command'
    default: return 'info'
  }
}

function consoleLineToMessage(line: ConsoleLine): ConsoleMessage {
  return {
    type: consoleLineMessageType(line.type),
    content: line.content,
    timestamp: line.timestamp ? timestampDate(line.timestamp).toISOString() : new Date().toISOString(),
  }
}

function v2JobTypeToString(type: V2JobType): string {
  switch (type) {
    case V2JobType.SERVER_START: return 'server.start'
    case V2JobType.SERVER_STOP: return 'server.stop'
    case V2JobType.SERVER_RESTART: return 'server.restart'
    case V2JobType.SERVER_BACKUP: return 'server.backup'
    case V2JobType.SERVER_RESTORE: return 'server.restore'
    case V2JobType.SERVER_DEPLOY: return 'server.deploy'
    case V2JobType.NODE_SYNC: return 'node.sync'
    case V2JobType.NODE_CLEANUP: return 'node.cleanup'
    case V2JobType.SYSTEM_BACKUP: return 'system.backup'
    case V2JobType.SYSTEM_CLEANUP: return 'system.cleanup'
    case V2JobType.TEMPLATE_SYNC: return 'template.sync'
    case V2JobType.TEMPLATE_DEPLOY: return 'template.deploy'
    case V2JobType.GROUP_TEMPLATE_ROLLOUT: return 'group.template_rollout'
    case V2JobType.PLUGIN_PREFETCH: return 'plugin.prefetch'
    default: return 'unknown'
  }
}

function v2LogSourceToString(source: V2LogSource): string {
  switch (source) {
    case V2LogSource.BACKEND: return 'backend'
    case V2LogSource.DAEMON: return 'daemon'
    case V2LogSource.DATABASE: return 'database'
    case V2LogSource.API: return 'api'
    case V2LogSource.RPC: return 'rpc'
    case V2LogSource.CLIENT: return 'client'
    case V2LogSource.NODE: return 'node'
    case V2LogSource.SERVER: return 'server'
    case V2LogSource.JOBS: return 'jobs'
    case V2LogSource.SYSTEM: return 'system'
    default: return 'system'
  }
}

function v2LogLevelToString(level: V2LogLevel): string {
  switch (level) {
    case V2LogLevel.DEBUG: return 'debug'
    case V2LogLevel.INFO: return 'info'
    case V2LogLevel.WARN: return 'warn'
    case V2LogLevel.ERROR: return 'error'
    case V2LogLevel.FATAL: return 'fatal'
    default: return 'info'
  }
}

function parseJobResult(result: string | undefined): unknown {
  if (!result) return undefined
  try {
    return JSON.parse(result) as unknown
  } catch {
    return result
  }
}

export function protoJobToPanelJob(job: Job): PanelJobUpdate {
  return {
    id: job.id,
    type: v2JobTypeToString(job.type),
    status: job.status as unknown as JobStatus,
    progress: job.progress,
    error: job.error,
    result: parseJobResult(job.result),
    resourceType: job.resourceType,
    resourceId: job.resourceId,
    createdAt: job.createdAt ? timestampDate(job.createdAt).toISOString() : new Date().toISOString(),
    completedAt: job.completedAt ? timestampDate(job.completedAt).toISOString() : undefined,
    createdBy: job.createdBy,
  }
}

export function logEntryToSystemLog(entry: LogEntry): {
  id: string
  source: string
  level: string
  message: string
  context?: Record<string, unknown>
  stackTrace?: string
  nodeId?: string
  serverId?: string
  userId?: string
  timestamp: string
} {
  let context: Record<string, unknown> | undefined
  if (entry.context) {
    try {
      context = JSON.parse(entry.context) as Record<string, unknown>
    } catch {
      context = { raw: entry.context }
    }
  }

  return {
    id: entry.id,
    source: v2LogSourceToString(entry.source),
    level: v2LogLevelToString(entry.level),
    message: entry.message,
    context,
    stackTrace: entry.stackTrace,
    nodeId: entry.nodeId,
    serverId: entry.serverId,
    userId: entry.userId,
    timestamp: entry.timestamp ? timestampDate(entry.timestamp).toISOString() : new Date().toISOString(),
  }
}

export function serverStatsToPoint(stats: ServerStats): ServerStatsPoint {
  return {
    serverId: stats.serverId,
    cpu: stats.cpu,
    memory: stats.memory,
    memoryMax: stats.memoryMax,
    players: stats.players,
    uptime: stats.uptime,
    tps: stats.tps,
    timestamp: stats.timestamp ? timestampDate(stats.timestamp).toISOString() : new Date().toISOString(),
  }
}

function demuxPanelEvent(event: PanelEvent, callbacks: PanelSubscriptionCallbacks): void {
  const panelEvent = event.event
  switch (panelEvent.case) {
    case 'serverStatusChanged': {
      const bootRaw = panelEvent.value.bootDurationMs
      const bootDurationMs =
        typeof bootRaw === 'bigint'
          ? Number(bootRaw)
          : typeof bootRaw === 'number'
            ? bootRaw
            : undefined
      callbacks.onServerStatus?.({
        serverId: panelEvent.value.serverId,
        status: panelEvent.value.status as unknown as ServerStatus,
        bootDurationMs:
          typeof bootDurationMs === 'number' && Number.isFinite(bootDurationMs)
            ? bootDurationMs
            : undefined,
      })
      break
    }
    case 'serverStats':
      callbacks.onServerStats?.(serverStatsToPoint(panelEvent.value))
      break
    case 'serverUpdated':
      callbacks.onServerUpdated?.(panelEvent.value)
      break
    case 'serverCreated':
      callbacks.onServerCreated?.(panelEvent.value)
      break
    case 'serverDeleted':
      callbacks.onServerDeleted?.(panelEvent.value)
      break
    case 'groupCreated':
      callbacks.onGroupCreated?.(panelEvent.value)
      break
    case 'groupUpdated':
      callbacks.onGroupUpdated?.(panelEvent.value)
      break
    case 'groupDeleted':
      callbacks.onGroupDeleted?.(panelEvent.value)
      break
    case 'nodeUpdated':
      callbacks.onNodeUpdated?.(panelEvent.value)
      break
    case 'jobUpdated':
      callbacks.onJobUpdated?.(protoJobToPanelJob(panelEvent.value))
      break
    case 'nodeStatusChanged':
      callbacks.onNodeStatus?.({ nodeId: panelEvent.value.nodeId, status: panelEvent.value.status })
      break
    case 'nodeHeartbeat':
      callbacks.onNodeHeartbeat?.(panelEvent.value)
      break
    case 'nodeHardware':
      callbacks.onNodeHardware?.()
      break
    case 'nodeConnected':
      callbacks.onNodeConnected?.(panelEvent.value)
      break
    case 'nodeDisconnected':
      callbacks.onNodeDisconnected?.(panelEvent.value)
      break
    case 'nodeRegistered':
      callbacks.onNodeRegistered?.({ nodeId: panelEvent.value.nodeId })
      break
    case 'nodeLocked':
      callbacks.onNodeLocked?.({ nodeId: panelEvent.value.nodeId })
      break
    case 'error':
      callbacks.onError?.(panelEvent.value)
      break
    default:
      break
  }
}

async function consumePanelStream(
  request: PanelSubscribeRequest,
  getCallbacks: () => PanelSubscriptionCallbacks,
  signal: AbortSignal,
): Promise<void> {
  const stream = panelClient.subscribe(request, { signal })

  getCallbacks().onConnect?.()

  for await (const event of stream) {
    if (signal.aborted) break
    try {
      demuxPanelEvent(event as PanelEvent, getCallbacks())
    } catch (error) {
      // Never let a single bad handler kill the panel stream (jobs + live status).
      if (config.dev.debug) {
        console.error('Panel event handler error:', error)
      }
      getCallbacks().onError?.(error)
    }
  }
}

function delay(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) {
      reject(new DOMException('Aborted', 'AbortError'))
      return
    }
    const timer = setTimeout(resolve, ms)
    const onAbort = () => {
      clearTimeout(timer)
      reject(new DOMException('Aborted', 'AbortError'))
    }
    signal.addEventListener('abort', onAbort, { once: true })
  })
}

export function usePanelSubscription(
  options: PanelSubscriptionOptions,
  callbacks: PanelSubscriptionCallbacks,
): void {
  const callbacksRef = useRef(callbacks)
  useEffect(() => {
    callbacksRef.current = callbacks
  })

  const serverIdsKey = (options.serverIds ?? []).join(',')
  const nodeIdsKey = (options.nodeIds ?? []).join(',')

  useEffect(() => {
    if (options.enabled === false) return

    const token = useAuthStore.getState().accessToken
    if (!token) return

    const abortController = new AbortController()
    trackAbort(abortController)

    const request = create(PanelSubscribeRequestSchema, {
      serverIds: options.serverIds ?? [],
      nodeIds: options.nodeIds ?? [],
      includeJobs: options.includeJobs ?? false,
      includeAllJobs: options.includeAllJobs ?? false,
    })

    const run = async () => {
      let backoffMs = 500
      while (!abortController.signal.aborted) {
        try {
          await consumePanelStream(
            request as PanelSubscribeRequest,
            () => callbacksRef.current,
            abortController.signal,
          )
          if (abortController.signal.aborted) break
          // Stream ended (proxy idle timeout / server restart) - reconnect.
        } catch (error) {
          if (abortController.signal.aborted) break
          callbacksRef.current.onError?.(error)
          if (config.dev.debug) {
            console.error('Panel subscription error:', error)
          }
        }

        try {
          await delay(backoffMs, abortController.signal)
        } catch {
          break
        }
        backoffMs = Math.min(backoffMs * 2, 10_000)
      }
    }

    void run()

    return () => {
      abortController.abort()
      untrackAbort(abortController)
    }
  }, [
    options.enabled,
    options.includeJobs,
    options.includeAllJobs,
    serverIdsKey,
    nodeIdsKey,
  ])
}

export interface ConsoleStreamCallbacks {
  onOutput?: (message: ConsoleMessage) => void
  onHistory?: (messages: ConsoleMessage[]) => void
  onError?: (error: unknown) => void
}

export function useConsoleStream(
  serverId: string,
  callbacks: ConsoleStreamCallbacks,
  enabled = true,
): void {
  const callbacksRef = useRef(callbacks)
  useEffect(() => {
    callbacksRef.current = callbacks
  })

  useEffect(() => {
    if (!enabled || !serverId) return

    const token = useAuthStore.getState().accessToken
    if (!token) return

    const abortController = new AbortController()
    trackAbort(abortController)

    const run = async () => {
      try {
        const stream = panelClient.openConsole(
          create(ConsoleOpenRequestSchema, { serverId }),
          { signal: abortController.signal },
        )

        for await (const event of stream) {
          if (abortController.signal.aborted) break

          const consoleEvent = (event as ConsoleEvent).event
          switch (consoleEvent.case) {
            case 'line':
              callbacksRef.current.onOutput?.(consoleLineToMessage(consoleEvent.value))
              break
            case 'history':
              callbacksRef.current.onHistory?.(
                consoleEvent.value.lines.map(consoleLineToMessage),
              )
              break
            case 'error':
              callbacksRef.current.onError?.(consoleEvent.value)
              break
            default:
              break
          }
        }
      } catch (error) {
        if (!abortController.signal.aborted) {
          callbacksRef.current.onError?.(error)
          if (config.dev.debug) {
            console.error('Console stream error:', error)
          }
        }
      }
    }

    void run()

    return () => {
      abortController.abort()
      untrackAbort(abortController)
    }
  }, [serverId, enabled])
}

export interface LogsSubscriptionCallbacks {
  onLog?: (log: ReturnType<typeof logEntryToSystemLog>) => void
  onError?: (error: unknown) => void
  onConnect?: () => void
}

export function useLogsSubscription(
  callbacks: LogsSubscriptionCallbacks | ((log: ReturnType<typeof logEntryToSystemLog>) => void),
  enabled = true,
): void {
  const callbacksRef = useRef<LogsSubscriptionCallbacks>(
    typeof callbacks === 'function' ? { onLog: callbacks } : callbacks,
  )
  useEffect(() => {
    callbacksRef.current = typeof callbacks === 'function' ? { onLog: callbacks } : callbacks
  })

  const accessToken = useAuthStore((state) => state.accessToken)

  useEffect(() => {
    if (!enabled || !accessToken) return

    const abortController = new AbortController()
    trackAbort(abortController)

    const run = async () => {
      try {
        const stream = panelClient.subscribeLogs(
          create(SubscribeLogsRequestSchema, {}),
          { signal: abortController.signal },
        )

        callbacksRef.current.onConnect?.()

        for await (const entry of stream) {
          if (abortController.signal.aborted) break
          callbacksRef.current.onLog?.(logEntryToSystemLog(entry as LogEntry))
        }
      } catch (error) {
        if (!abortController.signal.aborted) {
          callbacksRef.current.onError?.(error)
          if (config.dev.debug) {
            console.error('Logs subscription error:', error)
          }
        }
      }
    }

    void run()

    return () => {
      abortController.abort()
      untrackAbort(abortController)
    }
  }, [enabled, accessToken])
}

export async function sendConsoleCommand(serverId: string, command: string): Promise<void> {
  const result = await panelClient.sendConsoleCommand(
    create(ConsoleCommandSchema, { serverId, command }),
  ) as ActionResult

  if (!result.success) {
    throw new ConnectError(result.error || 'Console command failed')
  }
}

export function disconnectRpc(): void {
  for (const controller of activeAbortControllers) {
    controller.abort()
  }
  activeAbortControllers.clear()
}
