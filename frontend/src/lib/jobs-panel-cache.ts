import type { JobData } from '@aelion/shared'
import { jobTypeFromJSON } from '@aelion/shared'
import type { PanelJobUpdate } from '@/lib/rpc'
import { mergeJobs, normalizeJobStatus } from '@/lib/jobs-ui'

export function panelJobToJobData(job: PanelJobUpdate, existing?: JobData): JobData {
  return {
    id: job.id,
    type: existing?.type ?? jobTypeFromJSON(job.type),
    status: normalizeJobStatus(job.status),
    priority: existing?.priority ?? 0,
    payload: existing?.payload ?? {},
    result: job.result ?? existing?.result,
    error: job.error ?? existing?.error,
    resourceType: job.resourceType ?? existing?.resourceType,
    resourceId: job.resourceId ?? existing?.resourceId,
    progress: job.progress,
    createdAt: job.createdAt,
    startedAt: existing?.startedAt,
    completedAt: job.completedAt ?? existing?.completedAt,
    createdBy: job.createdBy ?? existing?.createdBy,
    attempts: existing?.attempts ?? 1,
    maxAttempts: existing?.maxAttempts ?? 3,
    queueName: existing?.queueName ?? 'jobs.tracking',
    cancelRequestedAt: existing?.cancelRequestedAt,
    cancelRequestedBy: existing?.cancelRequestedBy,
  }
}

export function recentJobsQueryKey(showAllJobs: boolean, userId: string): readonly ['jobs', 'recent', string] {
  return ['jobs', 'recent', showAllJobs ? 'all' : userId] as const
}

export function patchRecentJobsList(
  current: PanelJobUpdate[] | undefined,
  incoming: PanelJobUpdate,
): PanelJobUpdate[] | undefined {
  if (!Array.isArray(current)) return current
  return mergeJobs(current, incoming)
}

export function patchJobsListCache(
  current: JobData[] | undefined,
  incoming: PanelJobUpdate,
): JobData[] | undefined {
  if (!current) return current

  const existingIndex = current.findIndex((job) => job.id === incoming.id)
  if (existingIndex === -1) {
    return current
  }

  const next = [...current]
  next[existingIndex] = panelJobToJobData(incoming, next[existingIndex])
  return next
}
