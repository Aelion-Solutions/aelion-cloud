'use client'

import * as React from 'react'
import { Slot } from '@radix-ui/react-slot'
import { Loader2 } from 'lucide-react'
import { cn } from '@/lib/utils'

export type ActionButtonVariant =
  | 'primary'
  | 'secondary'
  | 'outline'
  | 'ghost'
  | 'danger-outline'
  | 'danger'
  | 'accent'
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
    'bg-[var(--ae-action-primary-bg)] text-[var(--ae-action-primary-fg)] border-transparent hover:bg-[var(--ae-action-primary-hover)] active:bg-[var(--ae-action-primary-active)]',
  secondary:
    'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] border-[var(--ae-border-control)] hover:bg-[var(--ae-bg-elevated)] hover:border-[var(--ae-border-control-hover)] active:bg-[var(--ae-bg-recessed)]',
  outline:
    'bg-transparent text-[var(--ae-text-primary)] border-[var(--ae-border-control)] hover:bg-[var(--ae-bg-hover)] hover:border-[var(--ae-border-control-hover)] active:bg-[var(--ae-bg-elevated)]',
  ghost:
    'bg-transparent text-[var(--ae-text-secondary)] border-transparent hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)] active:bg-[var(--ae-bg-recessed)]',
  'danger-outline':
    'bg-transparent text-[var(--ae-status-fault)] border-[var(--ae-status-fault)] hover:bg-[var(--ae-status-fault-soft)] hover:text-[var(--ae-status-fault-soft-fg)]',
  danger:
    'bg-[var(--ae-status-fault-btn)] text-[var(--ae-status-fault-btn-fg)] border-transparent hover:bg-[var(--ae-status-fault-btn-hover)]',
  accent:
    'bg-[var(--ae-accent)] text-[var(--ae-accent-fg)] border-transparent hover:bg-[var(--ae-accent-hover)]',
}

const SIZE_CLASS: Record<ActionButtonSize, string> = {
  sm: 'h-7 px-2.5 text-[0.8125rem] gap-1.5',
  md: 'h-9 px-3.5 text-[0.875rem] gap-2',
  icon: 'h-9 w-9 p-0',
}

/**
 * Quiet neutral-ink action button hierarchy with uniform 2px offset focus-visible ring
 * (preserving borders across all variants including danger-outline) and 44px mobile hit target.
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
      'transition-[color,background-color,border-color,opacity,transform] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
      'focus-visible:outline-[length:var(--ae-focus-width)] focus-visible:outline-[var(--ae-accent)] focus-visible:outline-offset-[var(--ae-focus-offset)]',
      'disabled:pointer-events-none disabled:opacity-55',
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
