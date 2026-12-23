import { describe, expect, it } from 'vitest'
import { JobStatus } from '@aelion/shared'
import type { PanelJobUpdate } from '@/lib/rpc'
import {
  canManageJobs,
  canReadAllJobs,
  canReadJobs,
  getJobDetail,
  mergeJobs,
  normalizeJobStatus,
} from '@/lib/jobs-ui'

const baseJob: PanelJobUpdate = {
  id: 'job-1',
  type: 'server.start',
  status: JobStatus.PROCESSING,
  progress: 10,
  createdAt: '2026-06-24T10:00:00.000Z',
}

describe('job drawer permissions', () => {
  it('mirrors backend jobs.read gate for the drawer', () => {
    expect(canReadJobs({ role: 'admin' })).toBe(true)
    expect(canReadJobs({ role: 'user', permissions: ['*'] })).toBe(true)
    expect(canReadJobs({ role: 'user', permissions: ['jobs.read'] })).toBe(true)
    expect(canReadJobs({ role: 'user', permissions: ['servers.read'] })).toBe(false)
    expect(canReadJobs(null)).toBe(false)
  })

  it('does not treat jobs.read as jobs.read.all (cross-user stream regression)', () => {
    const regularUser = { role: 'user', permissions: ['jobs.read'] }

    expect(canReadJobs(regularUser)).toBe(true)
    expect(canReadAllJobs(regularUser)).toBe(false)
  })

  it('allows fleet job visibility only with jobs.read.all or admin', () => {
    expect(canReadAllJobs({ role: 'admin' })).toBe(true)
    expect(canReadAllJobs({ role: 'user', permissions: ['jobs.read.all'] })).toBe(true)
    expect(canReadAllJobs({ role: 'user', permissions: ['jobs.read'] })).toBe(false)
    expect(canReadAllJobs({ role: 'user', permissions: ['*'] })).toBe(true)
  })

  it('gates maintenance actions on jobs.delete', () => {
    expect(canManageJobs({ role: 'user', permissions: ['jobs.delete'] })).toBe(true)
    expect(canManageJobs({ role: 'user', permissions: ['jobs.read'] })).toBe(false)
  })
})

describe('getJobDetail', () => {
  it('renders server action tracking metadata in the drawer', () => {
    expect(
      getJobDetail({
        ...baseJob,
        resourceType: 'server',
        resourceId: 'srv-1',
        result: { stage: 'start_requested', action: 'start' },
      }),
    ).toBe('server: srv-1 · start_requested')
  })

  it('prefers terminal messages over stage labels', () => {
    expect(
      getJobDetail({
        ...baseJob,
        result: { stage: 'ignored', message: 'Server start accepted by daemon' },
      }),
    ).toBe('Server start accepted by daemon')
  })

  it('recovers stage metadata from legacy double-encoded API results', () => {
    const onceEncoded = JSON.stringify({ stage: 'start_requested', action: 'start' })

    expect(
      getJobDetail({
        ...baseJob,
        result: onceEncoded,
      }),
    ).toBe('start_requested')
  })

  it('shows raw text when result is not JSON', () => {
    expect(
      getJobDetail({
        ...baseJob,
        result: 'Node unavailable for restart',
      }),
    ).toBe('Node unavailable for restart')
  })
})

describe('mergeJobs', () => {
  it('keeps the drawer bounded and surfaces newest jobs first', () => {
    const existing = Array.from({ length: 30 }, (_, index) => ({
      ...baseJob,
      id: `job-${index}`,
      createdAt: new Date(2026, 5, 24, 10, index).toISOString(),
    }))

    const merged = mergeJobs(existing, {
      ...baseJob,
      id: 'job-new',
      createdAt: '2026-06-24T12:00:00.000Z',
    })

    expect(merged).toHaveLength(30)
    expect(merged[0]?.id).toBe('job-new')
    expect(merged.some((job) => job.id === 'job-29')).toBe(false)
  })

  it('merges in-place updates and re-sorts by createdAt', () => {
    const merged = mergeJobs(
      [
        { ...baseJob, id: 'older', createdAt: '2026-06-24T09:00:00.000Z', progress: 10 },
        { ...baseJob, id: 'newer', createdAt: '2026-06-24T11:00:00.000Z', progress: 10 },
      ],
      {
        ...baseJob,
        id: 'older',
        createdAt: '2026-06-24T12:00:00.000Z',
        progress: 100,
        status: JobStatus.COMPLETED,
      },
    )

    expect(merged).toHaveLength(2)
    expect(merged[0]?.id).toBe('older')
    expect(merged[0]?.progress).toBe(100)
    expect(merged[0]?.status).toBe(JobStatus.COMPLETED)
  })
})

describe('normalizeJobStatus', () => {
  it('normalizes REST list payloads and leaves proto enums untouched', () => {
    expect(normalizeJobStatus('processing')).toBe(JobStatus.PROCESSING)
    expect(normalizeJobStatus(JobStatus.FAILED)).toBe(JobStatus.FAILED)
  })
})
