'use client'

import { Suspense, useState, useEffect, useMemo } from 'react'
import { useRouter } from 'next/navigation'
import { useAuthStore } from '@/stores/auth'
import { usePermission } from '@/hooks/use-permission'
import { useSessionTab } from '@/hooks/use-session-tab'
import { ADMIN_TABS, type AdminTabId } from '@/components/layout/navigation-config'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'
import { toast } from 'sonner'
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
} from 'lucide-react'
import { PageHeader } from '@/components/shell'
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

const tabIcons: Record<AdminTabId, typeof Activity> = {
  overview: Activity,
  branding: Palette,
  mail: Mail,
  notifications: Bell,
  schedules: CalendarClock,
  security: Shield,
  roles: Users,
  servers: Server,
  plugins: Puzzle,
  nodes: Network,
  updates: DownloadCloud,
  'api-keys': Key,
  jobs: Boxes,
  logs: ScrollText,
  health: HeartPulse,
  backup: FileJson,
}

const navItems = ADMIN_TABS.map((tab) => ({
  ...tab,
  icon: tabIcons[tab.id],
}))

type TabId = AdminTabId

function AdminPageSkeleton() {
  return (
    <div className="space-y-3 py-8">
      <Skeleton className="h-7 w-48" />
      <Skeleton className="h-4 w-72" />
      <div className="flex gap-4 pt-4">
        <Skeleton className="h-64 w-48 hidden lg:block" />
        <Skeleton className="h-64 flex-1" />
      </div>
    </div>
  )
}

function SystemConfigurationContent() {
  const router = useRouter()
  const user = useAuthStore((state) => state.user)

  const { checkPermission } = usePermission()
  const canReadSettings = checkPermission('settings.read')
  const canUpdateSettings = checkPermission('settings.update')
  const canManageRoles = checkPermission('users.roles')
  const canReadLogs = checkPermission('logs.read')
  const canViewAudit = checkPermission('logs.audit')
  const canReadJobs = checkPermission('jobs.read')
  const canUpdateNodes = checkPermission('nodes.update')
  const canManageAllApiKeys = checkPermission('api_keys.manage_all')

  const hasAnyAdminAccess =
    canReadSettings
    || canUpdateSettings
    || canManageRoles
    || canReadLogs
    || canViewAudit
    || canReadJobs
    || canUpdateNodes
    || canManageAllApiKeys

  const visibleNavItems = useMemo(
    () => navItems.filter((item) => item.permissions.some((permission) => checkPermission(permission))),
    [checkPermission],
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
    if (data.branding) setBranding(prev => ({ ...prev, ...data.branding }))
    if (data.mail) setMail(prev => ({ ...prev, ...data.mail }))
    if (data.security) setSecurity(prev => ({ ...prev, ...data.security }))
    if (data.serverDefaults) setServerDefaults(prev => ({ ...prev, ...data.serverDefaults }))
  }

  useEffect(() => {
    if (user && !hasAnyAdminAccess) {
      router.push('/dashboard')
      toast.error("You don't have permission to access administration settings.")
    }
  }, [user, hasAnyAdminAccess, router])

  if (!hasAnyAdminAccess) {
    return <AdminPageSkeleton />
  }

  const renderTabContent = () => {
    switch (effectiveActiveTab) {
      case 'overview':
        return <OverviewTab enabled={canReadSettings || canReadLogs} />
      case 'branding':
        return <BrandingTab enabled={canUpdateSettings} />
      case 'mail':
        return <MailTab enabled={canUpdateSettings} />
      case 'notifications':
        return <NotificationsTab enabled={canUpdateSettings} />
      case 'schedules':
        return <SchedulesTab enabled={canUpdateSettings} />
      case 'security':
        return <SecurityTab enabled={canUpdateSettings} />
      case 'roles':
        return <RolesTab enabled={canManageRoles || canUpdateSettings} />
      case 'servers':
        return <ServerDefaultsTab enabled={canUpdateSettings} />
      case 'plugins':
        return <PluginsTab enabled={canUpdateSettings} />
      case 'nodes':
        return <NodesTab enabled={canUpdateNodes} />
      case 'updates':
        return (
          <UpdatesTab
            enabled={canReadSettings || canUpdateSettings}
            canTriggerUpdate={canUpdateSettings}
          />
        )
      case 'api-keys':
        return <ApiKeysManagerTab enabled={canManageAllApiKeys} />
      case 'jobs':
        return <JobsTab enabled={canReadJobs} />
      case 'logs':
        return (
          <LogsTab
            enabled={canReadLogs || canViewAudit}
            canReadSystem={canReadLogs}
            canReadAudit={canViewAudit}
          />
        )
      case 'health':
        return <HealthTab enabled={canReadLogs} />
      case 'backup':
        return (
          <BackupTab
            branding={branding}
            mail={mail}
            security={security}
            serverDefaults={serverDefaults}
            onImport={handleImport}
          />
        )
      default:
        return null
    }
  }

  return (
    <SettingsProvider>
      <div className="space-y-4 pb-16">
        <PageHeader
          title="Administration"
          description="Configure platform settings, security, and operational health."
        />

        <div className="flex flex-col lg:flex-row gap-4 min-h-[calc(100vh-14rem)]">
          <aside className="lg:w-52 shrink-0">
            <div className="sticky top-6">
              <nav className="flex lg:flex-col gap-1 overflow-x-auto lg:overflow-visible pb-1 lg:pb-0">
                {visibleNavItems.map((item) => {
                  const Icon = item.icon
                  const isActive = effectiveActiveTab === item.id

                  return (
                    <Button
                      key={item.id}
                      variant={isActive ? 'secondary' : 'ghost'}
                      size="sm"
                      className={cn(
                        'justify-start h-8 px-2.5 shrink-0',
                        isActive && 'bg-secondary border-l-2 border-primary lg:rounded-l-none',
                      )}
                      onClick={() => handleTabChange(item.id)}
                    >
                      <Icon className={cn(
                        'h-3.5 w-3.5 mr-2 shrink-0',
                        isActive ? 'text-primary' : 'text-muted-foreground',
                      )} />
                      <span className="text-sm">{item.label}</span>
                    </Button>
                  )
                })}
              </nav>
            </div>
          </aside>

          <main className="flex-1 min-w-0">
            {renderTabContent()}
          </main>
        </div>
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
