'use client'

import { useCallback, useMemo, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { formatRelativeTime } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { getIdempotencyKey } from '@/lib/idempotency'
import { useAuthStore } from '@/stores/auth'
import { useConnectionStore } from '@/stores/connection'
import { hasPermission } from '@/components/layout/navigation-config'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
import { RefreshButton } from '@/components/refresh-button'
import { StatusPanel, StatusStrip } from '@/components/overview'
import {
  NeedsAttentionList,
  PageHeader,
  QuickNav,
  SectionShell,
  type AttentionItem,
} from '@/components/shell'
import {
  Table,
  TableBody,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  Server,
  Network,
  Layers,
  ArrowRight,
  Zap,
  WifiOff,
  Plus,
  Activity,
  Boxes,
  CheckCircle2,
} from 'lucide-react'
import Link from 'next/link'
import { toast } from 'sonner'
import {
  buildAttentionHealthyDetail,
  buildAttentionItems,
  buildServersPerNode,
  buildSoftwareBreakdown,
  buildStateBreakdown,
  formatAuditMessage,
  openAdminTab,
  rankServerForOverview,
} from './dashboard-helpers'
import { DashboardServerRow } from './dashboard-server-row'
import { DashboardSecondaryColumn } from './dashboard-secondary-column'
import { FleetMetricsPanel } from './fleet-metrics-panel'
import { IncidentStrip } from './incident-strip'
import { useDashboardData } from './use-dashboard-data'

export default function DashboardContent() {
  const user = useAuthStore((state) => state.user)
  const connectionStatus = useConnectionStore((state) => state.status)
  const isApiOffline = connectionStatus !== 'connected' && connectionStatus !== 'connecting'

  const permissions = {
    canReadServers: hasPermission(user, 'servers.read'),
    canCreateServers: hasPermission(user, 'servers.create'),
    canReadNodes: hasPermission(user, 'nodes.read'),
    canCreateNodes: hasPermission(user, 'nodes.create'),
    canReadGroups: hasPermission(user, 'server_groups.read'),
    canUpdateGroups: hasPermission(user, 'server_groups.update'),
    canReadTemplates: hasPermission(user, 'templates.read'),
    canCreateTemplates: hasPermission(user, 'templates.create'),
    canReadUsers: hasPermission(user, 'users.read'),
    canReadJobs: hasPermission(user, 'jobs.read'),
    canReadAudit: hasPermission(user, 'logs.audit'),
    canReadPlugins: hasPermission(user, 'settings.read') || hasPermission(user, 'settings.update'),
  }

  const {
    canReadServers,
    canCreateServers,
    canReadNodes,
    canCreateNodes,
    canReadGroups,
    canUpdateGroups,
    canReadTemplates,
    canCreateTemplates,
    canReadUsers,
    canReadJobs,
    canReadAudit,
    canReadPlugins,
  } = permissions

  const {
    serversQuery,
    nodesQuery,
    activityQuery,
    jobsQuery,
    jobStatsQuery,
    servers,
    nodes,
    groups,
    users,
    metrics,
    activeJobs,
    recentFailedJobs,
    lastCompletedJob,
    platformLoading,
    isRefreshing,
    refreshAll,
  } = useDashboardData(permissions)

  const { platformStatus } = metrics

  const attentionItems: AttentionItem[] = useMemo(
    () =>
      buildAttentionItems({
        servers,
        groups,
        nodes,
        jobs: jobsQuery.data,
        onlineNodes: metrics.onlineNodes,
        lockedNodes: metrics.lockedNodes,
        memoryPercent: metrics.memoryPercent,
        memoryWarningAt: metrics.memoryWarningAt,
        memoryCriticalAt: metrics.memoryCriticalAt,
        hostMemory: metrics.hostMemory,
        diskPercent: metrics.diskPercent,
        canReadNodes,
        canReadJobs,
        canReadGroups,
      }),
    [servers, groups, nodes, jobsQuery.data, metrics, canReadNodes, canReadJobs, canReadGroups],
  )

  const attentionHealthyDetail = useMemo(
    () =>
      buildAttentionHealthyDetail(
        canReadNodes,
        canReadServers,
        nodes,
        servers,
        canReadGroups,
        groups,
      ),
    [canReadNodes, canReadServers, canReadGroups, nodes, servers, groups],
  )

  const queryClient = useQueryClient()
  const [actionBusyId, setActionBusyId] = useState<string | null>(null)

  const handleServerAction = useCallback(
    async (serverId: string, action: 'start' | 'stop' | 'restart') => {
      setActionBusyId(serverId)
      try {
        const idempotencyKey = getIdempotencyKey(`dashboard:servers:action:${serverId}:${action}`)
        await api.post(`/api/servers/${serverId}/${action}`, undefined, {
          headers: { 'Idempotency-Key': idempotencyKey },
        })
        toast.success(`Server ${action} requested`)
        await queryClient.invalidateQueries({ queryKey: ['servers'] })
      } catch (error) {
        toast.error(getApiErrorMessage(error, `Failed to ${action} server`))
      } finally {
        setActionBusyId(null)
      }
    },
    [queryClient],
  )

  const overviewServers = useMemo(() => {
    if (!servers?.length) return []
    return [...servers].sort((a, b) => {
      const rd = rankServerForOverview(a) - rankServerForOverview(b)
      if (rd !== 0) return rd
      return (b.currentPlayers || 0) - (a.currentPlayers || 0)
    }).slice(0, 10)
  }, [servers])

  const nodeNameById = useMemo(() => {
    const map = new Map<string, string>()
    nodes?.forEach((n) => map.set(n.id, n.name))
    return map
  }, [nodes])

  const softwareBreakdown = useMemo(() => buildSoftwareBreakdown(servers), [servers])
  const stateBreakdown = useMemo(() => buildStateBreakdown(metrics), [metrics])
  const serversPerNode = useMemo(
    () => buildServersPerNode(servers, nodeNameById),
    [servers, nodeNameById],
  )

  const quickNavItems = [
    canReadServers && { href: '/servers', label: 'Servers', icon: Server },
    canReadNodes && { href: '/nodes', label: 'Nodes', icon: Network },
    canReadGroups && { href: '/groups', label: 'Game Server Groups', icon: Layers },
    canReadTemplates && { href: '/templates', label: 'Templates', icon: Zap },
  ].filter(Boolean) as { href: string; label: string; icon: typeof Server }[]

  const quickActions = [
    canCreateServers && { href: '/servers', label: 'Create server', icon: Plus },
    canCreateNodes && { href: '/nodes', label: 'Add node', icon: Network },
    canCreateTemplates && { href: '/templates', label: 'Create template', icon: Zap },
    canReadAudit && { href: '/admin', label: 'View activity', icon: Activity, tab: 'logs' },
    canReadJobs && { href: '/admin', label: 'View jobs', icon: Boxes, tab: 'jobs' },
  ].filter(Boolean) as {
    href: string
    label: string
    icon: typeof Plus
    tab?: string
  }[]

  const stripMetrics = (
    <>
      {canReadNodes && nodes?.length ? (
        <span>
          {metrics.onlineNodes}/{nodes.length} nodes
        </span>
      ) : null}
      {canReadNodes && metrics.allocatableMemory > 0 ? (
        <span>{metrics.memoryPercent.toFixed(1)}% allocated</span>
      ) : null}
      {canReadNodes && metrics.hostMemory?.usedPercent != null ? (
        <span>{metrics.hostMemory.usedPercent.toFixed(1)}% host RAM</span>
      ) : canReadNodes && metrics.hostMemory ? (
        <span>{metrics.hostMemory.total.toLocaleString()} MB host RAM</span>
      ) : null}
      {canReadServers ? <span>{metrics.totalPlayers} players online</span> : null}
      {canReadServers && metrics.stoppedServers > 0 ? (
        <span className="text-foreground/45">{metrics.stoppedServers} stopped</span>
      ) : null}
    </>
  )

  return (
    <div className="space-y-4">
      <PageHeader
        title="Dashboard"
        description="Infrastructure overview and operational signals"
        actions={<RefreshButton onRefresh={refreshAll} isRefreshing={isRefreshing} />}
      />

      {quickNavItems.length > 0 ? (
        <QuickNav items={quickNavItems} className="border-b border-border/60 pb-1" />
      ) : null}

      {isApiOffline ? (
        <StatusPanel
          status="offline"
          size="compact"
          title="Backend unavailable"
          description="Cannot reach the API. Statistics may be stale until connection is restored."
          badge={
            <Badge variant="secondary" className="shrink-0 gap-1.5">
              <WifiOff className="h-3.5 w-3.5" />
              Offline
            </Badge>
          }
        />
      ) : platformLoading ? (
        <Skeleton className="h-11 w-full rounded-md" />
      ) : attentionItems.some((i) => i.severity === 'critical') ||
        platformStatus.stripStatus === 'unhealthy' ? (
        <StatusPanel
          status={platformStatus.stripStatus === 'unhealthy' ? 'unhealthy' : 'degraded'}
          size="compact"
          title={`Platform - ${platformStatus.label}`}
          description={platformStatus.issues[0]}
        />
      ) : (
        <StatusStrip
          status={platformStatus.stripStatus}
          title={`Platform ${platformStatus.label.toLowerCase()}`}
          metrics={stripMetrics}
        />
      )}

      <IncidentStrip
        nodes={nodes}
        groups={groups}
        servers={servers}
        canReadNodes={canReadNodes}
        canReadGroups={canReadGroups}
        canUpdateGroups={canUpdateGroups}
        canReadServers={canReadServers}
        canReadPlugins={canReadPlugins}
      />

      <div className="grid items-start gap-4 lg:grid-cols-12">
        {/* Main column */}
        <div className="space-y-4 lg:col-span-8">
          <SectionShell
            title="Needs attention"
            contentClassName={attentionItems.length === 0 ? 'px-3 py-2' : undefined}
          >
            {attentionItems.length === 0 ? (
              <div className="flex items-start gap-2 text-sm">
                <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-success" />
                <div className="min-w-0">
                  <p className="font-medium text-foreground">No active issues</p>
                  <p className="text-xs text-muted-foreground">{attentionHealthyDetail}</p>
                </div>
              </div>
            ) : (
              <NeedsAttentionList items={attentionItems} />
            )}
          </SectionShell>

          <FleetMetricsPanel enabled={canReadServers || canReadNodes} />

          {canReadServers && (
            <SectionShell
              title="Server overview"
              action={
                <Button variant="ghost" size="sm" className="h-7 text-xs" asChild>
                  <Link href="/servers" className="gap-1">
                    View all <ArrowRight className="h-3 w-3" />
                  </Link>
                </Button>
              }
              contentClassName="p-0"
            >
              {serversQuery.isLoading ? (
                <div className="space-y-2 px-3 py-3">
                  <Skeleton className="h-8 w-full" />
                  <Skeleton className="h-8 w-full" />
                  <Skeleton className="h-8 w-full" />
                </div>
              ) : serversQuery.isError ? (
                <div className="px-3 py-3">
                  <p className="mb-2 text-sm text-destructive">Failed to load servers</p>
                  <RefreshButton
                    onRefresh={() => void serversQuery.refetch()}
                    isRefreshing={serversQuery.isFetching}
                    variant="outline"
                    label="Retry"
                    size="sm"
                  />
                </div>
              ) : !servers?.length ? (
                <div className="px-3 py-4 text-center text-sm text-muted-foreground">
                  <p>No servers yet</p>
                  {canCreateServers ? (
                    <Button variant="outline" size="sm" className="mt-2 h-7" asChild>
                      <Link href="/servers">Create server</Link>
                    </Button>
                  ) : null}
                </div>
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead className="w-8"></TableHead>
                      <TableHead>Server</TableHead>
                      <TableHead>State</TableHead>
                      <TableHead className="hidden sm:table-cell">Players</TableHead>
                      <TableHead className="hidden md:table-cell">Memory</TableHead>
                      <TableHead className="hidden lg:table-cell">Node</TableHead>
                      <TableHead className="hidden xl:table-cell">Address</TableHead>
                      <TableHead className="w-24 text-right">
                        <span className="sr-only">Actions</span>
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {overviewServers.map((server) => (
                      <DashboardServerRow
                        key={server.id}
                        server={server}
                        nodeNameById={nodeNameById}
                        actionBusyId={actionBusyId}
                        onServerAction={handleServerAction}
                      />
                    ))}
                  </TableBody>
                </Table>
              )}
            </SectionShell>
          )}

          {canReadAudit && (
            <SectionShell
              title="Recent activity"
              action={
                <Button variant="ghost" size="sm" className="h-7 text-xs" asChild>
                  <Link
                    href="/admin"
                    className="gap-1"
                    onClick={() => openAdminTab('logs')}
                  >
                    View all <ArrowRight className="h-3 w-3" />
                  </Link>
                </Button>
              }
            >
              {activityQuery.isLoading ? (
                <div className="space-y-2">
                  <Skeleton className="h-5 w-full" />
                  <Skeleton className="h-5 w-3/4" />
                  <Skeleton className="h-5 w-5/6" />
                </div>
              ) : activityQuery.isError ? (
                <p className="text-sm text-destructive">Failed to load activity</p>
              ) : !activityQuery.data?.length ? (
                <p className="py-1 text-sm text-muted-foreground">No recent audit events</p>
              ) : (
                <ul className="divide-y divide-border/60">
                  {activityQuery.data.slice(0, 10).map((log) => (
                    <li
                      key={log.id}
                      className="flex items-baseline justify-between gap-3 py-1.5 text-sm first:pt-0 last:pb-0"
                    >
                      <span className="min-w-0 truncate">{formatAuditMessage(log)}</span>
                      <span className="shrink-0 text-xs tabular-nums text-muted-foreground">
                        {formatRelativeTime(log.createdAt ?? log.timestamp ?? '')}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </SectionShell>
          )}
        </div>

        {/* Secondary column */}
        <DashboardSecondaryColumn
          permissions={permissions}
          nodesQuery={nodesQuery}
          jobsQuery={jobsQuery}
          jobStatsQuery={jobStatsQuery}
          nodes={nodes}
          servers={servers}
          groups={groups}
          users={users}
          metrics={metrics}
          activeJobs={activeJobs}
          recentFailedJobs={recentFailedJobs}
          lastCompletedJob={lastCompletedJob}
          quickActions={quickActions}
          stateBreakdown={stateBreakdown}
          softwareBreakdown={softwareBreakdown}
          serversPerNode={serversPerNode}
        />
      </div>
    </div>
  )
}
