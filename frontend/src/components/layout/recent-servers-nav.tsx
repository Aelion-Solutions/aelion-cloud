'use client'

import Link from 'next/link'
import { cn } from '@/lib/utils'
import { isRecentServerActive, type RecentServer } from '@/lib/recent-servers'

interface RecentServersNavProps {
  items: RecentServer[]
  pathname: string
  onNavigate: (event: React.MouseEvent<HTMLAnchorElement>, href: string) => void
}

export function RecentServersNav({ items, pathname, onNavigate }: RecentServersNavProps) {
  if (items.length === 0) return null

  return (
    <div className="ae-chrome-sidebar__nav-subitems">
      {items.map((server) => {
        const href = `/servers/${server.id}`
        const isActive = isRecentServerActive(pathname, server.id)
        return (
          <Link
            key={server.id}
            href={href}
            title={server.name}
            onClick={(event) => onNavigate(event, href)}
            className={cn(
              'ae-chrome-sidebar__nav-item ae-chrome-sidebar__nav-subitem',
              isActive
                ? 'bg-primary text-primary-foreground'
                : 'text-muted-foreground hover:bg-accent hover:text-foreground',
            )}
          >
            <span className="truncate">{server.name}</span>
          </Link>
        )
      })}
    </div>
  )
}
