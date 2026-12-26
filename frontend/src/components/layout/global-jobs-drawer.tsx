'use client'

import { useEffect, useMemo, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/lib/api'
import type { PanelJobUpdate } from '@/lib/rpc'
import {
  canManageJobs,
  canReadAllJobs,
  canReadJobs,
  getJobDetail,
  normalizeJobStatus,
} from '@/lib/jobs-ui'
import { recentJobsQueryKey } from '@/lib/jobs-panel-cache'
import { useAuthStore } from '@/stores/auth'
import {
  ActionButton,
  EmptyView,
  Tag,
  VantageDrawer,
  VantageTooltip,
} from '@/ui'
import { Boxes } from 'lucide-react'
import { toast } from 'sonner'
import { JobStatus, formatJobTypeLabel, type JobData } from '@aelion/shared'
import { JobListItem } from './job-list-item'

type DrawerJob = PanelJobUpdate

export interface GlobalJobsDrawerProps {
  variant?: 'default' | 'sidebar'
}

export function GlobalJobsDrawer({ variant = 'default' }: GlobalJobsDrawerProps = {}) {
  const queryClient = useQueryClient()
  const user = useAuthStore((state) => state.user)
  const [open, setOpen] = useState(false)
  const [isClearing, setIsClearing] = useState(false)
  const announcedTerminalStatus = useRef<Map<string, JobStatus>>(new Map())
  const seededTerminalJobs = useRef(false)

  const enabled = canReadJobs(user)
  const showAllJobs = canReadAllJobs(user)
  const canClearJobs = canManageJobs(user)

  const { data: jobs = [], isFetched } = useQuery<DrawerJob[]>({
    queryKey: recentJobsQueryKey(showAllJobs, user?.id ?? ''),
    queryFn: async () => {
      const params = new URLSearchParams({ limit: '20' })
      if (!showAllJobs && user?.id) {
        params.set('createdBy', user.id)
      }
      const response = await api.get<{ data: DrawerJob[] }>(`/api/jobs?${params.toString()}`)
      return [...response.data.data].sort(
        (a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime(),
      )
    },
    enabled: enabled && Boolean(user?.id),
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  })

  useEffect(() => {
    if (!enabled || !user?.id) {
      announcedTerminalStatus.current.clear()
      seededTerminalJobs.current = false
    }
  }, [enabled, user?.id])

  useEffect(() => {
    if (!enabled || !user?.id || !isFetched) {
      return
    }

    if (!seededTerminalJobs.current) {
      for (const job of jobs) {
        const jobStatus = normalizeJobStatus(job.status)
        if (
          jobStatus === JobStatus.COMPLETED ||
          jobStatus === JobStatus.FAILED ||
          jobStatus === JobStatus.CANCELLED
        ) {
          announcedTerminalStatus.current.set(job.id, jobStatus)
        }
      }
      seededTerminalJobs.current = true
      return
    }

    for (const job of jobs) {
      const jobStatus = normalizeJobStatus(job.status)
      if (
        jobStatus !== JobStatus.COMPLETED &&
        jobStatus !== JobStatus.FAILED &&
        jobStatus !== JobStatus.CANCELLED
      ) {
        continue
      }

      const previousStatus = announcedTerminalStatus.current.get(job.id)
      if (previousStatus === jobStatus) {
        continue
      }

      announcedTerminalStatus.current.set(job.id, jobStatus)

      if (jobStatus === JobStatus.COMPLETED) {
        toast.success(`Job completed: ${formatJobTypeLabel(job.type)}`)
      } else if (jobStatus === JobStatus.FAILED) {
        toast.error(`Job failed: ${formatJobTypeLabel(job.type)}`, {
          description: job.error || getJobDetail(job) || 'Background job finished with an error',
        })
      } else {
        toast('Job cancelled', {
          description: formatJobTypeLabel(job.type),
        })
      }
    }
  }, [jobs, enabled, user?.id, isFetched])

  const activeCount = useMemo(
    () =>
      jobs.filter((job) => {
        const status = normalizeJobStatus(job.status)
        return status === JobStatus.PENDING || status === JobStatus.PROCESSING
      }).length,
    [jobs],
  )

  const terminalCount = useMemo(
    () =>
      jobs.filter((job) => {
        const status = normalizeJobStatus(job.status)
        return (
          status === JobStatus.COMPLETED ||
          status === JobStatus.FAILED ||
          status === JobStatus.CANCELLED
        )
      }).length,
    [jobs],
  )

  const handleClearTerminalJobs = async () => {
    if (isClearing) {
      return
    }

    setIsClearing(true)
    try {
      const response = await api.post<{ data?: { cleared?: number } }>('/api/jobs/maintenance', {
        action: 'clear-terminal',
      })

      const cleared = response.data?.data?.cleared ?? 0
      const isActiveJob = (job: { status: JobStatus | string }) => {
        const status = normalizeJobStatus(job.status)
        return status === JobStatus.PENDING || status === JobStatus.PROCESSING
      }

      if (user?.id) {
        queryClient.setQueryData<DrawerJob[]>(
          recentJobsQueryKey(showAllJobs, user.id),
          (current) => current?.filter(isActiveJob) ?? [],
        )
      }

      queryClient.setQueriesData<JobData[]>(
        {
          predicate: (query) =>
            query.queryKey[0] === 'jobs' && query.queryKey[1] !== 'recent',
        },
        (current) => current?.filter((job) => isActiveJob(job)) ?? current,
      )

      void queryClient.invalidateQueries({ queryKey: ['job-stats'] })
      toast.success(`Cleared ${cleared} terminal job${cleared === 1 ? '' : 's'}.`)
    } catch {
      toast.error('Failed to clear jobs.')
    } finally {
      setIsClearing(false)
    }
  }

  if (!enabled) {
    return null
  }

  const triggerLabel = activeCount > 0 ? `Jobs (${activeCount} active)` : 'Jobs'

  const trigger =
    variant === 'sidebar' ? (
      <VantageTooltip content={triggerLabel}>
        <ActionButton
          variant="ghost"
          size="icon"
          className="relative h-8 w-8"
          aria-label={triggerLabel}
          data-global-jobs-trigger
          onClick={() => setOpen(true)}
        >
          <Boxes size={16} strokeWidth={1.5} aria-hidden="true" />
          {activeCount > 0 ? (
            <span
              className="absolute -right-0.5 -top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-[var(--ae-action-primary-bg)] px-1 font-mono text-[0.6875rem] font-medium leading-none text-[var(--ae-action-primary-fg)] tabular-nums"
              aria-hidden="true"
            >
              {activeCount > 9 ? '9+' : activeCount}
            </span>
          ) : null}
        </ActionButton>
      </VantageTooltip>
    ) : (
      <ActionButton
        variant="secondary"
        size="sm"
        className="h-8 gap-2 px-2.5"
        aria-label={triggerLabel}
        data-global-jobs-trigger
        onClick={() => setOpen(true)}
      >
        <Boxes size={15} strokeWidth={1.5} aria-hidden="true" />
        <span>Jobs</span>
        {activeCount > 0 ? (
          <Tag tone="mono" className="px-1.5 py-0">
            {activeCount}
          </Tag>
        ) : null}
      </ActionButton>
    )

  return (
    <>
      {trigger}
      <VantageDrawer
        open={open}
        onOpenChange={setOpen}
        size="md"
        title="Background jobs"
        description={
          showAllJobs ? 'Live activity for all recent jobs' : 'Live activity for jobs you created'
        }
        bodyClassName="p-0"
      >
        {canClearJobs ? (
          <div className="flex items-center justify-between gap-2 border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-4 py-2">
            <p className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
              {activeCount} active · {terminalCount} done
            </p>
            <ActionButton
              variant="ghost"
              size="sm"
              onClick={handleClearTerminalJobs}
              disabled={isClearing || terminalCount === 0}
            >
              {isClearing ? 'Clearing…' : 'Clear done'}
            </ActionButton>
          </div>
        ) : null}

        {jobs.length === 0 ? (
          <div className="p-4">
            <EmptyView
              icon={Boxes}
              title="No recent jobs yet"
              description="Background operations appear here when triggered"
            />
          </div>
        ) : (
          <ul className="divide-y divide-[var(--ae-border-subtle)]">
            {jobs.map((job) => (
              <JobListItem key={job.id} job={job} />
            ))}
          </ul>
        )}
      </VantageDrawer>
    </>
  )
}
