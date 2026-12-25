'use client'

import { useState, useEffect } from 'react'
import { useRouter } from 'next/navigation'
import { useAuthStore } from '@/stores/auth'
import { usePermission } from '@/hooks/use-permission'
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

// Tab permission requirements
type TabPermission =
  | 'settings.read'
  | 'settings.update'
  | 'logs.read'
  | 'logs.audit'
  | 'jobs.read'
  | 'nodes.update'
  | 'api_keys.manage_all'
  | 'users.roles'

// Navigation items definition with permission requirements (OR-evaluated per tab)
const navItems = [
  { id: 'overview', label: 'Overview', icon: Activity, permissions: ['settings.read'] as readonly TabPermission[] },
  { id: 'branding', label: 'Branding', icon: Palette, permissions: ['settings.read'] as readonly TabPermission[] },
  { id: 'mail', label: 'Mail', icon: Mail, permissions: ['settings.update'] as readonly TabPermission[] },
  { id: 'security', label: 'Security', icon: Shield, permissions: ['settings.update'] as readonly TabPermission[] },
  { id: 'roles', label: 'Roles', icon: Users, permissions: ['users.roles', 'settings.update'] as readonly TabPermission[] },
  { id: 'servers', label: 'Servers', icon: Server, permissions: ['settings.update'] as readonly TabPermission[] },
  { id: 'plugins', label: 'Plugins', icon: Puzzle, permissions: ['settings.update'] as readonly TabPermission[] },
  { id: 'nodes', label: 'Nodes', icon: Network, permissions: ['nodes.update'] as readonly TabPermission[] },
  { id: 'api-keys', label: 'API Keys', icon: Key, permissions: ['api_keys.manage_all'] as readonly TabPermission[] },
  { id: 'jobs', label: 'Jobs', icon: Boxes, permissions: ['jobs.read'] as readonly TabPermission[] },
  { id: 'logs', label: 'Logs', icon: ScrollText, permissions: ['logs.read', 'logs.audit'] as readonly TabPermission[] },
  { id: 'health', label: 'Health', icon: HeartPulse, permissions: ['logs.read'] as readonly TabPermission[] },
  { id: 'backup', label: 'Backup', icon: FileJson, permissions: ['settings.update'] as readonly TabPermission[] },
] as const

type TabId = typeof navItems[number]['id']

export default function SystemConfigurationPage() {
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

  const canAccessNavItem = (item: typeof navItems[number]) =>
    item.permissions.some((permission) => checkPermission(permission))

  const visibleNavItems = navItems.filter(canAccessNavItem)

  const [activeTab, setActiveTab] = useState<TabId>(() => {
    if (typeof window !== 'undefined') {
      const stored = sessionStorage.getItem('settings-tab')
      const storedItem = navItems.find(item => item.id === stored)
      if (storedItem && canAccessNavItem(storedItem)) {
        return stored as TabId
      }
    }
    return visibleNavItems[0]?.id || 'overview'
  })

  const effectiveActiveTab = visibleNavItems.some((item) => item.id === activeTab)
    ? activeTab
    : (visibleNavItems[0]?.id ?? 'overview')

  const [branding, setBranding] = useState<BrandingSettings>(DEFAULT_BRANDING)
  const [mail, setMail] = useState<MailSettings>(DEFAULT_MAIL)
  const [security, setSecurity] = useState<SecuritySettings>(DEFAULT_SECURITY)
  const [serverDefaults, setServerDefaults] = useState<ServerDefaultSettings>(DEFAULT_SERVER_DEFAULTS)

  const handleTabChange = (tab: TabId) => {
    setActiveTab(tab)
    sessionStorage.setItem('settings-tab', tab)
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

  const renderTabContent = () => {
    switch (effectiveActiveTab) {
      case 'overview':
        return <OverviewTab enabled={canReadSettings || canReadLogs} />
      case 'branding':
        return <BrandingTab enabled={canUpdateSettings} />
      case 'mail':
        return <MailTab enabled={canUpdateSettings} />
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
