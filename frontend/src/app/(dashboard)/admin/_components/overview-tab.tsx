'use client'

import { useState, useMemo, useEffect, useCallback } from 'react'
import { formatBytes, formatUptime } from '@aelion/shared'
import { PanelShell, PanelToolbar, PanelBody, PanelEmpty, MetricStrip } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Separator } from '@/components/ui/separator'
import { Skeleton } from '@/components/ui/skeleton'
import {
  StatusPanel,
  StatusStrip,
  DetailGrid,
  DetailItem,
  ResourceBar,
} from '@/components/overview'
import { RefreshButton } from '@/components/refresh-button'
import {
  Server,
  Database,
  Cpu,
  Clock,
  CheckCircle2,
  XCircle,
  AlertTriangle,
  Zap,
  Globe,
  Users,
  HardDrive,
  Monitor,
  AlertCircle,
  Network,
  Shield,
  Lock,
} from 'lucide-react'
import { useSystemHealth, useSystemHaStatus, useDatabaseInfo } from './hooks'
import { HighAvailabilityCard } from './ha-status-card'

function isPublicIP(ip: string): boolean {
  const privateRanges = [
    /^10\./,
    /^172\.(1[6-9]|2[0-9]|3[0-1])\./,
    /^192\.168\./,
    /^127\./,
    /^169\.254\./,
    /^0\./,
  ]

  const ipv6Private = [
    /^::1$/,
    /^fe80:/i,
    /^fc00:/i,
    /^fd/i,
    /^::$/,
  ]

  if (ip.includes('.')) {
    return !privateRanges.some((range) => range.test(ip))
  }

  if (ip.includes(':')) {
    return !ipv6Private.some((range) => range.test(ip))
  }

  return false
}

interface OverviewTabProps {
  enabled: boolean
}

function getPlatformName(platform: string): string {
  const names: Record<string, string> = {
    win32: 'Windows',
    windows: 'Windows',
    darwin: 'macOS',
    linux: 'Linux',
    freebsd: 'FreeBSD',
  }
  return names[platform] || platform
}

function getStatusBadge(status: string) {
  switch (status) {
    case 'healthy':
      return <Badge className="bg-success/10 text-success border-success/20">Healthy</Badge>
    case 'degraded':
      return <Badge className="bg-warning/10 text-warning border-warning/20">Degraded</Badge>
    case 'unhealthy':
      return <Badge variant="destructive">Unhealthy</Badge>
    case 'offline':
      return <Badge variant="secondary" className="bg-muted text-muted-foreground">Offline</Badge>
    default:
      return <Badge variant="secondary">Unknown</Badge>
  }
}

interface PublicIPWarningProps {
  networkInterfaces?: Array<{ name: string; address: string; family: string }>
  isLoading: boolean
  isBackendOffline: boolean
}

const SECURITY_NOTICE_DISMISSED_KEY = 'aelion-security-notice-dismissed'

function PublicIPWarning({ networkInterfaces, isLoading, isBackendOffline }: PublicIPWarningProps) {
  const [isDismissed, setIsDismissed] = useState(false)
  const [isPermanentlyDismissed, setIsPermanentlyDismissed] = useState(false)

  useEffect(() => {
    setIsPermanentlyDismissed(localStorage.getItem(SECURITY_NOTICE_DISMISSED_KEY) === 'true')
  }, [])

  const publicIPs = useMemo(() => {
    if (!networkInterfaces) return []
    return networkInterfaces.filter((iface) => isPublicIP(iface.address))
  }, [networkInterfaces])

  const hasPublicIP = publicIPs.length > 0

  if (isDismissed || isPermanentlyDismissed || isLoading || isBackendOffline || !hasPublicIP) {
    return null
  }

  return (
    <StatusPanel
      status="warning"
      title="Security Notice"
      description={`Panel reachable via public IP${publicIPs.length > 1 ? 's' : ''}.`}
      badge={
        <Badge className="bg-warning/10 text-warning border-warning/20">
          Public IP Detected
        </Badge>
      }
    >
      <p className="text-sm text-muted-foreground mb-2">
        Detected:{' '}
        <code className="bg-warning/10 px-1.5 py-0.5 rounded text-warning text-xs font-mono">
          {publicIPs.map((ip) => ip.address).join(', ')}
        </code>
      </p>
      <div className="grid gap-2 md:grid-cols-2">
        <div className="flex items-start gap-2 rounded-md border border-warning/20 bg-warning/8 px-2.5 py-2">
          <Lock className="h-3.5 w-3.5 text-warning shrink-0 mt-0.5" />
          <div>
            <p className="text-sm font-medium text-warning">VPN or private network</p>
            <p className="text-xs text-muted-foreground">Prefer WireGuard, Tailscale, or LAN-only access.</p>
          </div>
        </div>
        <div className="flex items-start gap-2 rounded-md border border-warning/20 bg-warning/8 px-2.5 py-2">
          <Shield className="h-3.5 w-3.5 text-warning shrink-0 mt-0.5" />
          <div>
            <p className="text-sm font-medium text-warning">Firewall rules</p>
            <p className="text-xs text-muted-foreground">Restrict ports 80/443 to trusted sources, or put the panel behind a VPN.</p>
          </div>
        </div>
        <div className="flex items-start gap-2 rounded-md border border-warning/20 bg-warning/8 px-2.5 py-2">
          <Globe className="h-3.5 w-3.5 text-warning shrink-0 mt-0.5" />
          <div>
            <p className="text-sm font-medium text-warning">Reverse proxy</p>
            <p className="text-xs text-muted-foreground">Terminate TLS at nginx or Cloudflare Tunnel.</p>
          </div>
        </div>
        <div className="flex items-start gap-2 rounded-md border border-warning/20 bg-warning/8 px-2.5 py-2">
          <AlertTriangle className="h-3.5 w-3.5 text-warning shrink-0 mt-0.5" />
          <div>
            <p className="text-sm font-medium text-warning">2FA & strong passwords</p>
            <p className="text-xs text-muted-foreground">Require MFA for all admin accounts.</p>
          </div>
        </div>
      </div>

      <div className="mt-3 flex items-center justify-between gap-4">
        <label className="flex items-center gap-2 text-xs text-muted-foreground cursor-pointer hover:text-foreground">
          <input
            type="checkbox"
            className="rounded border-warning/50 text-warning focus:ring-warning"
            onChange={(e) => {
              if (e.target.checked) {
                localStorage.setItem(SECURITY_NOTICE_DISMISSED_KEY, 'true')
                setIsPermanentlyDismissed(true)
              }
            }}
          />
          Don&apos;t show again
        </label>
        <Button
          variant="outline"
          size="sm"
          className="h-7 text-xs border-warning/30 text-warning hover:bg-warning/10"
          onClick={() => setIsDismissed(true)}
        >
          Dismiss
        </Button>
      </div>
    </StatusPanel>
  )
}

export function OverviewTab({ enabled }: OverviewTabProps) {
  const [hasMounted, setHasMounted] = useState(false)
  const { data: health, isLoading: healthLoading, isError: healthError, error: healthErrorData, refetch: refetchHealth } = useSystemHealth(enabled)
  const { data: systemHa, refetch: refetchHa } = useSystemHaStatus(enabled)
  const { data: dbInfo, isLoading: dbLoading, isError: dbError, refetch: refetchDb } = useDatabaseInfo(enabled)

  useEffect(() => {
    setHasMounted(true)
  }, [])

  const refreshAll = useCallback(async () => {
    await Promise.all([refetchHealth(), refetchHa(), refetchDb()])
  }, [refetchHealth, refetchHa, refetchDb])

  const haStatus = systemHa ?? health?.ha ?? null

  const isLoading = healthLoading || dbLoading
  const showLoading = !hasMounted || isLoading
  const isBackendOffline = healthError || dbError

  const axiosError = healthErrorData as { response?: unknown; code?: string } | undefined
  const isNetworkError = axiosError && (!axiosError.response || axiosError.code === 'ERR_NETWORK')

  const healthStatus = health?.status ?? 'unknown'
  const statusTitle =
    healthStatus === 'healthy'
      ? 'System healthy'
      : healthStatus === 'degraded'
        ? 'System degraded'
        : healthStatus === 'unhealthy'
          ? 'System unhealthy'
          : 'System status unknown'

  const hasIssues = (health?.statusIssues?.length ?? 0) > 0
  const showCompactStrip =
    !isBackendOffline && (healthStatus === 'healthy' || (healthStatus === 'degraded' && !hasIssues))

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-end">
        <RefreshButton onRefresh={refreshAll} isRefreshing={showLoading} size="sm" className="h-7 text-xs" />
      </div>

      {isBackendOffline && (
        <StatusPanel
          status="offline"
          title="Backend Unavailable"
          description={
            isNetworkError
              ? 'Cannot connect to the backend. Check network connectivity or that the panel process is running.'
              : 'The backend returned an error. Check server logs for details.'
          }
          badge={getStatusBadge('offline')}
        >
          <Separator />
          <div className="pt-2 space-y-1.5">
            <div className="flex items-start gap-2 rounded-md border border-border/50 bg-muted/40 px-2.5 py-2">
              <AlertTriangle className="h-3.5 w-3.5 text-muted-foreground shrink-0 mt-0.5" />
              <p className="text-sm text-muted-foreground">
                Statistics and resource metrics are unavailable while offline.
              </p>
            </div>
            <div className="flex items-start gap-2 rounded-md border border-primary/20 bg-primary/5 px-2.5 py-2">
              <AlertCircle className="h-3.5 w-3.5 text-primary shrink-0 mt-0.5" />
              <p className="text-sm text-muted-foreground">
                Branding and UI settings may still load from cache.
              </p>
            </div>
          </div>
        </StatusPanel>
      )}

      {!isBackendOffline && showCompactStrip && (
        <StatusStrip
          status={healthStatus === 'degraded' ? 'degraded' : 'healthy'}
          title={statusTitle}
          metrics={
            <>
              <span className="tabular-nums">{health?.uptime ? formatUptime(health.uptime) : '-'} uptime</span>
              <span className="tabular-nums">
                {health?.connectedNodes ?? 0}/{health?.totalNodes ?? 0} nodes
              </span>
              <span className="tabular-nums">
                {health?.totalServers ?? 0} servers
              </span>
            </>
          }
          trailing={getStatusBadge(healthStatus)}
        />
      )}

      {!isBackendOffline && !showCompactStrip && (
        <StatusPanel
          status={
            healthStatus === 'healthy' || healthStatus === 'degraded' || healthStatus === 'unhealthy'
              ? healthStatus
              : 'offline'
          }
          title={statusTitle}
          description={
            healthStatus === 'unhealthy'
              ? 'Critical issues require attention'
              : healthStatus === 'degraded'
                ? 'Some issues detected'
                : undefined
          }
          badge={getStatusBadge(healthStatus)}
        >
          {hasIssues ? (
            <>
              <Separator />
              <div className="pt-2 space-y-1.5">
                {health!.statusIssues.map((issue, index) => (
                  <div
                    key={index}
                    className={`flex items-start gap-2 rounded-md px-2.5 py-2 border ${
                      issue.severity === 'critical'
                        ? 'bg-destructive/10 border-destructive/20'
                        : 'bg-warning/10 border-warning/20'
                    }`}
                  >
                    {issue.severity === 'critical' ? (
                      <XCircle className="h-3.5 w-3.5 text-destructive shrink-0 mt-0.5" />
                    ) : (
                      <AlertTriangle className="h-3.5 w-3.5 text-warning shrink-0 mt-0.5" />
                    )}
                    <div>
                      <p
                        className={`text-sm font-medium ${
                          issue.severity === 'critical' ? 'text-destructive' : 'text-warning'
                        }`}
                      >
                        {issue.message}
                      </p>
                      {issue.detail ? (
                        <p className="text-xs text-muted-foreground">{issue.detail}</p>
                      ) : null}
                    </div>
                  </div>
                ))}
              </div>
            </>
          ) : null}
        </StatusPanel>
      )}

      <PublicIPWarning
        networkInterfaces={health?.networkInterfaces}
        isLoading={showLoading}
        isBackendOffline={!!isBackendOffline}
      />

      <MetricStrip
        className={isBackendOffline ? 'opacity-60' : undefined}
        items={[
          {
            key: 'uptime',
            label: 'Uptime',
            icon: Clock,
            tone: 'primary',
            value: showLoading ? <Skeleton className="h-4 w-14" /> : health?.uptime ? formatUptime(health.uptime) : '-',
          },
          {
            key: 'servers',
            label: 'Servers',
            icon: Server,
            tone: 'success',
            value: showLoading ? (
              <Skeleton className="h-4 w-12" />
            ) : (
              `${health?.activeServers ?? '-'} / ${health?.totalServers ?? '-'}`
            ),
          },
          {
            key: 'nodes',
            label: 'Nodes',
            icon: Globe,
            tone: 'default',
            value: showLoading ? (
              <Skeleton className="h-4 w-12" />
            ) : (
              `${health?.connectedNodes ?? '-'} / ${health?.totalNodes ?? '-'}`
            ),
          },
          {
            key: 'users',
            label: 'Users',
            icon: Users,
            tone: 'accent',
            value: showLoading ? <Skeleton className="h-4 w-8" /> : (dbInfo?.stats?.users ?? '-'),
          },
        ]}
      />

      <div className="grid gap-3 md:grid-cols-2">
        <PanelShell className={isBackendOffline ? 'opacity-60' : ''}>
          <PanelToolbar>
            <p className="flex items-center gap-2 text-sm font-medium">
              <Monitor className="h-4 w-4" />
              Panel Host
            </p>
          </PanelToolbar>
          <PanelBody className="space-y-3">
            {showLoading ? (
              <div className="space-y-3">
                <div className="grid grid-cols-2 gap-3">
                  <div className="space-y-2"><Skeleton className="h-4 w-16" /><Skeleton className="h-5 w-24" /></div>
                  <div className="space-y-2"><Skeleton className="h-4 w-16" /><Skeleton className="h-5 w-28" /></div>
                  <div className="space-y-2"><Skeleton className="h-4 w-16" /><Skeleton className="h-5 w-32" /></div>
                  <div className="space-y-2"><Skeleton className="h-4 w-16" /><Skeleton className="h-5 w-12" /></div>
                </div>
                <Separator />
                <div className="space-y-2"><Skeleton className="h-4 w-20" /><Skeleton className="h-5 w-48" /></div>
              </div>
            ) : (
              <>
                <DetailGrid>
                  <DetailItem
                    label="Hostname"
                    value={health?.serverInfo?.hostname || '-'}
                    mono
                    copyable={health?.serverInfo?.hostname}
                  />
                  <DetailItem
                    label="Platform"
                    value={
                      health?.serverInfo
                        ? `${getPlatformName(health.serverInfo.platform)} (${health.serverInfo.arch})`
                        : '-'
                    }
                  />
                  <DetailItem label="OS Version" value={health?.serverInfo?.osRelease || '-'} />
                  <DetailItem label="CPU Cores" value={health?.serverInfo?.cpus ?? '-'} />
                </DetailGrid>

                <Separator />

                <DetailItem label="CPU Model" value={health?.serverInfo?.cpuModel || '-'} />

                <DetailGrid>
                  <DetailItem label="App Version" value={health?.version || '-'} />
                  <DetailItem label="Go runtime" value={health?.nodeVersion || '-'} mono />
                </DetailGrid>
              </>
            )}
          </PanelBody>
        </PanelShell>

        <PanelShell className={isBackendOffline ? 'opacity-60' : ''}>
          <PanelToolbar>
            <p className="flex items-center gap-2 text-sm font-medium">
              <Network className="h-4 w-4" />
              Network Interfaces
            </p>
          </PanelToolbar>
          <PanelBody>
            {showLoading ? (
              <div className="space-y-2">
                {[1, 2, 3].map((i) => (
                  <div key={i} className="flex items-center justify-between py-1.5">
                    <div className="space-y-1">
                      <Skeleton className="h-4 w-20" />
                      <Skeleton className="h-3 w-12" />
                    </div>
                    <Skeleton className="h-5 w-32" />
                  </div>
                ))}
              </div>
            ) : health?.networkInterfaces && health.networkInterfaces.length > 0 ? (
              <DetailGrid className="grid-cols-1">
                {health.networkInterfaces.map((iface, index) => (
                  <DetailItem
                    key={index}
                    label={`${iface.name} (${iface.family})`}
                    value={iface.address}
                    mono
                    copyable={iface.address}
                  />
                ))}
              </DetailGrid>
            ) : (
              <PanelEmpty
                icon={Network}
                title="No network interfaces detected"
                className="py-4"
              />
            )}
          </PanelBody>
        </PanelShell>

        <PanelShell className={isBackendOffline ? 'opacity-60' : ''}>
          <PanelToolbar>
            <p className="flex items-center gap-2 text-sm font-medium">
              <Cpu className="h-4 w-4" />
              Resource Usage
            </p>
          </PanelToolbar>
          <PanelBody className="space-y-3">
            {showLoading ? (
              <div className="space-y-3">
                <div className="space-y-2">
                  <Skeleton className="h-4 w-28" />
                  <Skeleton className="h-1.5 w-full" />
                  <Skeleton className="h-3 w-40" />
                </div>
                <Separator />
                <div className="space-y-2">
                  <Skeleton className="h-4 w-28" />
                  <Skeleton className="h-1.5 w-full" />
                  <Skeleton className="h-3 w-36" />
                </div>
              </div>
            ) : (
              <>
                <ResourceBar
                  label="System Memory"
                  icon={HardDrive}
                  percent={health?.memoryUsage?.system?.percentage || 0}
                  caption={
                    health?.memoryUsage?.system
                      ? `${formatBytes(health.memoryUsage.system.used)} / ${formatBytes(health.memoryUsage.system.total)}`
                      : undefined
                  }
                />
                <Separator />
                <ResourceBar
                  label="Backend Process"
                  icon={Cpu}
                  percent={health?.memoryUsage?.process?.percentage || 0}
                  caption={
                    health?.memoryUsage?.process
                      ? `${formatBytes(health.memoryUsage.process.used)} / ${formatBytes(health.memoryUsage.process.total)} Go heap`
                      : undefined
                  }
                />
              </>
            )}
          </PanelBody>
        </PanelShell>

        <PanelShell className={isBackendOffline ? 'opacity-60' : ''}>
          <PanelToolbar>
            <p className="flex items-center gap-2 text-sm font-medium">
              <Database className="h-4 w-4" />
              Database Status
            </p>
          </PanelToolbar>
          <PanelBody>
            {showLoading ? (
              <div className="space-y-3">
                <div className="flex items-center justify-between py-1.5">
                  <Skeleton className="h-4 w-28" />
                  <Skeleton className="h-5 w-16" />
                </div>
                <div className="grid grid-cols-3 gap-2">
                  {[...Array(5)].map((_, i) => (
                    <div key={i} className="p-2 border border-border/60 rounded-md text-center space-y-2">
                      <Skeleton className="h-5 w-8 mx-auto" />
                      <Skeleton className="h-3 w-12 mx-auto" />
                    </div>
                  ))}
                </div>
              </div>
            ) : (
              <div className="space-y-3">
                <div className="flex items-center justify-between gap-3">
                  <div className="flex items-center gap-2 min-w-0">
                    {health?.database?.connected ? (
                      <CheckCircle2 className="h-4 w-4 text-success shrink-0" />
                    ) : (
                      <XCircle className="h-4 w-4 text-destructive shrink-0" />
                    )}
                    <div className="min-w-0">
                      <p className="text-sm font-medium">
                        {health?.database?.connected ? 'Connected' : 'Disconnected'}
                      </p>
                      {health?.database?.responseTime !== undefined ? (
                        <p className="text-xs text-muted-foreground flex items-center gap-1">
                          <Zap className="h-3 w-3 text-warning" />
                          <span className="tabular-nums font-mono">{health.database.responseTime}ms</span>
                        </p>
                      ) : null}
                    </div>
                  </div>
                  <Badge variant="secondary" className="capitalize shrink-0">
                    {dbInfo?.type || 'PostgreSQL'}
                  </Badge>
                </div>

                <div className="grid grid-cols-3 gap-2 sm:grid-cols-5">
                  <div className="p-2 border border-border/60 rounded-md text-center">
                    <p className="text-sm font-semibold tabular-nums">{dbInfo?.stats?.servers || 0}</p>
                    <p className="text-[10px] uppercase tracking-wide text-muted-foreground">Servers</p>
                  </div>
                  <div className="p-2 border border-border/60 rounded-md text-center">
                    <p className="text-sm font-semibold tabular-nums">{dbInfo?.stats?.nodes || 0}</p>
                    <p className="text-[10px] uppercase tracking-wide text-muted-foreground">Nodes</p>
                  </div>
                  <div className="p-2 border border-border/60 rounded-md text-center">
                    <p className="text-sm font-semibold tabular-nums">{dbInfo?.stats?.templates || 0}</p>
                    <p className="text-[10px] uppercase tracking-wide text-muted-foreground">Templates</p>
                  </div>
                  <div className="p-2 border border-border/60 rounded-md text-center">
                    <p className="text-sm font-semibold tabular-nums">{dbInfo?.stats?.users || 0}</p>
                    <p className="text-[10px] uppercase tracking-wide text-muted-foreground">Users</p>
                  </div>
                  <div className="p-2 border border-border/60 rounded-md text-center">
                    <p className="text-sm font-semibold tabular-nums">{dbInfo?.stats?.groups || 0}</p>
                    <p className="text-[10px] uppercase tracking-wide text-muted-foreground">Game Server Groups</p>
                  </div>
                </div>
              </div>
            )}
          </PanelBody>
        </PanelShell>
      </div>

      <HighAvailabilityCard
        ha={haStatus}
        isLoading={showLoading}
        isBackendOffline={!!isBackendOffline}
      />
    </div>
  )
}
