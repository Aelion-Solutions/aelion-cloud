import { JobStatus, jobStatusFromJSON } from '@aelion/shared'
import type { PanelJobUpdate } from '@/lib/rpc'

export function normalizeJobStatus(status: JobStatus | string): JobStatus {
  return typeof status === 'string' ? jobStatusFromJSON(status) : status
}

export function getJobDetail(job: PanelJobUpdate): string | null {
  const parts: string[] = []

  if (job.resourceType && job.resourceId) {
    parts.push(`${job.resourceType}: ${job.resourceId}`)
  }

  let result: Record<string, unknown> | null = null
  if (job.result && typeof job.result === 'object') {
    result = job.result as Record<string, unknown>
  } else if (typeof job.result === 'string') {
    try {
      const parsed = JSON.parse(job.result) as unknown
      if (parsed && typeof parsed === 'object') {
        result = parsed as Record<string, unknown>
      }
    } catch {
      parts.push(job.result)
    }
  }

  if (result) {
    if (typeof result.message === 'string' && result.message.trim().length > 0) {
      parts.push(result.message)
    } else if (typeof result.stage === 'string' && result.stage.trim().length > 0) {
      parts.push(result.stage)
    }
  }

  return parts.length > 0 ? parts.join(' · ') : null
}

export function canReadJobs(user: { role: string; permissions?: string[] } | null): boolean {
  if (!user) return false
  if (user.role === 'admin') return true
  if (user.permissions?.includes('*')) return true
  return user.permissions?.includes('jobs.read') || false
}

export function canReadAllJobs(user: { role: string; permissions?: string[] } | null): boolean {
  if (!user) return false
  if (user.role === 'admin') return true
  if (user.permissions?.includes('*')) return true
  return user.permissions?.includes('jobs.read.all') || false
}

export function canManageJobs(user: { role: string; permissions?: string[] } | null): boolean {
  if (!user) return false
  if (user.role === 'admin') return true
  if (user.permissions?.includes('*')) return true
  return user.permissions?.includes('jobs.delete') || false
}

export function mergeJobs(current: PanelJobUpdate[], incoming: PanelJobUpdate): PanelJobUpdate[] {
  const existingIndex = current.findIndex((job) => job.id === incoming.id)
  if (existingIndex === -1) {
    return [incoming, ...current].slice(0, 30)
  }

  const next = [...current]
  next[existingIndex] = { ...next[existingIndex], ...incoming }
  next.sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime())
  return next
}

export function openJobsDrawer(): void {
  document.querySelector<HTMLElement>('[data-global-jobs-trigger]')?.click()
}
