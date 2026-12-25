'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import type { ApiResponse, RestGroupTemplateDrift, RestGroupTemplateRolloutResult } from '@aelion/shared'
import { JobStatus } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { useJob } from '@/hooks/use-job'
import { openJobsDrawer } from '@/lib/jobs-ui'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Loader2 } from 'lucide-react'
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

export function TemplateRolloutDialog({ group, mode, open, onOpenChange }: TemplateRolloutDialogProps) {
  const queryClient = useQueryClient()
  const drift = group?.templateDrift
  const [pendingSyncJobId, setPendingSyncJobId] = useState<string | null>(null)

  const { data: syncJob } = useJob(pendingSyncJobId, !!pendingSyncJobId)

  useEffect(() => {
    if (!syncJob || !pendingSyncJobId) return

    if (syncJob.status === JobStatus.COMPLETED) {
      toast.success('Template sync completed', {description: 'Rollout started...'})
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
    <AlertDialog open={open} onOpenChange={(next) => !waitingForSync && onOpenChange(next)}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            {isFull ? 'Full template rollout' : 'Gradual template rollout'}
          </AlertDialogTitle>
          <AlertDialogDescription asChild>
            <div className="space-y-3 text-sm text-muted-foreground">
              {waitingForSync ? (
                <div className="flex items-center gap-2 rounded-md border border-primary/30 bg-primary/10 px-3 py-2 text-foreground">
                  <Loader2 className="h-4 w-4 animate-spin text-primary shrink-0" />
                  <span className="flex-1">
                    Syncing template to nodes… Rollout will start automatically when complete.
                  </span>
                  <Button variant="link" size="sm" className="h-auto p-0 text-xs shrink-0" onClick={openJobsDrawer}>
                    Jobs
                  </Button>
                </div>
              ) : (
                <>
                  <p>
                    <strong>{group.name}</strong> is running template revision{' '}
                    <strong>{drift.deployedRevision}</strong>; the current template is revision{' '}
                    <strong>{drift.currentRevision}</strong>
                    {drift.reason === 'template_switch' ? ' (template changed)' : ''}.
                  </p>
                  {drift.templateEmpty && (
                    <p className="text-warning">
                      The template has no files uploaded. Rollout will fail until files are added.
                    </p>
                  )}
                  {isFull ? (
                    <>
                      <p>
                        This will <strong>force-stop and delete all {drift.staleServerCount > 0 ? drift.staleServerCount : ''} group servers</strong>,
                        including any with players online. Instance data on those servers is removed.
                      </p>
                      {scalingEnabled ? (
                        <p>
                          Auto-scaling will then provision fresh servers from{' '}
                          <code>minInstances</code> ({minInstances}) using the updated template.
                        </p>
                      ) : (
                        <p>
                          This manual group will then reprovision{' '}
                          <strong>{minInstances}</strong> fresh server{minInstances === 1 ? '' : 's'} from{' '}
                          <code>minInstances</code> using the updated template.
                          {minInstances === 0 && (
                            <span className="block mt-1 text-warning">
                              minInstances is 0 - the group will be empty until you add servers manually.
                            </span>
                          )}
                        </p>
                      )}
                    </>
                  ) : (
                    <>
                      <p>
                        Stale servers are replaced one at a time: a new server is provisioned, then empty stopped
                        stale instances are removed when safe.
                      </p>
                      <p>
                        The group may briefly run one extra instance above <code>minInstances</code> during replacement.
                      </p>
                    </>
                  )}
                </>
              )}
            </div>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={rolloutMutation.isPending || waitingForSync}>Cancel</AlertDialogCancel>
          {!waitingForSync && (
            <Button
              variant={isFull ? 'destructive' : 'default'}
              disabled={rolloutMutation.isPending || drift.templateEmpty}
              onClick={() => rolloutMutation.mutate(mode)}
            >
              {rolloutMutation.isPending
                ? 'Starting…'
                : isFull
                  ? 'Delete all & redeploy'
                  : 'Start gradual rollout'}
            </Button>
          )}
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
