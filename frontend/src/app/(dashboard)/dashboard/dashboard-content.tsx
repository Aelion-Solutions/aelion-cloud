'use client'

import { useCallback, useMemo, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Plus, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import { ActionButton, InlineNotice, PageBand, SkeletonBlock } from '@/ui'
import { api } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { useT } from '@/lib/i18n'
import { getIdempotencyKey } from '@/lib/idempotency'
import { useAuthStore } from '@/stores/auth'
import { useConnectionStore } from '@/stores/connection'
import { hasPermission } from '@/components/layout/navigation-config'
import { CreateServerDialog } from '@/components/dialogs/create-server-dialog'
import { DashboardActivityPanel } from './dashboard-activity-panel'
import { DashboardCapacityLedger } from './dashboard-secondary-column'
import { DashboardServersLedger } from './dashboard-servers-ledger'
import { FleetMetricsPanel } from './fleet-metrics-panel'
import { IncidentStrip } from './incident-strip'
import { useDashboardData } from './use-dashboard-data'

export default function DashboardContent() {
  const t = useT()
  const user = useAuthStore((state) => state.user)
  const connectionStatus = useConnectionStore((state) => state.status)
  const isApiOffline = connectionStatus !== 'connected' && connectionStatus !== 'connecting'

  const permissions = {
    canReadServers: hasPermission(user, 'servers.read'),
    canCreateServers: hasPermission(user, 'servers.create'),
    canExecuteServers: hasPermission(user, 'servers.execute'),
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
    canExecuteServers,
    canReadNodes,
    canReadGroups,
    canUpdateGroups,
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
    metrics,
    activeJobs,
    recentFailedJobs,
    lastCompletedJob,
    platformLoading,
    isRefreshing,
    refreshAll,
  } = useDashboardData(permissions)

  const queryClient = useQueryClient()
  const [actionBusyId, setActionBusyId] = useState<string | null>(null)
  const [createServerOpen, setCreateServerOpen] = useState(false)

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
        toast.error(formatError(error, `Failed to ${action} server`))
      } finally {
        setActionBusyId(null)
      }
    },
    [queryClient],
  )

  const nodeNameById = useMemo(() => {
    const map = new Map<string, string>()
    nodes?.forEach((n) => map.set(n.id, n.name))
    return map
  }, [nodes])

  const hasSecondaryActivity = canReadAudit || canReadJobs
  const showTelemetryStage = canReadServers || canReadNodes

  return (
    <div className="space-y-5">
      <PageBand
        title={t('dashboard.title')}
        description={t('dashboard.description')}
        actions={
          <>
            <ActionButton
              variant="secondary"
              size="md"
              onClick={refreshAll}
              disabled={isRefreshing}
              leadingIcon={
                <RefreshCw
                  size={16}
                  strokeWidth={1.5}
                  className={isRefreshing ? 'animate-spin' : undefined}
                  aria-hidden="true"
                />
              }
            >
              {t('common.refresh')}
            </ActionButton>
            {canCreateServers ? (
              <ActionButton
                variant="primary"
                size="md"
                onClick={() => setCreateServerOpen(true)}
                leadingIcon={<Plus size={16} strokeWidth={1.5} aria-hidden="true" />}
              >
                {t('dashboard.deployServer')}
              </ActionButton>
            ) : null}
          </>
        }
      />

      {isApiOffline ? (
        <InlineNotice
          tone="fault"
          title={t('dashboard.backendUnavailableTitle')}
          description={t('dashboard.backendUnavailableDesc')}
        />
      ) : platformLoading ? (
        <SkeletonBlock className="h-11 w-full" radius="md" />
      ) : (
        <IncidentStrip
          nodes={nodes}
          groups={groups}
          servers={servers}
          recentFailedJobs={recentFailedJobs}
          memoryPercent={metrics.memoryPercent}
          memoryWarningAt={metrics.memoryWarningAt}
          memoryCriticalAt={metrics.memoryCriticalAt}
          hostMemory={metrics.hostMemory}
          diskPercent={metrics.diskPercent}
          canReadNodes={canReadNodes}
          canReadGroups={canReadGroups}
          canUpdateGroups={canUpdateGroups}
          canReadServers={canReadServers}
          canReadPlugins={canReadPlugins}
          canReadJobs={canReadJobs}
        />
      )}

      {/* 8/4 Focal Telemetry Stage + AllocationLedger */}
      <div className="grid items-stretch gap-5 lg:grid-cols-12">
        {showTelemetryStage ? (
          <div className="flex flex-col lg:col-span-8">
            <FleetMetricsPanel enabled={showTelemetryStage} className="flex-1" />
          </div>
        ) : null}

        <div className={`flex flex-col ${showTelemetryStage ? 'lg:col-span-4' : 'lg:col-span-12'}`}>
          <DashboardCapacityLedger
            permissions={permissions}
            nodesQuery={nodesQuery}
            nodes={nodes}
            servers={servers}
            metrics={metrics}
            className="flex-1"
          />
        </div>
      </div>

      {/* Active Servers LedgerTable + Recent Activity */}
      {canReadServers || hasSecondaryActivity ? (
        <div className="grid items-start gap-5 lg:grid-cols-12">
          {canReadServers ? (
            <div className={hasSecondaryActivity ? 'lg:col-span-8' : 'lg:col-span-12'}>
              <DashboardServersLedger
                servers={servers}
                runningCount={metrics.runningServers}
                nodeNameById={nodeNameById}
                isLoading={serversQuery.isLoading}
                isError={serversQuery.isError}
                error={serversQuery.error}
                isFetching={serversQuery.isFetching}
                canCreateServers={canCreateServers}
                canExecuteServers={canExecuteServers}
                actionBusyId={actionBusyId}
                onServerAction={(id, action) => void handleServerAction(id, action)}
                onRetry={() => void serversQuery.refetch()}
                onDeployServer={() => setCreateServerOpen(true)}
              />
            </div>
          ) : null}

          {hasSecondaryActivity ? (
            <div className={canReadServers ? 'lg:col-span-4' : 'lg:col-span-12'}>
              <DashboardActivityPanel
                canReadAudit={canReadAudit}
                canReadJobs={canReadJobs}
                activityQuery={activityQuery}
                jobsQuery={jobsQuery}
                jobStats={jobStatsQuery.data}
                activeJobs={activeJobs}
                recentFailedJobs={recentFailedJobs}
                lastCompletedJob={lastCompletedJob}
              />
            </div>
          ) : null}
        </div>
      ) : null}

      {createServerOpen ? (
        <CreateServerDialog open={createServerOpen} onOpenChange={setCreateServerOpen} />
      ) : null}
    </div>
  )
}
