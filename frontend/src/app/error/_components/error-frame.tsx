'use client'

import * as React from 'react'
import type { LucideIcon } from 'lucide-react'
import { Tag } from '@/ui'
import { AppLoader } from '@/components/app-loader'
import { cn } from '@/lib/utils'

export type ErrorFrameTone = 'neutral' | 'warn' | 'fault' | 'active'

export interface ErrorDetailItem {
  label: string
  value: React.ReactNode
  mono?: boolean
}

export interface ErrorFrameProps {
  code?: string
  icon: LucideIcon
  tone?: ErrorFrameTone
  title: string
  description: string
  details?: ErrorDetailItem[]
  note?: string
  primaryAction: React.ReactNode
  secondaryActions?: React.ReactNode
  standalone?: boolean
  className?: string
}

const ICON_TONE_CLASS: Record<ErrorFrameTone, string> = {
  neutral: 'bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]',
  warn: 'bg-[var(--ae-status-warn-soft)] text-[var(--ae-status-warn)]',
  fault: 'bg-[var(--ae-status-fault-soft)] text-[var(--ae-status-fault)]',
  active: 'bg-[var(--ae-status-active-soft)] text-[var(--ae-status-active)]',
}

export function ErrorLoadingCanvas() {
  return (
    <div className="flex min-h-screen items-center justify-center bg-[var(--ae-bg-canvas)]">
      <AppLoader size="lg" />
    </div>
  )
}

export function ErrorFrame({
  code,
  icon: Icon,
  tone = 'neutral',
  title,
  description,
  details,
  note,
  primaryAction,
  secondaryActions,
  standalone = true,
  className,
}: ErrorFrameProps) {
  const card = (
    <section
      aria-labelledby="error-frame-title"
      className={cn(
        'w-full max-w-md rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-6 text-center',
        className,
      )}
    >
      <div className="flex flex-col items-center gap-3">
        <div
          className={cn(
            'flex h-11 w-11 items-center justify-center rounded-[var(--ae-radius-sm)]',
            ICON_TONE_CLASS[tone],
          )}
        >
          <Icon size={20} strokeWidth={1.5} aria-hidden="true" />
        </div>

        {code ? <Tag tone="mono">{code}</Tag> : null}

        <div className="space-y-1.5">
          <h1
            id="error-frame-title"
            className="text-[1.25rem] font-medium leading-7 tracking-[-0.015em] text-[var(--ae-text-primary)]"
          >
            {title}
          </h1>
          <p className="text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">{description}</p>
        </div>
      </div>

      {details && details.length > 0 ? (
        <dl className="mt-5 space-y-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-3 text-left">
          {details.map((item) => (
            <div key={item.label} className="flex items-baseline justify-between gap-3 text-[0.8125rem]">
              <dt className="shrink-0 text-[var(--ae-text-muted)]">{item.label}</dt>
              <dd
                className={cn(
                  'min-w-0 break-all text-right text-[var(--ae-text-primary)]',
                  item.mono && 'font-mono text-[0.75rem] tabular-nums',
                )}
              >
                {item.value}
              </dd>
            </div>
          ))}
        </dl>
      ) : null}

      {note ? (
        <p className="mt-4 text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">{note}</p>
      ) : null}

      <div className="mt-6 flex flex-col gap-2">
        <div className="w-full">{primaryAction}</div>
        {secondaryActions ? (
          <div className="flex items-center justify-center gap-2">{secondaryActions}</div>
        ) : null}
      </div>
    </section>
  )

  if (!standalone) {
    return card
  }

  return (
    <main className="flex min-h-screen items-center justify-center bg-[var(--ae-bg-canvas)] p-4">
      {card}
    </main>
  )
}
