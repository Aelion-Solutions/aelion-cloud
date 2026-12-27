'use client'

import * as React from 'react'
import * as SelectPrimitive from '@radix-ui/react-select'
import { Check, ChevronDown, ChevronUp } from 'lucide-react'
import { cn } from '@/lib/utils'

export interface SelectOption {
  value: string
  label: string
  disabled?: boolean
}

export interface SelectFieldProps {
  id?: string
  label?: string
  hint?: string
  error?: string
  placeholder?: string
  value?: string
  defaultValue?: string
  onValueChange?: (value: string) => void
  options: readonly SelectOption[]
  disabled?: boolean
  required?: boolean
  name?: string
  className?: string
  triggerClassName?: string
  'aria-label'?: string
}

/**
 * Full-width accessible select control built on Radix Select.
 */
export function SelectField({
  id,
  label,
  hint,
  error,
  placeholder = 'Select an option',
  value,
  defaultValue,
  onValueChange,
  options,
  disabled,
  required,
  name,
  className,
  triggerClassName,
  'aria-label': ariaLabel,
}: SelectFieldProps) {
  const autoId = React.useId()
  const fieldId = id ?? autoId
  const hintId = hint ? `${fieldId}-hint` : undefined
  const errorId = error ? `${fieldId}-error` : undefined
  const describedBy = errorId ?? hintId

  return (
    <div data-slot="select-field" className={cn('flex w-full flex-col gap-1.5', className)}>
      {label ? (
        <label
          htmlFor={fieldId}
          className="text-[0.8125rem] font-medium leading-5 text-[var(--ae-text-primary)]"
        >
          {label}
          {required ? (
            <span className="ml-0.5 text-[var(--ae-status-fault)]" aria-hidden="true">
              *
            </span>
          ) : null}
        </label>
      ) : null}

      <SelectPrimitive.Root
        value={value}
        defaultValue={defaultValue}
        onValueChange={onValueChange}
        disabled={disabled}
        required={required}
        name={name}
      >
        <SelectPrimitive.Trigger
          id={fieldId}
          aria-label={ariaLabel}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          className={cn(
            'ae-hit-target inline-flex h-9 w-full items-center justify-between gap-2 rounded-[var(--ae-radius-sm)] border bg-[var(--ae-bg-elevated)] px-3 text-[var(--ae-type-body)] text-[var(--ae-text-primary)]',
            'transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
            'data-[placeholder]:text-[var(--ae-text-muted)] disabled:cursor-not-allowed disabled:opacity-50',
            error ? 'border-[var(--ae-status-fault)]' : 'border-[var(--ae-border-control)]',
            triggerClassName,
          )}
        >
          <SelectPrimitive.Value placeholder={placeholder} />
          <SelectPrimitive.Icon asChild>
            <ChevronDown
              size={16}
              strokeWidth={1.5}
              className="shrink-0 text-[var(--ae-text-secondary)]"
              aria-hidden="true"
            />
          </SelectPrimitive.Icon>
        </SelectPrimitive.Trigger>

        <SelectPrimitive.Portal>
          <SelectPrimitive.Content
            position="popper"
            sideOffset={4}
            className={cn(
              'z-50 flex max-h-72 min-w-[var(--radix-select-trigger-width)] flex-col overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-1 text-[var(--ae-text-primary)] shadow-md',
            )}
          >
            <SelectPrimitive.ScrollUpButton className="flex cursor-default items-center justify-center py-0.5 text-[var(--ae-text-muted)]">
              <ChevronUp size={14} strokeWidth={1.5} aria-hidden="true" />
            </SelectPrimitive.ScrollUpButton>
            <SelectPrimitive.Viewport className="min-h-0 flex-1 overflow-y-auto p-0.5">
              {options.map((option) => (
                <SelectPrimitive.Item
                  key={option.value}
                  value={option.value}
                  disabled={option.disabled}
                  className={cn(
                    'relative flex w-full cursor-pointer select-none items-center rounded-[var(--ae-radius-sm)] py-1.5 pl-8 pr-3 text-[var(--ae-type-body)] outline-none',
                    'data-[highlighted]:bg-[var(--ae-bg-elevated)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45',
                  )}
                >
                  <span className="absolute left-2 inline-flex h-4 w-4 items-center justify-center text-[var(--ae-accent)]">
                    <SelectPrimitive.ItemIndicator>
                      <Check size={14} strokeWidth={1.5} aria-hidden="true" />
                    </SelectPrimitive.ItemIndicator>
                  </span>
                  <SelectPrimitive.ItemText>{option.label}</SelectPrimitive.ItemText>
                </SelectPrimitive.Item>
              ))}
            </SelectPrimitive.Viewport>
            <SelectPrimitive.ScrollDownButton className="flex cursor-default items-center justify-center py-0.5 text-[var(--ae-text-muted)]">
              <ChevronDown size={14} strokeWidth={1.5} aria-hidden="true" />
            </SelectPrimitive.ScrollDownButton>
          </SelectPrimitive.Content>
        </SelectPrimitive.Portal>
      </SelectPrimitive.Root>

      {error ? (
        <p
          id={errorId}
          role="alert"
          className="text-[0.75rem] font-medium leading-4 text-[var(--ae-status-fault)]"
        >
          {error}
        </p>
      ) : hint ? (
        <p id={hintId} className="text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
          {hint}
        </p>
      ) : null}
    </div>
  )
}
