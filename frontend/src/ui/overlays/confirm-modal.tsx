'use client'

import * as React from 'react'
import { AlertTriangle } from 'lucide-react'
import { ActionButton } from '../primitives/action-button'
import { Keycap } from '../primitives/keycap'
import { VantageModal } from './vantage-modal'

export interface ConfirmModalMetaItem {
  label: string
  value: string
}

export interface ConfirmModalProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  description: React.ReactNode
  confirmLabel: string
  cancelLabel?: string
  destructive?: boolean
  loading?: boolean
  disabled?: boolean
  metadata?: readonly ConfirmModalMetaItem[]
  onConfirm: () => void | Promise<void>
  children?: React.ReactNode
}

/**
 * Confirmation modal with safe default focus on Cancel so accidental Enter never triggers
 * destructive actions. Solid crimson Danger CTA is reserved exclusively for ConfirmModal.
 */
export function ConfirmModal({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  cancelLabel = 'Cancel',
  destructive = true,
  loading = false,
  disabled = false,
  metadata,
  onConfirm,
  children,
}: ConfirmModalProps) {
  const cancelRef = React.useRef<HTMLButtonElement>(null)

  const handleOpenAutoFocus = (event: Event) => {
    event.preventDefault()
    cancelRef.current?.focus()
  }

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="sm"
      role="alertdialog"
      title={title}
      onOpenAutoFocus={handleOpenAutoFocus}
      icon={
        destructive ? (
          <span
            aria-hidden="true"
            className="inline-flex h-6 w-6 items-center justify-center rounded-[var(--ae-radius-sm)] bg-[var(--ae-status-fault-soft)] text-[var(--ae-status-fault)]"
          >
            <AlertTriangle size={14} strokeWidth={1.5} />
          </span>
        ) : undefined
      }
      footer={
        <div className="flex w-full items-center justify-between gap-2">
          <span className="hidden items-center gap-1.5 text-[0.75rem] text-[var(--ae-text-muted)] sm:inline-flex">
            <Keycap>Esc</Keycap>
            <span>Dismiss</span>
          </span>
          <div className="ml-auto flex items-center gap-2">
            <ActionButton
              ref={cancelRef}
              variant="secondary"
              size="sm"
              onClick={() => onOpenChange(false)}
              disabled={loading}
            >
              {cancelLabel}
            </ActionButton>
            <ActionButton
              variant={destructive ? 'danger' : 'primary'}
              size="sm"
              loading={loading}
              disabled={disabled || loading || !open}
              onClick={() => void onConfirm()}
            >
              {confirmLabel}
            </ActionButton>
          </div>
        </div>
      }
    >
      <div data-slot="confirm-modal-body" className="space-y-3">
        <div className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
          {description}
        </div>

        {metadata && metadata.length > 0 ? (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
            {metadata.map((item) => (
              <span key={item.label}>
                {item.label}: <span className="text-[var(--ae-text-primary)]">{item.value}</span>
              </span>
            ))}
          </div>
        ) : null}

        {children}
      </div>
    </VantageModal>
  )
}
