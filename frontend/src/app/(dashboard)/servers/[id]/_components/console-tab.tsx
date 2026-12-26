'use client'

import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type FormEvent,
  type KeyboardEvent,
  type ReactNode,
} from 'react'
import { ServerStatus } from '@aelion/shared'
import { inferConsoleLogLevel, type ConsoleMessage, type StreamConnectionStatus } from '@/lib/rpc'
import { getAnsiSegmentClassName, parseAnsiSegments, stripAnsi } from '@/lib/ansi'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { toast } from 'sonner'
import {
  AlertTriangle,
  ArrowDown,
  Clock,
  Copy,
  Download,
  Eraser,
  Megaphone,
  Pin,
  PinOff,
  RefreshCw,
  Search,
  Send,
  Terminal,
  WrapText,
  X,
} from 'lucide-react'
import { TabBody, TabShell, TabToolbar } from './tab-shell'
import { ServerBroadcastDialog } from './server-broadcast-dialog'

type LogLevelFilter = 'all' | 'info' | 'warn' | 'error'

const SCROLL_BOTTOM_THRESHOLD_PX = 24

const LOG_LEVEL_OPTIONS: ReadonlyArray<{ value: LogLevelFilter; label: string }> = [
  { value: 'all', label: 'All' },
  { value: 'info', label: 'Info' },
  { value: 'warn', label: 'Warn' },
  { value: 'error', label: 'Error' },
]

export const CONSOLE_QUICK_COMMANDS: ReadonlyArray<string> = [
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

function getStreamStatusBadge(status: StreamConnectionStatus): {
  label: string
  variant: 'default' | 'secondary' | 'outline' | 'destructive'
} {
  if (status === 'connected') {
    return { label: 'Live', variant: 'outline' }
  }
  if (status === 'reconnecting') {
    return { label: 'Reconnecting…', variant: 'secondary' }
  }
  return { label: 'Disconnected', variant: 'destructive' }
}

function getBaseLineColorClass(type: ConsoleMessage['type']): string {
  switch (type) {
    case 'error':
      return 'text-red-400'
    case 'warn':
      return 'text-amber-300'
    case 'command':
      return 'text-sky-400'
    case 'system':
      return 'text-emerald-400'
    default:
      return 'text-zinc-200'
  }
}

function resolveEffectiveLevel(msg: ConsoleMessage): ConsoleMessage['type'] {
  if (msg.type === 'info') {
    return inferConsoleLogLevel(msg.content)
  }
  return msg.type
}

function matchesLevelFilter(msg: ConsoleMessage, filter: LogLevelFilter): boolean {
  if (filter === 'all') return true
  const effectiveType = resolveEffectiveLevel(msg)
  if (filter === 'warn') return effectiveType === 'warn'
  if (filter === 'error') return effectiveType === 'error'
  return effectiveType === 'info' || effectiveType === 'system' || effectiveType === 'command'
}

function formatMessagesForExport(messages: ConsoleMessage[], includeTimestamps: boolean): string {
  return messages
    .map((msg) => {
      const plain = stripAnsi(msg.content)
      if (!includeTimestamps) return plain
      return `[${new Date(msg.timestamp).toLocaleTimeString()}] ${plain}`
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
          className="rounded-xs bg-amber-400/35 px-0.5 text-amber-100 ring-1 ring-amber-400/50"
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

function renderAnsiContent(content: string, normalizedQuery: string) {
  const segments = parseAnsiSegments(content)
  if (segments.length === 0) return null

  const matchRanges = normalizedQuery
    ? findMatchRanges(
        segments.map((s) => s.text).join(''),
        normalizedQuery,
      )
    : []

  let offset = 0
  return segments.map((segment, index) => {
    const segStart = offset
    offset += segment.text.length
    const className = getAnsiSegmentClassName(segment.style)
    const inlineStyle = segment.style.color ? { color: segment.style.color } : undefined
    return (
      <span key={index} className={className || undefined} style={inlineStyle}>
        {renderSegmentWithHighlights(segment.text, segStart, matchRanges, index)}
      </span>
    )
  })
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
  const consoleAreaRef = useRef<HTMLDivElement>(null)
  const programmaticScrollRef = useRef(false)
  const autoScrollEnabledRef = useRef(autoScroll.enabled)
  const onAutoScrollChangeRef = useRef(autoScroll.onChange)

  const [searchQuery, setSearchQuery] = useState('')
  const [levelFilter, setLevelFilter] = useState<LogLevelFilter>('all')
  const [wrapLines, setWrapLines] = useState(true)
  const [showTimestamps, setShowTimestamps] = useState(true)
  const [broadcastOpen, setBroadcastOpen] = useState(false)

  const canCommand = serverStatus === ServerStatus.RUNNING

  useEffect(() => {
    autoScrollEnabledRef.current = autoScroll.enabled
    onAutoScrollChangeRef.current = autoScroll.onChange
  }, [autoScroll.enabled, autoScroll.onChange])

  const normalizedQuery = searchQuery.trim().toLowerCase()
  const isFilterActive = normalizedQuery.length > 0 || levelFilter !== 'all'

  const filteredMessages = useMemo(() => {
    if (!isFilterActive) return messages
    return messages.filter((msg) => {
      if (!matchesLevelFilter(msg, levelFilter)) return false
      if (!normalizedQuery) return true
      return stripAnsi(msg.content).toLowerCase().includes(normalizedQuery)
    })
  }, [messages, isFilterActive, levelFilter, normalizedQuery])

  const errorAndWarnMessages = useMemo(
    () =>
      messages.filter((msg) => {
        const level = resolveEffectiveLevel(msg)
        return level === 'error' || level === 'warn'
      }),
    [messages],
  )

  const scrollToBottom = useCallback(() => {
    const viewport = consoleAreaRef.current?.querySelector(
      '[data-slot="scroll-area-viewport"]',
    ) as HTMLDivElement | null
    if (!viewport) return
    programmaticScrollRef.current = true
    viewport.scrollTop = viewport.scrollHeight
    programmaticScrollRef.current = false
  }, [])

  useEffect(() => {
    if (!autoScroll.enabled) return
    scrollToBottom()
  }, [filteredMessages, autoScroll.enabled, scrollToBottom])

  useEffect(() => {
    const viewport = consoleAreaRef.current?.querySelector(
      '[data-slot="scroll-area-viewport"]',
    ) as HTMLDivElement | null
    if (!viewport) return

    const handleScroll = () => {
      if (programmaticScrollRef.current) return
      const distanceFromBottom =
        viewport.scrollHeight - viewport.scrollTop - viewport.clientHeight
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
    ? 'Console is empty. New output will appear here.'
    : 'No console output yet. Start the server to see logs.'

  const statusBadge = streamStatus ? getStreamStatusBadge(streamStatus) : null
  const showReconnect = Boolean(onReconnect && streamStatus && streamStatus !== 'connected')

  return (
    <TabShell>
      <TabToolbar className="flex-wrap gap-2">
        <div className="flex items-center gap-2">
          <p className="text-sm font-medium">Console</p>
          {statusBadge && (
            <Badge variant={statusBadge.variant} className="text-[11px] font-normal">
              {statusBadge.label}
            </Badge>
          )}
        </div>
        <div className="flex items-center gap-1.5 flex-wrap">
          {showReconnect && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-7"
              onClick={onReconnect}
            >
              <RefreshCw className="h-3.5 w-3.5 mr-1.5" />
              Reconnect
            </Button>
          )}
          <Button
            type="button"
            variant={showTimestamps ? 'secondary' : 'outline'}
            size="sm"
            className="h-7"
            aria-pressed={showTimestamps}
            aria-label={showTimestamps ? 'Hide timestamps' : 'Show timestamps'}
            onClick={() => setShowTimestamps((prev) => !prev)}
          >
            <Clock className="h-3.5 w-3.5 mr-1.5" />
            Timestamps
          </Button>
          <Button
            type="button"
            variant={wrapLines ? 'secondary' : 'outline'}
            size="sm"
            className="h-7"
            aria-pressed={wrapLines}
            aria-label={wrapLines ? 'Disable line wrap' : 'Enable line wrap'}
            onClick={() => setWrapLines((prev) => !prev)}
          >
            <WrapText className="h-3.5 w-3.5 mr-1.5" />
            Wrap
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-7"
            aria-label="Copy logs"
            onClick={() => void handleCopyLogs()}
            disabled={filteredMessages.length === 0}
          >
            <Copy className="h-3.5 w-3.5 mr-1.5" />
            Copy
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-7"
            aria-label="Copy errors"
            onClick={() => void handleCopyErrors()}
            disabled={errorAndWarnMessages.length === 0}
          >
            <AlertTriangle className="h-3.5 w-3.5 mr-1.5" />
            Copy Errors
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-7"
            aria-label="Download logs"
            onClick={handleDownloadLogs}
            disabled={filteredMessages.length === 0}
          >
            <Download className="h-3.5 w-3.5 mr-1.5" />
            Download Log
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-7"
            onClick={onClear}
            disabled={messages.length === 0}
          >
            <Eraser className="h-3.5 w-3.5 mr-1.5" />
            Clear
          </Button>
          <Button
            type="button"
            variant={autoScroll.enabled ? 'secondary' : 'outline'}
            size="sm"
            className="h-7"
            onClick={() => autoScroll.onChange(!autoScroll.enabled)}
          >
            {autoScroll.enabled ? (
              <>
                <Pin className="h-3.5 w-3.5 mr-1.5" />
                Auto-scroll
              </>
            ) : (
              <>
                <PinOff className="h-3.5 w-3.5 mr-1.5" />
                Manual
              </>
            )}
          </Button>
        </div>
      </TabToolbar>

      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 bg-muted/20 px-3 py-1.5">
        <div className="flex items-center gap-1" role="group" aria-label="Log level filter">
          {LOG_LEVEL_OPTIONS.map((option) => (
            <Button
              key={option.value}
              type="button"
              size="sm"
              variant={levelFilter === option.value ? 'secondary' : 'ghost'}
              className="h-6 px-2 text-xs"
              aria-pressed={levelFilter === option.value}
              onClick={() => setLevelFilter(option.value)}
            >
              {option.label}
            </Button>
          ))}
        </div>

        <div className="flex items-center gap-2 ml-auto w-full sm:w-auto">
          {isFilterActive && (
            <span
              data-testid="console-match-count"
              className="text-xs text-muted-foreground tabular-nums shrink-0"
            >
              {filteredMessages.length} / {messages.length}{' '}
              {filteredMessages.length === 1 ? 'match' : 'matches'}
            </span>
          )}
          <div className="relative flex-1 sm:w-56">
            <Search className="pointer-events-none absolute left-2 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted-foreground" />
            <Input
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Search logs…"
              aria-label="Search console logs"
              className="h-7 pl-7 pr-7 text-xs font-mono"
            />
            {searchQuery && (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label="Clear log search"
                className="absolute right-0.5 top-1/2 -translate-y-1/2 h-6 w-6"
                onClick={() => setSearchQuery('')}
              >
                <X className="h-3 w-3" />
              </Button>
            )}
          </div>
        </div>
      </div>

      <TabBody className="space-y-0 p-0">
        {streamError && streamStatus !== 'connected' && (
          <div
            role="status"
            className="flex items-center justify-between gap-2 border-b border-warning/30 bg-warning/10 px-3 py-1.5 text-xs text-warning"
          >
            <span className="flex items-center gap-1.5 min-w-0 truncate">
              <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
              <span className="truncate">{streamError}</span>
            </span>
            {onReconnect && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="h-6 px-2 text-xs shrink-0"
                onClick={onReconnect}
              >
                Reconnect
              </Button>
            )}
          </div>
        )}

        <div className="relative">
          <ScrollArea
            ref={consoleAreaRef}
            className="h-[min(28rem,55vh)] w-full border-b border-border/60 bg-zinc-950 text-zinc-100 px-3 py-2 font-mono text-sm"
          >
            {messages.length === 0 ? (
              <p className="text-zinc-400 py-2">{emptyMessage}</p>
            ) : filteredMessages.length === 0 ? (
              <div className="flex items-center gap-2 py-2 text-zinc-400">
                <span>No log lines match the current filter.</span>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="h-6 px-2 text-xs text-zinc-200 hover:bg-zinc-800 hover:text-white"
                  onClick={() => {
                    setSearchQuery('')
                    setLevelFilter('all')
                  }}
                >
                  Reset filters
                </Button>
              </div>
            ) : (
              filteredMessages.map((msg, idx) => (
                <div
                  key={`${msg.timestamp}-${idx}`}
                  className={cn(
                    `console-output ${msg.type}`,
                    wrapLines ? 'whitespace-pre-wrap break-words' : 'whitespace-pre',
                  )}
                >
                  {showTimestamps && (
                    <span
                      data-testid="console-line-timestamp"
                      className="text-zinc-500 select-none mr-2"
                    >
                      [{new Date(msg.timestamp).toLocaleTimeString()}]
                    </span>
                  )}
                  <span className={getBaseLineColorClass(msg.type)}>
                    {renderAnsiContent(msg.content, normalizedQuery)}
                  </span>
                </div>
              ))
            )}
          </ScrollArea>

          {!autoScroll.enabled && filteredMessages.length > 0 && (
            <Button
              type="button"
              size="sm"
              variant="secondary"
              className="absolute bottom-3 right-4 z-10 h-7 gap-1.5 shadow-md"
              onClick={handleJumpToLatest}
            >
              <ArrowDown className="h-3.5 w-3.5" />
              Jump to latest
            </Button>
          )}
        </div>

        {/* Quick-Commands Bar + Broadcast Trigger */}
        <div
          className="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 bg-muted/20 px-3 py-1.5"
          aria-label="Quick console actions"
        >
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="inline-flex items-center gap-1 text-[11px] font-medium text-muted-foreground mr-0.5">
              <Terminal className="h-3 w-3" />
              Quick:
            </span>
            {CONSOLE_QUICK_COMMANDS.map((quickCmd) => (
              <Button
                key={quickCmd}
                type="button"
                variant="outline"
                size="sm"
                className="h-6 px-2 font-mono text-[11px]"
                disabled={!canCommand}
                onClick={() => handleQuickCommandClick(quickCmd)}
              >
                {quickCmd}
              </Button>
            ))}
          </div>

          {serverId && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-6 px-2.5 text-xs"
              disabled={!canCommand}
              onClick={() => setBroadcastOpen(true)}
            >
              <Megaphone className="h-3.5 w-3.5 mr-1.5" />
              Broadcast
            </Button>
          )}
        </div>

        <form onSubmit={onSubmit} className="flex items-center gap-2 px-3 py-2">
          <Input
            placeholder={canCommand ? 'Enter command…' : 'Server must be running'}
            value={command}
            onChange={(e) => onCommandChange(e.target.value)}
            onKeyDown={onCommandKeyDown}
            disabled={!canCommand}
            className="h-8 font-mono text-sm"
            autoComplete="off"
            aria-label="Console command"
          />
          <Button
            type="submit"
            size="sm"
            className="h-8 w-8 px-0"
            disabled={!canCommand}
            aria-label="Send command"
          >
            <Send className="h-4 w-4" />
          </Button>
        </form>
      </TabBody>

      {serverId && (
        <ServerBroadcastDialog
          open={broadcastOpen}
          onOpenChange={setBroadcastOpen}
          serverId={serverId}
          serverName={serverName}
        />
      )}
    </TabShell>
  )
}
