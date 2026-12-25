'use client'

import * as React from 'react'
import { Slider } from '@/components/ui/slider'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { cn } from '@/lib/utils'
import { AlertCircle, CheckCircle2 } from 'lucide-react'
import { formatMemory } from '@aelion/shared'

interface ResourceSliderProps {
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
  presets?: { label: string; value: number }[]
  className?: string
}

export function ResourceSlider({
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
  const safeMax = Math.max(min, max)
  const [inputValue, setInputValue] = React.useState(String(value))
  const [isFocused, setIsFocused] = React.useState(false)

  React.useEffect(() => {
    if (!isFocused) {
      setInputValue(String(value))
    }
  }, [value, isFocused])

  const handleSliderChange = (values: number[]) => {
    const newValue = values[0]
    onChange(newValue)
    setInputValue(String(newValue))
  }

  const handleInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setInputValue(e.target.value)
  }

  const handleInputBlur = () => {
    setIsFocused(false)
    let newValue = step < 1 ? Number.parseFloat(inputValue) : Number.parseInt(inputValue, 10)

    if (Number.isNaN(newValue)) {
      newValue = value
    } else {
      newValue = Math.max(min, Math.min(safeMax, newValue))
    }

    onChange(newValue)
    setInputValue(String(newValue))
  }

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') {
      handleInputBlur()
    }
  }

  const isOverAllocated = showAvailable && available !== undefined && value > available
  const availableOffsetPercent =
    available !== undefined && safeMax > min
      ? Math.max(0, Math.min(100, ((available - min) / (safeMax - min)) * 100))
      : 0

  return (
    <div className={cn('space-y-3', className)}>
      <div className="flex items-center justify-between">
        <Label className="text-sm font-medium">{label}</Label>
        <div className="flex items-center gap-2">
          <Input
            type="number"
            aria-label={label}
            value={inputValue}
            onChange={handleInputChange}
            onFocus={() => setIsFocused(true)}
            onBlur={handleInputBlur}
            onKeyDown={handleKeyDown}
            min={min}
            max={safeMax}
            step={step}
            disabled={disabled}
            className={cn(
              'w-24 h-8 text-right text-sm',
              error && 'border-destructive',
              isOverAllocated && 'border-warning'
            )}
          />
          {unit && <span className="text-sm text-muted-foreground w-8">{unit}</span>}
        </div>
      </div>

      <div className="relative">
        <Slider
          value={[value]}
          onValueChange={handleSliderChange}
          min={min}
          max={safeMax}
          step={step}
          disabled={disabled}
          className={cn(
            'w-full',
            isOverAllocated && '**:data-[slot=slider-range]:bg-warning'
          )}
        />

        {showAvailable && available !== undefined && (
          <div
            className="absolute top-1/2 -translate-y-1/2 w-0.5 h-4 bg-success/70 pointer-events-none"
            style={{ left: `${availableOffsetPercent}%` }}
            title={`Available: ${formatValue ? formatValue(available) : available}${unit}`}
          />
        )}
      </div>

      {showBounds && (
        <div className="flex items-center justify-between text-xs text-muted-foreground">
          <span>{formatValue ? formatValue(min) : `${min}${unit}`}</span>
          {showAvailable && available !== undefined ? (
            <span className={cn(
              'flex items-center gap-1',
              isOverAllocated ? 'text-warning' : 'text-success'
            )}>
              {isOverAllocated ? (
                <AlertCircle className="h-3 w-3" />
              ) : (
                <CheckCircle2 className="h-3 w-3" />
              )}
              {formatValue ? formatValue(available) : `${available}${unit}`} available
            </span>
          ) : (
            <span className="text-muted-foreground/60">
              {formatValue ? formatValue(safeMax) : `${safeMax}${unit}`} max
            </span>
          )}
          <span>{formatValue ? formatValue(safeMax) : `${safeMax}${unit}`}</span>
        </div>
      )}

      {presets && presets.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {presets.map((preset) => (
            <button
              key={preset.value}
              type="button"
              onClick={() => onChange(preset.value)}
              disabled={disabled}
              className={cn(
                'px-2 py-0.5 text-xs rounded-md border transition-colors',
                value === preset.value
                  ? 'bg-primary text-primary-foreground border-primary'
                  : 'bg-muted/50 hover:bg-muted border-transparent'
              )}
            >
              {preset.label}
            </button>
          ))}
        </div>
      )}

      {description && !error && (
        <p className="text-xs text-muted-foreground">{description}</p>
      )}

      {error && (
        <p className="text-xs text-destructive flex items-center gap-1">
          <AlertCircle className="h-3 w-3" />
          {error}
        </p>
      )}
    </div>
  )
}

export const memoryPresets = [
  { label: '512 MB', value: 512 },
  { label: '1 GB', value: 1024 },
  { label: '2 GB', value: 2048 },
  { label: '4 GB', value: 4096 },
  { label: '8 GB', value: 8192 },
  { label: '16 GB', value: 16384 },
]

export const playerPresets = [
  { label: '10', value: 10 },
  { label: '20', value: 20 },
  { label: '50', value: 50 },
  { label: '100', value: 100 },
  { label: '200', value: 200 },
]

export { formatMemory }
