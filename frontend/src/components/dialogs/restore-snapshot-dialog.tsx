'use client'

import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { snapshotApi, getApiErrorMessage } from '@/lib/api'
import {
  ActionButton,
  CheckboxControl,
  ConfirmModal,
  InlineNotice,
  StatusMark,
  VantageModal,
} from '@/ui'
import { CheckCircle2, Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import { SnapshotRestoreStatus, snapshotRestoreStatusFromJSON } from '@aelion/shared'

interface RestoreSnapshotDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  serverId: string
  snapshotId: string
  onSuccess?: () => void
}

type RestoreStage = 'options' | 'restoring' | 'complete'

function StepIndicator({ completed, label }: { completed: boolean; label: string }) {
  return (
    <div className="flex items-center gap-2.5 py-1.5">
      {completed ? (
        <CheckCircle2
          size={16}
          strokeWidth={1.5}
          className="shrink-0 text-[var(--ae-status-live)]"
          aria-hidden="true"
        />
      ) : (
        <StatusMark tone="neutral" />
      )}
      <span
        className={
          completed
            ? 'text-[0.875rem] font-medium text-[var(--ae-text-primary)]'
            : 'text-[0.875rem] text-[var(--ae-text-muted)]'
        }
      >
        {label}
      </span>
    </div>
  )
}

export function RestoreSnapshotDialog({
  open,
  onOpenChange,
  serverId,
  snapshotId,
  onSuccess,
}: RestoreSnapshotDialogProps) {
  const [stage, setStage] = useState<RestoreStage>('options')
  const [createSnapshot, setCreateSnapshot] = useState(true)
  const [autoStart, setAutoStart] = useState(true)
  const [restoreProgress, setRestoreProgress] = useState({
    stopped: false,
    snapshot: false,
    restored: false,
    verified: false,
    autoStarted: false,
  })
  const [verificationResult, setVerificationResult] = useState<{
    jarFound: boolean
    filesChecked: number
  } | null>(null)
  const [restoreError, setRestoreError] = useState<string | null>(null)

  const restoreMutation = useMutation({
    mutationFn: async () => {
      return await snapshotApi.restoreSnapshot(serverId, snapshotId, {
        createSnapshot,
        autoStart,
      })
    },
    onSuccess: (response) => {
      const data = response.data.data
      setRestoreProgress({
        stopped: data.steps?.stopped || false,
        snapshot: Boolean(data.steps?.snapshot),
        restored: data.steps?.restored || false,
        verified: data.steps?.verified || false,
        autoStarted: data.steps?.autoStarted || false,
      })
      setVerificationResult(data.verificationResult || null)
      setRestoreError(data.error || null)
      setStage('complete')

      const restoreStatus = snapshotRestoreStatusFromJSON(data.status)
      if (
        restoreStatus === SnapshotRestoreStatus.COMPLETED ||
        restoreStatus === SnapshotRestoreStatus.VERIFIED
      ) {
        toast.success('Snapshot restored successfully')
        onSuccess?.()
      } else if (restoreStatus === SnapshotRestoreStatus.FAILED) {
        toast.error(`Restore failed: ${data.error}`)
      }
    },
    onError: (error: unknown) => {
      const message = getApiErrorMessage(error, 'Failed to restore snapshot')
      setRestoreError(message)
      setStage('complete')
      toast.error(`Failed to restore snapshot: ${message}`)
    },
  })

  const handleRestore = () => {
    setRestoreProgress({
      stopped: false,
      snapshot: false,
      restored: false,
      verified: false,
      autoStarted: false,
    })
    setRestoreError(null)
    setVerificationResult(null)
    setStage('restoring')
    restoreMutation.mutate()
  }

  const handleClose = () => {
    if (stage === 'restoring') return
    if (stage === 'options' || stage === 'complete') {
      setStage('options')
      onOpenChange(false)
      setCreateSnapshot(true)
      setAutoStart(true)
      setRestoreProgress({
        stopped: false,
        snapshot: false,
        restored: false,
        verified: false,
        autoStarted: false,
      })
      setVerificationResult(null)
      setRestoreError(null)
    }
  }

  if (stage === 'options') {
    return (
      <ConfirmModal
        open={open}
        onOpenChange={(nextOpen) => {
          if (!nextOpen) handleClose()
        }}
        title="Restore Snapshot"
        description="The server will be stopped during the restore process. This may take a few minutes depending on snapshot size."
        confirmLabel="Start Snapshot Restore"
        destructive
        loading={restoreMutation.isPending}
        onConfirm={handleRestore}
      >
        <div className="space-y-2.5">
          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-3">
            <CheckboxControl
              checked={createSnapshot}
              onCheckedChange={(checked) => setCreateSnapshot(checked === true)}
              label="Create pre-restore snapshot"
              description="Capture current state before restoring (recommended)"
            />
          </div>

          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-3">
            <CheckboxControl
              checked={autoStart}
              onCheckedChange={(checked) => setAutoStart(checked === true)}
              label="Auto-start after restore"
              description="Automatically start server if it was running before restore"
            />
          </div>
        </div>
      </ConfirmModal>
    )
  }

  return (
    <VantageModal
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) handleClose()
      }}
      size="sm"
      hideCloseButton={stage === 'restoring'}
      title="Restore Snapshot"
      description={
        stage === 'restoring'
          ? 'Restore in progress'
          : restoreError
            ? 'Restore failed'
            : 'Restore completed'
      }
      footer={
        stage === 'complete' ? (
          <ActionButton variant="primary" size="sm" onClick={handleClose} className="w-full sm:w-auto">
            {restoreError ? 'Close' : 'Done'}
          </ActionButton>
        ) : undefined
      }
    >
      {stage === 'restoring' ? (
        <div className="space-y-4">
          <div className="flex flex-col items-center py-3 text-center">
            <Loader2
              size={28}
              strokeWidth={1.5}
              className="mb-2.5 animate-spin text-[var(--ae-text-secondary)]"
              aria-hidden="true"
            />
            <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
              Restoring snapshot...
            </p>
            <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
              This may take several minutes
            </p>
          </div>

          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-2">
            <StepIndicator completed={restoreProgress.stopped} label="Stopping server" />
            {createSnapshot ? (
              <StepIndicator completed={restoreProgress.snapshot} label="Creating snapshot" />
            ) : null}
            <StepIndicator completed={restoreProgress.restored} label="Restoring files" />
            <StepIndicator completed={restoreProgress.verified} label="Verifying restore" />
            {autoStart ? (
              <StepIndicator completed={restoreProgress.autoStarted} label="Starting server" />
            ) : null}
          </div>
        </div>
      ) : (
        <div className="space-y-3">
          {restoreError ? (
            <>
              <InlineNotice tone="fault" title={restoreError} />

              <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-2">
                <StepIndicator completed={restoreProgress.stopped} label="Server stopped" />
                {createSnapshot ? (
                  <StepIndicator completed={restoreProgress.snapshot} label="Snapshot created" />
                ) : null}
                <StepIndicator completed={restoreProgress.restored} label="Files restored" />
              </div>
            </>
          ) : (
            <>
              <div className="flex items-center gap-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-status-live)] bg-[var(--ae-status-live-soft)] px-3 py-2 text-[0.8125rem] font-medium text-[var(--ae-status-live-soft-fg)]">
                <StatusMark tone="live" />
                <span>Snapshot restored successfully</span>
              </div>

              <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-2">
                <StepIndicator completed={restoreProgress.stopped} label="Server stopped" />
                {createSnapshot ? (
                  <StepIndicator completed={restoreProgress.snapshot} label="Snapshot created" />
                ) : null}
                <StepIndicator completed={restoreProgress.restored} label="Files restored" />
                <StepIndicator
                  completed={restoreProgress.verified}
                  label="Restore verified (JAR found)"
                />
                {autoStart ? (
                  <StepIndicator completed={restoreProgress.autoStarted} label="Server started" />
                ) : null}
              </div>

              {verificationResult && !verificationResult.jarFound ? (
                <InlineNotice
                  tone="fault"
                  title="No JAR file found in the restored snapshot"
                  description="Server may not start correctly"
                />
              ) : null}
            </>
          )}
        </div>
      )}
    </VantageModal>
  )
}
