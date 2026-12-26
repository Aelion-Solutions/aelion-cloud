'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import type {
  ApiResponse,
  RestGroupTemplateDrift,
  RestGroupTemplateRolloutResult,
} from '@aelion/shared'
import { JobStatus } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { useJob } from '@/hooks/use-job'
import { openJobsDrawer } from '@/lib/jobs-ui'
import { ActionButton, InlineNotice, VantageModal } from '@/ui'
import { toast } from 'sonner'

interface TemplateRolloutGroup {
  id: string
  name: string
  scaling?: { enabled?: boolean; minInstances?: number }
  templateDrift?: RestGroupTemplateDrift
}

interface TemplateRolloutDialogProps {
  group: TemplateRolloutGroup | null
  mode: 'gradual' | 'full' | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function TemplateRolloutDialog({
  group,
  mode,
  open,
  onOpenChange,
}: TemplateRolloutDialogProps) {
  const queryClient = useQueryClient()
  const drift = group?.templateDrift
  const [pendingSyncJobId, setPendingSyncJobId] = useState<string | null>(null)

  const { data: syncJob } = useJob(pendingSyncJobId, !!pendingSyncJobId)

  useEffect(() => {
    if (!syncJob || !pendingSyncJobId) return

    if (syncJob.status === JobStatus.COMPLETED) {
      toast.success('Template sync completed', { description: 'Rollout started...' })
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
      setPendingSyncJobId(null)
      onOpenChange(false)
    } else if (syncJob.status === JobStatus.FAILED) {
      toast.error(syncJob.error || 'Template sync failed')
      setPendingSyncJobId(null)
    }
  }, [syncJob, pendingSyncJobId, queryClient, onOpenChange])

  useEffect(() => {
    if (!open) {
      setPendingSyncJobId(null)
    }
  }, [open])

  const rolloutMutation = useMutation({
    mutationFn: async (rolloutMode: 'gradual' | 'full') => {
      if (!group) {
        throw new Error('No group selected')
      }
      const response = await api.post<ApiResponse<RestGroupTemplateRolloutResult>>(
        `/api/groups/${group.id}/template-rollout`,
        { mode: rolloutMode },
      )
      return response.data.data
    },
    onSuccess: (data, rolloutMode) => {
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
      void queryClient.invalidateQueries({ queryKey: ['servers'] })
      if (data?.needsSync && data.syncJobId) {
        setPendingSyncJobId(data.syncJobId)
        toast.info('Template sync started', {
          description: 'Rollout will resume automatically when sync completes.',
        })
      } else if (rolloutMode === 'full' && data?.jobId) {
        toast.success('Full template rollout started', {
          description: 'Track progress in the Jobs drawer.',
        })
        onOpenChange(false)
      } else {
        toast.success('Gradual template rollout started')
        onOpenChange(false)
      }
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to start template rollout'))
    },
  })

  if (!group || !mode || !drift) {
    return null
  }

  const isFull = mode === 'full'
  const scalingEnabled = group.scaling?.enabled ?? false
  const minInstances = group.scaling?.minInstances ?? 0
  const waitingForSync = !!pendingSyncJobId

  return (
    <VantageModal
      open={open}
      onOpenChange={(next) => !waitingForSync && onOpenChange(next)}
      hideCloseButton={waitingForSync}
      size="md"
      title={isFull ? 'Full template rollout' : 'Gradual template rollout'}
      footer={
        <>
          <ActionButton
            type="button"
            variant="secondary"
            disabled={rolloutMutation.isPending || waitingForSync}
            onClick={() => onOpenChange(false)}
          >
            Cancel
          </ActionButton>
          {!waitingForSync && (
            <ActionButton
              type="button"
              variant={isFull ? 'danger-outline' : 'primary'}
              loading={rolloutMutation.isPending}
              disabled={drift.templateEmpty}
              onClick={() => rolloutMutation.mutate(mode)}
            >
              {rolloutMutation.isPending
                ? 'Starting…'
                : isFull
                  ? 'Delete all & redeploy'
                  : 'Start gradual rollout'}
            </ActionButton>
          )}
        </>
      }
    >
      <div className="space-y-3 text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
        {waitingForSync ? (
          <InlineNotice
            tone="active"
            title="Syncing template to nodes"
            description="Rollout will start automatically when complete."
            action={
              <ActionButton variant="ghost" size="sm" onClick={openJobsDrawer}>
                Jobs
              </ActionButton>
            }
          />
        ) : (
          <>
            <p>
              <span className="font-semibold text-[var(--ae-text-primary)]">{group.name}</span> is
              running template revision{' '}
              <span className="font-mono font-semibold tabular-nums text-[var(--ae-text-primary)]">
                {drift.deployedRevision}
              </span>
              ; the current template is revision{' '}
              <span className="font-mono font-semibold tabular-nums text-[var(--ae-text-primary)]">
                {drift.currentRevision}
              </span>
              {drift.reason === 'template_switch' ? ' (template changed)' : ''}.
            </p>
            {drift.templateEmpty && (
              <InlineNotice
                tone="warn"
                title="Template has no files"
                description="The template has no files uploaded. Rollout will fail until files are added."
              />
            )}
            {isFull ? (
              <>
                <p>
                  This will{' '}
                  <span className="font-semibold text-[var(--ae-text-primary)]">
                    force-stop and delete all{' '}
                    {drift.staleServerCount > 0 ? drift.staleServerCount : ''} group servers
                  </span>
                  , including any with players online. Instance data on those servers is removed.
                </p>
                {scalingEnabled ? (
                  <p>
                    Auto-scaling will then provision fresh servers from{' '}
                    <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-recessed)] px-1 py-0.5 font-mono text-[0.8125rem] text-[var(--ae-text-primary)]">
                      minInstances
                    </code>{' '}
                    ({minInstances}) using the updated template.
                  </p>
                ) : (
                  <p>
                    This manual group will then reprovision{' '}
                    <span className="font-semibold tabular-nums text-[var(--ae-text-primary)]">
                      {minInstances}
                    </span>{' '}
                    fresh server{minInstances === 1 ? '' : 's'} from{' '}
                    <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-recessed)] px-1 py-0.5 font-mono text-[0.8125rem] text-[var(--ae-text-primary)]">
                      minInstances
                    </code>{' '}
                    using the updated template.
                    {minInstances === 0 && (
                      <span className="mt-1 block text-[var(--ae-status-warn)]">
                        minInstances is 0 - the group will be empty until you add servers manually.
                      </span>
                    )}
                  </p>
                )}
              </>
            ) : (
              <>
                <p>
                  Stale servers are replaced one at a time: a new server is provisioned, then empty
                  stopped stale instances are removed when safe.
                </p>
                <p>
                  The group may briefly run one extra instance above{' '}
                  <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-recessed)] px-1 py-0.5 font-mono text-[0.8125rem] text-[var(--ae-text-primary)]">
                    minInstances
                  </code>{' '}
                  during replacement.
                </p>
              </>
            )}
          </>
        )}
      </div>
    </VantageModal>
  )
}
