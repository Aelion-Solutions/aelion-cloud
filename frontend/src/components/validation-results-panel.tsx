'use client'

import { ScrollArea } from '@/components/ui/scroll-area'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { StatusMark, Tag } from '@/ui'
import { AlertCircle, AlertTriangle, ChevronDown, ShieldCheck } from 'lucide-react'
import { cn } from '@/lib/utils'
import { ValidationResult } from '@/lib/config-validation'

interface ValidationResultsPanelProps {
  validation: ValidationResult
  isFullscreen?: boolean
  className?: string
}

export function ValidationResultsPanel({
  validation,
  isFullscreen = false,
  className,
}: ValidationResultsPanelProps) {
  const hasErrors = validation.errors.length > 0
  const hasWarnings = validation.warnings.length > 0

  if (!hasErrors && !hasWarnings) return null

  return (
    <Collapsible
      defaultOpen={hasErrors}
      className={cn('border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]', className)}
    >
      <CollapsibleTrigger className="flex w-full items-center justify-between px-4 py-2 text-[0.8125rem] font-medium text-[var(--ae-text-primary)] transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]">
        <div className="flex items-center gap-2">
          <ShieldCheck
            size={15}
            strokeWidth={1.5}
            className="text-[var(--ae-text-muted)]"
            aria-hidden="true"
          />
          <span>Validation Results</span>
          {hasErrors ? (
            <StatusMark
              tone="fault"
              variant="tag"
              label={`${validation.errors.length} ${validation.errors.length === 1 ? 'error' : 'errors'}`}
            />
          ) : null}
          {hasWarnings ? (
            <StatusMark
              tone="warn"
              variant="tag"
              label={`${validation.warnings.length} ${validation.warnings.length === 1 ? 'warning' : 'warnings'}`}
            />
          ) : null}
        </div>
        <ChevronDown
          size={15}
          strokeWidth={1.5}
          className="text-[var(--ae-text-muted)] transition-[transform] duration-[var(--ae-duration-base)] ease-[var(--ae-ease)] [[data-state=open]>&]:rotate-180"
          aria-hidden="true"
        />
      </CollapsibleTrigger>
      <CollapsibleContent>
        <ScrollArea
          className={cn(
            'border-t border-[var(--ae-border-subtle)]',
            isFullscreen ? 'max-h-[200px]' : 'max-h-[150px]',
          )}
        >
          <div className="space-y-1.5 p-2.5">
            {validation.errors.map((error, index) => (
              <div
                key={`error-${index}`}
                className="flex items-start gap-2 rounded-[var(--ae-radius-sm)] bg-[var(--ae-status-fault-soft)] p-2 text-[0.8125rem]"
              >
                <AlertCircle
                  size={15}
                  strokeWidth={1.5}
                  className="mt-0.5 shrink-0 text-[var(--ae-status-fault)]"
                  aria-hidden="true"
                />
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    {error.line ? <Tag tone="mono">Line {error.line}</Tag> : null}
                    <span className="truncate font-medium text-[var(--ae-status-fault-soft-fg)]">
                      {error.message}
                    </span>
                  </div>
                </div>
              </div>
            ))}
            {validation.warnings.map((warning, index) => (
              <div
                key={`warning-${index}`}
                className="flex items-start gap-2 rounded-[var(--ae-radius-sm)] bg-[var(--ae-status-warn-soft)] p-2 text-[0.8125rem]"
              >
                <AlertTriangle
                  size={15}
                  strokeWidth={1.5}
                  className="mt-0.5 shrink-0 text-[var(--ae-status-warn)]"
                  aria-hidden="true"
                />
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    {warning.line ? <Tag tone="mono">Line {warning.line}</Tag> : null}
                    <span className="truncate font-medium text-[var(--ae-status-warn-soft-fg)]">
                      {warning.message}
                    </span>
                  </div>
                  {warning.suggestion ? (
                    <p className="mt-1 text-[0.75rem] text-[var(--ae-text-secondary)]">
                      {warning.suggestion}
                    </p>
                  ) : null}
                </div>
              </div>
            ))}
          </div>
        </ScrollArea>
      </CollapsibleContent>
    </Collapsible>
  )
}
