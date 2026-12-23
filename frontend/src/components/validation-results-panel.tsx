'use client'

import { Badge } from '@/components/ui/badge'
import { ScrollArea } from '@/components/ui/scroll-area'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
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
    <Collapsible defaultOpen={hasErrors} className={cn('border-t', className)}>
      <CollapsibleTrigger className="flex items-center justify-between w-full px-4 py-2 text-sm font-medium hover:bg-muted/50 transition-colors">
        <div className="flex items-center gap-2">
          <ShieldCheck className="h-4 w-4 text-muted-foreground" />
          <span>Validation Results</span>
          {hasErrors && (
            <Badge variant="destructive" className="text-xs">
              {validation.errors.length} {validation.errors.length === 1 ? 'error' : 'errors'}
            </Badge>
          )}
          {hasWarnings && (
            <Badge variant="outline" className="text-xs border-warning text-warning">
              {validation.warnings.length} {validation.warnings.length === 1 ? 'warning' : 'warnings'}
            </Badge>
          )}
        </div>
        <ChevronDown className="h-4 w-4 text-muted-foreground transition-transform duration-200 [[data-state=open]>&]:rotate-180" />
      </CollapsibleTrigger>
      <CollapsibleContent>
        <ScrollArea className={cn('border-t', isFullscreen ? 'max-h-[200px]' : 'max-h-[150px]')}>
          <div className="p-2 space-y-1">
            {validation.errors.map((error, index) => (
              <div
                key={`error-${index}`}
                className="flex items-start gap-2 p-2 rounded-md bg-destructive/10 text-sm"
              >
                <AlertCircle className="h-4 w-4 text-destructive shrink-0 mt-0.5" />
                <div className="flex-1 min-w-0">
                  <div className="flex items-center gap-2">
                    {error.line && (
                      <Badge variant="outline" className="text-xs shrink-0">
                        Line {error.line}
                      </Badge>
                    )}
                    <span className="text-destructive font-medium truncate">{error.message}</span>
                  </div>
                </div>
              </div>
            ))}
            {validation.warnings.map((warning, index) => (
              <div
                key={`warning-${index}`}
                className="flex items-start gap-2 p-2 rounded-md bg-warning/10 text-sm"
              >
                <AlertTriangle className="h-4 w-4 text-warning shrink-0 mt-0.5" />
                <div className="flex-1 min-w-0">
                  <div className="flex items-center gap-2">
                    {warning.line && (
                      <Badge variant="outline" className="text-xs shrink-0">
                        Line {warning.line}
                      </Badge>
                    )}
                    <span className="text-warning font-medium truncate">{warning.message}</span>
                  </div>
                  {warning.suggestion && (
                    <p className="text-xs text-muted-foreground mt-1">{warning.suggestion}</p>
                  )}
                </div>
              </div>
            ))}
          </div>
        </ScrollArea>
      </CollapsibleContent>
    </Collapsible>
  )
}
