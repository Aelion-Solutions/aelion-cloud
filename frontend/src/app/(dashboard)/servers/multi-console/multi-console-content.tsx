'use client'

import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import Link from 'next/link'
import { useRouter, useSearchParams } from 'next/navigation'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, Server as CloudServer } from '@aelion/shared'
import { ServerStatus } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import {
  sendConsoleCommand,
  usePanelSubscription,
  type ConsoleMessage,
} from '@/lib/rpc'
import { config } from '@/config'
import {
  appendTaggedConsoleLine,
  filterFocusedConsoleMessages,
  parseMultiConsoleIds,
  replaceServerConsoleHistory,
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
import {
  patchDashboardServerStatus,
  removeServerFromList,
} from '@/lib/dashboard-panel-cache'
import { PageHeader, PanelShell, PanelBody, PanelEmpty } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { ForbiddenState, getRequestIdFromError, isForbiddenError } from '@/components/forbidden-state'
import { cn } from '@/lib/utils'
import { createDebugHeaders } from '@/lib/debug-request-source'
import { useConsoleCommandHistory } from '@/hooks/use-console-command-history'
import { toast } from 'sonner'
import {
  ArrowLeft,
  Eraser,
  Pin,
  PinOff,
  Send,
  Terminal,
} from 'lucide-react'
import { ConsoleStreamBridge } from './_components/console-stream-bridge'

const MAX_MERGED_LINES = 2000
const SERVER_PREFIX_COLORS = [
  'text-sky-400',
  'text-emerald-400',
  'text-amber-400',
  'text-fuchsia-400',
  'text-cyan-400',
  'text-rose-400',
  'text-lime-400',
  'text-orange-400',
]

type StreamState = 'connecting' | 'live' | 'error' | 'missing'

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
  const [focusedServerId, setFocusedServerId] = useState<string | null>(null)
  const [broadcastWhileFocused, setBroadcastWhileFocused] = useState(false)
  const [sending, setSending] = useState(false)
  const [streamStates, setStreamStates] = useState<Record<string, StreamState>>({})
  const seqRef = useRef(0)
  const consoleAreaRef = useRef<HTMLDivElement>(null)
  const truncatedToastShown = useRef(false)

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

  useEffect(() => {
    if (!autoScroll || !consoleAreaRef.current) return
    const viewport = consoleAreaRef.current.querySelector(
      '[data-slot="scroll-area-viewport"]',
    ) as HTMLDivElement | null
    if (viewport) {
      viewport.scrollTop = viewport.scrollHeight
    }
  }, [messages, autoScroll, focusedServerId])

  const handleHistory = useCallback((serverId: string, lines: ConsoleMessage[]) => {
    const serverName = serverNameById.get(serverId) || serverId
    const startSeq = seqRef.current
    seqRef.current += lines.length
    setMessages((prev) => replaceServerConsoleHistory(prev, serverId, serverName, lines, startSeq))
    setStreamStates((prev) => ({ ...prev, [serverId]: 'live' }))
  }, [serverNameById])

  const handleOutput = useCallback((serverId: string, line: ConsoleMessage) => {
    const serverName = serverNameById.get(serverId) || serverId
    const seq = seqRef.current
    seqRef.current += 1
    setMessages((prev) => appendTaggedConsoleLine(
      prev,
      serverId,
      serverName,
      line,
      seq,
      MAX_MERGED_LINES,
    ))
    setStreamStates((prev) => ({ ...prev, [serverId]: 'live' }))
  }, [serverNameById])

  const handleStreamError = useCallback((serverId: string, streamError: unknown) => {
    setStreamStates((prev) => ({ ...prev, [serverId]: 'error' }))
    if (config.dev.debug) {
      console.error(`Multi console stream error (${serverId}):`, streamError)
    }
  }, [])

  const visibleMessages = useMemo(
    () => filterFocusedConsoleMessages(messages, focusedServerId),
    [messages, focusedServerId],
  )

  const liveCount = Object.values(streamStates).filter((state) => state === 'live').length
  const errorCount = Object.values(streamStates).filter((state) => state === 'error').length
  const notRunningCount = selectedServers.filter(
    (server) => getServerDisplayStatus(server) !== ServerStatus.RUNNING,
  ).length

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const commandText = command.trim()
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
          <PageHeader title="Multi Console" description="Run one command on multiple servers" />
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
        <PageHeader title="Multi Console" description="Run one command on multiple servers" />
        <PanelShell>
          <PanelBody>
            <PanelEmpty
              icon={Terminal}
              title="Failed to load servers"
              description={getApiErrorMessage(error, 'Unable to load servers')}
              action={
                <Button variant="outline" onClick={() => router.push('/servers')}>
                  Back to servers
                </Button>
              }
            />
          </PanelBody>
        </PanelShell>
      </div>
    )
  }

  if (!isLoading && requestedIds.length === 0) {
    return (
      <div className="space-y-4">
        <PageHeader title="Multi Console" description="Run one command on multiple servers" />
        <PanelShell>
          <PanelBody>
            <PanelEmpty
              icon={Terminal}
              title="No servers selected"
              description="Select one or more running servers on the Servers page, then open Multi Console."
              action={
                <Button asChild>
                  <Link href="/servers">Go to servers</Link>
                </Button>
              }
            />
          </PanelBody>
        </PanelShell>
      </div>
    )
  }

  const focusedServerName = focusedServerId
    ? serverNameById.get(focusedServerId) || focusedServerId
    : ''

  let commandPlaceholder = 'No running servers selected'
  if (commandTargets.length > 0) {
    if (isFocusedSingleTarget) {
      commandPlaceholder = `Enter command… (send to ${focusedServerName} only)`
    } else {
      commandPlaceholder = `Enter command… (broadcast to ${commandTargets.length} server${commandTargets.length === 1 ? '' : 's'})`
    }
  } else if (isFocusedSingleTarget) {
    commandPlaceholder = `${focusedServerName} is not running`
  }

  return (
    <div className="space-y-4 page-enter">
      {selectedServers.map((server) => (
        <ConsoleStreamBridge
          key={server.id}
          serverId={server.id}
          onHistory={(lines) => handleHistory(server.id, lines)}
          onOutput={(line) => handleOutput(server.id, line)}
          onError={(streamError) => handleStreamError(server.id, streamError)}
        />
      ))}

      <PageHeader
        title="Multi Console"
        description={`${selectedServers.length} server${selectedServers.length === 1 ? '' : 's'} · ${liveCount} streaming${errorCount ? ` · ${errorCount} errors` : ''}${notRunningCount ? ` · ${notRunningCount} not running` : ''}`}
        actions={
          <Button variant="outline" asChild>
            <Link href="/servers">
              <ArrowLeft className="h-4 w-4 mr-2" />
              Back to servers
            </Link>
          </Button>
        }
      />

      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          size="sm"
          variant={focusedServerId === null ? 'secondary' : 'outline'}
          className="h-7"
          onClick={() => {
            setFocusedServerId(null)
            setBroadcastWhileFocused(false)
          }}
        >
          Merged
        </Button>
        {requestedIds.map((id) => {
          const name = serverNameById.get(id) || id
          const state = streamStates[id] || 'connecting'
          const missing = state === 'missing'
          return (
            <Button
              key={id}
              type="button"
              size="sm"
              variant={focusedServerId === id ? 'secondary' : 'outline'}
              className="h-7 gap-1.5"
              disabled={missing}
              onClick={() => {
                setFocusedServerId(id)
                setBroadcastWhileFocused(false)
              }}
              title={missing ? 'Server no longer available' : name}
            >
              <span className={cn('font-medium', colorByServerId.get(id))}>{name}</span>
              <Badge variant="outline" className="text-[10px] px-1 py-0">
                {missing ? 'gone' : state}
              </Badge>
            </Button>
          )
        })}
      </div>

      <PanelShell>
        <div className="flex items-center justify-between border-b border-border/60 px-3 py-2">
          <p className="text-sm font-medium">
            {focusedServerId
              ? `Focused: ${serverNameById.get(focusedServerId) || focusedServerId}`
              : 'Merged console feed'}
          </p>
          <div className="flex items-center gap-1.5">
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-7"
              onClick={() => setMessages([])}
              disabled={messages.length === 0}
            >
              <Eraser className="h-3.5 w-3.5 mr-1.5" />
              Clear
            </Button>
            <Button
              type="button"
              variant={autoScroll ? 'secondary' : 'outline'}
              size="sm"
              className="h-7"
              onClick={() => setAutoScroll((value) => !value)}
            >
              {autoScroll ? (
                <>
                  <Pin className="h-3.5 w-3.5 mr-1.5" />
                  Auto-scroll
                </>
              ) : (
                <>
                  <PinOff className="h-3.5 w-3.5 mr-1.5" />
                  Manual
                </>
              )}
            </Button>
          </div>
        </div>

        <ScrollArea
          ref={consoleAreaRef}
          className="h-[min(32rem,60vh)] w-full border-b border-border/60 bg-black px-3 py-2 font-mono text-sm"
        >
          {isLoading ? (
            <p className="text-gray-500 py-2">Loading servers…</p>
          ) : visibleMessages.length === 0 ? (
            <p className="text-gray-500 py-2">
              {runningTargets.length > 0
                ? 'Console is empty. New output will appear here.'
                : 'No running servers in this selection. Start servers to stream console output.'}
            </p>
          ) : (
            visibleMessages.map((msg) => (
              <div key={`${msg.serverId}-${msg.seq}`} className={`console-output ${msg.type}`}>
                <span className="text-gray-500 mr-2">
                  [{new Date(msg.timestamp).toLocaleTimeString()}]
                </span>
                {focusedServerId === null && (
                  <span className={cn('mr-2 font-semibold', colorByServerId.get(msg.serverId))}>
                    [{msg.serverName}]
                  </span>
                )}
                <span
                  className={
                    msg.type === 'error'
                      ? 'text-destructive'
                      : msg.type === 'warn'
                        ? 'text-warning'
                        : msg.type === 'command'
                          ? 'text-primary'
                          : msg.type === 'system'
                            ? 'text-success'
                            : 'text-muted-foreground'
                  }
                >
                  {msg.content}
                </span>
              </div>
            ))
          )}
        </ScrollArea>

        {focusedServerId !== null && (
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 bg-muted/30 px-3 py-1.5 text-xs">
            <span className="text-muted-foreground">Command target:</span>
            <div className="flex items-center gap-1">
              <Button
                type="button"
                size="sm"
                variant={broadcastWhileFocused ? 'outline' : 'secondary'}
                className="h-6 px-2 text-xs"
                onClick={() => setBroadcastWhileFocused(false)}
              >
                Focused ({focusedServerName})
              </Button>
              <Button
                type="button"
                size="sm"
                variant={broadcastWhileFocused ? 'destructive' : 'outline'}
                className="h-6 px-2 text-xs"
                onClick={() => setBroadcastWhileFocused(true)}
              >
                Broadcast all ({runningTargets.length})
              </Button>
            </div>
          </div>
        )}

        <form onSubmit={(event) => void handleSubmit(event)} className="flex items-center gap-2 px-3 py-2">
          <Input
            placeholder={commandPlaceholder}
            value={command}
            onChange={(event) => setCommand(event.target.value)}
            onKeyDown={(event) => {
              commandHistory.handleKeyDown(event, command, setCommand)
            }}
            disabled={commandTargets.length === 0 || sending}
            className="h-8 font-mono text-sm"
            autoComplete="off"
            aria-label="Console command"
          />
          <Button
            type="submit"
            size="sm"
            className="h-8 w-8 px-0"
            disabled={commandTargets.length === 0 || sending || !command.trim()}
            aria-label="Send command"
          >
            <Send className="h-4 w-4" />
          </Button>
        </form>
        <p className="px-3 pb-2 text-xs text-muted-foreground">
          {isFocusedSingleTarget
            ? `Commands send only to ${focusedServerName}. Switch to Broadcast all to send to every running server.`
            : `Broadcast mode: commands fan out to all ${runningTargets.length} running server${runningTargets.length === 1 ? '' : 's'} in this selection.`}
          {' '}Clear only resets this local view.
        </p>
      </PanelShell>
    </div>
  )
}
