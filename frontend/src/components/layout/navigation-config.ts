import {
  Server,
  LayoutDashboard,
  Layers,
  Network,
  Users,
  Gamepad2,
  FileCode,
  Wrench,
  BookOpen,
  type LucideIcon,
} from 'lucide-react'

export interface NavItem {
  name: string
  href: string
  icon: LucideIcon
  permission?: string | null
  adminAccess?: boolean
  disabled?: boolean
  adminOnly?: boolean
}

export interface NavSection {
  title?: string
  items: NavItem[]
  adminOnly?: boolean
}

// Primary HorizonBar segmented domains (<= 6 items so desktop bezel fits cleanly at 1024px)
export const horizonNavigation: NavItem[] = [
  { name: 'Overview', href: '/dashboard', icon: LayoutDashboard, permission: null },
  { name: 'Servers', href: '/servers', icon: Server, permission: 'servers.read' },
  { name: 'Players', href: '/players', icon: Gamepad2, permission: 'servers.read' },
  { name: 'Nodes', href: '/nodes', icon: Network, permission: 'nodes.read' },
  { name: 'Groups', href: '/groups', icon: Layers, permission: 'server_groups.read' },
  { name: 'Templates', href: '/templates', icon: FileCode, permission: 'templates.read' },
]

// Mobile bottom dock: strictly 4 pure primary on-call destinations (ZERO "More" tab)
export const mobileDockNavigation: NavItem[] = [
  { name: 'Overview', href: '/dashboard', icon: LayoutDashboard, permission: null },
  { name: 'Servers', href: '/servers', icon: Server, permission: 'servers.read' },
  { name: 'Players', href: '/players', icon: Gamepad2, permission: 'servers.read' },
  { name: 'Nodes', href: '/nodes', icon: Network, permission: 'nodes.read' },
]

// Mobile navigation sheet secondary domains (triggered via 44x44px menu button in 56px header)
export const mobileSheetNavigation: NavItem[] = [
  { name: 'Groups', href: '/groups', icon: Layers, permission: 'server_groups.read' },
  { name: 'Templates', href: '/templates', icon: FileCode, permission: 'templates.read' },
  { name: 'Users', href: '/users', icon: Users, permission: 'users.read' },
  { name: 'Administration', href: '/admin', icon: Wrench, adminAccess: true },
  { name: 'Documentation', href: '/docs', icon: BookOpen, permission: null },
]

// Dashboard - always visible
const dashboardNavigation: NavItem[] = [
  { name: 'Dashboard', href: '/dashboard', icon: LayoutDashboard, permission: null },
]

// Infrastructure - server management
const infrastructureNavigation: NavItem[] = [
  { name: 'Servers', href: '/servers', icon: Server, permission: 'servers.read' },
  { name: 'Players', href: '/players', icon: Gamepad2, permission: 'servers.read' },
  { name: 'Nodes', href: '/nodes', icon: Network, permission: 'nodes.read' },
  { name: 'Game Server Groups', href: '/groups', icon: Layers, permission: 'server_groups.read' },
  { name: 'Templates', href: '/templates', icon: FileCode, permission: 'templates.read' },
]

// Management - user/team & platform administration
const managementNavigation: NavItem[] = [
  { name: 'Users', href: '/users', icon: Users, permission: 'users.read' },
  { name: 'Administration', href: '/admin', icon: Wrench, adminAccess: true },
]

// All sections for command palette & RBAC navigation consumers
export const navigationSections: NavSection[] = [
  { items: dashboardNavigation },
  { title: 'Infrastructure', items: infrastructureNavigation },
  { title: 'Management', items: managementNavigation },
]

export type AdminTabPermission =
  | '*'
  | 'settings.read'
  | 'settings.update'
  | 'system.update'
  | 'logs.read'
  | 'logs.audit'
  | 'jobs.read'
  | 'nodes.delete'
  | 'api_keys.manage_all'

export const ADMIN_TABS = [
  { id: 'overview', label: 'Overview', permissions: ['settings.read'] },
  { id: 'branding', label: 'Branding', permissions: ['settings.read', 'settings.update'] },
  { id: 'mail', label: 'Mail', permissions: ['settings.update'] },
  { id: 'notifications', label: 'Notifications', permissions: ['settings.update'] },
  { id: 'schedules', label: 'Schedules', permissions: ['settings.update'] },
  { id: 'security', label: 'Security', permissions: ['settings.update'] },
  { id: 'roles', label: 'Roles', permissions: ['settings.read', 'settings.update'] },
  { id: 'servers', label: 'Servers', permissions: ['settings.update'] },
  { id: 'plugins', label: 'Plugins', permissions: ['settings.update'] },
  { id: 'nodes', label: 'Nodes', permissions: ['settings.update', 'nodes.delete'] },
  { id: 'updates', label: 'Updates', permissions: ['settings.read', 'settings.update', 'system.update'] },
  { id: 'api-keys', label: 'API Keys', permissions: ['api_keys.manage_all'] },
  { id: 'jobs', label: 'Jobs', permissions: ['jobs.read'] },
  { id: 'logs', label: 'Logs', permissions: ['logs.read', 'logs.audit'] },
  { id: 'health', label: 'Health', permissions: ['logs.read'] },
  { id: 'backup', label: 'Backup', permissions: ['*'] },
] as const satisfies ReadonlyArray<{
  id: string
  label: string
  permissions: readonly AdminTabPermission[]
}>

export type AdminTabId = (typeof ADMIN_TABS)[number]['id']

// Helper to check if user has permission
export function hasPermission(
  user: { role: string; permissions?: string[] } | null,
  permission: string | null | undefined,
): boolean {
  if (!permission) return true
  if (!user) return false
  if (user.role === 'admin') return true
  return user.permissions?.includes(permission) || user.permissions?.includes('*') || false
}

// List of admin-level permissions (for showing Administration nav & /admin tabs)
const ADMIN_SETTINGS_PERMISSIONS = [
  'settings.read',
  'settings.update',
  'system.update',
  'logs.read',
  'logs.audit',
  'jobs.read',
  'nodes.delete',
  'api_keys.manage_all',
]

// Check if user has ANY admin panel permission
export function hasAnyAdminPermission(
  user: { role: string; permissions?: string[] } | null,
): boolean {
  if (!user) return false
  if (user.role === 'admin') return true
  if (user.permissions?.includes('*')) return true
  return ADMIN_SETTINGS_PERMISSIONS.some((p) => user.permissions?.includes(p))
}

// Unified RBAC check for navigation items & command palette
export function canAccessNavItem(
  user: { role: string; permissions?: string[] } | null,
  item: Pick<NavItem, 'permission' | 'adminAccess'>,
): boolean {
  if (item.adminAccess) {
    return hasAnyAdminPermission(user)
  }
  return hasPermission(user, item.permission)
}

export function getAccessibleAdminTabs(
  user: { role: string; permissions?: string[] } | null,
): Array<(typeof ADMIN_TABS)[number]> {
  return ADMIN_TABS.filter((tab) =>
    tab.permissions.some((permission) => hasPermission(user, permission)),
  )
}
