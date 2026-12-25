import {
  Server,
  LayoutDashboard,
  Layers,
  Network,
  Users,
  FileCode,
  type LucideIcon,
} from 'lucide-react'

export interface NavItem {
  name: string
  href: string
  icon: LucideIcon
  permission?: string | null
  disabled?: boolean
  adminOnly?: boolean
}

export interface NavSection {
  title?: string
  items: NavItem[]
  adminOnly?: boolean
}

// Dashboard - always visible
const dashboardNavigation: NavItem[] = [
  { name: 'Dashboard', href: '/dashboard', icon: LayoutDashboard, permission: null },
]

// Infrastructure - server management
const infrastructureNavigation: NavItem[] = [
  { name: 'Servers', href: '/servers', icon: Server, permission: 'servers.read' },
  { name: 'Nodes', href: '/nodes', icon: Network, permission: 'nodes.read' },
  { name: 'Game Server Groups', href: '/groups', icon: Layers, permission: 'server_groups.read' },
  { name: 'Templates', href: '/templates', icon: FileCode, permission: 'templates.read' },
]

// Management - user/team management
const managementNavigation: NavItem[] = [
  { name: 'Users', href: '/users', icon: Users, permission: 'users.read' },
]

// All sections for full sidebar view
export const navigationSections: NavSection[] = [
  { items: dashboardNavigation },
  { title: 'Infrastructure', items: infrastructureNavigation },
  { title: 'Management', items: managementNavigation },
]

// Helper to check if user has permission
export function hasPermission(
  user: { role: string; permissions?: string[] } | null, 
  permission: string | null | undefined
): boolean {
  if (!permission) return true
  if (!user) return false
  if (user.role === 'admin') return true
  return user.permissions?.includes(permission) || user.permissions?.includes('*') || false
}

// List of admin-level permissions (for showing admin settings UI - wrench icon)
const ADMIN_SETTINGS_PERMISSIONS = [
  'settings.read', 'settings.update',
  'logs.read', 'logs.audit',
  'jobs.read', 'nodes.update',
  'api_keys.manage_all',
  'users.roles', // Role management is in admin settings
]

// Check if user has ANY admin panel permission (for showing admin settings link/wrench)
export function hasAnyAdminPermission(user: { role: string; permissions?: string[] } | null): boolean {
  if (!user) return false
  if (user.role === 'admin') return true
  if (user.permissions?.includes('*')) return true
  return ADMIN_SETTINGS_PERMISSIONS.some(p => user.permissions?.includes(p))
}
