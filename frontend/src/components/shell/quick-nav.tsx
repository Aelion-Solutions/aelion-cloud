import Link from 'next/link'
import { type LucideIcon } from 'lucide-react'
import { cn } from '@/lib/utils'

interface QuickNavItem {
  href: string
  label: string
  icon: LucideIcon
}

interface QuickNavProps {
  items: QuickNavItem[]
  className?: string
}

export function QuickNav({ items, className }: QuickNavProps) {
  return (
    <nav className={cn('flex flex-wrap items-center gap-x-4 gap-y-2', className)}>
      {items.map(({ href, label, icon: Icon }) => (
        <Link
          key={href}
          href={href}
          className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground transition-colors"
        >
          <Icon className="h-3.5 w-3.5" />
          {label}
        </Link>
      ))}
    </nav>
  )
}
