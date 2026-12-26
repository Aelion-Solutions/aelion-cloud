'use client'

import * as React from 'react'
import Link from 'next/link'
import { Check, Copy } from 'lucide-react'
import { cn } from '@/lib/utils'

export interface KeyValueRowProps extends React.HTMLAttributes<HTMLDivElement> {
  label: string
  value: React.ReactNode
  mono?: boolean
  href?: string
  copyValue?: string
}

/**
 * Structured key/value metadata row with optional link and copy-to-clipboard button.
 */
export function KeyValueRow({
  label,
  value,
  mono = false,
  href,
  copyValue,
  className,
  ...props
}: KeyValueRowProps) {
  const [copied, setCopied] = React.useState(false)

  const handleCopy = async () => {
    if (!copyValue || typeof navigator === 'undefined' || !navigator.clipboard) return
    try {
      await navigator.clipboard.writeText(copyValue)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      // Clipboard unavailable in restricted contexts
    }
  }

  const valueNode = href ? (
    <Link
      href={href}
      className="font-medium text-[var(--ae-accent)] hover:underline underline-offset-2"
    >
      {value}
    </Link>
  ) : (
    value
  )

  return (
    <div
      data-slot="key-value-row"
      className={cn(
        'flex items-center justify-between gap-4 border-b border-[var(--ae-border-subtle)] py-2.5 last:border-b-0',
        className,
      )}
      {...props}
    >
      <span className="shrink-0 text-[0.8125rem] text-[var(--ae-text-muted)]">{label}</span>
      <div className="flex min-w-0 items-center gap-1.5 text-right">
        <span
          className={cn(
            'truncate text-[0.8125rem] font-medium text-[var(--ae-text-primary)]',
            mono ? 'font-mono tabular-nums' : undefined,
          )}
        >
          {valueNode}
        </span>
        {copyValue ? (
          <button
            type="button"
            onClick={() => void handleCopy()}
            aria-label={`Copy ${label}`}
            className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-[var(--ae-radius-xs)] text-[var(--ae-text-muted)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]"
          >
            {copied ? (
              <Check size={13} strokeWidth={1.5} aria-hidden="true" />
            ) : (
              <Copy size={13} strokeWidth={1.5} aria-hidden="true" />
            )}
          </button>
        ) : null}
      </div>
    </div>
  )
}
