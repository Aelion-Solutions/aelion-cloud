'use client'

import Link from 'next/link'
import { ArrowRight, Clock, Loader2 } from 'lucide-react'
import { JobStatus, jobTypeToJSON, type JobData, type JobStats } from '@aelion/shared'
import { InlineNotice, SkeletonBlock, StatusMark } from '@/ui'
import { formatRelativeTime } from '@/lib/format-date'
import { formatError } from '@/lib/format-error'
import { useI18n } from '@/lib/i18n'
import { formatAuditMessage, openAdminTab, type AuditLogRow } from './dashboard-helpers'

export interface DashboardActivityPanelProps {
  canReadAudit: boolean
  canReadJobs: boolean
  activityQuery: {
    data?: AuditLogRow[]
    isLoading: boolean
    isError: boolean
    error?: unknown
  }
  jobsQuery: {
    isLoading: boolean
    isError: boolean
    error?: unknown
  }
  jobStats?: JobStats
  activeJobs: JobData[]
  recentFailedJobs: JobData[]
  lastCompletedJob?: JobData
}

export function DashboardActivityPanel({
  canReadAudit,
  canReadJobs,
  activityQuery,
  jobsQuery,
  jobStats,
  activeJobs,
  recentFailedJobs,
  lastCompletedJob,
}: DashboardActivityPanelProps) {
  const { intlLocale, t } = useI18n()
  if (!canReadAudit && !canReadJobs) return null

  const runningCount =
    jobStats?.processing ?? activeJobs.filter((j) => j.status === JobStatus.PROCESSING).length
  const queuedCount =
    jobStats?.pending ?? activeJobs.filter((j) => j.status === JobStatus.PENDING).length
  const failedCount = jobStats?.failed ?? recentFailedJobs.length

  return (
    <div className="space-y-4">
      {canReadAudit ? (
        <section
          aria-label={t('dashboard.activity.title')}
          className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-5"
        >
          <div className="mb-3 flex items-center justify-between gap-2">
            <h2 className="text-[1rem] font-medium leading-6 text-[var(--ae-text-primary)]">
              {t('dashboard.activity.title')}
            </h2>
            <Link
              href="/admin"
              onClick={() => openAdminTab('logs')}
              className="ae-row-action inline-flex items-center gap-1 whitespace-nowrap px-2 py-1 text-[0.8125rem]"
            >
              <span>{t('common.viewAll')}</span>
              <ArrowRight size={14} strokeWidth={1.5} aria-hidden="true" />
            </Link>
          </div>

          {activityQuery.isLoading ? (
            <div className="space-y-2.5">
              <SkeletonBlock className="h-5 w-full" radius="xs" />
              <SkeletonBlock className="h-5 w-4/5" radius="xs" />
              <SkeletonBlock className="h-5 w-5/6" radius="xs" />
            </div>
          ) : activityQuery.isError ? (
            <InlineNotice
              tone="fault"
              title={t('dashboard.activity.loadErrorTitle')}
              description={
                activityQuery.error
                  ? formatError(activityQuery.error, 'Unable to load audit log')
                  : undefined
              }
            />
          ) : !activityQuery.data?.length ? (
            <p className="text-[0.8125rem] text-[var(--ae-text-muted)]">
              {t('dashboard.activity.empty')}
            </p>
          ) : (
            <ul className="divide-y divide-[var(--ae-border-subtle)]">
              {activityQuery.data.slice(0, 8).map((log) => (
                <li
                  key={log.id}
                  className="flex items-baseline justify-between gap-3 py-2 text-[0.8125rem] first:pt-0 last:pb-0"
                >
                  <span className="min-w-0 truncate text-[var(--ae-text-primary)]">
                    {formatAuditMessage(log)}
                  </span>
                  <span className="shrink-0 text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                    {formatRelativeTime(log.createdAt ?? log.timestamp, { locale: intlLocale })}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </section>
      ) : null}

      {canReadJobs ? (
        <section
          aria-label={t('dashboard.jobs.title')}
          className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-5"
        >
          <div className="mb-3 flex items-center justify-between gap-2">
            <h2 className="text-[1rem] font-medium leading-6 text-[var(--ae-text-primary)]">
              {t('dashboard.jobs.title')}
            </h2>
            <Link
              href="/admin"
              onClick={() => openAdminTab('jobs')}
              className="ae-row-action inline-flex items-center gap-1 whitespace-nowrap px-2 py-1 text-[0.8125rem]"
            >
              <span>{t('common.open')}</span>
              <ArrowRight size={14} strokeWidth={1.5} aria-hidden="true" />
            </Link>
          </div>

          {jobsQuery.isLoading ? (
            <SkeletonBlock className="h-14 w-full" radius="xs" />
          ) : jobsQuery.isError ? (
            <InlineNotice
              tone="fault"
              title={t('dashboard.jobs.loadErrorTitle')}
              description={
                jobsQuery.error ? formatError(jobsQuery.error, 'Unable to fetch job queue') : undefined
              }
            />
          ) : (
            <div className="space-y-3">
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[0.75rem] text-[var(--ae-text-muted)]">
                <span className="tabular-nums">
                  <span className="font-medium text-[var(--ae-text-primary)]">{runningCount}</span>{' '}
                  {t('dashboard.jobs.running')}
                </span>
                <span className="tabular-nums">
                  <span className="font-medium text-[var(--ae-text-primary)]">{queuedCount}</span>{' '}
                  {t('dashboard.jobs.queued')}
                </span>
                {failedCount > 0 ? (
                  <span className="tabular-nums text-[var(--ae-status-fault)]">
                    {t('dashboard.jobs.failed', { count: failedCount })}
                  </span>
                ) : null}
              </div>

              {activeJobs.length === 0 && recentFailedJobs.length === 0 ? (
                <p className="text-[0.8125rem] text-[var(--ae-text-muted)]">
                  {t('dashboard.jobs.empty')}
                  {lastCompletedJob ? (
                    <>
                      {t('dashboard.jobs.lastCompleted')}
                      {formatRelativeTime(lastCompletedJob.completedAt || lastCompletedJob.createdAt, {
                        locale: intlLocale,
                      })}
                      {` (${jobTypeToJSON(lastCompletedJob.type)})`}
                    </>
                  ) : null}
                </p>
              ) : (
                <ul className="space-y-2">
                  {activeJobs.slice(0, 4).map((job) => (
                    <li
                      key={job.id}
                      className="flex items-center gap-2 text-[0.8125rem] text-[var(--ae-text-primary)]"
                    >
                      {job.status === JobStatus.PROCESSING ? (
                        <Loader2
                          size={14}
                          strokeWidth={1.5}
                          className="shrink-0 animate-spin text-[var(--ae-status-active)]"
                          aria-hidden="true"
                        />
                      ) : (
                        <Clock
                          size={14}
                          strokeWidth={1.5}
                          className="shrink-0 text-[var(--ae-status-warn)]"
                          aria-hidden="true"
                        />
                      )}
                      <span className="min-w-0 flex-1 truncate">{jobTypeToJSON(job.type)}</span>
                      <span className="text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                        {job.progress}%
                      </span>
                    </li>
                  ))}
                  {recentFailedJobs.map((job) => (
                    <li
                      key={job.id}
                      className="flex items-center justify-between gap-2 text-[0.8125rem]"
                    >
                      <StatusMark
                        tone="fault"
                        label={t('dashboard.jobs.jobFailed', { type: jobTypeToJSON(job.type) })}
                        className="min-w-0 truncate"
                      />
                      <span className="shrink-0 text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                        {formatRelativeTime(job.completedAt || job.createdAt, { locale: intlLocale })}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )}
        </section>
      ) : null}
    </div>
  )
}
