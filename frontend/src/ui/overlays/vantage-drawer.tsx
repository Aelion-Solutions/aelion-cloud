'use client'

import * as React from 'react'
import * as DialogPrimitive from '@radix-ui/react-dialog'
import { X } from 'lucide-react'
import { cn } from '@/lib/utils'

export type VantageDrawerSize = 'md' | '2xl' | '4xl'

export interface VantageDrawerProps {
  open?: boolean
  defaultOpen?: boolean
  onOpenChange?: (open: boolean) => void
  trigger?: React.ReactNode
  title: React.ReactNode
  description?: React.ReactNode
  headerExtra?: React.ReactNode
  footer?: React.ReactNode
  size?: VantageDrawerSize
  className?: string
  bodyClassName?: string
  children: React.ReactNode
}

const SIZE_CLASS: Record<VantageDrawerSize, string> = {
  md: 'sm:max-w-md',
  '2xl': 'sm:max-w-2xl',
  '4xl': 'sm:max-w-4xl',
}

/**
 * Right-side slide-over drawer for heavy workflows (FileEditor, CreateServer, Jobs, NodeRemoteConfig).
 */
export function VantageDrawer({
  open,
  defaultOpen,
  onOpenChange,
  trigger,
  title,
  description,
  headerExtra,
  footer,
  size = '2xl',
  className,
  bodyClassName,
  children,
}: VantageDrawerProps) {
  return (
    <DialogPrimitive.Root open={open} defaultOpen={defaultOpen} onOpenChange={onOpenChange}>
      {trigger ? <DialogPrimitive.Trigger asChild>{trigger}</DialogPrimitive.Trigger> : null}
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay
          data-slot="vantage-drawer-overlay"
          className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px] data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0"
        />
        <DialogPrimitive.Content
          data-slot="vantage-drawer"
          className={cn(
            'fixed inset-y-0 right-0 z-50 flex h-full w-full flex-col overflow-hidden border-l border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] text-[var(--ae-text-primary)] shadow-xl',
            SIZE_CLASS[size],
            className,
          )}
        >
          <div className="flex shrink-0 items-start justify-between gap-3 border-b border-[var(--ae-border-subtle)] px-5 py-4">
            <div className="min-w-0">
              <DialogPrimitive.Title className="text-[1rem] font-medium leading-6 text-[var(--ae-text-primary)]">
                {title}
              </DialogPrimitive.Title>
              {description ? (
                <DialogPrimitive.Description className="mt-0.5 text-[0.8125rem] leading-5 text-[var(--ae-text-secondary)]">
                  {description}
                </DialogPrimitive.Description>
              ) : null}
            </div>

            <div className="flex shrink-0 items-center gap-1.5">
              {headerExtra}
              <DialogPrimitive.Close
                aria-label="Close"
                className={cn(
                  'ae-hit-target inline-flex h-8 w-8 items-center justify-center rounded-[var(--ae-radius-sm)] text-[var(--ae-text-secondary)]',
                  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  'hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                <X size={16} strokeWidth={1.5} aria-hidden="true" />
              </DialogPrimitive.Close>
            </div>
          </div>

          <div
            className={cn(
              'min-h-0 flex-1 overflow-y-auto overscroll-contain px-5 py-4',
              bodyClassName,
            )}
          >
            {children}
          </div>

          {footer ? (
            <div className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-5 py-3.5">
              {footer}
            </div>
          ) : null}
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}
