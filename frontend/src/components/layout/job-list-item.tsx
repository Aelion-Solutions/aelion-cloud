'use client'

import type { ComponentType } from 'react'
import { Badge } from '@/components/ui/badge'
import { formatJobStatusLabel, formatJobTypeLabel, JobStatus } from '@aelion/shared'
import { getJobDetail, normalizeJobStatus } from '@/lib/jobs-ui'
import type { PanelJobUpdate } from '@/lib/rpc'
import { cn } from '@/lib/utils'
import { CheckCircle2, Clock, Loader2, XCircle } from 'lucide-react'

const statusIcon: Partial<Record<JobStatus, ComponentType<{ className?: string }>>> = {
  [JobStatus.PENDING]: Clock,
  [JobStatus.PROCESSING]: Loader2,
  [JobStatus.COMPLETED]: CheckCircle2,
  [JobStatus.FAILED]: XCircle,
  [JobStatus.CANCELLED]: XCircle,
}

function progressBarClass(jobStatus: JobStatus): string {
  switch (jobStatus) {
    case JobStatus.COMPLETED:
      return 'bg-success'
    case JobStatus.PROCESSING:
      return 'bg-primary'
    case JobStatus.PENDING:
      return 'bg-warning'
    case JobStatus.FAILED:
      return 'bg-destructive'
    default:
      return 'bg-muted-foreground'
  }
}

interface JobListItemProps {
  job: PanelJobUpdate
}

export function JobListItem({ job }: JobListItemProps) {
  const jobStatus = normalizeJobStatus(job.status)
  const Icon = statusIcon[jobStatus] ?? Clock
  const isProcessing = jobStatus === JobStatus.PROCESSING
  const detail = getJobDetail(job)
  const progress = Math.max(0, Math.min(100, job.progress ?? 0))

  return (
    <li className="px-4 py-2.5">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="truncate text-sm font-medium">{formatJobTypeLabel(job.type)}</p>
          <p className="text-[11px] tabular-nums text-muted-foreground">
            {new Date(job.createdAt).toLocaleString()}
          </p>
        </div>
        <Badge
          variant={jobStatus === JobStatus.FAILED ? 'destructive' : 'outline'}
          className="h-5 shrink-0 gap-1 px-1.5 text-[10px]"
        >
          <Icon className={cn('h-3 w-3', isProcessing && 'animate-spin')} />
          {formatJobStatusLabel(job.status)}
        </Badge>
      </div>

      <div className="mt-2">
        <div className="h-1 w-full overflow-hidden rounded-full bg-muted">
          <div
            className={cn('h-full transition-all', progressBarClass(jobStatus))}
            style={{ width: `${progress}%` }}
          />
        </div>
        <p className="mt-1 text-[11px] tabular-nums text-muted-foreground">{job.progress ?? 0}%</p>
      </div>

      {detail ? (
        <p className="mt-1.5 line-clamp-2 text-xs text-muted-foreground">{detail}</p>
      ) : null}

      {job.error && jobStatus === JobStatus.FAILED ? (
        <p className="mt-1.5 line-clamp-2 text-xs text-destructive">{job.error}</p>
      ) : null}
    </li>
  )
}
