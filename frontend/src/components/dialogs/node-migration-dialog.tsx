'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { Node } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatDateTime } from '@/lib/format-date'
import { ActionButton, Field, InlineNotice, VantageModal } from '@/ui'
import { toast } from 'sonner'
import { CheckCircle, RotateCcw, Shield } from 'lucide-react'
import { RegistrationTokenPicker } from '@/components/registration-token-picker'

interface NodeMigrationDialogProps {
  node: Pick<Node, 'id' | 'name' | 'hostname' | 'isRegistered'>
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface MigrationResult {
  success: boolean
  token: string
  expiresAt: string
}

export function NodeMigrationDialog({ node, open, onOpenChange }: NodeMigrationDialogProps) {
  const queryClient = useQueryClient()
  const [confirmation, setConfirmation] = useState('')
  const [migrationResult, setMigrationResult] = useState<MigrationResult | null>(null)

  const expectedConfirmation = `migrate ${node.name}`

  const migrationMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post(`/api/nodes/${node.id}/migrate`)
      return response.data.data as MigrationResult
    },
    onSuccess: (data) => {
      setMigrationResult(data)
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      void queryClient.invalidateQueries({ queryKey: ['node', node.id] })
      toast.success('Migration initiated! Use the new token to register the daemon.')
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to initiate migration'))
    },
  })

  const isConfirmationValid =
    confirmation.trim().toLowerCase() === expectedConfirmation.toLowerCase()

  const handleMigrate = () => {
    if (!isConfirmationValid) {
      toast.error('Please type the confirmation text exactly')
      return
    }
    migrationMutation.mutate()
  }

  const handleClose = () => {
    setConfirmation('')
    setMigrationResult(null)
    onOpenChange(false)
  }

  return (
    <VantageModal
      open={open}
      onOpenChange={(next) => {
        if (!next) handleClose()
      }}
      size="md"
      title="Machine Migration"
      icon={
        <RotateCcw
          size={18}
          strokeWidth={1.5}
          className="text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        />
      }
      description="Migrate the daemon to a new machine by revoking current registration."
      footer={
        !migrationResult ? (
          <>
            <ActionButton variant="secondary" onClick={handleClose}>
              Cancel
            </ActionButton>
            <ActionButton
              variant="primary"
              onClick={handleMigrate}
              loading={migrationMutation.isPending}
              disabled={!isConfirmationValid}
              leadingIcon={<RotateCcw size={16} strokeWidth={1.5} />}
            >
              {migrationMutation.isPending ? 'Initiating...' : 'Initiate Migration'}
            </ActionButton>
          </>
        ) : (
          <ActionButton variant="primary" onClick={handleClose}>
            Done
          </ActionButton>
        )
      }
    >
      {!migrationResult ? (
        <div className="space-y-4">
          <InlineNotice
            tone="warn"
            title="Important"
            description="Machine migration will invalidate the current daemon registration. The daemon on the old machine will no longer be able to connect. You will need to register the daemon again on the new machine."
          />

          <div className="space-y-2">
            <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
              To confirm migration, type{' '}
              <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-recessed)] px-1.5 py-0.5 font-mono text-[0.8125rem] text-[var(--ae-text-primary)]">
                {expectedConfirmation}
              </code>
            </p>
            <Field
              id="confirmation"
              label="Confirmation"
              placeholder={expectedConfirmation}
              value={confirmation}
              onChange={(e) => setConfirmation(e.target.value)}
              className="font-mono"
            />
          </div>

          <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-4">
            <h4 className="mb-2 flex items-center gap-2 text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
              <Shield
                size={15}
                strokeWidth={1.5}
                className="text-[var(--ae-text-muted)]"
                aria-hidden="true"
              />
              What happens during migration?
            </h4>
            <ul className="space-y-1 text-[0.8125rem] text-[var(--ae-text-secondary)]">
              <li>• Current node registration is revoked</li>
              <li>• A new registration token is generated</li>
              <li>• You&apos;ll receive CLI instructions for the new machine</li>
              <li>• Existing server configurations are preserved</li>
            </ul>
          </div>
        </div>
      ) : (
        <div className="min-w-0 space-y-4">
          <div className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-status-live)] bg-[var(--ae-status-live-soft)] px-3 py-2.5 text-[0.8125rem] text-[var(--ae-status-live-soft-fg)]">
            <CheckCircle
              size={16}
              strokeWidth={1.5}
              className="mt-0.5 shrink-0"
              aria-hidden="true"
            />
            <div>
              <p className="font-medium leading-5">Migration Initiated</p>
              <p className="mt-0.5 text-[0.75rem] leading-4 opacity-90">
                Use the registration token below to set up the daemon on the new machine.
              </p>
            </div>
          </div>

          <div className="min-w-0 space-y-3">
            <RegistrationTokenPicker token={migrationResult.token} />
            <p className="text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
              Expires: {formatDateTime(migrationResult.expiresAt)}
            </p>
          </div>
        </div>
      )}
    </VantageModal>
  )
}
