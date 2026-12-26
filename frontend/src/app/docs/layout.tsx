'use client'

import { useState, useEffect, useCallback, useMemo, useRef } from 'react'
import Link from 'next/link'
import { usePathname } from 'next/navigation'
import { Button } from '@/components/ui/button'
import { ThemeToggle } from '@/components/theme-toggle'
import { useAuthStore } from '@/stores/auth'
import { CREDITS_INFO } from '@/lib/constants'
import { CopyrightFooter } from '@/components/copyright-footer'
import { searchDocs } from './docs-search-index'
import {
  BookOpen,
  Server,
  Shield,
  Settings,
  Globe,
  Users,
  Palette,
  Wrench,
  HelpCircle,
  Menu,
  X,
  Cpu,
  Package,
  Puzzle,
  Scale,
  FileText,
  ChevronLeft,
  HardDrive,
  Gauge,
  Network,
  Search,
  Activity,
} from 'lucide-react'
import { cn } from '@/lib/utils'

interface NavItem {
  title: string
  href: string
  icon: React.ElementType
  children?: { title: string; href: string }[]
}

const navigation: NavItem[] = [
  {
    title: 'Getting Started',
    href: '/docs',
    icon: BookOpen,
    children: [
      { title: 'Introduction', href: '/docs' },
      { title: 'Architecture', href: '/docs/architecture' },
      { title: 'Requirements', href: '/docs/requirements' },
      { title: 'Quick Start', href: '/docs/quick-start' },
    ],
  },
  {
    title: 'Setup Guide',
    href: '/docs/setup',
    icon: Settings,
    children: [
      { title: 'Overview', href: '/docs/setup' },
      { title: 'Panel not ready', href: '/docs/setup/backend-connection' },
      { title: 'Admin Account', href: '/docs/setup/admin-account' },
      { title: 'Branding', href: '/docs/setup/branding' },
      { title: 'Public Panel URL', href: '/docs/setup/urls' },
      { title: 'Security Settings', href: '/docs/setup/security' },
    ],
  },
  {
    title: 'Server Management',
    href: '/docs/servers',
    icon: Server,
    children: [
      { title: 'Overview', href: '/docs/servers' },
      { title: 'Creating Servers', href: '/docs/servers/creating' },
      { title: 'Server Console', href: '/docs/servers/console' },
      { title: 'File Manager', href: '/docs/servers/files' },
    ],
  },
  {
    title: 'Nodes',
    href: '/docs/nodes',
    icon: Globe,
    children: [
      { title: 'Overview', href: '/docs/nodes' },
      { title: 'Node Setup', href: '/docs/nodes/setup' },
      { title: 'Daemon Installation', href: '/docs/nodes/daemon' },
      { title: 'Remote Configuration', href: '/docs/nodes/remote-config' },
    ],
  },
  {
    title: 'Hypervisors (Planned)',
    href: '/docs/hypervisors',
    icon: Cpu,
    children: [
      { title: 'Overview (Planned)', href: '/docs/hypervisors' },
      { title: 'Planned Hypervisors', href: '/docs/hypervisors/supported' },
      { title: 'Proxmox VE', href: '/docs/hypervisors/proxmox' },
      { title: 'VMware ESXi', href: '/docs/hypervisors/vmware' },
      { title: 'KVM/QEMU', href: '/docs/hypervisors/kvm' },
      { title: 'Docker', href: '/docs/hypervisors/docker' },
    ],
  },
  {
    title: 'Users & Permissions',
    href: '/docs/users',
    icon: Users,
  },
  {
    title: 'Security',
    href: '/docs/security',
    icon: Shield,
  },
  {
    title: 'Customization',
    href: '/docs/customization',
    icon: Palette,
  },
  {
    title: 'Deployment',
    href: '/docs/deployment',
    icon: Package,
    children: [
      { title: 'Overview', href: '/docs/deployment' },
      { title: 'Docker', href: '/docs/deployment/docker' },
      { title: 'Exposing to Internet', href: '/docs/deployment/expose' },
      { title: 'Upgrading', href: '/docs/deployment/upgrading' },
    ],
  },
  {
    title: 'Minecraft Plugins',
    href: '/docs/plugins',
    icon: Puzzle,
  },
  {
    title: 'API Reference',
    href: '/docs/api',
    icon: FileText,
  },
  {
    title: 'Snapshots & Recovery',
    href: '/docs/backups',
    icon: HardDrive,
  },
  {
    title: 'Performance Tuning',
    href: '/docs/performance',
    icon: Gauge,
  },
  {
    title: 'Networking Guide',
    href: '/docs/networking',
    icon: Network,
  },
  {
    title: 'Auto-Scaling',
    href: '/docs/auto-scaling',
    icon: Scale,
  },
  {
    title: 'Observability & Cron',
    href: '/docs/observability',
    icon: Activity,
  },
  {
    title: 'Troubleshooting',
    href: '/docs/troubleshooting',
    icon: Wrench,
  },
  {
    title: 'FAQ',
    href: '/docs/faq',
    icon: HelpCircle,
  },
  {
    title: 'Legal',
    href: '/docs/legal',
    icon: Scale,
    children: [
      { title: 'Overview', href: '/docs/legal' },
      { title: 'Terms of Service', href: '/docs/legal/terms' },
      { title: 'Privacy Policy', href: '/docs/legal/privacy' },
      { title: 'Licenses', href: '/docs/legal/licenses' },
    ],
  },
]

function isEditableElement(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) {
    return false
  }
  const tag = target.tagName
  return (
    tag === 'INPUT' ||
    tag === 'TEXTAREA' ||
    tag === 'SELECT' ||
    target.isContentEditable
  )
}

// Sidebar component - extracted to avoid re-creation during render
interface DocsSidebarProps {
  pathname: string | null
  isAuthenticated: boolean
  onLinkClick: () => void
  searchQuery: string
  onSearchChange: (value: string) => void
  searchInputRef: React.RefObject<HTMLInputElement | null>
}

function DocsSidebar({
  pathname,
  isAuthenticated,
  onLinkClick,
  searchQuery,
  onSearchChange,
  searchInputRef,
}: DocsSidebarProps) {
  const isActive = (href: string) => {
    if (href === '/docs') return pathname === '/docs'
    return pathname?.startsWith(href)
  }

  const trimmedQuery = searchQuery.trim()
  const isSearching = trimmedQuery.length > 0
  const searchResults = useMemo(
    () => (isSearching ? searchDocs(trimmedQuery) : []),
    [isSearching, trimmedQuery],
  )

  const handleClearSearch = useCallback(() => {
    onSearchChange('')
    searchInputRef.current?.focus()
  }, [onSearchChange, searchInputRef])

  const handleSearchKeyDown = useCallback(
    (event: React.KeyboardEvent<HTMLInputElement>) => {
      if (event.key === 'Escape' && searchQuery.length > 0) {
        event.preventDefault()
        event.stopPropagation()
        onSearchChange('')
      }
    },
    [onSearchChange, searchQuery.length],
  )

  return (
    <div className="flex h-full flex-col">
      <div className="docs-sidebar-header">
        <Link href="/docs" className="docs-sidebar-brand">
          <BookOpen aria-hidden />
          <span>Docs</span>
        </Link>
        <div className="docs-sidebar-header-actions">
          <ThemeToggle />
          <Link
            href={isAuthenticated ? '/dashboard' : '/login'}
            className="docs-sidebar-action"
          >
            <ChevronLeft className="h-3 w-3" aria-hidden />
            {isAuthenticated ? 'Dashboard' : 'Login'}
          </Link>
        </div>
      </div>

      <div className="docs-search">
        <div className="docs-search__input-wrap">
          <Search className="docs-search__icon" aria-hidden />
          <input
            ref={searchInputRef}
            type="text"
            role="searchbox"
            value={searchQuery}
            onChange={(event) => onSearchChange(event.target.value)}
            onKeyDown={handleSearchKeyDown}
            placeholder="Search docs..."
            aria-label="Search documentation"
            className="docs-search__input"
          />
          {searchQuery.length > 0 ? (
            <button
              type="button"
              onClick={handleClearSearch}
              aria-label="Clear search"
              className="docs-search__clear"
            >
              <X className="h-3.5 w-3.5" aria-hidden />
            </button>
          ) : (
            <kbd className="docs-search__kbd" aria-hidden="true">
              /
            </kbd>
          )}
        </div>
      </div>

      <div className="docs-sidebar-nav-scroll scrollbar-thin">
        {isSearching ? (
          <div className="docs-search__results" aria-live="polite">
            {searchResults.length > 0 ? (
              <>
                <div className="docs-search__meta">
                  {searchResults.length} {searchResults.length === 1 ? 'result' : 'results'}
                </div>
                <ul className="docs-search__list" aria-label="Search results">
                  {searchResults.map((entry) => (
                    <li key={entry.href}>
                      <Link
                        href={entry.href}
                        data-active={pathname === entry.href ? 'true' : undefined}
                        className="docs-search__item"
                        onClick={onLinkClick}
                      >
                        <div className="docs-search__item-head">
                          <span className="docs-search__item-title">{entry.title}</span>
                          <span className="docs-search__badge">{entry.section}</span>
                        </div>
                        <span className="docs-search__item-desc">{entry.description}</span>
                      </Link>
                    </li>
                  ))}
                </ul>
              </>
            ) : (
              <div className="docs-search__empty">
                <Search className="h-5 w-5" aria-hidden />
                <p className="docs-search__empty-title">
                  No docs found for &ldquo;{trimmedQuery}&rdquo;
                </p>
                <p className="docs-search__empty-hint">
                  Try keywords like &ldquo;docker&rdquo;, &ldquo;daemon&rdquo;, &ldquo;api&rdquo;, or &ldquo;setup&rdquo;.
                </p>
                <button
                  type="button"
                  onClick={handleClearSearch}
                  className="docs-search__empty-reset"
                >
                  Reset search
                </button>
              </div>
            )}
          </div>
        ) : (
          <nav className="docs-sidebar-nav" aria-label="Documentation">
            {navigation.map((item) => (
              <div key={item.href} className="docs-nav-group">
                <Link
                  href={item.href}
                  data-active={isActive(item.href) && !item.children ? 'true' : undefined}
                  className="docs-nav-item"
                  onClick={onLinkClick}
                >
                  <item.icon aria-hidden />
                  <span className="min-w-0 truncate">{item.title}</span>
                </Link>
                {item.children && (
                  <div className="docs-nav-children">
                    {item.children.map((child) => (
                      <Link
                        key={child.href}
                        href={child.href}
                        data-active={pathname === child.href ? 'true' : undefined}
                        className="docs-nav-child"
                        onClick={onLinkClick}
                      >
                        {child.title}
                      </Link>
                    ))}
                  </div>
                )}
              </div>
            ))}
          </nav>
        )}
      </div>

      <div className="docs-sidebar-footer">
        <p>Author: {CREDITS_INFO.developer.name}</p>
        <CopyrightFooter variant="inline" showInfoButton className="text-muted-foreground text-xs" />
      </div>
    </div>
  )
}

export default function DocsLayout({ children }: { children: React.ReactNode }) {
  const pathname = usePathname()
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [searchQuery, setSearchQuery] = useState('')
  const searchInputRef = useRef<HTMLInputElement | null>(null)

  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && sidebarOpen) {
        setSidebarOpen(false)
        return
      }
      if (
        event.key === '/' &&
        !event.ctrlKey &&
        !event.metaKey &&
        !event.altKey &&
        !isEditableElement(event.target)
      ) {
        event.preventDefault()
        searchInputRef.current?.focus()
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('keydown', handleKeyDown)
    }
  }, [sidebarOpen])

  // Callback for sidebar link clicks
  const handleSidebarLinkClick = useCallback(() => {
    setSidebarOpen(false)
  }, [])

  return (
    <div className="docs-shell">
      <header className="docs-mobile-bar">
        <Button
          variant="outline"
          size="icon"
          onClick={() => setSidebarOpen((open) => !open)}
          className="h-9 w-9 border-border bg-card text-foreground"
          aria-label="Toggle documentation menu"
          aria-expanded={sidebarOpen}
          aria-controls="docs-sidebar-drawer"
        >
          {sidebarOpen ? <X className="h-5 w-5" /> : <Menu className="h-5 w-5" />}
        </Button>
        <Link href="/docs" className="docs-sidebar-brand">
          <BookOpen aria-hidden />
          <span className="truncate">Documentation</span>
        </Link>
        <div className="docs-sidebar-header-actions ml-auto">
          <ThemeToggle />
          <Link
            href={isAuthenticated ? '/dashboard' : '/login'}
            className="docs-sidebar-action"
          >
            <ChevronLeft className="h-3 w-3" aria-hidden />
            {isAuthenticated ? 'Dashboard' : 'Login'}
          </Link>
        </div>
      </header>

      {sidebarOpen && (
        <button
          type="button"
          aria-label="Close documentation menu"
          className="fixed inset-0 z-40 bg-black/50 lg:hidden border-0 p-0 cursor-default"
          onClick={() => setSidebarOpen(false)}
        />
      )}

      <aside
        id="docs-sidebar-drawer"
        className={cn(
          'docs-sidebar',
          sidebarOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0',
        )}
      >
        <DocsSidebar
          pathname={pathname}
          isAuthenticated={isAuthenticated}
          onLinkClick={handleSidebarLinkClick}
          searchQuery={searchQuery}
          onSearchChange={setSearchQuery}
          searchInputRef={searchInputRef}
        />
      </aside>

      <main className="docs-main">
        <div className="docs-article">
          {children}
        </div>
      </main>
    </div>
  )
}
