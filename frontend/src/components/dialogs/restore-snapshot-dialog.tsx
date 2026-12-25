'use client'

import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { snapshotApi, getApiErrorMessage } from '@/lib/api'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Alert, AlertDescription } from '@/components/ui/alert'
import {
  AlertCircle, CheckCircle, Download, AlertTriangle
} from 'lucide-react'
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
    <div className="flex items-center gap-3 py-2">
      {completed ? (
        <CheckCircle className="h-5 w-5 text-success shrink-0" />
      ) : (
        <div className="h-5 w-5 rounded-full border-2 border-muted shrink-0" />
      )}
      <span className={`text-sm ${completed ? 'text-foreground font-medium' : 'text-muted-foreground'}`}>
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
        snapshot: data.steps?.snapshot ? true : false,
        restored: data.steps?.restored || false,
        verified: data.steps?.verified || false,
        autoStarted: data.steps?.autoStarted || false,
      })
      setVerificationResult(data.verificationResult || null)
      setRestoreError(data.error || null)
      setStage('complete')
      
      const restoreStatus = snapshotRestoreStatusFromJSON(data.status)
      if (restoreStatus === SnapshotRestoreStatus.COMPLETED || restoreStatus === SnapshotRestoreStatus.VERIFIED) {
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
    if (stage === 'restoring') return // Don't allow closing during restore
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

  return (
    <Dialog open={open} onOpenChange={handleClose}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>Restore Snapshot</DialogTitle>
          <DialogDescription>
            {stage === 'options' && 'Configure restore options'}
            {stage === 'restoring' && 'Restore in progress...'}
            {stage === 'complete' && (restoreError ? 'Restore failed' : 'Restore completed')}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-3">
          {stage === 'options' && (
            <>
              <Alert>
                <AlertTriangle className="h-4 w-4" />
                <AlertDescription>
                  The server will be stopped during the restore process. This may take a few minutes depending on snapshot size.
                </AlertDescription>
              </Alert>

              <div className="space-y-3">
                <label className="flex items-center gap-3 p-3 border rounded-md cursor-pointer hover:bg-muted/50">
                  <Checkbox
                    checked={createSnapshot}
                    onCheckedChange={(checked) => setCreateSnapshot(checked as boolean)}
                  />
                  <div className="flex-1">
                    <p className="text-sm font-medium">Create pre-restore snapshot</p>
                    <p className="text-xs text-muted-foreground">
                      Capture current state before restoring (recommended)
                    </p>
                  </div>
                </label>

                <label className="flex items-center gap-3 p-3 border rounded-md cursor-pointer hover:bg-muted/50">
                  <Checkbox
                    checked={autoStart}
                    onCheckedChange={(checked) => setAutoStart(checked as boolean)}
                  />
                  <div className="flex-1">
                    <p className="text-sm font-medium">Auto-start after restore</p>
                    <p className="text-xs text-muted-foreground">
                      Automatically start server if it was running before restore
                    </p>
                  </div>
                </label>
              </div>

              <div className="flex gap-2 pt-4">
                <Button
                  onClick={handleClose}
                  variant="outline"
                  className="flex-1"
                >
                  Cancel
                </Button>
                <Button
                  onClick={handleRestore}
                  className="flex-1"
                  disabled={restoreMutation.isPending}
                >
                  <Download className="h-4 w-4 mr-2" />
                  {restoreMutation.isPending ? 'Starting...' : 'Start Snapshot Restore'}
                </Button>
              </div>
            </>
          )}

          {stage === 'restoring' && (
            <div className="space-y-3">
              <div className="text-center py-4">
                <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-primary mx-auto mb-3" />
                <p className="text-sm font-medium">Restoring snapshot...</p>
                <p className="text-xs text-muted-foreground mt-1">This may take several minutes</p>
              </div>

              <div className="bg-muted p-3 rounded-md space-y-2">
                <StepIndicator
                  completed={restoreProgress.stopped}
                  label="Stopping server"
                />
                {createSnapshot && (
                  <StepIndicator
                    completed={restoreProgress.snapshot}
                    label="Creating snapshot"
                  />
                )}
                <StepIndicator
                  completed={restoreProgress.restored}
                  label="Restoring files"
                />
                <StepIndicator
                  completed={restoreProgress.verified}
                  label="Verifying restore"
                />
                {autoStart && (
                  <StepIndicator
                    completed={restoreProgress.autoStarted}
                    label="Starting server"
                  />
                )}
              </div>
            </div>
          )}

          {stage === 'complete' && (
            <div className="space-y-3">
              {restoreError ? (
                <>
                  <Alert variant="destructive">
                    <AlertCircle className="h-4 w-4" />
                    <AlertDescription>{restoreError}</AlertDescription>
                  </Alert>

                  <div className="bg-muted p-3 rounded-md space-y-2 text-sm">
                    <StepIndicator
                      completed={restoreProgress.stopped}
                      label="Server stopped"
                    />
                    {createSnapshot && (
                      <StepIndicator
                        completed={restoreProgress.snapshot}
                        label="Snapshot created"
                      />
                    )}
                    <StepIndicator
                      completed={restoreProgress.restored}
                      label="Files restored"
                    />
                  </div>
                </>
              ) : (
                <>
                  <Alert className="border-success/30 bg-success/10">
                    <CheckCircle className="h-4 w-4 text-success" />
                    <AlertDescription className="text-success">
                      Snapshot restored successfully
                    </AlertDescription>
                  </Alert>

                  <div className="bg-muted p-3 rounded-md space-y-2 text-sm">
                    <StepIndicator
                      completed={restoreProgress.stopped}
                      label="Server stopped"
                    />
                    {createSnapshot && (
                      <StepIndicator
                        completed={restoreProgress.snapshot}
                        label="Snapshot created"
                      />
                    )}
                    <StepIndicator
                      completed={restoreProgress.restored}
                      label="Files restored"
                    />
                    <StepIndicator
                      completed={restoreProgress.verified}
                      label="Restore verified (JAR found)"
                    />
                    {autoStart && (
                      <StepIndicator
                        completed={restoreProgress.autoStarted}
                        label="Server started"
                      />
                    )}
                  </div>

                  {verificationResult && !verificationResult.jarFound && (
                    <Alert variant="destructive">
                      <AlertCircle className="h-4 w-4" />
                      <AlertDescription>
                        Warning: No JAR file found in the restored snapshot. Server may not start correctly.
                      </AlertDescription>
                    </Alert>
                  )}
                </>
              )}

              <Button onClick={handleClose} className="w-full">
                {restoreError ? 'Close' : 'Done'}
              </Button>
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
