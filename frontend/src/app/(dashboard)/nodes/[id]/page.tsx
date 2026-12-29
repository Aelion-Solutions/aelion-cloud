'use client'

import { Suspense, useCallback, useMemo, useState } from 'react'
import Link from 'next/link'
import { useParams, usePathname, useRouter } from 'next/navigation'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as DropdownMenu from '@radix-ui/react-dropdown-menu'
import * as TabsPrimitive from '@radix-ui/react-tabs'
import {
  ArrowLeft,
  ArrowUpRight,
  Ban,
  Boxes,
  Cpu,
  Droplets,
  ExternalLink,
  Globe,
  HardDrive,
  Key,
  MemoryStick,
  Network,
  Pencil,
  RotateCcw,
  Server,
  Settings,
  Shield,
  ShieldAlert,
  ShieldCheck,
  SlidersHorizontal,
  Terminal,
  Trash2,
  Undo2,
  WifiOff,
} from 'lucide-react'
import { toast } from 'sonner'
import { formatDuration, formatServerStatusLabel, ServerStatus } from '@aelion/shared'
import type { ApiResponse, Server as CloudServer } from '@aelion/shared'
import { api } from '@/lib/api'
import { formatDate, formatDateTime } from '@/lib/format-date'
import { formatError } from '@/lib/format-error'
import { formatMemoryMiB } from '@/lib/format-memory'
import { getNodeAllocatableDiskMb, getNodeAllocatableMemoryMb } from '@/lib/node-capacity'
import { resolveDynamicRouteParam } from '@/lib/route-param'
import { usePanelSubscription } from '@/lib/rpc'
import {
  getServerDisplayStatus,
  getServerDisplayStatusRaw,
  normalizeServersFromApi,
  type NormalizedServer,
} from '@/lib/server-normalize'
import { cn } from '@/lib/utils'
import { usePermission } from '@/hooks/use-permission'
import { useSessionTab } from '@/hooks/use-session-tab'
import { EditNodeDialog } from '@/components/dialogs/edit-node-dialog'
import { DeleteNodeDialog } from '@/components/dialogs/delete-node-dialog'
import { NodeAuthDialog } from '@/components/dialogs/node-auth-dialog'
import { NodeRemoteConfigDialog } from '@/components/dialogs/node-remote-config-dialog'
import { NodeMigrationDialog } from '@/components/dialogs/node-migration-dialog'
import { NodeResourcesDialog } from '@/components/dialogs/node-resources-dialog'
import { NodeDrainDialog, type NodeMaintenanceMode } from '@/components/dialogs/node-drain-dialog'
import { ForbiddenState, getRequestIdFromError, isForbiddenError } from '@/components/forbidden-state'
import { RefreshButton } from '@/components/refresh-button'
import {
  ActionButton,
  EmptyView,
  KeyValueRow,
  PageBand,
  Sightline,
  SkeletonBlock,
  StatusMark,
  Tag,
  type SightlineTone,
  type StatusTone,
} from '@/ui'
import type { NodeApiResponse } from '@/types'
import { buildNodeMetricStripItems } from './node-metric-strip'
import { NodeDrainStatusBanner } from './_components/node-drain-status-banner'
import { NodeMetricsPanel } from './_components/node-metrics-panel'

type NodeData = NodeApiResponse

const NODE_DETAIL_TABS = ['overview', 'hardware', 'servers', 'security'] as const

const MENU_ITEM_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-text-primary)] outline-none ' +
  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] ' +
  'data-[highlighted]:bg-[var(--ae-bg-elevated)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

const DANGER_ITEM_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-status-fault)] outline-none ' +
  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] ' +
  'data-[highlighted]:bg-[var(--ae-status-fault-soft)] data-[highlighted]:text-[var(--ae-status-fault-soft-fg)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

function formatSpeed(mhz: number): string {
  if (mhz >= 1000) return `${(mhz / 1000).toFixed(2)} GHz`
  return `${mhz} MHz`
}

function toUsagePercent(total?: number, available?: number): number {
  if (!total || total <= 0 || available === undefined) return 0
  return Math.max(0, Math.min(100, ((total - available) / total) * 100))
}

function getServerLineTone(status: number, rawStatus?: string | null): SightlineTone {
  if (rawStatus === 'provisioning') return 'active'
  if (status === ServerStatus.RUNNING) return 'live'
  if (status === ServerStatus.CRASHED || status === ServerStatus.ERROR) return 'fault'
  if (
    status === ServerStatus.STARTING ||
    status === ServerStatus.STOPPING ||
    status === ServerStatus.RESTARTING
  ) {
    return 'warn'
  }
  return 'muted'
}

function getServerStatusTagTone(status: number, rawStatus?: string | null): StatusTone {
  if (rawStatus === 'provisioning') return 'active'
  if (status === ServerStatus.RUNNING) return 'live'
  if (status === ServerStatus.CRASHED || status === ServerStatus.ERROR) return 'fault'
  if (
    status === ServerStatus.STARTING ||
    status === ServerStatus.STOPPING ||
    status === ServerStatus.RESTARTING
  ) {
    return 'warn'
  }
  return 'neutral'
}

function SurfaceSection({
  title,
  description,
  icon,
  children,
}: {
  title: string
  description?: string
  icon?: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <section className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
      <div className="border-b border-[var(--ae-border-subtle)] px-5 py-3.5">
        <div className="flex items-center gap-2">
          {icon ? (
            <span className="inline-flex text-[var(--ae-text-muted)]" aria-hidden="true">
              {icon}
            </span>
          ) : null}
          <h2 className="text-[0.9375rem] font-medium leading-5 text-[var(--ae-text-primary)]">
            {title}
          </h2>
        </div>
        {description ? (
          <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">{description}</p>
        ) : null}
      </div>
      <div className="px-5 py-4">{children}</div>
    </section>
  )
}

function NodeDetailContent() {
  const params = useParams<{ id: string }>()
  const pathname = usePathname()
  const id = resolveDynamicRouteParam(params.id, pathname, 'nodes')
  const hasNodeId = Boolean(id)
  const router = useRouter()
  const queryClient = useQueryClient()
  const { checkPermission } = usePermission()

  const canUpdate = checkPermission('nodes.update')
  const canDelete = checkPermission('nodes.delete')
  const canReadServers = checkPermission('servers.read')
  const canCreateServers = checkPermission('servers.create')

  const [editOpen, setEditOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [authOpen, setAuthOpen] = useState(false)
  const [configOpen, setConfigOpen] = useState(false)
  const [migrationOpen, setMigrationOpen] = useState(false)
  const [resourcesOpen, setResourcesOpen] = useState(false)
  const [maintenanceMode, setMaintenanceMode] = useState<NodeMaintenanceMode | null>(null)
  const [activeTab, setActiveTab] = useSessionTab('aelion-node-tab', id, 'overview', {
    allowedTabs: NODE_DETAIL_TABS,
  })

  const undrainMutation = useMutation({
    mutationFn: async () => {
      await api.post(`/api/nodes/${encodeURIComponent(id)}/drain/stop`)
    },
    onSuccess: () => {
      toast.success('Node undrained — accepting new server placements')
      void queryClient.invalidateQueries({ queryKey: ['node', id] })
      void queryClient.invalidateQueries({ queryKey: ['node-drain-status', id] })
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
    },
    onError: (err) => {
      toast.error(formatError(err, 'Failed to undrain node'))
    },
  })

  const { data: node, isLoading, isError, error, refetch, isFetching } = useQuery({
    queryKey: ['node', id],
    enabled: hasNodeId,
    queryFn: async () => {
      const response = await api.get(`/api/nodes/${id}`)
      return response.data.data as NodeData
    },
    refetchInterval: 10000,
  })

  const selectNodeServers = useCallback(
    (all: NormalizedServer<CloudServer>[]) => all.filter((server) => server.nodeId === id),
    [id],
  )
  const { data: servers = [] } = useQuery({
    // The shared list, which live events keep up to date, deletions included.
    queryKey: ['servers'],
    enabled: hasNodeId && canReadServers,
    queryFn: async (): Promise<NormalizedServer<CloudServer>[]> => {
      const response = await api.get<ApiResponse<CloudServer[]>>('/api/servers')
      return normalizeServersFromApi(response.data.data)
    },
    select: selectNodeServers,
    staleTime: Infinity,
  })

  usePanelSubscription(
    { nodeIds: hasNodeId ? [id] : [], enabled: hasNodeId },
    {
      onNodeStatus: (data) => {
        if (data.nodeId === id) {
          void queryClient.invalidateQueries({ queryKey: ['node', id] })
        }
      },
      onNodeHeartbeat: (heartbeat) => {
        if (heartbeat.nodeId === id) {
          void queryClient.invalidateQueries({ queryKey: ['node', id] })
        }
      },
      onNodeHardware: () => {
        void queryClient.invalidateQueries({ queryKey: ['node', id] })
      },
      onNodeConnected: (nodeId) => {
        if (nodeId === id) {
          void queryClient.invalidateQueries({ queryKey: ['node', id] })
        }
      },
      onNodeDisconnected: (nodeId) => {
        if (nodeId === id) {
          void queryClient.invalidateQueries({ queryKey: ['node', id] })
        }
      },
    },
  )

  const resourceUsage = useMemo(() => {
    if (!node) return { cpu: 0, memory: 0, disk: 0 }
    const { resources, allocatedResources } = node
    const cpuAllocated = Math.max(0, allocatedResources.cpu)
    const memoryAllocated = Math.max(0, allocatedResources.memory)
    const diskAllocated = Math.max(0, allocatedResources.disk)
    const allocatableMemory = getNodeAllocatableMemoryMb(node)
    const allocatableDisk = getNodeAllocatableDiskMb(node)
    return {
      cpu: resources.cpu > 0 ? Math.min(100, (cpuAllocated / resources.cpu) * 100) : 0,
      memory: allocatableMemory > 0 ? Math.min(100, (memoryAllocated / allocatableMemory) * 100) : 0,
      disk: allocatableDisk > 0 ? Math.min(100, (diskAllocated / allocatableDisk) * 100) : 0,
    }
  }, [node])

  const serverStats = useMemo(() => {
    return {
      total: servers.length,
      running: servers.filter((s) => getServerDisplayStatus(s) === ServerStatus.RUNNING).length,
      stopped: servers.filter((s) => getServerDisplayStatus(s) === ServerStatus.STOPPED).length,
      crashed: servers.filter((s) => {
        const displayStatus = getServerDisplayStatus(s)
        return displayStatus === ServerStatus.CRASHED || displayStatus === ServerStatus.ERROR
      }).length,
      totalPlayers: servers.reduce(
        (sum, s) => sum + (s.currentPlayers ?? 0),
        0,
      ),
      maxPlayers: servers.reduce((sum, s) => sum + (s.maxPlayers ?? 0), 0),
    }
  }, [servers])

  const liveMemoryUsage = useMemo(
    () => toUsagePercent(node?.hardware?.memory?.total, node?.hardware?.memory?.available),
    [node?.hardware?.memory?.available, node?.hardware?.memory?.total],
  )

  const liveDiskUsage = useMemo(
    () => toUsagePercent(node?.hardware?.storage?.total, node?.hardware?.storage?.available),
    [node?.hardware?.storage?.available, node?.hardware?.storage?.total],
  )

  const metricStripItems = useMemo(() => {
    if (!node) return []
    return buildNodeMetricStripItems({
      node,
      serverStats,
      resourceUsage,
      liveMemoryUsage,
      liveDiskUsage,
    })
  }, [node, serverStats, resourceUsage, liveMemoryUsage, liveDiskUsage])

  if (!hasNodeId || isLoading) {
    return <NodeDetailSkeleton />
  }

  if (isError) {
    if (isForbiddenError(error)) {
      return (
        <div className="space-y-4">
          <ActionButton
            variant="ghost"
            size="sm"
            onClick={() => router.back()}
            leadingIcon={<ArrowLeft size={16} strokeWidth={1.5} />}
          >
            Back
          </ActionButton>
          <ForbiddenState
            resource="Node"
            requestId={getRequestIdFromError(error)}
            description="You don't have permission to view this node."
          />
        </div>
      )
    }

    return (
      <div className="space-y-4">
        <ActionButton
          variant="ghost"
          size="sm"
          onClick={() => router.back()}
          leadingIcon={<ArrowLeft size={16} strokeWidth={1.5} />}
        >
          Back
        </ActionButton>
        <EmptyView
          title="Failed to load node details"
          description={formatError(error, 'Unable to load node details')}
          action={
            <RefreshButton onRefresh={() => refetch()} isRefreshing={isFetching} label="Retry" />
          }
        />
      </div>
    )
  }

  if (!node) {
    return (
      <div className="space-y-4">
        <ActionButton
          variant="ghost"
          size="sm"
          onClick={() => router.back()}
          leadingIcon={<ArrowLeft size={16} strokeWidth={1.5} />}
        >
          Back
        </ActionButton>
        <EmptyView title="Node not found" />
      </div>
    )
  }

  const authStatus = node.isRegistered
    ? node.isLocked
      ? 'locked'
      : 'registered'
    : 'unregistered'

  const tabItems = [
    { value: 'overview', label: 'Overview' },
    { value: 'hardware', label: 'Hardware' },
    { value: 'servers', label: `Servers (${servers.length})` },
    { value: 'security', label: 'Security' },
  ] as const

  return (
    <div className="space-y-4">
      <PageBand
        breadcrumbs={[
          { label: 'Nodes', href: '/nodes' },
          { label: node.name },
        ]}
        title={node.name}
        meta={
          <div className="flex flex-wrap items-center gap-1.5">
            <StatusMark
              variant="tag"
              tone={node.isConnected ? 'live' : 'neutral'}
              label={node.isConnected ? 'Connected' : 'Offline'}
            />
            {node.isDraining || node.liveStatus === 'maintenance' ? (
              <StatusMark variant="tag" tone="warn" label="Draining" />
            ) : null}
            {authStatus === 'locked' ? (
              <StatusMark variant="tag" tone="fault" label="Locked" />
            ) : null}
          </div>
        }
        description={
          <span className="inline-flex flex-wrap items-center gap-1.5 font-mono text-[0.8125rem] text-[var(--ae-text-muted)]">
            <Globe size={14} strokeWidth={1.5} aria-hidden="true" />
            <span>{node.hostname}</span>
            {node.location ? <span>· {node.location}</span> : null}
          </span>
        }
        actions={
          <div className="flex items-center gap-2">
            <RefreshButton iconOnly onRefresh={() => refetch()} isRefreshing={isFetching} />

            <DropdownMenu.Root>
              <DropdownMenu.Trigger asChild>
                <ActionButton
                  variant="outline"
                  size="md"
                  leadingIcon={<Settings size={15} strokeWidth={1.5} />}
                >
                  Actions
                </ActionButton>
              </DropdownMenu.Trigger>

              <DropdownMenu.Portal>
                <DropdownMenu.Content
                  align="end"
                  sideOffset={4}
                  className="z-50 w-52 overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-1 text-[var(--ae-text-primary)] shadow-md"
                >
                  <DropdownMenu.Item
                    onSelect={() => setResourcesOpen(true)}
                    disabled={!canUpdate}
                    className={MENU_ITEM_CLASS}
                  >
                    <SlidersHorizontal size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                    Resource limits
                  </DropdownMenu.Item>
                  <DropdownMenu.Item
                    onSelect={() => setMaintenanceMode('cordon')}
                    disabled={!canUpdate}
                    className={MENU_ITEM_CLASS}
                  >
                    <Ban size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                    Cordon node
                  </DropdownMenu.Item>
                  <DropdownMenu.Item
                    onSelect={() => setMaintenanceMode('drain')}
                    disabled={!canUpdate}
                    className={MENU_ITEM_CLASS}
                  >
                    <Droplets size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                    Drain (evacuate)
                  </DropdownMenu.Item>
                  {node.isDraining || node.liveStatus === 'maintenance' ? (
                    <DropdownMenu.Item
                      onSelect={() => undrainMutation.mutate()}
                      disabled={!canUpdate || undrainMutation.isPending}
                      className={MENU_ITEM_CLASS}
                    >
                      <Undo2 size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                      Undrain node
                    </DropdownMenu.Item>
                  ) : null}

                  <DropdownMenu.Separator className="my-1 h-px bg-[var(--ae-border-subtle)]" />

                  <DropdownMenu.Item
                    onSelect={() => setAuthOpen(true)}
                    disabled={!canUpdate}
                    className={MENU_ITEM_CLASS}
                  >
                    <Key size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                    Authentication
                  </DropdownMenu.Item>
                  <DropdownMenu.Item
                    onSelect={() => setConfigOpen(true)}
                    disabled={!canUpdate || !node.isConnected}
                    className={MENU_ITEM_CLASS}
                  >
                    <Terminal size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                    Remote config
                  </DropdownMenu.Item>
                  <DropdownMenu.Item
                    onSelect={() => setMigrationOpen(true)}
                    disabled={!canUpdate}
                    className={MENU_ITEM_CLASS}
                  >
                    <RotateCcw size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                    Machine migration
                  </DropdownMenu.Item>

                  <DropdownMenu.Separator className="my-1 h-px bg-[var(--ae-border-subtle)]" />

                  <DropdownMenu.Item
                    onSelect={() => setEditOpen(true)}
                    disabled={!canUpdate}
                    className={MENU_ITEM_CLASS}
                  >
                    <Pencil size={14} strokeWidth={1.5} className="shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
                    Edit node
                  </DropdownMenu.Item>
                  <DropdownMenu.Item
                    onSelect={() => setDeleteOpen(true)}
                    disabled={!canDelete}
                    className={DANGER_ITEM_CLASS}
                  >
                    <Trash2 size={14} strokeWidth={1.5} className="shrink-0" aria-hidden="true" />
                    Delete node
                  </DropdownMenu.Item>
                </DropdownMenu.Content>
              </DropdownMenu.Portal>
            </DropdownMenu.Root>
          </div>
        }
      />

      <NodeDrainStatusBanner
        nodeId={id}
        isDraining={Boolean(node.isDraining) || node.liveStatus === 'maintenance'}
        canUpdate={canUpdate}
        onOpenDrainDialog={() => setMaintenanceMode('drain')}
      />

      {/* Tabular metric strip — balanced 3x3 for 9 metrics (or 1x4 for 4 base metrics), zero orphan empty slots */}
      <dl
        className={cn(
          'grid grid-cols-2 gap-px overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-border-subtle)]',
          metricStripItems.length <= 4 || metricStripItems.length % 4 === 0
            ? 'lg:grid-cols-4'
            : 'sm:grid-cols-3',
        )}
      >
        {metricStripItems.map((item) => {
          const Icon = item.icon
          const toneClass =
            item.tone === 'warning'
              ? 'text-[var(--ae-status-warn)]'
              : item.tone === 'destructive'
                ? 'text-[var(--ae-status-fault)]'
                : item.tone === 'success'
                  ? 'text-[var(--ae-status-live)]'
                  : 'text-[var(--ae-text-primary)]'
          return (
            <div
              key={item.key}
              className="flex items-start justify-between gap-2 bg-[var(--ae-bg-surface)] px-4 py-3"
            >
              <div className="min-w-0">
                <dd className={cn('truncate font-mono text-[1rem] font-medium tabular-nums', toneClass)}>
                  {item.value}
                </dd>
                <dt className="mt-0.5 truncate text-[0.75rem] text-[var(--ae-text-muted)]">
                  {item.label}
                </dt>
              </div>
              <Icon size={15} strokeWidth={1.5} className="mt-0.5 shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true" />
            </div>
          )
        })}
      </dl>

      {/* Main Content Tabs with 1px baseline hairline + flush hover-expanding Sightline */}
      <TabsPrimitive.Root value={activeTab} onValueChange={setActiveTab} className="space-y-4">
        <TabsPrimitive.List className="flex items-center gap-5 overflow-x-auto border-b border-[var(--ae-border-subtle)]">
          {tabItems.map((tab) => {
            const active = activeTab === tab.value
            return (
              <TabsPrimitive.Trigger
                key={tab.value}
                value={tab.value}
                className={cn(
                  'ae-sightline-host ae-hit-target relative pb-2.5 pt-1 text-[0.875rem] font-medium whitespace-nowrap outline-none',
                  'transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  active
                    ? 'text-[var(--ae-text-primary)]'
                    : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                {tab.label}
                <span className="pointer-events-none absolute inset-x-0 bottom-0 flex justify-center">
                  <Sightline orientation="horizontal" tone="accent" active={active} />
                </span>
              </TabsPrimitive.Trigger>
            )
          })}
        </TabsPrimitive.List>

        {/* Overview Tab */}
        <TabsPrimitive.Content value="overview" className="space-y-4 outline-none">
          <NodeMetricsPanel nodeId={id} node={node} />

          <SurfaceSection
            title="Node information"
            description="Configuration and metadata"
          >
            <div>
              <KeyValueRow label="Node ID" value={node.id} mono copyValue={node.id} />
              <KeyValueRow label="Hostname" value={node.hostname} mono />
              <KeyValueRow label="Location" value={node.location || 'Not specified'} />
              <KeyValueRow label="Created" value={formatDate(node.createdAt)} mono />
              <KeyValueRow
                label="SFTP"
                value={
                  node.sftp ? (
                    <div className="space-y-0.5 text-right">
                      <div>
                        {node.sftp.enabled
                          ? node.sftp.listening
                            ? `Listening on ${node.sftp.port}`
                            : `Enabled, not listening (${node.sftp.port})`
                          : 'Disabled on daemon'}
                      </div>
                      {node.sftp.fingerprint ? (
                        <code className="block max-w-[240px] truncate font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                          {node.sftp.fingerprint}
                        </code>
                      ) : null}
                    </div>
                  ) : (
                    'No heartbeat yet'
                  )
                }
              />
              {node.tags.length > 0 ? (
                <KeyValueRow
                  label="Tags"
                  value={
                    <span className="flex flex-wrap justify-end gap-1">
                      {node.tags.map((tag) => (
                        <Tag key={tag} tone="neutral">
                          {tag}
                        </Tag>
                      ))}
                    </span>
                  }
                />
              ) : null}
            </div>
          </SurfaceSection>
        </TabsPrimitive.Content>

        {/* Hardware Tab */}
        <TabsPrimitive.Content value="hardware" className="space-y-4 outline-none">
          {!node.hardware ? (
            <EmptyView
              icon={WifiOff}
              title="Hardware information unavailable"
              description={
                node.isConnected
                  ? 'Waiting for daemon to report hardware data'
                  : 'Connect the daemon to see hardware details'
              }
            />
          ) : (
            <div className="grid gap-4 md:grid-cols-2">
              <SurfaceSection title="Processor" icon={<Cpu size={16} strokeWidth={1.5} />}>
                <KeyValueRow label="Model" value={node.hardware.cpu?.model || 'Unknown'} />
                <KeyValueRow label="Cores" value={node.hardware.cpu?.cores ?? 'N/A'} mono />
                <KeyValueRow label="Threads" value={node.hardware.cpu?.threads ?? 'N/A'} mono />
                <KeyValueRow
                  label="Base speed"
                  value={node.hardware.cpu?.speed ? formatSpeed(node.hardware.cpu.speed) : 'N/A'}
                  mono
                />
                <KeyValueRow
                  label="Architecture"
                  value={node.hardware.cpu?.architecture || 'N/A'}
                  mono
                />
              </SurfaceSection>

              <SurfaceSection title="Memory" icon={<MemoryStick size={16} strokeWidth={1.5} />}>
                <KeyValueRow
                  label="Total RAM"
                  value={
                    node.hardware.memory?.total
                      ? formatMemoryMiB(node.hardware.memory.total)
                      : 'N/A'
                  }
                  mono
                />
                <KeyValueRow
                  label="Available"
                  value={
                    node.hardware.memory?.available
                      ? formatMemoryMiB(node.hardware.memory.available)
                      : 'N/A'
                  }
                  mono
                />
                <KeyValueRow
                  label="Used"
                  value={
                    node.hardware.memory?.total && node.hardware.memory?.available
                      ? formatMemoryMiB(node.hardware.memory.total - node.hardware.memory.available)
                      : 'N/A'
                  }
                  mono
                />
                <KeyValueRow
                  label="Usage"
                  value={
                    node.hardware.memory?.total && node.hardware.memory?.available
                      ? `${Math.round(((node.hardware.memory.total - node.hardware.memory.available) / node.hardware.memory.total) * 100)}%`
                      : 'N/A'
                  }
                  mono
                />
                {node.hardware.memory?.type ? (
                  <KeyValueRow label="Type" value={node.hardware.memory.type} />
                ) : null}
              </SurfaceSection>

              <SurfaceSection title="Storage" icon={<HardDrive size={16} strokeWidth={1.5} />}>
                <KeyValueRow
                  label="Total space"
                  value={
                    node.hardware.storage?.total
                      ? formatMemoryMiB(node.hardware.storage.total)
                      : 'N/A'
                  }
                  mono
                />
                <KeyValueRow
                  label="Available"
                  value={
                    node.hardware.storage?.available
                      ? formatMemoryMiB(node.hardware.storage.available)
                      : 'N/A'
                  }
                  mono
                />
                <KeyValueRow
                  label="Used"
                  value={
                    node.hardware.storage?.total && node.hardware.storage?.available
                      ? formatMemoryMiB(node.hardware.storage.total - node.hardware.storage.available)
                      : 'N/A'
                  }
                  mono
                />
                {node.hardware.storage?.path ? (
                  <KeyValueRow label="Data path" value={node.hardware.storage.path} mono />
                ) : null}
                {node.hardware.storage?.type ? (
                  <KeyValueRow label="Type" value={node.hardware.storage.type} />
                ) : null}
              </SurfaceSection>

              <SurfaceSection title="System" icon={<Globe size={16} strokeWidth={1.5} />}>
                <KeyValueRow label="Operating system" value={node.hardware.system?.os || 'N/A'} />
                <KeyValueRow
                  label="Hostname"
                  value={node.hardware.system?.hostname || node.hostname}
                  mono
                />
                {node.hardware.system?.kernel ? (
                  <KeyValueRow label="Kernel" value={node.hardware.system.kernel} mono />
                ) : null}
                <KeyValueRow
                  label="System uptime"
                  value={
                    node.hardware.system?.uptime
                      ? formatDuration(node.hardware.system.uptime)
                      : 'N/A'
                  }
                  mono
                />
                {node.hardware.detectedAt ? (
                  <KeyValueRow
                    label="Last updated"
                    value={formatDateTime(node.hardware.detectedAt)}
                    mono
                  />
                ) : null}
              </SurfaceSection>

              {node.hardware.network?.interfaces && node.hardware.network.interfaces.length > 0 ? (
                <SurfaceSection
                  title="Network interfaces"
                  icon={<Network size={16} strokeWidth={1.5} />}
                >
                  <div className="space-y-2">
                    {node.hardware.network.interfaces
                      .filter((iface) => !iface.isInternal)
                      .map((iface, idx) => (
                        <div
                          key={`${iface.name}-${idx}`}
                          className="flex items-center justify-between gap-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2"
                        >
                          <div className="min-w-0">
                            <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                              {iface.name}
                            </p>
                            <p className="font-mono text-[0.75rem] text-[var(--ae-text-secondary)]">
                              {iface.ip}
                            </p>
                          </div>
                          {iface.mac ? (
                            <p className="font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                              {iface.mac}
                            </p>
                          ) : null}
                        </div>
                      ))}
                  </div>
                </SurfaceSection>
              ) : null}

              {node.hardware.java && node.hardware.java.length > 0 ? (
                <SurfaceSection
                  title="Java installations"
                  icon={<Boxes size={16} strokeWidth={1.5} />}
                >
                  <div className="space-y-2">
                    {node.hardware.java.map((java, idx) => (
                      <div
                        key={`${java.version}-${idx}`}
                        className="flex items-center justify-between gap-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2"
                      >
                        <div className="min-w-0">
                          <div className="flex items-center gap-2">
                            <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                              Java {java.version}
                            </p>
                            {java.isDefault ? <Tag tone="neutral">Default</Tag> : null}
                          </div>
                          <p className="text-[0.75rem] text-[var(--ae-text-muted)]">{java.vendor}</p>
                        </div>
                        <p
                          className="max-w-[200px] truncate font-mono text-[0.75rem] text-[var(--ae-text-muted)]"
                          title={java.path}
                        >
                          {java.path}
                        </p>
                      </div>
                    ))}
                  </div>
                </SurfaceSection>
              ) : null}
            </div>
          )}
        </TabsPrimitive.Content>

        {/* Servers Tab — status-colored left vertical indicator lines (NO redundant green dots!) */}
        <TabsPrimitive.Content value="servers" className="space-y-4 outline-none">
          {servers.length === 0 ? (
            <EmptyView
              icon={Server}
              title="No servers on this node yet"
              action={
                canCreateServers ? (
                  <ActionButton asChild variant="primary" size="sm">
                    <Link href="/servers">
                      Create server
                      <ArrowUpRight size={14} strokeWidth={1.5} aria-hidden="true" />
                    </Link>
                  </ActionButton>
                ) : undefined
              }
            />
          ) : (
            <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
              <div className="overflow-x-auto">
                <table className="w-full border-collapse text-left">
                  <caption className="sr-only">Servers deployed on {node.name}</caption>
                  <thead>
                    <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
                      <th scope="col" className="py-2.5 pl-6 pr-3 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                        Server
                      </th>
                      <th scope="col" className="px-3 py-2.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                        State
                      </th>
                      <th scope="col" className="hidden px-3 py-2.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)] sm:table-cell">
                        Port
                      </th>
                      <th scope="col" className="px-3 py-2.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                        Players
                      </th>
                      <th scope="col" className="hidden px-3 py-2.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)] md:table-cell">
                        Memory
                      </th>
                      <th scope="col" className="py-2.5 pl-3 pr-4 text-right text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                        Action
                      </th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[var(--ae-border-subtle)]">
                    {servers.map((server) => {
                      const displayStatus = getServerDisplayStatus(server)
                      const displayRaw = getServerDisplayStatusRaw(server)
                      const lineTone = getServerLineTone(displayStatus, displayRaw)
                      const tagTone = getServerStatusTagTone(displayStatus, displayRaw)
                      const statusLabel = formatServerStatusLabel(displayRaw ?? displayStatus)

                      return (
                        <tr
                          key={server.id}
                          className="ae-status-row transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                        >
                          <td className="relative py-3 pl-6 pr-3 align-middle">
                            <Sightline orientation="status-line" tone={lineTone} />
                            <Link
                              href={`/servers/${server.id}`}
                              className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)] hover:text-[var(--ae-accent)] hover:underline underline-offset-2"
                            >
                              {server.name}
                            </Link>
                          </td>
                          <td className="px-3 py-3 align-middle">
                            {tagTone === 'live' ? (
                              <span className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
                                {statusLabel}
                              </span>
                            ) : (
                              <StatusMark variant="tag" tone={tagTone} label={statusLabel} />
                            )}
                          </td>
                          <td className="hidden px-3 py-3 align-middle font-mono text-[0.8125rem] tabular-nums text-[var(--ae-text-secondary)] sm:table-cell">
                            {server.port}
                          </td>
                          <td className="px-3 py-3 align-middle font-mono text-[0.8125rem] tabular-nums text-[var(--ae-text-secondary)]">
                            {server.currentPlayers ?? 0}/{server.maxPlayers}
                          </td>
                          <td className="hidden px-3 py-3 align-middle font-mono text-[0.8125rem] tabular-nums text-[var(--ae-text-secondary)] md:table-cell">
                            {formatMemoryMiB(server.memory)}
                          </td>
                          <td className="py-3 pl-3 pr-4 text-right align-middle">
                            <ActionButton asChild variant="outline" size="sm">
                              <Link href={`/servers/${server.id}`}>
                                View
                                <ExternalLink size={12} strokeWidth={1.5} aria-hidden="true" />
                              </Link>
                            </ActionButton>
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </TabsPrimitive.Content>

        {/* Security Tab */}
        <TabsPrimitive.Content value="security" className="space-y-4 outline-none">
          <div className="grid gap-4 md:grid-cols-2">
            <SurfaceSection
              title="Authentication Status"
              icon={
                authStatus === 'registered' ? (
                  <ShieldCheck size={16} strokeWidth={1.5} className="text-[var(--ae-status-live)]" />
                ) : authStatus === 'locked' ? (
                  <ShieldAlert size={16} strokeWidth={1.5} className="text-[var(--ae-status-fault)]" />
                ) : (
                  <Shield size={16} strokeWidth={1.5} className="text-[var(--ae-status-warn)]" />
                )
              }
            >
              <div>
                <KeyValueRow
                  label="Registration"
                  value={
                    <StatusMark
                      variant="tag"
                      tone={node.isRegistered ? 'live' : 'neutral'}
                      label={node.isRegistered ? 'Registered' : 'Not registered'}
                    />
                  }
                />
                <KeyValueRow
                  label="Account status"
                  value={
                    <StatusMark
                      variant="tag"
                      tone={node.isLocked ? 'fault' : 'live'}
                      label={node.isLocked ? 'Locked' : 'Active'}
                    />
                  }
                />
                <KeyValueRow
                  label="Last authentication"
                  value={node.lastAuthAt ? formatDateTime(node.lastAuthAt) : 'Never'}
                  mono
                />
                <KeyValueRow
                  label="Failed attempts"
                  value={
                    <span
                      className={cn(
                        node.authFailures && node.authFailures > 0
                          ? 'text-[var(--ae-status-warn)]'
                          : 'text-[var(--ae-text-primary)]',
                      )}
                    >
                      {node.authFailures || 0}
                    </span>
                  }
                  mono
                />
              </div>

              <div className="mt-4">
                <ActionButton
                  variant="primary"
                  size="sm"
                  className="w-full"
                  disabled={!canUpdate}
                  onClick={() => setAuthOpen(true)}
                  leadingIcon={<Key size={14} strokeWidth={1.5} />}
                >
                  Manage authentication
                </ActionButton>
              </div>
            </SurfaceSection>

            <SurfaceSection
              title="Security actions"
              description="Manage node credentials and remote daemon configuration"
            >
              <div className="space-y-2.5">
                <ActionButton
                  variant="outline"
                  size="md"
                  className="w-full justify-between"
                  disabled={!canUpdate}
                  onClick={() => setMigrationOpen(true)}
                >
                  <span className="inline-flex items-center gap-2">
                    <RotateCcw size={15} strokeWidth={1.5} aria-hidden="true" />
                    Machine migration
                  </span>
                  <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
                    Recovery key required
                  </span>
                </ActionButton>

                <ActionButton
                  variant="outline"
                  size="md"
                  className="w-full justify-between"
                  onClick={() => setConfigOpen(true)}
                  disabled={!canUpdate || !node.isConnected}
                >
                  <span className="inline-flex items-center gap-2">
                    <Terminal size={15} strokeWidth={1.5} aria-hidden="true" />
                    Remote configuration
                  </span>
                  <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
                    {node.isConnected ? 'Connected' : 'Offline'}
                  </span>
                </ActionButton>
              </div>
            </SurfaceSection>
          </div>
        </TabsPrimitive.Content>
      </TabsPrimitive.Root>

      {/* Dialogs */}
      {editOpen ? (
        <EditNodeDialog node={node} open={editOpen} onOpenChange={setEditOpen} />
      ) : null}
      {deleteOpen ? (
        <DeleteNodeDialog
          node={node}
          open={deleteOpen}
          onOpenChange={setDeleteOpen}
          onDeleted={() => router.push('/nodes')}
        />
      ) : null}
      {authOpen ? (
        <NodeAuthDialog node={node} open={authOpen} onOpenChange={setAuthOpen} />
      ) : null}
      {configOpen ? (
        <NodeRemoteConfigDialog node={node} open={configOpen} onOpenChange={setConfigOpen} />
      ) : null}
      {migrationOpen ? (
        <NodeMigrationDialog node={node} open={migrationOpen} onOpenChange={setMigrationOpen} />
      ) : null}
      {resourcesOpen ? (
        <NodeResourcesDialog node={node} open={resourcesOpen} onOpenChange={setResourcesOpen} />
      ) : null}
      <NodeDrainDialog
        node={maintenanceMode ? { id: node.id, name: node.name } : null}
        mode={maintenanceMode ?? 'cordon'}
        open={maintenanceMode !== null}
        onOpenChange={(open) => {
          if (!open) setMaintenanceMode(null)
        }}
      />
    </div>
  )
}

export default function NodeDetailPage() {
  return (
    <Suspense fallback={<NodeDetailSkeleton />}>
      <NodeDetailContent />
    </Suspense>
  )
}

function NodeDetailSkeleton() {
  return (
    <div className="space-y-4">
      <div className="flex items-center gap-2">
        <SkeletonBlock className="h-4 w-16" />
        <SkeletonBlock className="h-4 w-24" />
      </div>

      <div className="space-y-2">
        <SkeletonBlock className="h-7 w-48" />
        <SkeletonBlock className="h-4 w-40" />
      </div>

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {[1, 2, 3, 4].map((i) => (
          <SkeletonBlock key={i} radius="md" className="h-16 w-full" />
        ))}
      </div>

      <SkeletonBlock className="h-9 w-72" />

      <div className="grid gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <SkeletonBlock radius="md" className="h-72 w-full" />
        <SkeletonBlock radius="md" className="h-72 w-full" />
      </div>
    </div>
  )
}
