'use client'

import * as React from 'react'
import { cn } from '@/lib/utils'
import { StatusMark, type StatusTone } from '../primitives/status-mark'

export type InlineNoticeTone = Extract<StatusTone, 'warn' | 'fault' | 'active'>

export interface InlineNoticeProps extends Omit<React.HTMLAttributes<HTMLDivElement>, 'title'> {
  tone: InlineNoticeTone
  title: React.ReactNode
  description?: React.ReactNode
  action?: React.ReactNode
}

const TONE_CONTAINER: Record<InlineNoticeTone, string> = {
  warn: 'bg-[var(--ae-status-warn-soft)] text-[var(--ae-status-warn-soft-fg)] border-[var(--ae-status-warn)]',
  fault: 'bg-[var(--ae-status-fault-soft)] text-[var(--ae-status-fault-soft-fg)] border-[var(--ae-status-fault)]',
  active: 'bg-[var(--ae-status-active-soft)] text-[var(--ae-status-active-soft-fg)] border-[var(--ae-status-active)]',
}

/**
 * Inline operational notice surfaced strictly for degraded, reconnecting, or circuit-open states.
 * Never rendered for nominal/healthy states.
 */
export function InlineNotice({
  tone,
  title,
  description,
  action,
  className,
  ...props
}: InlineNoticeProps) {
  return (
    <div
      role={tone === 'fault' ? 'alert' : 'status'}
      data-slot="inline-notice"
      data-tone={tone}
      className={cn(
        'flex flex-wrap items-center justify-between gap-3 rounded-[var(--ae-radius-sm)] border px-3 py-2 text-[0.8125rem]',
        TONE_CONTAINER[tone],
        className,
      )}
      {...props}
    >
      <div className="flex min-w-0 items-start gap-2">
        <span className="pt-0.5 shrink-0">
          <StatusMark tone={tone} />
        </span>
        <div className="min-w-0">
          <p className="font-medium leading-5">{title}</p>
          {description ? (
            <p className="mt-0.5 text-[0.75rem] leading-4 opacity-90">{description}</p>
          ) : null}
        </div>
      </div>
      {action ? <div className="shrink-0">{action}</div> : null}
    </div>
  )
}
