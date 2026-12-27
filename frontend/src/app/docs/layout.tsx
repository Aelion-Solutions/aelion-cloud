'use client'

import { useState, useEffect, useCallback, useMemo, useRef } from 'react'
import Link from 'next/link'
import { usePathname } from 'next/navigation'
import { AelionLogo } from '@/components/aelion-logo'
import { ThemeToggle } from '@/components/theme-toggle'
import { useMounted } from '@/hooks/use-mounted'
import { useAuthStore } from '@/stores/auth'
import { CREDITS_INFO } from '@/lib/constants'
import { CopyrightFooter } from '@/components/copyright-footer'
import {
  ActionButton,
  ContextRail,
  HorizonBar,
  Keycap,
  Sightline,
  Tag,
  VantageDeck,
  type ContextRailSection,
  type HorizonNavItem,
} from '@/ui'
import { searchDocs } from './docs-search-index'
import {
  Activity,
  BookOpen,
  Bot,
  Boxes,
  CalendarClock,
  ChevronLeft,
  Cpu,
  FileText,
  Gamepad2,
  Gauge,
  Globe,
  HardDrive,
  HelpCircle,
  Layers,
  Network,
  Package,
  Palette,
  Puzzle,
  Scale,
  Search,
  Server,
  Settings,
  Shield,
  Terminal,
  Users,
  Wrench,
  X,
  type LucideIcon,
} from 'lucide-react'
import { cn } from '@/lib/utils'

interface NavItem {
  title: string
  href: string
  icon: LucideIcon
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
      { title: 'Templates & Drift', href: '/docs/templates' },
      { title: 'Server Groups', href: '/docs/groups' },
      { title: 'Live Players & Avatars', href: '/docs/players' },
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
    title: 'Operations & Platform',
    href: '/docs/users',
    icon: Shield,
    children: [
      { title: 'Users & Permissions', href: '/docs/users' },
      { title: 'Security', href: '/docs/security' },
      { title: 'Customization', href: '/docs/customization' },
      { title: 'Minecraft Plugins', href: '/docs/plugins' },
      { title: 'Schedules & Alerts', href: '/docs/schedules' },
      { title: 'Snapshots & Recovery', href: '/docs/backups' },
      { title: 'Performance Tuning', href: '/docs/performance' },
      { title: 'Networking Guide', href: '/docs/networking' },
      { title: 'Auto-Scaling', href: '/docs/auto-scaling' },
      { title: 'Observability & Cron', href: '/docs/observability' },
      { title: 'Troubleshooting', href: '/docs/troubleshooting' },
      { title: 'FAQ', href: '/docs/faq' },
    ],
  },
  {
    title: 'Developer & Automation',
    href: '/docs/api',
    icon: Terminal,
    children: [
      { title: 'API Reference', href: '/docs/api' },
      { title: 'CLI (aecli)', href: '/docs/cli' },
      { title: 'MCP Integration', href: '/docs/mcp' },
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

const ICON_BY_HREF: Record<string, LucideIcon> = {
  '/docs/templates': Layers,
  '/docs/groups': Boxes,
  '/docs/players': Gamepad2,
  '/docs/users': Users,
  '/docs/security': Shield,
  '/docs/customization': Palette,
  '/docs/plugins': Puzzle,
  '/docs/schedules': CalendarClock,
  '/docs/api': FileText,
  '/docs/cli': Terminal,
  '/docs/mcp': Bot,
  '/docs/backups': HardDrive,
  '/docs/performance': Gauge,
  '/docs/networking': Network,
  '/docs/auto-scaling': Scale,
  '/docs/observability': Activity,
  '/docs/troubleshooting': Wrench,
  '/docs/faq': HelpCircle,
}

function normalizeDocsPathname(pathname: string | null): string {
  if (!pathname) return '/docs'
  return pathname.length > 1 && pathname.endsWith('/') ? pathname.slice(0, -1) : pathname
}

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

interface DocsSearchBoxProps {
  query: string
  onChange: (value: string) => void
  inputRef?: React.RefObject<HTMLInputElement | null>
}

function DocsSearchBox({ query, onChange, inputRef }: DocsSearchBoxProps) {
  const handleClear = useCallback(() => {
    onChange('')
    inputRef?.current?.focus()
  }, [onChange, inputRef])

  const handleKeyDown = useCallback(
    (event: React.KeyboardEvent<HTMLInputElement>) => {
      if (event.key === 'Escape' && query.length > 0) {
        event.preventDefault()
        event.stopPropagation()
        onChange('')
      }
    },
    [onChange, query.length],
  )

  return (
    <div className="relative flex items-center">
      <Search
        size={14}
        strokeWidth={1.5}
        aria-hidden="true"
        className="pointer-events-none absolute left-2.5 text-[var(--ae-text-muted)]"
      />
      <input
        ref={inputRef}
        type="text"
        role="searchbox"
        value={query}
        onChange={(event) => onChange(event.target.value)}
        onKeyDown={handleKeyDown}
        placeholder="Search docs"
        aria-label="Search documentation"
        className={cn(
          'h-8 w-full rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] pl-8 pr-8 text-[0.8125rem] text-[var(--ae-text-primary)] placeholder:text-[var(--ae-text-placeholder)]',
          'transition-[border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
          'hover:border-[var(--ae-border-control-hover)]',
        )}
      />
      {query.length > 0 ? (
        <button
          type="button"
          onClick={handleClear}
          aria-label="Clear search"
          className="absolute right-1.5 inline-flex h-5 w-5 items-center justify-center rounded-[var(--ae-radius-xs)] text-[var(--ae-text-muted)] transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]"
        >
          <X size={13} strokeWidth={1.5} aria-hidden="true" />
        </button>
      ) : (
        <span className="pointer-events-none absolute right-2">
          <Keycap>/</Keycap>
        </span>
      )}
    </div>
  )
}

interface DocsSearchResultsProps {
  query: string
  pathname: string | null
  onReset: () => void
  onSelect: () => void
}

function DocsSearchResults({
  query,
  pathname,
  onReset,
  onSelect,
}: DocsSearchResultsProps) {
  const trimmed = query.trim()
  const results = useMemo(() => searchDocs(trimmed), [trimmed])

  if (results.length === 0) {
    return (
      <div className="flex flex-col items-center gap-2 px-3 py-6 text-center text-[var(--ae-text-muted)]" aria-live="polite">
        <Search size={18} strokeWidth={1.5} aria-hidden="true" />
        <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
          No docs found for &ldquo;{trimmed}&rdquo;
        </p>
        <p className="text-[0.75rem] leading-snug text-[var(--ae-text-secondary)]">
          Try keywords like docker, daemon, api, or setup
        </p>
        <ActionButton variant="outline" size="sm" onClick={onReset}>
          Reset search
        </ActionButton>
      </div>
    )
  }

  return (
    <div className="space-y-2" aria-live="polite">
      <p className="px-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
        {results.length} {results.length === 1 ? 'result' : 'results'}
      </p>
      <ul className="space-y-1" aria-label="Search results">
        {results.map((entry) => {
          const active = pathname === entry.href
          return (
            <li key={entry.href}>
              <Link
                href={entry.href}
                data-active={active ? 'true' : undefined}
                aria-current={active ? 'page' : undefined}
                onClick={onSelect}
                className={cn(
                  'ae-status-row relative flex flex-col gap-1 rounded-[var(--ae-radius-sm)] border py-2 pr-2.5 text-left',
                  'transition-[background-color,border-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  active
                    ? 'border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] pl-5 text-[var(--ae-text-primary)] shadow-xs'
                    : 'border-transparent pl-2.5 text-[var(--ae-text-primary)] hover:border-[var(--ae-border-subtle)] hover:bg-[var(--ae-bg-hover)]',
                )}
              >
                {active ? <Sightline orientation="status-line" tone="accent" /> : null}
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate text-[0.8125rem] font-medium">{entry.title}</span>
                  <Tag tone="neutral" className="shrink-0">
                    {entry.section}
                  </Tag>
                </div>
                <span className="line-clamp-2 text-[0.75rem] leading-snug text-[var(--ae-text-secondary)]">
                  {entry.description}
                </span>
              </Link>
            </li>
          )
        })}
      </ul>
    </div>
  )
}

export default function DocsLayout({ children }: { children: React.ReactNode }) {
  const rawPathname = usePathname()
  const pathname = normalizeDocsPathname(rawPathname)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [searchQuery, setSearchQuery] = useState('')
  const searchInputRef = useRef<HTMLInputElement | null>(null)
  const mounted = useMounted()
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)

  const trimmedQuery = searchQuery.trim()
  const isSearching = trimmedQuery.length > 0

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && drawerOpen) {
        setDrawerOpen(false)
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
  }, [drawerOpen])

  const closeDrawer = useCallback(() => {
    setDrawerOpen(false)
  }, [])

  const resetSearch = useCallback(() => {
    setSearchQuery('')
    searchInputRef.current?.focus()
  }, [])

  const horizonItems = useMemo<HorizonNavItem[]>(() => {
    const current = pathname
    return [
      {
        id: 'overview',
        label: 'Overview',
        href: '/docs',
        active:
          current === '/docs' ||
          current === '/docs/architecture' ||
          current === '/docs/requirements' ||
          current === '/docs/quick-start',
      },
      {
        id: 'setup',
        label: 'Setup',
        href: '/docs/setup',
        active: current.startsWith('/docs/setup'),
      },
      {
        id: 'servers',
        label: 'Servers',
        href: '/docs/servers',
        active:
          current.startsWith('/docs/servers') ||
          current === '/docs/templates' ||
          current === '/docs/groups' ||
          current === '/docs/players',
      },
      {
        id: 'nodes',
        label: 'Nodes',
        href: '/docs/nodes',
        active: current.startsWith('/docs/nodes'),
      },
      {
        id: 'deployment',
        label: 'Deployment',
        href: '/docs/deployment',
        active: current.startsWith('/docs/deployment'),
      },
      {
        id: 'api',
        label: 'API',
        href: '/docs/api',
        active:
          current.startsWith('/docs/api') ||
          current === '/docs/cli' ||
          current === '/docs/mcp',
      },
    ]
  }, [pathname])

  const railSections = useMemo<ContextRailSection[]>(() => {
    return navigation.map((group) => ({
      id: group.href,
      title: group.title,
      items: (group.children ?? [{ title: group.title, href: group.href }]).map((entry) => ({
        id: entry.href,
        label: entry.title,
        href: entry.href,
        icon: ICON_BY_HREF[entry.href] ?? group.icon,
        active: pathname === entry.href,
      })),
    }))
  }, [pathname])

  const railFooter = (
    <div className="flex flex-col items-center gap-1.5 text-center">
      <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
        Author: {CREDITS_INFO.developer.name}
      </p>
      <CopyrightFooter
        variant="inline"
        showInfoButton
        className="text-[0.75rem] text-[var(--ae-text-muted)]"
      />
    </div>
  )

  const brandNode = (
    <Link
      href="/docs"
      className="ae-hit-target inline-flex items-center justify-center gap-2 rounded-[var(--ae-radius-sm)] text-[var(--ae-text-primary)] lg:justify-start"
    >
      <AelionLogo size="sm" variant="icon" />
      <span className="truncate text-[0.875rem] font-medium tracking-[-0.015em]">
        Documentation
      </span>
    </Link>
  )

  const showDashboardBack = mounted && isAuthenticated
  const backHref = showDashboardBack ? '/dashboard' : '/login'
  const backLabel = showDashboardBack ? 'Dashboard' : 'Login'

  const mobileDrawer = drawerOpen ? (
    <div data-slot="docs-mobile-drawer" className="fixed inset-0 z-40 lg:hidden">
      <button
        type="button"
        aria-label="Close documentation menu"
        onClick={closeDrawer}
        className="fixed inset-0 border-0 bg-black/50 p-0 cursor-default"
      />
      <aside
        id="docs-sidebar-drawer"
        aria-label="Documentation navigation"
        className="fixed inset-y-0 left-0 z-50 flex w-[280px] max-w-[85vw] flex-col border-r border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] text-[var(--ae-text-primary)] shadow-xl"
      >
        <div className="flex h-14 shrink-0 items-center justify-between border-b border-[var(--ae-border-subtle)] px-4">
          <div className="flex items-center gap-2 text-[0.9375rem] font-medium">
            <BookOpen size={16} strokeWidth={1.5} aria-hidden="true" className="text-[var(--ae-text-secondary)]" />
            <span>Documentation</span>
          </div>
          <button
            type="button"
            aria-label="Close menu"
            onClick={closeDrawer}
            className="ae-hit-target inline-flex h-11 w-11 items-center justify-center rounded-[var(--ae-radius-sm)] text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]"
          >
            <X size={18} strokeWidth={1.5} aria-hidden="true" />
          </button>
        </div>

        <div className="shrink-0 border-b border-[var(--ae-border-subtle)] p-3">
          <DocsSearchBox query={searchQuery} onChange={setSearchQuery} />
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto px-3 py-3">
          {isSearching ? (
            <DocsSearchResults
              query={searchQuery}
              pathname={pathname}
              onReset={resetSearch}
              onSelect={closeDrawer}
            />
          ) : (
            <nav aria-label="Documentation sections" className="space-y-4">
              {railSections.map((section) => (
                <div key={section.id} className="space-y-0.5">
                  {section.title ? (
                    <p className="px-2.5 pb-1 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      {section.title}
                    </p>
                  ) : null}
                  {section.items.map((item) => {
                    const Icon = item.icon
                    return (
                      <Link
                        key={item.id}
                        href={item.href ?? '/docs'}
                        aria-current={item.active ? 'page' : undefined}
                        data-active={item.active ? 'true' : undefined}
                        onClick={closeDrawer}
                        className={cn(
                          'ae-status-row ae-hit-target relative flex min-h-11 items-center gap-2.5 rounded-[var(--ae-radius-sm)] border pr-2.5 text-[0.9375rem] font-medium',
                          'transition-[background-color,color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                          item.active
                            ? 'border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] pl-5 text-[var(--ae-text-primary)]'
                            : 'border-transparent pl-2.5 text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]',
                        )}
                      >
                        {item.active ? <Sightline orientation="status-line" tone="accent" /> : null}
                        {Icon ? <Icon size={16} strokeWidth={1.5} aria-hidden="true" className="shrink-0" /> : null}
                        <span className="truncate">{item.label}</span>
                      </Link>
                    )
                  })}
                </div>
              ))}
            </nav>
          )}
        </div>

        <div className="shrink-0 space-y-2.5 border-t border-[var(--ae-border-subtle)] p-3">
          <ThemeToggle variant="segmented" />
          {railFooter}
        </div>
      </aside>
    </div>
  ) : null

  return (
    <VantageDeck
      horizonBar={
        <HorizonBar
          brand={brandNode}
          items={horizonItems}
          mobileMenuOpen={drawerOpen}
          onMobileMenuToggle={() => setDrawerOpen((open) => !open)}
          mobileMenuControlsId="docs-sidebar-drawer"
          mobileMenuLabel="Toggle documentation menu"
          accountSlot={
            <div className="flex items-center gap-2">
              <ThemeToggle />
              <ActionButton variant="outline" size="sm" asChild>
                <Link href={backHref}>
                  <ChevronLeft size={14} strokeWidth={1.5} aria-hidden="true" />
                  <span>{backLabel}</span>
                </Link>
              </ActionButton>
            </div>
          }
          mobileActionsSlot={
            <div className="flex items-center gap-1.5">
              <ThemeToggle />
              <ActionButton variant="outline" size="sm" asChild>
                <Link href={backHref}>
                  <ChevronLeft size={14} strokeWidth={1.5} aria-hidden="true" />
                  <span>{backLabel}</span>
                </Link>
              </ActionButton>
            </div>
          }
        />
      }
      mobileNavSheet={mobileDrawer}
      contextRail={
        drawerOpen ? null : (
          <ContextRail
            title="Documentation"
            sections={railSections}
            headerSlot={
              <DocsSearchBox
                query={searchQuery}
                onChange={setSearchQuery}
                inputRef={searchInputRef}
              />
            }
            contentSlot={
              isSearching ? (
                <DocsSearchResults
                  query={searchQuery}
                  pathname={pathname}
                  onReset={resetSearch}
                  onSelect={closeDrawer}
                />
              ) : undefined
            }
            footer={railFooter}
          />
        )
      }
    >
      <article className="mx-auto w-full max-w-[52rem] py-2 lg:py-4">{children}</article>
    </VantageDeck>
  )
}
