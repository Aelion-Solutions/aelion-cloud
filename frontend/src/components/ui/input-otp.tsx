"use client"

import * as React from "react"
import { OTPInput, OTPInputContext } from "input-otp"
import { MinusIcon } from "lucide-react"

import { cn } from "@/lib/utils"

function InputOTP({
  className,
  containerClassName,
  ...props
}: React.ComponentProps<typeof OTPInput>) {
  return (
    <OTPInput
      data-slot="input-otp"
      containerClassName={cn(
        "flex max-w-full items-center justify-center gap-1.5 has-[:disabled]:opacity-50 sm:gap-2",
        containerClassName
      )}
      className={cn("disabled:cursor-not-allowed", className)}
      {...props}
    />
  )
}

function InputOTPGroup({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="input-otp-group"
      className={cn("flex items-center gap-1.5 sm:gap-2", className)}
      {...props}
    />
  )
}

function InputOTPSlot({
  index,
  className,
  ...props
}: React.ComponentProps<"div"> & {
  index: number
}) {
  const otpContext = React.useContext(OTPInputContext)
  const slot = otpContext.slots[index]

  return (
    <div
      data-slot="input-otp-slot"
      data-active={slot.isActive}
      className={cn(
        "relative flex h-10 w-9 items-center justify-center rounded-lg border border-border bg-card text-base font-mono shadow-xs transition-all sm:h-12 sm:w-11 sm:text-lg",
        "data-[active=true]:border-primary data-[active=true]:ring-4 data-[active=true]:ring-primary/15",
        className
      )}
      {...props}
    >
      <span className="text-foreground">{slot.char ?? ""}</span>
      {slot.hasFakeCaret ? (
        <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
          <div className="h-5 w-px bg-foreground motion-safe:animate-pulse" />
        </div>
      ) : null}
    </div>
  )
}

function InputOTPSeparator({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="input-otp-separator"
      className={cn("text-muted-foreground", className)}
      role="separator"
      {...props}
    >
      <MinusIcon className="h-3.5 w-3.5 sm:h-4 sm:w-4" />
    </div>
  )
}

export { InputOTP, InputOTPGroup, InputOTPSeparator, InputOTPSlot }