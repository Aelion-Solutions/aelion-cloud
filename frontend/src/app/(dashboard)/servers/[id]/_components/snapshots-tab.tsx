'use client'

import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import type { SnapshotApiItem } from '@/types/api-responses'
import { snapshotApi, getApiErrorMessage } from '@/lib/api'
import { formatDateTime } from '@/lib/format-date'
import { formatError } from '@/lib/format-error'
import {
  flatToSnapshotForms,
  scheduleFormToFlatPayload,
  offsiteFormToFlatPayload,
  formatOffsiteTargetLabel,
  type SnapshotSettingsRestResponse,
} from '@/lib/snapshot-settings'
import {
  ActionButton,
  CheckboxControl,
  ConfirmModal,
  Field,
  SelectField,
  Sightline,
  StatusMark,
  Tag,
  VantageModal,
  type StatusTone,
} from '@/ui'
import { cn } from '@/lib/utils'
import {
  Archive,
  RotateCcw,
  Trash2,
  Plus,
  RefreshCw,
  Settings as SettingsIcon,
} from 'lucide-react'
import { toast } from 'sonner'
import { RestoreSnapshotDialog } from '@/components/dialogs/restore-snapshot-dialog'
import {
  SNAPSHOT_INTERVAL_MIN,
  SNAPSHOT_INTERVAL_MAX,
  type SnapshotScheduleFormData,
  type SnapshotOffsiteFormData,
} from '@/types/snapshots'
import {
  TabBody,
  TabEmpty,
  TabFooter,
  TabSectionTitle,
  TabShell,
  TabToolbar,
} from './tab-shell'

interface SnapshotsTabProps {
  serverId: string
}

interface SnapshotStatsResponse {
  totalSize: number
  lastBackup?: string | Date | null
}

const OFFSITE_PROVIDER_OPTIONS = [
  { value: 'S3', label: 'Amazon S3' },
  { value: 'MinIO', label: 'MinIO' },
] as const

function getSnapshotSizeBytes(snapshot: SnapshotApiItem): number {
  if (typeof snapshot.size === 'number') return snapshot.size
  if (typeof snapshot.sizeBytes === 'bigint') return Number(snapshot.sizeBytes)
  if (typeof snapshot.sizeBytes === 'number') return snapshot.sizeBytes
  return 0
}

function formatSnapshotStatusLabel(status?: string): string {
  const normalized = (status ?? '').trim().toLowerCase()
  if (!normalized) return 'Unknown'
  return normalized
    .split(/[_\s-]+/)
    .filter(Boolean)
    .map((part) => `${part.charAt(0).toUpperCase()}${part.slice(1)}`)
    .join(' ')
}

function canRestoreSnapshotStatus(status?: string): boolean {
  const normalized = (status ?? '').trim().toLowerCase()
  return (
    normalized !== 'failed' &&
    normalized !== 'corrupted' &&
    normalized !== 'pending' &&
    normalized !== 'in_progress'
  )
}

function getSnapshotStatusTone(status?: string): StatusTone {
  const normalized = (status ?? '').toLowerCase()
  if (normalized === 'failed' || normalized === 'corrupted') return 'fault'
  if (normalized === 'available' || normalized === 'restored' || normalized === 'completed') {
    return 'live'
  }
  if (normalized === 'creating' || normalized === 'pending' || normalized === 'in_progress') {
    return 'active'
  }
  return 'neutral'
}

function formatSnapshotBytes(bytes: number | bigint): string {
  const value = typeof bytes === 'bigint' ? Number(bytes) : bytes
  if (value < 1024) return `${value} B`
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`
  if (value < 1024 * 1024 * 1024) return `${(value / (1024 * 1024)).toFixed(1)} MB`
  return `${(value / (1024 * 1024 * 1024)).toFixed(1)} GB`
}

function formatSnapshotDate(date: string | Date | undefined): string {
  if (!date) return 'Unknown'
  const formatted = formatDateTime(date)
  return formatted === '—' ? 'Unknown' : formatted
}

export function SnapshotsTab({ serverId }: SnapshotsTabProps) {
  const queryClient = useQueryClient()
  const [activeTab, setActiveTab] = useState<'backups' | 'schedule' | 'offsite'>('backups')
  const [restoreDialogOpen, setRestoreDialogOpen] = useState(false)
  const [selectedSnapshotId, setSelectedSnapshotId] = useState<string | null>(null)
  const [deleteConfirmId, setDeleteConfirmId] = useState<string | null>(null)
  const [scheduleEditing, setScheduleEditing] = useState(false)
  const [offsiteEditing, setOffsiteEditing] = useState(false)
  const [createDialogOpen, setCreateDialogOpen] = useState(false)
  const [createOptions, setCreateOptions] = useState({
    compress: true,
    includeWorlds: true,
    includeLogs: false,
    includeCache: false,
  })

  const [scheduleForm, setScheduleForm] = useState<SnapshotScheduleFormData>({
    enabled: false,
    intervalMinutes: 1440,
    includeWorlds: true,
    includeLogs: false,
    includeCache: false,
  })

  const [offsiteForm, setOffsiteForm] = useState<SnapshotOffsiteFormData>({
    enabled: false,
    provider: '' as 'S3' | 'MinIO' | '',
    bucket: '',
    region: 'us-east-1',
    endpoint: '',
    accessKeyId: '',
    secretAccessKey: '',
  })

  const {
    data: snapshots,
    isLoading: snapshotsLoading,
    isError: snapshotsError,
    error: snapshotsErrorObj,
    refetch: refetchSnapshots,
  } = useQuery<SnapshotApiItem[]>({
    queryKey: ['server-backups', serverId],
    queryFn: async () => {
      const response = await snapshotApi.getSnapshots(serverId)
      return response.data.data || []
    },
    refetchInterval: 30000,
  })

  const { data: settings } = useQuery<SnapshotSettingsRestResponse>({
    queryKey: ['backup-settings', serverId],
    queryFn: async () => {
      const response = await snapshotApi.getSettings(serverId)
      const data = response.data.data as SnapshotSettingsRestResponse
      const forms = flatToSnapshotForms(data)
      setScheduleForm(forms.schedule)
      setOffsiteForm(forms.offsite)
      return data
    },
  })

  const { data: stats } = useQuery<SnapshotStatsResponse>({
    queryKey: ['backup-stats', serverId],
    queryFn: async () => {
      const response = await snapshotApi.getSnapshotStats(serverId)
      return response.data.data
    },
    refetchInterval: 60000,
  })

  const createSnapshotMutation = useMutation({
    mutationFn: async () => {
      return await snapshotApi.createSnapshot(serverId, { options: createOptions })
    },
    onSuccess: () => {
      toast.success('Snapshot created')
      setCreateDialogOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['server-backups', serverId] })
      void queryClient.invalidateQueries({ queryKey: ['backup-stats', serverId] })
    },
    onError: (error: unknown) => {
      toast.error(
        `Failed to create snapshot: ${formatError(getApiErrorMessage(error, 'Failed to create snapshot'))}`,
      )
    },
  })

  const updateSettingsMutation = useMutation({
    mutationFn: async () => {
      const payload = {
        ...(scheduleEditing ? scheduleFormToFlatPayload(scheduleForm) : {}),
        ...(offsiteEditing ? offsiteFormToFlatPayload(offsiteForm) : {}),
      }
      return await snapshotApi.updateSettings(serverId, payload)
    },
    onSuccess: () => {
      toast.success('Snapshot settings updated')
      setScheduleEditing(false)
      setOffsiteEditing(false)
      void queryClient.invalidateQueries({ queryKey: ['backup-settings', serverId] })
    },
    onError: (error: unknown) => {
      toast.error(
        `Failed to update settings: ${formatError(getApiErrorMessage(error, 'Failed to update settings'))}`,
      )
    },
  })

  const deleteSnapshotMutation = useMutation({
    mutationFn: async (snapshotId: string) => {
      return await snapshotApi.deleteSnapshot(serverId, snapshotId)
    },
    onSuccess: () => {
      toast.success('Snapshot deleted')
      setDeleteConfirmId(null)
      void queryClient.invalidateQueries({ queryKey: ['server-backups', serverId] })
      void queryClient.invalidateQueries({ queryKey: ['backup-stats', serverId] })
    },
    onError: (error: unknown) => {
      toast.error(
        `Failed to delete snapshot: ${formatError(getApiErrorMessage(error, 'Failed to delete snapshot'))}`,
      )
    },
  })

  const getOffsiteStatusMark = (status?: string) => {
    switch ((status ?? '').toLowerCase()) {
      case 'uploaded':
        return <StatusMark variant="tag" tone="live" label="Uploaded" />
      case 'pending':
        return <StatusMark variant="tag" tone="warn" label="Pending" />
      case 'failed':
        return <StatusMark variant="tag" tone="fault" label="Failed" />
      default:
        return <Tag tone="neutral">Not configured</Tag>
    }
  }

  const renderSnapshotsList = () => {
    if (snapshotsLoading) {
      return (
        <p className="py-8 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
          Loading snapshots
        </p>
      )
    }
    if (snapshotsError) {
      return (
        <div className="space-y-3 py-8 text-center">
          <p className="text-[0.8125rem] text-[var(--ae-status-fault)]">
            {formatError(
              getApiErrorMessage(snapshotsErrorObj, 'Failed to load snapshots'),
              'Failed to load snapshots',
            )}
          </p>
          <ActionButton
            variant="secondary"
            size="sm"
            leadingIcon={<RefreshCw size={14} strokeWidth={1.5} />}
            onClick={() => void refetchSnapshots()}
          >
            Retry
          </ActionButton>
        </div>
      )
    }
    if (!snapshots || snapshots.length === 0) {
      return (
        <TabEmpty
          icon={Archive}
          title="No snapshots yet"
          description="Create your first snapshot or enable scheduled snapshots to get started"
          action={
            <ActionButton
              variant="primary"
              size="sm"
              leadingIcon={<Plus size={14} strokeWidth={1.5} />}
              onClick={() => setCreateDialogOpen(true)}
            >
              Create Snapshot
            </ActionButton>
          }
        />
      )
    }
    return (
      <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-left">
            <thead>
              <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
                <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                  Created
                </th>
                <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                  Size
                </th>
                <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                  Status
                </th>
                <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                  Offsite
                </th>
                <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                  Inclusions
                </th>
                <th className="px-4 py-2 text-right text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                  Actions
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--ae-border-subtle)]">
              {snapshots.map((snapshot) => {
                const restorable = canRestoreSnapshotStatus(snapshot.status)
                return (
                  <tr
                    key={snapshot.id}
                    className="transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                  >
                    <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                      {formatSnapshotDate(snapshot.timestamp ?? snapshot.createdAt ?? '')}
                    </td>
                    <td className="px-4 py-2.5 font-mono text-[0.8125rem] tabular-nums text-[var(--ae-text-primary)]">
                      {formatSnapshotBytes(getSnapshotSizeBytes(snapshot))}
                    </td>
                    <td className="px-4 py-2.5">
                      <StatusMark
                        variant="tag"
                        tone={getSnapshotStatusTone(snapshot.status)}
                        label={formatSnapshotStatusLabel(snapshot.status)}
                      />
                    </td>
                    <td className="px-4 py-2.5">{getOffsiteStatusMark(snapshot.offsiteStatus)}</td>
                    <td className="px-4 py-2.5">
                      <div className="flex flex-wrap gap-1">
                        {snapshot.includeWorlds && <Tag tone="neutral">Worlds</Tag>}
                        {snapshot.includeLogs && <Tag tone="neutral">Logs</Tag>}
                        {snapshot.includeCache && <Tag tone="neutral">Cache</Tag>}
                      </div>
                    </td>
                    <td className="px-4 py-2.5 text-right">
                      <div className="inline-flex justify-end gap-1">
                        <ActionButton
                          variant="secondary"
                          size="sm"
                          className="h-7 w-7 p-0"
                          aria-label="Restore snapshot"
                          title={
                            restorable
                              ? 'Restore snapshot'
                              : 'Cannot restore an unavailable or failed snapshot'
                          }
                          disabled={!restorable}
                          onClick={() => {
                            setSelectedSnapshotId(snapshot.id)
                            setRestoreDialogOpen(true)
                          }}
                        >
                          <RotateCcw size={14} strokeWidth={1.5} aria-hidden="true" />
                        </ActionButton>
                        <ActionButton
                          variant="ghost"
                          size="sm"
                          className="h-7 w-7 p-0"
                          aria-label="Delete snapshot"
                          title="Delete snapshot"
                          onClick={() => setDeleteConfirmId(snapshot.id)}
                        >
                          <Trash2 size={14} strokeWidth={1.5} aria-hidden="true" />
                        </ActionButton>
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      </div>
    )
  }

  return (
    <TabShell>
      <TabToolbar>
        <div role="tablist" aria-label="Snapshot sections" className="flex items-center gap-4">
          {(
            [
              { id: 'backups', label: `Snapshots (${snapshots?.length || 0})` },
              { id: 'schedule', label: 'Schedule' },
              { id: 'offsite', label: 'Offsite' },
            ] as const
          ).map((tab) => {
            const active = activeTab === tab.id
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setActiveTab(tab.id)}
                className={cn(
                  'ae-sightline-host relative py-1 text-[0.8125rem] font-medium',
                  active
                    ? 'text-[var(--ae-text-primary)]'
                    : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                {tab.label}
                {active && (
                  <span className="pointer-events-none absolute inset-x-0 -bottom-2.5 flex justify-center">
                    <Sightline orientation="horizontal" tone="accent" />
                  </span>
                )}
              </button>
            )
          })}
        </div>

        {activeTab === 'backups' && (
          <ActionButton
            variant="primary"
            size="sm"
            leadingIcon={<Plus size={14} strokeWidth={1.5} />}
            onClick={() => setCreateDialogOpen(true)}
            disabled={createSnapshotMutation.isPending}
          >
            {createSnapshotMutation.isPending ? 'Creating' : 'Create'}
          </ActionButton>
        )}
      </TabToolbar>

      {activeTab === 'backups' && (
        <TabBody className="space-y-4 pt-4">
          <div className="grid grid-cols-3 divide-x divide-[var(--ae-border-subtle)] rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
            <div className="px-3.5 py-2.5">
              <p className="text-[0.75rem] text-[var(--ae-text-muted)]">Snapshots</p>
              <p className="mt-0.5 font-mono text-[0.9375rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
                {snapshots?.length || 0}
              </p>
            </div>
            <div className="px-3.5 py-2.5">
              <p className="text-[0.75rem] text-[var(--ae-text-muted)]">Total size</p>
              <p className="mt-0.5 font-mono text-[0.9375rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
                {formatSnapshotBytes(stats?.totalSize || 0)}
              </p>
            </div>
            <div className="px-3.5 py-2.5">
              <p className="text-[0.75rem] text-[var(--ae-text-muted)]">Last snapshot</p>
              <p className="mt-0.5 truncate font-mono text-[0.8125rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
                {stats?.lastBackup ? formatSnapshotDate(stats.lastBackup) : 'Never'}
              </p>
            </div>
          </div>

          {renderSnapshotsList()}
        </TabBody>
      )}

      {activeTab === 'schedule' &&
        (!scheduleEditing ? (
          <TabBody className="space-y-4 pt-4">
            <section className="space-y-2">
              <TabSectionTitle>Snapshot schedule</TabSectionTitle>
              <p className="text-[0.875rem] text-[var(--ae-text-secondary)]">
                {settings?.scheduleEnabled ? (
                  <span className="text-[var(--ae-status-live)]">
                    Enabled - every {settings.intervalMinutes} minutes
                  </span>
                ) : (
                  <span className="text-[var(--ae-status-warn)]">Disabled</span>
                )}
              </p>
            </section>
            <ActionButton
              variant="secondary"
              size="sm"
              leadingIcon={<SettingsIcon size={14} strokeWidth={1.5} />}
              onClick={() => setScheduleEditing(true)}
            >
              Edit schedule
            </ActionButton>
          </TabBody>
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault()
              updateSettingsMutation.mutate()
            }}
          >
            <TabBody className="space-y-4 pt-4">
              <section className="space-y-3">
                <TabSectionTitle>Schedule</TabSectionTitle>
                <CheckboxControl
                  label="Enable scheduled snapshots"
                  checked={scheduleForm.enabled}
                  onCheckedChange={(checked) =>
                    setScheduleForm((prev) => ({ ...prev, enabled: checked === true }))
                  }
                />

                {scheduleForm.enabled && (
                  <Field
                    id="interval"
                    label="Interval (minutes)"
                    hint={`${SNAPSHOT_INTERVAL_MIN}–${SNAPSHOT_INTERVAL_MAX} min (5 min to 7 days)`}
                    type="number"
                    min={SNAPSHOT_INTERVAL_MIN}
                    max={SNAPSHOT_INTERVAL_MAX}
                    wrapperClassName="max-w-xs"
                    value={scheduleForm.intervalMinutes}
                    onChange={(e) =>
                      setScheduleForm((prev) => ({
                        ...prev,
                        intervalMinutes: Math.max(
                          SNAPSHOT_INTERVAL_MIN,
                          Number.parseInt(e.target.value, 10) || SNAPSHOT_INTERVAL_MIN,
                        ),
                      }))
                    }
                  />
                )}
              </section>

              {scheduleForm.enabled && (
                <section className="space-y-2.5">
                  <TabSectionTitle>Include in snapshot</TabSectionTitle>
                  <div className="flex flex-wrap gap-5">
                    <CheckboxControl
                      label="Worlds"
                      checked={scheduleForm.includeWorlds}
                      onCheckedChange={(checked) =>
                        setScheduleForm((prev) => ({ ...prev, includeWorlds: checked === true }))
                      }
                    />
                    <CheckboxControl
                      label="Logs"
                      checked={scheduleForm.includeLogs}
                      onCheckedChange={(checked) =>
                        setScheduleForm((prev) => ({ ...prev, includeLogs: checked === true }))
                      }
                    />
                    <CheckboxControl
                      label="Cache"
                      checked={scheduleForm.includeCache}
                      onCheckedChange={(checked) =>
                        setScheduleForm((prev) => ({ ...prev, includeCache: checked === true }))
                      }
                    />
                  </div>
                </section>
              )}
            </TabBody>
            <TabFooter>
              <div className="flex gap-2">
                <ActionButton
                  type="submit"
                  variant="primary"
                  size="sm"
                  disabled={updateSettingsMutation.isPending}
                >
                  {updateSettingsMutation.isPending ? 'Saving' : 'Save'}
                </ActionButton>
                <ActionButton
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => setScheduleEditing(false)}
                  disabled={updateSettingsMutation.isPending}
                >
                  Cancel
                </ActionButton>
              </div>
            </TabFooter>
          </form>
        ))}

      {activeTab === 'offsite' &&
        (!offsiteEditing ? (
          <TabBody className="space-y-4 pt-4">
            <section className="space-y-2">
              <TabSectionTitle>Offsite storage</TabSectionTitle>
              <p className="text-[0.875rem] text-[var(--ae-text-secondary)]">
                {settings?.offsiteEnabled ? (
                  <span className="text-[var(--ae-status-live)]">
                    Enabled -{' '}
                    {formatOffsiteTargetLabel(
                      true,
                      settings.offsiteTarget,
                      typeof settings.offsiteConfig?.bucket === 'string'
                        ? settings.offsiteConfig.bucket
                        : undefined,
                    )}
                  </span>
                ) : (
                  <span className="text-[var(--ae-status-warn)]">Disabled</span>
                )}
              </p>
            </section>
            <ActionButton
              variant="secondary"
              size="sm"
              leadingIcon={<SettingsIcon size={14} strokeWidth={1.5} />}
              onClick={() => setOffsiteEditing(true)}
            >
              Configure
            </ActionButton>
          </TabBody>
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault()
              updateSettingsMutation.mutate()
            }}
          >
            <TabBody className="space-y-4 pt-4">
              <section className="space-y-2.5">
                <TabSectionTitle>Offsite uploads</TabSectionTitle>
                <CheckboxControl
                  label="Enable offsite backup uploads"
                  checked={offsiteForm.enabled}
                  onCheckedChange={(checked) =>
                    setOffsiteForm((prev) => ({ ...prev, enabled: checked === true }))
                  }
                />
              </section>

              {offsiteForm.enabled && (
                <section className="space-y-3">
                  <TabSectionTitle>Provider</TabSectionTitle>
                  <div className="flex flex-wrap gap-3">
                    <SelectField
                      id="provider"
                      label="Provider"
                      placeholder="Select provider"
                      value={offsiteForm.provider || undefined}
                      onValueChange={(value) =>
                        setOffsiteForm((prev) => ({
                          ...prev,
                          provider: value as SnapshotOffsiteFormData['provider'],
                        }))
                      }
                      options={OFFSITE_PROVIDER_OPTIONS}
                      className="w-44"
                    />

                    {offsiteForm.provider === 'MinIO' && (
                      <Field
                        id="endpoint"
                        label="Endpoint"
                        wrapperClassName="w-56"
                        placeholder="minio.example.com:9000"
                        value={offsiteForm.endpoint}
                        onChange={(e) =>
                          setOffsiteForm((prev) => ({ ...prev, endpoint: e.target.value }))
                        }
                      />
                    )}

                    <Field
                      id="bucket"
                      label="Bucket"
                      wrapperClassName="w-48"
                      placeholder="my-backups"
                      value={offsiteForm.bucket}
                      onChange={(e) =>
                        setOffsiteForm((prev) => ({ ...prev, bucket: e.target.value }))
                      }
                    />

                    {offsiteForm.provider === 'S3' && (
                      <Field
                        id="region"
                        label="Region"
                        wrapperClassName="w-40"
                        placeholder="us-east-1"
                        value={offsiteForm.region}
                        onChange={(e) =>
                          setOffsiteForm((prev) => ({ ...prev, region: e.target.value }))
                        }
                      />
                    )}
                  </div>

                  <div className="flex flex-wrap gap-3">
                    <Field
                      id="accessKey"
                      label="Access key ID"
                      wrapperClassName="w-56"
                      placeholder="AKIAEXAMPLE"
                      value={offsiteForm.accessKeyId}
                      onChange={(e) =>
                        setOffsiteForm((prev) => ({ ...prev, accessKeyId: e.target.value }))
                      }
                    />
                    <Field
                      id="secretKey"
                      label="Secret access key"
                      type="password"
                      wrapperClassName="w-56"
                      placeholder="Secret key"
                      value={offsiteForm.secretAccessKey}
                      onChange={(e) =>
                        setOffsiteForm((prev) => ({
                          ...prev,
                          secretAccessKey: e.target.value,
                        }))
                      }
                    />
                  </div>
                </section>
              )}
            </TabBody>
            <TabFooter>
              <div className="flex gap-2">
                <ActionButton
                  type="submit"
                  variant="primary"
                  size="sm"
                  disabled={updateSettingsMutation.isPending}
                >
                  {updateSettingsMutation.isPending ? 'Saving' : 'Save'}
                </ActionButton>
                <ActionButton
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => setOffsiteEditing(false)}
                  disabled={updateSettingsMutation.isPending}
                >
                  Cancel
                </ActionButton>
              </div>
            </TabFooter>
          </form>
        ))}

      {selectedSnapshotId && (
        <RestoreSnapshotDialog
          open={restoreDialogOpen}
          onOpenChange={setRestoreDialogOpen}
          serverId={serverId}
          snapshotId={selectedSnapshotId}
          onSuccess={() => {
            void queryClient.invalidateQueries({ queryKey: ['server-backups', serverId] })
          }}
        />
      )}

      <ConfirmModal
        open={deleteConfirmId !== null}
        onOpenChange={(open) => !open && setDeleteConfirmId(null)}
        title="Delete Snapshot?"
        description="This action cannot be undone. The snapshot will be permanently deleted"
        confirmLabel={deleteSnapshotMutation.isPending ? 'Deleting' : 'Delete'}
        loading={deleteSnapshotMutation.isPending}
        onConfirm={() => {
          const targetId = deleteConfirmId
          setDeleteConfirmId(null)
          if (targetId) deleteSnapshotMutation.mutate(targetId)
        }}
      />

      <VantageModal
        open={createDialogOpen}
        onOpenChange={setCreateDialogOpen}
        size="sm"
        title="Create Snapshot"
        footer={
          <>
            <ActionButton
              variant="secondary"
              size="sm"
              onClick={() => setCreateDialogOpen(false)}
            >
              Cancel
            </ActionButton>
            <ActionButton
              variant="primary"
              size="sm"
              loading={createSnapshotMutation.isPending}
              onClick={() => createSnapshotMutation.mutate()}
            >
              {createSnapshotMutation.isPending ? 'Creating' : 'Create'}
            </ActionButton>
          </>
        }
      >
        <div className="space-y-3">
          <CheckboxControl
            label="Compress archive"
            checked={createOptions.compress}
            onCheckedChange={(checked) =>
              setCreateOptions((p) => ({ ...p, compress: checked === true }))
            }
          />
          <CheckboxControl
            label="Include worlds"
            checked={createOptions.includeWorlds}
            onCheckedChange={(checked) =>
              setCreateOptions((p) => ({ ...p, includeWorlds: checked === true }))
            }
          />
          <CheckboxControl
            label="Include logs"
            checked={createOptions.includeLogs}
            onCheckedChange={(checked) =>
              setCreateOptions((p) => ({ ...p, includeLogs: checked === true }))
            }
          />
          <CheckboxControl
            label="Include cache"
            checked={createOptions.includeCache}
            onCheckedChange={(checked) =>
              setCreateOptions((p) => ({ ...p, includeCache: checked === true }))
            }
          />
        </div>
      </VantageModal>
    </TabShell>
  )
}
