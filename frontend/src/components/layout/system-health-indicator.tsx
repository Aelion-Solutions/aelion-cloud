'use client'

import { useState, useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import type { ApiResponse, Server as CloudServer, RestServerGroup } from '@aelion/shared'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth'
import { useConnectionStore } from '@/stores/connection'
import { Button } from '@/components/ui/button'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Badge } from '@/components/ui/badge'
import { Separator } from '@/components/ui/separator'
import {
  AlertTriangle,
  WifiOff,
  Shield,
  Activity,
  CheckCircle2,
  XCircle,
  ChevronRight,
  Server,
  Layers,
} from 'lucide-react'
import Link from 'next/link'
import { createDebugHeaders } from '@/lib/debug-request-source'
import { normalizeServersFromApi } from '@/lib/server-normalize'
import { buildWorkloadHealthIssues } from '@/lib/workload-health'

interface SystemHealth {
  status: 'healthy' | 'degraded' | 'unhealthy'
  statusIssues?: Array<{ message: string; severity: 'warning' | 'critical'; detail?: string }>
  networkInterfaces?: Array<{ name: string; address: string; family: string }>
}

// Check if an IP is public (not private/local)
function isPublicIP(ip: string): boolean {
  // IPv4 private ranges
  if (ip.startsWith('10.') || 
      ip.startsWith('192.168.') || 
      ip.startsWith('127.') ||
      ip.startsWith('0.') ||
      /^172\.(1[6-9]|2[0-9]|3[0-1])\./.test(ip)) {
    return false
  }
  // IPv6 private/local
  if (ip.startsWith('::1') || 
      ip.startsWith('fe80:') || 
      ip.startsWith('fc') || 
      ip.startsWith('fd')) {
    return false
  }
  // Link-local IPv4
  if (ip.startsWith('169.254.')) {
    return false
  }
  return true
}

interface HealthIssue {
  id: string
  type: 'warning' | 'critical' | 'info'
  title: string
  description: string
  icon: typeof AlertTriangle
  href?: string
}

export function SystemHealthIndicator() {
  const user = useAuthStore((state) => state.user)
  const connectionStatus = useConnectionStore((state) => state.status)
  const [open, setOpen] = useState(false)

  // Show for users with logs.* or settings.* permissions (health endpoint requires logs.read)
  const canViewHealth = user?.role === 'admin'
    || user?.permissions?.includes('*')
    || user?.permissions?.some((p) => p.startsWith('logs.') || p.startsWith('settings.'))
  const canReadServers = user?.role === 'admin'
    || user?.permissions?.includes('*')
    || user?.permissions?.includes('servers.read')
  const canReadGroups = user?.role === 'admin'
    || user?.permissions?.includes('*')
    || user?.permissions?.includes('server_groups.read')

  // Lightweight indicator poll - infrequent background refresh; popover open forces a refresh.
  const { data: health, isError: healthError, refetch: refetchHealth } = useQuery<SystemHealth>({
    queryKey: ['system-health', 'indicator'], // Related to but separate from 'system-health' detailed
    queryFn: async () => {
      const response = await api.get('/api/health/system', {
        headers: createDebugHeaders('system-health-indicator'),
      })
      return response.data.data
    },
    enabled: canViewHealth && connectionStatus === 'connected',
    refetchInterval: 180_000, // 3 minutes - badge freshness; open popover for a live check
    staleTime: 90_000,
    retry: 1,
  })

  // Share dashboard panel caches so CRASHED/ERROR + group ERROR update live.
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

  const handleOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen)
    if (nextOpen && canViewHealth && connectionStatus === 'connected') {
      void refetchHealth()
    }
  }

  // Calculate issues
  const issues = useMemo<HealthIssue[]>(() => {
    const result: HealthIssue[] = []

    // Server offline
    if (connectionStatus !== 'connected') {
      result.push({
        id: 'offline',
        type: 'critical',
        title: 'Server Offline',
        description: 'Cannot connect to the API server',
        icon: WifiOff,
      })
    }

    // Health fetch error
    if (healthError && connectionStatus === 'connected') {
      result.push({
        id: 'health-error',
        type: 'warning',
        title: 'Health Check Failed',
        description: 'Could not fetch system health status',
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

    // System status issues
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

    // Public IP warning (only show if actually detected)
    const publicIPs = health?.networkInterfaces?.filter((iface) => isPublicIP(iface.address)) || []

    if (publicIPs.length > 0) {
      result.push({
        id: 'public-ip',
        type: 'warning',
        title: 'Public IP Detected',
        description: `Server accessible via: ${publicIPs.map((ip) => ip.address).join(', ')}`,
        icon: Shield,
      })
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
  ])

  // Don't render for users without admin-level permissions
  if (!canViewHealth) return null

  // If no issues, show a minimal healthy indicator
  if (issues.length === 0) {
    return (
      <Button
        variant="ghost"
        size="icon"
        className="h-8 w-8 text-success hover:bg-success/10"
        title="System Healthy"
      >
        <CheckCircle2 className="h-4 w-4" />
      </Button>
    )
  }

  const criticalCount = issues.filter((i) => i.type === 'critical').length
  const warningCount = issues.filter((i) => i.type === 'warning').length
  const totalIssues = criticalCount + warningCount

  const indicatorColor = criticalCount > 0
    ? 'text-destructive hover:bg-destructive/10'
    : 'text-warning hover:bg-warning/10'

  const badgeColor = criticalCount > 0
    ? 'bg-destructive text-destructive-foreground'
    : 'bg-warning text-warning-foreground'

  const IndicatorIcon = criticalCount > 0 ? XCircle : AlertTriangle

  return (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <PopoverTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          className={`h-8 w-8 relative ${indicatorColor}`}
          title={criticalCount > 0 ? `${criticalCount} Critical Issue${criticalCount > 1 ? 's' : ''}` : `${warningCount} Warning${warningCount > 1 ? 's' : ''}`}
        >
          <IndicatorIcon className="h-4 w-4" />
          {totalIssues > 0 && (
            <span className={`absolute -top-1 -right-1 h-4 min-w-4 px-1 text-[10px] font-bold rounded-full flex items-center justify-center ${badgeColor}`}>
              {totalIssues > 9 ? '9+' : totalIssues}
            </span>
          )}
        </Button>
      </PopoverTrigger>
      <PopoverContent
        className="w-80 p-0"
        side="right"
        align="start"
        sideOffset={8}
      >
        <div className="p-3 border-b">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <Activity className="h-4 w-4 text-muted-foreground" />
              <span className="font-semibold text-sm">System Status</span>
            </div>
            <Badge
              variant="outline"
              className={
                criticalCount > 0
                  ? 'bg-destructive/10 text-destructive border-destructive/30'
                  : warningCount > 0
                    ? 'bg-warning/10 text-warning border-warning/30'
                    : 'bg-success/10 text-success border-success/30'
              }
            >
              {criticalCount > 0 ? 'Critical' : warningCount > 0 ? 'Warning' : 'Healthy'}
            </Badge>
          </div>
        </div>

        <div className="max-h-64 overflow-y-auto">
          {issues.map((issue, idx) => {
            const IssueIcon = issue.icon
            const body = (
              <div className="p-3 flex items-start gap-3">
                <div className={`rounded-full p-1.5 ${
                  issue.type === 'critical'
                    ? 'bg-destructive/10'
                    : issue.type === 'warning'
                      ? 'bg-warning/10'
                      : 'bg-primary/10'
                }`}
                >
                  <IssueIcon className={`h-3.5 w-3.5 ${
                    issue.type === 'critical'
                      ? 'text-destructive'
                      : issue.type === 'warning'
                        ? 'text-warning'
                        : 'text-primary'
                  }`}
                  />
                </div>
                <div className="flex-1 min-w-0">
                  <p className="text-sm font-medium">{issue.title}</p>
                  {issue.description && (
                    <p className="text-xs text-muted-foreground mt-0.5 wrap-break-word">
                      {issue.description}
                    </p>
                  )}
                </div>
                {issue.href && <ChevronRight className="h-3.5 w-3.5 shrink-0 text-muted-foreground mt-0.5" />}
              </div>
            )
            return (
              <div key={issue.id}>
                {idx > 0 && <Separator />}
                {issue.href ? (
                  <Link href={issue.href} onClick={() => setOpen(false)} className="block hover:bg-muted/50">
                    {body}
                  </Link>
                ) : (
                  body
                )}
              </div>
            )
          })}
        </div>

        <Separator />

        <div className="p-2 space-y-1">
          <Link href="/dashboard" onClick={() => setOpen(false)}>
            <Button variant="ghost" size="sm" className="w-full justify-between text-xs">
              View Dashboard
              <ChevronRight className="h-3 w-3" />
            </Button>
          </Link>
          <Link href="/admin" onClick={() => setOpen(false)}>
            <Button variant="ghost" size="sm" className="w-full justify-between text-xs">
              View System Overview
              <ChevronRight className="h-3 w-3" />
            </Button>
          </Link>
        </div>
      </PopoverContent>
    </Popover>
  )
}
