'use client'

import { useState, useMemo, useEffect, useCallback } from 'react'
import { formatUptime } from '@aelion/shared'
import { formatBytes } from '@/lib/format-memory'
import {
  ActionButton,
  CheckboxControl,
  Divider,
  EmptyView,
  InlineNotice,
  KeyValueRow,
  ProgressMeter,
  SkeletonBlock,
  StatusMark,
  Tag,
  type StatusTone,
} from '@/ui'
import {
  Server,
  Database,
  Cpu,
  Clock,
  AlertTriangle,
  Globe,
  Users,
  Monitor,
  Network,
  Shield,
  Lock,
  Zap,
} from 'lucide-react'
import { useSystemHealth, useSystemHaStatus, useDatabaseInfo } from './hooks'
import { HighAvailabilityCard } from './ha-status-card'
import {
  AdminMetricRow,
  AdminPanel,
  AdminPanelBody,
  AdminPanelHeader,
  AdminRefreshButton,
} from './admin-surface'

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

function getStatusTone(status: string): StatusTone {
  switch (status) {
    case 'healthy':
      return 'live'
    case 'degraded':
      return 'warn'
    case 'unhealthy':
      return 'fault'
    default:
      return 'neutral'
  }
}

function getStatusLabel(status: string): string {
  switch (status) {
    case 'healthy':
      return 'Healthy'
    case 'degraded':
      return 'Degraded'
    case 'unhealthy':
      return 'Unhealthy'
    case 'offline':
      return 'Offline'
    default:
      return 'Unknown'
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
    <AdminPanel className="border-[var(--ae-status-warn)]">
      <AdminPanelHeader
        icon={Shield}
        title="Security Notice"
        description={`Panel reachable via public IP${publicIPs.length > 1 ? 's' : ''}`}
        actions={<StatusMark tone="warn" variant="tag" label="Public IP Detected" />}
      />
      <AdminPanelBody className="space-y-3">
        <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
          Detected:{' '}
          <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-status-warn-soft)] px-1.5 py-0.5 font-mono text-[0.75rem] text-[var(--ae-status-warn-soft-fg)]">
            {publicIPs.map((ip) => ip.address).join(', ')}
          </code>
        </p>

        <div className="grid gap-2 md:grid-cols-2">
          <div className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/50 px-3 py-2">
            <Lock size={15} strokeWidth={1.5} className="mt-0.5 shrink-0 text-[var(--ae-status-warn)]" aria-hidden="true" />
            <div>
              <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">VPN or private network</p>
              <p className="text-[0.75rem] text-[var(--ae-text-muted)]">Prefer WireGuard, Tailscale, or LAN-only access</p>
            </div>
          </div>
          <div className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/50 px-3 py-2">
            <Shield size={15} strokeWidth={1.5} className="mt-0.5 shrink-0 text-[var(--ae-status-warn)]" aria-hidden="true" />
            <div>
              <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">Firewall rules</p>
              <p className="text-[0.75rem] text-[var(--ae-text-muted)]">Restrict ports 80/443 to trusted sources or keep behind a VPN</p>
            </div>
          </div>
          <div className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/50 px-3 py-2">
            <Globe size={15} strokeWidth={1.5} className="mt-0.5 shrink-0 text-[var(--ae-status-warn)]" aria-hidden="true" />
            <div>
              <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">Reverse proxy</p>
              <p className="text-[0.75rem] text-[var(--ae-text-muted)]">Terminate TLS at nginx or Cloudflare Tunnel</p>
            </div>
          </div>
          <div className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/50 px-3 py-2">
            <AlertTriangle size={15} strokeWidth={1.5} className="mt-0.5 shrink-0 text-[var(--ae-status-warn)]" aria-hidden="true" />
            <div>
              <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">2FA and strong passwords</p>
              <p className="text-[0.75rem] text-[var(--ae-text-muted)]">Require MFA for all administrator accounts</p>
            </div>
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
          <CheckboxControl
            id="security-notice-dismiss-forever"
            label="Don't show again"
            onCheckedChange={(checked) => {
              if (checked === true) {
                localStorage.setItem(SECURITY_NOTICE_DISMISSED_KEY, 'true')
                setIsPermanentlyDismissed(true)
              }
            }}
          />
          <ActionButton
            variant="outline"
            size="sm"
            onClick={() => setIsDismissed(true)}
          >
            Dismiss
          </ActionButton>
        </div>
      </AdminPanelBody>
    </AdminPanel>
  )
}

export function OverviewTab({ enabled }: OverviewTabProps) {
  const [hasMounted, setHasMounted] = useState(false)
  const {
    data: health,
    isLoading: healthLoading,
    isError: healthError,
    error: healthErrorData,
    refetch: refetchHealth,
  } = useSystemHealth(enabled)
  const { data: systemHa, refetch: refetchHa } = useSystemHaStatus(enabled)
  const {
    data: dbInfo,
    isLoading: dbLoading,
    isError: dbError,
    refetch: refetchDb,
  } = useDatabaseInfo(enabled)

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

  const sysMemPercent = health?.memoryUsage?.system?.percentage || 0
  const procMemPercent = health?.memoryUsage?.process?.percentage || 0

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-end">
        <AdminRefreshButton onRefresh={refreshAll} isRefreshing={showLoading} />
      </div>

      {isBackendOffline ? (
        <InlineNotice
          tone="fault"
          title="Backend Unavailable"
          description={
            isNetworkError
              ? 'Cannot connect to the backend — check network connectivity or verify the panel process is running'
              : 'The backend returned an error — inspect server logs for details'
          }
          action={<StatusMark tone="neutral" variant="tag" label="Offline" />}
        />
      ) : null}

      {!isBackendOffline && showCompactStrip ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-4 py-3">
          <div className="flex flex-wrap items-center gap-3">
            <StatusMark tone={getStatusTone(healthStatus)} label={statusTitle} />
            <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
              {health?.uptime ? formatUptime(health.uptime) : '—'} uptime ·{' '}
              {health?.connectedNodes ?? 0}/{health?.totalNodes ?? 0} nodes ·{' '}
              {health?.totalServers ?? 0} servers
            </span>
          </div>
          <StatusMark
            tone={getStatusTone(healthStatus)}
            variant="tag"
            label={getStatusLabel(healthStatus)}
          />
        </div>
      ) : null}

      {!isBackendOffline && !showCompactStrip ? (
        <AdminPanel className={healthStatus === 'unhealthy' ? 'border-[var(--ae-status-fault)]' : 'border-[var(--ae-status-warn)]'}>
          <AdminPanelHeader
            title={statusTitle}
            description={
              healthStatus === 'unhealthy'
                ? 'Critical issues require operator attention'
                : healthStatus === 'degraded'
                  ? 'Degraded subsystem checks detected'
                  : undefined
            }
            actions={
              <StatusMark
                tone={getStatusTone(healthStatus)}
                variant="tag"
                label={getStatusLabel(healthStatus)}
              />
            }
          />
          {hasIssues ? (
            <AdminPanelBody className="space-y-2">
              {health!.statusIssues.map((issue, index) => (
                <InlineNotice
                  key={index}
                  tone={issue.severity === 'critical' ? 'fault' : 'warn'}
                  title={issue.message}
                  description={issue.detail}
                />
              ))}
            </AdminPanelBody>
          ) : null}
        </AdminPanel>
      ) : null}

      <PublicIPWarning
        networkInterfaces={health?.networkInterfaces}
        isLoading={showLoading}
        isBackendOffline={!!isBackendOffline}
      />

      <AdminMetricRow
        className={isBackendOffline ? 'opacity-60' : undefined}
        items={[
          {
            key: 'uptime',
            label: 'Uptime',
            icon: Clock,
            tone: 'neutral',
            value: showLoading ? (
              <SkeletonBlock className="h-5 w-16" />
            ) : health?.uptime ? (
              formatUptime(health.uptime)
            ) : (
              '—'
            ),
          },
          {
            key: 'servers',
            label: 'Servers',
            icon: Server,
            tone: 'live',
            value: showLoading ? (
              <SkeletonBlock className="h-5 w-14" />
            ) : (
              `${health?.activeServers ?? '—'} / ${health?.totalServers ?? '—'}`
            ),
          },
          {
            key: 'nodes',
            label: 'Nodes',
            icon: Globe,
            tone: 'neutral',
            value: showLoading ? (
              <SkeletonBlock className="h-5 w-14" />
            ) : (
              `${health?.connectedNodes ?? '—'} / ${health?.totalNodes ?? '—'}`
            ),
          },
          {
            key: 'users',
            label: 'Users',
            icon: Users,
            tone: 'neutral',
            value: showLoading ? (
              <SkeletonBlock className="h-5 w-10" />
            ) : (
              (dbInfo?.stats?.users ?? '—')
            ),
          },
        ]}
      />

      <div className="grid gap-4 md:grid-cols-2">
        <AdminPanel muted={isBackendOffline}>
          <AdminPanelHeader icon={Monitor} title="Panel host" />
          <AdminPanelBody>
            {showLoading ? (
              <div className="space-y-3">
                <SkeletonBlock className="h-5 w-full" />
                <SkeletonBlock className="h-5 w-full" />
                <SkeletonBlock className="h-5 w-3/4" />
              </div>
            ) : (
              <div>
                <KeyValueRow
                  label="Hostname"
                  value={health?.serverInfo?.hostname || '—'}
                  mono
                  copyValue={health?.serverInfo?.hostname}
                />
                <KeyValueRow
                  label="Platform"
                  value={
                    health?.serverInfo
                      ? `${getPlatformName(health.serverInfo.platform)} (${health.serverInfo.arch})`
                      : '—'
                  }
                />
                <KeyValueRow label="OS version" value={health?.serverInfo?.osRelease || '—'} />
                <KeyValueRow label="CPU cores" value={health?.serverInfo?.cpus ?? '—'} mono />
                <KeyValueRow label="CPU model" value={health?.serverInfo?.cpuModel || '—'} />
                <KeyValueRow label="App version" value={health?.version || '—'} mono />
                <KeyValueRow label="Go runtime" value={health?.nodeVersion || '—'} mono />
              </div>
            )}
          </AdminPanelBody>
        </AdminPanel>

        <AdminPanel muted={isBackendOffline}>
          <AdminPanelHeader icon={Network} title="Network interfaces" />
          <AdminPanelBody>
            {showLoading ? (
              <div className="space-y-2.5">
                <SkeletonBlock className="h-5 w-full" />
                <SkeletonBlock className="h-5 w-full" />
                <SkeletonBlock className="h-5 w-2/3" />
              </div>
            ) : health?.networkInterfaces && health.networkInterfaces.length > 0 ? (
              <div>
                {health.networkInterfaces.map((iface, index) => (
                  <KeyValueRow
                    key={`${iface.name}-${iface.address}-${index}`}
                    label={`${iface.name} (${iface.family})`}
                    value={iface.address}
                    mono
                    copyValue={iface.address}
                  />
                ))}
              </div>
            ) : (
              <EmptyView
                icon={Network}
                title="No network interfaces detected"
                className="py-6"
              />
            )}
          </AdminPanelBody>
        </AdminPanel>

        <AdminPanel muted={isBackendOffline}>
          <AdminPanelHeader icon={Cpu} title="Resource usage" />
          <AdminPanelBody className="space-y-4">
            {showLoading ? (
              <div className="space-y-3">
                <SkeletonBlock className="h-4 w-32" />
                <SkeletonBlock className="h-2 w-full" />
                <SkeletonBlock className="h-4 w-32" />
                <SkeletonBlock className="h-2 w-full" />
              </div>
            ) : (
              <>
                <ProgressMeter
                  label="System memory"
                  value={sysMemPercent}
                  valueLabel={`${sysMemPercent.toFixed(1)}%`}
                  tone={sysMemPercent >= 90 ? 'fault' : sysMemPercent >= 75 ? 'warn' : 'neutral'}
                  detail={
                    health?.memoryUsage?.system
                      ? `${formatBytes(health.memoryUsage.system.used)} / ${formatBytes(health.memoryUsage.system.total)}`
                      : undefined
                  }
                />
                <Divider />
                <ProgressMeter
                  label="Backend process"
                  value={procMemPercent}
                  valueLabel={`${procMemPercent.toFixed(1)}%`}
                  tone={procMemPercent >= 90 ? 'fault' : procMemPercent >= 75 ? 'warn' : 'neutral'}
                  detail={
                    health?.memoryUsage?.process
                      ? `${formatBytes(health.memoryUsage.process.used)} / ${formatBytes(health.memoryUsage.process.total)} Go heap`
                      : undefined
                  }
                />
              </>
            )}
          </AdminPanelBody>
        </AdminPanel>

        <AdminPanel muted={isBackendOffline}>
          <AdminPanelHeader icon={Database} title="Database status" />
          <AdminPanelBody>
            {showLoading ? (
              <div className="space-y-3">
                <SkeletonBlock className="h-5 w-40" />
                <div className="grid grid-cols-3 gap-2 sm:grid-cols-5">
                  {Array.from({ length: 5 }).map((_, i) => (
                    <SkeletonBlock key={i} className="h-14 w-full" />
                  ))}
                </div>
              </div>
            ) : (
              <div className="space-y-4">
                <div className="flex items-center justify-between gap-3">
                  <div className="space-y-1">
                    <StatusMark
                      tone={health?.database?.connected ? 'live' : 'fault'}
                      label={health?.database?.connected ? 'Connected' : 'Disconnected'}
                    />
                    {health?.database?.responseTime !== undefined ? (
                      <p className="flex items-center gap-1 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                        <Zap size={12} strokeWidth={1.5} aria-hidden="true" />
                        <span>{health.database.responseTime}ms</span>
                      </p>
                    ) : null}
                  </div>
                  <Tag tone="neutral">{dbInfo?.type || 'PostgreSQL'}</Tag>
                </div>

                <div className="grid grid-cols-3 gap-2 sm:grid-cols-5">
                  {[
                    { label: 'Servers', value: dbInfo?.stats?.servers || 0 },
                    { label: 'Nodes', value: dbInfo?.stats?.nodes || 0 },
                    { label: 'Templates', value: dbInfo?.stats?.templates || 0 },
                    { label: 'Users', value: dbInfo?.stats?.users || 0 },
                    { label: 'Groups', value: dbInfo?.stats?.groups || 0 },
                  ].map((stat) => (
                    <div
                      key={stat.label}
                      className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/50 px-2 py-2 text-center"
                    >
                      <p className="text-[0.9375rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
                        {stat.value}
                      </p>
                      <p className="text-[0.75rem] text-[var(--ae-text-muted)]">{stat.label}</p>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </AdminPanelBody>
        </AdminPanel>
      </div>

      <HighAvailabilityCard
        ha={haStatus}
        isLoading={showLoading}
        isBackendOffline={!!isBackendOffline}
      />
    </div>
  )
}
