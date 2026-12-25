'use client'

import { useState, useEffect, useMemo, useCallback } from 'react'
import { PanelShell, PanelToolbar, PanelBody, PanelEmpty, MetricStrip } from '@/components/shell'
import { Badge } from '@/components/ui/badge'
import { Progress } from '@/components/ui/progress'
import { Skeleton } from '@/components/ui/skeleton'
import { ScrollArea } from '@/components/ui/scroll-area'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  AlertTriangle,
  Activity,
  Users,
  AlertCircle,
  CheckCircle2,
  Clock,
  Server,
  Globe,
  Trash2,
  XCircle,
  BarChart3,
} from 'lucide-react'
import { api } from '@/lib/api'
import { toast } from 'sonner'
import { formatDistanceToNow } from 'date-fns'
import { RefreshButton } from '@/components/refresh-button'
import { BackendOfflineNotice } from './backend-offline-notice'

interface HealthTabProps {
  enabled: boolean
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
  recentEvents: Array<{
    id: string
    eventType: string
    statusCode?: number
    endpoint?: string
    errorCode?: string
    errorMessage?: string
    pageUrl?: string
    duration?: number
    timestamp: string
  }>
  hourlyTrend: Array<{ hour: string; total: number; errors: number }>
}

function getStatusCodeBadge(code: number): string {
  if (code >= 500) return 'bg-destructive/10 text-destructive border-destructive/20'
  if (code >= 400) return 'bg-warning/10 text-warning border-warning/20'
  if (code >= 300) return 'bg-primary/10 text-primary border-primary/20'
  return 'bg-success/10 text-success border-success/20'
}

function getEventTypeBadge(type: string): string {
  switch (type) {
    case 'error': return 'bg-destructive/10 text-destructive border-destructive/20'
    case 'warning': return 'bg-warning/10 text-warning border-warning/20'
    case 'network': return 'bg-accent/10 text-accent border-accent/20'
    default: return 'bg-muted text-muted-foreground border-border'
  }
}

export function HealthTab({ enabled }: HealthTabProps) {
  const [stats, setStats] = useState<HealthStats | null>(null)
  const [isLoading, setIsLoading] = useState(true)
  const [isRefreshing, setIsRefreshing] = useState(false)
  const [isBackendOffline, setIsBackendOffline] = useState(false)
  const [period, setPeriod] = useState('24h')
  const [isCleaning, setIsCleaning] = useState(false)

  const fetchStats = useCallback(async (showRefreshing = false) => {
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
        toast.error('Failed to fetch health stats')
      }
    } finally {
      setIsLoading(false)
      setIsRefreshing(false)
    }
  }, [period])

  useEffect(() => {
    void fetchStats()
  }, [fetchStats])

  const handleCleanup = async (olderThan: string) => {
    setIsCleaning(true)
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
    return <BackendOfflineNotice onRetry={() => fetchStats()} />
  }

  return (
    <div className="space-y-3">
      <h2 className="sr-only">Client Health</h2>

      {isLoading ? (
        <div className="space-y-3">
          <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
            {Array.from({ length: 4 }).map((_, i) => (
              <Skeleton key={i} className="h-16 w-full rounded-lg" />
            ))}
          </div>
          <PanelShell>
            <PanelToolbar>
              <Skeleton className="h-4 w-40" />
              <div className="flex items-center gap-2">
                <Select value={period} onValueChange={setPeriod}>
                  <SelectTrigger className="w-32 h-8">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="1h">Last Hour</SelectItem>
                    <SelectItem value="24h">Last 24h</SelectItem>
                    <SelectItem value="7d">Last 7 Days</SelectItem>
                    <SelectItem value="30d">Last 30 Days</SelectItem>
                  </SelectContent>
                </Select>
                <RefreshButton
                  onRefresh={() => fetchStats(true)}
                  isRefreshing={isRefreshing}
                  iconOnly
                  size="sm"
                  className="h-7 w-7"
                />
              </div>
            </PanelToolbar>
            <PanelBody>
              <Skeleton className="h-32 w-full" />
            </PanelBody>
          </PanelShell>
        </div>
      ) : stats ? (
        <>
          <MetricStrip
            items={[
              {
                key: 'score',
                label: 'Health Score',
                value: `${healthScore}%`,
                icon: Activity,
                tone: healthScore >= 95 ? 'success' : healthScore >= 85 ? 'primary' : healthScore >= 70 ? 'warning' : 'destructive',
              },
              {
                key: 'server-errors',
                label: 'Server Errors (5xx)',
                value: stats.summary.serverErrors,
                icon: Server,
                tone: 'destructive',
              },
              {
                key: 'client-errors',
                label: 'Client Errors (4xx)',
                value: stats.summary.clientErrors,
                icon: AlertTriangle,
                tone: 'warning',
              },
              {
                key: 'clients',
                label: 'Unique Clients',
                value: stats.summary.uniqueClients,
                icon: Users,
                tone: 'default',
              },
            ]}
          />

          <div className="grid gap-3 lg:grid-cols-2">
            <PanelShell>
              <PanelToolbar>
                <div>
                  <p className="flex items-center gap-2 text-sm font-medium">
                    <BarChart3 className="h-4 w-4" />
                    Status Code Breakdown
                  </p>
                  <p className="text-xs text-muted-foreground">
                    Distribution of HTTP status codes
                  </p>
                </div>
              </PanelToolbar>
              <PanelBody>
                {stats.statusCodeBreakdown.length === 0 ? (
                  <PanelEmpty
                    icon={CheckCircle2}
                    title="No error status codes recorded"
                    className="py-4"
                  />
                ) : (
                  <div className="space-y-3">
                    {stats.statusCodeBreakdown.map(({ statusCode, count }) => {
                      const percentage = (count / stats.summary.totalEvents) * 100
                      return (
                        <div key={statusCode} className="space-y-1">
                          <div className="flex items-center justify-between text-sm">
                            <Badge className={getStatusCodeBadge(statusCode)}>
                              {statusCode}
                            </Badge>
                            <span className="text-muted-foreground">
                              {count} ({percentage.toFixed(1)}%)
                            </span>
                          </div>
                          <Progress 
                            value={percentage} 
                            className="h-1.5" 
                          />
                        </div>
                      )
                    })}
                  </div>
                )}
              </PanelBody>
            </PanelShell>

            <PanelShell>
              <PanelToolbar>
                <div>
                  <p className="flex items-center gap-2 text-sm font-medium">
                    <Globe className="h-4 w-4" />
                    Top Error Endpoints
                  </p>
                  <p className="text-xs text-muted-foreground">
                    Endpoints with most errors
                  </p>
                </div>
              </PanelToolbar>
              <PanelBody>
                {stats.topErrorEndpoints.length === 0 ? (
                  <PanelEmpty
                    icon={CheckCircle2}
                    title="No endpoint errors recorded"
                    className="py-4"
                  />
                ) : (
                  <div className="space-y-2">
                    {stats.topErrorEndpoints.map(({ endpoint, count }, index) => (
                      <div 
                        key={endpoint} 
                        className="flex items-center justify-between p-2 rounded-lg bg-muted/50"
                      >
                        <div className="flex items-center gap-2 min-w-0">
                          <span className="text-xs text-muted-foreground font-mono">
                            {index + 1}.
                          </span>
                          <code className="text-xs truncate">
                            {endpoint}
                          </code>
                        </div>
                        <Badge variant="outline" className="shrink-0">
                          {count}
                        </Badge>
                      </div>
                    ))}
                  </div>
                )}
              </PanelBody>
            </PanelShell>
          </div>

          <PanelShell>
            <PanelToolbar>
              <div>
                <p className="flex items-center gap-2 text-sm font-medium">
                  <Clock className="h-4 w-4" />
                  Recent Events
                </p>
                <p className="text-xs text-muted-foreground">
                  Latest client health events
                </p>
              </div>
              <div className="flex items-center gap-2">
                <Select value={period} onValueChange={setPeriod}>
                  <SelectTrigger className="w-32 h-8">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="1h">Last Hour</SelectItem>
                    <SelectItem value="24h">Last 24h</SelectItem>
                    <SelectItem value="7d">Last 7 Days</SelectItem>
                    <SelectItem value="30d">Last 30 Days</SelectItem>
                  </SelectContent>
                </Select>
                <Select onValueChange={handleCleanup} disabled={isCleaning}>
                  <SelectTrigger className="w-40 h-8">
                    <Trash2 className="h-4 w-4 mr-2" />
                    <SelectValue placeholder="Cleanup..." />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="7d">Older than 7 days</SelectItem>
                    <SelectItem value="30d">Older than 30 days</SelectItem>
                    <SelectItem value="90d">Older than 90 days</SelectItem>
                  </SelectContent>
                </Select>
                <RefreshButton
                  onRefresh={() => fetchStats(true)}
                  isRefreshing={isRefreshing}
                  iconOnly
                  size="sm"
                  className="h-7 w-7"
                />
              </div>
            </PanelToolbar>
            <PanelBody>
              {stats.recentEvents.length === 0 ? (
                <PanelEmpty
                  icon={CheckCircle2}
                  title="No events recorded in this period"
                  className="py-4"
                />
              ) : (
                <ScrollArea className="h-[400px]">
                  <div className="space-y-2">
                    {stats.recentEvents.map((event) => (
                      <div 
                        key={event.id} 
                        className="flex items-start gap-3 p-3 rounded-lg border bg-card hover:bg-muted/50 transition-colors"
                      >
                        <div className="shrink-0 mt-0.5">
                          {event.eventType === 'error' ? (
                            <XCircle className="h-4 w-4 text-destructive" />
                          ) : event.eventType === 'warning' ? (
                            <AlertTriangle className="h-4 w-4 text-warning" />
                          ) : (
                            <AlertCircle className="h-4 w-4 text-accent" />
                          )}
                        </div>
                        <div className="flex-1 min-w-0 space-y-1">
                          <div className="flex items-center gap-2 flex-wrap">
                            <Badge className={getEventTypeBadge(event.eventType)}>
                              {event.eventType}
                            </Badge>
                            {event.statusCode && (
                              <Badge className={getStatusCodeBadge(event.statusCode)}>
                                {event.statusCode}
                              </Badge>
                            )}
                            {event.duration && (
                              <span className="text-xs text-muted-foreground">
                                {event.duration}ms
                              </span>
                            )}
                          </div>
                          {event.endpoint && (
                            <code className="text-xs text-muted-foreground block truncate">
                              {event.endpoint}
                            </code>
                          )}
                          {event.errorMessage && (
                            <p className="text-xs text-muted-foreground truncate">
                              {event.errorMessage}
                            </p>
                          )}
                        </div>
                        <div className="shrink-0 text-xs text-muted-foreground">
                          {formatDistanceToNow(new Date(event.timestamp), { addSuffix: true })}
                        </div>
                      </div>
                    ))}
                  </div>
                </ScrollArea>
              )}
            </PanelBody>
          </PanelShell>
        </>
      ) : null}
    </div>
  )
}
