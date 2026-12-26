'use client'

import * as React from 'react'
import { cn } from '@/lib/utils'
import { ActionButton } from '../primitives/action-button'

export interface ConsolePromptProps {
  value: string
  onChange: (value: string) => void
  onSubmit: (command: string) => void
  quickCommands?: readonly string[]
  disabled?: boolean
  placeholder?: string
  submitLabel?: string
  className?: string
}

const DEFAULT_QUICK_COMMANDS = ['tps', 'list', 'save-all'] as const

/**
 * Docked command prompt for ConsoleViewport with quick-command chips, Up/Down history recall,
 * and crisp neutral-ink Primary Send button.
 */
export function ConsolePrompt({
  value,
  onChange,
  onSubmit,
  quickCommands = DEFAULT_QUICK_COMMANDS,
  disabled = false,
  placeholder = 'Send command',
  submitLabel = 'Send',
  className,
}: ConsolePromptProps) {
  const [history, setHistory] = React.useState<string[]>([])
  const [historyIndex, setHistoryIndex] = React.useState(-1)

  const submitCommand = (raw: string) => {
    const trimmed = raw.trim()
    if (!trimmed || disabled) return
    setHistory((prev) => [trimmed, ...prev.filter((item) => item !== trimmed)].slice(0, 50))
    setHistoryIndex(-1)
    onSubmit(trimmed)
  }

  const handleFormSubmit = (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    submitCommand(value)
  }

  const handleKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowUp' && history.length > 0) {
      event.preventDefault()
      const nextIndex = Math.min(historyIndex + 1, history.length - 1)
      setHistoryIndex(nextIndex)
      onChange(history[nextIndex] ?? '')
    } else if (event.key === 'ArrowDown' && historyIndex >= 0) {
      event.preventDefault()
      const nextIndex = historyIndex - 1
      setHistoryIndex(nextIndex)
      onChange(nextIndex < 0 ? '' : (history[nextIndex] ?? ''))
    }
  }

  return (
    <form
      onSubmit={handleFormSubmit}
      data-slot="console-prompt"
      className={cn(
        'flex flex-wrap items-center gap-2 border-t border-[var(--ae-console-border)] bg-[var(--ae-bg-console-header)] px-3 py-2',
        className,
      )}
    >
      <div className="flex min-w-[200px] flex-1 items-center gap-2">
        <span
          aria-hidden="true"
          className="font-mono text-[0.875rem] font-medium text-[var(--ae-accent)] select-none"
        >
          &gt;
        </span>
        <input
          type="text"
          value={value}
          onChange={(event) => onChange(event.target.value)}
          onKeyDown={handleKeyDown}
          disabled={disabled}
          placeholder={placeholder}
          aria-label="Server command"
          className="h-8 w-full bg-transparent font-mono text-[var(--ae-type-console)] text-[var(--ae-console-text)] placeholder:text-[var(--ae-text-placeholder)] focus:outline-none disabled:opacity-50"
        />
      </div>

      {quickCommands.length > 0 ? (
        <div className="hidden items-center gap-1 sm:flex">
          {quickCommands.map((cmd) => (
            <button
              key={cmd}
              type="button"
              disabled={disabled}
              onClick={() => submitCommand(cmd)}
              className={cn(
                'h-6 rounded-[var(--ae-radius-xs)] border border-[var(--ae-console-border)] bg-[var(--ae-console-chip)] px-2 font-mono text-[0.75rem] text-[var(--ae-console-ts)]',
                'transition-[color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                'hover:border-[var(--ae-border-control)] hover:text-[var(--ae-console-text)] disabled:opacity-45',
              )}
            >
              {cmd}
            </button>
          ))}
        </div>
      ) : null}

      <ActionButton
        type="submit"
        variant="primary"
        size="sm"
        disabled={disabled || value.trim().length === 0}
      >
        {submitLabel}
      </ActionButton>
    </form>
  )
}
