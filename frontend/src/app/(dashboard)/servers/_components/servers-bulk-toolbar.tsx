'use client'

import type { LucideIcon } from 'lucide-react'
import { Play, Square, RotateCcw, Trash2, Terminal, X } from 'lucide-react'
import {
  ActionButton,
  Divider,
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/ui'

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

function BulkActionTrigger({
  label,
  reason,
  disabled,
  busy,
  onClick,
  variant = 'secondary',
  icon: Icon,
}: {
  label: string
  reason: string | null
  disabled: boolean
  busy: boolean
  onClick: () => void
  variant?: 'secondary' | 'danger-outline'
  icon: LucideIcon
}) {
  const button = (
    <ActionButton
      type="button"
      size="sm"
      variant={variant}
      disabled={disabled || busy}
      leadingIcon={<Icon size={14} strokeWidth={1.5} />}
      onClick={onClick}
    >
      {label}
    </ActionButton>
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
      <div className="sticky top-0 z-20 flex flex-wrap items-center gap-2 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] px-3 py-2 shadow-sm">
        <span className="font-mono text-[0.8125rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
          {selectedCount} selected
        </span>
        <Divider orientation="vertical" className="h-4" />
        <BulkActionTrigger
          label="Start"
          icon={Play}
          reason={disabledReasons.start}
          disabled={Boolean(disabledReasons.start)}
          busy={busy}
          onClick={handlers.onStart}
        />
        <BulkActionTrigger
          label="Stop"
          icon={Square}
          reason={disabledReasons.stop}
          disabled={Boolean(disabledReasons.stop)}
          busy={busy}
          onClick={handlers.onStop}
        />
        <BulkActionTrigger
          label="Restart"
          icon={RotateCcw}
          reason={disabledReasons.restart}
          disabled={Boolean(disabledReasons.restart)}
          busy={busy}
          onClick={handlers.onRestart}
        />
        <BulkActionTrigger
          label="Delete"
          icon={Trash2}
          reason={disabledReasons.delete}
          disabled={Boolean(disabledReasons.delete)}
          busy={busy}
          onClick={handlers.onDelete}
          variant="danger-outline"
        />
        <BulkActionTrigger
          label="Multi Console"
          icon={Terminal}
          reason={disabledReasons.console}
          disabled={Boolean(disabledReasons.console)}
          busy={busy}
          onClick={handlers.onMultiConsole}
        />
        <ActionButton
          type="button"
          size="sm"
          variant="ghost"
          className="ml-auto"
          disabled={busy}
          leadingIcon={<X size={14} strokeWidth={1.5} />}
          onClick={handlers.onClear}
        >
          Clear
        </ActionButton>
      </div>
    </TooltipProvider>
  )
}
