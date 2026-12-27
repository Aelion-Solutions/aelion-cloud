'use client'

import { Suspense, useState, useEffect, useMemo } from 'react'
import { useRouter } from 'next/navigation'
import {
  Activity,
  Palette,
  Mail,
  Shield,
  Server,
  Network,
  FileJson,
  ScrollText,
  HeartPulse,
  Users,
  Boxes,
  Key,
  Puzzle,
  Bell,
  CalendarClock,
  DownloadCloud,
  type LucideIcon,
} from 'lucide-react'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth'
import { usePermission } from '@/hooks/use-permission'
import { useSessionTab } from '@/hooks/use-session-tab'
import { ADMIN_TABS, type AdminTabId } from '@/components/layout/navigation-config'
import { useT, type MessageKey } from '@/lib/i18n'
import { cn } from '@/lib/utils'
import {
  ContextRail,
  ContextRailSlot,
  PageBand,
  SelectField,
  SkeletonBlock,
  type ContextRailSection,
} from '@/ui'
import {
  OverviewTab,
  BrandingTab,
  MailTab,
  SecurityTab,
  ServerDefaultsTab,
  NodesTab,
  JobsTab,
  BackupTab,
  LogsTab,
  HealthTab,
  RolesTab,
  ApiKeysManagerTab,
  PluginsTab,
  NotificationsTab,
  SchedulesTab,
  UpdatesTab,
  SettingsProvider,
  SettingsSaveBar,
  DEFAULT_BRANDING,
  DEFAULT_MAIL,
  DEFAULT_SECURITY,
  DEFAULT_SERVER_DEFAULTS,
  type BrandingSettings,
  type MailSettings,
  type SecuritySettings,
  type ServerDefaultSettings,
} from './_components'

type TabId = AdminTabId

interface AdminTabMeta {
  id: TabId
  labelKey: MessageKey
  icon: LucideIcon
}

interface AdminGroupDefinition {
  id: string
  titleKey: MessageKey
  items: readonly AdminTabMeta[]
}

const ADMIN_GROUPS: readonly AdminGroupDefinition[] = [
  {
    id: 'cluster',
    titleKey: 'admin.group.cluster',
    items: [
      { id: 'overview', labelKey: 'admin.tab.overview', icon: Activity },
      { id: 'health', labelKey: 'admin.tab.health', icon: HeartPulse },
      { id: 'updates', labelKey: 'admin.tab.updates', icon: DownloadCloud },
      { id: 'jobs', labelKey: 'admin.tab.jobs', icon: Boxes },
    ],
  },
  {
    id: 'operations',
    titleKey: 'admin.group.operations',
    items: [
      { id: 'plugins', labelKey: 'admin.tab.plugins', icon: Puzzle },
      { id: 'notifications', labelKey: 'admin.tab.notifications', icon: Bell },
      { id: 'schedules', labelKey: 'admin.tab.schedules', icon: CalendarClock },
      { id: 'backup', labelKey: 'admin.tab.backup', icon: FileJson },
      { id: 'logs', labelKey: 'admin.tab.logs', icon: ScrollText },
    ],
  },
  {
    id: 'access-security',
    titleKey: 'admin.group.accessSecurity',
    items: [
      { id: 'roles', labelKey: 'admin.tab.roles', icon: Users },
      { id: 'api-keys', labelKey: 'admin.tab.api-keys', icon: Key },
      { id: 'security', labelKey: 'admin.tab.security', icon: Shield },
    ],
  },
  {
    id: 'platform',
    titleKey: 'admin.group.platform',
    items: [
      { id: 'servers', labelKey: 'admin.tab.servers', icon: Server },
      { id: 'nodes', labelKey: 'admin.tab.nodes', icon: Network },
      { id: 'mail', labelKey: 'admin.tab.mail', icon: Mail },
      { id: 'branding', labelKey: 'admin.tab.branding', icon: Palette },
    ],
  },
]

const permissionsByTabId = new Map<TabId, readonly string[]>(
  ADMIN_TABS.map((tab) => [tab.id, tab.permissions]),
)

function AdminPageSkeleton() {
  return (
    <div className="space-y-4 py-4">
      <div className="space-y-2">
        <SkeletonBlock className="h-7 w-44" />
        <SkeletonBlock className="h-4 w-72" />
      </div>
      <SkeletonBlock className="h-64 w-full" radius="md" />
    </div>
  )
}

function SystemConfigurationContent() {
  const t = useT()
  const router = useRouter()
  const user = useAuthStore((state) => state.user)

  const { checkPermission } = usePermission()
  const canReadSettings = checkPermission('settings.read')
  const canUpdateSettings = checkPermission('settings.update')
  const canSystemUpdate = checkPermission('system.update')
  const canReadLogs = checkPermission('logs.read')
  const canViewAudit = checkPermission('logs.audit')
  const canDeleteLogs = checkPermission('logs.delete')
  const canReadJobs = checkPermission('jobs.read')
  const canDeleteJobs = checkPermission('jobs.delete')
  const canDeleteNodes = checkPermission('nodes.delete')
  const canManageAllApiKeys = checkPermission('api_keys.manage_all')
  const canManageBackups = checkPermission('*')

  const hasAnyAdminAccess =
    canReadSettings
    || canUpdateSettings
    || canSystemUpdate
    || canReadLogs
    || canViewAudit
    || canReadJobs
    || canDeleteNodes
    || canManageAllApiKeys
    || canManageBackups

  const visibleGroups = useMemo(
    () =>
      ADMIN_GROUPS.map((group) => ({
        ...group,
        items: group.items.filter((item) => {
          const perms = permissionsByTabId.get(item.id) ?? []
          return perms.some((permission) => checkPermission(permission))
        }),
      })).filter((group) => group.items.length > 0),
    [checkPermission],
  )

  const visibleNavItems = useMemo(
    () => visibleGroups.flatMap((group) => group.items),
    [visibleGroups],
  )

  const visibleTabIds = useMemo(
    () => visibleNavItems.map((item) => item.id),
    [visibleNavItems],
  )

  const defaultTab: TabId = visibleNavItems[0]?.id ?? 'overview'

  const [activeTab, setActiveTab] = useSessionTab('settings-tab', '', defaultTab, {
    allowedTabs: visibleTabIds,
  })

  const effectiveActiveTab: TabId = visibleTabIds.includes(activeTab as TabId)
    ? (activeTab as TabId)
    : defaultTab

  const [branding, setBranding] = useState<BrandingSettings>(DEFAULT_BRANDING)
  const [mail, setMail] = useState<MailSettings>(DEFAULT_MAIL)
  const [security, setSecurity] = useState<SecuritySettings>(DEFAULT_SECURITY)
  const [serverDefaults, setServerDefaults] = useState<ServerDefaultSettings>(DEFAULT_SERVER_DEFAULTS)

  const handleTabChange = (tab: TabId) => {
    setActiveTab(tab)
  }

  const handleImport = (data: {
    branding?: Partial<BrandingSettings>
    mail?: Partial<MailSettings>
    security?: Partial<SecuritySettings>
    serverDefaults?: Partial<ServerDefaultSettings>
  }) => {
    if (data.branding) setBranding((prev) => ({ ...prev, ...data.branding }))
    if (data.mail) setMail((prev) => ({ ...prev, ...data.mail }))
    if (data.security) setSecurity((prev) => ({ ...prev, ...data.security }))
    if (data.serverDefaults) setServerDefaults((prev) => ({ ...prev, ...data.serverDefaults }))
  }

  useEffect(() => {
    if (user && !hasAnyAdminAccess) {
      router.push('/dashboard')
      toast.error("You don't have permission to access administration settings.")
    }
  }, [user, hasAnyAdminAccess, router])

  const railSections: ContextRailSection[] = useMemo(
    () =>
      visibleGroups.map((group) => ({
        id: group.id,
        title: t(group.titleKey),
        items: group.items.map((item) => ({
          id: item.id,
          label: t(item.labelKey),
          icon: item.icon,
          active: effectiveActiveTab === item.id,
          onClick: () => setActiveTab(item.id),
        })),
      })),
    [visibleGroups, effectiveActiveTab, setActiveTab, t],
  )

  const mobileSelectOptions = useMemo(
    () =>
      visibleGroups.flatMap((group) =>
        group.items.map((item) => ({
          value: item.id,
          label: `${t(group.titleKey)} — ${t(item.labelKey)}`,
        })),
      ),
    [visibleGroups, t],
  )

  const contextRailNode = useMemo(
    () => <ContextRail title={t('admin.title')} sections={railSections} />,
    [railSections, t],
  )

  if (!hasAnyAdminAccess) {
    return <AdminPageSkeleton />
  }

  const renderTabContent = () => {
    switch (effectiveActiveTab) {
      case 'overview':
        return <OverviewTab enabled={canReadSettings || canReadLogs} />
      case 'branding':
        return <BrandingTab enabled={canReadSettings || canUpdateSettings} />
      case 'mail':
        return <MailTab enabled={canUpdateSettings} />
      case 'notifications':
        return <NotificationsTab enabled={canUpdateSettings} />
      case 'schedules':
        return <SchedulesTab enabled={canUpdateSettings} />
      case 'security':
        return <SecurityTab enabled={canUpdateSettings} />
      case 'roles':
        return <RolesTab enabled={canReadSettings || canUpdateSettings} />
      case 'servers':
        return <ServerDefaultsTab enabled={canUpdateSettings} />
      case 'plugins':
        return <PluginsTab enabled={canUpdateSettings} />
      case 'nodes':
        return <NodesTab enabled={canUpdateSettings || canDeleteNodes} />
      case 'updates':
        return (
          <UpdatesTab
            enabled={canReadSettings || canUpdateSettings || canSystemUpdate}
            canTriggerUpdate={canSystemUpdate}
          />
        )
      case 'api-keys':
        return <ApiKeysManagerTab enabled={canManageAllApiKeys} />
      case 'jobs':
        return <JobsTab enabled={canReadJobs} canManageJobs={canDeleteJobs} />
      case 'logs':
        return (
          <LogsTab
            enabled={canReadLogs || canViewAudit}
            canReadSystem={canReadLogs}
            canReadAudit={canViewAudit}
            canDeleteLogs={canDeleteLogs}
          />
        )
      case 'health':
        return <HealthTab enabled={canReadLogs} canCleanup={canUpdateSettings} />
      case 'backup':
        return canManageBackups ? (
          <BackupTab
            branding={branding}
            mail={mail}
            security={security}
            serverDefaults={serverDefaults}
            onImport={handleImport}
          />
        ) : null
      default:
        return null
    }
  }

  return (
    <SettingsProvider>
      {/* Mount ONE grouped 224px ContextRail into the VantageDeck shell (zero double sidebar) */}
      <ContextRailSlot>{contextRailNode}</ContextRailSlot>

      <div className="space-y-4 pb-16">
        <PageBand
          title={t('admin.title')}
          description={t('admin.description')}
          className="pb-2"
        />

        {/* Mobile (<1024px) accessible section picker with >=44px touch targets */}
        <div
          data-testid="admin-mobile-nav"
          className="space-y-2.5 lg:hidden"
        >
          <SelectField
            id="admin-section-select"
            aria-label={t('admin.sectionPickerLabel')}
            value={effectiveActiveTab}
            onValueChange={(value) => handleTabChange(value as TabId)}
            options={mobileSelectOptions}
          />

          <nav
            aria-label={t('admin.sectionsNavLabel')}
            className="flex items-center gap-1.5 overflow-x-auto pb-1"
          >
            {visibleNavItems.map((item) => {
              const Icon = item.icon
              const isActive = effectiveActiveTab === item.id
              return (
                <button
                  key={item.id}
                  type="button"
                  data-active={isActive ? 'true' : undefined}
                  aria-current={isActive ? 'page' : undefined}
                  onClick={() => handleTabChange(item.id)}
                  className={cn(
                    'ae-hit-target relative inline-flex min-h-[44px] shrink-0 items-center gap-2 rounded-[var(--ae-radius-sm)] border px-3 text-[0.875rem] font-medium whitespace-nowrap',
                    'transition-[background-color,color,border-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                    isActive
                      ? 'border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs dark:bg-[var(--ae-bg-elevated)]'
                      : 'border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/60 text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]',
                  )}
                >
                  <Icon size={15} strokeWidth={1.5} aria-hidden="true" className="shrink-0" />
                  <span>{t(item.labelKey)}</span>
                </button>
              )
            })}
          </nav>
        </div>

        <div className="min-w-0">{renderTabContent()}</div>
      </div>

      <SettingsSaveBar />
    </SettingsProvider>
  )
}

export default function SystemConfigurationPage() {
  return (
    <Suspense fallback={<AdminPageSkeleton />}>
      <SystemConfigurationContent />
    </Suspense>
  )
}
