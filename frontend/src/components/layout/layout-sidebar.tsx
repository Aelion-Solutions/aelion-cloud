'use client'

import Link from 'next/link'
import Image from 'next/image'
import { AelionLogo } from '@/components/aelion-logo'
import { usePathname, useRouter } from 'next/navigation'
import { useAuthStore } from '@/stores/auth'
import { useBrandingStore } from '@/stores/branding'
import { useUnsavedChangesStore } from '@/stores/unsaved-changes'
import { useUILayoutStore } from '@/stores/ui-layout'
import { useRecentServersStore } from '@/stores/recent-servers'
import { PRODUCT_NAME_SHORT } from '@aelion/shared'
import { Button } from '@/components/ui/button'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { getAssetUrl } from '@/lib/utils'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Settings,
  LogOut,
  Menu,
  X,
  User,
  BookOpen,
  Boxes,
  ChevronLeft,
  ChevronRight,
  Search,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { cn } from '@/lib/utils'
import { ThemeToggle } from '@/components/theme-toggle'
import { Badge } from '@/components/ui/badge'
import { SystemHealthIndicator } from '@/components/layout/system-health-indicator'
import { GlobalJobsDrawer } from '@/components/layout/global-jobs-drawer'
import { BugReporter } from '@/components/bug-reporter'
import { RecentServersNav } from '@/components/layout/recent-servers-nav'
import { canReadJobs, openJobsDrawer } from '@/lib/jobs-ui'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
  TooltipProvider,
} from '@/components/ui/tooltip'
import {
  navigationSections,
  hasPermission,
  hasAnyAdminPermission,
  canAccessNavItem,
  type NavItem,
} from '@/components/layout/navigation-config'
import { openCommandPalette } from '@/components/layout/command-palette'
import { isServersParentActive } from '@/lib/recent-servers'
import { getUserRoleName } from '@/lib/user-role'

export function LayoutSidebar({ children }: { children: React.ReactNode }) {
  const pathname = usePathname()
  const router = useRouter()
  const { user, logout } = useAuthStore()
  const { branding } = useBrandingStore()
  const tryNavigate = useUnsavedChangesStore((state) => state.tryNavigate)
  const compact = useUILayoutStore((state) => state.compact)
  const toggleCompact = useUILayoutStore((state) => state.toggleCompact)
  const recentsByUser = useRecentServersStore((state) => state.byUserId)
  const { siteName, siteDescription, logoUrl } = branding
  const [isMobileMenuOpen, setIsMobileMenuOpen] = useState(false)

  const showAdminAccess = hasAnyAdminPermission(user)
  const canReadServers = hasPermission(user, 'servers.read')
  const showJobsAccess = canReadJobs(user)
  const recents = canReadServers && user?.id ? recentsByUser[user.id] ?? [] : []
  const recentsVisible = !compact
  const recentIds = recents.map((server) => server.id)

  useEffect(() => {
    if (!isMobileMenuOpen) return
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setIsMobileMenuOpen(false)
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('keydown', handleKeyDown)
    }
  }, [isMobileMenuOpen])

  const handleLogout = async () => {
    await logout()
    router.push('/login')
  }

  const handleNavClick = (e: React.MouseEvent<HTMLAnchorElement>, href: string) => {
    if (!tryNavigate(href)) {
      e.preventDefault()
    } else {
      setIsMobileMenuOpen(false)
    }
  }

  const NavLink = ({ item }: { item: NavItem }) => {
    const isServers = item.href === '/servers'
    const isActive = isServers
      ? isServersParentActive(pathname, recentIds, recentsVisible)
      : pathname === item.href || pathname.startsWith(item.href + '/')

    if (item.disabled) {
      return (
        <div
          className={cn(
            'ae-chrome-sidebar__nav-item',
            'text-muted-foreground/50 cursor-not-allowed',
          )}
        >
          <item.icon className="h-4 w-4 shrink-0" />
          <span className="ae-chrome-sidebar__label">{item.name}</span>
          <Badge variant="outline" className="ae-chrome-sidebar__label ml-auto text-[10px] px-1.5 py-0 opacity-50">
            Soon
          </Badge>
        </div>
      )
    }

    const link = (
      <Link
        href={item.href}
        onClick={(e) => handleNavClick(e, item.href)}
        className={cn(
          'ae-chrome-sidebar__nav-item',
          isActive
            ? 'bg-primary text-primary-foreground'
            : 'text-muted-foreground hover:bg-muted hover:text-foreground',
        )}
      >
        <item.icon className="h-4 w-4 shrink-0" />
        <span className="ae-chrome-sidebar__label">{item.name}</span>
      </Link>
    )

    if (!compact) return link

    return (
      <Tooltip>
        <TooltipTrigger asChild>{link}</TooltipTrigger>
        <TooltipContent side="right" sideOffset={8}>
          {item.name}
        </TooltipContent>
      </Tooltip>
    )
  }

  return (
    <TooltipProvider>
    <div className="min-h-screen bg-background">
      <header className="ae-chrome-mobile-bar lg:hidden sticky top-0 z-30 flex h-12 items-center gap-3 border-b bg-background/95 px-4 backdrop-blur supports-[backdrop-filter]:bg-background/80">
        <Button
          variant="outline"
          size="icon"
          className="h-8 w-8 shrink-0"
          aria-label="Toggle navigation menu"
          aria-expanded={isMobileMenuOpen}
          aria-controls="ae-chrome-sidebar"
          onClick={() => setIsMobileMenuOpen((open) => !open)}
        >
          {isMobileMenuOpen ? <X className="h-5 w-5" /> : <Menu className="h-5 w-5" />}
        </Button>
        <div className="flex items-center gap-2 min-w-0">
          {logoUrl ? (
            <>
              <Image
                src={logoUrl}
                alt={siteName || 'Logo'}
                width={24}
                height={24}
                className="h-6 w-6 rounded-md object-contain shrink-0"
              />
              <span className="text-sm font-semibold truncate">{siteName || PRODUCT_NAME_SHORT}</span>
            </>
          ) : (
            <AelionLogo size="sm" showSlogan={false} />
          )}
        </div>
        {showJobsAccess && (
          <Button
            variant="ghost"
            size="icon"
            className="ml-auto h-8 w-8 shrink-0"
            aria-label="Open background jobs"
            onClick={() => openJobsDrawer()}
          >
            <Boxes className="h-4 w-4" />
          </Button>
        )}
      </header>

      <aside
        id="ae-chrome-sidebar"
        className={cn(
          'ae-chrome-sidebar fixed inset-y-0 left-0 z-40 bg-card border-r transform lg:translate-x-0',
          compact && 'ae-chrome-sidebar--compact',
          isMobileMenuOpen ? 'translate-x-0' : '-translate-x-full',
        )}
      >
        <div className="flex flex-col h-full">
          <div className="ae-chrome-sidebar__brand">
            {logoUrl ? (
              <>
                <Image
                  src={logoUrl}
                  alt={siteName || 'Logo'}
                  width={32}
                  height={32}
                  className="h-8 w-8 rounded-md object-contain shrink-0"
                />
                <div className="ae-chrome-sidebar__brand-text flex-1 min-w-0">
                  <h1 className="ae-chrome-sidebar__brand-title truncate">{siteName || PRODUCT_NAME_SHORT}</h1>
                  <p className="ae-chrome-sidebar__brand-subtitle truncate">{siteDescription || 'Server Management'}</p>
                </div>
              </>
            ) : (
              <>
                <span className="ae-chrome-sidebar__logo-full min-w-0">
                  <AelionLogo size="md" showSlogan={false} />
                </span>
                <span className="ae-chrome-sidebar__logo-icon">
                  <AelionLogo size="sm" variant="icon" />
                </span>
              </>
            )}
            <span className="ae-chrome-sidebar__collapse">
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  className="h-8 w-8 shrink-0"
                  onClick={toggleCompact}
                  aria-label={compact ? 'Expand sidebar' : 'Collapse sidebar'}
                >
                  {compact ? <ChevronRight className="h-4 w-4" /> : <ChevronLeft className="h-4 w-4" />}
                </Button>
              </TooltipTrigger>
              <TooltipContent side="right">
                {compact ? 'Expand sidebar' : 'Collapse sidebar'}
              </TooltipContent>
            </Tooltip>
            </span>
          </div>

          <div className="ae-chrome-sidebar__search">
            {compact ? (
              <Tooltip>
                <TooltipTrigger asChild>
                  <button
                    type="button"
                    onClick={() => openCommandPalette()}
                    aria-label="Search (Cmd+K)"
                    className="ae-chrome-sidebar__search-btn"
                  >
                    <Search className="h-4 w-4 shrink-0" />
                    <span className="ae-chrome-sidebar__label flex-1 text-left truncate">Search</span>
                    <kbd className="ae-chrome-sidebar__kbd ae-chrome-sidebar__label">⌘K</kbd>
                  </button>
                </TooltipTrigger>
                <TooltipContent side="right" sideOffset={8}>
                  Search (Cmd+K)
                </TooltipContent>
              </Tooltip>
            ) : (
              <button
                type="button"
                onClick={() => openCommandPalette()}
                aria-label="Search (Cmd+K)"
                className="ae-chrome-sidebar__search-btn"
              >
                <Search className="h-4 w-4 shrink-0" />
                <span className="ae-chrome-sidebar__label flex-1 text-left truncate">Search</span>
                <kbd className="ae-chrome-sidebar__kbd ae-chrome-sidebar__label">⌘K</kbd>
              </button>
            )}
          </div>

          <nav className="ae-chrome-sidebar__nav">
            {navigationSections.map((section, idx) => {
              const visibleItems = section.items.filter((item) =>
                canAccessNavItem(user, item),
              )
              if (visibleItems.length === 0) return null

              return (
                <div key={section.title || idx} className="space-y-0.5">
                  {section.title && (
                    <p className="ae-chrome-sidebar__section-label">
                      {section.title}
                    </p>
                  )}
                  {visibleItems.map((item) => (
                    <div key={item.name}>
                      <NavLink item={item} />
                      {item.href === '/servers' && (
                        <RecentServersNav
                          items={recents}
                          pathname={pathname}
                          onNavigate={handleNavClick}
                        />
                      )}
                    </div>
                  ))}
                </div>
              )
            })}
          </nav>

          <div className="ae-chrome-sidebar__footer">
            <div className="ae-chrome-sidebar__footer-tools flex items-center justify-between mb-2 px-2">
              <SystemHealthIndicator />
              <div className="ae-chrome-sidebar__footer-actions flex items-center gap-1">
                  <GlobalJobsDrawer variant="sidebar" />
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button variant="ghost" size="icon" className="h-8 w-8" asChild>
                        <Link
                          href="/docs"
                          aria-label="Documentation"
                          onClick={(e) => handleNavClick(e, '/docs')}
                        >
                          <BookOpen className="h-4 w-4" />
                        </Link>
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>Documentation</TooltipContent>
                  </Tooltip>
                  <BugReporter variant="minimal" />
                <ThemeToggle />
              </div>
            </div>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" className="ae-chrome-sidebar__user-btn w-full justify-start gap-3 px-3">
                  <Avatar className="h-8 w-8">
                    {user?.avatarUrl && <AvatarImage src={getAssetUrl(user.avatarUrl)} alt={user?.username || ''} />}
                    <AvatarFallback>
                      {user?.username?.[0]?.toUpperCase() || 'U'}
                    </AvatarFallback>
                  </Avatar>
                  <div className="ae-chrome-sidebar__label flex-1 text-left">
                    <p className="text-sm font-medium">
                      {user?.firstName && user?.lastName
                        ? `${user.firstName} ${user.lastName}`
                        : user?.firstName || user?.username || 'User'}
                    </p>
                    <p className="text-xs text-muted-foreground">{getUserRoleName(user)}</p>
                  </div>
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-56">
                <DropdownMenuLabel>My Account</DropdownMenuLabel>
                <DropdownMenuSeparator />
                <DropdownMenuItem asChild>
                  <Link href="/account" onClick={(e) => handleNavClick(e, '/account')}>
                    <User className="mr-2 h-4 w-4" />
                    Account Settings
                  </Link>
                </DropdownMenuItem>
                {showAdminAccess && (
                  <DropdownMenuItem asChild>
                    <Link href="/admin" onClick={(e) => handleNavClick(e, '/admin')}>
                      <Settings className="mr-2 h-4 w-4" />
                      System Configuration
                    </Link>
                  </DropdownMenuItem>
                )}
                <DropdownMenuSeparator />
                <DropdownMenuItem onClick={handleLogout} className="text-destructive">
                  <LogOut className="mr-2 h-4 w-4" />
                  Logout
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>
      </aside>

      {isMobileMenuOpen && (
        <button
          type="button"
          aria-label="Close navigation menu"
          className="fixed inset-0 bg-black/50 z-30 lg:hidden border-0 p-0 cursor-default"
          onClick={() => setIsMobileMenuOpen(false)}
        />
      )}

      <main
        className={cn(
          'ae-chrome-main transition-[padding] duration-200',
          compact ? 'lg:pl-[var(--chrome-sidebar-collapsed)]' : 'lg:pl-[var(--chrome-sidebar-width)]',
        )}
      >
        <div className="ae-chrome-main__content">{children}</div>
      </main>
    </div>
    </TooltipProvider>
  )
}
