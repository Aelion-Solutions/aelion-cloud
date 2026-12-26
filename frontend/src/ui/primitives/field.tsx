'use client'

import * as React from 'react'
import { cn } from '@/lib/utils'

interface BaseFieldProps {
  label?: string
  hint?: string
  error?: string
  required?: boolean
  wrapperClassName?: string
  leadingAdornment?: React.ReactNode
  trailingAdornment?: React.ReactNode
}

export interface FieldProps
  extends Omit<React.InputHTMLAttributes<HTMLInputElement>, 'size'>,
    BaseFieldProps {}

export interface TextAreaFieldProps
  extends React.TextareaHTMLAttributes<HTMLTextAreaElement>,
    Omit<BaseFieldProps, 'leadingAdornment' | 'trailingAdornment'> {}

const CONTROL_BASE =
  'w-full rounded-[var(--ae-radius-sm)] border bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] placeholder:text-[var(--ae-text-placeholder)] ' +
  'transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] ' +
  'disabled:cursor-not-allowed disabled:opacity-50'

/**
 * Accessible text input field with >=3.28:1 control border, hint, and error semantics.
 */
export const Field = React.forwardRef<HTMLInputElement, FieldProps>(function Field(
  {
    id,
    label,
    hint,
    error,
    required,
    wrapperClassName,
    leadingAdornment,
    trailingAdornment,
    className,
    'aria-describedby': ariaDescribedBy,
    ...props
  },
  ref,
) {
  const autoId = React.useId()
  const fieldId = id ?? autoId
  const hintId = hint ? `${fieldId}-hint` : undefined
  const errorId = error ? `${fieldId}-error` : undefined
  const describedBy =
    [ariaDescribedBy, errorId, !error ? hintId : undefined].filter(Boolean).join(' ') || undefined

  return (
    <div data-slot="field" className={cn('flex flex-col gap-1.5', wrapperClassName)}>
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

      <div className="relative flex items-center">
        {leadingAdornment ? (
          <span className="pointer-events-none absolute left-2.5 inline-flex items-center text-[var(--ae-text-muted)]">
            {leadingAdornment}
          </span>
        ) : null}

        <input
          ref={ref}
          id={fieldId}
          required={required}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          className={cn(
            CONTROL_BASE,
            'ae-hit-target h-9 px-3 text-[var(--ae-type-body)] leading-5',
            error ? 'border-[var(--ae-status-fault)]' : 'border-[var(--ae-border-control)]',
            leadingAdornment ? 'pl-8' : undefined,
            trailingAdornment ? 'pr-8' : undefined,
            className,
          )}
          {...props}
        />

        {trailingAdornment ? (
          <span className="absolute right-2.5 inline-flex items-center text-[var(--ae-text-muted)]">
            {trailingAdornment}
          </span>
        ) : null}
      </div>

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
})

/**
 * Accessible multiline text area field with >=3.28:1 control border.
 */
export const TextAreaField = React.forwardRef<HTMLTextAreaElement, TextAreaFieldProps>(
  function TextAreaField(
    {
      id,
      label,
      hint,
      error,
      required,
      wrapperClassName,
      className,
      rows = 4,
      'aria-describedby': ariaDescribedBy,
      ...props
    },
    ref,
  ) {
    const autoId = React.useId()
    const fieldId = id ?? autoId
    const hintId = hint ? `${fieldId}-hint` : undefined
    const errorId = error ? `${fieldId}-error` : undefined
    const describedBy =
      [ariaDescribedBy, errorId, !error ? hintId : undefined].filter(Boolean).join(' ') || undefined

    return (
      <div data-slot="textarea-field" className={cn('flex flex-col gap-1.5', wrapperClassName)}>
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

        <textarea
          ref={ref}
          id={fieldId}
          rows={rows}
          required={required}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          className={cn(
            CONTROL_BASE,
            'min-h-[84px] px-3 py-2 text-[var(--ae-type-body)] leading-5',
            error ? 'border-[var(--ae-status-fault)]' : 'border-[var(--ae-border-control)]',
            className,
          )}
          {...props}
        />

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
  },
)
