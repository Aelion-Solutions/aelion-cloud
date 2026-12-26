'use client'

import * as React from 'react'
import * as SwitchPrimitive from '@radix-ui/react-switch'
import { cn } from '@/lib/utils'

export interface SwitchControlProps
  extends Omit<React.ComponentPropsWithoutRef<typeof SwitchPrimitive.Root>, 'asChild'> {
  label?: string
  description?: string
  wrapperClassName?: string
}

/**
 * Accessible toggle switch control built on Radix Switch.
 */
export const SwitchControl = React.forwardRef<
  React.ElementRef<typeof SwitchPrimitive.Root>,
  SwitchControlProps
>(function SwitchControl(
  { id, label, description, wrapperClassName, className, disabled, ...props },
  ref,
) {
  const autoId = React.useId()
  const switchId = id ?? autoId
  const descId = description ? `${switchId}-desc` : undefined

  const control = (
    <SwitchPrimitive.Root
      ref={ref}
      id={switchId}
      disabled={disabled}
      aria-describedby={descId}
      data-slot="switch-control"
      className={cn(
        'peer inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border border-[var(--ae-border-control)] bg-[var(--ae-bg-recessed)] p-0.5',
        'transition-[background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
        'data-[state=checked]:border-[var(--ae-action-primary-bg)] data-[state=checked]:bg-[var(--ae-action-primary-bg)]',
        'disabled:cursor-not-allowed disabled:opacity-45',
        className,
      )}
      {...props}
    >
      <SwitchPrimitive.Thumb
        className={cn(
          'pointer-events-none block h-3.5 w-3.5 rounded-full bg-[var(--ae-bg-surface)] shadow-xs',
          'transition-[transform,background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
          'translate-x-0 data-[state=checked]:translate-x-4 data-[state=checked]:bg-[var(--ae-action-primary-fg)]',
        )}
      />
    </SwitchPrimitive.Root>
  )

  if (!label && !description) {
    return control
  }

  return (
    <div
      className={cn(
        'ae-hit-target flex items-center justify-between gap-3',
        disabled ? 'opacity-60' : undefined,
        wrapperClassName,
      )}
    >
      <div className="flex flex-col gap-0.5">
        {label ? (
          <label
            htmlFor={switchId}
            className="cursor-pointer text-[var(--ae-type-body)] font-medium leading-5 text-[var(--ae-text-primary)]"
          >
            {label}
          </label>
        ) : null}
        {description ? (
          <p id={descId} className="text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
            {description}
          </p>
        ) : null}
      </div>
      {control}
    </div>
  )
})
