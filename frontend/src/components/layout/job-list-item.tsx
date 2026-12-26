'use client'

import { formatJobStatusLabel, formatJobTypeLabel, JobStatus } from '@aelion/shared'
import { formatDateTime } from '@/lib/format-date'
import { getJobDetail, normalizeJobStatus } from '@/lib/jobs-ui'
import type { PanelJobUpdate } from '@/lib/rpc'
import { ProgressMeter, StatusMark, type ProgressMeterTone, type StatusTone } from '@/ui'

function mapJobStatusTone(jobStatus: JobStatus): StatusTone {
  switch (jobStatus) {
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

function mapProgressTone(jobStatus: JobStatus): ProgressMeterTone {
  switch (jobStatus) {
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

interface JobListItemProps {
  job: PanelJobUpdate
}

export function JobListItem({ job }: JobListItemProps) {
  const jobStatus = normalizeJobStatus(job.status)
  const detail = getJobDetail(job)
  const progress = Math.max(0, Math.min(100, job.progress ?? 0))

  return (
    <li className="px-4 py-3">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="truncate text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
            {formatJobTypeLabel(job.type)}
          </p>
          <p className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
            {formatDateTime(job.createdAt)}
          </p>
        </div>
        <StatusMark
          tone={mapJobStatusTone(jobStatus)}
          variant="tag"
          label={formatJobStatusLabel(job.status)}
          className="shrink-0"
        />
      </div>

      <div className="mt-2.5">
        <ProgressMeter
          value={progress}
          max={100}
          tone={mapProgressTone(jobStatus)}
          size="sm"
          detail={`${job.progress ?? 0}%`}
        />
      </div>

      {detail ? (
        <p className="mt-1.5 line-clamp-2 text-[0.75rem] text-[var(--ae-text-secondary)]">
          {detail}
        </p>
      ) : null}

      {job.error && jobStatus === JobStatus.FAILED ? (
        <p className="mt-1.5 line-clamp-2 text-[0.75rem] text-[var(--ae-status-fault)]">
          {job.error}
        </p>
      ) : null}
    </li>
  )
}
