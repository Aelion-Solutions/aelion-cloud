'use client'

import { useCallback, useEffect, useRef, useState } from 'react'
import { Code, ConnectError, createClient, type Interceptor } from '@connectrpc/connect'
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
  type LogEntry,
  ConsoleLineType,
  ServerStatus as ServerStatusEnum,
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
  type DetectedHardware as ProtoDetectedHardware,
} from '@aelion/shared'
import {
  type JobStatus,
  type ServerStatus,
  type NodeLiveStatus,
} from '@aelion/shared'
import { config } from '@/config'
import { stripAnsi } from '@/lib/ansi'
import { SharedStream, type SharedStreamSession } from '@/lib/shared-stream'
import { useStreamsPaused } from '@/lib/tab-streams'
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
  id?: string
  type: 'info' | 'error' | 'warn' | 'command' | 'system'
  content: string
  timestamp: string
}

let consoleMessageSeq = 0
function nextConsoleMessageId(): string {
  consoleMessageSeq += 1
  return `console-${consoleMessageSeq}`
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
  mspt?: number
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
  onNodeHardware?: (hardware?: ProtoDetectedHardware) => void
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

const CONSOLE_ERROR_TOKEN = /\b(?:ERROR|FATAL|SEVERE)\b/i
const CONSOLE_WARN_TOKEN = /\bWARN(?:ING)?\b/i
const CONSOLE_INFO_TOKEN = /\b(?:INFO|DEBUG|TRACE|FINE|FINER|FINEST)\b/i
const CONSOLE_ERROR_DELIMITED = /\b(?:ERROR|FATAL|SEVERE)\b\s*[:\]/]/i
const CONSOLE_WARN_DELIMITED = /\bWARN(?:ING)?\b\s*[:\]/]/i
const CONSOLE_INFO_DELIMITED = /\b(?:INFO|DEBUG|TRACE)\b\s*[:\]/]/i
const LEADING_INFO_DELIMITED = /^\s*(?:INFO|DEBUG|TRACE|FINE|FINER|FINEST)\b\s*[:/]/i

function hasBracketedToken(text: string, tokenPattern: RegExp): boolean {
  let openIdx = text.indexOf('[')
  while (openIdx !== -1) {
    const closeIdx = text.indexOf(']', openIdx + 1)
    if (closeIdx === -1) return false
    if (tokenPattern.test(text.slice(openIdx + 1, closeIdx))) {
      return true
    }
    openIdx = text.indexOf('[', closeIdx + 1)
  }
  return false
}

/**
 * Extract the leading bracketed log header span (e.g. `[12:00:00 INFO]` or
 * `[12:00:00] [Server thread/INFO]`) in strict O(n) linear time so message-body
 * words like `Error:` or `Warning:` inside an `[INFO]` line cannot override the header level.
 */
function extractLeadingBracketHeader(plain: string): string {
  let cursor = 0
  const len = plain.length
  while (cursor < len && (plain[cursor] === ' ' || plain[cursor] === '\t')) {
    cursor += 1
  }
  const start = cursor
  let end = start

  while (cursor < len && plain[cursor] === '[') {
    const closeIdx = plain.indexOf(']', cursor + 1)
    if (closeIdx === -1) break
    end = closeIdx + 1
    cursor = end
    while (cursor < len && (plain[cursor] === ' ' || plain[cursor] === '\t')) {
      cursor += 1
    }
  }

  return plain.slice(start, end)
}

export function inferConsoleLogLevel(content: string): 'error' | 'warn' | 'info' {
  const plain = stripAnsi(content)
  const leadingHeader = extractLeadingBracketHeader(plain)
  if (leadingHeader) {
    if (hasBracketedToken(leadingHeader, CONSOLE_ERROR_TOKEN)) return 'error'
    if (hasBracketedToken(leadingHeader, CONSOLE_WARN_TOKEN)) return 'warn'
    if (hasBracketedToken(leadingHeader, CONSOLE_INFO_TOKEN)) return 'info'
  }
  if (LEADING_INFO_DELIMITED.test(plain)) {
    return 'info'
  }
  if (hasBracketedToken(plain, CONSOLE_ERROR_TOKEN) || CONSOLE_ERROR_DELIMITED.test(plain)) {
    return 'error'
  }
  if (hasBracketedToken(plain, CONSOLE_WARN_TOKEN) || CONSOLE_WARN_DELIMITED.test(plain)) {
    return 'warn'
  }
  return 'info'
}

/**
 * Pure linear detector for Java/JVM stack-trace continuation or header lines
 * (`at ...`, `Caused by: ...`, `Suppressed: ...`, `... N more`, or qualified
 * exception/error class names like `java.lang.NoSuchFieldError: ...`).
 */
function isJavaStackTraceLine(plain: string): boolean {
  const trimmed = plain.trim()
  if (!trimmed) return false
  if (
    trimmed.startsWith('at ') ||
    trimmed.startsWith('Caused by:') ||
    trimmed.startsWith('Suppressed:')
  ) {
    return true
  }
  if (trimmed.startsWith('... ') && trimmed.endsWith(' more')) {
    return true
  }
  const colonIdx = trimmed.indexOf(':')
  const spaceIdx = trimmed.indexOf(' ')
  let tokenEnd = trimmed.length
  if (colonIdx !== -1 && colonIdx < tokenEnd) tokenEnd = colonIdx
  if (spaceIdx !== -1 && spaceIdx < tokenEnd) tokenEnd = spaceIdx
  const head = trimmed.slice(0, tokenEnd)
  if (!head.includes('.')) return false
  return (
    head.endsWith('Exception') ||
    head.endsWith('Error') ||
    head.endsWith('Throwable')
  )
}

function hasExplicitInfoHeader(plain: string): boolean {
  const leadingHeader = extractLeadingBracketHeader(plain)
  if (leadingHeader && hasBracketedToken(leadingHeader, CONSOLE_INFO_TOKEN)) {
    return true
  }
  return LEADING_INFO_DELIMITED.test(plain) || CONSOLE_INFO_DELIMITED.test(plain)
}

function isIndentedLine(plain: string): boolean {
  return plain.length > 0 && (plain[0] === ' ' || plain[0] === '\t')
}

export interface ClassifiedConsoleLine<T extends ConsoleMessage = ConsoleMessage> {
  message: T
  effectiveLevel: ConsoleMessage['type']
}

/**
 * Statefully classifies console log lines so multi-line WARN paragraphs and
 * Java ERROR stack traces (lines without an explicit `[LEVEL]` prefix) inherit
 * their parent line's `warn`/`error` level instead of resetting to `info`.
 * Blank lines clear continuation state, and `error` continuation only applies
 * to indented or stack-trace lines so unrelated stdout never leaks red.
 *
 * Pass `keySelector` (e.g. `(m) => m.serverId`) for interleaved multi-server
 * streams so continuation state stays isolated per server.
 */
export function classifyLogLines<T extends ConsoleMessage>(
  messages: readonly T[],
  keySelector?: (message: T) => string,
): ClassifiedConsoleLine<T>[] {
  const continuationByKey = new Map<string, 'warn' | 'error'>()
  const out: ClassifiedConsoleLine<T>[] = new Array(messages.length)

  for (let i = 0; i < messages.length; i += 1) {
    const msg = messages[i]!
    const key = keySelector ? keySelector(msg) : ''
    let effectiveLevel: ConsoleMessage['type'] = msg.type

    if (msg.type === 'command' || msg.type === 'system') {
      continuationByKey.delete(key)
    } else if (msg.type === 'error' || msg.type === 'warn') {
      continuationByKey.set(key, msg.type)
    } else {
      const plain = stripAnsi(msg.content)
      if (plain.trim() === '') {
        effectiveLevel = 'info'
        continuationByKey.delete(key)
      } else {
        const explicit = inferConsoleLogLevel(plain)
        if (explicit === 'error' || explicit === 'warn') {
          effectiveLevel = explicit
          continuationByKey.set(key, explicit)
        } else if (hasExplicitInfoHeader(plain)) {
          effectiveLevel = 'info'
          continuationByKey.delete(key)
        } else {
          const active = continuationByKey.get(key)
          if (active === 'error') {
            if (isJavaStackTraceLine(plain) || isIndentedLine(plain)) {
              effectiveLevel = 'error'
            } else {
              effectiveLevel = 'info'
              continuationByKey.delete(key)
            }
          } else if (active === 'warn') {
            effectiveLevel = 'warn'
          } else if (isJavaStackTraceLine(plain)) {
            effectiveLevel = 'error'
            continuationByKey.set(key, 'error')
          } else {
            effectiveLevel = 'info'
          }
        }
      }
    }

    out[i] = { message: msg, effectiveLevel }
  }

  return out
}

function consoleLineMessageType(type: ConsoleLineType, content: string): ConsoleMessage['type'] {
  switch (type) {
    case ConsoleLineType.CONSOLE_LINE_STDERR: return 'error'
    case ConsoleLineType.CONSOLE_LINE_SYSTEM: return 'system'
    case ConsoleLineType.CONSOLE_LINE_COMMAND: return 'command'
    default: return inferConsoleLogLevel(content)
  }
}

function consoleLineToMessage(line: ConsoleLine): ConsoleMessage {
  return {
    id: nextConsoleMessageId(),
    type: consoleLineMessageType(line.type, line.content),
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
      callbacks.onNodeHardware?.(panelEvent.value)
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

async function shouldStopOnStreamAuthError(error: unknown, signal: AbortSignal): Promise<boolean> {
  if (!(error instanceof ConnectError)) {
    return false
  }
  if (error.code === Code.PermissionDenied) {
    return true
  }
  if (error.code === Code.Unauthenticated) {
    if (signal.aborted) return true
    const refreshed = await useAuthStore.getState().refreshAccessToken()
    // Keep reconnecting while the panel is only holding back the refresh
    return !refreshed && !useAuthStore.getState().refreshDeferred
  }
  return false
}

export type StreamConnectionStatus = 'connected' | 'reconnecting' | 'disconnected'

export interface StreamControl {
  status: StreamConnectionStatus
  reconnect: () => void
}

async function runReconnectingStream(params: {
  signal: AbortSignal
  consume: (markHealthy: () => void) => Promise<void>
  onStatusChange: (status: StreamConnectionStatus) => void
  onError: (error: unknown) => void
  debugLabel: string
}): Promise<void> {
  const { signal, consume, onStatusChange, onError, debugLabel } = params
  let backoffMs = 500
  while (!signal.aborted) {
    try {
      await consume(() => {
        backoffMs = 500
      })
      if (signal.aborted) break
      // Stream ended cleanly (proxy idle timeout / panel restart) - reconnect.
      onStatusChange('reconnecting')
    } catch (error) {
      if (signal.aborted) break
      onError(error)
      if (config.dev.debug) {
        console.error(debugLabel, error)
      }
      if (await shouldStopOnStreamAuthError(error, signal)) {
        onStatusChange('disconnected')
        break
      }
      onStatusChange('reconnecting')
    }

    try {
      await delay(backoffMs, signal)
    } catch {
      break
    }
    backoffMs = Math.min(backoffMs * 2, 10_000)
  }
}

type PanelSubscriptionFilter = Pick<
  PanelSubscribeRequest,
  'serverIds' | 'nodeIds' | 'includeJobs' | 'includeAllJobs'
>

interface PanelSubscriber {
  filter: PanelSubscriptionFilter
  callbacks: () => PanelSubscriptionCallbacks
}

const hasEntityFilter = (filter: PanelSubscriptionFilter) =>
  filter.serverIds.length > 0 || filter.nodeIds.length > 0

function mergePanelFilters(subscribers: readonly PanelSubscriber[]): PanelSubscriptionFilter {
  const filters = subscribers.map((subscriber) => subscriber.filter)
  const filtered = filters.every(hasEntityFilter)
  return {
    serverIds: filtered ? [...new Set(filters.flatMap((filter) => filter.serverIds))] : [],
    nodeIds: filtered ? [...new Set(filters.flatMap((filter) => filter.nodeIds))] : [],
    includeJobs: filters.some((filter) => filter.includeJobs),
    includeAllJobs: filters.some((filter) => filter.includeAllJobs),
  }
}

function panelFilterCovers(open: PanelSubscriptionFilter, wanted: PanelSubscriptionFilter): boolean {
  if (wanted.includeJobs && !open.includeJobs) return false
  if (wanted.includeAllJobs && !open.includeAllJobs) return false
  if (!hasEntityFilter(open)) return true
  return (
    hasEntityFilter(wanted) &&
    wanted.serverIds.every((id) => open.serverIds.includes(id)) &&
    wanted.nodeIds.every((id) => open.nodeIds.includes(id))
  )
}

/** Applies a subscriber's own filter the way the panel does for a dedicated stream. */
function matchesPanelFilter(event: PanelEvent, filter: PanelSubscriptionFilter): boolean {
  const panelEvent = event.event
  if (panelEvent.case === 'jobUpdated') {
    if (!filter.includeJobs) return false
    return filter.includeAllJobs || panelEvent.value.createdBy === useAuthStore.getState().user?.id
  }
  if (!hasEntityFilter(filter)) return true
  switch (panelEvent.case) {
    case 'serverStatusChanged':
    case 'serverStats':
      return filter.serverIds.includes(panelEvent.value.serverId)
    case 'serverCreated':
    case 'serverUpdated':
      return filter.serverIds.includes(panelEvent.value.id)
    case 'serverDeleted':
      return filter.serverIds.includes(panelEvent.value)
    case 'nodeStatusChanged':
    case 'nodeHeartbeat':
    case 'nodeRegistered':
    case 'nodeLocked':
      return filter.nodeIds.includes(panelEvent.value.nodeId)
    case 'nodeUpdated':
      return filter.nodeIds.includes(panelEvent.value.id)
    case 'nodeConnected':
    case 'nodeDisconnected':
      return filter.nodeIds.includes(panelEvent.value)
    case 'nodeHardware':
      return false
    default:
      return true
  }
}

function deliverPanelEvent(subscriber: PanelSubscriber, event: PanelEvent): void {
  try {
    demuxPanelEvent(event, subscriber.callbacks())
  } catch (error) {
    // Never let a single bad handler kill the panel stream (jobs + live status).
    if (config.dev.debug) {
      console.error('Panel event handler error:', error)
    }
    subscriber.callbacks().onError?.(error)
  }
}

let panelConnected = false
/** The panel forgets a server's stats once it reaches one of these. */
const TERMINAL_STATUSES = new Set<number>([
  ServerStatusEnum.STOPPED,
  ServerStatusEnum.CRASHED,
  ServerStatusEnum.ERROR,
])
/** Latest stats per server, for subscribers that join while the stream is open. */
const latestServerStats = new Map<string, PanelEvent>()

function resetPanelState(): void {
  panelConnected = false
  latestServerStats.clear()
}

const panelStream = new SharedStream<PanelSubscriber, PanelSubscriptionFilter>({
  buildRequest: mergePanelFilters,
  serves: (open, joined) => panelFilterCovers(open, joined.filter),
  run: runPanelStream,
  onJoin: (subscriber) => {
    if (!panelConnected) return
    subscriber.callbacks().onConnect?.()
    for (const event of latestServerStats.values()) {
      if (matchesPanelFilter(event, subscriber.filter)) deliverPanelEvent(subscriber, event)
    }
  },
})

async function runPanelStream({
  request,
  signal,
}: SharedStreamSession<PanelSubscriptionFilter>): Promise<void> {
  // Without other subscribers the panel has already applied the exact filter.
  const alreadyFiltered = (filter: PanelSubscriptionFilter) =>
    panelFilterCovers(filter, request) && panelFilterCovers(request, filter)

  let { includeJobs } = request

  const consume = async (markHealthy: () => void) => {
    resetPanelState()
    const markConnected = () => {
      if (panelConnected || signal.aborted) return
      panelConnected = true
      markHealthy()
      for (const subscriber of panelStream.current()) subscriber.callbacks().onConnect?.()
    }

    const stream = panelClient.subscribe(
      create(PanelSubscribeRequestSchema, { ...request, includeJobs }),
      { signal, onHeader: markConnected },
    )

    for await (const event of stream) {
      if (signal.aborted) break
      markConnected()
      const panelEvent = event.event
      if (panelEvent.case === 'serverStats') {
        latestServerStats.set(panelEvent.value.serverId, event)
      } else if (panelEvent.case === 'serverDeleted') {
        latestServerStats.delete(panelEvent.value)
      } else if (
        panelEvent.case === 'serverStatusChanged' &&
        TERMINAL_STATUSES.has(panelEvent.value.status)
      ) {
        latestServerStats.delete(panelEvent.value.serverId)
      }
      for (const subscriber of panelStream.current()) {
        if (alreadyFiltered(subscriber.filter) || matchesPanelFilter(event, subscriber.filter)) {
          deliverPanelEvent(subscriber, event)
        }
      }
    }
  }

  await runReconnectingStream({
    signal,
    consume: async (markHealthy) => {
      try {
        await consume(markHealthy)
      } catch (error) {
        // Losing jobs.read must not take the live server and node status down with it.
        const denied = error instanceof ConnectError && error.code === Code.PermissionDenied
        if (!denied || !includeJobs) throw error
        includeJobs = false
      }
    },
    onStatusChange: () => {
      if (!signal.aborted) resetPanelState()
    },
    onError: (error) => {
      for (const subscriber of panelStream.current()) subscriber.callbacks().onError?.(error)
    },
    debugLabel: 'Panel subscription error:',
  })
}

/** Subscribes to live panel events over the one panel stream this tab keeps open. */
export function usePanelSubscription(
  options: PanelSubscriptionOptions,
  callbacks: PanelSubscriptionCallbacks,
): void {
  const callbacksRef = useRef(callbacks)
  useEffect(() => {
    callbacksRef.current = callbacks
  })

  const hasToken = useAuthStore((state) => Boolean(state.accessToken))
  const paused = useStreamsPaused()
  const isActive = options.enabled !== false && hasToken && !paused
  const serverIdsKey = (options.serverIds ?? []).join(',')
  const nodeIdsKey = (options.nodeIds ?? []).join(',')
  const includeJobs = options.includeJobs ?? false
  const includeAllJobs = options.includeAllJobs ?? false

  useEffect(() => {
    if (!isActive) return
    return panelStream.add({
      filter: {
        serverIds: serverIdsKey ? serverIdsKey.split(',') : [],
        nodeIds: nodeIdsKey ? nodeIdsKey.split(',') : [],
        includeJobs,
        includeAllJobs,
      },
      callbacks: () => callbacksRef.current,
    })
  }, [isActive, includeJobs, includeAllJobs, serverIdsKey, nodeIdsKey])
}

interface ConsoleSubscriber {
  serverId: string
  callbacks: () => ConsoleStreamCallbacks
  setStatus: (status: StreamConnectionStatus) => void
}

const consoleStreams = new SharedStream<ConsoleSubscriber, string[]>({
  buildRequest: (subscribers) => [...new Set(subscribers.map((subscriber) => subscriber.serverId))],
  // The panel sends a console's history only when the stream opens.
  serves: () => false,
  run: runConsoleStream,
})

async function runConsoleStream({
  request: serverIds,
  signal,
}: SharedStreamSession<string[]>): Promise<void> {
  const setStatus = (status: StreamConnectionStatus) => {
    for (const subscriber of consoleStreams.current()) subscriber.setStatus(status)
  }

  const consume = async (markHealthy: () => void) => {
    let connected = false
    const markConnected = () => {
      if (connected || signal.aborted) return
      connected = true
      markHealthy()
      setStatus('connected')
      for (const subscriber of consoleStreams.current()) subscriber.callbacks().onConnect?.()
    }

    const stream = panelClient.openConsole(
      create(
        ConsoleOpenRequestSchema,
        serverIds.length === 1 ? { serverId: serverIds[0] } : { serverIds },
      ),
      { signal, onHeader: markConnected },
    )

    for await (const event of stream) {
      if (signal.aborted) break
      markConnected()

      const consoleEvent = event.event
      const serverId =
        serverIds.length === 1
          ? serverIds[0]
          : consoleEvent.case === 'line'
            ? consoleEvent.value.serverId
            : event.serverId
      for (const subscriber of consoleStreams.current()) {
        if (subscriber.serverId !== serverId) continue
        const callbacks = subscriber.callbacks()
        switch (consoleEvent.case) {
          case 'line':
            callbacks.onOutput?.(consoleLineToMessage(consoleEvent.value))
            break
          case 'history':
            callbacks.onHistory?.(consoleEvent.value.lines.map(consoleLineToMessage))
            break
          case 'error':
            callbacks.onError?.(consoleEvent.value)
            break
          default:
            break
        }
      }
    }
  }

  await runReconnectingStream({
    signal,
    consume,
    onStatusChange: setStatus,
    onError: (error) => {
      for (const subscriber of consoleStreams.current()) subscriber.callbacks().onError?.(error)
    },
    debugLabel: 'Console stream error:',
  })
}

export interface ConsoleStreamCallbacks {
  onConnect?: () => void
  onOutput?: (message: ConsoleMessage) => void
  onHistory?: (messages: ConsoleMessage[]) => void
  onError?: (error: unknown) => void
  onStatusChange?: (status: StreamConnectionStatus) => void
}

/** Streams one server's console; all consoles of a tab share a single stream. */
export function useConsoleStream(
  serverId: string,
  callbacks: ConsoleStreamCallbacks,
  enabled = true,
): StreamControl {
  const callbacksRef = useRef(callbacks)
  useEffect(() => {
    callbacksRef.current = callbacks
  })

  const hasToken = useAuthStore((state) => Boolean(state.accessToken))
  const paused = useStreamsPaused()
  const isActive = Boolean(enabled && serverId && hasToken && !paused)
  const [status, setStatus] = useState<StreamConnectionStatus>('disconnected')
  const statusRef = useRef<StreamConnectionStatus>('disconnected')
  const [reconnectNonce, setReconnectNonce] = useState(0)

  const updateStatus = useCallback((next: StreamConnectionStatus) => {
    statusRef.current = next
    setStatus(next)
    callbacksRef.current.onStatusChange?.(next)
  }, [])

  const reconnect = useCallback(() => {
    setReconnectNonce((n) => n + 1)
  }, [])

  useEffect(() => {
    if (!isActive) return

    const onVisibilityChange = () => {
      if (document.visibilityState === 'visible' && statusRef.current !== 'connected') {
        reconnect()
      }
    }
    document.addEventListener('visibilitychange', onVisibilityChange)
    return () => {
      document.removeEventListener('visibilitychange', onVisibilityChange)
    }
  }, [isActive, reconnect])

  useEffect(() => {
    if (!isActive) return

    const leave = consoleStreams.add({
      serverId,
      callbacks: () => callbacksRef.current,
      setStatus: updateStatus,
    })

    return () => {
      statusRef.current = 'disconnected'
      leave()
    }
  }, [serverId, isActive, reconnectNonce, updateStatus])

  return {
    status: isActive ? status : 'disconnected',
    reconnect,
  }
}

export interface LogsSubscriptionCallbacks {
  onLog?: (log: ReturnType<typeof logEntryToSystemLog>) => void
  onError?: (error: unknown) => void
  onConnect?: () => void
  onStatusChange?: (status: StreamConnectionStatus) => void
}

export function useLogsSubscription(
  callbacks: LogsSubscriptionCallbacks | ((log: ReturnType<typeof logEntryToSystemLog>) => void),
  enabled = true,
): StreamControl {
  const callbacksRef = useRef<LogsSubscriptionCallbacks>(
    typeof callbacks === 'function' ? { onLog: callbacks } : callbacks,
  )
  useEffect(() => {
    callbacksRef.current = typeof callbacks === 'function' ? { onLog: callbacks } : callbacks
  })

  const hasToken = useAuthStore((state) => Boolean(state.accessToken))
  const paused = useStreamsPaused()
  const isActive = Boolean(enabled && hasToken && !paused)
  const [status, setStatus] = useState<StreamConnectionStatus>('disconnected')
  const statusRef = useRef<StreamConnectionStatus>('disconnected')
  const [reconnectNonce, setReconnectNonce] = useState(0)

  const updateStatus = useCallback((next: StreamConnectionStatus) => {
    statusRef.current = next
    setStatus(next)
    callbacksRef.current.onStatusChange?.(next)
  }, [])

  const reconnect = useCallback(() => {
    setReconnectNonce((n) => n + 1)
  }, [])

  useEffect(() => {
    if (!isActive) return

    const onVisibilityChange = () => {
      if (document.visibilityState === 'visible' && statusRef.current !== 'connected') {
        reconnect()
      }
    }
    document.addEventListener('visibilitychange', onVisibilityChange)
    return () => {
      document.removeEventListener('visibilitychange', onVisibilityChange)
    }
  }, [isActive, reconnect])

  useEffect(() => {
    if (!isActive) return

    const abortController = new AbortController()
    trackAbort(abortController)

    const consume = async (markHealthy: () => void) => {
      let connected = false
      const markConnected = () => {
        if (connected || abortController.signal.aborted) return
        connected = true
        markHealthy()
        updateStatus('connected')
        callbacksRef.current.onConnect?.()
      }

      const stream = panelClient.subscribeLogs(
        create(SubscribeLogsRequestSchema, {}),
        {
          signal: abortController.signal,
          onHeader: () => {
            markConnected()
          },
        },
      )

      for await (const entry of stream) {
        if (abortController.signal.aborted) break
        markConnected()
        callbacksRef.current.onLog?.(logEntryToSystemLog(entry as LogEntry))
      }
    }

    void runReconnectingStream({
      signal: abortController.signal,
      consume,
      onStatusChange: updateStatus,
      onError: (error) => callbacksRef.current.onError?.(error),
      debugLabel: 'Logs subscription error:',
    })

    return () => {
      statusRef.current = 'disconnected'
      abortController.abort()
      untrackAbort(abortController)
    }
  }, [isActive, reconnectNonce, updateStatus])

  return {
    status: isActive ? status : 'disconnected',
    reconnect,
  }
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
  panelStream.stop()
  consoleStreams.stop()
  for (const controller of activeAbortControllers) {
    controller.abort()
  }
  activeAbortControllers.clear()
}
