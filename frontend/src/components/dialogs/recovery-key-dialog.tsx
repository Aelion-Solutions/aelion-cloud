'use client'

import { useState } from 'react'
import { ActionButton, CheckboxControl, InlineNotice, VantageModal } from '@/ui'
import { Check, Copy, Eye, EyeOff, Shield } from 'lucide-react'
import { toast } from 'sonner'
import { copyText } from '@/lib/clipboard'

interface RecoveryKeyDialogProps {
  open: boolean
  recoveryKey: string
  onAcknowledge: () => void
}

export function RecoveryKeyDialog({
  open,
  recoveryKey,
  onAcknowledge,
}: RecoveryKeyDialogProps) {
  const [showKey, setShowKey] = useState(false)
  const [copied, setCopied] = useState(false)
  const [acknowledged, setAcknowledged] = useState(false)

  const copyKey = async () => {
    if (!(await copyText(recoveryKey))) {
      toast.error('Could not copy to clipboard')
      return
    }
    setCopied(true)
    toast.success('Recovery key copied to clipboard')
    setTimeout(() => setCopied(false), 3000)
  }

  const handleContinue = () => {
    if (acknowledged) {
      onAcknowledge()
    }
  }

  return (
    <VantageModal
      open={open}
      onOpenChange={() => {}}
      hideCloseButton
      size="md"
      className="z-100"
      icon={
        <span
          aria-hidden="true"
          className="inline-flex h-8 w-8 items-center justify-center rounded-[var(--ae-radius-sm)] bg-[var(--ae-accent-soft)] text-[var(--ae-accent-soft-fg)]"
        >
          <Shield size={16} strokeWidth={1.5} />
        </span>
      }
      title="Save Your Recovery Key"
      description="This key is required to recover node authentication data if you migrate servers or need to restore from backup."
      footer={
        <ActionButton
          type="button"
          variant="primary"
          onClick={handleContinue}
          disabled={!acknowledged}
          className="w-full"
        >
          Continue to Dashboard
        </ActionButton>
      }
    >
      <div className="space-y-4">
        <InlineNotice
          tone="warn"
          title="This key will only be shown once."
          description="Store it in a secure location. You will need it to recover your node authentication if your server hardware changes."
        />

        <div className="space-y-1.5">
          <span className="text-[0.8125rem] font-medium leading-5 text-[var(--ae-text-secondary)]">
            Recovery Key
          </span>
          <div className="flex items-center gap-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-recessed)] px-3 py-2.5">
            <code className="flex-1 break-all font-mono text-[0.875rem] tabular-nums text-[var(--ae-text-primary)]">
              {showKey ? recoveryKey : '••••-••••-••••-••••-••••-••••'}
            </code>
            <ActionButton
              type="button"
              variant="ghost"
              size="icon"
              aria-label={showKey ? 'Hide recovery key' : 'Show recovery key'}
              className="h-8 w-8 shrink-0"
              onClick={() => setShowKey(!showKey)}
            >
              {showKey ? (
                <EyeOff size={16} strokeWidth={1.5} aria-hidden="true" />
              ) : (
                <Eye size={16} strokeWidth={1.5} aria-hidden="true" />
              )}
            </ActionButton>
            <ActionButton
              type="button"
              variant="ghost"
              size="icon"
              aria-label="Copy recovery key"
              className="h-8 w-8 shrink-0"
              onClick={() => void copyKey()}
            >
              {copied ? (
                <Check
                  size={16}
                  strokeWidth={1.5}
                  className="text-[var(--ae-status-live)]"
                  aria-hidden="true"
                />
              ) : (
                <Copy size={16} strokeWidth={1.5} aria-hidden="true" />
              )}
            </ActionButton>
          </div>
        </div>

        <div className="space-y-1 text-[0.75rem] text-[var(--ae-text-muted)]">
          <p className="font-medium text-[var(--ae-text-secondary)]">You will need this key to:</p>
          <ul className="ml-2 list-inside list-disc space-y-0.5">
            <li>Migrate to a new server</li>
            <li>Recover after hardware changes</li>
            <li>Reset node authentication data</li>
          </ul>
        </div>

        <div className="pt-1">
          <CheckboxControl
            id="acknowledge"
            checked={acknowledged}
            onCheckedChange={(checked) => setAcknowledged(checked === true)}
            label="I have saved this recovery key in a secure location and understand it will not be shown again."
          />
        </div>
      </div>
    </VantageModal>
  )
}
