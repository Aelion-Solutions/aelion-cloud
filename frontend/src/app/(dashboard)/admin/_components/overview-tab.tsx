'use client'

import { useState, useMemo, useEffect, useCallback } from 'react'
import Link from 'next/link'
import { formatUptime } from '@aelion/shared'
import { formatBytes } from '@/lib/format-memory'
import { useT } from '@/lib/i18n'
import { useSecurityNoticeStore } from '@/stores/security-notice'
import {
  ActionButton,
  CheckboxControl,
  Divider,
  EmptyView,
  InlineNotice,
  KeyValueRow,
  ProgressMeter,
  Sightline,
  SkeletonBlock,
  StatusMark,
  Tag,
  type StatusTone,
} from '@/ui'
import {
  ArrowUpRight,
  BookOpen,
  Database,
  Cpu,
  Monitor,
  Network,
  Shield,
  Zap,
} from 'lucide-react'
import { useSystemHealth, useSystemHaStatus, useDatabaseInfo } from './hooks'
import { HighAvailabilityCard } from './ha-status-card'
import {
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

function PublicIPWarning({ networkInterfaces, isLoading, isBackendOffline }: PublicIPWarningProps) {
  const t = useT()
  const dismissedForSession = useSecurityNoticeStore((state) => state.dismissedForSession)
  const dismissedPermanently = useSecurityNoticeStore((state) => state.dismissedPermanently)
  const dismissForSession = useSecurityNoticeStore((state) => state.dismissForSession)
  const dismissPermanently = useSecurityNoticeStore((state) => state.dismissPermanently)
  const syncFromStorage = useSecurityNoticeStore((state) => state.syncFromStorage)

  useEffect(() => {
    syncFromStorage()
  }, [syncFromStorage])

  const publicIPs = useMemo(() => {
    if (!networkInterfaces) return []
    return networkInterfaces.filter((iface) => isPublicIP(iface.address))
  }, [networkInterfaces])

  const hasPublicIP = publicIPs.length > 0

  if (dismissedForSession || dismissedPermanently || isLoading || isBackendOffline || !hasPublicIP) {
    return null
  }

  return (
    <AdminPanel className="border-[var(--ae-status-warn)]">
      <AdminPanelHeader
        icon={Shield}
        title={t('admin.overview.securityNotice')}
        description={`Panel reachable via public IP${publicIPs.length > 1 ? 's' : ''}`}
        actions={<StatusMark tone="warn" variant="tag" label={t('vigil.publicIpTitle')} />}
      />
      <AdminPanelBody className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2 text-[0.8125rem] text-[var(--ae-text-secondary)]">
          <span>
            Detected:{' '}
            <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-status-warn-soft)] px-1.5 py-0.5 font-mono text-[0.75rem] text-[var(--ae-status-warn-soft-fg)]">
              {publicIPs.map((ip) => ip.address).join(', ')}
            </code>{' '}
            — restrict direct access behind a reverse proxy or VPN and enforce 2FA.
          </span>
          <Link
            href="/docs/deployment/expose"
            className="inline-flex items-center gap-1.5 text-[0.75rem] font-medium text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
          >
            <BookOpen size={14} strokeWidth={1.5} aria-hidden="true" />
            <span>{t('admin.overview.readHardeningGuide')}</span>
            <ArrowUpRight size={13} strokeWidth={1.5} aria-hidden="true" />
          </Link>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
          <CheckboxControl
            id="security-notice-dismiss-forever"
            label={t('common.dontShowAgain')}
            onCheckedChange={(checked) => {
              if (checked === true) {
                dismissPermanently()
              }
            }}
          />
          <ActionButton
            variant="outline"
            size="sm"
            onClick={() => dismissForSession()}
          >
            {t('common.dismiss')}
          </ActionButton>
        </div>
      </AdminPanelBody>
    </AdminPanel>
  )
}

export function OverviewTab({ enabled }: OverviewTabProps) {
  const t = useT()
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
      ? t('admin.overview.healthy')
      : healthStatus === 'degraded'
        ? t('admin.overview.degraded')
        : healthStatus === 'unhealthy'
          ? t('admin.overview.unhealthy')
          : t('admin.overview.unknown')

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
          title={t('admin.overview.backendUnavailable')}
          description={
            isNetworkError
              ? 'Cannot connect to the backend — check network connectivity or verify the panel process is running'
              : 'The backend returned an error — inspect server logs for details'
          }
          action={<StatusMark tone="neutral" variant="tag" label={t('common.offline')} />}
        />
      ) : null}

      {!isBackendOffline && showCompactStrip ? (
        <div className="ae-status-row relative flex flex-wrap items-center justify-between gap-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] py-3 pl-6 pr-4">
          <Sightline
            orientation="status-line"
            tone={healthStatus === 'healthy' ? 'live' : 'warn'}
          />
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            {healthStatus === 'degraded' ? (
              <StatusMark tone="warn" label={statusTitle} />
            ) : (
              <span className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                {statusTitle}
              </span>
            )}
            <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
              {showLoading ? (
                <SkeletonBlock className="inline-block h-3.5 w-52 align-middle" />
              ) : (
                <>
                  {health?.uptime ? formatUptime(health.uptime) : '—'} {t('admin.overview.uptime')} ·{' '}
                  {health?.connectedNodes ?? 0}/{health?.totalNodes ?? 0}{' '}
                  {t('admin.overview.nodesUnit')} ·{' '}
                  {health?.activeServers ?? 0}/{health?.totalServers ?? 0}{' '}
                  {t('admin.overview.serversUnit')} ·{' '}
                  {dbInfo?.stats?.users ?? 0} {t('admin.overview.usersUnit')}
                </>
              )}
            </span>
          </div>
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
                label={
                  healthStatus === 'healthy'
                    ? t('vigil.statusHealthy')
                    : healthStatus === 'offline'
                      ? t('common.offline')
                      : healthStatus === 'unknown'
                        ? t('common.unknown')
                        : getStatusLabel(healthStatus)
                }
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

      <div className="grid gap-4 md:grid-cols-2">
        <AdminPanel muted={isBackendOffline}>
          <AdminPanelHeader icon={Monitor} title={t('admin.overview.panelHost')} />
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
                  label={t('admin.overview.hostname')}
                  value={health?.serverInfo?.hostname || '—'}
                  mono
                  copyValue={health?.serverInfo?.hostname}
                />
                <KeyValueRow
                  label={t('admin.overview.platform')}
                  value={
                    health?.serverInfo
                      ? `${getPlatformName(health.serverInfo.platform)} (${health.serverInfo.arch})`
                      : '—'
                  }
                />
                <KeyValueRow
                  label={t('admin.overview.osVersion')}
                  value={health?.serverInfo?.osRelease || '—'}
                />
                <KeyValueRow
                  label={t('admin.overview.cpuCores')}
                  value={health?.serverInfo?.cpus ?? '—'}
                  mono
                />
                <KeyValueRow
                  label={t('admin.overview.cpuModel')}
                  value={health?.serverInfo?.cpuModel || '—'}
                />
                <KeyValueRow
                  label={t('admin.overview.appVersion')}
                  value={health?.version || '—'}
                  mono
                />
                <KeyValueRow
                  label={t('admin.overview.goRuntime')}
                  value={health?.nodeVersion || '—'}
                  mono
                />
              </div>
            )}
          </AdminPanelBody>
        </AdminPanel>

        <AdminPanel muted={isBackendOffline}>
          <AdminPanelHeader icon={Network} title={t('admin.overview.networkInterfaces')} />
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
                title={t('admin.overview.noInterfaces')}
                className="py-6"
              />
            )}
          </AdminPanelBody>
        </AdminPanel>

        <AdminPanel muted={isBackendOffline}>
          <AdminPanelHeader icon={Cpu} title={t('admin.overview.resourceUsage')} />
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
                  label={t('admin.overview.systemMemory')}
                  value={sysMemPercent}
                  valueLabel={`${sysMemPercent.toFixed(1)}%`}
                  tone={sysMemPercent >= 90 ? 'fault' : sysMemPercent >= 70 ? 'warn' : 'live'}
                  detail={
                    health?.memoryUsage?.system
                      ? `${formatBytes(health.memoryUsage.system.used)} / ${formatBytes(health.memoryUsage.system.total)}`
                      : undefined
                  }
                />
                <Divider />
                <ProgressMeter
                  label={t('admin.overview.backendProcess')}
                  value={procMemPercent}
                  valueLabel={`${procMemPercent.toFixed(1)}%`}
                  tone={procMemPercent >= 90 ? 'fault' : procMemPercent >= 70 ? 'warn' : 'live'}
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
          <AdminPanelHeader icon={Database} title={t('admin.overview.databaseStatus')} />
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
                    {health?.database?.connected ? (
                      <Tag tone="live">{t('common.connected')}</Tag>
                    ) : (
                      <StatusMark tone="fault" label={t('common.disconnected')} />
                    )}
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
                    { id: 'servers', label: t('nav.servers'), value: dbInfo?.stats?.servers || 0 },
                    { id: 'nodes', label: t('nav.nodes'), value: dbInfo?.stats?.nodes || 0 },
                    { id: 'templates', label: t('nav.templates'), value: dbInfo?.stats?.templates || 0 },
                    { id: 'users', label: t('nav.users'), value: dbInfo?.stats?.users || 0 },
                    { id: 'groups', label: t('nav.groups'), value: dbInfo?.stats?.groups || 0 },
                  ].map((stat) => (
                    <div
                      key={stat.id}
                      className="min-w-0 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/50 px-1.5 py-2 text-center"
                    >
                      <p className="text-[0.9375rem] font-medium tabular-nums text-[var(--ae-text-primary)]">
                        {stat.value}
                      </p>
                      <p className="truncate text-[0.75rem] text-[var(--ae-text-muted)]">
                        {stat.label}
                      </p>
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
