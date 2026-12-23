import Link from 'next/link'
import { AlertCircle } from 'lucide-react'
import { cn } from '@/lib/utils'

export interface AttentionItem {
  id: string
  message: string
  href?: string
  actionLabel?: string
  severity?: 'warning' | 'critical'
  onAction?: () => void
}

interface NeedsAttentionListProps {
  items: AttentionItem[]
  emptyMessage?: string
  className?: string
}

const severityRank = (severity?: AttentionItem['severity']) =>
  severity === 'critical' ? 0 : 1

export function NeedsAttentionList({
  items,
  emptyMessage = 'No active issues',
  className,
}: NeedsAttentionListProps) {
  if (items.length === 0) {
    return (
      <p className={cn('text-sm text-foreground/55 py-1', className)}>{emptyMessage}</p>
    )
  }

  const ordered = [...items].sort((a, b) => severityRank(a.severity) - severityRank(b.severity))

  return (
    <ul className={cn('space-y-1.5', className)}>
      {ordered.map((item) => (
        <li
          key={item.id}
          className={cn(
            'flex items-start gap-2 rounded-md border px-2.5 py-1.5 text-sm',
            item.severity === 'critical'
              ? 'border-destructive/30 bg-destructive/8'
              : 'border-warning/30 bg-warning/8',
          )}
        >
          <AlertCircle
            className={cn(
              'mt-0.5 h-3.5 w-3.5 shrink-0',
              item.severity === 'critical' ? 'text-destructive' : 'text-warning',
            )}
          />
          <span className="min-w-0 flex-1">{item.message}</span>
          {item.href ? (
            <Link
              href={item.href}
              onClick={item.onAction}
              className="shrink-0 text-xs font-medium text-primary hover:underline"
            >
              {item.actionLabel ?? 'View'}
            </Link>
          ) : null}
        </li>
      ))}
    </ul>
  )
}
