'use client'

import { Suspense, useState, useMemo } from 'react'
import Link from 'next/link'
import { useParams, usePathname, useRouter } from 'next/navigation'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'
import { usePanelSubscription } from '@/lib/rpc'
import { resolveDynamicRouteParam } from '@/lib/route-param'
import { useSessionTab } from '@/hooks/use-session-tab'
import { Button } from '@/components/ui/button'
import {
  PanelShell,
  PanelToolbar,
  PanelBody,
  PanelEmpty,
  MetricStrip,
} from '@/components/shell'
import { Badge } from '@/components/ui/badge'
import { Progress } from '@/components/ui/progress'
import { Separator } from '@/components/ui/separator'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import { RefreshButton } from '@/components/refresh-button'
import {
  ArrowLeft,
  Cpu,
  MemoryStick,
  HardDrive,
  Server,
  Wifi,
  WifiOff,
  Shield,
  ShieldCheck,
  ShieldAlert,
  Clock,
  Activity,
  Network,
  Globe,
  Terminal,
  Settings,
  Pencil,
  Trash2,
  Key,
  ExternalLink,
  ChevronRight,
  Boxes,
  RotateCcw,
  ArrowUpRight,
  SlidersHorizontal,
  Ban,
  Droplets,
  Undo2,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { formatMemory, formatDuration, formatServerStatusLabel, ServerStatus } from '@aelion/shared'
import { formatNodeSessionUptime } from '@/lib/node-session'
import { getNodeAllocatableDiskMb, getNodeAllocatableMemoryMb } from '@/lib/node-capacity'
import { normalizeServersFromApi, getServerDisplayStatus, getServerDisplayStatusRaw } from '@/lib/server-normalize'
import { buildNodeMetricStripItems } from './node-metric-strip'
import { usePermission } from '@/hooks/use-permission'
import { EditNodeDialog } from '@/components/dialogs/edit-node-dialog'
import { DeleteNodeDialog } from '@/components/dialogs/delete-node-dialog'
import { NodeAuthDialog } from '@/components/dialogs/node-auth-dialog'
import { NodeRemoteConfigDialog } from '@/components/dialogs/node-remote-config-dialog'
import { NodeMigrationDialog } from '@/components/dialogs/node-migration-dialog'
import { NodeResourcesDialog } from '@/components/dialogs/node-resources-dialog'
import { NodeDrainDialog, type NodeMaintenanceMode } from '@/components/dialogs/node-drain-dialog'
import { NodeDrainStatusBanner } from './_components/node-drain-status-banner'
import { NodeMetricsPanel } from './_components/node-metrics-panel'
import { ForbiddenState, isForbiddenError, getRequestIdFromError } from '@/components/forbidden-state'
import { NodeApiResponse, ServerApiResponse } from '@/types'

type NodeData = NodeApiResponse
type ServerData = ServerApiResponse

function formatSpeed(mhz: number): string {
  if (mhz >= 1000) return `${(mhz / 1000).toFixed(2)} GHz`
  return `${mhz} MHz`
}

function toUsagePercent(total?: number, available?: number): number {
  if (!total || total <= 0 || available === undefined) return 0
  return Math.max(0, Math.min(100, ((total - available) / total) * 100))
}

const statusConfig: Record<number, { color: string; bgColor: string; label: string; variant: 'default' | 'secondary' | 'destructive' | 'outline' }> = {
  [ServerStatus.RUNNING]: { color: 'text-success', bgColor: 'bg-success', label: 'Running', variant: 'default' },
  [ServerStatus.STOPPED]: { color: 'text-muted-foreground', bgColor: 'bg-muted-foreground', label: 'Stopped', variant: 'secondary' },
  [ServerStatus.STARTING]: { color: 'text-warning', bgColor: 'bg-warning', label: 'Starting', variant: 'outline' },
  [ServerStatus.STOPPING]: { color: 'text-warning', bgColor: 'bg-warning', label: 'Stopping', variant: 'outline' },
  [ServerStatus.RESTARTING]: { color: 'text-warning', bgColor: 'bg-warning', label: 'Restarting', variant: 'outline' },
  [ServerStatus.CRASHED]: { color: 'text-destructive', bgColor: 'bg-destructive', label: 'Crashed', variant: 'destructive' },
  [ServerStatus.ERROR]: { color: 'text-destructive', bgColor: 'bg-destructive', label: 'Error', variant: 'destructive' },
}

const NODE_DETAIL_TABS = ['overview', 'hardware', 'servers', 'security'] as const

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
  
  // Dialog states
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
      toast.error(getApiErrorMessage(err, 'Failed to undrain node'))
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

  const { data: servers = [] } = useQuery({
    queryKey: ['servers', 'node', id],
    enabled: hasNodeId,
    queryFn: async () => {
      const response = await api.get('/api/servers')
      const allServers = response.data.data as ServerData[]
      return normalizeServersFromApi(allServers.filter(s => s.nodeId === id))
    },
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
      onServerStatus: () => {
        void queryClient.invalidateQueries({ queryKey: ['servers', 'node', id] })
      },
    },
  )

  // Calculate resource usage against allocatable capacity (not host RAM)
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

  // Server stats
  const serverStats = useMemo(() => {
    return {
      total: servers.length,
      running: servers.filter((s) => getServerDisplayStatus(s) === ServerStatus.RUNNING).length,
      stopped: servers.filter((s) => getServerDisplayStatus(s) === ServerStatus.STOPPED).length,
      crashed: servers.filter((s) => {
        const displayStatus = getServerDisplayStatus(s)
        return displayStatus === ServerStatus.CRASHED || displayStatus === ServerStatus.ERROR
      }).length,
      totalPlayers: servers.reduce((sum, s) => sum + (s.onlinePlayers ?? 0), 0),
      maxPlayers: servers.reduce((sum, s) => sum + (s.maxPlayers ?? 0), 0),
    }
  }, [servers])

  const liveMemoryUsage = useMemo(() => {
    return toUsagePercent(node?.hardware?.memory?.total, node?.hardware?.memory?.available)
  }, [node?.hardware?.memory?.available, node?.hardware?.memory?.total])

  const liveDiskUsage = useMemo(() => {
    return toUsagePercent(node?.hardware?.storage?.total, node?.hardware?.storage?.available)
  }, [node?.hardware?.storage?.available, node?.hardware?.storage?.total])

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
          <Button variant="ghost" size="sm" onClick={() => router.back()}>
            <ArrowLeft className="h-4 w-4 mr-2" />
            Back
          </Button>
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
        <Button variant="ghost" size="sm" onClick={() => router.back()}>
          <ArrowLeft className="h-4 w-4 mr-2" />
          Back
        </Button>
        <PanelShell>
          <PanelBody>
            <PanelEmpty
              title="Failed to load node details"
              action={
                <RefreshButton onRefresh={() => refetch()} isRefreshing={isFetching} label="Retry" />
              }
            />
          </PanelBody>
        </PanelShell>
      </div>
    )
  }

  if (!node) {
    return (
      <div className="space-y-4">
        <Button variant="ghost" size="sm" onClick={() => router.back()}>
          <ArrowLeft className="h-4 w-4 mr-2" />
          Back
        </Button>
        <PanelShell>
          <PanelBody>
            <PanelEmpty title="Node not found" />
          </PanelBody>
        </PanelShell>
      </div>
    )
  }

  const authStatus = node.isRegistered
    ? node.isLocked ? 'locked' : 'registered'
    : 'unregistered'

  return (
    <div className="space-y-4">
      {/* Header */}
      <div className="flex flex-col gap-4">
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <Link href="/nodes" className="hover:text-foreground transition-colors">
            Nodes
          </Link>
          <ChevronRight className="h-4 w-4" />
          <span className="text-foreground">{node.name}</span>
        </div>
        
        <div className="flex flex-col sm:flex-row sm:items-start justify-between gap-4">
          <div className="flex items-start gap-4">
            {/* Status Icon */}
            <div className={cn(
              "flex items-center justify-center h-14 w-14 rounded-xl",
              node.isConnected 
                ? "bg-success/10 text-success" 
                : "bg-muted text-muted-foreground"
            )}>
              {node.isConnected ? (
                <Wifi className="h-7 w-7" />
              ) : (
                <WifiOff className="h-7 w-7" />
              )}
            </div>
            
            <div>
              <div className="flex items-center gap-3 flex-wrap">
                <h1 className="text-xl font-semibold tracking-tight">{node.name}</h1>
                <Badge variant={node.isConnected ? 'default' : 'secondary'}>
                  {node.isConnected ? 'Connected' : 'Offline'}
                </Badge>
                {(node.isDraining || node.liveStatus === 'maintenance') && (
                  <Badge
                    variant="outline"
                    className="border-amber-500/40 bg-amber-500/15 text-amber-800 dark:text-amber-300"
                  >
                    Draining
                  </Badge>
                )}
                {authStatus === 'locked' && (
                  <Badge variant="destructive">Locked</Badge>
                )}
              </div>
              <div className="flex items-center gap-3 mt-1 text-sm text-muted-foreground">
                <span className="flex items-center gap-1">
                  <Globe className="h-3.5 w-3.5" />
                  {node.hostname}
                </span>
                {node.location && (
                  <span>· {node.location}</span>
                )}
              </div>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <RefreshButton
              iconOnly
              onRefresh={() => refetch()}
            />
            
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="outline">
                  <Settings className="h-4 w-4 mr-2" />
                  Actions
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-52">
                <DropdownMenuItem onClick={() => setResourcesOpen(true)} disabled={!canUpdate}>
                  <SlidersHorizontal className="h-4 w-4 mr-2" />
                  Resource Limits
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => setMaintenanceMode('cordon')} disabled={!canUpdate}>
                  <Ban className="h-4 w-4 mr-2" />
                  Cordon Node
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => setMaintenanceMode('drain')} disabled={!canUpdate}>
                  <Droplets className="h-4 w-4 mr-2" />
                  Drain (Evacuate)
                </DropdownMenuItem>
                {(node.isDraining || node.liveStatus === 'maintenance') && (
                  <DropdownMenuItem
                    onClick={() => undrainMutation.mutate()}
                    disabled={!canUpdate || undrainMutation.isPending}
                  >
                    <Undo2 className="h-4 w-4 mr-2" />
                    Undrain Node
                  </DropdownMenuItem>
                )}
                <DropdownMenuSeparator />
                <DropdownMenuItem onClick={() => setAuthOpen(true)}>
                  <Key className="h-4 w-4 mr-2" />
                  Authentication
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => setConfigOpen(true)} disabled={!node.isConnected}>
                  <Terminal className="h-4 w-4 mr-2" />
                  Remote Config
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => setMigrationOpen(true)}>
                  <RotateCcw className="h-4 w-4 mr-2" />
                  Machine Migration
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem onClick={() => setEditOpen(true)} disabled={!canUpdate}>
                  <Pencil className="h-4 w-4 mr-2" />
                  Edit Node
                </DropdownMenuItem>
                <DropdownMenuItem 
                  onClick={() => setDeleteOpen(true)} 
                  disabled={!canDelete}
                  className="text-destructive focus:text-destructive"
                >
                  <Trash2 className="h-4 w-4 mr-2" />
                  Delete Node
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>
      </div>

      <NodeDrainStatusBanner
        nodeId={id}
        canUpdate={canUpdate}
        onOpenDrainDialog={() => setMaintenanceMode('drain')}
      />

      <MetricStrip items={metricStripItems} />

      {/* Main Content Tabs */}
      <Tabs value={activeTab} onValueChange={setActiveTab} className="space-y-4">
        <TabsList>
          <TabsTrigger value="overview">Overview</TabsTrigger>
          <TabsTrigger value="hardware">Hardware</TabsTrigger>
          <TabsTrigger value="servers">Servers ({servers.length})</TabsTrigger>
          <TabsTrigger value="security">Security</TabsTrigger>
        </TabsList>

        {/* Overview Tab */}
        <TabsContent value="overview" className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            {/* Resource Allocation */}
            <PanelShell>
              <PanelToolbar>
                <div>
                  <p className="text-sm font-medium">Resource Allocation</p>
                  <p className="text-xs text-muted-foreground">How much of this node&apos;s capacity is in use</p>
                </div>
              </PanelToolbar>
              <PanelBody className="space-y-4">
                <div className="space-y-2">
                  <div className="flex items-center justify-between text-sm">
                    <div className="flex items-center gap-2">
                      <Cpu className="h-4 w-4 text-muted-foreground" />
                      <span>CPU Cores</span>
                    </div>
                    <span className="font-medium">
                      {Math.max(0, node.allocatedResources.cpu)} / {node.resources.cpu}
                    </span>
                  </div>
                  <Progress value={resourceUsage.cpu} className="h-1.5" />
                </div>

                <div className="space-y-2">
                  <div className="flex items-center justify-between text-sm">
                    <div className="flex items-center gap-2">
                      <MemoryStick className="h-4 w-4 text-muted-foreground" />
                      <span>Memory</span>
                    </div>
                    <span className="font-medium">
                      {formatMemory(node.allocatedResources.memory)} / {formatMemory(getNodeAllocatableMemoryMb(node))}
                    </span>
                  </div>
                  <Progress value={resourceUsage.memory} className="h-1.5" />
                </div>

                <div className="space-y-2">
                  <div className="flex items-center justify-between text-sm">
                    <div className="flex items-center gap-2">
                      <HardDrive className="h-4 w-4 text-muted-foreground" />
                      <span>Disk Space</span>
                    </div>
                    <span className="font-medium">
                      {formatMemory(node.allocatedResources.disk)} / {formatMemory(getNodeAllocatableDiskMb(node))}
                    </span>
                  </div>
                  <Progress value={resourceUsage.disk} className="h-1.5" />
                </div>
              </PanelBody>
            </PanelShell>

            {/* Node Info */}
            <PanelShell>
              <PanelToolbar>
                <div>
                  <p className="text-sm font-medium">Node Information</p>
                  <p className="text-xs text-muted-foreground">Configuration and metadata</p>
                </div>
              </PanelToolbar>
              <PanelBody>
                <dl className="space-y-2.5 text-sm">
                  <div className="flex justify-between">
                    <dt className="text-muted-foreground">Node ID</dt>
                    <dd className="font-mono text-xs">{node.id}</dd>
                  </div>
                  <Separator />
                  <div className="flex justify-between">
                    <dt className="text-muted-foreground">Hostname</dt>
                    <dd>{node.hostname}</dd>
                  </div>
                  <Separator />
                  <div className="flex justify-between">
                    <dt className="text-muted-foreground">Location</dt>
                    <dd>{node.location || 'Not specified'}</dd>
                  </div>
                  <Separator />
                  <div className="flex justify-between">
                    <dt className="text-muted-foreground">Created</dt>
                    <dd>{new Date(node.createdAt).toLocaleDateString()}</dd>
                  </div>
                  <Separator />
                  <div className="flex justify-between items-start gap-4">
                    <dt className="text-muted-foreground">SFTP</dt>
                    <dd className="text-right">
                      {node.sftp ? (
                        <div className="space-y-0.5">
                          <div>
                            {node.sftp.enabled
                              ? node.sftp.listening
                                ? `Listening on ${node.sftp.port}`
                                : `Enabled, not listening (${node.sftp.port})`
                              : 'Disabled on daemon'}
                          </div>
                          {node.sftp.fingerprint ? (
                            <code className="block max-w-[220px] truncate text-[10px] text-muted-foreground">
                              {node.sftp.fingerprint}
                            </code>
                          ) : null}
                        </div>
                      ) : (
                        'No heartbeat yet'
                      )}
                    </dd>
                  </div>
                  {node.tags.length > 0 && (
                    <>
                      <Separator />
                      <div className="flex justify-between items-start">
                        <dt className="text-muted-foreground">Tags</dt>
                        <dd className="flex flex-wrap gap-1 justify-end">
                          {node.tags.map((tag) => (
                            <Badge key={tag} variant="secondary" className="text-xs">
                              {tag}
                            </Badge>
                          ))}
                        </dd>
                      </div>
                    </>
                  )}
                </dl>
              </PanelBody>
            </PanelShell>
          </div>

          <NodeMetricsPanel nodeId={id} />

        </TabsContent>

        {/* Hardware Tab */}
        <TabsContent value="hardware" className="space-y-4">
          {!node.hardware ? (
            <PanelShell>
              <PanelBody>
                <PanelEmpty
                  icon={WifiOff}
                  title="Hardware information unavailable"
                  description={
                    node.isConnected
                      ? 'Waiting for daemon to report hardware data...'
                      : 'Connect the daemon to see hardware details.'
                  }
                />
              </PanelBody>
            </PanelShell>
          ) : (
            <div className="grid gap-4 md:grid-cols-2">
              {/* CPU Info */}
              <PanelShell>
                <PanelToolbar>
                  <p className="flex items-center gap-2 text-sm font-medium">
                    <Cpu className="h-4 w-4" />
                    Processor
                  </p>
                </PanelToolbar>
                <PanelBody>
                  <dl className="space-y-2.5 text-sm">
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Model</dt>
                      <dd className="text-right max-w-[60%] truncate" title={node.hardware.cpu?.model}>
                        {node.hardware.cpu?.model || 'Unknown'}
                      </dd>
                    </div>
                    <Separator />
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Cores</dt>
                      <dd>{node.hardware.cpu?.cores || 'N/A'}</dd>
                    </div>
                    <Separator />
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Threads</dt>
                      <dd>{node.hardware.cpu?.threads || 'N/A'}</dd>
                    </div>
                    <Separator />
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Base Speed</dt>
                      <dd>{node.hardware.cpu?.speed ? formatSpeed(node.hardware.cpu.speed) : 'N/A'}</dd>
                    </div>
                    <Separator />
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Architecture</dt>
                      <dd>{node.hardware.cpu?.architecture || 'N/A'}</dd>
                    </div>
                  </dl>
                </PanelBody>
              </PanelShell>

              {/* Memory Info */}
              <PanelShell>
                <PanelToolbar>
                  <p className="flex items-center gap-2 text-sm font-medium">
                    <MemoryStick className="h-4 w-4" />
                    Memory
                  </p>
                </PanelToolbar>
                <PanelBody>
                  <dl className="space-y-2.5 text-sm">
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Total RAM</dt>
                      <dd>{node.hardware.memory?.total ? formatMemory(node.hardware.memory.total) : 'N/A'}</dd>
                    </div>
                    <Separator />
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Available</dt>
                      <dd>{node.hardware.memory?.available ? formatMemory(node.hardware.memory.available) : 'N/A'}</dd>
                    </div>
                    <Separator />
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Used</dt>
                      <dd>
                        {node.hardware.memory?.total && node.hardware.memory?.available
                          ? formatMemory(node.hardware.memory.total - node.hardware.memory.available)
                          : 'N/A'}
                      </dd>
                    </div>
                    <Separator />
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Usage</dt>
                      <dd>
                        {node.hardware.memory?.total && node.hardware.memory?.available
                          ? `${Math.round(((node.hardware.memory.total - node.hardware.memory.available) / node.hardware.memory.total) * 100)}%`
                          : 'N/A'}
                      </dd>
                    </div>
                    {node.hardware.memory?.type && (
                      <>
                        <Separator />
                        <div className="flex justify-between">
                          <dt className="text-muted-foreground">Type</dt>
                          <dd>{node.hardware.memory.type}</dd>
                        </div>
                      </>
                    )}
                  </dl>
                </PanelBody>
              </PanelShell>

              {/* Storage Info */}
              <PanelShell>
                <PanelToolbar>
                  <p className="flex items-center gap-2 text-sm font-medium">
                    <HardDrive className="h-4 w-4" />
                    Storage
                  </p>
                </PanelToolbar>
                <PanelBody>
                  <dl className="space-y-2.5 text-sm">
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Total Space</dt>
                      <dd>{node.hardware.storage?.total ? formatMemory(node.hardware.storage.total) : 'N/A'}</dd>
                    </div>
                    <Separator />
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Available</dt>
                      <dd>{node.hardware.storage?.available ? formatMemory(node.hardware.storage.available) : 'N/A'}</dd>
                    </div>
                    <Separator />
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Used</dt>
                      <dd>
                        {node.hardware.storage?.total && node.hardware.storage?.available
                          ? formatMemory(node.hardware.storage.total - node.hardware.storage.available)
                          : 'N/A'}
                      </dd>
                    </div>
                    {node.hardware.storage?.path && (
                      <>
                        <Separator />
                        <div className="flex justify-between">
                          <dt className="text-muted-foreground">Data Path</dt>
                          <dd className="font-mono text-xs truncate max-w-[200px]" title={node.hardware.storage.path}>
                            {node.hardware.storage.path}
                          </dd>
                        </div>
                      </>
                    )}
                    {node.hardware.storage?.type && (
                      <>
                        <Separator />
                        <div className="flex justify-between">
                          <dt className="text-muted-foreground">Type</dt>
                          <dd>{node.hardware.storage.type}</dd>
                        </div>
                      </>
                    )}
                  </dl>
                </PanelBody>
              </PanelShell>

              {/* System Info */}
              <PanelShell>
                <PanelToolbar>
                  <p className="flex items-center gap-2 text-sm font-medium">
                    <Globe className="h-4 w-4" />
                    System
                  </p>
                </PanelToolbar>
                <PanelBody>
                  <dl className="space-y-2.5 text-sm">
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Operating System</dt>
                      <dd className="text-right max-w-[60%] truncate" title={node.hardware.system?.os}>
                        {node.hardware.system?.os || 'N/A'}
                      </dd>
                    </div>
                    <Separator />
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">Hostname</dt>
                      <dd>{node.hardware.system?.hostname || node.hostname}</dd>
                    </div>
                    {node.hardware.system?.kernel && (
                      <>
                        <Separator />
                        <div className="flex justify-between">
                          <dt className="text-muted-foreground">Kernel</dt>
                          <dd className="font-mono text-xs">{node.hardware.system.kernel}</dd>
                        </div>
                      </>
                    )}
                    <Separator />
                    <div className="flex justify-between">
                      <dt className="text-muted-foreground">System Uptime</dt>
                      <dd>
                        {node.hardware.system?.uptime 
                          ? formatDuration(node.hardware.system.uptime)
                          : 'N/A'}
                      </dd>
                    </div>
                    {node.hardware.detectedAt && (
                      <>
                        <Separator />
                        <div className="flex justify-between">
                          <dt className="text-muted-foreground">Last Updated</dt>
                          <dd>{new Date(node.hardware.detectedAt).toLocaleString()}</dd>
                        </div>
                      </>
                    )}
                  </dl>
                </PanelBody>
              </PanelShell>

              {/* Network Interfaces */}
              {node.hardware.network?.interfaces && node.hardware.network.interfaces.length > 0 && (
                <PanelShell>
                  <PanelToolbar>
                    <p className="flex items-center gap-2 text-sm font-medium">
                      <Network className="h-4 w-4" />
                      Network Interfaces
                    </p>
                  </PanelToolbar>
                  <PanelBody>
                    <div className="space-y-2">
                      {node.hardware.network.interfaces
                        .filter(iface => !iface.isInternal)
                        .map((iface, idx) => (
                          <div key={idx} className="flex items-center justify-between rounded-md border border-border/70 bg-muted/30 p-2">
                            <div>
                              <p className="font-medium text-sm">{iface.name}</p>
                              <p className="text-xs text-muted-foreground font-mono">{iface.ip}</p>
                            </div>
                            {iface.mac && (
                              <p className="text-xs text-muted-foreground font-mono">{iface.mac}</p>
                            )}
                          </div>
                        ))}
                    </div>
                  </PanelBody>
                </PanelShell>
              )}

              {/* Java Installations */}
              {node.hardware.java && node.hardware.java.length > 0 && (
                <PanelShell>
                  <PanelToolbar>
                    <p className="flex items-center gap-2 text-sm font-medium">
                      <Boxes className="h-4 w-4" />
                      Java Installations
                    </p>
                  </PanelToolbar>
                  <PanelBody>
                    <div className="space-y-2">
                      {node.hardware.java.map((java, idx) => (
                        <div key={idx} className="flex items-center justify-between rounded-md border border-border/70 bg-muted/30 p-2">
                          <div>
                            <div className="flex items-center gap-2">
                              <p className="font-medium text-sm">Java {java.version}</p>
                              {java.isDefault && (
                                <Badge variant="secondary" className="text-xs">Default</Badge>
                              )}
                            </div>
                            <p className="text-xs text-muted-foreground">{java.vendor}</p>
                          </div>
                          <p className="text-xs text-muted-foreground font-mono truncate max-w-[200px]" title={java.path}>
                            {java.path}
                          </p>
                        </div>
                      ))}
                    </div>
                  </PanelBody>
                </PanelShell>
              )}
            </div>
          )}
        </TabsContent>

        {/* Servers Tab */}
        <TabsContent value="servers" className="space-y-4">
          {servers.length === 0 ? (
            <PanelShell>
              <PanelBody>
                <PanelEmpty
                  icon={Server}
                  title="No servers on this node yet"
                  action={
                    <Button size="sm" asChild>
                      <Link href="/servers">
                        Create Server
                        <ArrowUpRight className="h-4 w-4 ml-2" />
                      </Link>
                    </Button>
                  }
                />
              </PanelBody>
            </PanelShell>
          ) : (
            <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-3">
              {servers.map((server) => {
                const displayStatus = getServerDisplayStatus(server)
                const displayRaw = getServerDisplayStatusRaw(server)
                const config = statusConfig[displayStatus] ?? { color: 'text-muted-foreground', bgColor: 'bg-muted-foreground', label: 'Offline', variant: 'secondary' as const }
                return (
                  <PanelShell key={server.id} className="transition-colors hover:bg-muted/20">
                    <PanelBody className="py-2.5">
                      <div className="flex items-start justify-between">
                        <div className="flex items-center gap-2.5">
                          <div className={cn(
                            "h-8 w-8 rounded-md flex items-center justify-center",
                            displayStatus === ServerStatus.RUNNING ? "bg-success/10" : "bg-muted"
                          )}>
                            <Server className={cn("h-4 w-4", config.color)} />
                          </div>
                          <div>
                            <h3 className="text-sm font-medium">{server.name}</h3>
                            <p className="text-xs text-muted-foreground">
                              Port {server.port}
                            </p>
                          </div>
                        </div>
                        <Badge variant={displayRaw === 'provisioning' ? 'outline' : config.variant}>
                          {formatServerStatusLabel(displayRaw ?? displayStatus)}
                        </Badge>
                      </div>
                      
                      <div className="mt-3 flex items-center justify-between text-sm">
                        <div className="flex items-center gap-3 text-xs text-muted-foreground">
                          <span>{server.onlinePlayers}/{server.maxPlayers} players</span>
                          <span>{formatMemory(server.memory)}</span>
                        </div>
                        <Button variant="ghost" size="sm" className="h-7 px-2" asChild>
                          <Link href={`/servers/${server.id}`}>
                            View
                            <ExternalLink className="h-3 w-3 ml-1" />
                          </Link>
                        </Button>
                      </div>
                    </PanelBody>
                  </PanelShell>
                )
              })}
            </div>
          )}
        </TabsContent>

        {/* Security Tab */}
        <TabsContent value="security" className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            {/* Auth Status */}
            <PanelShell>
              <PanelToolbar>
                <p className="flex items-center gap-2 text-sm font-medium">
                  {authStatus === 'registered' ? (
                    <ShieldCheck className="h-4 w-4 text-success" />
                  ) : authStatus === 'locked' ? (
                    <ShieldAlert className="h-4 w-4 text-destructive" />
                  ) : (
                    <Shield className="h-4 w-4 text-warning" />
                  )}
                  Authentication Status
                </p>
              </PanelToolbar>
              <PanelBody>
                <dl className="space-y-2.5 text-sm">
                  <div className="flex justify-between">
                    <dt className="text-muted-foreground">Registration</dt>
                    <dd>
                      <Badge variant={node.isRegistered ? 'default' : 'secondary'}>
                        {node.isRegistered ? 'Registered' : 'Not Registered'}
                      </Badge>
                    </dd>
                  </div>
                  <Separator />
                  <div className="flex justify-between">
                    <dt className="text-muted-foreground">Account Status</dt>
                    <dd>
                      <Badge variant={node.isLocked ? 'destructive' : 'default'}>
                        {node.isLocked ? 'Locked' : 'Active'}
                      </Badge>
                    </dd>
                  </div>
                  <Separator />
                  <div className="flex justify-between">
                    <dt className="text-muted-foreground">Last Authentication</dt>
                    <dd>{node.lastAuthAt ? new Date(node.lastAuthAt).toLocaleString() : 'Never'}</dd>
                  </div>
                  <Separator />
                  <div className="flex justify-between">
                    <dt className="text-muted-foreground">Failed Attempts</dt>
                    <dd className={cn(node.authFailures && node.authFailures > 0 ? "text-warning" : "")}>
                      {node.authFailures || 0}
                    </dd>
                  </div>
                </dl>
                
                <div className="mt-4 flex gap-2">
                  <Button onClick={() => setAuthOpen(true)} className="flex-1" size="sm">
                    <Key className="h-4 w-4 mr-2" />
                    Manage Authentication
                  </Button>
                </div>
              </PanelBody>
            </PanelShell>

            {/* Actions */}
            <PanelShell>
              <PanelToolbar>
                <div>
                  <p className="text-sm font-medium">Security Actions</p>
                  <p className="text-xs text-muted-foreground">Manage node security settings</p>
                </div>
              </PanelToolbar>
              <PanelBody className="space-y-2">
                <Button 
                  variant="outline" 
                  className="w-full justify-start"
                  onClick={() => setMigrationOpen(true)}
                >
                  <RotateCcw className="h-4 w-4 mr-2" />
                  Machine Migration
                  <span className="ml-auto text-xs text-muted-foreground">
                    Recovery key required
                  </span>
                </Button>
                
                <Button 
                  variant="outline" 
                  className="w-full justify-start"
                  onClick={() => setConfigOpen(true)}
                  disabled={!node.isConnected}
                >
                  <Terminal className="h-4 w-4 mr-2" />
                  Remote Configuration
                  <span className="ml-auto text-xs text-muted-foreground">
                    {node.isConnected ? 'Connected' : 'Offline'}
                  </span>
                </Button>
              </PanelBody>
            </PanelShell>
          </div>
        </TabsContent>
      </Tabs>

      {/* Dialogs */}
      {editOpen && (
        <EditNodeDialog
          node={node}
          open={editOpen}
          onOpenChange={setEditOpen}
        />
      )}
      {deleteOpen && (
        <DeleteNodeDialog
          node={node}
          open={deleteOpen}
          onOpenChange={(open) => {
            setDeleteOpen(open)
            if (!open) router.push('/nodes')
          }}
        />
      )}
      {authOpen && (
        <NodeAuthDialog
          node={node}
          open={authOpen}
          onOpenChange={setAuthOpen}
        />
      )}
      {configOpen && (
        <NodeRemoteConfigDialog
          node={node}
          open={configOpen}
          onOpenChange={setConfigOpen}
        />
      )}
      {migrationOpen && (
        <NodeMigrationDialog
          node={node}
          open={migrationOpen}
          onOpenChange={setMigrationOpen}
        />
      )}
      {resourcesOpen && (
        <NodeResourcesDialog
          node={node}
          open={resourcesOpen}
          onOpenChange={setResourcesOpen}
        />
      )}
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
        <Skeleton className="h-4 w-16" />
        <Skeleton className="h-4 w-4" />
        <Skeleton className="h-4 w-24" />
      </div>
      
      <div className="flex items-start gap-4">
        <Skeleton className="h-14 w-14 rounded-xl" />
        <div className="space-y-2">
          <Skeleton className="h-7 w-48" />
          <Skeleton className="h-4 w-32" />
        </div>
      </div>

      <Skeleton className="h-12 w-full rounded-lg" />

      <Skeleton className="h-10 w-64" />
      
      <div className="grid gap-4 md:grid-cols-2">
        <PanelShell>
          <PanelToolbar>
            <Skeleton className="h-4 w-40" />
          </PanelToolbar>
          <PanelBody className="space-y-3">
            {Array.from({ length: 3 }).map((_, i) => (
              <div key={i} className="space-y-2">
                <Skeleton className="h-4 w-full" />
                <Skeleton className="h-1.5 w-full" />
              </div>
            ))}
          </PanelBody>
        </PanelShell>
        <PanelShell>
          <PanelToolbar>
            <Skeleton className="h-4 w-40" />
          </PanelToolbar>
          <PanelBody className="space-y-3">
            {Array.from({ length: 5 }).map((_, i) => (
              <Skeleton key={i} className="h-4 w-full" />
            ))}
          </PanelBody>
        </PanelShell>
      </div>
    </div>
  )
}
