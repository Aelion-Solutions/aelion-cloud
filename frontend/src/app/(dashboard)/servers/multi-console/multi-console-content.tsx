'use client'

import { memo, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import Link from 'next/link'
import { useRouter, useSearchParams } from 'next/navigation'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, Server as CloudServer } from '@aelion/shared'
import { ServerStatus } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { formatTime } from '@/lib/format-date'
import { getAnsiSegmentClassName, parseAnsiSegments, stripAnsi } from '@/lib/ansi'
import { classifyLogLines, sendConsoleCommand, usePanelSubscription, type ConsoleMessage } from '@/lib/rpc'
import { config } from '@/config'
import {
  appendTaggedConsoleLine,
  filterFocusedConsoleMessages,
  parseMultiConsoleIds,
  applyServerConsoleHistory,
  type TaggedConsoleMessage,
} from '@/lib/multi-console'
import {
  MULTI_CONSOLE_MAX_SERVERS,
  canBulkConsole,
  capMultiConsoleIds,
} from '@/lib/server-bulk-actions'
import {
  getServerDisplayStatus,
  normalizeServersFromApi,
  type NormalizedServer,
} from '@/lib/server-normalize'
import { patchDashboardServerStatus, removeServerFromList } from '@/lib/dashboard-panel-cache'
import {
  ActionButton,
  EmptyView,
  InlineNotice,
  PageBand,
  SwitchControl,
  Tag,
} from '@/ui'
import { ForbiddenState, getRequestIdFromError, isForbiddenError } from '@/components/forbidden-state'
import { cn } from '@/lib/utils'
import { createDebugHeaders } from '@/lib/debug-request-source'
import { useConsoleCommandHistory } from '@/hooks/use-console-command-history'
import { toast } from 'sonner'
import { copyText } from '@/lib/clipboard'
import {
  ArrowDown,
  ArrowLeft,
  Check,
  Copy,
  Eraser,
  Search,
  Terminal,
  WrapText,
  X,
} from 'lucide-react'
import { ConsoleStreamBridge } from './_components/console-stream-bridge'

const MAX_MERGED_LINES = 2000
const SCROLL_BOTTOM_THRESHOLD_PX = 24

const SERVER_PREFIX_COLORS = [
  'text-[var(--ae-console-info)]',
  'text-[var(--ae-console-ok)]',
  'text-[var(--ae-console-warn)]',
  'text-[var(--ae-accent)]',
  'text-[var(--ae-console-err)]',
]

type StreamState = 'connecting' | 'live' | 'error' | 'missing'

function getBaseLineColorClass(type: ConsoleMessage['type']): string {
  switch (type) {
    case 'error':
      return 'text-[var(--ae-console-err)]'
    case 'warn':
      return 'text-[var(--ae-console-warn)]'
    case 'command':
      return 'text-[var(--ae-console-info)]'
    case 'system':
      return 'text-[var(--ae-console-ok)]'
    default:
      return 'text-[var(--ae-console-text)]'
  }
}

function renderAnsiContent(content: string) {
  const segments = parseAnsiSegments(content)
  if (segments.length === 0) return null
  return segments.map((segment, index) => {
    const className = getAnsiSegmentClassName(segment.style)
    const inlineStyle = segment.style.color ? { color: segment.style.color } : undefined
    return (
      <span key={index} className={className || undefined} style={inlineStyle}>
        {segment.text}
      </span>
    )
  })
}

const MultiConsoleRow = memo(function MultiConsoleRow({
  msg,
  effectiveLevel,
  wrapLines,
  showServerPrefix,
  prefixColorClass,
}: {
  msg: TaggedConsoleMessage
  effectiveLevel: ConsoleMessage['type']
  wrapLines: boolean
  showServerPrefix: boolean
  prefixColorClass?: string
}) {
  return (
    <div
      className={cn(
        `console-output ${effectiveLevel}`,
        wrapLines ? 'whitespace-pre-wrap break-words' : 'whitespace-pre',
      )}
    >
      <span className="mr-2 select-none text-[var(--ae-console-ts)]">
        {formatTime(msg.timestamp, { includeSeconds: true })}
      </span>
      {showServerPrefix && (
        <span className={cn('mr-2 font-medium', prefixColorClass)}>
          [{msg.serverName}]
        </span>
      )}
      <span className={getBaseLineColorClass(effectiveLevel)}>
        {renderAnsiContent(msg.content)}
      </span>
    </div>
  )
})

function notifyMultiConsoleOutcome(
  isFocusedSingleTarget: boolean,
  targets: Array<{ name: string }>,
  failedCount: number,
): void {
  if (failedCount === 0) {
    if (isFocusedSingleTarget && targets[0]) {
      toast.success(`Sent to ${targets[0].name}`)
      return
    }
    toast.success(`Sent to ${targets.length} server${targets.length === 1 ? '' : 's'}`)
    return
  }
  if (failedCount === targets.length) {
    toast.error(
      isFocusedSingleTarget
        ? 'Command failed on focused server'
        : 'Command failed on all selected servers',
    )
    return
  }
  toast.message(`Sent to ${targets.length - failedCount} · failed ${failedCount}`)
}

export function MultiConsoleContent() {
  const router = useRouter()
  const queryClient = useQueryClient()
  const searchParams = useSearchParams()
  const idsParam = searchParams.get('ids')

  const { requestedIds, truncated } = useMemo(() => {
    const capped = capMultiConsoleIds(parseMultiConsoleIds(idsParam))
    return { requestedIds: capped.ids, truncated: capped.truncated }
  }, [idsParam])

  const historyScopeId = useMemo(
    () => `multi:${[...requestedIds].sort((a, b) => a.localeCompare(b)).join(',')}`,
    [requestedIds],
  )
  const commandHistory = useConsoleCommandHistory(historyScopeId)

  const [messages, setMessages] = useState<TaggedConsoleMessage[]>([])
  const [command, setCommand] = useState('')
  const [autoScroll, setAutoScroll] = useState(true)
  const [wrapLines, setWrapLines] = useState(true)
  const [darkConsole, setDarkConsole] = useState(false)
  const [searchQuery, setSearchQuery] = useState('')
  const [focusedServerId, setFocusedServerId] = useState<string | null>(null)
  const [broadcastWhileFocused, setBroadcastWhileFocused] = useState(false)
  const [sending, setSending] = useState(false)
  const [streamStates, setStreamStates] = useState<Record<string, StreamState>>({})
  const seqRef = useRef(0)
  const viewportRef = useRef<HTMLDivElement>(null)
  const programmaticScrollRef = useRef(false)
  const programmaticScrollTopRef = useRef(0)
  const programmaticScrollFrameRef = useRef<number | null>(null)
  const autoScrollRef = useRef(true)
  const truncatedToastShown = useRef(false)

  useEffect(() => {
    return () => {
      if (programmaticScrollFrameRef.current !== null) {
        cancelAnimationFrame(programmaticScrollFrameRef.current)
      }
    }
  }, [])

  useEffect(() => {
    autoScrollRef.current = autoScroll
  }, [autoScroll])

  const { data: servers, isLoading, isError, error } = useQuery({
    queryKey: ['servers'],
    queryFn: async (): Promise<NormalizedServer<CloudServer>[]> => {
      const response = await api.get<ApiResponse<CloudServer[]>>('/api/servers', {
        headers: createDebugHeaders('multi-console-page'),
      })
      return normalizeServersFromApi(response.data.data) as NormalizedServer<CloudServer>[]
    },
    staleTime: Infinity,
  })

  usePanelSubscription(
    { serverIds: requestedIds, enabled: requestedIds.length > 0 },
    {
      onServerStatus: ({ serverId, status }) => {
        patchDashboardServerStatus(queryClient, serverId, status)
      },
      onServerDeleted: (serverId) => {
        queryClient.setQueryData<NormalizedServer<CloudServer>[]>(['servers'], (current) =>
          removeServerFromList(current, serverId),
        )
      },
    },
  )

  const selectedServers = useMemo(() => {
    if (!servers) return []
    const byId = new Map(servers.map((server) => [server.id, server]))
    return requestedIds
      .map((id) => byId.get(id))
      .filter((server): server is NormalizedServer<CloudServer> => Boolean(server))
  }, [servers, requestedIds])

  const missingIds = useMemo(() => {
    if (!servers) return []
    const known = new Set(servers.map((server) => server.id))
    return requestedIds.filter((id) => !known.has(id))
  }, [servers, requestedIds])

  const missingIdsKey = missingIds.join(',')
  const requestedIdsKey = requestedIds.join(',')

  const serverNameById = useMemo(() => {
    const map = new Map<string, string>()
    for (const server of selectedServers) {
      map.set(server.id, server.name)
    }
    for (const id of missingIds) {
      map.set(id, id)
    }
    return map
  }, [selectedServers, missingIds])

  const colorByServerId = useMemo(() => {
    const map = new Map<string, string>()
    requestedIds.forEach((id, index) => {
      map.set(id, SERVER_PREFIX_COLORS[index % SERVER_PREFIX_COLORS.length])
    })
    return map
  }, [requestedIds])

  const runningTargets = useMemo(
    () => selectedServers.filter((server) => canBulkConsole(server)),
    [selectedServers],
  )

  const focusedServer = useMemo(
    () => (focusedServerId ? selectedServers.find((s) => s.id === focusedServerId) ?? null : null),
    [focusedServerId, selectedServers],
  )

  const isFocusedSingleTarget = Boolean(focusedServerId && !broadcastWhileFocused)

  const commandTargets = useMemo(() => {
    if (isFocusedSingleTarget) {
      if (!focusedServer || !canBulkConsole(focusedServer)) return []
      return [focusedServer]
    }
    return runningTargets
  }, [isFocusedSingleTarget, focusedServer, runningTargets])

  useEffect(() => {
    if (truncated > 0 && !truncatedToastShown.current) {
      truncatedToastShown.current = true
      toast.message(
        `Multi Console is limited to ${MULTI_CONSOLE_MAX_SERVERS} servers (${truncated} omitted)`,
      )
    }
  }, [truncated])

  useEffect(() => {
    setMessages([])
    seqRef.current = 0
    setFocusedServerId(null)
    setBroadcastWhileFocused(false)
  }, [requestedIdsKey])

  useEffect(() => {
    const missing = new Set(missingIdsKey ? missingIdsKey.split(',') : [])
    const ids = requestedIdsKey ? requestedIdsKey.split(',') : []
    setStreamStates((prev) => {
      const next: Record<string, StreamState> = {}
      let changed = false
      for (const id of ids) {
        const value: StreamState = missing.has(id)
          ? 'missing'
          : prev[id] === 'live' || prev[id] === 'error'
            ? prev[id]
            : 'connecting'
        next[id] = value
        if (prev[id] !== value) changed = true
      }
      if (!changed && Object.keys(prev).length === ids.length) return prev
      return next
    })
  }, [requestedIdsKey, missingIdsKey])

  useEffect(() => {
    if (!focusedServerId) return
    const ids = requestedIdsKey ? requestedIdsKey.split(',') : []
    const missing = new Set(missingIdsKey ? missingIdsKey.split(',') : [])
    if (!ids.includes(focusedServerId) || missing.has(focusedServerId)) {
      setFocusedServerId(null)
      setBroadcastWhileFocused(false)
    }
  }, [focusedServerId, requestedIdsKey, missingIdsKey])

  const focusedMessages = useMemo(
    () => filterFocusedConsoleMessages(messages, focusedServerId),
    [messages, focusedServerId],
  )

  const classifiedFocusedEntries = useMemo(
    () => classifyLogLines(focusedMessages, (m) => m.serverId),
    [focusedMessages],
  )

  const normalizedQuery = searchQuery.trim().toLowerCase()

  const visibleEntries = useMemo(() => {
    if (!normalizedQuery) return classifiedFocusedEntries
    return classifiedFocusedEntries.filter(({ message: msg }) => {
      const clean = stripAnsi(msg.content).toLowerCase()
      return (
        clean.includes(normalizedQuery) || msg.serverName.toLowerCase().includes(normalizedQuery)
      )
    })
  }, [classifiedFocusedEntries, normalizedQuery])

  const visibleMessages = useMemo(
    () => visibleEntries.map((entry) => entry.message),
    [visibleEntries],
  )

  const scrollToBottom = useCallback(() => {
    const viewport = viewportRef.current
    if (!viewport) return
    programmaticScrollRef.current = true
    viewport.scrollTop = viewport.scrollHeight
    programmaticScrollTopRef.current = viewport.scrollTop
    if (programmaticScrollFrameRef.current !== null) {
      cancelAnimationFrame(programmaticScrollFrameRef.current)
    }
    programmaticScrollFrameRef.current = requestAnimationFrame(() => {
      programmaticScrollRef.current = false
      programmaticScrollFrameRef.current = null
    })
  }, [])

  useEffect(() => {
    if (!autoScroll) return
    scrollToBottom()
  }, [visibleMessages, autoScroll, focusedServerId, scrollToBottom])

  useEffect(() => {
    const viewport = viewportRef.current
    if (!viewport) return

    const handleScroll = () => {
      if (programmaticScrollRef.current) {
        if (Math.abs(viewport.scrollTop - programmaticScrollTopRef.current) <= 1) {
          return
        }
        programmaticScrollRef.current = false
      }
      const distanceFromBottom = viewport.scrollHeight - viewport.scrollTop - viewport.clientHeight
      const atBottom = distanceFromBottom <= SCROLL_BOTTOM_THRESHOLD_PX
      if (!atBottom && autoScrollRef.current) {
        setAutoScroll(false)
      } else if (atBottom && !autoScrollRef.current) {
        setAutoScroll(true)
      }
    }

    viewport.addEventListener('scroll', handleScroll, { passive: true })
    return () => {
      viewport.removeEventListener('scroll', handleScroll)
    }
  }, [requestedIdsKey, isError, isLoading])

  const handleJumpToLatest = useCallback(() => {
    setAutoScroll(true)
    scrollToBottom()
  }, [scrollToBottom])

  const handleCopyVisible = useCallback(async () => {
    if (visibleMessages.length === 0) return
    const text = visibleMessages
      .map((msg) => {
        const time = formatTime(msg.timestamp, { includeSeconds: true })
        const prefix = focusedServerId === null ? ` [${msg.serverName}]` : ''
        return `[${time}]${prefix} ${stripAnsi(msg.content)}`
      })
      .join('\n')
    if (await copyText(text)) {
      toast.success(
        `Copied ${visibleMessages.length} log line${visibleMessages.length === 1 ? '' : 's'}`,
      )
    } else {
      toast.error('Failed to copy logs to clipboard')
    }
  }, [visibleMessages, focusedServerId])

  const handleHistory = useCallback(
    (serverId: string, lines: ConsoleMessage[]) => {
      const serverName = serverNameById.get(serverId) || serverId
      const startSeq = seqRef.current
      seqRef.current += lines.length
      setMessages((prev) =>
        applyServerConsoleHistory(prev, serverId, serverName, lines, startSeq),
      )
      setStreamStates((prev) => ({ ...prev, [serverId]: 'live' }))
    },
    [serverNameById],
  )

  const handleOutput = useCallback(
    (serverId: string, line: ConsoleMessage) => {
      const serverName = serverNameById.get(serverId) || serverId
      const seq = seqRef.current
      seqRef.current += 1
      setMessages((prev) =>
        appendTaggedConsoleLine(prev, serverId, serverName, line, seq, MAX_MERGED_LINES),
      )
      setStreamStates((prev) => ({ ...prev, [serverId]: 'live' }))
    },
    [serverNameById],
  )

  const handleStreamError = useCallback((serverId: string, streamError: unknown) => {
    setStreamStates((prev) => ({ ...prev, [serverId]: 'error' }))
    if (config.dev.debug) {
      console.error(`Multi console stream error (${serverId}):`, streamError)
    }
  }, [])

  const liveCount = Object.values(streamStates).filter((state) => state === 'live').length
  const errorCount = Object.values(streamStates).filter((state) => state === 'error').length
  const notRunningCount = selectedServers.filter(
    (server) => getServerDisplayStatus(server) !== ServerStatus.RUNNING,
  ).length

  const dispatchCommand = async (raw: string) => {
    const commandText = raw.trim()
    if (!commandText || sending) return
    if (commandTargets.length === 0) {
      toast.error(
        isFocusedSingleTarget
          ? 'Focused server is not running'
          : 'No selected servers are running',
      )
      return
    }

    setSending(true)
    commandHistory.push(commandText)
    setCommand('')
    try {
      const results = await Promise.allSettled(
        commandTargets.map(async (server) => {
          await sendConsoleCommand(server.id, commandText)
          return server.name
        }),
      )
      const failed = results.filter((result) => result.status === 'rejected')
      notifyMultiConsoleOutcome(isFocusedSingleTarget, commandTargets, failed.length)
    } finally {
      setSending(false)
    }
  }

  if (isError) {
    if (isForbiddenError(error)) {
      return (
        <div className="space-y-4">
          <PageBand title="Multi Console" description="Run one command on multiple servers" />
          <ForbiddenState
            resource="Servers"
            requestId={getRequestIdFromError(error)}
            description="You don't have permission to view servers."
          />
        </div>
      )
    }
    return (
      <div className="space-y-4">
        <PageBand title="Multi Console" description="Run one command on multiple servers" />
        <EmptyView
          icon={Terminal}
          title="Failed to load servers"
          description={formatError(
            getApiErrorMessage(error, 'Unable to load servers'),
            'Unable to load servers',
          )}
          action={
            <ActionButton type="button" variant="secondary" onClick={() => router.push('/servers')}>
              Back to servers
            </ActionButton>
          }
        />
      </div>
    )
  }

  if (!isLoading && requestedIds.length === 0) {
    return (
      <div className="space-y-4">
        <PageBand title="Multi Console" description="Run one command on multiple servers" />
        <EmptyView
          icon={Terminal}
          title="No servers selected"
          description="Select one or more running servers on the Servers page, then open Multi Console"
          action={
            <ActionButton variant="primary" asChild>
              <Link href="/servers">Go to servers</Link>
            </ActionButton>
          }
        />
      </div>
    )
  }

  const focusedServerName = focusedServerId
    ? serverNameById.get(focusedServerId) || focusedServerId
    : ''

  let commandPlaceholder = 'No running servers selected'
  if (commandTargets.length > 0) {
    if (isFocusedSingleTarget) {
      commandPlaceholder = `Send command to ${focusedServerName}`
    } else {
      commandPlaceholder = `Broadcast command to ${commandTargets.length} server${commandTargets.length === 1 ? '' : 's'}`
    }
  } else if (isFocusedSingleTarget) {
    commandPlaceholder = `${focusedServerName} is not running`
  }

  return (
    <div className="space-y-4">
      {selectedServers.map((server) => (
        <ConsoleStreamBridge
          key={server.id}
          serverId={server.id}
          onHistory={(lines) => handleHistory(server.id, lines)}
          onOutput={(line) => handleOutput(server.id, line)}
          onError={(streamError) => handleStreamError(server.id, streamError)}
        />
      ))}

      <PageBand
        breadcrumbs={[{ label: 'Servers', href: '/servers' }, { label: 'Multi Console' }]}
        title="Multi Console"
        description={`${selectedServers.length} server${selectedServers.length === 1 ? '' : 's'} · ${liveCount} streaming${errorCount ? ` · ${errorCount} errors` : ''}${notRunningCount ? ` · ${notRunningCount} not running` : ''}`}
        actions={
          <ActionButton
            variant="secondary"
            size="sm"
            leadingIcon={<ArrowLeft size={14} strokeWidth={1.5} />}
            asChild
          >
            <Link href="/servers">Back to servers</Link>
          </ActionButton>
        }
      />

      <div className="flex flex-wrap items-center gap-1.5">
        <ActionButton
          type="button"
          size="sm"
          variant={focusedServerId === null ? 'primary' : 'secondary'}
          onClick={() => {
            setFocusedServerId(null)
            setBroadcastWhileFocused(false)
          }}
        >
          Merged
        </ActionButton>
        {requestedIds.map((id) => {
          const name = serverNameById.get(id) || id
          const state = streamStates[id] || 'connecting'
          const missing = state === 'missing'
          return (
            <ActionButton
              key={id}
              type="button"
              size="sm"
              variant={focusedServerId === id ? 'primary' : 'secondary'}
              disabled={missing}
              onClick={() => {
                setFocusedServerId(id)
                setBroadcastWhileFocused(false)
              }}
              title={missing ? 'Server no longer available' : name}
            >
              <span className="font-mono">{name}</span>
              <Tag tone={missing || state === 'error' ? 'fault' : 'neutral'} className="ml-1">
                {missing ? 'gone' : state}
              </Tag>
            </ActionButton>
          )
        })}
      </div>

      <section
        aria-label="Multi-server live console"
        data-slot="console-viewport"
        data-console-theme={darkConsole ? 'dark' : undefined}
        className="flex flex-col overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-console)]"
      >
        {/* Single 36px ConsoleToolbar */}
        <div
          data-slot="console-toolbar"
          className="flex min-h-9 flex-wrap items-center justify-between gap-2 border-b border-[var(--ae-console-border)] bg-[var(--ae-bg-console-header)] px-3 py-1.5"
        >
          <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
            {focusedServerId
              ? `Focused: ${serverNameById.get(focusedServerId) || focusedServerId}`
              : 'Merged console feed'}
          </p>

          <div className="flex flex-wrap items-center gap-1.5">
            {normalizedQuery && (
              <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                {visibleMessages.length} / {focusedMessages.length}
              </span>
            )}
            <div className="relative w-44">
              <Search
                size={13}
                strokeWidth={1.5}
                aria-hidden="true"
                className="pointer-events-none absolute left-2 top-1/2 -translate-y-1/2 text-[var(--ae-text-muted)]"
              />
              <input
                type="search"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder="Filter logs"
                aria-label="Search console logs"
                className="h-7 w-full rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] pl-7 pr-7 font-mono text-[0.75rem] text-[var(--ae-text-primary)] placeholder:text-[var(--ae-text-placeholder)]"
              />
              {searchQuery && (
                <ActionButton
                  type="button"
                  variant="ghost"
                  size="sm"
                  aria-label="Clear log search"
                  className="absolute right-0.5 top-1/2 h-6 w-6 -translate-y-1/2 p-0"
                  onClick={() => setSearchQuery('')}
                >
                  <X size={12} strokeWidth={1.5} aria-hidden="true" />
                </ActionButton>
              )}
            </div>

            <button
              type="button"
              aria-pressed={wrapLines}
              aria-label={wrapLines ? 'Disable line wrap' : 'Enable line wrap'}
              onClick={() => setWrapLines((prev) => !prev)}
              className={cn(
                'inline-flex h-7 items-center gap-1 rounded-[var(--ae-radius-sm)] border px-2 text-[0.75rem] font-medium',
                'transition-[background-color,border-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                wrapLines
                  ? 'border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]'
                  : 'border-[var(--ae-border-subtle)] bg-transparent text-[var(--ae-text-secondary)] hover:border-[var(--ae-border-control)]',
              )}
            >
              <WrapText size={13} strokeWidth={1.5} aria-hidden="true" />
              <span>Wrap</span>
            </button>

            <ActionButton
              type="button"
              variant="secondary"
              size="sm"
              aria-label="Copy logs"
              leadingIcon={<Copy size={13} strokeWidth={1.5} />}
              onClick={() => void handleCopyVisible()}
              disabled={visibleMessages.length === 0}
            >
              Copy
            </ActionButton>

            <ActionButton
              type="button"
              variant="secondary"
              size="sm"
              leadingIcon={<Eraser size={13} strokeWidth={1.5} />}
              onClick={() => setMessages([])}
              disabled={messages.length === 0}
            >
              Clear
            </ActionButton>

            <button
              type="button"
              aria-pressed={autoScroll}
              onClick={() => setAutoScroll((value) => !value)}
              className={cn(
                'inline-flex h-7 items-center gap-1 rounded-[var(--ae-radius-sm)] border px-2 text-[0.75rem] font-medium',
                'transition-[background-color,border-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                autoScroll
                  ? 'border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]'
                  : 'border-[var(--ae-border-subtle)] bg-transparent text-[var(--ae-text-secondary)] hover:border-[var(--ae-border-control)]',
              )}
            >
              {autoScroll ? <Check size={12} strokeWidth={1.75} aria-hidden="true" /> : null}
              <span>{autoScroll ? 'Auto-scroll' : 'Manual'}</span>
            </button>

            <div className="hidden items-center gap-2 border-l border-[var(--ae-border-subtle)] pl-2 lg:flex">
              <SwitchControl
                aria-label="Dark console"
                checked={darkConsole}
                onCheckedChange={setDarkConsole}
              />
              <span className="text-[0.75rem] text-[var(--ae-text-secondary)]">Dark console</span>
            </div>
          </div>
        </div>

        {errorCount > 0 && (
          <div className="border-b border-[var(--ae-console-border)] bg-[var(--ae-bg-console-header)] px-3 py-2">
            <InlineNotice
              tone="warn"
              title={`${errorCount} console stream${errorCount === 1 ? '' : 's'} experiencing errors`}
            />
          </div>
        )}

        <div className="relative">
          <div
            ref={viewportRef}
            data-slot="scroll-area-viewport"
            role="log"
            aria-live="polite"
            className={cn(
              'ae-console-well h-[min(32rem,60vh)] w-full overflow-y-auto px-4 py-3',
              wrapLines ? 'overflow-x-hidden' : 'overflow-x-auto',
            )}
          >
            {isLoading ? (
              <p className="py-2 text-[var(--ae-console-ts)]">Loading servers</p>
            ) : focusedMessages.length === 0 ? (
              <p className="py-2 text-[var(--ae-console-ts)]">
                {runningTargets.length > 0
                  ? 'Console is empty. New output will appear here'
                  : 'No running servers in this selection. Start servers to stream console output'}
              </p>
            ) : visibleMessages.length === 0 ? (
              <div className="flex items-center gap-2 py-2 text-[var(--ae-console-ts)]">
                <span>No log lines match &ldquo;{searchQuery.trim()}&rdquo;</span>
                <ActionButton
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => setSearchQuery('')}
                >
                  Clear search
                </ActionButton>
              </div>
            ) : (
              visibleEntries.map(({ message: msg, effectiveLevel }) => (
                <MultiConsoleRow
                  key={`${msg.serverId}-${msg.seq}`}
                  msg={msg}
                  effectiveLevel={effectiveLevel}
                  wrapLines={wrapLines}
                  showServerPrefix={focusedServerId === null}
                  prefixColorClass={colorByServerId.get(msg.serverId)}
                />
              ))
            )}
          </div>

          {!autoScroll && visibleMessages.length > 0 && (
            <ActionButton
              type="button"
              size="sm"
              variant="secondary"
              leadingIcon={<ArrowDown size={13} strokeWidth={1.5} />}
              className="absolute bottom-3 right-4 z-10 shadow-md"
              onClick={handleJumpToLatest}
            >
              Jump to latest
            </ActionButton>
          )}
        </div>

        {focusedServerId !== null && (
          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--ae-console-border)] bg-[var(--ae-bg-console-header)] px-3 py-1.5 text-[0.75rem]">
            <span className="text-[var(--ae-text-muted)]">Command target</span>
            <div className="flex items-center gap-1.5">
              <ActionButton
                type="button"
                size="sm"
                variant={broadcastWhileFocused ? 'secondary' : 'primary'}
                onClick={() => setBroadcastWhileFocused(false)}
              >
                Focused ({focusedServerName})
              </ActionButton>
              <ActionButton
                type="button"
                size="sm"
                variant={broadcastWhileFocused ? 'danger-outline' : 'secondary'}
                onClick={() => setBroadcastWhileFocused(true)}
              >
                Broadcast all ({runningTargets.length})
              </ActionButton>
            </div>
          </div>
        )}

        <form
          onSubmit={(event) => {
            event.preventDefault()
            void dispatchCommand(command)
          }}
          data-slot="console-prompt"
          className="flex flex-wrap items-center gap-2 border-t border-[var(--ae-console-border)] bg-[var(--ae-bg-console-header)] px-3 py-2"
        >
          <div className="flex min-w-[200px] flex-1 items-center gap-2">
            <span
              aria-hidden="true"
              className="select-none font-mono text-[0.875rem] font-medium text-[var(--ae-accent)]"
            >
              &gt;
            </span>
            <input
              type="text"
              placeholder={commandPlaceholder}
              value={command}
              onChange={(event) => setCommand(event.target.value)}
              onKeyDown={(event) => {
                commandHistory.handleKeyDown(event, command, setCommand)
              }}
              disabled={commandTargets.length === 0 || sending}
              autoComplete="off"
              aria-label="Console command"
              className="h-8 w-full bg-transparent font-mono text-[var(--ae-type-console)] text-[var(--ae-console-text)] placeholder:text-[var(--ae-text-placeholder)] focus:outline-none disabled:opacity-50"
            />
          </div>

          <ActionButton
            type="submit"
            variant="primary"
            size="sm"
            disabled={commandTargets.length === 0 || sending || !command.trim()}
            aria-label="Send command"
          >
            Send
          </ActionButton>
        </form>

        <p className="border-t border-[var(--ae-console-border)] bg-[var(--ae-bg-console-header)] px-3 py-1.5 text-[0.75rem] text-[var(--ae-text-muted)]">
          {isFocusedSingleTarget
            ? `Commands send only to ${focusedServerName}. Switch to Broadcast all to send to every running server.`
            : `Broadcast mode: commands fan out to all ${runningTargets.length} running server${runningTargets.length === 1 ? '' : 's'} in this selection.`}
          {' '}Clear only resets this local view
        </p>
      </section>
    </div>
  )
}
