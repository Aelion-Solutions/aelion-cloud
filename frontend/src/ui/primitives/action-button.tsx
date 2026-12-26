'use client'

import * as React from 'react'
import { Slot } from '@radix-ui/react-slot'
import { Loader2 } from 'lucide-react'
import { cn } from '@/lib/utils'

export type ActionButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'accent'
export type ActionButtonSize = 'sm' | 'md' | 'icon'

export interface ActionButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ActionButtonVariant
  size?: ActionButtonSize
  asChild?: boolean
  loading?: boolean
  leadingIcon?: React.ReactNode
  trailingIcon?: React.ReactNode
}

const VARIANT_CLASS: Record<ActionButtonVariant, string> = {
  primary:
    'bg-[var(--ae-action-primary-bg)] text-[var(--ae-action-primary-fg)] border-transparent hover:opacity-90',
  secondary:
    'bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] border-[var(--ae-border-control)] hover:bg-[var(--ae-bg-recessed)]',
  ghost:
    'bg-transparent text-[var(--ae-text-secondary)] border-transparent hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]',
  danger:
    'bg-[var(--ae-status-fault-btn)] text-[var(--ae-status-fault-btn-fg)] border-transparent hover:opacity-90',
  accent:
    'bg-[var(--ae-accent)] text-[var(--ae-accent-fg)] border-transparent hover:opacity-90',
}

const SIZE_CLASS: Record<ActionButtonSize, string> = {
  sm: 'h-7 px-2.5 text-[0.8125rem] gap-1.5',
  md: 'h-9 px-3.5 text-[0.875rem] gap-2',
  icon: 'h-9 w-9 p-0',
}

/**
 * Quiet neutral-ink primary action button with explicit property transitions
 * and 44px touch target floor on coarse pointers.
 */
export const ActionButton = React.forwardRef<HTMLButtonElement, ActionButtonProps>(
  function ActionButton(
    {
      variant = 'primary',
      size = 'md',
      asChild = false,
      loading = false,
      disabled,
      leadingIcon,
      trailingIcon,
      className,
      children,
      type = 'button',
      ...props
    },
    ref,
  ) {
    const isDisabled = disabled || loading
    const sharedClass = cn(
      'ae-hit-target inline-flex items-center justify-center whitespace-nowrap rounded-[var(--ae-radius-sm)] border font-medium leading-none select-none',
      'transition-[color,background-color,border-color,opacity] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
      'disabled:pointer-events-none disabled:opacity-45',
      VARIANT_CLASS[variant],
      SIZE_CLASS[size],
      className,
    )

    if (asChild) {
      return (
        <Slot
          ref={ref}
          data-slot="action-button"
          data-variant={variant}
          data-size={size}
          className={sharedClass}
          {...props}
        >
          {children}
        </Slot>
      )
    }

    return (
      <button
        ref={ref}
        type={type}
        disabled={isDisabled}
        aria-busy={loading || undefined}
        data-slot="action-button"
        data-variant={variant}
        data-size={size}
        className={sharedClass}
        {...props}
      >
        {loading ? (
          <Loader2 size={16} strokeWidth={1.5} className="animate-spin shrink-0" aria-hidden="true" />
        ) : leadingIcon ? (
          <span className="inline-flex shrink-0 items-center" aria-hidden="true">
            {leadingIcon}
          </span>
        ) : null}
        {children}
        {trailingIcon && !loading ? (
          <span className="inline-flex shrink-0 items-center" aria-hidden="true">
            {trailingIcon}
          </span>
        ) : null}
      </button>
    )
  },
)
