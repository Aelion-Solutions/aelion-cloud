'use client'

import { useEffect, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  isProxySoftware,
  serverSoftwareFromJSON,
  ServerType,
  type ApiResponse,
  type RestServerGroup,
  type Server as CloudServer,
} from '@aelion/shared'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth'
import { useConnectionStore } from '@/stores/connection'
import {
  SECURITY_NOTICE_DISMISSED_KEY,
  useSecurityNoticeStore,
} from '@/stores/security-notice'
import {
  ActionButton,
  Divider,
  Popover,
  PopoverContent,
  PopoverTrigger,
  StatusMark,
  VigilCapsule,
} from '@/ui'
import {
  AlertTriangle,
  WifiOff,
  Shield,
  Activity,
  XCircle,
  ChevronRight,
  Server,
  Layers,
} from 'lucide-react'
import Link from 'next/link'
import { createDebugHeaders } from '@/lib/debug-request-source'
import { useT } from '@/lib/i18n'
import { normalizeServersFromApi } from '@/lib/server-normalize'
import { buildWorkloadHealthIssues } from '@/lib/workload-health'

interface SystemHealth {
  status: 'healthy' | 'degraded' | 'unhealthy'
  statusIssues?: Array<{ message: string; severity: 'warning' | 'critical'; detail?: string }>
  networkInterfaces?: Array<{ name: string; address: string; family: string }>
}

interface NodeSummary {
  id?: string
  status?: string
  liveStatus?: string
  isConnected?: boolean
}

interface LivePlayersSummary {
  total?: number
  players?: unknown[]
}

// Check if an IP is public (not private/local)
function isPublicIP(ip: string): boolean {
  if (
    ip.startsWith('10.') ||
    ip.startsWith('192.168.') ||
    ip.startsWith('127.') ||
    ip.startsWith('0.') ||
    /^172\.(1[6-9]|2[0-9]|3[0-1])\./.test(ip)
  ) {
    return false
  }
  if (
    ip.startsWith('::1') ||
    ip.startsWith('fe80:') ||
    ip.startsWith('fc') ||
    ip.startsWith('fd')
  ) {
    return false
  }
  if (ip.startsWith('169.254.')) {
    return false
  }
  return true
}

function isProxyServerRecord(srv: unknown): boolean {
  if (!srv || typeof srv !== 'object') return false
  const record = srv as {
    isProxy?: boolean
    software?: unknown
    type?: unknown
  }
  if (record.isProxy === true) return true
  if (record.type === ServerType.PROXY) return true
  if (typeof record.type === 'string' && record.type.toLowerCase() === 'proxy') return true
  if (typeof record.software === 'number') {
    return isProxySoftware(record.software)
  }
  if (typeof record.software === 'string' && record.software.length > 0) {
    return isProxySoftware(serverSoftwareFromJSON(record.software))
  }
  return false
}

export function sumFallbackOnlinePlayers(servers: readonly unknown[] | undefined): number {
  if (!Array.isArray(servers)) return 0
  return servers.reduce<number>((acc, srv) => {
    if (isProxyServerRecord(srv)) return acc
    const record = srv as {
      currentPlayers?: number
      onlinePlayers?: number
      playerCount?: number
    }
    const count = record.currentPlayers ?? record.onlinePlayers ?? record.playerCount ?? 0
    return acc + (typeof count === 'number' && Number.isFinite(count) ? count : 0)
  }, 0)
}

interface HealthIssue {
  id: string
  type: 'warning' | 'critical' | 'info'
  title: string
  description: string
  icon: typeof AlertTriangle
  href?: string
  dismissible?: boolean
}

export function SystemHealthIndicator() {
  const t = useT()
  const user = useAuthStore((state) => state.user)
  const connectionStatus = useConnectionStore((state) => state.status)
  const dismissedForSession = useSecurityNoticeStore((state) => state.dismissedForSession)
  const dismissedPermanently = useSecurityNoticeStore((state) => state.dismissedPermanently)
  const dismissPermanently = useSecurityNoticeStore((state) => state.dismissPermanently)
  const syncFromStorage = useSecurityNoticeStore((state) => state.syncFromStorage)
  const [open, setOpen] = useState(false)

  useEffect(() => {
    syncFromStorage()
    const handleStorage = (event: StorageEvent) => {
      if (event.key === null || event.key === SECURITY_NOTICE_DISMISSED_KEY) {
        syncFromStorage()
      }
    }
    window.addEventListener('storage', handleStorage)
    return () => {
      window.removeEventListener('storage', handleStorage)
    }
  }, [syncFromStorage])

  const isPublicIpDismissed = dismissedForSession || dismissedPermanently

  const canViewHealth =
    user?.role === 'admin' ||
    user?.permissions?.includes('*') ||
    user?.permissions?.some((p) => p.startsWith('logs.') || p.startsWith('settings.'))
  const canReadServers =
    user?.role === 'admin' ||
    user?.permissions?.includes('*') ||
    user?.permissions?.includes('servers.read')
  const canReadGroups =
    user?.role === 'admin' ||
    user?.permissions?.includes('*') ||
    user?.permissions?.includes('server_groups.read')
  const canReadNodes =
    user?.role === 'admin' ||
    user?.permissions?.includes('*') ||
    user?.permissions?.includes('nodes.read')

  const { data: health, isError: healthError, refetch: refetchHealth } = useQuery<SystemHealth>({
    queryKey: ['system-health', 'indicator'],
    queryFn: async () => {
      const response = await api.get('/api/health/system', {
        headers: createDebugHeaders('system-health-indicator'),
      })
      return response.data.data
    },
    enabled: canViewHealth && connectionStatus === 'connected',
    refetchInterval: 180_000,
    staleTime: 90_000,
    retry: 1,
  })

  const { data: servers } = useQuery({
    queryKey: ['servers'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<CloudServer[]>>('/api/servers')
      return normalizeServersFromApi(response.data.data)
    },
    enabled: canViewHealth && canReadServers && connectionStatus === 'connected',
    staleTime: Infinity,
  })

  const { data: groups } = useQuery({
    queryKey: ['groups'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<RestServerGroup[]>>('/api/groups')
      return response.data.data || []
    },
    enabled: canViewHealth && canReadGroups && connectionStatus === 'connected',
    staleTime: Infinity,
  })

  const { data: nodes } = useQuery<NodeSummary[]>({
    queryKey: ['nodes'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<NodeSummary[]>>('/api/nodes')
      return response.data.data || []
    },
    enabled: canViewHealth && canReadNodes && connectionStatus === 'connected',
    staleTime: Infinity,
  })

  const { data: livePlayers } = useQuery<LivePlayersSummary | null>({
    queryKey: ['players', 'indicator'],
    queryFn: async () => {
      try {
        const response = await api.get<ApiResponse<LivePlayersSummary>>('/api/players')
        const payload = response.data?.data
        if (payload && !Array.isArray(payload) && typeof payload === 'object') {
          return payload
        }
        return null
      } catch {
        return null
      }
    },
    enabled: canViewHealth && canReadServers && connectionStatus === 'connected',
    refetchInterval: 30_000,
    staleTime: 15_000,
    retry: false,
  })

  const handleOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen)
    if (nextOpen && canViewHealth && connectionStatus === 'connected') {
      void refetchHealth()
    }
  }

  const issues = useMemo<HealthIssue[]>(() => {
    const result: HealthIssue[] = []

    if (connectionStatus !== 'connected') {
      result.push({
        id: 'offline',
        type: 'critical',
        title: t('vigil.serverOfflineTitle'),
        description: t('vigil.serverOfflineDesc'),
        icon: WifiOff,
      })
    }

    if (healthError && connectionStatus === 'connected') {
      result.push({
        id: 'health-error',
        type: 'warning',
        title: t('vigil.healthCheckFailedTitle'),
        description: t('vigil.healthCheckFailedDesc'),
        icon: AlertTriangle,
      })
    }

    for (const issue of buildWorkloadHealthIssues({
      servers: canReadServers ? servers : undefined,
      groups: canReadGroups ? groups : undefined,
    })) {
      result.push({
        id: issue.id,
        type: issue.type,
        title: issue.title,
        description: issue.description,
        icon: issue.id.startsWith('groups') ? Layers : Server,
        href: issue.href,
      })
    }

    if (health?.statusIssues) {
      health.statusIssues.forEach((issue, idx) => {
        result.push({
          id: `status-${idx}`,
          type: issue.severity === 'critical' ? 'critical' : 'warning',
          title: issue.message,
          description: issue.detail || '',
          icon: issue.severity === 'critical' ? XCircle : AlertTriangle,
        })
      })
    }

    if (!isPublicIpDismissed) {
      const publicIPs = health?.networkInterfaces?.filter((iface) => isPublicIP(iface.address)) || []
      if (publicIPs.length > 0) {
        result.push({
          id: 'public-ip',
          type: 'warning',
          title: t('vigil.publicIpTitle'),
          description: t('vigil.publicIpDesc', {
            ips: publicIPs.map((ip) => ip.address).join(', '),
          }),
          icon: Shield,
          dismissible: true,
        })
      }
    }

    return result
  }, [
    connectionStatus,
    healthError,
    health,
    servers,
    groups,
    canReadServers,
    canReadGroups,
    isPublicIpDismissed,
    t,
  ])

  const fleetCounts = useMemo(() => {
    const nodeList = Array.isArray(nodes) ? nodes : []
    const totalNodes = nodeList.length
    const onlineNodes = nodeList.filter((node) => {
      if (node.isConnected === true) return true
      const s = String(node.liveStatus ?? node.status ?? '').toLowerCase()
      return s === 'online' || s === 'connected' || s === 'healthy'
    }).length

    const serverPlayerSum = sumFallbackOnlinePlayers(servers)

    const livePlayerCount =
      livePlayers && typeof livePlayers.total === 'number' && Number.isFinite(livePlayers.total)
        ? livePlayers.total
        : livePlayers && Array.isArray(livePlayers.players)
          ? livePlayers.players.length
          : null

    const onlinePlayers =
      livePlayerCount !== null && livePlayerCount > 0 ? livePlayerCount : serverPlayerSum

    return { totalNodes, onlineNodes, onlinePlayers }
  }, [nodes, servers, livePlayers])

  if (!canViewHealth) return null

  const criticalCount = issues.filter((i) => i.type === 'critical').length
  const warningCount = issues.filter((i) => i.type === 'warning').length
  const totalIssues = criticalCount + warningCount

  if (issues.length === 0) {
    return (
      <VigilCapsule
        onlineNodes={fleetCounts.onlineNodes}
        totalNodes={fleetCounts.totalNodes}
        onlinePlayers={fleetCounts.onlinePlayers}
        status="live"
        nodesUnitLabel={t('vigil.nodesUnit')}
        onlineUnitLabel={t('vigil.onlineUnit')}
        alertSingularLabel={t('vigil.alertSingular')}
        alertPluralLabel={t('vigil.alertPlural')}
        title={t('vigil.systemHealthy')}
        aria-label={t('vigil.systemHealthy')}
      />
    )
  }

  const capsuleStatus = criticalCount > 0 ? 'fault' : 'warn'
  const capsuleTitle =
    criticalCount > 0
      ? t(criticalCount > 1 ? 'vigil.criticalPlural' : 'vigil.criticalSingle', {
          count: criticalCount,
        })
      : t(warningCount > 1 ? 'vigil.warningPlural' : 'vigil.warningSingle', {
          count: warningCount,
        })

  return (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <PopoverTrigger asChild>
        <VigilCapsule
          onlineNodes={fleetCounts.onlineNodes}
          totalNodes={fleetCounts.totalNodes}
          onlinePlayers={fleetCounts.onlinePlayers}
          status={capsuleStatus}
          issueCount={totalIssues}
          nodesUnitLabel={t('vigil.nodesUnit')}
          onlineUnitLabel={t('vigil.onlineUnit')}
          alertSingularLabel={t('vigil.alertSingular')}
          alertPluralLabel={t('vigil.alertPlural')}
          title={capsuleTitle}
          aria-label={capsuleTitle}
        />
      </PopoverTrigger>
      <PopoverContent
        className="w-80 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-0 text-[var(--ae-text-primary)] shadow-lg"
        side="bottom"
        align="end"
        sideOffset={8}
      >
        <div className="flex items-center justify-between border-b border-[var(--ae-border-subtle)] px-3.5 py-3">
          <div className="flex items-center gap-2">
            <Activity size={16} strokeWidth={1.5} className="text-[var(--ae-text-muted)]" aria-hidden="true" />
            <span className="text-[0.875rem] font-medium">{t('vigil.systemStatus')}</span>
          </div>
          <StatusMark
            tone={criticalCount > 0 ? 'fault' : warningCount > 0 ? 'warn' : 'live'}
            variant="tag"
            label={
              criticalCount > 0
                ? t('vigil.statusCritical')
                : warningCount > 0
                  ? t('vigil.statusWarning')
                  : t('vigil.statusHealthy')
            }
          />
        </div>

        <div className="max-h-64 overflow-y-auto">
          {issues.map((issue, idx) => {
            const IssueIcon = issue.icon
            const body = (
              <div className="flex items-start gap-3 p-3">
                <div
                  className={
                    issue.type === 'critical'
                      ? 'rounded-[var(--ae-radius-sm)] bg-[var(--ae-status-fault-soft)] p-1.5 text-[var(--ae-status-fault)]'
                      : issue.type === 'warning'
                        ? 'rounded-[var(--ae-radius-sm)] bg-[var(--ae-status-warn-soft)] p-1.5 text-[var(--ae-status-warn)]'
                        : 'rounded-[var(--ae-radius-sm)] bg-[var(--ae-accent-soft)] p-1.5 text-[var(--ae-accent)]'
                  }
                >
                  <IssueIcon size={14} strokeWidth={1.5} aria-hidden="true" />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center justify-between gap-2">
                    <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                      {issue.title}
                    </p>
                    {issue.dismissible ? (
                      <button
                        type="button"
                        onClick={() => dismissPermanently()}
                        className="shrink-0 text-[0.75rem] font-medium text-[var(--ae-text-muted)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
                      >
                        {t('vigil.ignore')}
                      </button>
                    ) : null}
                  </div>
                  {issue.description ? (
                    <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-secondary)] wrap-break-word">
                      {issue.description}
                    </p>
                  ) : null}
                </div>
                {issue.href ? (
                  <ChevronRight
                    size={14}
                    strokeWidth={1.5}
                    className="mt-0.5 shrink-0 text-[var(--ae-text-muted)]"
                    aria-hidden="true"
                  />
                ) : null}
              </div>
            )
            return (
              <div key={issue.id}>
                {idx > 0 ? <Divider /> : null}
                {issue.href ? (
                  <Link
                    href={issue.href}
                    onClick={() => setOpen(false)}
                    className="block transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                  >
                    {body}
                  </Link>
                ) : (
                  body
                )}
              </div>
            )
          })}
        </div>

        <Divider />

        <div className="space-y-1 p-2">
          <ActionButton variant="ghost" size="sm" asChild className="w-full justify-between">
            <Link href="/dashboard" onClick={() => setOpen(false)}>
              <span>{t('vigil.viewDashboard')}</span>
              <ChevronRight size={14} strokeWidth={1.5} aria-hidden="true" />
            </Link>
          </ActionButton>
          <ActionButton variant="ghost" size="sm" asChild className="w-full justify-between">
            <Link href="/admin" onClick={() => setOpen(false)}>
              <span>{t('nav.administration')}</span>
              <ChevronRight size={14} strokeWidth={1.5} aria-hidden="true" />
            </Link>
          </ActionButton>
        </div>
      </PopoverContent>
    </Popover>
  )
}
