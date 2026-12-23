export const RECENT_SERVERS_LIMIT = 5

export interface RecentServer {
  id: string
  name: string
}

export function touchRecentServers(items: RecentServer[], next: RecentServer): RecentServer[] {
  const rest = items.filter((item) => item.id !== next.id)
  return [{ id: next.id, name: next.name }, ...rest].slice(0, RECENT_SERVERS_LIMIT)
}

export function removeRecentServer(items: RecentServer[], id: string): RecentServer[] {
  return items.filter((item) => item.id !== id)
}

export function serverIdFromPath(pathname: string): string | null {
  const match = pathname.match(/^\/servers\/([^/]+)/)
  if (!match) return null
  if (match[1] === 'multi-console') return null
  return match[1]
}

export function isRecentServerActive(pathname: string, serverId: string): boolean {
  return pathname === `/servers/${serverId}` || pathname.startsWith(`/servers/${serverId}/`)
}

export function isServersParentActive(
  pathname: string,
  recentIds: string[],
  recentsVisible: boolean,
): boolean {
  if (pathname === '/servers' || pathname.startsWith('/servers/multi-console')) {
    return true
  }
  const serverId = serverIdFromPath(pathname)
  if (!serverId) {
    return pathname === '/servers' || pathname.startsWith('/servers/')
  }
  if (recentsVisible && recentIds.includes(serverId)) {
    return false
  }
  return true
}
