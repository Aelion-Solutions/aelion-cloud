'use client'

import * as React from 'react'
import * as SliderPrimitive from '@radix-ui/react-slider'
import { AlertCircle, CheckCircle2 } from 'lucide-react'
import { cn } from '@/lib/utils'

export interface ResourceSliderPreset {
  label: string
  value: number
}

export interface ResourceSliderProps {
  id?: string
  label: string
  value: number
  onChange: (value: number) => void
  min: number
  max: number
  step?: number
  unit?: string
  description?: string
  showBounds?: boolean
  showAvailable?: boolean
  available?: number
  error?: string
  disabled?: boolean
  formatValue?: (value: number) => string
  presets?: readonly ResourceSliderPreset[]
  className?: string
}

/**
 * Tabular resource allocation slider with paired numeric input, optional capacity marker,
 * and rectangular 6px preset buttons.
 */
export function ResourceSlider({
  id,
  label,
  value,
  onChange,
  min,
  max,
  step = 1,
  unit = '',
  description,
  showBounds = true,
  showAvailable = false,
  available,
  error,
  disabled = false,
  formatValue,
  presets,
  className,
}: ResourceSliderProps) {
  const autoId = React.useId()
  const inputId = id ?? autoId
  const safeMax = Math.max(min, max)
  const [inputValue, setInputValue] = React.useState(String(value))
  const [isFocused, setIsFocused] = React.useState(false)

  const displayValue = isFocused ? inputValue : String(value)

  const handleSliderChange = (values: number[]) => {
    const next = values[0]
    onChange(next)
    setInputValue(String(next))
  }

  const commitInput = () => {
    setIsFocused(false)
    let next = step < 1 ? Number.parseFloat(inputValue) : Number.parseInt(inputValue, 10)
    if (Number.isNaN(next)) {
      next = value
    } else {
      next = Math.max(min, Math.min(safeMax, next))
    }
    onChange(next)
    setInputValue(String(next))
  }

  const handleKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter') {
      commitInput()
    }
  }

  const isOverAllocated = showAvailable && available !== undefined && value > available
  const availableOffsetPercent =
    available !== undefined && safeMax > min
      ? Math.max(0, Math.min(100, ((available - min) / (safeMax - min)) * 100))
      : 0

  const renderLabelValue = (raw: number) => (formatValue ? formatValue(raw) : `${raw}${unit}`)

  return (
    <div data-slot="resource-slider" className={cn('flex flex-col gap-3', className)}>
      <div className="flex items-center justify-between gap-2">
        <label
          htmlFor={inputId}
          className="text-[0.8125rem] font-medium leading-5 text-[var(--ae-text-primary)]"
        >
          {label}
        </label>
        <div className="flex items-center gap-2">
          <input
            id={inputId}
            type="number"
            aria-label={label}
            value={displayValue}
            onChange={(event) => setInputValue(event.target.value)}
            onFocus={() => {
              setIsFocused(true)
              setInputValue(String(value))
            }}
            onBlur={commitInput}
            onKeyDown={handleKeyDown}
            min={min}
            max={safeMax}
            step={step}
            disabled={disabled}
            className={cn(
              'ae-hit-target h-8 w-24 rounded-[var(--ae-radius-sm)] border bg-[var(--ae-bg-elevated)] px-2.5 text-right font-mono text-[0.8125rem] tabular-nums text-[var(--ae-text-primary)]',
              'transition-[border-color,background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
              'disabled:cursor-not-allowed disabled:opacity-50',
              error
                ? 'border-[var(--ae-status-fault)]'
                : isOverAllocated
                  ? 'border-[var(--ae-status-warn)]'
                  : 'border-[var(--ae-border-control)]',
            )}
          />
          {unit ? (
            <span className="w-8 text-[0.8125rem] text-[var(--ae-text-muted)]">{unit}</span>
          ) : null}
        </div>
      </div>

      <div className="relative flex items-center py-1">
        <SliderPrimitive.Root
          value={[value]}
          onValueChange={handleSliderChange}
          min={min}
          max={safeMax}
          step={step}
          disabled={disabled}
          aria-label={label}
          className="relative flex w-full touch-none select-none items-center"
        >
          <SliderPrimitive.Track className="relative h-1.5 w-full grow overflow-hidden rounded-full bg-[var(--ae-bg-recessed)]">
            <SliderPrimitive.Range
              className={cn(
                'absolute h-full',
                isOverAllocated ? 'bg-[var(--ae-status-warn)]' : 'bg-[var(--ae-action-primary-bg)]',
              )}
            />
          </SliderPrimitive.Track>
          <SliderPrimitive.Thumb
            aria-label={label}
            className={cn(
              'block h-4 w-4 rounded-full border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] shadow-xs',
              'transition-[border-color,background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
              'disabled:pointer-events-none disabled:opacity-50',
            )}
          />
        </SliderPrimitive.Root>

        {showAvailable && available !== undefined ? (
          <div
            aria-hidden="true"
            className="pointer-events-none absolute top-1/2 h-4 w-0.5 -translate-y-1/2 bg-[var(--ae-status-live)]"
            style={{ left: `${availableOffsetPercent}%` }}
            title={`Available: ${renderLabelValue(available)}`}
          />
        ) : null}
      </div>

      {showBounds ? (
        <div className="flex items-center justify-between text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
          <span>{renderLabelValue(min)}</span>
          {showAvailable && available !== undefined ? (
            <span
              className={cn(
                'inline-flex items-center gap-1 font-medium',
                isOverAllocated
                  ? 'text-[var(--ae-status-warn)]'
                  : 'text-[var(--ae-status-live)]',
              )}
            >
              {isOverAllocated ? (
                <AlertCircle size={12} strokeWidth={1.5} aria-hidden="true" />
              ) : (
                <CheckCircle2 size={12} strokeWidth={1.5} aria-hidden="true" />
              )}
              {renderLabelValue(available)} available
            </span>
          ) : (
            <span>{renderLabelValue(safeMax)} max</span>
          )}
          <span>{renderLabelValue(safeMax)}</span>
        </div>
      ) : null}

      {presets && presets.length > 0 ? (
        <div className="flex flex-wrap gap-1.5">
          {presets.map((preset) => {
            const isSelected = value === preset.value
            return (
              <button
                key={preset.value}
                type="button"
                onClick={() => onChange(preset.value)}
                disabled={disabled}
                className={cn(
                  'rounded-[var(--ae-radius-sm)] border px-2 py-1 text-[0.75rem] font-medium leading-none tabular-nums',
                  'transition-[color,background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  'disabled:pointer-events-none disabled:opacity-45',
                  isSelected
                    ? 'border-[var(--ae-action-primary-bg)] bg-[var(--ae-action-primary-bg)] text-[var(--ae-action-primary-fg)]'
                    : 'border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                {preset.label}
              </button>
            )
          })}
        </div>
      ) : null}

      {description && !error ? (
        <p className="text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">{description}</p>
      ) : null}

      {error ? (
        <p
          role="alert"
          className="inline-flex items-center gap-1 text-[0.75rem] font-medium leading-4 text-[var(--ae-status-fault)]"
        >
          <AlertCircle size={12} strokeWidth={1.5} aria-hidden="true" />
          {error}
        </p>
      ) : null}
    </div>
  )
}
