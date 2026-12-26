'use client'

import * as React from 'react'
import * as CheckboxPrimitive from '@radix-ui/react-checkbox'
import { Check, Minus } from 'lucide-react'
import { cn } from '@/lib/utils'

export interface CheckboxControlProps
  extends Omit<React.ComponentPropsWithoutRef<typeof CheckboxPrimitive.Root>, 'asChild'> {
  label?: string
  description?: string
  wrapperClassName?: string
}

/**
 * Accessible checkbox control built on Radix Checkbox with >=3.28:1 control border.
 */
export const CheckboxControl = React.forwardRef<
  React.ElementRef<typeof CheckboxPrimitive.Root>,
  CheckboxControlProps
>(function CheckboxControl(
  { id, label, description, wrapperClassName, className, disabled, checked, ...props },
  ref,
) {
  const autoId = React.useId()
  const checkboxId = id ?? autoId
  const descId = description ? `${checkboxId}-desc` : undefined

  const control = (
    <CheckboxPrimitive.Root
      ref={ref}
      id={checkboxId}
      checked={checked}
      disabled={disabled}
      aria-describedby={descId}
      data-slot="checkbox-control"
      className={cn(
        'inline-flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded-[var(--ae-radius-xs)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] text-[var(--ae-action-primary-fg)]',
        'transition-[background-color,border-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
        'data-[state=checked]:border-[var(--ae-action-primary-bg)] data-[state=checked]:bg-[var(--ae-action-primary-bg)]',
        'data-[state=indeterminate]:border-[var(--ae-action-primary-bg)] data-[state=indeterminate]:bg-[var(--ae-action-primary-bg)]',
        'disabled:cursor-not-allowed disabled:opacity-45',
        className,
      )}
      {...props}
    >
      <CheckboxPrimitive.Indicator className="inline-flex items-center justify-center">
        {checked === 'indeterminate' ? (
          <Minus size={12} strokeWidth={1.5} aria-hidden="true" />
        ) : (
          <Check size={12} strokeWidth={1.5} aria-hidden="true" />
        )}
      </CheckboxPrimitive.Indicator>
    </CheckboxPrimitive.Root>
  )

  if (!label && !description) {
    return control
  }

  return (
    <div
      className={cn(
        'ae-hit-target flex items-start gap-2.5',
        disabled ? 'opacity-60' : undefined,
        wrapperClassName,
      )}
    >
      <div className="pt-0.5">{control}</div>
      <div className="flex flex-col gap-0.5">
        {label ? (
          <label
            htmlFor={checkboxId}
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
    </div>
  )
})
