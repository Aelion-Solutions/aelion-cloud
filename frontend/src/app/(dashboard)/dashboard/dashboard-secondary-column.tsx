'use client'

import Link from 'next/link'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ResourceBar } from '@/components/overview'
import { SectionShell } from '@/components/shell'
import {
  formatRelativeTime,
  JobStatus,
  jobTypeToJSON,
  type JobData,
  type RestServerGroup,
  type User,
} from '@aelion/shared'
import type { NodeApiResponse } from '@/types/api-responses'
import type { NormalizedServer } from '@/lib/server-normalize'
import type { Server as CloudServer } from '@aelion/shared'
import {
  ArrowRight,
  Boxes,
  Clock,
  HardDrive,
  Loader2,
  MemoryStick,
  Network,
  Server,
  Users,
  XCircle,
} from 'lucide-react'
import { openAdminTab } from './dashboard-helpers'
import {
  SummaryBlock,
  SummaryRow,
  SummaryStat,
} from './dashboard-summary'

interface DashboardSecondaryColumnProps {
  permissions: {
    canReadServers: boolean
    canReadNodes: boolean
    canCreateNodes: boolean
    canReadGroups: boolean
    canReadUsers: boolean
    canReadJobs: boolean
  }
  nodesQuery: { isLoading: boolean; isError: boolean }
  jobsQuery: { isLoading: boolean; isError: boolean }
  jobStatsQuery: { data?: { processing?: number; pending?: number; failed?: number } }
  nodes?: NodeApiResponse[]
  servers?: NormalizedServer<CloudServer>[]
  groups?: RestServerGroup[]
  users?: User[]
  metrics: {
    allocatableMemory: number
    allocatedMemory: number
    memoryPercent: number
    memoryWarningAt: number
    memoryCriticalAt: number
    hostMemory: ReturnType<typeof import('./dashboard-helpers').computeHostMemory>
    hostDisk?: ReturnType<typeof import('./dashboard-helpers').computeHostDisk>
    totalDisk: number
    allocatedDisk: number
    diskPercent: number
    nodeOnlinePercent: number
    onlineNodes: number
    serversRunningPercent: number
    runningServers: number
    playerPercent: number
    totalPlayers: number
    playerCapacity: number
  }
  activeJobs: JobData[]
  recentFailedJobs: JobData[]
  lastCompletedJob?: JobData
  quickActions: Array<{ href: string; label: string; icon: typeof Boxes; tab?: string }>
  stateBreakdown: Array<{ label: string; count: number }>
  softwareBreakdown: Array<[string, number]>
  serversPerNode: Array<{ id: string; name: string; count: number }>
}

function renderHostDiskUsage(
  hostDisk: ReturnType<typeof import('./dashboard-helpers').computeHostDisk> | undefined,
) {
  if (!hostDisk) return null
  if (hostDisk.usedPercent != null && hostDisk.used != null) {
    return (
      <ResourceBar
        label="Host disk"
        percent={hostDisk.usedPercent}
        caption={`${hostDisk.used.toLocaleString()} / ${hostDisk.total.toLocaleString()} MB used`}
        icon={HardDrive}
      />
    )
  }
  return (
    <div className="flex items-center gap-2 text-sm">
      <HardDrive className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
      <span className="font-medium">Host disk</span>
      <span className="ml-auto text-xs tabular-nums text-muted-foreground">
        {hostDisk.total.toLocaleString()} MB · usage pending
      </span>
    </div>
  )
}

export function DashboardSecondaryColumn({
  permissions,
  nodesQuery,
  jobsQuery,
  jobStatsQuery,
  nodes,
  servers,
  groups,
  users,
  metrics,
  activeJobs,
  recentFailedJobs,
  lastCompletedJob,
  quickActions,
  stateBreakdown,
  softwareBreakdown,
  serversPerNode,
}: DashboardSecondaryColumnProps) {
  const {
    canReadServers,
    canReadNodes,
    canCreateNodes,
    canReadGroups,
    canReadUsers,
    canReadJobs,
  } = permissions

  return (
    <div className="space-y-4 lg:col-span-4">
      <SectionShell title="Capacity">
        {canReadNodes && nodesQuery.isLoading ? (
          <Skeleton className="h-24 w-full" />
        ) : canReadNodes && nodesQuery.isError ? (
          <p className="text-sm text-destructive">Failed to load capacity data</p>
        ) : !canReadNodes ? (
          <p className="text-sm text-muted-foreground">Node capacity requires nodes.read</p>
        ) : !nodes?.length ? (
          <p className="text-sm text-muted-foreground">
            No nodes registered.{' '}
            {canCreateNodes ? (
              <Link href="/nodes" className="text-primary hover:underline">
                Add a node
              </Link>
            ) : null}
          </p>
        ) : (
          <div className="space-y-3">
            {metrics.allocatableMemory > 0 ? (
              <ResourceBar
                label="Memory allocated"
                percent={metrics.memoryPercent}
                caption={`${metrics.allocatedMemory.toLocaleString()} / ${metrics.allocatableMemory.toLocaleString()} MB allocatable`}
                icon={MemoryStick}
                thresholds={{ warningAt: metrics.memoryWarningAt, criticalAt: metrics.memoryCriticalAt }}
              />
            ) : (
              <p className="text-xs text-muted-foreground">No allocatable memory configured</p>
            )}
            {metrics.hostMemory?.usedPercent != null ? (
              <ResourceBar
                label="Host memory"
                percent={metrics.hostMemory.usedPercent}
                caption={`${metrics.hostMemory.used!.toLocaleString()} / ${metrics.hostMemory.total.toLocaleString()} MB used`}
                icon={MemoryStick}
                thresholds={{ warningAt: metrics.memoryWarningAt, criticalAt: metrics.memoryCriticalAt }}
              />
            ) : metrics.hostMemory ? (
              <div className="flex items-center gap-2 text-sm">
                <MemoryStick className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                <span className="font-medium">Host memory</span>
                <span className="ml-auto text-xs tabular-nums text-muted-foreground">
                  {metrics.hostMemory.total.toLocaleString()} MB · usage pending
                </span>
              </div>
            ) : null}
            {metrics.totalDisk > 0 ? (
              <ResourceBar
                label="Disk allocated"
                percent={metrics.diskPercent}
                caption={`${metrics.allocatedDisk.toLocaleString()} / ${metrics.totalDisk.toLocaleString()} MB allocatable`}
                icon={HardDrive}
              />
            ) : null}
            {renderHostDiskUsage(metrics.hostDisk)}
            <ResourceBar
              label="Nodes online"
              percent={metrics.nodeOnlinePercent}
              caption={`${metrics.onlineNodes} of ${nodes.length} connected`}
              icon={Network}
              mode="availability"
            />
            {canReadServers ? (
              <>
                <ResourceBar
                  label="Servers running"
                  percent={metrics.serversRunningPercent}
                  caption={`${metrics.runningServers} of ${servers?.length ?? 0} running`}
                  icon={Server}
                  mode="availability"
                />
                {metrics.playerCapacity > 0 ? (
                  <ResourceBar
                    label="Player capacity"
                    percent={metrics.playerPercent}
                    caption={`${metrics.totalPlayers} / ${metrics.playerCapacity} slots`}
                    icon={Users}
                  />
                ) : null}
              </>
            ) : null}
          </div>
        )}
      </SectionShell>

      {quickActions.length > 0 ? (
        <SectionShell title="Quick actions" contentClassName="p-0">
          <ul className="divide-y divide-border/60">
            {quickActions.map((action) => (
              <li key={action.label}>
                <Link
                  href={action.href}
                  onClick={action.tab ? () => openAdminTab(action.tab!) : undefined}
                  className="flex items-center gap-2 px-3 py-2 text-sm text-foreground/90 transition-colors hover:bg-muted/40"
                >
                  <action.icon className="h-3.5 w-3.5 text-muted-foreground" />
                  <span className="flex-1">{action.label}</span>
                  <ArrowRight className="h-3 w-3 text-muted-foreground" />
                </Link>
              </li>
            ))}
          </ul>
        </SectionShell>
      ) : null}

      {canReadJobs ? (
        <SectionShell
          title="Jobs & tasks"
          action={
            <Button variant="ghost" size="sm" className="h-7 text-xs" asChild>
              <Link href="/admin" className="gap-1" onClick={() => openAdminTab('jobs')}>
                Open <ArrowRight className="h-3 w-3" />
              </Link>
            </Button>
          }
        >
          {jobsQuery.isLoading ? (
            <Skeleton className="h-16 w-full" />
          ) : jobsQuery.isError ? (
            <p className="text-sm text-destructive">Failed to load jobs</p>
          ) : (
            <div className="space-y-2 text-sm">
              <div className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
                <span className="tabular-nums">
                  <span className="font-medium text-foreground">
                    {jobStatsQuery.data?.processing ?? activeJobs.filter((j) => j.status === JobStatus.PROCESSING).length}
                  </span>{' '}
                  running
                </span>
                <span className="tabular-nums">
                  <span className="font-medium text-foreground">
                    {jobStatsQuery.data?.pending ?? activeJobs.filter((j) => j.status === JobStatus.PENDING).length}
                  </span>{' '}
                  queued
                </span>
                {(jobStatsQuery.data?.failed ?? recentFailedJobs.length) > 0 ? (
                  <span className="tabular-nums text-destructive">
                    {jobStatsQuery.data?.failed ?? recentFailedJobs.length} failed
                  </span>
                ) : null}
              </div>

              {activeJobs.length === 0 && recentFailedJobs.length === 0 ? (
                <p className="text-xs text-muted-foreground">
                  No active jobs
                  {lastCompletedJob ? (
                    <>
                      {' · '}Last completed {formatRelativeTime(lastCompletedJob.completedAt || lastCompletedJob.createdAt)}
                      {' '}({jobTypeToJSON(lastCompletedJob.type)})
                    </>
                  ) : null}
                </p>
              ) : (
                <ul className="space-y-1.5">
                  {activeJobs.slice(0, 4).map((job) => (
                    <li key={job.id} className="flex items-center gap-2 text-xs">
                      {job.status === JobStatus.PROCESSING ? (
                        <Loader2 className="h-3 w-3 shrink-0 animate-spin text-primary" />
                      ) : (
                        <Clock className="h-3 w-3 shrink-0 text-warning" />
                      )}
                      <span className="min-w-0 flex-1 truncate">{jobTypeToJSON(job.type)}</span>
                      <span className="tabular-nums text-muted-foreground">{job.progress}%</span>
                    </li>
                  ))}
                  {recentFailedJobs.map((job) => (
                    <li key={job.id} className="flex items-center gap-2 text-xs text-destructive">
                      <XCircle className="h-3 w-3 shrink-0" />
                      <span className="min-w-0 flex-1 truncate">{jobTypeToJSON(job.type)} failed</span>
                      <span className="text-muted-foreground">
                        {formatRelativeTime(job.completedAt || job.createdAt)}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )}
        </SectionShell>
      ) : null}

      <SectionShell title="Platform summary">
        <div className="space-y-3 text-sm">
          <div className="grid grid-cols-2 gap-x-3 gap-y-1.5 text-xs">
            {canReadServers ? <SummaryStat label="Servers" value={servers?.length ?? 0} /> : null}
            {canReadNodes ? <SummaryStat label="Nodes" value={nodes?.length ?? 0} /> : null}
            {canReadGroups ? <SummaryStat label="Game Server Groups" value={groups?.length ?? 0} /> : null}
            {canReadUsers ? <SummaryStat label="Users" value={users?.length ?? 0} /> : null}
          </div>

          {canReadServers && stateBreakdown.length > 0 ? (
            <SummaryBlock title="By state">
              {stateBreakdown.map((row) => (
                <SummaryRow key={row.label} label={row.label} value={row.count} />
              ))}
            </SummaryBlock>
          ) : null}

          {canReadServers && softwareBreakdown.length > 0 ? (
            <SummaryBlock title="By type">
              {softwareBreakdown.slice(0, 5).map(([label, count]) => (
                <SummaryRow key={label} label={label} value={count} />
              ))}
            </SummaryBlock>
          ) : null}

          {canReadServers && canReadNodes && serversPerNode.length > 0 ? (
            <SummaryBlock title="Servers per node">
              {serversPerNode.map((row) => (
                <SummaryRow key={row.id} label={row.name} value={row.count} />
              ))}
            </SummaryBlock>
          ) : null}
        </div>
      </SectionShell>
    </div>
  )
}
