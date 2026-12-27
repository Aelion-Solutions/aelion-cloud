'use client'

import Link from 'next/link'
import { ArrowUpRight, ShieldCheck } from 'lucide-react'
import { KeyValueRow, SkeletonBlock, Tag } from '@/ui'
import { useT } from '@/lib/i18n'
import type { SystemHaStatus } from '@/types/api-responses'
import { AdminPanel, AdminPanelBody, AdminPanelHeader } from './admin-surface'

const HA_LOCK_LABELS: Record<string, string> = {
  autoscaler: 'Auto-scaler',
  reconciliation: 'Reconciliation',
  schedules: 'Schedules',
  'plugin-update-checker': 'Plugin updates',
  'metrics-collector': 'Metrics collector',
  'backup-scheduler': 'Backup scheduler',
  'console-log-pruner': 'Log pruner',
}

export function humanizeHaLockName(lockName: string): string {
  const key = lockName.trim().toLowerCase()
  if (HA_LOCK_LABELS[key]) {
    return HA_LOCK_LABELS[key]
  }
  const words = lockName
    .trim()
    .replace(/[_-]+/g, ' ')
    .split(/\s+/)
    .filter(Boolean)
  if (words.length === 0) return lockName
  return words
    .map((word, index) =>
      index === 0
        ? word.charAt(0).toUpperCase() + word.slice(1).toLowerCase()
        : word.toLowerCase(),
    )
    .join(' ')
}

export interface HighAvailabilityCardProps {
  ha: SystemHaStatus | null | undefined
  isLoading?: boolean
  isBackendOffline?: boolean
}

export function HighAvailabilityCard({
  ha,
  isLoading = false,
  isBackendOffline = false,
}: HighAvailabilityCardProps) {
  const t = useT()
  const activeLocks = ha?.activeLocks ?? []
  const isRedisLocksEnabled = Boolean(ha?.enabled)
  const reportedReplicas = ha?.replicaCount ?? ha?.activeReplicas ?? 1
  const isMultiReplica = isRedisLocksEnabled && reportedReplicas > 1

  const badgeLabel = isMultiReplica
    ? t('admin.ha.multiReplica', { count: reportedReplicas })
    : isRedisLocksEnabled
      ? t('admin.ha.redisActive')
      : t('admin.ha.singleInstance')

  return (
    <AdminPanel muted={isBackendOffline}>
      <AdminPanelHeader
        icon={ShieldCheck}
        title={t('admin.ha.title')}
        actions={!isLoading ? <Tag tone="neutral">{badgeLabel}</Tag> : null}
      />

      <AdminPanelBody className="space-y-3">
        {isLoading ? (
          <div className="space-y-2.5">
            <SkeletonBlock className="h-4 w-56" />
            <SkeletonBlock className="h-6 w-full" />
          </div>
        ) : (
          <div className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2 text-[0.8125rem] text-[var(--ae-text-secondary)]">
              <p>{t('admin.ha.description')}</p>
              <Link
                href="/docs/observability"
                className="inline-flex shrink-0 items-center gap-1 text-[0.75rem] font-medium text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
              >
                <span>{t('common.learnMore')}</span>
                <ArrowUpRight size={13} strokeWidth={1.5} aria-hidden="true" />
              </Link>
            </div>

            {isRedisLocksEnabled ? (
              <div className="space-y-2">
                <p className="text-[0.8125rem] text-[var(--ae-text-muted)]">
                  {activeLocks.length > 0
                    ? t(
                        activeLocks.length === 1
                          ? 'admin.ha.tasksSingular'
                          : 'admin.ha.tasksPlural',
                        { count: activeLocks.length },
                      )
                    : t('admin.ha.standby')}
                </p>

                {activeLocks.length > 0 ? (
                  <div className="flex flex-wrap gap-1.5">
                    {activeLocks.map((lockName) => {
                      const displayLabel = humanizeHaLockName(lockName)
                      return (
                        <Tag key={lockName} tone="neutral" title={lockName}>
                          <span>{displayLabel}</span>
                          {displayLabel !== lockName ? (
                            <span className="sr-only">{lockName}</span>
                          ) : null}
                        </Tag>
                      )
                    })}
                  </div>
                ) : null}
              </div>
            ) : null}

            {ha?.instanceId ? (
              <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-3">
                <KeyValueRow
                  label={t('admin.ha.instanceId')}
                  value={ha.instanceId}
                  mono
                  copyValue={ha.instanceId}
                />
              </div>
            ) : null}
          </div>
        )}
      </AdminPanelBody>
    </AdminPanel>
  )
}
