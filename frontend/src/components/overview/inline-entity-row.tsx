import Link from 'next/link'
import { ArrowUpRight } from 'lucide-react'
import { cn } from '@/lib/utils'

interface InlineEntityRowProps {
  href: string
  title: string
  meta: string
  statusDotClassName?: string
  className?: string
}

export function InlineEntityRow({
  href,
  title,
  meta,
  statusDotClassName = 'bg-muted-foreground/50',
  className,
}: InlineEntityRowProps) {
  return (
    <Link
      href={href}
      className={cn(
        'group flex items-center gap-3 rounded-md border border-border/50 px-3 py-2 hover:border-border hover:bg-accent/40 transition-colors',
        className,
      )}
    >
      <span className={cn('h-2 w-2 rounded-full shrink-0', statusDotClassName)} />
      <span className="flex-1 min-w-0">
        <span className="block text-sm font-medium truncate group-hover:text-primary transition-colors">
          {title}
        </span>
        <span className="block text-xs text-foreground/55 truncate">{meta}</span>
      </span>
      <ArrowUpRight className="h-3.5 w-3.5 text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity shrink-0" />
    </Link>
  )
}
