'use client'

import { useState } from 'react'
import { ActionButton, Field, VantageModal } from '@/ui'

export interface PromptDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  description?: string
  label?: string
  placeholder?: string
  defaultValue?: string
  confirmLabel?: string
  cancelLabel?: string
  loading?: boolean
  /** Return false / throw to keep the dialog open. */
  onConfirm: (value: string) => void | Promise<void> | boolean | Promise<boolean>
}

export function PromptDialog(props: PromptDialogProps) {
  const { open, defaultValue = '' } = props

  return (
    <PromptDialogContent
      key={`${open ? 'open' : 'closed'}:${defaultValue}`}
      {...props}
      defaultValue={defaultValue}
    />
  )
}

function PromptDialogContent({
  open,
  onOpenChange,
  title,
  description,
  label = 'Name',
  placeholder,
  defaultValue = '',
  confirmLabel = 'Confirm',
  cancelLabel = 'Cancel',
  loading = false,
  onConfirm,
}: PromptDialogProps) {
  const [value, setValue] = useState(defaultValue)

  const submit = async () => {
    const trimmed = value.trim()
    if (!trimmed) return
    const result = await onConfirm(trimmed)
    if (result === false) return
    onOpenChange(false)
  }

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="sm"
      title={title}
      description={description}
      footer={
        <>
          <ActionButton
            type="button"
            variant="outline"
            disabled={loading}
            onClick={() => onOpenChange(false)}
          >
            {cancelLabel}
          </ActionButton>
          <ActionButton
            type="button"
            variant="primary"
            loading={loading}
            disabled={!value.trim()}
            onClick={() => void submit()}
          >
            {loading ? 'Working' : confirmLabel}
          </ActionButton>
        </>
      }
    >
      <div className="space-y-4">
        <Field
          id="prompt-dialog-input"
          label={label}
          value={value}
          placeholder={placeholder}
          disabled={loading}
          autoFocus
          onChange={(event) => setValue(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault()
              void submit()
            }
          }}
        />
      </div>
    </VantageModal>
  )
}
