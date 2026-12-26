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
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from '@/components/ui/sheet'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  Boxes,
} from 'lucide-react'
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

    // First successful fetch: remember terminal jobs without toasting.
    if (!seededTerminalJobs.current) {
      for (const job of jobs) {
        const jobStatus = normalizeJobStatus(job.status)
        if (
          jobStatus === JobStatus.COMPLETED
          || jobStatus === JobStatus.FAILED
          || jobStatus === JobStatus.CANCELLED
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
        jobStatus !== JobStatus.COMPLETED
        && jobStatus !== JobStatus.FAILED
        && jobStatus !== JobStatus.CANCELLED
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
          description: job.error || getJobDetail(job) || 'Background job finished with an error.',
        })
      } else {
        toast('Job cancelled', {
          description: formatJobTypeLabel(job.type),
        })
      }
    }
  }, [jobs, enabled, user?.id, isFetched])

  const activeCount = useMemo(
    () => jobs.filter((job) => {
      const status = normalizeJobStatus(job.status)
      return status === JobStatus.PENDING || status === JobStatus.PROCESSING
    }).length,
    [jobs],
  )

  const terminalCount = useMemo(
    () => jobs.filter((job) => {
      const status = normalizeJobStatus(job.status)
      return status === JobStatus.COMPLETED || status === JobStatus.FAILED || status === JobStatus.CANCELLED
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
            query.queryKey[0] === 'jobs'
            && query.queryKey[1] !== 'recent',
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

  return (
    <Sheet>
      {variant === 'sidebar' ? (
        <Tooltip>
          <TooltipTrigger asChild>
            <SheetTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                className="relative h-8 w-8"
                aria-label={triggerLabel}
                data-global-jobs-trigger
              >
                <Boxes className="h-4 w-4" />
                {activeCount > 0 && (
                  <span
                    className="absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-primary px-1 text-[10px] font-semibold leading-none text-primary-foreground tabular-nums"
                    aria-hidden="true"
                  >
                    {activeCount > 9 ? '9+' : activeCount}
                  </span>
                )}
              </Button>
            </SheetTrigger>
          </TooltipTrigger>
          <TooltipContent>{triggerLabel}</TooltipContent>
        </Tooltip>
      ) : (
        <SheetTrigger asChild>
          <Button
            className="h-8 gap-2 px-2.5 shadow-none border border-border/70"
            variant="secondary"
            aria-label={triggerLabel}
            data-global-jobs-trigger
          >
            <Boxes className="h-3.5 w-3.5" />
            <span className="text-sm">Jobs</span>
            {activeCount > 0 && (
              <Badge variant="outline" className="ml-0.5 h-5 px-1.5 text-[10px] tabular-nums">
                {activeCount}
              </Badge>
            )}
          </Button>
        </SheetTrigger>
      )}
      <SheetContent className="flex w-full flex-col overflow-hidden p-0 sm:max-w-md">
          <SheetHeader className="shrink-0 border-b border-border/60 px-4 py-3 pr-10 text-left">
            <SheetTitle>Background jobs</SheetTitle>
            <SheetDescription>
              {showAllJobs ? 'Live activity for all recent jobs.' : 'Live activity for jobs you created.'}
            </SheetDescription>
          </SheetHeader>

          {canClearJobs && (
            <div className="flex shrink-0 items-center justify-between gap-2 border-b border-border/60 px-4 py-2">
              <p className="text-[10px] uppercase tracking-wide text-muted-foreground tabular-nums">
                {activeCount} active · {terminalCount} done
              </p>
              <Button
                variant="ghost"
                size="sm"
                className="h-7 text-xs"
                onClick={handleClearTerminalJobs}
                disabled={isClearing || terminalCount === 0}
              >
                {isClearing ? 'Clearing…' : 'Clear done'}
              </Button>
            </div>
          )}

          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
            {jobs.length === 0 ? (
              <p className="px-4 py-6 text-center text-sm text-muted-foreground">
                No recent jobs yet.
              </p>
            ) : (
              <ul className="divide-y divide-border/60">
                {jobs.map((job) => (
                  <JobListItem key={job.id} job={job} />
                ))}
              </ul>
            )}
          </div>
      </SheetContent>
    </Sheet>
  )
}
