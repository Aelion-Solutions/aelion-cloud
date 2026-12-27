'use client'

import { useMemo, useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, JobData, JobStats } from '@aelion/shared'
import { JobStatus, jobStatusToJSON, jobTypeToJSON } from '@aelion/shared'
import {
  Boxes,
  RefreshCw,
  X,
  Clock,
  CheckCircle2,
  Loader2,
  Search,
  Trash2,
  Eye,
} from 'lucide-react'
import { toast } from 'sonner'
import { normalizeJobStatus } from '@/lib/jobs-ui'
import { api } from '@/lib/api'
import { formatDateTime, formatDuration } from '@/lib/format-date'
import { cn } from '@/lib/utils'
import {
  ActionButton,
  EmptyView,
  Field,
  KeyValueRow,
  LedgerTable,
  ProgressMeter,
  SelectField,
  SkeletonBlock,
  StatusMark,
  VantageModal,
  type LedgerColumn,
  type LedgerRowStatus,
  type ProgressMeterTone,
  type StatusTone,
} from '@/ui'
import { BackendOfflineNotice } from './backend-offline-notice'
import {
  AdminMetricRow,
  AdminPanel,
  AdminPanelBody,
  AdminPanelHeader,
  AdminRefreshButton,
  formatAdminError,
} from './admin-surface'

interface JobsTabProps {
  enabled: boolean
  canManageJobs?: boolean
}

const STATUS_OPTIONS = [
  { value: 'all', label: 'All statuses' },
  { value: 'pending', label: 'Pending' },
  { value: 'processing', label: 'Processing' },
  { value: 'completed', label: 'Completed' },
  { value: 'failed', label: 'Failed' },
  { value: 'cancelled', label: 'Cancelled' },
] as const

const TYPE_OPTIONS = [
  { value: 'all', label: 'All types' },
  { value: 'server.start', label: 'Server start' },
  { value: 'server.stop', label: 'Server stop' },
  { value: 'server.restart', label: 'Server restart' },
  { value: 'server.backup', label: 'Server backup' },
  { value: 'system.cleanup', label: 'System cleanup' },
  { value: 'template.sync', label: 'Template sync' },
] as const

function getJobStatusTone(status: number): StatusTone {
  switch (status) {
    case JobStatus.COMPLETED:
      return 'live'
    case JobStatus.PROCESSING:
      return 'active'
    case JobStatus.PENDING:
      return 'warn'
    case JobStatus.FAILED:
      return 'fault'
    default:
      return 'neutral'
  }
}

function getJobProgressTone(status: number): ProgressMeterTone {
  switch (status) {
    case JobStatus.COMPLETED:
      return 'live'
    case JobStatus.PROCESSING:
      return 'active'
    case JobStatus.FAILED:
      return 'fault'
    default:
      return 'neutral'
  }
}

function getJobRowStatus(status: number): LedgerRowStatus {
  switch (status) {
    case JobStatus.COMPLETED:
      return 'live'
    case JobStatus.PROCESSING:
      return 'active'
    case JobStatus.PENDING:
      return 'warn'
    case JobStatus.FAILED:
      return 'fault'
    default:
      return 'muted'
  }
}

export function JobsTab({ enabled, canManageJobs = true }: JobsTabProps) {
  const queryClient = useQueryClient()
  const [selectedJob, setSelectedJob] = useState<JobData | null>(null)
  const [filterStatus, setFilterStatus] = useState<string>('all')
  const [filterType, setFilterType] = useState<string>('all')
  const [searchQuery, setSearchQuery] = useState('')

  const { data: stats, isLoading: statsLoading } = useQuery<JobStats>({
    queryKey: ['job-stats'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<JobStats>>('/api/jobs/stats')
      return response.data.data as JobStats
    },
    enabled,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  })

  const { data: jobs, isLoading: jobsLoading, isError, refetch, isFetching } = useQuery<JobData[]>({
    queryKey: ['jobs', filterStatus, filterType],
    queryFn: async () => {
      const params = new URLSearchParams()
      if (filterStatus !== 'all') params.append('status', filterStatus)
      if (filterType !== 'all') params.append('type', filterType)
      params.append('limit', '50')

      const response = await api.get<ApiResponse<JobData[]>>(`/api/jobs?${params.toString()}`)
      return response.data.data || []
    },
    enabled,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  })

  const cancelJobMutation = useMutation({
    mutationFn: async (jobId: string) => {
      await api.delete(`/api/jobs/${jobId}`)
    },
    onSuccess: () => {
      toast.success('Job cancelled successfully')
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
      void queryClient.invalidateQueries({ queryKey: ['job-stats'] })
    },
    onError: (error) => {
      toast.error(formatAdminError(error, 'Failed to cancel job'))
    },
  })

  const cleanupMutation = useMutation({
    mutationFn: async () => {
      await api.post('/api/jobs/cleanup')
    },
    onSuccess: () => {
      toast.success('Old jobs cleaned up successfully')
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
      void queryClient.invalidateQueries({ queryKey: ['job-stats'] })
    },
    onError: (error) => {
      toast.error(formatAdminError(error, 'Failed to cleanup jobs'))
    },
  })

  const recoverStaleMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post<ApiResponse<{ recovered?: number; processingRecovered?: number }>>(
        '/api/jobs/maintenance',
        { action: 'recover-stale', staleMinutes: 35 },
      )
      return response.data.data
    },
    onSuccess: (data) => {
      const total = (data?.recovered ?? 0) + (data?.processingRecovered ?? 0)
      toast.success(total > 0 ? `Recovered ${total} stale job(s)` : 'No stale jobs found')
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
      void queryClient.invalidateQueries({ queryKey: ['job-stats'] })
    },
    onError: (error) => {
      toast.error(formatAdminError(error, 'Failed to recover stale jobs'))
    },
  })

  const filteredJobs = useMemo(
    () =>
      (jobs ?? []).filter((job) => {
        const typeLabel = typeof job.type === 'string' ? job.type : jobTypeToJSON(job.type)
        if (searchQuery && !typeLabel.toLowerCase().includes(searchQuery.toLowerCase())) {
          return false
        }
        return true
      }),
    [jobs, searchQuery],
  )

  const columns = useMemo<LedgerColumn<JobData>[]>(
    () => [
      {
        id: 'type',
        header: 'Type',
        render: (job) => (
          <span className="font-mono text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
            {typeof job.type === 'string' ? job.type : jobTypeToJSON(job.type)}
          </span>
        ),
      },
      {
        id: 'status',
        header: 'Status',
        render: (job) => {
          const jobStatus = normalizeJobStatus(job.status)
          return (
            <StatusMark
              tone={getJobStatusTone(jobStatus)}
              variant="tag"
              label={jobStatusToJSON(jobStatus)}
            />
          )
        },
      },
      {
        id: 'progress',
        header: 'Progress',
        className: 'w-40',
        render: (job) => {
          const jobStatus = normalizeJobStatus(job.status)
          return (
            <div className="flex items-center gap-2">
              <ProgressMeter
                value={job.progress ?? 0}
                tone={getJobProgressTone(jobStatus)}
                size="sm"
                className="w-24"
              />
              <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                {job.progress}%
              </span>
            </div>
          )
        },
      },
      {
        id: 'created',
        header: 'Created',
        numeric: true,
        render: (job) => (
          <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
            {formatDateTime(job.createdAt)}
          </span>
        ),
      },
      {
        id: 'duration',
        header: 'Duration',
        numeric: true,
        render: (job) => {
          const durationMs =
            job.completedAt && job.createdAt
              ? new Date(job.completedAt).getTime() - new Date(job.createdAt).getTime()
              : null
          const label =
            durationMs !== null
              ? formatDuration(durationMs)
              : job.startedAt
                ? 'In progress'
                : '—'
          return <span className="text-[0.75rem] text-[var(--ae-text-muted)]">{label}</span>
        },
      },
      {
        id: 'actions',
        header: 'Actions',
        align: 'right',
        render: (job) => {
          const jobStatus = normalizeJobStatus(job.status)
          return (
            <div className="inline-flex items-center justify-end gap-1">
              <ActionButton
                variant="ghost"
                size="icon"
                className="h-7 w-7"
                aria-label="Inspect job details"
                onClick={() => setSelectedJob(job)}
              >
                <Eye size={15} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
              {canManageJobs && (jobStatus === JobStatus.PENDING || jobStatus === JobStatus.PROCESSING) ? (
                <ActionButton
                  variant="ghost"
                  size="icon"
                  className="h-7 w-7"
                  onClick={() => cancelJobMutation.mutate(job.id)}
                  disabled={cancelJobMutation.isPending}
                  title="Cancel job"
                  aria-label="Cancel job"
                >
                  <X size={15} strokeWidth={1.5} aria-hidden="true" />
                </ActionButton>
              ) : null}
            </div>
          )
        },
      },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [cancelJobMutation.isPending],
  )

  if (!enabled) {
    return (
      <EmptyView
        title="Access denied"
        description="You do not have permission to view background jobs"
      />
    )
  }

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Background Jobs</h2>

      {isError ? (
        <BackendOfflineNotice onRetry={() => void refetch()} isRetrying={isFetching} />
      ) : null}

      {statsLoading ? (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <SkeletonBlock key={i} className="h-[72px] w-full" radius="md" />
          ))}
        </div>
      ) : (
        <AdminMetricRow
          items={[
            { key: 'total', label: 'Total jobs', value: stats?.total || 0, icon: Boxes, tone: 'neutral' },
            { key: 'pending', label: 'Pending', value: stats?.pending || 0, icon: Clock, tone: (stats?.pending ?? 0) > 0 ? 'warn' : 'neutral' },
            {
              key: 'processing',
              label: 'Processing',
              value: stats?.processing || 0,
              icon: Loader2,
              tone: (stats?.processing ?? 0) > 0 ? 'active' : 'neutral',
            },
            { key: 'completed', label: 'Completed', value: stats?.completed || 0, icon: CheckCircle2, tone: 'live' },
          ]}
        />
      )}

      <AdminPanel>
        <AdminPanelHeader
          title="Job queue"
          actions={
            <>
              {canManageJobs ? (
                <>
                  <ActionButton
                    variant="outline"
                    size="sm"
                    onClick={() => recoverStaleMutation.mutate()}
                    disabled={recoverStaleMutation.isPending}
                    leadingIcon={
                      <RefreshCw
                        size={14}
                        strokeWidth={1.5}
                        className={cn(recoverStaleMutation.isPending ? 'animate-spin' : undefined)}
                      />
                    }
                  >
                    Recover Stale
                  </ActionButton>
                  <ActionButton
                    variant="outline"
                    size="sm"
                    loading={cleanupMutation.isPending}
                    onClick={() => cleanupMutation.mutate()}
                    leadingIcon={<Trash2 size={14} strokeWidth={1.5} />}
                  >
                    Clean Old Jobs
                  </ActionButton>
                </>
              ) : null}
              <AdminRefreshButton
                onRefresh={() => refetch()}
                isRefreshing={isFetching}
                iconOnly
              />
            </>
          }
        />

        <div className="flex flex-wrap items-center gap-2 border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-4 py-3">
          <Field
            wrapperClassName="min-w-[200px] flex-1 max-w-sm"
            leadingAdornment={<Search size={15} strokeWidth={1.5} aria-hidden="true" />}
            placeholder="Filter job type"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
          />
          <div className="w-40">
            <SelectField
              aria-label="Filter job status"
              value={filterStatus}
              onValueChange={setFilterStatus}
              options={STATUS_OPTIONS}
            />
          </div>
          <div className="w-48">
            <SelectField
              aria-label="Filter job type"
              value={filterType}
              onValueChange={setFilterType}
              options={TYPE_OPTIONS}
            />
          </div>
        </div>

        <AdminPanelBody className="p-0">
          {jobsLoading ? (
            <div className="space-y-2 p-4">
              {Array.from({ length: 5 }).map((_, i) => (
                <SkeletonBlock key={i} className="h-10 w-full" />
              ))}
            </div>
          ) : (
            <LedgerTable
              rows={filteredJobs}
              columns={columns}
              getRowKey={(job) => job.id}
              getRowStatus={(job) => getJobRowStatus(normalizeJobStatus(job.status))}
              getRowDegradedLabel={(job) => {
                const s = normalizeJobStatus(job.status)
                if (s === JobStatus.FAILED) return 'Failed'
                return undefined
              }}
              caption="Background jobs"
              className="rounded-none border-0"
              emptyState={
                <EmptyView
                  icon={Boxes}
                  title="No jobs found"
                  className="rounded-none border-0 py-8"
                />
              }
            />
          )}
        </AdminPanelBody>
      </AdminPanel>

      <VantageModal
        open={!!selectedJob}
        onOpenChange={(open) => {
          if (!open) setSelectedJob(null)
        }}
        size="lg"
        title="Job Details"
        description={selectedJob ? `ID: ${selectedJob.id}` : undefined}
        footer={
          <ActionButton variant="outline" size="sm" onClick={() => setSelectedJob(null)}>
            Close
          </ActionButton>
        }
      >
        {selectedJob ? (
          <div className="space-y-4">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-3">
              <KeyValueRow
                label="Type"
                value={typeof selectedJob.type === 'string' ? selectedJob.type : jobTypeToJSON(selectedJob.type)}
                mono
              />
              <KeyValueRow
                label="Status"
                value={
                  <StatusMark
                    tone={getJobStatusTone(normalizeJobStatus(selectedJob.status))}
                    variant="tag"
                    label={jobStatusToJSON(normalizeJobStatus(selectedJob.status))}
                  />
                }
              />
              <KeyValueRow label="Priority" value={selectedJob.priority} mono />
              <KeyValueRow label="Progress" value={`${selectedJob.progress}%`} mono />
              <KeyValueRow
                label="Attempts"
                value={`${selectedJob.attempts} / ${selectedJob.maxAttempts}`}
                mono
              />
              <KeyValueRow label="Queue" value={selectedJob.queueName} mono />
              <KeyValueRow label="Created" value={formatDateTime(selectedJob.createdAt, { includeSeconds: true })} mono />
              {selectedJob.startedAt ? (
                <KeyValueRow label="Started" value={formatDateTime(selectedJob.startedAt, { includeSeconds: true })} mono />
              ) : null}
              {selectedJob.completedAt ? (
                <KeyValueRow label="Completed" value={formatDateTime(selectedJob.completedAt, { includeSeconds: true })} mono />
              ) : null}
            </div>

            <div className="space-y-1.5">
              <p className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">Payload</p>
              <pre className="overflow-x-auto rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-console)] p-3 font-mono text-[0.75rem] leading-5 text-[var(--ae-console-text)]">
                {JSON.stringify(selectedJob.payload, null, 2)}
              </pre>
            </div>

            {selectedJob.result !== undefined ? (
              <div className="space-y-1.5">
                <p className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">Result</p>
                <pre className="overflow-x-auto rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-console)] p-3 font-mono text-[0.75rem] leading-5 text-[var(--ae-console-text)]">
                  {JSON.stringify(selectedJob.result, null, 2)}
                </pre>
              </div>
            ) : null}

            {selectedJob.error ? (
              <div className="space-y-1.5">
                <p className="text-[0.8125rem] font-medium text-[var(--ae-status-fault)]">Error</p>
                <pre className="overflow-x-auto rounded-[var(--ae-radius-sm)] border border-[var(--ae-status-fault)] bg-[var(--ae-status-fault-soft)] p-3 font-mono text-[0.75rem] leading-5 text-[var(--ae-status-fault-soft-fg)]">
                  {selectedJob.error}
                </pre>
              </div>
            ) : null}
          </div>
        ) : null}
      </VantageModal>
    </div>
  )
}
