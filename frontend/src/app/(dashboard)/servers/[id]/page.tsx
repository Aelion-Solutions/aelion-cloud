'use client'

import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useParams, usePathname, useRouter } from 'next/navigation'
import { Suspense, useState, useEffect, useRef } from 'react'
import * as DropdownMenuPrimitive from '@radix-ui/react-dropdown-menu'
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
import { formatError } from '@/lib/format-error'
import { formatMemoryMiB, formatMemoryRatio } from '@/lib/format-memory'
import { getIdempotencyKey } from '@/lib/idempotency'
import { resolveDynamicRouteParam } from '@/lib/route-param'
import {
  useConsoleStream,
  usePanelSubscription,
  sendConsoleCommand,
  type ConsoleMessage,
  type ServerStatsPoint,
} from '@/lib/rpc'
import {
  normalizeServerFromApi,
  getServerDisplayStatus,
  getServerDisplayStatusRaw,
  patchServerDesiredStatus,
  type NormalizedServer,
} from '@/lib/server-normalize'
import {
  ActionButton,
  ConfirmModal,
  EmptyView,
  InlineNotice,
  Sightline,
  StatusMark,
  Tag,
} from '@/ui'
import { cn } from '@/lib/utils'
import { ResourceTagEditor } from '@/components/tags/resource-tag-editor'
import { usePermission } from '@/hooks/use-permission'
import { RefreshButton } from '@/components/refresh-button'
import {
  ForbiddenState,
  isForbiddenError,
  isNotFoundError,
  getRequestIdFromError,
} from '@/components/forbidden-state'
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
  Play,
  Square,
  RotateCcw,
  Layers,
  Lock,
  MoreHorizontal,
  Pencil,
  ChevronRight,
  Trash2,
  AlertTriangle,
  RefreshCw,
  LogOut,
  Copy,
  Check,
  OctagonX,
} from 'lucide-react'
import { toast } from 'sonner'
import Link from 'next/link'
import ServerDetailLoading from './loading'
import { ServerContextRail, type ServerContextRailProxyInfo } from './_components/server-context-rail'
import { SnapshotsTab } from './_components/snapshots-tab'
import { MetricsTab } from './_components/metrics-tab'
import { ActivityTab } from './_components/activity-tab'
import { AccessTab } from './_components/access-tab'
import { ConsoleTab } from './_components/console-tab'
import { ServerFilesPanel } from '@/components/file-browser/server-files-panel'
import { AdvancedTab } from './_components/advanced-tab'
import { ConfigTab } from './_components/config-tab'
import { ProxyTab } from './_components/proxy-tab'
import { getServerStatusVisual } from '../_components/server-status-helpers'
import { getServerSoftwareLabel, getServerTypeLabel } from '@/lib/runtime-options'
import { useAuthStore } from '@/stores/auth'
import { useRecentServersStore } from '@/stores/recent-servers'

const DROPDOWN_CONTENT_CLASS =
  'z-50 w-56 overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-1 text-[var(--ae-text-primary)] shadow-md'

const DROPDOWN_ITEM_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] outline-none ' +
  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] ' +
  'data-[highlighted]:bg-[var(--ae-bg-elevated)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

const DROPDOWN_SEPARATOR_CLASS = 'my-1 h-px bg-[var(--ae-border-subtle)]'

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

function InlineCopyButton({ value, label }: { value: string; label: string }) {
  const [copied, setCopied] = useState(false)

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1500)
    } catch {
      toast.error('Failed to copy to clipboard')
    }
  }

  return (
    <button
      type="button"
      onClick={() => void handleCopy()}
      aria-label={label}
      title={label}
      className="inline-flex h-5 w-5 items-center justify-center rounded-[var(--ae-radius-xs)] text-[var(--ae-text-muted)] transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]"
    >
      {copied ? (
        <Check size={12} strokeWidth={1.75} aria-hidden="true" />
      ) : (
        <Copy size={12} strokeWidth={1.5} aria-hidden="true" />
      )}
    </button>
  )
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
        <ActionButton
          variant="secondary"
          size="sm"
          disabled={busy}
          leadingIcon={<RotateCcw size={14} strokeWidth={1.5} />}
          onClick={() => onAction('restart')}
        >
          {pendingAction === 'restart' ? 'Restarting…' : 'Restart'}
        </ActionButton>
      )
    }
    if (displayStatus === ServerStatus.CRASHED || displayStatus === ServerStatus.ERROR) {
      return (
        <ActionButton
          variant="primary"
          size="sm"
          disabled={busy}
          leadingIcon={<Play size={14} strokeWidth={1.5} />}
          onClick={() => onAction('start')}
        >
          {pendingAction === 'start' ? 'Starting…' : 'Start'}
        </ActionButton>
      )
    }
    return (
      <ActionButton
        disabled
        variant="secondary"
        size="sm"
        leadingIcon={<Lock size={14} strokeWidth={1.5} />}
      >
        Managed
      </ActionButton>
    )
  }

  if (
    displayStatus === ServerStatus.STOPPED ||
    displayStatus === ServerStatus.CRASHED ||
    displayStatus === ServerStatus.ERROR
  ) {
    return (
      <ActionButton
        variant="primary"
        size="sm"
        disabled={busy}
        leadingIcon={<Play size={14} strokeWidth={1.5} />}
        onClick={() => onAction('start')}
      >
        {pendingAction === 'start' ? 'Starting' : 'Start'}
      </ActionButton>
    )
  }

  if (displayStatus === ServerStatus.RUNNING) {
    return (
      <>
        <ActionButton
          variant="secondary"
          size="sm"
          disabled={busy}
          leadingIcon={<RotateCcw size={14} strokeWidth={1.5} />}
          onClick={() => onAction('restart')}
        >
          {pendingAction === 'restart' ? 'Restarting…' : 'Restart'}
        </ActionButton>
        <ActionButton
          variant="secondary"
          size="sm"
          disabled={busy}
          leadingIcon={<Square size={14} strokeWidth={1.5} />}
          onClick={() => onAction('stop')}
        >
          {pendingAction === 'stop' ? 'Stopping…' : 'Stop'}
        </ActionButton>
      </>
    )
  }

  if (displayStatus === ServerStatus.STOPPING) {
    return null
  }

  return (
    <ActionButton disabled variant="secondary" size="sm">
      {formatServerStatusLabel(displayRaw ?? displayStatus)}…
    </ActionButton>
  )
}

interface ServerDetailResponse
  extends Omit<
    Server,
    'createdAt' | 'updatedAt' | 'startedAt' | 'stoppedAt' | 'jvmArgs' | 'currentPlayers'
  > {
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
    mspt?: number | null
    timestamp: string
  } | null
  hostname?: string
  nodeName?: string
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
  'metrics',
  'proxy',
  'backups',
  'activity',
  'access',
  'advanced',
] as const

type ServerDetailTabId = (typeof SERVER_DETAIL_TABS)[number]

const TAB_LABELS: Record<ServerDetailTabId, string> = {
  console: 'Console',
  files: 'Files',
  config: 'Config',
  metrics: 'Metrics',
  proxy: 'Proxy',
  backups: 'Snapshots',
  activity: 'Activity',
  access: 'Access',
  advanced: 'Advanced',
}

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

  const { data: proxyParents = [], isLoading: proxyParentsLoading } = useQuery<
    ServerContextRailProxyInfo[]
  >({
    queryKey: ['proxy-parents', serverId],
    enabled: hasServerId && Boolean(server) && !isProxyServer,
    queryFn: async () => {
      const response = await api.get<ApiResponse<ServerContextRailProxyInfo[]>>(
        `/api/servers/${serverId}/proxy-parents`,
      )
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

  useEffect(() => {
    const seed = server?.liveStats
    if (!seed || seed.serverId !== serverId) return
    const point = liveStatsToPoint(seed)
    setLiveStats((prev) => preferNewerLiveStats(prev, point))
  }, [server?.liveStats, serverId])

  const consoleStream = useConsoleStream(
    serverId,
    {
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
            ? formatError(streamErr, 'Console stream disconnected — reconnecting')
            : 'Console stream disconnected — reconnecting'
        setConsoleError(detail)
        if (!consoleErrorNotifiedRef.current) {
          consoleErrorNotifiedRef.current = true
          toast.error('Console stream disconnected — reconnecting automatically')
        }
      },
    },
    hasServerId,
  )

  usePanelSubscription(
    { serverIds: hasServerId ? [serverId] : [], enabled: hasServerId },
    {
      onServerStatus: (data) => {
        if (data.serverId !== serverId) return
        queryClient.setQueryData<NormalizedServer<ServerDetailResponse> | undefined>(
          ['server', serverId],
          (current) => {
            if (!current) return current
            const patched = patchServerDesiredStatus(current, data.status)
            return withBootDurationFromStatus(patched, data.bootDurationMs)
          },
        )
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
        queryClient.setQueryData<NormalizedServer<ServerDetailResponse> | undefined>(
          ['server', serverId],
          (current) => {
            if (!current) return current
            return {
              ...current,
              currentPlayers: stats.players,
              liveStats: stats,
            }
          },
        )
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
    if (!server) return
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
    } catch (err: unknown) {
      toast.error(
        `Failed to ${action} server: ${formatError(getApiErrorMessage(err, `Failed to ${action} server`))}`,
      )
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
    } catch (err: unknown) {
      const message =
        err instanceof ConnectError
          ? formatError(err, 'Failed to send command')
          : err instanceof Error
            ? formatError(err, 'Failed to send command')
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
    } catch (err: unknown) {
      toast.error(
        `Failed to clear console: ${formatError(getApiErrorMessage(err, 'Failed to clear console'))}`,
      )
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
    } catch (err: unknown) {
      toast.error(
        `Failed to update advanced settings: ${formatError(getApiErrorMessage(err, 'Failed to update advanced settings'))}`,
      )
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
      <EmptyView
        icon={AlertTriangle}
        title="Failed to load server"
        description={formatError(
          getApiErrorMessage(error, 'Unable to load server details'),
          'Unable to load server details',
        )}
        action={
          <div className="flex items-center gap-2">
            <ActionButton
              variant="secondary"
              size="sm"
              leadingIcon={<RefreshCw size={14} strokeWidth={1.5} />}
              onClick={() => void refetch()}
            >
              Retry
            </ActionButton>
            <ActionButton variant="ghost" size="sm" asChild>
              <Link href="/servers">Back to Servers</Link>
            </ActionButton>
          </div>
        }
      />
    )
  }

  if (!server) {
    return (
      <EmptyView
        title="Server not found"
        action={
          <ActionButton variant="secondary" size="sm" asChild>
            <Link href="/servers">Back to Servers</Link>
          </ActionButton>
        }
      />
    )
  }

  const displayStatus = getServerDisplayStatus(server)
  const displayRaw = getServerDisplayStatusRaw(server)
  const statusLabel = formatServerStatusLabel(displayRaw ?? displayStatus)
  const statusVisual = getServerStatusVisual(displayStatus, displayRaw)
  const connectionAddress = `${server.hostname ?? 'localhost'}:${server.port}`
  const isGroupManaged = server.managementType === ServerManagementType.GROUP
  const canMutateFiles = !isGroupManaged && checkPermission('servers.update')
  const playerCount = liveStats?.players ?? server.currentPlayers ?? 0
  const allocatedMiB = server.memory || 1024
  const memoryDisplay =
    liveStats && displayStatus === ServerStatus.RUNNING
      ? formatMemoryRatio(liveStats.memory, allocatedMiB)
      : formatMemoryMiB(allocatedMiB)
  const softwareLabel =
    server.software != null ? getServerSoftwareLabel(server.software) : undefined
  const runtimeLabel = [softwareLabel, server.version].filter(Boolean).join(' ')
  const tpsValue =
    typeof liveStats?.tps === 'number' && Number.isFinite(liveStats.tps)
      ? `${liveStats.tps.toFixed(1)} TPS`
      : null
  const msptValue =
    typeof liveStats?.mspt === 'number' && Number.isFinite(liveStats.mspt)
      ? `${liveStats.mspt.toFixed(1)} ms MSPT`
      : null

  const visibleTabs = SERVER_DETAIL_TABS.filter((tabId) => tabId !== 'proxy' || showProxyTab)

  return (
    <div className="space-y-4">
      <ServerContextRail
        serverId={serverId}
        enabled={hasServerId && Boolean(server)}
        hostname={server.hostname}
        port={server.port}
        nodeId={server.nodeId}
        nodeName={server.nodeName}
        runtimeLabel={runtimeLabel || undefined}
        uptimeSeconds={displayStatus === ServerStatus.RUNNING ? liveStats?.uptime : null}
        templateName={server.template?.name}
        groupName={server.group?.name}
        proxyInfo={proxyParents[0] ?? null}
      />

      {isGroupManaged && (
        <InlineNotice
          tone="active"
          title={
            <span className="inline-flex flex-wrap items-center gap-2">
              <span>Group-Managed Server</span>
              {server.group && (
                <Tag tone="neutral">
                  <Layers size={12} strokeWidth={1.5} aria-hidden="true" />
                  {server.group.name}
                </Tag>
              )}
            </span>
          }
          description={
            <>
              This server is managed by an auto-scaling group. Configuration changes must be made
              through{' '}
              {server.groupId ? (
                <Link
                  href={`/servers?groupId=${server.groupId}`}
                  className="text-[var(--ae-accent)] underline underline-offset-2"
                >
                  group settings
                </Link>
              ) : (
                'group settings'
              )}
              . Files are temporary and reset when recycled
            </>
          }
        />
      )}

      {/* Server Detail Header */}
      <div className="space-y-2.5">
        <nav
          aria-label="Breadcrumb"
          className="flex items-center gap-1.5 text-[0.75rem] text-[var(--ae-text-muted)]"
        >
          <Link
            href="/servers"
            className="transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
          >
            Servers
          </Link>
          <ChevronRight size={12} strokeWidth={1.5} aria-hidden="true" />
          <span className="truncate font-mono font-medium text-[var(--ae-text-primary)]">
            {server.name}
          </span>
        </nav>

        <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
          <div className="min-w-0 space-y-2">
            <div className="flex flex-wrap items-center gap-2.5">
              <h1 className="truncate font-mono text-[var(--ae-type-title)] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
                {server.name}
              </h1>
              <StatusMark variant="tag" tone={statusVisual.markTone} label={statusLabel} />
              {runtimeLabel ? (
                <span className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
                  {runtimeLabel}
                </span>
              ) : null}
            </div>

            <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[0.8125rem] text-[var(--ae-text-secondary)]">
              <span className="font-mono tabular-nums text-[var(--ae-text-primary)]">
                {playerCount} / {server.maxPlayers || 20}{' '}
                <span className="font-sans text-[var(--ae-text-muted)]">players</span>
              </span>
              <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                ·
              </span>
              <span className="font-mono tabular-nums text-[var(--ae-text-primary)]">
                {memoryDisplay}{' '}
                <span className="font-sans text-[var(--ae-text-muted)]">memory</span>
              </span>
              {tpsValue && (
                <>
                  <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                    ·
                  </span>
                  <span className="font-mono tabular-nums text-[var(--ae-text-primary)]">
                    {tpsValue}
                  </span>
                </>
              )}
              {msptValue && (
                <>
                  <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                    ·
                  </span>
                  <span className="font-mono tabular-nums text-[var(--ae-text-primary)]">
                    {msptValue}
                  </span>
                </>
              )}
              <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                ·
              </span>
              <span className="inline-flex items-center gap-1 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-primary)]">
                {connectionAddress}
                <InlineCopyButton value={connectionAddress} label="Copy address" />
              </span>
              {server.nodeId ? (
                <>
                  <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                    ·
                  </span>
                  <Link
                    href={`/nodes/${server.nodeId}`}
                    className="font-mono text-[0.75rem] text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] hover:underline"
                  >
                    {server.nodeName || 'Node'}
                  </Link>
                </>
              ) : null}
              {server.type != null ? (
                <>
                  <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                    ·
                  </span>
                  <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
                    {getServerTypeLabel(server.type)}
                  </span>
                </>
              ) : null}
              {server.template?.name ? (
                <>
                  <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                    ·
                  </span>
                  <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
                    {server.template.name}
                  </span>
                </>
              ) : null}
              {displayStatus === ServerStatus.RUNNING && liveStats ? (
                <>
                  <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                    ·
                  </span>
                  <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                    Up {formatDuration(liveStats.uptime)}
                  </span>
                </>
              ) : null}
            </div>

            <ResourceTagEditor resourceType="servers" resourceId={serverId} canEdit={canEditTags} />
          </div>

          <div className="flex shrink-0 flex-wrap items-center gap-2 sm:justify-end">
            <RefreshButton iconOnly onRefresh={() => refetch()} />
            {renderLifecycleControls({
              isGroupManaged,
              displayStatus,
              displayRaw,
              pendingAction,
              onAction: (action) => void handleAction(action),
            })}
            {displayStatus === ServerStatus.RUNNING && (
              <ActionButton
                variant="secondary"
                size="sm"
                disabled={pendingAction !== null}
                leadingIcon={<LogOut size={14} strokeWidth={1.5} />}
                onClick={() => setGracefulDialogAction('restart')}
              >
                Graceful drain
              </ActionButton>
            )}

            <DropdownMenuPrimitive.Root>
              <DropdownMenuPrimitive.Trigger asChild>
                <ActionButton
                  variant="secondary"
                  size="sm"
                  className="h-7 w-7 p-0"
                  aria-label="More server actions"
                >
                  <MoreHorizontal size={15} strokeWidth={1.5} aria-hidden="true" />
                </ActionButton>
              </DropdownMenuPrimitive.Trigger>
              <DropdownMenuPrimitive.Portal>
                <DropdownMenuPrimitive.Content
                  align="end"
                  sideOffset={4}
                  className={DROPDOWN_CONTENT_CLASS}
                >
                  {!isGroupManaged && (
                    <DropdownMenuPrimitive.Item
                      className={DROPDOWN_ITEM_CLASS}
                      onSelect={() => setEditOpen(true)}
                    >
                      <Pencil size={14} strokeWidth={1.5} aria-hidden="true" />
                      Edit server
                    </DropdownMenuPrimitive.Item>
                  )}
                  {displayStatus === ServerStatus.RUNNING && (
                    <>
                      {!isGroupManaged && (
                        <DropdownMenuPrimitive.Separator className={DROPDOWN_SEPARATOR_CLASS} />
                      )}
                      <DropdownMenuPrimitive.Item
                        className={DROPDOWN_ITEM_CLASS}
                        onSelect={() => setGracefulDialogAction('restart')}
                      >
                        <LogOut size={14} strokeWidth={1.5} aria-hidden="true" />
                        Graceful restart (drain)
                      </DropdownMenuPrimitive.Item>
                      {!isGroupManaged && (
                        <DropdownMenuPrimitive.Item
                          className={DROPDOWN_ITEM_CLASS}
                          onSelect={() => setGracefulDialogAction('stop')}
                        >
                          <LogOut size={14} strokeWidth={1.5} aria-hidden="true" />
                          Graceful stop (drain)
                        </DropdownMenuPrimitive.Item>
                      )}
                    </>
                  )}
                  {(displayStatus === ServerStatus.RUNNING ||
                    displayStatus === ServerStatus.STOPPING) && (
                    <>
                      {(!isGroupManaged || displayStatus === ServerStatus.RUNNING) && (
                        <DropdownMenuPrimitive.Separator className={DROPDOWN_SEPARATOR_CLASS} />
                      )}
                      <DropdownMenuPrimitive.Item
                        className={cn(
                          DROPDOWN_ITEM_CLASS,
                          'border border-[var(--ae-status-fault)]/40 text-[var(--ae-status-fault)]',
                        )}
                        onSelect={() => setKillConfirmOpen(true)}
                      >
                        <OctagonX size={14} strokeWidth={1.5} aria-hidden="true" />
                        Force stop
                      </DropdownMenuPrimitive.Item>
                    </>
                  )}
                  {!isGroupManaged && (
                    <>
                      <DropdownMenuPrimitive.Separator className={DROPDOWN_SEPARATOR_CLASS} />
                      <DropdownMenuPrimitive.Item
                        className={cn(DROPDOWN_ITEM_CLASS, 'text-[var(--ae-status-fault)]')}
                        onSelect={() => setDeleteOpen(true)}
                      >
                        <Trash2 size={14} strokeWidth={1.5} aria-hidden="true" />
                        Delete server
                      </DropdownMenuPrimitive.Item>
                    </>
                  )}
                </DropdownMenuPrimitive.Content>
              </DropdownMenuPrimitive.Portal>
            </DropdownMenuPrimitive.Root>
          </div>
        </div>
      </div>

      {/* Horizontal Tabs with 1px hairline + flush hover-expanding Sightline */}
      <div className="space-y-4">
        <div
          role="tablist"
          aria-label="Server sections"
          className="flex items-center gap-5 overflow-x-auto border-b border-[var(--ae-border-subtle)]"
        >
          {visibleTabs.map((tabId) => {
            const active = activeTab === tabId
            return (
              <button
                key={tabId}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setActiveTab(tabId)}
                className={cn(
                  'ae-sightline-host relative pb-2.5 pt-1 text-[0.8125rem] font-medium whitespace-nowrap',
                  'transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  active
                    ? 'text-[var(--ae-text-primary)]'
                    : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                {TAB_LABELS[tabId]}
                {active ? (
                  <span className="pointer-events-none absolute inset-x-0 bottom-[-1px] flex justify-center">
                    <Sightline orientation="horizontal" tone="accent" />
                  </span>
                ) : null}
              </button>
            )
          })}
        </div>

        <div role="tabpanel" hidden={activeTab !== 'console'}>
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
        </div>

        {activeTab === 'files' && (
          <div role="tabpanel">
            <ServerFilesPanel
              serverId={serverId}
              canMutate={canMutateFiles}
              isGroupManaged={isGroupManaged}
            />
          </div>
        )}

        {activeTab === 'config' && (
          <div role="tabpanel">
            <ConfigTab
              serverId={serverId}
              software={server.software}
              isRunning={
                displayStatus === ServerStatus.RUNNING || displayStatus === ServerStatus.STARTING
              }
              behindProxy={behindProxy}
            />
          </div>
        )}

        {activeTab === 'advanced' && (
          <div role="tabpanel">
            <AdvancedTab
              isGroupManaged={isGroupManaged}
              groupId={server.groupId}
              settings={advancedSettings}
              onSettingsChange={setAdvancedSettings}
              onSubmit={handleSaveAdvanced}
              isSaving={isSavingAdvanced}
            />
          </div>
        )}

        {activeTab === 'backups' && (
          <div role="tabpanel">
            <SnapshotsTab serverId={serverId} />
          </div>
        )}

        {activeTab === 'metrics' && (
          <div role="tabpanel">
            <MetricsTab
              serverId={serverId}
              serverStatus={displayStatus}
              allocatedMemoryMb={server.memory || 1024}
              lastBootDurationMs={server.lastBootDurationMs}
              initialStats={
                liveStats ?? (server.liveStats ? liveStatsToPoint(server.liveStats) : null)
              }
            />
          </div>
        )}

        {activeTab === 'activity' && (
          <div role="tabpanel">
            <ActivityTab serverId={serverId} />
          </div>
        )}

        {activeTab === 'access' && (
          <div role="tabpanel">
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
          </div>
        )}

        {showProxyTab && (
          <div role="tabpanel" hidden={activeTab !== 'proxy'}>
            <ProxyTab serverId={serverId} software={server.software} />
          </div>
        )}
      </div>

      <EditServerDialog
        server={server as unknown as Server}
        open={editOpen}
        onOpenChange={setEditOpen}
      />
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

      <ConfirmModal
        open={killConfirmOpen}
        onOpenChange={setKillConfirmOpen}
        title="Force stop server?"
        description="This immediately terminates the server process without a graceful shutdown. Use only when stop is stuck"
        confirmLabel="Force stop"
        metadata={[
          { label: 'Server', value: server.name },
          { label: 'Players', value: `${playerCount}/${server.maxPlayers || 20}` },
        ]}
        onConfirm={() => {
          setKillConfirmOpen(false)
          void handleAction('kill')
        }}
      />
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
