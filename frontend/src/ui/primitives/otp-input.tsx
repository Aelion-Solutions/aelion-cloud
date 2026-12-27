'use client'

import * as React from 'react'
import { OTPInput, OTPInputContext } from 'input-otp'
import { Minus } from 'lucide-react'
import { cn } from '@/lib/utils'

export function InputOTP({
  className,
  containerClassName,
  ...props
}: React.ComponentProps<typeof OTPInput>) {
  return (
    <OTPInput
      data-slot="input-otp"
      containerClassName={cn(
        'flex max-w-full items-center justify-center gap-1.5 has-[:disabled]:opacity-50 sm:gap-2',
        containerClassName,
      )}
      className={cn('disabled:cursor-not-allowed', className)}
      {...props}
    />
  )
}

export function InputOTPGroup({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="input-otp-group"
      className={cn('flex items-center gap-1.5 sm:gap-2', className)}
      {...props}
    />
  )
}

export function InputOTPSlot({
  index,
  className,
  ...props
}: React.ComponentProps<'div'> & {
  index: number
}) {
  const otpContext = React.useContext(OTPInputContext)
  const slot = otpContext.slots[index]

  return (
    <div
      data-slot="input-otp-slot"
      data-active={slot?.isActive}
      className={cn(
        'relative flex h-10 w-9 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] font-mono text-base text-[var(--ae-text-primary)]',
        'transition-[border-color,box-shadow] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] sm:h-12 sm:w-11 sm:text-lg',
        'data-[active=true]:border-[var(--ae-accent)] data-[active=true]:ring-2 data-[active=true]:ring-[var(--ae-accent)]/25',
        className,
      )}
      {...props}
    >
      <span className="text-[var(--ae-text-primary)]">{slot?.char ?? ''}</span>
      {slot?.hasFakeCaret ? (
        <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
          <div className="h-5 w-px bg-[var(--ae-text-primary)] motion-safe:animate-pulse" />
        </div>
      ) : null}
    </div>
  )
}

export function InputOTPSeparator({ className, ...props }: React.ComponentProps<'div'>) {
  return (
    <div
      data-slot="input-otp-separator"
      className={cn('text-[var(--ae-text-muted)]', className)}
      role="separator"
      {...props}
    >
      <Minus size={14} strokeWidth={1.5} aria-hidden="true" />
    </div>
  )
}
