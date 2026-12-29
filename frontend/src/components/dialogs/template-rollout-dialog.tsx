'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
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
  /** Players on the group's servers right now. */
  onlinePlayers?: number
}

export function TemplateRolloutDialog({
  group,
  mode,
  open,
  onOpenChange,
  onlinePlayers = 0,
}: TemplateRolloutDialogProps) {
  const queryClient = useQueryClient()
  const drift = group?.templateDrift
  const [pendingSyncJobId, setPendingSyncJobId] = useState<string | null>(null)

  const startedRef = useRef(false)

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
    onSettled: () => {
      startedRef.current = false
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
      onOpenChange={onOpenChange}
      size="md"
      title={isFull ? 'Full template rollout' : 'Gradual template rollout'}
      footer={
        <>
          <ActionButton
            type="button"
            variant="secondary"
            disabled={rolloutMutation.isPending}
            onClick={() => onOpenChange(false)}
          >
            {waitingForSync ? 'Close' : 'Cancel'}
          </ActionButton>
          {!waitingForSync && (
            <ActionButton
              type="button"
              variant={isFull ? 'danger-outline' : 'primary'}
              loading={rolloutMutation.isPending}
              disabled={drift.templateEmpty || rolloutMutation.isPending}
              onClick={() => {
                // A double click must not send a second request, which would only fail.
                if (startedRef.current) return
                startedRef.current = true
                rolloutMutation.mutate(mode)
              }}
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
            description="The rollout starts by itself when the sync is done. You can close this window."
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
                  . Files on those servers are removed.
                </p>
                {onlinePlayers > 0 ? (
                  <InlineNotice
                    tone="warn"
                    title={`${onlinePlayers} ${onlinePlayers === 1 ? 'player is' : 'players are'} online and will be disconnected`}
                    description="Use a gradual rollout to move them to a new server first."
                  />
                ) : null}
                <p>
                  The group then creates{' '}
                  <span className="font-semibold tabular-nums text-[var(--ae-text-primary)]">
                    {minInstances}
                  </span>{' '}
                  new server{minInstances === 1 ? '' : 's'} from the updated template
                  {scalingEnabled ? ', its minimum number of servers' : ''}.
                  {!scalingEnabled && minInstances === 0 && (
                    <span className="mt-1 block text-[var(--ae-status-warn)]">
                      The minimum number of servers is 0, so the group stays empty until you add
                      servers yourself.
                    </span>
                  )}
                </p>
              </>
            ) : drift.staleServerCount === 0 ? (
              <p>
                No server runs an older version. The rollout only makes the group use the new
                version for the servers it creates from now on.
              </p>
            ) : (
              <>
                <p>
                  Servers on the old version are replaced one at a time. Each old server keeps
                  running until its replacement has started, then its players are moved and it is
                  removed.
                </p>
                <p>
                  Players who cannot be moved within 5 minutes are disconnected. The group may run
                  one extra server while this happens.
                </p>
              </>
            )}
          </>
        )}
      </div>
    </VantageModal>
  )
}
