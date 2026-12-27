'use client'

import { Lock, ShieldCheck } from 'lucide-react'
import { Divider, KeyValueRow, SkeletonBlock, StatusMark, Tag } from '@/ui'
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
  const activeLocks = ha?.activeLocks ?? []
  const isMultiPanel = Boolean(ha?.enabled)

  return (
    <AdminPanel muted={isBackendOffline}>
      <AdminPanelHeader
        icon={ShieldCheck}
        title="High availability and leader locks"
        actions={
          !isLoading ? (
            isMultiPanel ? (
              <StatusMark tone="live" variant="tag" label="Multi-Panel HA" />
            ) : (
              <Tag tone="neutral">Single-Node</Tag>
            )
          ) : null
        }
      />

      <AdminPanelBody className="space-y-3">
        {isLoading ? (
          <div className="space-y-2.5">
            <SkeletonBlock className="h-4 w-48" />
            <SkeletonBlock className="h-6 w-full" />
          </div>
        ) : !isMultiPanel ? (
          <div className="space-y-2">
            <p className="text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">
              Running in single-node mode — connect multiple panel replicas to a shared Redis
              instance to enable distributed leader election for singleton background loops
            </p>
            {ha?.instanceId ? (
              <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-3">
                <KeyValueRow
                  label="Instance ID"
                  value={ha.instanceId}
                  mono
                  copyValue={ha.instanceId}
                />
                <KeyValueRow label="Lock coordination" value="Local (always leader)" />
              </div>
            ) : null}
          </div>
        ) : (
          <div className="space-y-3">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-3">
              <KeyValueRow
                label="Instance ID"
                value={ha?.instanceId || '—'}
                mono
                copyValue={ha?.instanceId || undefined}
              />
              <KeyValueRow
                label="Owned leader locks"
                value={
                  activeLocks.length > 0
                    ? `${activeLocks.length} active ${activeLocks.length === 1 ? 'lock' : 'locks'}`
                    : 'Standby (0 locks held)'
                }
              />
            </div>

            <Divider />

            <div className="space-y-2">
              <p className="text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                Active lease ownership on this replica
              </p>
              {activeLocks.length === 0 ? (
                <p className="text-[0.8125rem] text-[var(--ae-text-muted)]">
                  Another panel replica currently holds the singleton loop leases
                </p>
              ) : (
                <div className="flex flex-wrap gap-1.5">
                  {activeLocks.map((lockName) => {
                    const displayLabel = humanizeHaLockName(lockName)
                    return (
                      <Tag key={lockName} tone="live" title={lockName}>
                        <Lock size={12} strokeWidth={1.5} aria-hidden="true" />
                        <span>{displayLabel}</span>
                        {displayLabel !== lockName ? (
                          <span className="sr-only">{lockName}</span>
                        ) : null}
                      </Tag>
                    )
                  })}
                </div>
              )}
            </div>
          </div>
        )}
      </AdminPanelBody>
    </AdminPanel>
  )
}
