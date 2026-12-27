'use client'

import Link from 'next/link'
import Image from 'next/image'
import { useMemo, useState } from 'react'
import { usePathname, useRouter } from 'next/navigation'
import { useQueryClient } from '@tanstack/react-query'
import {
  BookOpen,
  Boxes,
  Globe,
  LogOut,
  Server,
  User,
  Users,
  Wrench,
} from 'lucide-react'
import { PRODUCT_NAME_SHORT } from '@aelion/shared'
import { AelionLogo } from '@/components/aelion-logo'
import { BugReporter } from '@/components/bug-reporter'
import { LanguageSwitcher } from '@/components/language-switcher'
import { ThemeToggle } from '@/components/theme-toggle'
import { SystemHealthIndicator } from '@/components/layout/system-health-indicator'
import { GlobalJobsDrawer } from '@/components/layout/global-jobs-drawer'
import { openCommandPalette } from '@/components/layout/command-palette'
import {
  canAccessNavItem,
  hasAnyAdminPermission,
  hasPermission,
  horizonNavigation,
  mobileDockNavigation,
  mobileSheetNavigation,
} from '@/components/layout/navigation-config'
import {
  ActionButton,
  Avatar,
  AvatarFallback,
  AvatarImage,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  HorizonBar,
  MobileDock,
  MobileNavSheet,
  TooltipProvider,
  VantageDeck,
  type HorizonNavItem,
  type MobileDockItem,
  type MobileNavSheetSection,
} from '@/ui'
import { canReadJobs, openJobsDrawer } from '@/lib/jobs-ui'
import { disconnectRpc } from '@/lib/rpc'
import { useT, type MessageKey } from '@/lib/i18n'
import { getUserRoleName } from '@/lib/user-role'
import { getAssetUrl } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth'
import { useBrandingSettings } from '@/stores/runtime-settings'
import { useRecentServersStore } from '@/stores/recent-servers'
import { useUnsavedChangesStore } from '@/stores/unsaved-changes'

const NAV_LABEL_BY_HREF: Record<string, MessageKey> = {
  '/dashboard': 'nav.overview',
  '/servers': 'nav.servers',
  '/players': 'nav.players',
  '/nodes': 'nav.nodes',
  '/groups': 'nav.groups',
  '/templates': 'nav.templates',
  '/users': 'nav.users',
  '/admin': 'nav.administration',
  '/docs': 'nav.documentation',
}

function isRouteActive(pathname: string, href: string): boolean {
  return pathname === href || pathname.startsWith(`${href}/`)
}

export function LayoutSidebar({ children }: { children: React.ReactNode }) {
  const pathname = usePathname()
  const router = useRouter()
  const queryClient = useQueryClient()
  const t = useT()
  const user = useAuthStore((state) => state.user)
  const logout = useAuthStore((state) => state.logout)
  const branding = useBrandingSettings()
  const tryNavigate = useUnsavedChangesStore((state) => state.tryNavigate)
  const recentsByUser = useRecentServersStore((state) => state.byUserId)
  const { siteName, logoUrl } = branding
  const [isMobileMenuOpen, setIsMobileMenuOpen] = useState(false)

  const showAdminAccess = hasAnyAdminPermission(user)
  const canReadServers = hasPermission(user, 'servers.read')
  const canReadUsers = hasPermission(user, 'users.read')
  const showJobsAccess = canReadJobs(user)
  const userId = user?.id
  const recents = useMemo(
    () => (canReadServers && userId ? (recentsByUser[userId] ?? []) : []),
    [canReadServers, userId, recentsByUser],
  )

  const handleLogout = async () => {
    disconnectRpc()
    queryClient.clear()
    await logout()
    router.push('/login')
  }

  const handleNavClick = (event: React.MouseEvent<HTMLAnchorElement>, href: string) => {
    if (!tryNavigate(href)) {
      event.preventDefault()
    } else {
      setIsMobileMenuOpen(false)
    }
  }

  const horizonItems = useMemo<HorizonNavItem[]>(
    () =>
      horizonNavigation
        .filter((item) => !item.disabled && canAccessNavItem(user, item))
        .map((item) => {
          const labelKey = NAV_LABEL_BY_HREF[item.href]
          return {
            id: item.href,
            label: labelKey ? t(labelKey) : item.name,
            href: item.href,
            active: isRouteActive(pathname, item.href),
          }
        }),
    [user, pathname, t],
  )

  const dockItems = useMemo<MobileDockItem[]>(
    () =>
      mobileDockNavigation
        .filter((item) => !item.disabled && canAccessNavItem(user, item))
        .map((item) => {
          const labelKey = NAV_LABEL_BY_HREF[item.href]
          return {
            id: item.href,
            label: labelKey ? t(labelKey) : item.name,
            href: item.href,
            icon: item.icon,
            active: isRouteActive(pathname, item.href),
          }
        }),
    [user, pathname, t],
  )

  const sheetSections = useMemo<MobileNavSheetSection[]>(() => {
    const secondaryItems = mobileSheetNavigation
      .filter((item) => !item.disabled && canAccessNavItem(user, item))
      .map((item) => {
        const labelKey = NAV_LABEL_BY_HREF[item.href]
        return {
          id: item.href,
          label: labelKey ? t(labelKey) : item.name,
          href: item.href,
          icon: item.icon,
          active: isRouteActive(pathname, item.href),
        }
      })

    const sections: MobileNavSheetSection[] = []
    if (secondaryItems.length > 0) {
      sections.push({ id: 'domains', title: t('nav.section.platform'), items: secondaryItems })
    }

    if (recents.length > 0) {
      sections.push({
        id: 'recent-servers',
        title: t('nav.section.recentServers'),
        items: recents.map((srv) => ({
          id: `recent-${srv.id}`,
          label: srv.name,
          href: `/servers/${srv.id}`,
          icon: Server,
          active: pathname === `/servers/${srv.id}`,
        })),
      })
    }

    const accountItems: MobileNavSheetSection['items'] = [
      ...(showJobsAccess
        ? [
            {
              id: 'jobs',
              label: t('nav.backgroundJobs'),
              icon: Boxes,
              onClick: () => openJobsDrawer(),
            },
          ]
        : []),
      {
        id: 'account',
        label: t('nav.accountSettings'),
        href: '/account',
        icon: User,
        active: isRouteActive(pathname, '/account'),
      },
      {
        id: 'sign-out',
        label: t('nav.signOut'),
        icon: LogOut,
        tone: 'fault' as const,
        onClick: () => {
          void handleLogout()
        },
      },
    ]

    sections.push({ id: 'account', title: t('nav.section.account'), items: accountItems })
    return sections
    // eslint-disable-next-line react-hooks/exhaustive-deps -- handleLogout is stable per render
  }, [user, pathname, recents, showJobsAccess, t])

  const displayName =
    user?.firstName && user?.lastName
      ? `${user.firstName} ${user.lastName}`
      : user?.firstName || user?.username || 'User'

  const brandNode = (
    <Link
      href="/dashboard"
      onClick={(event) => handleNavClick(event, '/dashboard')}
      className="ae-hit-target inline-flex items-center justify-center gap-2 rounded-[var(--ae-radius-sm)] text-[var(--ae-text-primary)] lg:justify-start"
    >
      {logoUrl ? (
        <>
          <Image
            src={logoUrl}
            alt={siteName || PRODUCT_NAME_SHORT}
            width={24}
            height={24}
            className="h-6 w-6 shrink-0 rounded-[var(--ae-radius-xs)] object-contain"
          />
          <span className="truncate text-[0.875rem] font-semibold tracking-[-0.015em]">
            {siteName || PRODUCT_NAME_SHORT}
          </span>
        </>
      ) : (
        <>
          <AelionLogo size="sm" variant="icon" />
          <span className="hidden truncate text-[0.875rem] font-semibold tracking-[-0.015em] sm:inline">
            {siteName || PRODUCT_NAME_SHORT}
          </span>
        </>
      )}
    </Link>
  )

  const accountMenu = (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          aria-label={t('nav.accountMenuFor', { name: user?.username || displayName })}
          className="ae-hit-target inline-flex h-8 items-center gap-2 rounded-[var(--ae-radius-sm)] border border-transparent px-1.5 text-[var(--ae-text-primary)] transition-[background-color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:border-[var(--ae-border-subtle)] hover:bg-[var(--ae-bg-elevated)]"
        >
          <Avatar className="h-7 w-7 border border-[var(--ae-border-control)]">
            {user?.avatarUrl ? (
              <AvatarImage src={getAssetUrl(user.avatarUrl)} alt={user?.username || ''} />
            ) : null}
            <AvatarFallback className="bg-[var(--ae-bg-elevated)] text-[0.75rem] font-semibold text-[var(--ae-text-primary)]">
              {user?.username?.[0]?.toUpperCase() || 'U'}
            </AvatarFallback>
          </Avatar>
          <span className="sr-only">{user?.username || displayName}</span>
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="w-60 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] text-[var(--ae-text-primary)]"
      >
        <DropdownMenuLabel className="font-normal">
          <div className="flex flex-col space-y-0.5">
            <p className="truncate text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
              {displayName}
            </p>
            <p className="truncate text-[0.75rem] text-[var(--ae-text-muted)]">
              {getUserRoleName(user)}
            </p>
          </div>
        </DropdownMenuLabel>
        <DropdownMenuSeparator />

        <div className="space-y-2.5 px-2 py-1.5">
          <div>
            <p className="mb-1.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
              {t('nav.appearance')}
            </p>
            <ThemeToggle variant="segmented" />
          </div>
          <div>
            <p className="mb-1.5 inline-flex items-center gap-1.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
              <Globe size={12} strokeWidth={1.5} aria-hidden="true" />
              <span>{t('nav.language')}</span>
            </p>
            <LanguageSwitcher variant="segmented" />
          </div>
        </div>

        <DropdownMenuSeparator />

        <DropdownMenuItem asChild>
          <Link href="/account" onClick={(event) => handleNavClick(event, '/account')}>
            <User size={15} strokeWidth={1.5} className="mr-2" aria-hidden="true" />
            {t('nav.accountSettings')}
          </Link>
        </DropdownMenuItem>
        {canReadUsers ? (
          <DropdownMenuItem asChild>
            <Link href="/users" onClick={(event) => handleNavClick(event, '/users')}>
              <Users size={15} strokeWidth={1.5} className="mr-2" aria-hidden="true" />
              {t('nav.users')}
            </Link>
          </DropdownMenuItem>
        ) : null}
        {showAdminAccess ? (
          <DropdownMenuItem asChild>
            <Link href="/admin" onClick={(event) => handleNavClick(event, '/admin')}>
              <Wrench size={15} strokeWidth={1.5} className="mr-2" aria-hidden="true" />
              {t('nav.administration')}
            </Link>
          </DropdownMenuItem>
        ) : null}
        <DropdownMenuItem asChild>
          <Link href="/docs" onClick={(event) => handleNavClick(event, '/docs')}>
            <BookOpen size={15} strokeWidth={1.5} className="mr-2" aria-hidden="true" />
            {t('nav.documentation')}
          </Link>
        </DropdownMenuItem>

        <DropdownMenuSeparator />
        <div className="flex items-center justify-between px-2 py-1">
          <span className="text-[0.75rem] text-[var(--ae-text-muted)]">{t('nav.feedback')}</span>
          <BugReporter variant="minimal" />
        </div>
        <DropdownMenuSeparator />

        <DropdownMenuItem
          onClick={() => void handleLogout()}
          className="text-[var(--ae-status-fault)] focus:text-[var(--ae-status-fault)]"
        >
          <LogOut size={15} strokeWidth={1.5} className="mr-2" aria-hidden="true" />
          {t('nav.signOut')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )

  const routeKey = pathname.split('/')[1] || 'dashboard'

  return (
    <TooltipProvider>
      <VantageDeck
        routeKey={routeKey}
        horizonBar={
          <HorizonBar
            brand={brandNode}
            items={horizonItems}
            onNavigate={handleNavClick}
            onOpenCommand={() => openCommandPalette()}
            vigilSlot={<SystemHealthIndicator />}
            adminHref={showAdminAccess ? '/admin' : null}
            adminActive={isRouteActive(pathname, '/admin')}
            jobsSlot={<GlobalJobsDrawer variant="sidebar" />}
            accountSlot={accountMenu}
            mobileMenuOpen={isMobileMenuOpen}
            onMobileMenuToggle={() => setIsMobileMenuOpen((open) => !open)}
            mobileMenuLabel={t('nav.toggleMenu')}
            primaryNavLabel={t('nav.primaryLabel')}
            searchLabel={t('nav.search')}
            searchAriaLabel={t('nav.searchShortcut')}
            openSearchLabel={t('nav.openSearch')}
            adminLabel={t('nav.administration')}
            mobileActionsSlot={
              showJobsAccess ? (
                <ActionButton
                  variant="ghost"
                  size="icon"
                  className="h-11 w-11"
                  aria-label={t('nav.openBackgroundJobs')}
                  onClick={() => openJobsDrawer()}
                >
                  <Boxes size={18} strokeWidth={1.5} aria-hidden="true" />
                </ActionButton>
              ) : undefined
            }
          />
        }
        mobileDock={
          <MobileDock
            items={dockItems}
            ariaLabel={t('nav.mobileLabel')}
            onNavigate={handleNavClick}
          />
        }
        mobileNavSheet={
          <MobileNavSheet
            open={isMobileMenuOpen}
            onClose={() => setIsMobileMenuOpen(false)}
            title={siteName || PRODUCT_NAME_SHORT}
            sections={sheetSections}
            onNavigate={handleNavClick}
            secondaryNavLabel={t('nav.secondaryLabel')}
            closeOverlayLabel={t('nav.closeOverlay')}
            closeMenuLabel={t('nav.closeMenu')}
            footer={
              <div className="space-y-2.5">
                <div className="flex items-center justify-between">
                  <span className="text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                    {t('nav.appearance')}
                  </span>
                  <BugReporter variant="minimal" />
                </div>
                <ThemeToggle variant="segmented" />
                <div className="space-y-1">
                  <span className="inline-flex items-center gap-1.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                    <Globe size={12} strokeWidth={1.5} aria-hidden="true" />
                    <span>{t('nav.language')}</span>
                  </span>
                  <LanguageSwitcher variant="segmented" />
                </div>
              </div>
            }
          />
        }
      >
        {children}
      </VantageDeck>
    </TooltipProvider>
  )
}
