"use client"

import * as React from "react"
import * as ProgressPrimitive from "@radix-ui/react-progress"

import { cn } from "@/lib/utils"

export interface ProgressProps extends React.ComponentProps<typeof ProgressPrimitive.Root> {
  variant?: 'default' | 'gradient' | 'glow'
}

function Progress({
  className,
  value,
  variant = 'default',
  ...props
}: ProgressProps) {
  return (
    <ProgressPrimitive.Root
      data-slot="progress"
      className={cn(
        "relative h-2 w-full overflow-hidden rounded-full",
        variant === 'glow' && "shadow-[0_0_10px_color-mix(in_oklab,var(--primary)_30%,transparent)]",
        variant === 'default' ? "bg-primary/20" : "bg-muted",
        className
      )}
      {...props}
    >
      <ProgressPrimitive.Indicator
        data-slot="progress-indicator"
        className={cn(
          "h-full w-full flex-1 transition-all duration-500 ease-out",
          variant === 'default' && "bg-primary",
          variant === 'gradient' && "bg-linear-to-r from-primary via-accent to-primary",
          variant === 'glow' && "bg-linear-to-r from-primary via-accent to-primary shadow-[0_0_12px_color-mix(in_oklab,var(--primary)_45%,transparent)]"
        )}
        style={{ transform: `translateX(-${100 - (value || 0)}%)` }}
      />
    </ProgressPrimitive.Root>
  )
}

export { Progress }
