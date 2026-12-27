'use client'

import * as React from 'react'
import { cn } from '@/lib/utils'
import { ActionButton } from '../primitives/action-button'
import { PlayerHead } from '../primitives/player-head'
import { InlineNotice } from '../feedback/inline-notice'

export type ConsoleLogLevel = 'info' | 'warn' | 'error' | 'ok' | 'default'
export type ConsoleConnectionState = 'connected' | 'reconnecting' | 'disconnected' | 'error'
export type ConsoleThemeMode = 'auto' | 'dark'

export interface ConsoleLogLine {
  id: string
  timestamp?: string
  level?: ConsoleLogLevel
  message: string
  playerUuid?: string | null
  playerName?: string
}

export interface ConsoleViewportProps extends React.HTMLAttributes<HTMLDivElement> {
  lines: readonly ConsoleLogLine[]
  consoleTheme?: ConsoleThemeMode
  showTimestamps?: boolean
  wrapLines?: boolean
  autoScroll?: boolean
  connectionState?: ConsoleConnectionState
  connectionMessage?: string
  onReconnect?: () => void
  emptyMessage?: string
  toolbar?: React.ReactNode
  presenceStrip?: React.ReactNode
  prompt?: React.ReactNode
}

const LEVEL_LABEL: Record<ConsoleLogLevel, string> = {
  info: 'INFO',
  warn: 'WARN',
  error: 'ERR',
  ok: 'OK',
  default: '',
}

const LEVEL_COLOR: Record<ConsoleLogLevel, string> = {
  info: 'text-[var(--ae-console-info)]',
  warn: 'text-[var(--ae-console-warn)]',
  error: 'text-[var(--ae-console-err)]',
  ok: 'text-[var(--ae-console-ok)]',
  default: 'text-[var(--ae-console-text)]',
}

const ConsoleViewportRow = React.memo(function ConsoleViewportRow({
  line,
  showTimestamps,
  wrapLines,
}: {
  line: ConsoleLogLine
  showTimestamps: boolean
  wrapLines: boolean
}) {
  const level = line.level ?? 'default'
  const levelLabel = LEVEL_LABEL[level]
  return (
    <li
      className={cn(
        'flex items-start gap-2.5',
        wrapLines ? 'whitespace-pre-wrap break-words' : 'whitespace-pre',
      )}
    >
      {showTimestamps && line.timestamp ? (
        <span className="shrink-0 select-none text-[var(--ae-console-ts)]">{line.timestamp}</span>
      ) : null}

      {levelLabel ? (
        <span className={cn('w-10 shrink-0 font-medium select-none', LEVEL_COLOR[level])}>
          {levelLabel}
        </span>
      ) : null}

      <span className="inline-flex min-w-0 flex-1 items-center gap-1.5 text-[var(--ae-console-text)]">
        {line.playerName ? (
          <PlayerHead
            uuid={line.playerUuid}
            username={line.playerName}
            size="xs"
            className="shrink-0"
          />
        ) : null}
        <span className="min-w-0">{line.message}</span>
      </span>
    </li>
  )
})

/**
 * Live Console Instrument viewport.
 * Uses Chalk Slate in Light Mode and Obsidian (#0D0E12) in Dark Mode, with optional
 * `consoleTheme="dark"` override (`data-console-theme="dark"`).
 * Never shows a redundant "Live" pill; surfaces an InlineNotice ONLY when degraded/offline.
 */
export function ConsoleViewport({
  lines,
  consoleTheme = 'auto',
  showTimestamps = true,
  wrapLines = false,
  autoScroll = true,
  connectionState = 'connected',
  connectionMessage,
  onReconnect,
  emptyMessage = 'Waiting for server output',
  toolbar,
  presenceStrip,
  prompt,
  className,
  ...props
}: ConsoleViewportProps) {
  const scrollRef = React.useRef<HTMLDivElement>(null)
  const lastLineId = lines.length > 0 ? lines[lines.length - 1]?.id : null

  React.useEffect(() => {
    if (!autoScroll || !scrollRef.current) return
    scrollRef.current.scrollTop = scrollRef.current.scrollHeight
  }, [lines, lines.length, lastLineId, autoScroll])

  const isDegraded = connectionState !== 'connected'
  const noticeTone = connectionState === 'error' ? 'fault' : 'warn'
  const defaultNoticeTitle =
    connectionState === 'reconnecting'
      ? 'Reconnecting console stream'
      : connectionState === 'error'
        ? 'Console stream error'
        : 'Console stream disconnected'

  return (
    <section
      aria-label="Live server console"
      data-slot="console-viewport"
      data-console-theme={consoleTheme === 'dark' ? 'dark' : undefined}
      className={cn(
        'flex flex-col overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-console)]',
        className,
      )}
      {...props}
    >
      {toolbar}
      {presenceStrip}

      {isDegraded ? (
        <div className="border-b border-[var(--ae-console-border)] bg-[var(--ae-bg-console-header)] px-3 py-2">
          <InlineNotice
            tone={noticeTone}
            title={connectionMessage || defaultNoticeTitle}
            action={
              onReconnect ? (
                <ActionButton variant="secondary" size="sm" onClick={onReconnect}>
                  Retry
                </ActionButton>
              ) : undefined
            }
          />
        </div>
      ) : null}

      <div
        ref={scrollRef}
        role="log"
        aria-live="polite"
        aria-relevant="additions"
        className={cn(
          'ae-console-well min-h-[280px] flex-1 overflow-y-auto px-4 py-3',
          wrapLines ? 'overflow-x-hidden' : 'overflow-x-auto',
        )}
      >
        {lines.length === 0 ? (
          <p className="py-6 text-[var(--ae-console-ts)]">{emptyMessage}</p>
        ) : (
          <ol className="space-y-0.5">
            {lines.map((line) => (
              <ConsoleViewportRow
                key={line.id}
                line={line}
                showTimestamps={showTimestamps}
                wrapLines={wrapLines}
              />
            ))}
          </ol>
        )}
      </div>

      {prompt}
    </section>
  )
}
