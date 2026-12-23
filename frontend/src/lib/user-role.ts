type RoleCarrier = {
  role?: string | null
  roleDetails?: {
    id: string
    slug: string
    name: string
    color?: string | null
    hierarchy?: number | null
  } | null
}

export function getUserRoleSlug(user: RoleCarrier | null | undefined): string {
  return user?.roleDetails?.slug || user?.role || 'viewer'
}

export function getUserRoleId(user: RoleCarrier | null | undefined): string | null {
  return user?.roleDetails?.id || null
}

export function getUserRoleName(user: RoleCarrier | null | undefined): string {
  return user?.roleDetails?.name || getUserRoleSlug(user)
}

export function getUserRoleColor(user: RoleCarrier | null | undefined): string | null {
  return user?.roleDetails?.color || null
}
