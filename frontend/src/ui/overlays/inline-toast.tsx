'use client'

import * as React from 'react'
import { Toaster, type ToasterProps } from 'sonner'

export type InlineToastProps = ToasterProps

/**
 * Bottom-right canvas Sonner toaster themed with canonical --ae-* Vantage tokens.
 */
export function InlineToast({
  position = 'bottom-right',
  toastOptions,
  style,
  ...props
}: InlineToastProps) {
  return (
    <Toaster
      position={position}
      style={
        {
          '--normal-bg': 'var(--ae-bg-overlay)',
          '--normal-text': 'var(--ae-text-primary)',
          '--normal-border': 'var(--ae-border-control)',
          '--border-radius': 'var(--ae-radius-md)',
          ...style,
        } as React.CSSProperties
      }
      toastOptions={{
        ...toastOptions,
        classNames: {
          toast:
            'border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] text-[var(--ae-text-primary)] shadow-md rounded-[var(--ae-radius-md)]',
          description: 'text-[var(--ae-text-secondary)] text-[0.8125rem]',
          actionButton:
            'bg-[var(--ae-action-primary-bg)] text-[var(--ae-action-primary-fg)] rounded-[var(--ae-radius-sm)]',
          cancelButton:
            'bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)] rounded-[var(--ae-radius-sm)]',
          ...toastOptions?.classNames,
        },
      }}
      {...props}
    />
  )
}
