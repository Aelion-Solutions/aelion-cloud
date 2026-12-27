'use client'

import {
  memo,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type FormEvent,
  type KeyboardEvent,
  type ReactNode,
} from 'react'
import { useQuery } from '@tanstack/react-query'
import { ServerStatus, type ApiResponse } from '@aelion/shared'
import { api } from '@/lib/api'
import { formatTime } from '@/lib/format-date'
import { useT, type MessageKey } from '@/lib/i18n'
import { classifyLogLines, type ConsoleMessage, type StreamConnectionStatus } from '@/lib/rpc'
import { getAnsiSegmentClassName, parseAnsiSegments, stripAnsi } from '@/lib/ansi'
import { cn } from '@/lib/utils'
import type { LivePlayersResponse } from '@/types/api-responses'
import {
  ActionButton,
  ConsolePresenceStrip,
  Divider,
  InlineNotice,
  PlayerHead,
  SwitchControl,
  type ConsolePresencePlayer,
} from '@/ui'
import { toast } from 'sonner'
import {
  AlertTriangle,
  ArrowDown,
  Check,
  Copy,
  Download,
  Eraser,
  Megaphone,
  MoreHorizontal,
  RefreshCw,
  Search,
  X,
} from 'lucide-react'
import {
  buildConsolePlayerMap,
  parseConsolePlayerMention,
  type ConsolePlayerLookupEntry,
} from '../_lib/console-player-parser'
import { ServerBroadcastDialog } from './server-broadcast-dialog'

type LogLevelFilter = 'all' | 'info' | 'warn' | 'error'

const SCROLL_BOTTOM_THRESHOLD_PX = 24

const LOG_LEVEL_OPTIONS: ReadonlyArray<{ value: LogLevelFilter; labelKey: MessageKey }> = [
  { value: 'all', labelKey: 'console.level.all' },
  { value: 'info', labelKey: 'console.level.info' },
  { value: 'warn', labelKey: 'console.level.warn' },
  { value: 'error', labelKey: 'console.level.error' },
]

const CONSOLE_QUICK_COMMANDS: ReadonlyArray<string> = [
  'tps',
  'list',
  'save-all',
  'whitelist list',
]

interface AutoScrollState {
  enabled: boolean
  onChange: (value: boolean) => void
}

interface ConsoleTabProps {
  serverId?: string
  serverName?: string
  serverStatus: ServerStatus
  messages: ConsoleMessage[]
  command: string
  onCommandChange: (value: string) => void
  onCommandKeyDown?: (e: KeyboardEvent<HTMLInputElement>) => void
  onQuickCommand?: (cmd: string) => void | Promise<void>
  onSubmit: (e: FormEvent) => void
  onClear: () => void
  autoScroll: AutoScrollState
  streamStatus?: StreamConnectionStatus
  streamError?: string | null
  onReconnect?: () => void
}

function getBaseLineColorClass(type: ConsoleMessage['type']): string {
  switch (type) {
    case 'error':
      return 'text-[var(--ae-console-err)]'
    case 'warn':
      return 'text-[var(--ae-console-warn)]'
    case 'command':
      return 'text-[var(--ae-console-info)]'
    case 'system':
      return 'text-[var(--ae-console-ok)]'
    default:
      return 'text-[var(--ae-console-text)]'
  }
}

function getLevelBadgeInfo(
  type: ConsoleMessage['type'],
): { label: string; colorClass: string } {
  switch (type) {
    case 'error':
      return { label: 'ERR', colorClass: 'text-[var(--ae-console-err)]' }
    case 'warn':
      return { label: 'WARN', colorClass: 'text-[var(--ae-console-warn)]' }
    case 'system':
      return { label: 'OK', colorClass: 'text-[var(--ae-console-ok)]' }
    case 'command':
      return { label: 'CMD', colorClass: 'text-[var(--ae-console-info)]' }
    default:
      return { label: 'INFO', colorClass: 'text-[var(--ae-console-info)]' }
  }
}

function matchesLevelFilter(effectiveType: ConsoleMessage['type'], filter: LogLevelFilter): boolean {
  if (filter === 'all') return true
  if (filter === 'warn') return effectiveType === 'warn'
  if (filter === 'error') return effectiveType === 'error'
  return effectiveType === 'info' || effectiveType === 'system' || effectiveType === 'command'
}

function formatMessagesForExport(messages: ConsoleMessage[], includeTimestamps: boolean): string {
  return messages
    .map((msg) => {
      const plain = stripAnsi(msg.content)
      if (!includeTimestamps) return plain
      return `[${formatTime(msg.timestamp, { includeSeconds: true })}] ${plain}`
    })
    .join('\n')
}

/**
 * Linear O(n) safe filename sanitizer (no regex backtracking).
 */
export function buildConsoleLogFilename(serverName?: string): string {
  if (!serverName) {
    const stamp = new Date().toISOString().replaceAll(':', '-').slice(0, 19)
    return `console-${stamp}.log`
  }

  let out = ''
  let lastWasDash = false
  for (let i = 0; i < serverName.length; i++) {
    const ch = serverName[i]
    const code = ch.charCodeAt(0)
    const isAlphaNum =
      (code >= 48 && code <= 57) ||
      (code >= 65 && code <= 90) ||
      (code >= 97 && code <= 122) ||
      ch === '_' ||
      ch === '.'
    if (isAlphaNum) {
      out += ch
      lastWasDash = false
    } else if (!lastWasDash && out.length > 0) {
      out += '-'
      lastWasDash = true
    }
  }

  while (out.endsWith('-')) {
    out = out.slice(0, -1)
  }

  return `${out || 'server'}-console.log`
}

interface TextRange {
  start: number
  end: number
}

/**
 * Strict O(n) linear match interval finder using String.prototype.indexOf.
 * Never uses regular expressions, preventing super-linear backtracking (S8786).
 */
export function findMatchRanges(text: string, normalizedQuery: string): TextRange[] {
  if (!normalizedQuery || !text) return []
  const lowerText = text.toLowerCase()
  const qLen = normalizedQuery.length
  const ranges: TextRange[] = []
  let cursor = 0
  while (cursor < lowerText.length) {
    const idx = lowerText.indexOf(normalizedQuery, cursor)
    if (idx === -1) break
    ranges.push({ start: idx, end: idx + qLen })
    cursor = idx + qLen
  }
  return ranges
}

function renderSegmentWithHighlights(
  text: string,
  segmentStart: number,
  ranges: TextRange[],
  segmentIndex: number,
): ReactNode {
  if (ranges.length === 0) return text
  const segmentEnd = segmentStart + text.length
  const nodes: ReactNode[] = []
  let localCursor = 0

  for (let r = 0; r < ranges.length; r++) {
    const range = ranges[r]
    if (range.end <= segmentStart) continue
    if (range.start >= segmentEnd) break

    const overlapStart = Math.max(range.start, segmentStart) - segmentStart
    const overlapEnd = Math.min(range.end, segmentEnd) - segmentStart

    if (overlapStart > localCursor) {
      nodes.push(text.slice(localCursor, overlapStart))
    }
    if (overlapEnd > overlapStart) {
      nodes.push(
        <mark
          key={`${segmentIndex}-m-${r}`}
          data-testid="console-search-highlight"
          className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-status-warn-soft)] px-0.5 text-[var(--ae-status-warn-soft-fg)] ring-1 ring-[var(--ae-status-warn)]"
        >
          {text.slice(overlapStart, overlapEnd)}
        </mark>,
      )
    }
    localCursor = overlapEnd
  }

  if (nodes.length === 0) return text
  if (localCursor < text.length) {
    nodes.push(text.slice(localCursor))
  }
  return nodes
}

function renderAnsiContent(
  content: string,
  normalizedQuery: string,
  playersByLowerName: ReadonlyMap<string, ConsolePlayerLookupEntry>,
): ReactNode {
  const segments = parseAnsiSegments(content)
  if (segments.length === 0) return null

  const plainText = segments.map((s) => s.text).join('')
  const matchRanges = normalizedQuery ? findMatchRanges(plainText, normalizedQuery) : []
  const playerMention = parseConsolePlayerMention(plainText, playersByLowerName)

  let offset = 0
  return segments.map((segment, index) => {
    const segStart = offset
    const segEnd = offset + segment.text.length
    offset = segEnd

    const className = getAnsiSegmentClassName(segment.style)
    const inlineStyle = segment.style.color ? { color: segment.style.color } : undefined

    // If the parsed player mention starts within this ANSI segment, split right before
    // the username so the crisp 16px PlayerHead renders inline immediately before the name.
    if (playerMention && playerMention.start >= segStart && playerMention.start < segEnd) {
      const splitAt = playerMention.start - segStart
      const before = segment.text.slice(0, splitAt)
      const after = segment.text.slice(splitAt)

      return (
        <span key={index} className={className || undefined} style={inlineStyle}>
          {before ? renderSegmentWithHighlights(before, segStart, matchRanges, index * 2) : null}
          <PlayerHead
            uuid={playerMention.uuid}
            username={playerMention.username}
            size="xs"
            className="mx-1 inline-block align-text-bottom"
          />
          {renderSegmentWithHighlights(after, segStart + splitAt, matchRanges, index * 2 + 1)}
        </span>
      )
    }

    return (
      <span key={index} className={className || undefined} style={inlineStyle}>
        {renderSegmentWithHighlights(segment.text, segStart, matchRanges, index)}
      </span>
    )
  })
}

const ConsoleMessageRow = memo(function ConsoleMessageRow({
  msg,
  effectiveLevel,
  showTimestamps,
  wrapLines,
  normalizedQuery,
  playersByLowerName,
}: {
  msg: ConsoleMessage
  effectiveLevel: ConsoleMessage['type']
  showTimestamps: boolean
  wrapLines: boolean
  normalizedQuery: string
  playersByLowerName: ReadonlyMap<string, ConsolePlayerLookupEntry>
}) {
  const badge = getLevelBadgeInfo(effectiveLevel)
  return (
    <li
      className={cn(
        `console-output ${effectiveLevel} flex items-start gap-2.5`,
        wrapLines ? 'whitespace-pre-wrap break-words' : 'whitespace-pre',
      )}
    >
      {showTimestamps && (
        <span
          data-testid="console-line-timestamp"
          className="shrink-0 select-none text-[var(--ae-console-ts)]"
        >
          {formatTime(msg.timestamp, { includeSeconds: true })}
        </span>
      )}
      <span className={cn('w-10 shrink-0 select-none font-medium', badge.colorClass)}>
        {badge.label}
      </span>
      <span className={cn('min-w-0 flex-1', getBaseLineColorClass(effectiveLevel))}>
        {renderAnsiContent(msg.content, normalizedQuery, playersByLowerName)}
      </span>
    </li>
  )
})

function ToggleChip({
  pressed,
  label,
  ariaLabel,
  onClick,
}: {
  pressed: boolean
  label: string
  ariaLabel?: string
  onClick: () => void
}) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      aria-label={ariaLabel}
      onClick={onClick}
      className={cn(
        'inline-flex h-7 items-center gap-1 rounded-[var(--ae-radius-sm)] border px-2 text-[0.75rem] font-medium whitespace-nowrap',
        'transition-[background-color,border-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
        pressed
          ? 'border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]'
          : 'border-[var(--ae-border-subtle)] bg-transparent text-[var(--ae-text-secondary)] hover:border-[var(--ae-border-control)] hover:text-[var(--ae-text-primary)]',
      )}
    >
      {pressed ? <Check size={12} strokeWidth={1.75} aria-hidden="true" /> : null}
      <span>{label}</span>
    </button>
  )
}

export function ConsoleTab({
  serverId,
  serverName,
  serverStatus,
  messages,
  command,
  onCommandChange,
  onCommandKeyDown,
  onQuickCommand,
  onSubmit,
  onClear,
  autoScroll,
  streamStatus,
  streamError,
  onReconnect,
}: ConsoleTabProps) {
  const t = useT()
  const viewportRef = useRef<HTMLDivElement>(null)
  const programmaticScrollRef = useRef(false)
  const programmaticScrollTopRef = useRef(0)
  const programmaticScrollFrameRef = useRef<number | null>(null)
  const mobileOverflowRef = useRef<HTMLDivElement>(null)
  const autoScrollEnabledRef = useRef(autoScroll.enabled)
  const onAutoScrollChangeRef = useRef(autoScroll.onChange)

  const [searchQuery, setSearchQuery] = useState('')
  const [levelFilter, setLevelFilter] = useState<LogLevelFilter>('all')
  const [wrapLines, setWrapLines] = useState(true)
  const [showTimestamps, setShowTimestamps] = useState(true)
  const [darkConsole, setDarkConsole] = useState(false)
  const [broadcastOpen, setBroadcastOpen] = useState(false)
  const [mobileOverflowOpen, setMobileOverflowOpen] = useState(false)

  useEffect(() => {
    if (!mobileOverflowOpen) return
    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
      if (event.key === 'Escape') {
        setMobileOverflowOpen(false)
      }
    }
    const handlePointerDown = (event: PointerEvent) => {
      const container = mobileOverflowRef.current
      if (container && event.target instanceof Node && !container.contains(event.target)) {
        setMobileOverflowOpen(false)
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    document.addEventListener('pointerdown', handlePointerDown)
    return () => {
      document.removeEventListener('keydown', handleKeyDown)
      document.removeEventListener('pointerdown', handlePointerDown)
    }
  }, [mobileOverflowOpen])

  useEffect(() => {
    return () => {
      if (programmaticScrollFrameRef.current !== null) {
        cancelAnimationFrame(programmaticScrollFrameRef.current)
      }
    }
  }, [])

  const canCommand = serverStatus === ServerStatus.RUNNING

  // Live online players for ConsolePresenceStrip + inline console PlayerHead UUID resolution
  const { data: livePlayersData } = useQuery<LivePlayersResponse>({
    queryKey: ['players', { serverId }],
    enabled: Boolean(serverId) && canCommand,
    refetchInterval: 10_000,
    retry: false,
    queryFn: async () => {
      try {
        const response = await api.get<ApiResponse<LivePlayersResponse>>(
          `/api/players?serverId=${encodeURIComponent(serverId!)}`,
        )
        const payload = response.data?.data
        if (payload && Array.isArray(payload.players)) {
          return payload
        }
        return { total: 0, players: [] }
      } catch {
        return { total: 0, players: [] }
      }
    },
  })

  const presencePlayers = useMemo<ConsolePresencePlayer[]>(
    () =>
      (livePlayersData?.players ?? []).map((player) => ({
        uuid: player.uuid,
        username: player.username,
      })),
    [livePlayersData?.players],
  )

  // Sticky session cache so players who disconnect keep their resolved UUID
  // in console lines even after /api/players no longer returns them.
  const [seenPlayersByServer, setSeenPlayersByServer] = useState<{
    serverId: string | undefined
    players: Map<string, ConsolePlayerLookupEntry>
  }>(() => ({ serverId, players: new Map() }))

  useEffect(() => {
    if (presencePlayers.length === 0) return
    setSeenPlayersByServer((prev) => {
      const base =
        prev.serverId === serverId
          ? prev.players
          : new Map<string, ConsolePlayerLookupEntry>()
      let changed = prev.serverId !== serverId
      const next = new Map(base)
      for (const player of presencePlayers) {
        if (!player.username) continue
        const key = player.username.toLowerCase()
        const existing = next.get(key)
        if (!existing || existing.uuid !== player.uuid || existing.username !== player.username) {
          next.set(key, { uuid: player.uuid, username: player.username })
          changed = true
        }
      }
      if (!changed) return prev
      return { serverId, players: next }
    })
  }, [serverId, presencePlayers])

  const playersByLowerName = useMemo(() => {
    const merged = new Map<string, ConsolePlayerLookupEntry>()
    if (seenPlayersByServer.serverId === serverId) {
      for (const [lower, entry] of seenPlayersByServer.players) {
        merged.set(lower, entry)
      }
    }
    for (const [lower, entry] of buildConsolePlayerMap(presencePlayers)) {
      merged.set(lower, entry)
    }
    return merged
  }, [seenPlayersByServer, serverId, presencePlayers])

  useEffect(() => {
    autoScrollEnabledRef.current = autoScroll.enabled
    onAutoScrollChangeRef.current = autoScroll.onChange
  }, [autoScroll.enabled, autoScroll.onChange])

  const normalizedQuery = searchQuery.trim().toLowerCase()
  const isFilterActive = normalizedQuery.length > 0 || levelFilter !== 'all'

  const classifiedMessages = useMemo(() => classifyLogLines(messages), [messages])

  const filteredEntries = useMemo(() => {
    if (!isFilterActive) return classifiedMessages
    return classifiedMessages.filter((entry) => {
      if (!matchesLevelFilter(entry.effectiveLevel, levelFilter)) return false
      if (!normalizedQuery) return true
      return stripAnsi(entry.message.content).toLowerCase().includes(normalizedQuery)
    })
  }, [classifiedMessages, isFilterActive, levelFilter, normalizedQuery])

  const filteredMessages = useMemo(
    () => filteredEntries.map((entry) => entry.message),
    [filteredEntries],
  )

  const errorAndWarnMessages = useMemo(
    () =>
      classifiedMessages
        .filter((entry) => entry.effectiveLevel === 'error' || entry.effectiveLevel === 'warn')
        .map((entry) => entry.message),
    [classifiedMessages],
  )

  const scrollToBottom = useCallback(() => {
    const viewport = viewportRef.current
    if (!viewport) return
    programmaticScrollRef.current = true
    viewport.scrollTop = viewport.scrollHeight
    programmaticScrollTopRef.current = viewport.scrollTop
    if (programmaticScrollFrameRef.current !== null) {
      cancelAnimationFrame(programmaticScrollFrameRef.current)
    }
    programmaticScrollFrameRef.current = requestAnimationFrame(() => {
      programmaticScrollRef.current = false
      programmaticScrollFrameRef.current = null
    })
  }, [])

  useEffect(() => {
    if (!autoScroll.enabled) return
    scrollToBottom()
  }, [filteredMessages, autoScroll.enabled, scrollToBottom])

  useEffect(() => {
    const viewport = viewportRef.current
    if (!viewport) return

    const handleScroll = () => {
      if (programmaticScrollRef.current) {
        if (Math.abs(viewport.scrollTop - programmaticScrollTopRef.current) <= 1) {
          return
        }
        programmaticScrollRef.current = false
      }
      const distanceFromBottom = viewport.scrollHeight - viewport.scrollTop - viewport.clientHeight
      const atBottom = distanceFromBottom <= SCROLL_BOTTOM_THRESHOLD_PX
      if (!atBottom && autoScrollEnabledRef.current) {
        onAutoScrollChangeRef.current(false)
      } else if (atBottom && !autoScrollEnabledRef.current) {
        onAutoScrollChangeRef.current(true)
      }
    }

    viewport.addEventListener('scroll', handleScroll, { passive: true })
    return () => {
      viewport.removeEventListener('scroll', handleScroll)
    }
  }, [])

  const handleJumpToLatest = useCallback(() => {
    autoScroll.onChange(true)
    scrollToBottom()
  }, [autoScroll, scrollToBottom])

  const handleCopyLogs = useCallback(async () => {
    if (filteredMessages.length === 0) return
    const text = formatMessagesForExport(filteredMessages, showTimestamps)
    try {
      await navigator.clipboard.writeText(text)
      toast.success(
        `Copied ${filteredMessages.length} log line${filteredMessages.length === 1 ? '' : 's'}`,
      )
    } catch {
      toast.error('Failed to copy logs to clipboard')
    }
  }, [filteredMessages, showTimestamps])

  const handleCopyErrors = useCallback(async () => {
    if (errorAndWarnMessages.length === 0) return
    const text = formatMessagesForExport(errorAndWarnMessages, showTimestamps)
    try {
      await navigator.clipboard.writeText(text)
      toast.success(
        `Copied ${errorAndWarnMessages.length} warning/error line${errorAndWarnMessages.length === 1 ? '' : 's'}`,
      )
    } catch {
      toast.error('Failed to copy errors to clipboard')
    }
  }, [errorAndWarnMessages, showTimestamps])

  const handleDownloadLogs = useCallback(() => {
    if (filteredMessages.length === 0) return
    const text = formatMessagesForExport(filteredMessages, showTimestamps)
    const blob = new Blob([text], { type: 'text/plain;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = buildConsoleLogFilename(serverName)
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(url)
  }, [filteredMessages, showTimestamps, serverName])

  const handleQuickCommandClick = useCallback(
    (quickCmd: string) => {
      if (!canCommand) return
      if (onQuickCommand) {
        void onQuickCommand(quickCmd)
      } else {
        onCommandChange(quickCmd)
      }
    },
    [canCommand, onQuickCommand, onCommandChange],
  )

  const emptyMessage = canCommand
    ? t('console.emptyRunning')
    : t('console.emptyStopped')

  const isDegradedStream = Boolean(streamStatus && streamStatus !== 'connected')
  const streamNoticeTitle =
    streamStatus === 'reconnecting'
      ? t('console.streamReconnecting')
      : t('console.streamDisconnected')

  return (
    <section
      aria-label={t('console.ariaLabel')}
      data-slot="console-viewport"
      data-console-theme={darkConsole ? 'dark' : undefined}
      className="flex flex-col overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-console)]"
    >
      {/* Single 36px ConsoleToolbar — ZERO redundant Live pill */}
      <div
        data-slot="console-toolbar"
        className="relative flex min-h-9 flex-wrap items-center justify-between gap-2 border-b border-[var(--ae-console-border)] bg-[var(--ae-bg-console-header)] px-3 py-1.5"
      >
        <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2 sm:min-w-[290px]">
          <div
            role="group"
            aria-label={t('console.levelGroupLabel')}
            className="inline-flex items-center gap-0.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-0.5"
          >
            {LOG_LEVEL_OPTIONS.map((option) => {
              const active = levelFilter === option.value
              return (
                <button
                  key={option.value}
                  type="button"
                  aria-pressed={active}
                  onClick={() => setLevelFilter(option.value)}
                  className={cn(
                    'h-6 rounded-[var(--ae-radius-xs)] px-2 text-[0.75rem] font-medium whitespace-nowrap',
                    'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                    active
                      ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                      : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                  )}
                >
                  {t(option.labelKey)}
                </button>
              )
            })}
          </div>

          <div className="relative flex min-w-[140px] max-w-[230px] flex-1 items-center">
            <Search
              size={13}
              strokeWidth={1.5}
              aria-hidden="true"
              className="pointer-events-none absolute left-2 text-[var(--ae-text-muted)]"
            />
            <input
              type="search"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder={t('console.filterPlaceholder')}
              aria-label={t('console.filterAriaLabel')}
              className="h-7 w-full rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] pl-7 pr-7 font-mono text-[0.75rem] text-[var(--ae-text-primary)] placeholder:text-[var(--ae-text-placeholder)]"
            />
            {searchQuery && (
              <ActionButton
                type="button"
                variant="ghost"
                size="sm"
                aria-label={t('console.clearSearch')}
                className="absolute right-0.5 top-1/2 h-6 w-6 -translate-y-1/2 p-0"
                onClick={() => setSearchQuery('')}
              >
                <X size={12} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
            )}
          </div>

          {isFilterActive && (
            <span
              data-testid="console-match-count"
              className="shrink-0 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]"
            >
              {t(filteredMessages.length === 1 ? 'console.matchSingle' : 'console.matchPlural', {
                matched: filteredMessages.length,
                total: messages.length,
              })}
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {serverId && (
            <>
              <ActionButton
                type="button"
                variant="secondary"
                size="sm"
                leadingIcon={<Megaphone size={13} strokeWidth={1.5} />}
                disabled={!canCommand}
                onClick={() => setBroadcastOpen(true)}
              >
                {t('console.broadcast')}
              </ActionButton>
              <Divider orientation="vertical" className="hidden h-4 md:block" />
            </>
          )}

          <div className="hidden items-center gap-1.5 md:flex">
            <ToggleChip
              pressed={showTimestamps}
              label={t('console.timestamps')}
              ariaLabel={showTimestamps ? 'Hide timestamps' : 'Show timestamps'}
              onClick={() => setShowTimestamps((prev) => !prev)}
            />
            <ToggleChip
              pressed={wrapLines}
              label={t('console.wrap')}
              ariaLabel={wrapLines ? 'Disable line wrap' : 'Enable line wrap'}
              onClick={() => setWrapLines((prev) => !prev)}
            />
            <ToggleChip
              pressed={autoScroll.enabled}
              label={autoScroll.enabled ? t('console.autoScroll') : t('console.manual')}
              onClick={() => autoScroll.onChange(!autoScroll.enabled)}
            />
          </div>

          <div className="hidden items-center gap-2 border-l border-[var(--ae-border-subtle)] pl-2 lg:flex">
            <SwitchControl
              aria-label={t('console.darkConsole')}
              checked={darkConsole}
              onCheckedChange={setDarkConsole}
            />
            <span className="whitespace-nowrap text-[0.75rem] text-[var(--ae-text-secondary)]">
              {t('console.darkConsole')}
            </span>
          </div>

          <Divider orientation="vertical" className="hidden h-4 md:block" />

          <div className="flex items-center gap-1">
            <ActionButton
              type="button"
              variant="ghost"
              size="sm"
              className="h-7 w-7 p-0"
              aria-label={t('console.copyLogs')}
              title={t('console.copyLogs')}
              onClick={() => void handleCopyLogs()}
              disabled={filteredMessages.length === 0}
            >
              <Copy size={14} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
            <ActionButton
              type="button"
              variant="ghost"
              size="sm"
              className="h-7 w-7 p-0"
              aria-label={t('console.copyErrors')}
              title={t('console.copyErrors')}
              onClick={() => void handleCopyErrors()}
              disabled={errorAndWarnMessages.length === 0}
            >
              <AlertTriangle size={14} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
            <ActionButton
              type="button"
              variant="ghost"
              size="sm"
              className="h-7 w-7 p-0"
              aria-label={t('console.downloadLogs')}
              title={t('console.downloadLogs')}
              onClick={handleDownloadLogs}
              disabled={filteredMessages.length === 0}
            >
              <Download size={14} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
            <ActionButton
              type="button"
              variant="ghost"
              size="sm"
              className="h-7 w-7 p-0"
              aria-label={t('console.clear')}
              title={t('console.clear')}
              onClick={onClear}
              disabled={messages.length === 0}
            >
              <Eraser size={14} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>

            <div ref={mobileOverflowRef} className="relative lg:hidden">
              <ActionButton
                type="button"
                variant="secondary"
                size="sm"
                className="h-7 w-7 p-0"
                aria-label={t('console.viewOptions')}
                aria-expanded={mobileOverflowOpen}
                aria-haspopup="dialog"
                onClick={() => setMobileOverflowOpen((prev) => !prev)}
              >
                <MoreHorizontal size={15} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>

              {mobileOverflowOpen && (
                <div
                  role="dialog"
                  aria-label={t('console.displayOptions')}
                  className="absolute right-0 top-full z-30 mt-1.5 flex w-48 flex-col gap-1.5 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-2 shadow-lg"
                >
                  <div className="flex flex-col gap-1.5 md:hidden">
                    <ToggleChip
                      pressed={showTimestamps}
                      label={t('console.timestamps')}
                      onClick={() => setShowTimestamps((prev) => !prev)}
                    />
                    <ToggleChip
                      pressed={wrapLines}
                      label={t('console.wrap')}
                      onClick={() => setWrapLines((prev) => !prev)}
                    />
                    <ToggleChip
                      pressed={autoScroll.enabled}
                      label={autoScroll.enabled ? t('console.autoScroll') : t('console.manual')}
                      onClick={() => autoScroll.onChange(!autoScroll.enabled)}
                    />
                  </div>
                  <div className="flex items-center justify-between border-t border-[var(--ae-border-subtle)] pt-1.5 text-[0.75rem] text-[var(--ae-text-secondary)] md:border-t-0 md:pt-0">
                    <span>{t('console.darkConsole')}</span>
                    <SwitchControl
                      aria-label={t('console.darkConsole')}
                      checked={darkConsole}
                      onCheckedChange={setDarkConsole}
                    />
                  </div>
                </div>
              )}
            </div>
          </div>
        </div>
      </div>

      {/* Online Players Presence Strip with 20px crisp pixelated PlayerHead chips */}
      {serverId && canCommand && (
        <ConsolePresenceStrip
          players={presencePlayers}
          totalCount={livePlayersData?.total ?? presencePlayers.length}
        />
      )}

      {/* Degraded Stream Notice — surfaced ONLY when offline / reconnecting */}
      {isDegradedStream && (
        <div className="border-b border-[var(--ae-console-border)] bg-[var(--ae-bg-console-header)] px-3 py-2">
          <InlineNotice
            tone={streamStatus === 'reconnecting' ? 'warn' : 'fault'}
            title={streamError || streamNoticeTitle}
            action={
              onReconnect ? (
                <ActionButton
                  type="button"
                  variant="secondary"
                  size="sm"
                  leadingIcon={<RefreshCw size={13} strokeWidth={1.5} />}
                  onClick={onReconnect}
                >
                  {t('console.reconnect')}
                </ActionButton>
              ) : undefined
            }
          />
        </div>
      )}

      {/* Console Log Well */}
      <div className="relative">
        <div
          ref={viewportRef}
          data-slot="scroll-area-viewport"
          role="log"
          aria-live="polite"
          aria-relevant="additions"
          className={cn(
            'ae-console-well h-[min(28rem,55vh)] w-full overflow-y-auto px-4 py-3',
            wrapLines ? 'overflow-x-hidden' : 'overflow-x-auto',
          )}
        >
          {messages.length === 0 ? (
            <p className="py-2 text-[var(--ae-console-ts)]">{emptyMessage}</p>
          ) : filteredMessages.length === 0 ? (
            <div className="flex items-center gap-2 py-2 text-[var(--ae-console-ts)]">
              <span>{t('console.noMatches')}</span>
              <ActionButton
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => {
                  setSearchQuery('')
                  setLevelFilter('all')
                }}
              >
                {t('console.resetFilters')}
              </ActionButton>
            </div>
          ) : (
            <ol className="space-y-0.5">
              {filteredEntries.map((entry, idx) => (
                <ConsoleMessageRow
                  key={entry.message.id ?? `${entry.message.timestamp}-${idx}`}
                  msg={entry.message}
                  effectiveLevel={entry.effectiveLevel}
                  showTimestamps={showTimestamps}
                  wrapLines={wrapLines}
                  normalizedQuery={normalizedQuery}
                  playersByLowerName={playersByLowerName}
                />
              ))}
            </ol>
          )}
        </div>

        {!autoScroll.enabled && filteredMessages.length > 0 && (
          <ActionButton
            type="button"
            size="sm"
            variant="secondary"
            leadingIcon={<ArrowDown size={13} strokeWidth={1.5} />}
            className="absolute bottom-3 right-4 z-10 shadow-md"
            onClick={handleJumpToLatest}
          >
            {t('console.jumpToLatest')}
          </ActionButton>
        )}
      </div>

      {/* Docked ConsolePrompt: `> Send command` + quick-command chips + Primary neutral-ink Send */}
      <form
        onSubmit={onSubmit}
        data-slot="console-prompt"
        className="flex flex-wrap items-center gap-2 border-t border-[var(--ae-console-border)] bg-[var(--ae-bg-console-header)] px-3 py-2"
      >
        <div className="flex min-w-[200px] flex-1 items-center gap-2">
          <span
            aria-hidden="true"
            className="select-none font-mono text-[0.875rem] font-medium text-[var(--ae-accent)]"
          >
            &gt;
          </span>
          <input
            type="text"
            placeholder={canCommand ? t('console.promptPlaceholder') : t('console.promptStopped')}
            value={command}
            onChange={(e) => onCommandChange(e.target.value)}
            onKeyDown={onCommandKeyDown}
            disabled={!canCommand}
            autoComplete="off"
            aria-label={t('console.promptAriaLabel')}
            className="h-8 w-full bg-transparent font-mono text-[var(--ae-type-console)] text-[var(--ae-console-text)] placeholder:text-[var(--ae-text-placeholder)] focus:outline-none disabled:opacity-50"
          />
        </div>

        <div className="flex flex-wrap items-center gap-1" aria-label={t('console.quickActionsLabel')}>
          {CONSOLE_QUICK_COMMANDS.map((quickCmd) => (
            <button
              key={quickCmd}
              type="button"
              disabled={!canCommand}
              onClick={() => handleQuickCommandClick(quickCmd)}
              className={cn(
                'h-6 rounded-[var(--ae-radius-xs)] border border-[var(--ae-console-border)] bg-[var(--ae-console-chip)] px-2 font-mono text-[0.75rem] text-[var(--ae-console-ts)]',
                'transition-[color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                'hover:border-[var(--ae-border-control)] hover:text-[var(--ae-console-text)] disabled:opacity-45',
              )}
            >
              {quickCmd}
            </button>
          ))}
        </div>

        <ActionButton
          type="submit"
          variant="primary"
          size="sm"
          disabled={!canCommand}
          aria-label={t('console.sendAriaLabel')}
        >
          {t('console.send')}
        </ActionButton>
      </form>

      {serverId && (
        <ServerBroadcastDialog
          open={broadcastOpen}
          onOpenChange={setBroadcastOpen}
          serverId={serverId}
          serverName={serverName}
        />
      )}
    </section>
  )
}
