'use client'

import * as React from 'react'
import { useCallback, useEffect, useRef, useState, type MouseEvent } from 'react'
import { RefreshCw } from 'lucide-react'
import {
  ActionButton,
  Tooltip,
  TooltipContent,
  TooltipTrigger,
  type ActionButtonProps,
} from '@/ui'
import { cn } from '@/lib/utils'

const MIN_SPIN_MS = 650

export interface RefreshButtonProps extends Omit<ActionButtonProps, 'onClick' | 'children'> {
  onRefresh: () => void | Promise<unknown>
  /** Optional external loading signal (e.g. parent mutation) */
  isRefreshing?: boolean
  iconOnly?: boolean
  label?: string
  onClick?: ActionButtonProps['onClick']
}

export const RefreshButton = React.forwardRef<HTMLButtonElement, RefreshButtonProps>(
  function RefreshButton(
    {
      onRefresh,
      isRefreshing = false,
      iconOnly = false,
      label = 'Refresh',
      className,
      variant = 'outline',
      size = 'md',
      disabled,
      onClick,
      ...props
    },
    ref,
  ) {
    const [localSpinning, setLocalSpinning] = useState(false)
    const spinTimeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null)
    const mountedRef = useRef(false)

    const spinning = isRefreshing || localSpinning

    useEffect(() => {
      mountedRef.current = true
      return () => {
        mountedRef.current = false
        if (spinTimeoutRef.current) {
          clearTimeout(spinTimeoutRef.current)
        }
      }
    }, [])

    const handleClick = useCallback(
      async (event: MouseEvent<HTMLButtonElement>) => {
        onClick?.(event)
        if (event.defaultPrevented || spinning) return

        const startedAt = Date.now()
        setLocalSpinning(true)

        try {
          await onRefresh()
        } finally {
          const remaining = Math.max(0, MIN_SPIN_MS - (Date.now() - startedAt))
          // The page may be closed by now, and no timer may outlive the button.
          if (mountedRef.current) {
            spinTimeoutRef.current = setTimeout(() => setLocalSpinning(false), remaining)
          }
        }
      },
      [onClick, onRefresh, spinning],
    )

    const button = (
      <ActionButton
        ref={ref}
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
          size={16}
          strokeWidth={1.5}
          aria-hidden="true"
          className={cn('shrink-0', spinning && 'animate-spin')}
        />
        {!iconOnly ? <span>{label}</span> : null}
      </ActionButton>
    )

    if (!iconOnly) return button

    return (
      <Tooltip>
        <TooltipTrigger asChild>{button}</TooltipTrigger>
        <TooltipContent>{label}</TooltipContent>
      </Tooltip>
    )
  },
)
