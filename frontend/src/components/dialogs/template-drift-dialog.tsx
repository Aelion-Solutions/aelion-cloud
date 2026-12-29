'use client'

import Link from 'next/link'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse } from '@aelion/shared'
import {
  AlertCircle,
  CheckCircle2,
  GitCompareArrows,
  Layers,
  Loader2,
  RefreshCw,
  Rocket,
  Server,
} from 'lucide-react'
import { toast } from 'sonner'
import { api, getApiErrorMessage } from '@/lib/api'
import { isNotFoundError } from '@/components/forbidden-state'
import { ActionButton, EmptyView, StatusMark, VantageModal } from '@/ui'
import type {
  RolloutStaleResponse,
  TemplateDriftGroup,
  TemplateDriftResponse,
} from '@/types/api-responses'

interface TemplateDriftDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  templateId: string
  templateName: string
}

function formatRev(revision: number | null | undefined): string {
  return revision != null ? `rev ${revision}` : '—'
}

function GroupDriftBadge({ group }: { group: TemplateDriftGroup }) {
  if (group.rolloutActive) {
    return <StatusMark variant="tag" tone="active" label="Rolling out" />
  }
  if (group.isStale) {
    return <StatusMark variant="tag" tone="warn" label="Outdated" />
  }
  return <StatusMark variant="tag" tone="live" label="Up to date" />
}

export function TemplateDriftDialog({
  open,
  onOpenChange,
  templateId,
  templateName,
}: TemplateDriftDialogProps) {
  const queryClient = useQueryClient()

  const {
    data: drift,
    isLoading,
    isError,
    error,
    refetch,
    isFetching,
  } = useQuery<TemplateDriftResponse | null>({
    queryKey: ['template-drift', templateId],
    enabled: open && Boolean(templateId),
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get<ApiResponse<TemplateDriftResponse>>(
          `/api/templates/${encodeURIComponent(templateId)}/drift`,
        )
        return response.data?.data ?? null
      } catch (err: unknown) {
        if (isNotFoundError(err)) {
          return null
        }
        throw err
      }
    },
  })

  const rolloutMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post<ApiResponse<RolloutStaleResponse>>(
        `/api/templates/${encodeURIComponent(templateId)}/rollout-stale`,
        { mode: 'gradual' },
      )
      return response.data?.data
    },
    onSuccess: (result) => {
      const triggeredCount = result?.triggeredGroups?.length ?? 0
      const skippedCount = result?.skippedGroups?.length ?? 0
      if (triggeredCount > 0) {
        toast.success(
          `Started gradual rollout for ${triggeredCount} outdated group${triggeredCount === 1 ? '' : 's'}`,
          skippedCount > 0
            ? {
                description: `${skippedCount} group${skippedCount === 1 ? '' : 's'} skipped (already rolling out).`,
              }
            : undefined,
        )
      } else if (skippedCount > 0) {
        toast.info('All outdated groups already have an active rollout in progress')
      } else {
        toast.info('All groups are already up to date')
      }
      void queryClient.invalidateQueries({ queryKey: ['template-drift', templateId] })
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
    },
    onError: (err: unknown) => {
      toast.error(getApiErrorMessage(err, 'Failed to start the rollout'))
    },
  })

  const actionableStaleGroups = (drift?.groups ?? []).filter(
    (g) => g.isStale && !g.rolloutActive,
  ).length

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={`Template Drift — ${drift?.templateName || templateName}`}
      icon={
        <GitCompareArrows
          size={18}
          strokeWidth={1.5}
          className="text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        />
      }
      description="Compare deployed group and server revisions against the latest template revision."
      footer={
        <div className="flex w-full flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between">
          <div className="flex w-full flex-col-reverse gap-2 sm:w-auto sm:flex-row sm:flex-wrap sm:items-center">
            <ActionButton
              type="button"
              variant="secondary"
              size="sm"
              className="w-full sm:w-auto"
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
            {drift && drift.staleGroups > 0 && (
              <ActionButton
                type="button"
                variant="primary"
                size="sm"
                className="w-full sm:w-auto"
                loading={rolloutMutation.isPending}
                disabled={actionableStaleGroups === 0}
                leadingIcon={<Rocket size={14} strokeWidth={1.5} />}
                onClick={() => rolloutMutation.mutate()}
              >
                {rolloutMutation.isPending ? 'Rolling out…' : 'Update all outdated groups (gradual)'}
              </ActionButton>
            )}
          </div>
          <ActionButton
            type="button"
            variant="secondary"
            size="sm"
            className="w-full sm:w-auto"
            onClick={() => onOpenChange(false)}
          >
            Close
          </ActionButton>
        </div>
      }
    >
      <div className="space-y-4">
        {isLoading ? (
          <div className="flex items-center justify-center py-10 text-[0.875rem] text-[var(--ae-text-muted)]">
            <Loader2 size={16} strokeWidth={1.5} className="mr-2 animate-spin" aria-hidden="true" />
            Checking fleet template drift…
          </div>
        ) : isError ? (
          <div className="flex flex-col items-center justify-center gap-2 rounded-[var(--ae-radius-md)] border border-[var(--ae-status-fault)] bg-[var(--ae-status-fault-soft)] px-4 py-8 text-center">
            <AlertCircle
              size={22}
              strokeWidth={1.5}
              className="text-[var(--ae-status-fault)]"
              aria-hidden="true"
            />
            <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
              Failed to check template drift
            </p>
            <p className="text-[0.75rem] text-[var(--ae-text-secondary)]">
              {getApiErrorMessage(error, 'Unable to load drift status.')}
            </p>
            <ActionButton variant="secondary" size="sm" onClick={() => void refetch()}>
              Retry
            </ActionButton>
          </div>
        ) : !drift ? (
          <EmptyView
            icon={GitCompareArrows}
            title="No drift data available"
            description="Drift tracking is not available for this template yet."
          />
        ) : (
          <>
            {/* Summary Strip */}
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
              <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2">
                <p className="text-[0.75rem] text-[var(--ae-text-muted)]">Latest Rev</p>
                <p className="font-mono text-[0.875rem] font-semibold tabular-nums text-[var(--ae-text-primary)]">
                  {formatRev(drift.latestRevision)}
                </p>
              </div>
              <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2">
                <p className="text-[0.75rem] text-[var(--ae-text-muted)]">Total Groups</p>
                <p className="font-mono text-[0.875rem] font-semibold tabular-nums text-[var(--ae-text-primary)]">
                  {drift.totalGroups}
                </p>
              </div>
              <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2">
                <p className="text-[0.75rem] text-[var(--ae-text-muted)]">Outdated groups</p>
                <p className="font-mono text-[0.875rem] font-semibold tabular-nums">
                  {drift.staleGroups > 0 ? (
                    <span className="text-[var(--ae-status-warn)]">{drift.staleGroups}</span>
                  ) : (
                    <span className="text-[var(--ae-status-live)]">0</span>
                  )}
                </p>
              </div>
              <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2">
                <p className="text-[0.75rem] text-[var(--ae-text-muted)]">Outdated servers</p>
                <p className="font-mono text-[0.875rem] font-semibold tabular-nums">
                  {drift.staleServers > 0 ? (
                    <span className="text-[var(--ae-status-warn)]">{drift.staleServers}</span>
                  ) : (
                    <span className="text-[var(--ae-status-live)]">0</span>
                  )}
                </p>
              </div>
            </div>

            {drift.groups.length === 0 ? (
              <EmptyView
                icon={CheckCircle2}
                title="No groups use this template"
                description="Assign this template to a server group to track revision drift."
              />
            ) : (
              <div className="space-y-3">
                {drift.groups.map((group) => (
                  <div
                    key={group.groupId}
                    className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2.5">
                      <div className="flex min-w-0 items-center gap-2">
                        <Layers
                          size={15}
                          strokeWidth={1.5}
                          className="shrink-0 text-[var(--ae-text-muted)]"
                          aria-hidden="true"
                        />
                        <span className="truncate text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                          {group.groupName}
                        </span>
                        <GroupDriftBadge group={group} />
                      </div>
                      <div className="flex items-center gap-3 text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                        <span>
                          Current:{' '}
                          <span className="font-mono font-semibold text-[var(--ae-text-primary)]">
                            {formatRev(group.currentRevision)}
                          </span>
                        </span>
                        <span>
                          Latest:{' '}
                          <span className="font-mono font-semibold text-[var(--ae-text-primary)]">
                            {formatRev(group.latestRevision)}
                          </span>
                        </span>
                      </div>
                    </div>

                    {group.servers.length === 0 ? (
                      <p className="px-3 py-2 text-[0.75rem] text-[var(--ae-text-muted)]">
                        No servers currently provisioned in this group.
                      </p>
                    ) : (
                      <div className="divide-y divide-[var(--ae-border-subtle)]">
                        {group.servers.map((server) => (
                          <div
                            key={server.serverId}
                            className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-[0.75rem]"
                          >
                            <div className="flex min-w-0 items-center gap-2">
                              <Server
                                size={14}
                                strokeWidth={1.5}
                                className="shrink-0 text-[var(--ae-text-muted)]"
                                aria-hidden="true"
                              />
                              <Link
                                href={`/servers/${server.serverId}`}
                                onClick={() => onOpenChange(false)}
                                className="truncate font-medium text-[var(--ae-accent)] hover:underline underline-offset-2"
                              >
                                {server.serverName}
                              </Link>
                              {server.status && (
                                <span className="capitalize text-[var(--ae-text-muted)]">
                                  ({server.status})
                                </span>
                              )}
                            </div>
                            <div className="flex items-center gap-2 tabular-nums">
                              <span className="font-mono text-[var(--ae-text-muted)]">
                                {formatRev(server.revision)} / {formatRev(group.latestRevision)}
                              </span>
                              {server.isStale ? (
                                <StatusMark variant="tag" tone="warn" label="Outdated" />
                              ) : (
                                <StatusMark variant="tag" tone="live" label="Up to date" />
                              )}
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </>
        )}
      </div>
    </VantageModal>
  )
}
