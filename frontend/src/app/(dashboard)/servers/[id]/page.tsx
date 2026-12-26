'use client'

import { useQuery } from '@tanstack/react-query'
import { useQueryClient } from '@tanstack/react-query'
import { useParams, usePathname, useRouter } from 'next/navigation'
import { Suspense, useState, useEffect, useRef } from 'react'
import { useSessionTab } from '@/hooks/use-session-tab'
import { useConsoleCommandHistory } from '@/hooks/use-console-command-history'
import type { ApiResponse, Server } from '@aelion/shared'
import {
  ServerStatus,
  ServerManagementType,
  formatDuration,
  formatServerStatusLabel,
  isProvisioningServerStatus,
  isProxySoftware,
  serverSoftwareFromJSON,
  type ServerSoftware,
} from '@aelion/shared'
import { ConnectError } from '@connectrpc/connect'
import { api, getApiErrorMessage } from '@/lib/api'
import { getIdempotencyKey } from '@/lib/idempotency'
import { resolveDynamicRouteParam } from '@/lib/route-param'
import {
  useConsoleStream,
  usePanelSubscription,
  sendConsoleCommand,
  type ConsoleMessage,
  type ServerStatsPoint,
} from '@/lib/rpc'
import { normalizeServerFromApi, getServerDisplayStatus, getServerDisplayStatusRaw, patchServerDesiredStatus, type NormalizedServer } from '@/lib/server-normalize'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ResourceTagEditor } from '@/components/tags/resource-tag-editor'
import { usePermission } from '@/hooks/use-permission'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { RefreshButton } from '@/components/refresh-button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { ForbiddenState, isForbiddenError, isNotFoundError, getRequestIdFromError } from '@/components/forbidden-state'
import { EditServerDialog } from '@/components/dialogs/edit-server-dialog'
import { DeleteServerDialog } from '@/components/dialogs/delete-server-dialog'
import { GracefulServerActionDialog } from '@/components/dialogs/graceful-server-action-dialog'
import type { GracefulActionPayload } from '@/types/api-responses'
import {
  liveStatsToPoint,
  preferNewerLiveStats,
  withBootDurationFromStatus,
} from './_lib/live-stats-seed'
import {
  Play, Square, RotateCcw, Terminal, Settings2, FileCode, SlidersHorizontal,
  Layers, Lock, Archive, Gauge, ActivitySquare, Shield,
  MoreHorizontal, Pencil, Skull, ChevronRight, Network, Trash2, AlertTriangle, RefreshCw, Droplets,
} from 'lucide-react'
import { toast } from 'sonner'
import Link from 'next/link'
import ServerDetailLoading from './loading'
import { SnapshotsTab } from './_components/snapshots-tab'
import { MetricsTab } from './_components/metrics-tab'
import { ActivityTab } from './_components/activity-tab'
import { AccessTab } from './_components/access-tab'
import { ConsoleTab } from './_components/console-tab'
import { ServerFilesPanel } from '@/components/file-browser/server-files-panel'
import { AdvancedTab } from './_components/advanced-tab'
import { ConfigTab } from './_components/config-tab'
import { ProxyTab } from './_components/proxy-tab'
import { CopyButton } from '@/components/overview'
import { getServerSoftwareLabel, getServerTypeLabel } from '@/lib/runtime-options'
import { useAuthStore } from '@/stores/auth'
import { useRecentServersStore } from '@/stores/recent-servers'

const statusBadgeVariants: Record<number, 'default' | 'secondary' | 'destructive' | 'outline'> = {
  [ServerStatus.RUNNING]: 'default',
  [ServerStatus.STOPPED]: 'secondary',
  [ServerStatus.STARTING]: 'outline',
  [ServerStatus.STOPPING]: 'outline',
  [ServerStatus.CRASHED]: 'destructive',
  [ServerStatus.ERROR]: 'destructive',
  [ServerStatus.RESTARTING]: 'outline',
}

function softwareIsProxy(software: ServerSoftware | string | number | undefined | null): boolean {
  if (software == null) return false
  try {
    if (typeof software === 'number') {
      return isProxySoftware(software as ServerSoftware)
    }
    return isProxySoftware(serverSoftwareFromJSON(String(software)))
  } catch {
    return false
  }
}

function serverStatusBadgeVariant(
  status: ServerStatus,
  statusRaw?: string,
): 'default' | 'secondary' | 'destructive' | 'outline' {
  if (statusRaw === 'provisioning') return 'outline'
  return statusBadgeVariants[status] || 'secondary'
}

function renderLifecycleControls(params: {
  isGroupManaged: boolean
  displayStatus: ServerStatus
  displayRaw?: string
  pendingAction: string | null
  onAction: (action: string) => void
}) {
  const { isGroupManaged, displayStatus, displayRaw, pendingAction, onAction } = params
  const busy = pendingAction !== null

  if (isGroupManaged) {
    if (displayStatus === ServerStatus.RUNNING) {
      return (
        <Button variant="outline" size="sm" disabled={busy} onClick={() => onAction('restart')}>
          <RotateCcw className="h-4 w-4 mr-1.5" />
          {pendingAction === 'restart' ? 'Restarting…' : 'Restart'}
        </Button>
      )
    }
    if (displayStatus === ServerStatus.CRASHED || displayStatus === ServerStatus.ERROR) {
      return (
        <Button size="sm" disabled={busy} onClick={() => onAction('start')}>
          <Play className="h-4 w-4 mr-1.5" />
          {pendingAction === 'start' ? 'Starting…' : 'Start'}
        </Button>
      )
    }
    return (
      <Button disabled variant="secondary" size="sm">
        <Lock className="h-4 w-4 mr-1.5" />
        Managed
      </Button>
    )
  }

  if (
    displayStatus === ServerStatus.STOPPED
    || displayStatus === ServerStatus.CRASHED
    || displayStatus === ServerStatus.ERROR
  ) {
    return (
      <Button size="sm" disabled={busy} onClick={() => onAction('start')}>
        <Play className="h-4 w-4 mr-1.5" />
        {pendingAction === 'start' ? 'Starting…' : 'Start'}
      </Button>
    )
  }

  if (displayStatus === ServerStatus.RUNNING) {
    return (
      <>
        <Button variant="secondary" size="sm" disabled={busy} onClick={() => onAction('stop')}>
          <Square className="h-4 w-4 mr-1.5" />
          {pendingAction === 'stop' ? 'Stopping…' : 'Stop'}
        </Button>
        <Button variant="outline" size="sm" disabled={busy} onClick={() => onAction('restart')}>
          <RotateCcw className="h-4 w-4 mr-1.5" />
          {pendingAction === 'restart' ? 'Restarting…' : 'Restart'}
        </Button>
      </>
    )
  }

  if (displayStatus === ServerStatus.STOPPING) {
    return null
  }

  return (
    <Button disabled size="sm">
      {formatServerStatusLabel(displayRaw ?? displayStatus)}…
    </Button>
  )
}

interface ServerDetailResponse extends Omit<Server, 'createdAt' | 'updatedAt' | 'startedAt' | 'stoppedAt' | 'jvmArgs' | 'currentPlayers'> {
  createdAt: string
  updatedAt: string
  startedAt?: string
  stoppedAt?: string
  lastBootDurationMs?: number | null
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
  hostname?: string
  currentPlayers: number
  jvmArgs?: string[]
  template?: {
    id?: string
    name: string
  } | null
  group?: {
    id?: string
    name: string
  } | null
}


const SERVER_DETAIL_TABS = [
  'console',
  'files',
  'config',
  'advanced',
  'backups',
  'metrics',
  'activity',
  'access',
  'proxy',
] as const

function ServerDetailContent() {
  const queryClient = useQueryClient()
  const params = useParams()
  const pathname = usePathname()
  const router = useRouter()
  const { checkPermission } = usePermission()
  const canEditTags = checkPermission('tags.update')
  const serverId = resolveDynamicRouteParam(params.id, pathname, 'servers')
  const hasServerId = Boolean(serverId)
  const userId = useAuthStore((state) => state.user?.id)
  const touchRecentServer = useRecentServersStore((state) => state.touch)
  const removeRecentServer = useRecentServersStore((state) => state.remove)
  const [command, setCommand] = useState('')
  const [consoleMessages, setConsoleMessages] = useState<ConsoleMessage[]>([])
  const [autoScroll, setAutoScroll] = useState(true)
  const commandHistory = useConsoleCommandHistory(serverId)
  const [advancedSettings, setAdvancedSettings] = useState({
    autoStart: false,
    autoStartOnBoot: false,
    restartOnCrash: false,
    jvmArgs: '',
  })
  const [isSavingAdvanced, setIsSavingAdvanced] = useState(false)
  const [activeTab, setActiveTab] = useSessionTab('aelion-server-tab', serverId, 'console', {
    allowedTabs: SERVER_DETAIL_TABS,
  })
  const [liveStats, setLiveStats] = useState<ServerStatsPoint | null>(null)
  const [editOpen, setEditOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [killConfirmOpen, setKillConfirmOpen] = useState(false)
  const [gracefulDialogAction, setGracefulDialogAction] = useState<'stop' | 'restart' | null>(null)
  const [pendingAction, setPendingAction] = useState<string | null>(null)
  const [consoleError, setConsoleError] = useState<string | null>(null)
  const consoleErrorNotifiedRef = useRef(false)

  const { data: server, isLoading, error, refetch, isError } = useQuery({
    queryKey: ['server', serverId],
    enabled: hasServerId,
    queryFn: async () => {
      const response = await api.get<ApiResponse<ServerDetailResponse>>(`/api/servers/${serverId}`)
      const data = response.data.data
      return data ? normalizeServerFromApi(data) : data
    },
    staleTime: Infinity,
  })

  useEffect(() => {
    if (!userId || !server?.id || !server.name || !hasServerId) return
    touchRecentServer(userId, { id: server.id, name: server.name })
  }, [userId, server?.id, server?.name, hasServerId, touchRecentServer])

  useEffect(() => {
    if (!userId || !isError || !isNotFoundError(error) || !hasServerId) return
    removeRecentServer(userId, serverId)
  }, [userId, isError, error, hasServerId, serverId, removeRecentServer])

  const isProxyServer = softwareIsProxy(server?.software)

  // Non-proxy servers only show the Proxy tab when registered under a proxy.
  const { data: proxyParents = [], isLoading: proxyParentsLoading } = useQuery({
    queryKey: ['proxy-parents', serverId],
    enabled: hasServerId && Boolean(server) && !isProxyServer,
    queryFn: async () => {
      const response = await api.get<ApiResponse<unknown[]>>(`/api/servers/${serverId}/proxy-parents`)
      return response.data.data ?? []
    },
  })

  const showProxyTab = isProxyServer || proxyParents.length > 0
  const behindProxy = !isProxyServer && (proxyParents.length > 0 || Boolean(server?.proxyMode))

  useEffect(() => {
    if (server && !proxyParentsLoading && !showProxyTab && activeTab === 'proxy') {
      setActiveTab('console')
    }
  }, [server, proxyParentsLoading, showProxyTab, activeTab, setActiveTab])

  // Seed header/metrics from REST last-stats cache so the UI is not blank until the next daemon push.
  useEffect(() => {
    const seed = server?.liveStats
    if (!seed || seed.serverId !== serverId) return
    const point = liveStatsToPoint(seed)
    setLiveStats((prev) => preferNewerLiveStats(prev, point))
  }, [server?.liveStats, serverId])

  const consoleStream = useConsoleStream(serverId, {
    onConnect: () => {
      setConsoleError(null)
      consoleErrorNotifiedRef.current = false
    },
    onOutput: (message) => {
      setConsoleError(null)
      setConsoleMessages((prev) => [...prev.slice(-500), message])
    },
    onHistory: (messages) => {
      setConsoleError(null)
      setConsoleMessages(messages)
    },
    onError: (streamErr) => {
      const detail =
        streamErr instanceof Error && streamErr.message
          ? streamErr.message
          : 'Console stream disconnected. Reconnecting…'
      setConsoleError(detail)
      if (!consoleErrorNotifiedRef.current) {
        consoleErrorNotifiedRef.current = true
        toast.error('Console stream disconnected. Reconnecting automatically…')
      }
    },
  }, hasServerId)

  usePanelSubscription(
    { serverIds: hasServerId ? [serverId] : [], enabled: hasServerId },
    {
      onServerStatus: (data) => {
        if (data.serverId !== serverId) return
        queryClient.setQueryData<NormalizedServer<ServerDetailResponse> | undefined>(['server', serverId], (current) => {
          if (!current) return current
          const patched = patchServerDesiredStatus(current, data.status)
          return withBootDurationFromStatus(patched, data.bootDurationMs)
        })
      },
      onNodeDisconnected: () => {
        void queryClient.invalidateQueries({ queryKey: ['server', serverId] })
        void queryClient.invalidateQueries({ queryKey: ['servers'] })
      },
      onNodeConnected: () => {
        void queryClient.invalidateQueries({ queryKey: ['server', serverId] })
        void queryClient.invalidateQueries({ queryKey: ['servers'] })
      },
      onServerStats: (stats) => {
        if (stats.serverId !== serverId) return
        setLiveStats(stats)
        queryClient.setQueryData<NormalizedServer<ServerDetailResponse> | undefined>(['server', serverId], (current) => {
          if (!current) return current
          return {
            ...current,
            currentPlayers: stats.players,
            liveStats: stats,
          }
        })
      },
    },
  )

  useEffect(() => {
    if (!server) return
    if (isProvisioningServerStatus(server.status, server.statusRaw)) {
      toast.info('This server is still being deployed.')
      router.replace('/servers')
    }
  }, [server, router])

  useEffect(() => {
    if (!server) {
      return
    }

    const serverJvmArgs = Array.isArray(server.jvmArgs) ? server.jvmArgs : []
    setAdvancedSettings({
      autoStart: Boolean(server.autoStart),
      autoStartOnBoot: Boolean((server as { autoStartOnBoot?: boolean }).autoStartOnBoot),
      restartOnCrash: Boolean(server.restartOnCrash),
      jvmArgs: serverJvmArgs.join(' '),
    })
  }, [server])

  const handleAction = async (action: string, body?: GracefulActionPayload) => {
    if (pendingAction !== null) return
    setPendingAction(action)
    try {
      const idempotencyKey = getIdempotencyKey(`servers:action:${serverId}:${action}`)
      await api.post(`/api/servers/${serverId}/${action}`, body, {
        headers: {
          'Idempotency-Key': idempotencyKey,
        },
      })
      toast.success(
        body?.gracefulDrain
          ? `Graceful ${action} (drain) initiated`
          : `Server ${action} initiated`,
      )
      setGracefulDialogAction(null)
      void refetch()
    } catch (error: unknown) {
      toast.error(`Failed to ${action} server: ${getApiErrorMessage(error, `Failed to ${action} server`)}`)
    } finally {
      setPendingAction(null)
    }
  }

  const dispatchConsoleCommand = async (rawCommand: string) => {
    const commandText = rawCommand.trim()
    if (!commandText) return

    commandHistory.push(commandText)
    try {
      await sendConsoleCommand(serverId, commandText)
    } catch (error: unknown) {
      const message = error instanceof ConnectError
        ? error.message
        : error instanceof Error
          ? error.message
          : 'Failed to send command'
      toast.error(message)
    }
  }

  const handleSendCommand = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!command.trim()) return

    const commandText = command.trim()
    setCommand('')
    await dispatchConsoleCommand(commandText)
  }

  const handleClearConsole = async () => {
    try {
      await api.delete(`/api/servers/${serverId}/console`)
      setConsoleMessages([])
      toast.success('Console cleared')
    } catch (error: unknown) {
      toast.error(`Failed to clear console: ${getApiErrorMessage(error, 'Failed to clear console')}`)
    }
  }

  const handleSaveAdvanced = async (e: React.FormEvent) => {
    e.preventDefault()

    const jvmArgsList = advancedSettings.jvmArgs
      .split(' ')
      .map((arg) => arg.trim())
      .filter(Boolean)

    try {
      setIsSavingAdvanced(true)
      await api.put(`/api/servers/${serverId}`, {
        autoStart: advancedSettings.autoStart,
        autoStartOnBoot: advancedSettings.autoStartOnBoot,
        restartOnCrash: advancedSettings.restartOnCrash,
        jvmArgs: jvmArgsList,
      })
      toast.success('Advanced settings updated')
      void refetch()
    } catch (error: unknown) {
      toast.error(`Failed to update advanced settings: ${getApiErrorMessage(error, 'Failed to update advanced settings')}`)
    } finally {
      setIsSavingAdvanced(false)
    }
  }

  if (!hasServerId || isLoading) {
    return <ServerDetailLoading />
  }

  if (isError && isForbiddenError(error)) {
    return (
      <ForbiddenState
        title="Access denied"
        description="You do not have permission to view this server."
        requestId={getRequestIdFromError(error)}
      />
    )
  }

  if (isError && !isNotFoundError(error)) {
    return (
      <div className="flex flex-col items-center justify-center gap-4 h-64 text-center px-4">
        <AlertTriangle className="h-8 w-8 text-destructive" />
        <div className="space-y-1">
          <p className="text-base font-medium">Failed to load server</p>
          <p className="text-sm text-muted-foreground">
            {getApiErrorMessage(error, 'Unable to load server details. Please try again.')}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="outline" size="sm" onClick={() => void refetch()}>
            <RefreshCw className="h-4 w-4 mr-1.5" />
            Retry
          </Button>
          <Button variant="ghost" size="sm" asChild>
            <Link href="/servers">Back to Servers</Link>
          </Button>
        </div>
      </div>
    )
  }

  if (!server) {
    return (
      <div className="flex flex-col items-center justify-center gap-3 h-64 text-center">
        <p className="text-muted-foreground">Server not found</p>
        <Button variant="outline" size="sm" asChild>
          <Link href="/servers">Back to Servers</Link>
        </Button>
      </div>
    )
  }

  const displayStatus = getServerDisplayStatus(server)
  const displayRaw = getServerDisplayStatusRaw(server)
  const statusLabel = formatServerStatusLabel(displayRaw ?? displayStatus)
  const connectionAddress = `${server.hostname ?? 'localhost'}:${server.port}`
  const isGroupManaged = server.managementType === ServerManagementType.GROUP
  const canMutateFiles = !isGroupManaged && checkPermission('servers.update')
  const playerCount = liveStats?.players ?? server.currentPlayers ?? 0
  const memoryDisplay = liveStats && displayStatus === ServerStatus.RUNNING
    ? `${liveStats.memory} / ${server.memory || 1024} MB`
    : `${server.memory || 1024} MB`

  return (
    <div className="space-y-4">
      {/* Group-managed server notice */}
      {isGroupManaged && (
        <Alert>
          <Lock className="h-4 w-4" />
          <AlertTitle className="flex items-center gap-2">
            Group-Managed Server
            {server.group && (
              <Badge variant="secondary" className="font-normal">
                <Layers className="h-3 w-3 mr-1" />
                {server.group.name}
              </Badge>
            )}
          </AlertTitle>
          <AlertDescription>
            <p>
              This server is managed by an auto-scaling group. You can use the console, view files, and restart the
              server, but configuration changes must be made through the{' '}
              {server.groupId ? (
                <Link href={`/servers?groupId=${server.groupId}`} className="text-primary underline underline-offset-2">
                  group settings
                </Link>
              ) : (
                'group settings'
              )}
              . Files are temporary and will be reset when the server is destroyed.
            </p>
          </AlertDescription>
        </Alert>
      )}

      {/* Header */}
      <div className="space-y-3">
        <div className="flex items-center gap-1.5 text-sm text-muted-foreground">
          <Link href="/servers" className="hover:text-foreground">Servers</Link>
          <ChevronRight className="h-3.5 w-3.5 shrink-0" />
          <span className="text-foreground font-medium truncate">{server.name}</span>
        </div>

        <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
          <div className="min-w-0 space-y-1.5">
            <div className="flex items-center gap-2 flex-wrap">
              <h1 className="text-2xl font-semibold tracking-tight truncate">{server.name}</h1>
              <Badge variant={serverStatusBadgeVariant(displayStatus, displayRaw)}>
                {statusLabel}
              </Badge>
              {server.software != null && (
                <Badge variant="outline">{getServerSoftwareLabel(server.software)}</Badge>
              )}
              {server.version ? (
                <Badge variant="secondary">{server.version}</Badge>
              ) : null}
            </div>
            <ResourceTagEditor
              resourceType="servers"
              resourceId={serverId}
              canEdit={canEditTags}
            />
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
              <span className="inline-flex items-center gap-1 text-[13px] tabular-nums text-foreground/90">
                {connectionAddress}
                <CopyButton value={connectionAddress} label="Copy address" />
              </span>
              <span className="hidden sm:inline text-border" aria-hidden>
                |
              </span>
              <span>
                {server.type != null ? getServerTypeLabel(server.type) : '-'}
              </span>
              <span>
                {playerCount}/{server.maxPlayers || 20} players
              </span>
              <span>{memoryDisplay}</span>
              {server.template?.name ? <span>{server.template.name}</span> : null}
              {server.nodeId ? (
                <Link href={`/nodes/${server.nodeId}`} className="hover:text-foreground underline-offset-2 hover:underline">
                  Node
                </Link>
              ) : null}
              {displayStatus === ServerStatus.RUNNING && liveStats ? (
                <span>Up {formatDuration(liveStats.uptime)}</span>
              ) : null}
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0 flex-wrap sm:justify-end">
            <RefreshButton iconOnly onRefresh={() => refetch()} />
            {renderLifecycleControls({
              isGroupManaged,
              displayStatus,
              displayRaw,
              pendingAction,
              onAction: (action) => void handleAction(action),
            })}
            {displayStatus === ServerStatus.RUNNING && (
              <Button
                variant="outline"
                size="sm"
                disabled={pendingAction !== null}
                onClick={() => setGracefulDialogAction('restart')}
              >
                <Droplets className="h-4 w-4 mr-1.5" />
                Graceful Drain
              </Button>
            )}
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="outline"
                  size="icon"
                  className="h-8 w-8"
                  aria-label="More server actions"
                >
                  <MoreHorizontal className="h-4 w-4" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-52">
                {!isGroupManaged && (
                  <>
                    <DropdownMenuItem onClick={() => setEditOpen(true)}>
                      <Pencil className="h-4 w-4 mr-2" />
                      Edit server
                    </DropdownMenuItem>
                  </>
                )}
                {displayStatus === ServerStatus.RUNNING && (
                  <>
                    {!isGroupManaged && <DropdownMenuSeparator />}
                    <DropdownMenuItem onClick={() => setGracefulDialogAction('restart')}>
                      <Droplets className="h-4 w-4 mr-2" />
                      Graceful Restart (Drain)
                    </DropdownMenuItem>
                    {!isGroupManaged && (
                      <DropdownMenuItem onClick={() => setGracefulDialogAction('stop')}>
                        <Droplets className="h-4 w-4 mr-2" />
                        Graceful Stop (Drain)
                      </DropdownMenuItem>
                    )}
                  </>
                )}
                {(displayStatus === ServerStatus.RUNNING || displayStatus === ServerStatus.STOPPING) && (
                  <>
                    {(!isGroupManaged || displayStatus === ServerStatus.RUNNING) && <DropdownMenuSeparator />}
                    <DropdownMenuItem
                      className="text-destructive focus:text-destructive"
                      onClick={() => setKillConfirmOpen(true)}
                    >
                      <Skull className="h-4 w-4 mr-2" />
                      Force kill
                    </DropdownMenuItem>
                  </>
                )}
                {!isGroupManaged && (
                  <>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem className="text-destructive focus:text-destructive" onClick={() => setDeleteOpen(true)}>
                      <Trash2 className="h-4 w-4 mr-2" />
                      Delete server
                    </DropdownMenuItem>
                  </>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>
      </div>

      {/* Tabs */}
      <Tabs value={activeTab} onValueChange={setActiveTab} className="gap-3">
        <TabsList className="h-10 w-full max-w-full justify-start overflow-x-auto sm:w-fit">
          <TabsTrigger value="console" className="px-3">
            <Terminal className="h-4 w-4 mr-1.5" />
            Console
          </TabsTrigger>
          <TabsTrigger value="files" className="px-3">
            <FileCode className="h-4 w-4 mr-1.5" />
            Files
          </TabsTrigger>
          <TabsTrigger value="config" className="px-3">
            <SlidersHorizontal className="h-4 w-4 mr-1.5" />
            Config
          </TabsTrigger>
          <TabsTrigger value="advanced" className="px-3">
            <Settings2 className="h-4 w-4 mr-1.5" />
            Advanced
          </TabsTrigger>
          <TabsTrigger value="backups" className="px-3">
            <Archive className="h-4 w-4 mr-1.5" />
            Snapshots
          </TabsTrigger>
          <TabsTrigger value="metrics" className="px-3">
            <Gauge className="h-4 w-4 mr-1.5" />
            Metrics
          </TabsTrigger>
          <TabsTrigger value="activity" className="px-3">
            <ActivitySquare className="h-4 w-4 mr-1.5" />
            Activity
          </TabsTrigger>
          <TabsTrigger value="access" className="px-3">
            <Shield className="h-4 w-4 mr-1.5" />
            Access
          </TabsTrigger>
          {showProxyTab && (
            <TabsTrigger value="proxy" className="px-3">
              <Network className="h-4 w-4 mr-1.5" />
              Proxy
            </TabsTrigger>
          )}
        </TabsList>

        <TabsContent value="console" forceMount className="mt-4 data-[state=inactive]:hidden">
          <ConsoleTab
            serverId={serverId}
            serverName={server.name}
            serverStatus={displayStatus}
            messages={consoleMessages}
            command={command}
            onCommandChange={setCommand}
            onCommandKeyDown={(event) => {
              commandHistory.handleKeyDown(event, command, setCommand)
            }}
            onQuickCommand={dispatchConsoleCommand}
            onSubmit={handleSendCommand}
            onClear={handleClearConsole}
            autoScroll={{ enabled: autoScroll, onChange: setAutoScroll }}
            streamStatus={consoleStream?.status}
            streamError={consoleError}
            onReconnect={
              consoleStream
                ? () => {
                    consoleErrorNotifiedRef.current = false
                    consoleStream.reconnect()
                  }
                : undefined
            }
          />
        </TabsContent>

        <TabsContent value="files" className="mt-4">
          <ServerFilesPanel
            serverId={serverId}
            canMutate={canMutateFiles}
            isGroupManaged={isGroupManaged}
          />
        </TabsContent>

        <TabsContent value="config" className="mt-4">
          <ConfigTab
            serverId={serverId}
            software={server.software}
            isRunning={displayStatus === ServerStatus.RUNNING || displayStatus === ServerStatus.STARTING}
            behindProxy={behindProxy}
          />
        </TabsContent>

        <TabsContent value="advanced" className="mt-4">
          <AdvancedTab
            isGroupManaged={isGroupManaged}
            groupId={server.groupId}
            settings={advancedSettings}
            onSettingsChange={setAdvancedSettings}
            onSubmit={handleSaveAdvanced}
            isSaving={isSavingAdvanced}
          />
        </TabsContent>

        <TabsContent value="backups" className="mt-4">
          <SnapshotsTab serverId={serverId} />
        </TabsContent>

        <TabsContent value="metrics" className="mt-4">
          <MetricsTab
            serverId={serverId}
            serverStatus={displayStatus}
            allocatedMemoryMb={server.memory || 1024}
            lastBootDurationMs={server.lastBootDurationMs}
            initialStats={liveStats ?? (server.liveStats ? liveStatsToPoint(server.liveStats) : null)}
          />
        </TabsContent>

        <TabsContent value="activity" className="mt-4">
          <ActivityTab serverId={serverId} />
        </TabsContent>

        <TabsContent value="access" className="mt-4">
          <AccessTab
            serverId={serverId}
            inheritedFromGroup={
              server.groupId && server.group
                ? { id: server.groupId, name: server.group.name }
                : server.groupId
                  ? { id: server.groupId, name: 'Group' }
                  : null
            }
            isAutoscaledManaged={isGroupManaged}
          />
        </TabsContent>

        {showProxyTab && (
          <TabsContent value="proxy" forceMount className="mt-4 data-[state=inactive]:hidden">
            <ProxyTab serverId={serverId} software={server.software} />
          </TabsContent>
        )}
      </Tabs>

      <EditServerDialog server={server as unknown as Server} open={editOpen} onOpenChange={setEditOpen} />
      <DeleteServerDialog
        server={server as unknown as Server}
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        onDeleted={() => router.push('/servers')}
      />
      <GracefulServerActionDialog
        open={gracefulDialogAction !== null}
        onOpenChange={(open) => {
          if (!open) setGracefulDialogAction(null)
        }}
        serverName={server.name}
        initialAction={gracefulDialogAction ?? 'restart'}
        allowStop={!isGroupManaged}
        loading={pendingAction !== null}
        onConfirm={(action, payload) => {
          void handleAction(action, payload)
        }}
      />

      <AlertDialog open={killConfirmOpen} onOpenChange={setKillConfirmOpen}>
        <AlertDialogContent>
          <AlertDialogTitle>Force kill server?</AlertDialogTitle>
          <AlertDialogDescription>
            This immediately terminates the server process without a graceful shutdown. Use only when stop is stuck.
          </AlertDialogDescription>
          <div className="flex gap-3 justify-end pt-4">
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={() => {
                setKillConfirmOpen(false)
                void handleAction('kill')
              }}
            >
              Force Kill
            </AlertDialogAction>
          </div>
        </AlertDialogContent>
      </AlertDialog>

    </div>
  )
}

export default function ServerDetailPage() {
  return (
    <Suspense fallback={<ServerDetailLoading />}>
      <ServerDetailContent />
    </Suspense>
  )
}
