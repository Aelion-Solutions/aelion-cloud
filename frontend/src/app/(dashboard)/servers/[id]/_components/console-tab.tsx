'use client'

import { useEffect, useRef, type FormEvent, type KeyboardEvent } from 'react'
import { ServerStatus } from '@aelion/shared'
import type { ConsoleMessage, StreamConnectionStatus } from '@/lib/rpc'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { AlertTriangle, Eraser, Pin, PinOff, RefreshCw, Send } from 'lucide-react'
import { TabBody, TabShell, TabToolbar } from './tab-shell'

interface AutoScrollState {
  enabled: boolean
  onChange: (value: boolean) => void
}

interface ConsoleTabProps {
  serverStatus: ServerStatus
  messages: ConsoleMessage[]
  command: string
  onCommandChange: (value: string) => void
  onCommandKeyDown?: (e: KeyboardEvent<HTMLInputElement>) => void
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

export function ConsoleTab({
  serverStatus,
  messages,
  command,
  onCommandChange,
  onCommandKeyDown,
  onSubmit,
  onClear,
  autoScroll,
  streamStatus,
  streamError,
  onReconnect,
}: ConsoleTabProps) {
  const consoleAreaRef = useRef<HTMLDivElement>(null)
  const canCommand = serverStatus === ServerStatus.RUNNING

  useEffect(() => {
    if (!autoScroll.enabled || !consoleAreaRef.current) return
    const viewport = consoleAreaRef.current.querySelector(
      '[data-slot="scroll-area-viewport"]',
    ) as HTMLDivElement | null
    if (viewport) {
      viewport.scrollTop = viewport.scrollHeight
    }
  }, [messages, autoScroll.enabled])

  const emptyMessage = canCommand
    ? 'Console is empty. New output will appear here.'
    : 'No console output yet. Start the server to see logs.'

  const statusBadge = streamStatus ? getStreamStatusBadge(streamStatus) : null
  const showReconnect = Boolean(onReconnect && streamStatus && streamStatus !== 'connected')

  return (
    <TabShell>
      <TabToolbar>
        <div className="flex items-center gap-2">
          <p className="text-sm font-medium">Console</p>
          {statusBadge && (
            <Badge variant={statusBadge.variant} className="text-[11px] font-normal">
              {statusBadge.label}
            </Badge>
          )}
        </div>
        <div className="flex items-center gap-1.5">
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

        <ScrollArea
          ref={consoleAreaRef}
          className="h-[min(28rem,55vh)] w-full border-b border-border/60 bg-black px-3 py-2 font-mono text-sm"
        >
          {messages.length === 0 ? (
            <p className="text-gray-500 py-2">{emptyMessage}</p>
          ) : (
            messages.map((msg, idx) => (
              <div key={idx} className={`console-output ${msg.type}`}>
                <span className="text-gray-500 mr-2">
                  [{new Date(msg.timestamp).toLocaleTimeString()}]
                </span>
                <span
                  className={
                    msg.type === 'error'
                      ? 'text-destructive'
                      : msg.type === 'warn'
                        ? 'text-warning'
                        : msg.type === 'command'
                          ? 'text-primary'
                          : msg.type === 'system'
                            ? 'text-success'
                            : 'text-muted-foreground'
                  }
                >
                  {msg.content}
                </span>
              </div>
            ))
          )}
        </ScrollArea>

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
    </TabShell>
  )
}
