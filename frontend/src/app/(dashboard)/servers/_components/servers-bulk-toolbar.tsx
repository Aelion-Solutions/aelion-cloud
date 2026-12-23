'use client'

import type { LucideIcon } from 'lucide-react'
import {
  Play,
  Square,
  RotateCcw,
  Trash2,
  Terminal,
  X,
} from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'

export interface BulkToolbarDisabledReasons {
  start: string | null
  stop: string | null
  restart: string | null
  delete: string | null
  console: string | null
}

export interface BulkToolbarHandlers {
  onStart: () => void
  onStop: () => void
  onRestart: () => void
  onDelete: () => void
  onMultiConsole: () => void
  onClear: () => void
}

interface ServersBulkToolbarProps {
  selectedCount: number
  busy: boolean
  disabledReasons: BulkToolbarDisabledReasons
  handlers: BulkToolbarHandlers
}

function ActionButton({
  label,
  reason,
  disabled,
  busy,
  onClick,
  variant = 'outline',
  icon: Icon,
}: {
  label: string
  reason: string | null
  disabled: boolean
  busy: boolean
  onClick: () => void
  variant?: 'outline' | 'destructive'
  icon: LucideIcon
}) {
  const button = (
    <Button
      type="button"
      size="sm"
      variant={variant}
      disabled={disabled || busy}
      onClick={onClick}
      className="h-8"
    >
      <Icon className="h-3.5 w-3.5 mr-1.5" />
      {label}
    </Button>
  )

  if (!reason) return button

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="inline-flex">{button}</span>
      </TooltipTrigger>
      <TooltipContent>{reason}</TooltipContent>
    </Tooltip>
  )
}

export function ServersBulkToolbar({
  selectedCount,
  busy,
  disabledReasons,
  handlers,
}: ServersBulkToolbarProps) {
  return (
    <TooltipProvider>
      <div className="sticky top-0 z-20 flex flex-wrap items-center gap-2 rounded-lg border bg-background/95 px-3 py-2 shadow-sm backdrop-blur supports-backdrop-filter:bg-background/80">
        <span className="text-sm font-medium tabular-nums">
          {selectedCount} selected
        </span>
        <div className="h-4 w-px bg-border" />
        <ActionButton
          label="Start"
          icon={Play}
          reason={disabledReasons.start}
          disabled={Boolean(disabledReasons.start)}
          busy={busy}
          onClick={handlers.onStart}
        />
        <ActionButton
          label="Stop"
          icon={Square}
          reason={disabledReasons.stop}
          disabled={Boolean(disabledReasons.stop)}
          busy={busy}
          onClick={handlers.onStop}
        />
        <ActionButton
          label="Restart"
          icon={RotateCcw}
          reason={disabledReasons.restart}
          disabled={Boolean(disabledReasons.restart)}
          busy={busy}
          onClick={handlers.onRestart}
        />
        <ActionButton
          label="Delete"
          icon={Trash2}
          reason={disabledReasons.delete}
          disabled={Boolean(disabledReasons.delete)}
          busy={busy}
          onClick={handlers.onDelete}
          variant="destructive"
        />
        <ActionButton
          label="Multi Console"
          icon={Terminal}
          reason={disabledReasons.console}
          disabled={Boolean(disabledReasons.console)}
          busy={busy}
          onClick={handlers.onMultiConsole}
        />
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="h-8 ml-auto"
          disabled={busy}
          onClick={handlers.onClear}
        >
          <X className="h-3.5 w-3.5 mr-1.5" />
          Clear
        </Button>
      </div>
    </TooltipProvider>
  )
}
