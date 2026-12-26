'use client'

import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse } from '@aelion/shared'
import { formatRelativeTime, JobStatus } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { useJob } from '@/hooks/use-job'
import { openJobsDrawer } from '@/lib/jobs-ui'
import { ActionButton, EmptyView, InlineNotice, StatusMark, VantageModal } from '@/ui'
import {
  AlertCircle,
  AlertTriangle,
  Boxes,
  CheckCircle,
  Clock,
  CloudUpload,
  RefreshCw,
} from 'lucide-react'
import { toast } from 'sonner'

interface TemplateSyncStatusItem {
  nodeId: string
  nodeName: string
  nodeStatus?: string
  status: string
  syncedAt?: string | null
  checksum?: string | null
  errorMessage?: string | null
}

interface TemplateSyncStatusDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  templateId: string
  templateName: string
}

function isOutdatedStatus(status: string): boolean {
  return status === 'outdated' || status === 'error' || status === 'pending'
}

export function TemplateSyncStatusDialog({
  open,
  onOpenChange,
  templateId,
  templateName,
}: TemplateSyncStatusDialogProps) {
  const queryClient = useQueryClient()
  const [activeSyncJobId, setActiveSyncJobId] = useState<string | null>(null)

  const {
    data: syncStatus,
    isLoading,
    refetch,
    isFetching,
  } = useQuery<TemplateSyncStatusItem[]>({
    queryKey: ['template-sync-status', templateId],
    queryFn: async () => {
      const response = await api.get(`/api/templates/${templateId}/sync-status`)
      return response.data.data
    },
    enabled: open,
    refetchInterval: open ? 5000 : false,
  })

  const outdatedNodeIds = useMemo(
    () =>
      (syncStatus ?? [])
        .filter((item) => isOutdatedStatus(item.status))
        .map((item) => item.nodeId),
    [syncStatus],
  )

  const { data: syncJob } = useJob(activeSyncJobId, !!activeSyncJobId)

  useEffect(() => {
    if (!syncJob || !activeSyncJobId) return

    if (syncJob.status === JobStatus.COMPLETED) {
      toast.success('Template sync completed')
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      void queryClient.invalidateQueries({ queryKey: ['template-sync-status', templateId] })
      setActiveSyncJobId(null)
    } else if (syncJob.status === JobStatus.FAILED) {
      toast.error(syncJob.error || 'Template sync failed')
      setActiveSyncJobId(null)
    }
  }, [syncJob, activeSyncJobId, queryClient, templateId])

  const syncMutation = useMutation({
    mutationFn: async (nodeIds: string[]) => {
      const response = await api.post<ApiResponse<{ jobId: string }>>(
        `/api/templates/${templateId}/sync`,
        {
          nodeIds,
        },
      )
      return response.data.data
    },
    onSuccess: (data) => {
      if (data?.jobId) {
        setActiveSyncJobId(data.jobId)
        toast.info('Template sync started', { description: 'This may take a second.' })
      } else {
        toast.error('Failed to queue template sync')
      }
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      void queryClient.invalidateQueries({ queryKey: ['template-sync-status', templateId] })
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to sync template'))
    },
  })

  const syncInFlight = !!activeSyncJobId || syncMutation.isPending

  const getStatusIcon = (status: string) => {
    switch (status) {
      case 'synced':
        return (
          <CheckCircle
            size={15}
            strokeWidth={1.5}
            className="shrink-0 text-[var(--ae-status-live)]"
            aria-hidden="true"
          />
        )
      case 'syncing':
        return (
          <Clock
            size={15}
            strokeWidth={1.5}
            className="shrink-0 animate-spin text-[var(--ae-status-active)]"
            aria-hidden="true"
          />
        )
      case 'outdated':
        return (
          <AlertTriangle
            size={15}
            strokeWidth={1.5}
            className="shrink-0 text-[var(--ae-status-warn)]"
            aria-hidden="true"
          />
        )
      case 'error':
        return (
          <AlertCircle
            size={15}
            strokeWidth={1.5}
            className="shrink-0 text-[var(--ae-status-fault)]"
            aria-hidden="true"
          />
        )
      default:
        return (
          <Clock
            size={15}
            strokeWidth={1.5}
            className="shrink-0 text-[var(--ae-text-muted)]"
            aria-hidden="true"
          />
        )
    }
  }

  const getStatusBadge = (status: string) => {
    switch (status) {
      case 'synced':
        return <StatusMark variant="tag" tone="live" label="Synced" />
      case 'syncing':
        return <StatusMark variant="tag" tone="active" label="Syncing" />
      case 'outdated':
        return <StatusMark variant="tag" tone="warn" label="Outdated" />
      case 'error':
        return <StatusMark variant="tag" tone="fault" label="Error" />
      case 'pending':
        return <StatusMark variant="tag" tone="neutral" label="Pending" />
      default:
        return <StatusMark variant="tag" tone="neutral" label={status} />
    }
  }

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title="Template Sync Status"
      description={`Sync status for "${templateName}" across all nodes`}
      footer={
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <ActionButton
              variant="secondary"
              size="sm"
              onClick={() => void refetch()}
              disabled={isLoading || isFetching}
              leadingIcon={
                <RefreshCw
                  size={14}
                  strokeWidth={1.5}
                  className={isFetching ? 'animate-spin' : undefined}
                />
              }
            >
              Refresh
            </ActionButton>
            {outdatedNodeIds.length > 0 && (
              <ActionButton
                variant="primary"
                size="sm"
                disabled={syncInFlight}
                onClick={() => syncMutation.mutate(outdatedNodeIds)}
                leadingIcon={<CloudUpload size={14} strokeWidth={1.5} />}
              >
                Sync all outdated ({outdatedNodeIds.length})
              </ActionButton>
            )}
          </div>
          <div className="flex items-center gap-2">
            <ActionButton
              variant="ghost"
              size="sm"
              onClick={openJobsDrawer}
              leadingIcon={<Boxes size={14} strokeWidth={1.5} />}
            >
              Jobs
            </ActionButton>
            <ActionButton variant="secondary" size="sm" onClick={() => onOpenChange(false)}>
              Close
            </ActionButton>
          </div>
        </div>
      }
    >
      <div className="space-y-4">
        {syncInFlight && (
          <InlineNotice
            tone="active"
            title="Sync job in progress…"
            action={
              <ActionButton
                variant="ghost"
                size="sm"
                leadingIcon={<Boxes size={14} strokeWidth={1.5} />}
                onClick={openJobsDrawer}
              >
                Jobs drawer
              </ActionButton>
            }
          />
        )}

        {isLoading ? (
          <div className="flex items-center justify-center rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] py-10 text-[0.875rem] text-[var(--ae-text-muted)]">
            <Clock size={16} strokeWidth={1.5} className="mr-2 animate-spin" aria-hidden="true" />
            Loading sync status…
          </div>
        ) : !syncStatus || syncStatus.length === 0 ? (
          <EmptyView icon={AlertCircle} title="No nodes available" />
        ) : (
          <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
            <table className="w-full text-[0.875rem]">
              <thead className="sticky top-0 bg-[var(--ae-bg-recessed)]">
                <tr className="text-left text-[0.75rem] text-[var(--ae-text-muted)]">
                  <th className="px-3 py-2 font-medium">Node</th>
                  <th className="px-3 py-2 font-medium">Status</th>
                  <th className="hidden px-3 py-2 font-medium sm:table-cell">Last synced</th>
                  <th className="px-3 py-2 text-right font-medium">Action</th>
                </tr>
              </thead>
              <tbody>
                {syncStatus.map((item) => (
                  <tr
                    key={item.nodeId}
                    className="border-t border-[var(--ae-border-subtle)] transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                  >
                    <td className="px-3 py-2.5">
                      <div className="flex items-center gap-2">
                        {getStatusIcon(item.status)}
                        <div className="min-w-0">
                          <p className="truncate font-medium text-[var(--ae-text-primary)]">
                            {item.nodeName}
                          </p>
                          {item.nodeStatus === 'offline' && (
                            <p className="text-[0.75rem] text-[var(--ae-text-muted)]">Offline</p>
                          )}
                          {item.errorMessage && (
                            <p className="mt-0.5 line-clamp-2 text-[0.75rem] text-[var(--ae-status-fault)]">
                              {item.errorMessage}
                            </p>
                          )}
                        </div>
                      </div>
                    </td>
                    <td className="px-3 py-2.5">{getStatusBadge(item.status)}</td>
                    <td className="hidden px-3 py-2.5 text-[0.75rem] tabular-nums text-[var(--ae-text-muted)] sm:table-cell">
                      {item.syncedAt ? formatRelativeTime(new Date(item.syncedAt)) : '—'}
                    </td>
                    <td className="px-3 py-2.5 text-right">
                      {item.status !== 'synced' && (
                        <ActionButton
                          variant="secondary"
                          size="sm"
                          disabled={syncInFlight}
                          leadingIcon={<CloudUpload size={14} strokeWidth={1.5} />}
                          onClick={() => syncMutation.mutate([item.nodeId])}
                        >
                          Sync
                        </ActionButton>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </VantageModal>
  )
}
