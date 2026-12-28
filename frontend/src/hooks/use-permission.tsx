'use client'

import { useEffect } from 'react'
import { useRouter } from 'next/navigation'
import { useQuery } from '@tanstack/react-query'
import { useAuthStore } from '@/stores/auth'
import { redirectToError, api } from '@/lib/api'
import { AppLoader } from '@/components/app-loader'

type Permission = string
type Role = string // Now supports any role name

// Fallback hierarchy for backwards compatibility
const DEFAULT_ROLE_HIERARCHY: Record<string, number> = {
  admin: 100,
  developer: 75,
  operator: 50,
  viewer: 25,
}

interface UsePermissionOptions {
  requiredRole?: Role
  requiredPermission?: Permission
  requiredPermissions?: Permission[]
  requireAll?: boolean // For multiple permissions: true = AND, false = OR
  redirectOnFail?: boolean
}

interface PermissionResult {
  hasAccess: boolean
  isLoading: boolean
  user: ReturnType<typeof useAuthStore.getState>['user']
  checkPermission: (permission: Permission) => boolean
  checkRole: (role: Role) => boolean
}

export function usePermission(options: UsePermissionOptions = {}): PermissionResult {
  const router = useRouter()
  const user = useAuthStore((state) => state.user)
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)
  const isHydrated = useAuthStore((state) => state.isHydrated)
  
  const {
    requiredRole,
    requiredPermission,
    requiredPermissions,
    requireAll = true,
    redirectOnFail = false,
  } = options

  const canReadRoles =
    user?.role === 'admin' ||
    Boolean(user?.permissions?.includes('*')) ||
    Boolean(user?.permissions?.includes('settings.read'))

  const shouldFetchRoles = isAuthenticated && Boolean(requiredRole) && canReadRoles

  const rolesQuery = useQuery({
    queryKey: ['roles'],
    queryFn: async () => {
      const response = await api.get('/api/roles')
      return response.data.data as Array<{ id: string; slug: string; hierarchy: number }>
    },
    staleTime: 5 * 60 * 1000, // Cache for 5 minutes
    enabled: shouldFetchRoles,
  })
  
  const roleHierarchy: Record<string, number> = rolesQuery.data
    ? Object.fromEntries(rolesQuery.data.map(r => [r.slug, r.hierarchy]))
    : DEFAULT_ROLE_HIERARCHY
  
  const checkRole = (role: Role): boolean => {
    if (!user?.role) return false
    const userRoleLevel = roleHierarchy[user.role] || 0
    const requiredRoleLevel = roleHierarchy[role] || 0
    return userRoleLevel >= requiredRoleLevel
  }
  
  const checkPermission = (permission: Permission): boolean => {
    if (!user?.permissions) return false
    // Admin has all permissions
    if (user.role === 'admin') return true
    if (user.permissions.includes('*')) return true
    return user.permissions.includes(permission)
  }
  
  const hasRoleAccess = !requiredRole || checkRole(requiredRole)
  
  let hasPermissionAccess = true
  if (requiredPermission) {
    hasPermissionAccess = checkPermission(requiredPermission)
  }
  if (requiredPermissions && requiredPermissions.length > 0) {
    if (requireAll) {
      hasPermissionAccess = requiredPermissions.every(checkPermission)
    } else {
      hasPermissionAccess = requiredPermissions.some(checkPermission)
    }
  }
  
  const hasAccess = isAuthenticated && hasRoleAccess && hasPermissionAccess
  const isLoading = !isHydrated || (shouldFetchRoles && rolesQuery.isLoading)
  
  useEffect(() => {
    if (isLoading || !redirectOnFail) return
    
    if (!isAuthenticated) {
      const currentPath = typeof window !== 'undefined' ? window.location.pathname : ''
      router.push(`/login?redirect=${encodeURIComponent(currentPath)}&reason=unauthorized`)
      return
    }
    
    if (!hasAccess) {
      const currentPath = typeof window !== 'undefined' ? window.location.pathname : ''
      redirectToError('forbidden', {
        path: currentPath,
        role: requiredRole,
        permission: requiredPermission || requiredPermissions?.join(', '),
      })
    }
  }, [isLoading, isAuthenticated, hasAccess, redirectOnFail, router, requiredRole, requiredPermission, requiredPermissions])
  
  return {
    hasAccess,
    isLoading,
    user,
    checkPermission,
    checkRole,
  }
}

// Component wrapper for permission-based rendering
interface RequirePermissionProps {
  children: React.ReactNode
  fallback?: React.ReactNode
  role?: Role
  permission?: Permission
  permissions?: Permission[]
  requireAll?: boolean
}

export function RequirePermission({
  children,
  fallback = null,
  role,
  permission,
  permissions,
  requireAll = true,
}: RequirePermissionProps) {
  const { hasAccess, isLoading } = usePermission({
    requiredRole: role,
    requiredPermission: permission,
    requiredPermissions: permissions,
    requireAll,
    redirectOnFail: false,
  })
  
  if (isLoading) return null
  if (!hasAccess) return <>{fallback}</>
  return <>{children}</>
}

// HOC for protecting pages
export function withPermission<P extends object>(
  Component: React.ComponentType<P>,
  options: UsePermissionOptions
) {
  return function ProtectedComponent(props: P) {
    const { hasAccess, isLoading } = usePermission({
      ...options,
      redirectOnFail: true,
    })
    
    if (isLoading) {
      return (
        <div className="min-h-screen bg-[var(--ae-bg-canvas)] flex items-center justify-center">
          <AppLoader size="lg" />
        </div>
      )
    }
    
    if (!hasAccess) {
      return null // Will redirect
    }
    
    return <Component {...props} />
  }
}
