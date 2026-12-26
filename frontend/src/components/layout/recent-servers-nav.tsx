'use client'

import Link from 'next/link'
import { cn } from '@/lib/utils'
import { isRecentServerActive, type RecentServer } from '@/lib/recent-servers'
import { Sightline } from '@/ui'

interface RecentServersNavProps {
  items: RecentServer[]
  pathname: string
  onNavigate: (event: React.MouseEvent<HTMLAnchorElement>, href: string) => void
}

export function RecentServersNav({ items, pathname, onNavigate }: RecentServersNavProps) {
  if (items.length === 0) return null

  return (
    <div data-slot="recent-servers-nav" className="space-y-0.5">
      {items.map((server) => {
        const href = `/servers/${server.id}`
        const isActive = isRecentServerActive(pathname, server.id)
        return (
          <Link
            key={server.id}
            href={href}
            title={server.name}
            aria-current={isActive ? 'page' : undefined}
            data-active={isActive ? 'true' : undefined}
            onClick={(event) => onNavigate(event, href)}
            className={cn(
              'ae-status-row relative flex h-8 items-center rounded-[var(--ae-radius-sm)] border pl-5 pr-2.5 font-mono text-[0.8125rem]',
              'transition-[background-color,color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
              isActive
                ? 'border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                : 'border-transparent text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-hover)] hover:text-[var(--ae-text-primary)]',
            )}
          >
            <Sightline orientation="status-line" tone={isActive ? 'accent' : 'muted'} />
            <span className="truncate">{server.name}</span>
          </Link>
        )
      })}
    </div>
  )
}
