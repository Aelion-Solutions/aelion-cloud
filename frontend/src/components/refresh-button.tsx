'use client'

import { useCallback, useEffect, useRef, useState, type ComponentProps, type MouseEvent } from 'react'
import { RefreshCw } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

const MIN_SPIN_MS = 650

interface RefreshButtonProps extends Omit<ComponentProps<typeof Button>, 'onClick' | 'children'> {
  onRefresh: () => void | Promise<unknown>
  /** Optional external loading signal (e.g. parent mutation) */
  isRefreshing?: boolean
  iconOnly?: boolean
  label?: string
  onClick?: ComponentProps<typeof Button>['onClick']
}

export function RefreshButton({
  onRefresh,
  isRefreshing = false,
  iconOnly = false,
  label = 'Refresh',
  className,
  variant = 'outline',
  size,
  disabled,
  onClick,
  ...props
}: RefreshButtonProps) {
  const [localSpinning, setLocalSpinning] = useState(false)
  const spinTimeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  const spinning = isRefreshing || localSpinning

  useEffect(() => {
    return () => {
      if (spinTimeoutRef.current) {
        clearTimeout(spinTimeoutRef.current)
      }
    }
  }, [])

  const handleClick = useCallback(async (event: MouseEvent<HTMLButtonElement>) => {
    onClick?.(event)
    if (event.defaultPrevented || spinning) return

    const startedAt = Date.now()
    setLocalSpinning(true)

    try {
      await onRefresh()
    } finally {
      const remaining = Math.max(0, MIN_SPIN_MS - (Date.now() - startedAt))
      if (remaining === 0) {
        setLocalSpinning(false)
      } else {
        spinTimeoutRef.current = setTimeout(() => setLocalSpinning(false), remaining)
      }
    }
  }, [onClick, onRefresh, spinning])

  const button = (
    <Button
      type="button"
      variant={variant}
      size={iconOnly ? 'icon' : size}
      disabled={disabled ?? spinning}
      aria-label={iconOnly ? label : undefined}
      aria-busy={spinning}
      className={className}
      {...props}
      onClick={handleClick}
    >
      <RefreshCw
        className={cn(
          'h-4 w-4',
          !iconOnly && 'mr-2',
          spinning && 'animate-spin',
        )}
      />
      {!iconOnly && label}
    </Button>
  )

  if (!iconOnly) return button

  return (
    <Tooltip>
      <TooltipTrigger asChild>{button}</TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  )
}

export function refreshIconClass(isRefreshing: boolean, className?: string) {
  return cn('h-4 w-4', isRefreshing && 'animate-spin', className)
}
