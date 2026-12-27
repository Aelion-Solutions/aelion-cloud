'use client'

import { useState, useEffect, useMemo, useCallback } from 'react'
import {
  AlertTriangle,
  Activity,
  Users,
  CheckCircle2,
  Clock,
  Server,
  Globe,
  BarChart3,
} from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { formatDateTime, formatRelativeTime } from '@/lib/format-date'
import {
  EmptyView,
  ProgressMeter,
  SelectField,
  Sightline,
  SkeletonBlock,
  StatusMark,
  Tag,
  type SightlineTone,
  type TagTone,
} from '@/ui'
import { BackendOfflineNotice } from './backend-offline-notice'
import {
  AdminMetricRow,
  AdminPanel,
  AdminPanelBody,
  AdminPanelHeader,
  AdminRefreshButton,
  formatAdminError,
} from './admin-surface'

interface HealthTabProps {
  enabled: boolean
}

interface HealthEvent {
  id: string
  eventType: string
  statusCode?: number
  endpoint?: string
  errorCode?: string
  errorMessage?: string
  pageUrl?: string
  duration?: number
  timestamp: string
}

interface HealthStats {
  period: string
  summary: {
    totalEvents: number
    errorEvents: number
    warningEvents: number
    uniqueClients: number
    serverErrors: number
    clientErrors: number
    errorRate: number
    serverErrorRate: number
  }
  statusCodeBreakdown: Array<{ statusCode: number; count: number }>
  topErrorEndpoints: Array<{ endpoint: string; count: number }>
  recentEvents: HealthEvent[]
  hourlyTrend: Array<{ hour: string; total: number; errors: number }>
}

const PERIOD_OPTIONS = [
  { value: '1h', label: 'Last hour' },
  { value: '24h', label: 'Last 24h' },
  { value: '7d', label: 'Last 7 days' },
  { value: '30d', label: 'Last 30 days' },
] as const

const CLEANUP_OPTIONS = [
  { value: '7d', label: 'Older than 7 days' },
  { value: '30d', label: 'Older than 30 days' },
  { value: '90d', label: 'Older than 90 days' },
] as const

function getStatusCodeTone(code: number): TagTone {
  if (code >= 500) return 'fault'
  if (code >= 400) return 'warn'
  if (code >= 300) return 'active'
  return 'live'
}

function getEventSightlineTone(eventType: string): SightlineTone {
  if (eventType === 'error') return 'fault'
  if (eventType === 'warning') return 'warn'
  if (eventType === 'network') return 'active'
  return 'muted'
}

export function HealthTab({ enabled, canCleanup = true }: HealthTabProps & { canCleanup?: boolean }) {
  const [stats, setStats] = useState<HealthStats | null>(null)
  const [isLoading, setIsLoading] = useState(true)
  const [isRefreshing, setIsRefreshing] = useState(false)
  const [isBackendOffline, setIsBackendOffline] = useState(false)
  const [period, setPeriod] = useState('24h')
  const [cleanupValue, setCleanupValue] = useState<string | undefined>(undefined)
  const [isCleaning, setIsCleaning] = useState(false)

  const fetchStats = useCallback(
    async (showRefreshing = false) => {
      if (showRefreshing) setIsRefreshing(true)
      try {
        const response = await api.get(`/api/client-health/stats?period=${period}`)
        if (response.data.success) {
          setStats(response.data.data)
          setIsBackendOffline(false)
        }
      } catch (error: unknown) {
        const apiError = error as { response?: unknown }
        if (!apiError.response) {
          setIsBackendOffline(true)
        } else {
          toast.error(formatAdminError(error, 'Failed to fetch health stats'))
        }
      } finally {
        setIsLoading(false)
        setIsRefreshing(false)
      }
    },
    [period],
  )

  useEffect(() => {
    if (!enabled) return
    void fetchStats()
  }, [enabled, fetchStats])

  const handleCleanup = async (olderThan: string) => {
    setIsCleaning(true)
    setCleanupValue(olderThan)
    try {
      const response = await api.delete(`/api/client-health/cleanup?olderThan=${olderThan}`)
      if (response.data.success) {
        toast.success(`Cleaned up ${response.data.data.deleted} old events`)
        void fetchStats()
      }
    } catch {
      toast.error('Failed to cleanup events')
    } finally {
      setIsCleaning(false)
      setCleanupValue(undefined)
    }
  }

  const healthScore = useMemo(() => {
    if (!stats) return 100
    const { errorRate, serverErrorRate } = stats.summary
    let score = 100
    score -= serverErrorRate * 5
    score -= (errorRate - serverErrorRate) * 2
    return Math.max(0, Math.min(100, Math.round(score)))
  }, [stats])

  if (!enabled) return null

  if (isBackendOffline) {
    return <BackendOfflineNotice onRetry={() => void fetchStats()} />
  }

  const scoreTone =
    healthScore >= 95 ? 'live' : healthScore >= 85 ? 'active' : healthScore >= 70 ? 'warn' : 'fault'

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Client Health</h2>

      {isLoading ? (
        <div className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {Array.from({ length: 4 }).map((_, i) => (
              <SkeletonBlock key={i} className="h-[72px] w-full" radius="md" />
            ))}
          </div>
          <AdminPanel>
            <AdminPanelHeader title={<SkeletonBlock className="h-4 w-40" />} />
            <AdminPanelBody>
              <SkeletonBlock className="h-32 w-full" />
            </AdminPanelBody>
          </AdminPanel>
        </div>
      ) : stats ? (
        <>
          <AdminMetricRow
            items={[
              {
                key: 'score',
                label: 'Health Score',
                value: `${healthScore}%`,
                icon: Activity,
                tone: scoreTone,
              },
              {
                key: 'server-errors',
                label: 'Server errors (5xx)',
                value: stats.summary.serverErrors,
                icon: Server,
                tone: stats.summary.serverErrors > 0 ? 'fault' : 'neutral',
              },
              {
                key: 'client-errors',
                label: 'Client errors (4xx)',
                value: stats.summary.clientErrors,
                icon: AlertTriangle,
                tone: stats.summary.clientErrors > 0 ? 'warn' : 'neutral',
              },
              {
                key: 'clients',
                label: 'Unique clients',
                value: stats.summary.uniqueClients,
                icon: Users,
                tone: 'neutral',
              },
            ]}
          />

          <div className="grid gap-4 lg:grid-cols-2">
            <AdminPanel>
              <AdminPanelHeader
                icon={BarChart3}
                title="Status code breakdown"
                description="Distribution of recorded HTTP status codes"
              />
              <AdminPanelBody>
                {stats.statusCodeBreakdown.length === 0 ? (
                  <EmptyView
                    icon={CheckCircle2}
                    title="No error status codes recorded"
                    className="py-6"
                  />
                ) : (
                  <div className="space-y-3">
                    {stats.statusCodeBreakdown.map(({ statusCode, count }) => {
                      const total = Math.max(1, stats.summary.totalEvents)
                      const percentage = (count / total) * 100
                      const tone = getStatusCodeTone(statusCode)
                      return (
                        <ProgressMeter
                          key={statusCode}
                          label={`HTTP ${statusCode}`}
                          value={percentage}
                          valueLabel={`${count} (${percentage.toFixed(1)}%)`}
                          tone={
                            tone === 'live'
                              ? 'live'
                              : tone === 'fault'
                                ? 'fault'
                                : tone === 'warn'
                                  ? 'warn'
                                  : 'neutral'
                          }
                          size="sm"
                        />
                      )
                    })}
                  </div>
                )}
              </AdminPanelBody>
            </AdminPanel>

            <AdminPanel>
              <AdminPanelHeader
                icon={Globe}
                title="Top error endpoints"
                description="API routes with the most recorded failures"
              />
              <AdminPanelBody>
                {stats.topErrorEndpoints.length === 0 ? (
                  <EmptyView
                    icon={CheckCircle2}
                    title="No endpoint errors recorded"
                    className="py-6"
                  />
                ) : (
                  <div className="divide-y divide-[var(--ae-border-subtle)] rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)]">
                    {stats.topErrorEndpoints.map(({ endpoint, count }, index) => (
                      <div
                        key={endpoint}
                        className="flex items-center justify-between gap-3 px-3 py-2"
                      >
                        <div className="flex min-w-0 items-center gap-2">
                          <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                            {index + 1}.
                          </span>
                          <code className="truncate font-mono text-[0.75rem] text-[var(--ae-text-primary)]">
                            {endpoint}
                          </code>
                        </div>
                        <Tag tone="mono" className="shrink-0">
                          {count}
                        </Tag>
                      </div>
                    ))}
                  </div>
                )}
              </AdminPanelBody>
            </AdminPanel>
          </div>

          <AdminPanel>
            <AdminPanelHeader
              icon={Clock}
              title="Recent events"
              description="Latest client health telemetry records"
              actions={
                <>
                  <div className="w-36">
                    <SelectField
                      aria-label="Time range"
                      value={period}
                      onValueChange={setPeriod}
                      options={PERIOD_OPTIONS}
                    />
                  </div>
                  {canCleanup ? (
                    <div className="w-44">
                      <SelectField
                        aria-label="Cleanup events"
                        placeholder="Cleanup events"
                        value={cleanupValue}
                        onValueChange={(value) => void handleCleanup(value)}
                        disabled={isCleaning}
                        options={CLEANUP_OPTIONS}
                      />
                    </div>
                  ) : null}
                  <AdminRefreshButton
                    onRefresh={() => fetchStats(true)}
                    isRefreshing={isRefreshing}
                    iconOnly
                  />
                </>
              }
            />
            <AdminPanelBody className="p-0">
              {stats.recentEvents.length === 0 ? (
                <EmptyView
                  icon={CheckCircle2}
                  title="No events recorded in this period"
                  className="rounded-none border-0 py-8"
                />
              ) : (
                <div className="max-h-[420px] divide-y divide-[var(--ae-border-subtle)] overflow-y-auto">
                  {stats.recentEvents.map((event) => (
                    <div
                      key={event.id}
                      className="ae-status-row relative flex flex-wrap items-start justify-between gap-3 py-3 pl-6 pr-4 transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                    >
                      <Sightline
                        orientation="status-line"
                        tone={getEventSightlineTone(event.eventType)}
                      />
                      <div className="min-w-0 flex-1 space-y-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <StatusMark
                            tone={
                              event.eventType === 'error'
                                ? 'fault'
                                : event.eventType === 'warning'
                                  ? 'warn'
                                  : event.eventType === 'network'
                                    ? 'active'
                                    : 'neutral'
                            }
                            variant="tag"
                            label={event.eventType}
                          />
                          {event.statusCode ? (
                            <Tag
                              tone={getStatusCodeTone(event.statusCode)}
                              className="font-mono tabular-nums"
                            >
                              {event.statusCode}
                            </Tag>
                          ) : null}
                          {event.duration !== undefined ? (
                            <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                              {event.duration}ms
                            </span>
                          ) : null}
                        </div>
                        {event.endpoint ? (
                          <code className="block truncate font-mono text-[0.75rem] text-[var(--ae-text-primary)]">
                            {event.endpoint}
                          </code>
                        ) : null}
                        {event.errorMessage ? (
                          <p className="truncate text-[0.75rem] text-[var(--ae-text-secondary)]">
                            {event.errorMessage}
                          </p>
                        ) : null}
                      </div>
                      <span
                        title={formatDateTime(event.timestamp, { includeSeconds: true })}
                        className="shrink-0 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]"
                      >
                        {formatRelativeTime(event.timestamp)}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </AdminPanelBody>
          </AdminPanel>
        </>
      ) : null}
    </div>
  )
}
