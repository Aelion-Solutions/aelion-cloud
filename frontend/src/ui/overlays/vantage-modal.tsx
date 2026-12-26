'use client'

import * as React from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { X } from 'lucide-react'
import { cn } from '@/lib/utils'

export type VantageModalSize = 'sm' | 'md' | 'lg' | 'xl'

export interface VantageModalProps {
  open?: boolean
  defaultOpen?: boolean
  onOpenChange?: (open: boolean) => void
  trigger?: React.ReactNode
  title: React.ReactNode
  description?: React.ReactNode
  icon?: React.ReactNode
  footer?: React.ReactNode
  size?: VantageModalSize
  role?: 'dialog' | 'alertdialog'
  hideCloseButton?: boolean
  onOpenAutoFocus?: (event: Event) => void
  className?: string
  bodyClassName?: string
  children: React.ReactNode
}

const SIZE_CLASS: Record<VantageModalSize, string> = {
  sm: 'sm:max-w-md',
  md: 'sm:max-w-lg',
  lg: 'sm:max-w-2xl',
  xl: 'sm:max-w-4xl',
}

/**
 * Canonical Vantage modal overlay: 16px outer radius, flex-col max-h-[90vh] overflow-hidden,
 * scrollable body, sticky footer, and accessible top-right close control.
 */
export function VantageModal({
  open,
  defaultOpen,
  onOpenChange,
  trigger,
  title,
  description,
  icon,
  footer,
  size = 'md',
  role = 'dialog',
  hideCloseButton = false,
  onOpenAutoFocus,
  className,
  bodyClassName,
  children,
}: VantageModalProps) {
  return (
    <DialogPrimitive.Root open={open} defaultOpen={defaultOpen} onOpenChange={onOpenChange}>
      {trigger ? <DialogPrimitive.Trigger asChild>{trigger}</DialogPrimitive.Trigger> : null}
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay
          data-slot="vantage-modal-overlay"
          className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px] data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0"
        />
        <DialogPrimitive.Content
          data-slot="vantage-modal"
          role={role}
          onOpenAutoFocus={onOpenAutoFocus}
          className={cn(
            'fixed left-1/2 top-1/2 z-50 flex max-h-[90vh] w-[calc(100vw-2rem)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden',
            'rounded-[var(--ae-radius-lg)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] text-[var(--ae-text-primary)] shadow-xl',
            SIZE_CLASS[size],
            className,
          )}
        >
          <div className="flex shrink-0 items-start justify-between gap-3 border-b border-[var(--ae-border-subtle)] px-6 py-4">
            <div className="flex min-w-0 items-start gap-2.5">
              {icon ? <span className="mt-0.5 shrink-0">{icon}</span> : null}
              <div className="min-w-0">
                <DialogPrimitive.Title className="text-[1rem] font-medium leading-6 text-[var(--ae-text-primary)]">
                  {title}
                </DialogPrimitive.Title>
                {description ? (
                  <DialogPrimitive.Description className="mt-1 text-[0.8125rem] leading-5 text-[var(--ae-text-secondary)]">
                    {description}
                  </DialogPrimitive.Description>
                ) : null}
              </div>
            </div>

            {!hideCloseButton ? (
              <DialogPrimitive.Close
                aria-label="Close"
                className={cn(
                  'ae-hit-target -mr-1.5 -mt-1 inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] text-[var(--ae-text-secondary)]',
                  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  'hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                <X size={16} strokeWidth={1.5} aria-hidden="true" />
              </DialogPrimitive.Close>
            ) : null}
          </div>

          <div
            className={cn(
              'min-h-0 flex-1 overflow-y-auto overscroll-contain px-6 py-5',
              bodyClassName,
            )}
          >
            {children}
          </div>

          {footer ? (
            <div className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-6 py-3.5">
              {footer}
            </div>
          ) : null}
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}
