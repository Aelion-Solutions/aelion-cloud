'use client'

import { useState, useEffect, useCallback, useMemo, useRef } from 'react'
import { subDays, endOfDay } from 'date-fns'
import {
  Activity,
  Search,
  RefreshCw,
  Download,
  Trash2,
  AlertCircle,
  AlertTriangle,
  ChevronLeft,
  ChevronRight,
  Radio,
  FileJson,
  User,
  Terminal,
  Pause,
  Play,
} from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { useLogsSubscription, type StreamConnectionStatus } from '@/lib/rpc'
import { formatDateTime } from '@/lib/format-date'
import { cn } from '@/lib/utils'
import {
  ActionButton,
  ConfirmModal,
  EmptyView,
  Field,
  KeyValueRow,
  LedgerTable,
  SelectField,
  Sightline,
  SkeletonBlock,
  StatusMark,
  Tag,
  VantageModal,
  type LedgerColumn,
  type LedgerRowStatus,
  type StatusTone,
} from '@/ui'
import {
  AdminMetricRow,
  AdminPanel,
  AdminPanelBody,
  AdminPanelHeader,
  AdminRefreshButton,
} from './admin-surface'

interface SystemLog {
  id: string
  source: string
  level: string
  message: string
  context?: Record<string, unknown>
  stackTrace?: string
  nodeId?: string
  serverId?: string
  userId?: string
  sessionId?: string
  timestamp: string
}

interface AuditLog {
  id: string
  userId?: string
  username?: string
  action: string
  resource: string
  resourceId?: string
  details?: Record<string, unknown>
  ipAddress?: string
  userAgent?: string
  timestamp: string
}

interface LogStats {
  totalLogs: number
  recentErrors: number
  recentWarnings: number
  byLevel: Record<string, number>
  bySource: Record<string, number>
}

interface AuditStats {
  totalActions: number
  recentActions: number
  byAction: Record<string, number>
  byUser: Array<{ userId: string; username: string; count: number }>
}

interface LogsTabProps {
  enabled: boolean
  canReadSystem?: boolean
  canReadAudit?: boolean
  canDeleteLogs?: boolean
}

const LEVEL_META: Record<string, { label: string; tone: StatusTone; rowStatus: LedgerRowStatus }> = {
  debug: { label: 'Debug', tone: 'neutral', rowStatus: 'muted' },
  info: { label: 'Info', tone: 'active', rowStatus: 'active' },
  warn: { label: 'Warning', tone: 'warn', rowStatus: 'warn' },
  error: { label: 'Error', tone: 'fault', rowStatus: 'fault' },
  fatal: { label: 'Fatal', tone: 'fault', rowStatus: 'fault' },
}

const SOURCE_LABELS: Record<string, string> = {
  backend: 'Backend',
  daemon: 'Daemon',
  database: 'Database',
  api: 'API',
  socket: 'RPC (legacy)',
  rpc: 'RPC',
  client: 'Client',
  node: 'Node',
  server: 'MC Server',
  jobs: 'Jobs',
  system: 'System',
}

const LEVEL_OPTIONS = [
  { value: '__all__', label: 'All levels' },
  ...Object.entries(LEVEL_META).map(([value, meta]) => ({ value, label: meta.label })),
]

const SOURCE_OPTIONS = [
  { value: '__all__', label: 'All sources' },
  ...Object.entries(SOURCE_LABELS).map(([value, label]) => ({ value, label })),
]

const ACTION_OPTIONS = [
  { value: '__all__', label: 'All actions' },
  { value: 'login', label: 'Login' },
  { value: 'logout', label: 'Logout' },
  { value: 'create', label: 'Create' },
  { value: 'update', label: 'Update' },
  { value: 'delete', label: 'Delete' },
  { value: 'start', label: 'Start' },
  { value: 'stop', label: 'Stop' },
]

const AUDIT_RESOURCE_OPTIONS = [
  { value: '__all__', label: 'All resources' },
  { value: 'auth', label: 'auth' },
  { value: 'users', label: 'users' },
  { value: 'servers', label: 'servers' },
  { value: 'nodes', label: 'nodes' },
  { value: 'groups', label: 'groups' },
  { value: 'templates', label: 'templates' },
  { value: 'roles', label: 'roles' },
  { value: 'settings', label: 'settings' },
  { value: 'logs', label: 'logs' },
  { value: 'console', label: 'console' },
  { value: 'jobs', label: 'jobs' },
]

function toDateInputValue(date?: Date): string {
  if (!date || Number.isNaN(date.getTime())) return ''
  return date.toISOString().slice(0, 10)
}

export function LogsTab({
  enabled,
  canReadSystem,
  canReadAudit,
  canDeleteLogs = true,
}: LogsTabProps) {
  const allowSystem = enabled && (canReadSystem ?? true)
  const allowAudit = enabled && (canReadAudit ?? true)
  const allowExport = allowAudit
  const allowCleanup = enabled && canDeleteLogs
  const [activeTab, setActiveTab] = useState<'system' | 'audit'>(() =>
    allowSystem ? 'system' : 'audit',
  )
  let effectiveTab: 'system' | 'audit' = activeTab
  if (activeTab === 'system' && !allowSystem) {
    effectiveTab = 'audit'
  } else if (activeTab === 'audit' && !allowAudit) {
    effectiveTab = 'system'
  }

  const [systemLogs, setSystemLogs] = useState<SystemLog[]>([])
  const [systemStats, setSystemStats] = useState<LogStats | null>(null)
  const [systemLoading, setSystemLoading] = useState(true)
  const [systemTotal, setSystemTotal] = useState(0)
  const [systemOffset, setSystemOffset] = useState(0)

  const [auditLogs, setAuditLogs] = useState<AuditLog[]>([])
  const [auditStats, setAuditStats] = useState<AuditStats | null>(null)
  const [auditLoading, setAuditLoading] = useState(true)
  const [auditTotal, setAuditTotal] = useState(0)
  const [auditOffset, setAuditOffset] = useState(0)

  const [searchQuery, setSearchQuery] = useState('')
  const [levelFilter, setLevelFilter] = useState<string>('__all__')
  const [sourceFilter, setSourceFilter] = useState<string>('__all__')
  const [actionFilter, setActionFilter] = useState<string>('__all__')
  const [resourceFilter, setResourceFilter] = useState<string>('__all__')
  const [resourceIdFilter, setResourceIdFilter] = useState('')
  const [dateRange, setDateRange] = useState<{ from?: Date; to?: Date }>({
    from: subDays(new Date(), 7),
  })

  const [isStreaming, setIsStreaming] = useState(true)
  const [isPaused, setIsPaused] = useState(false)
  const [streamConnected, setStreamConnected] = useState(false)
  const [streamReconnecting, setStreamReconnecting] = useState(false)
  const disconnectNotifiedRef = useRef(false)
  const [selectedLog, setSelectedLog] = useState<SystemLog | AuditLog | null>(null)
  const [cleanupConfirmOpen, setCleanupConfirmOpen] = useState(false)

  const limit = 50

  const streamedLogMatchesFilters = useCallback(
    (log: SystemLog) => {
      if (searchQuery) {
        const q = searchQuery.toLowerCase()
        if (!log.message.toLowerCase().includes(q) && !log.source.toLowerCase().includes(q)) {
          return false
        }
      }
      if (levelFilter !== '__all__' && log.level !== levelFilter) return false
      if (
        sourceFilter !== '__all__' &&
        log.source !== sourceFilter &&
        !(sourceFilter === 'rpc' && log.source === 'socket')
      ) {
        return false
      }
      const ts = new Date(log.timestamp).getTime()
      if (dateRange.from && ts < dateRange.from.getTime()) return false
      if (dateRange.to && ts > endOfDay(dateRange.to).getTime()) return false
      return true
    },
    [searchQuery, levelFilter, sourceFilter, dateRange],
  )

  const fetchSystemLogs = useCallback(
    async (offset = 0) => {
      if (!allowSystem) return
      setSystemLoading(true)
      try {
        const params = new URLSearchParams()
        params.set('limit', limit.toString())
        params.set('offset', offset.toString())
        if (searchQuery) params.set('search', searchQuery)
        if (levelFilter !== '__all__') params.set('level', levelFilter)
        if (sourceFilter !== '__all__') params.set('source', sourceFilter)
        if (dateRange.from) params.set('startDate', dateRange.from.toISOString())
        if (dateRange.to) params.set('endDate', endOfDay(dateRange.to).toISOString())

        const res = await api.get(`/api/logs/system?${params}`)
        setSystemLogs(res.data.data.logs)
        setSystemTotal(res.data.data.total)
        setSystemOffset(offset)
      } catch {
        toast.error('Failed to fetch system logs')
      } finally {
        setSystemLoading(false)
      }
    },
    [allowSystem, searchQuery, levelFilter, sourceFilter, dateRange],
  )

  const fetchAuditLogs = useCallback(
    async (offset = 0) => {
      if (!allowAudit) return
      setAuditLoading(true)
      try {
        const params = new URLSearchParams()
        params.set('limit', limit.toString())
        params.set('offset', offset.toString())
        if (searchQuery) params.set('search', searchQuery)
        if (actionFilter !== '__all__') params.set('action', actionFilter)
        if (resourceFilter !== '__all__') params.set('resource', resourceFilter)
        if (resourceIdFilter.trim()) params.set('resourceId', resourceIdFilter.trim())
        if (dateRange.from) params.set('startDate', dateRange.from.toISOString())
        if (dateRange.to) params.set('endDate', endOfDay(dateRange.to).toISOString())

        const res = await api.get(`/api/logs/audit?${params}`)
        setAuditLogs(res.data.data.logs)
        setAuditTotal(res.data.data.total)
        setAuditOffset(offset)
      } catch {
        toast.error('Failed to fetch audit logs')
      } finally {
        setAuditLoading(false)
      }
    },
    [allowAudit, searchQuery, actionFilter, resourceFilter, resourceIdFilter, dateRange],
  )

  const fetchStats = useCallback(async () => {
    if (!allowSystem && !allowAudit) return
    try {
      const tasks: Promise<void>[] = []
      if (allowSystem) {
        tasks.push(
          api.get('/api/logs/system/stats').then((res) => {
            setSystemStats(res.data.data)
          }),
        )
      }
      if (allowAudit) {
        tasks.push(
          api.get('/api/logs/audit/stats').then((res) => {
            setAuditStats(res.data.data)
          }),
        )
      }
      await Promise.all(tasks)
    } catch (error) {
      console.error('Failed to fetch stats:', error)
    }
  }, [allowSystem, allowAudit])

  useEffect(() => {
    if (allowSystem || allowAudit) {
      void fetchStats()
    }
  }, [allowSystem, allowAudit, fetchStats])

  useEffect(() => {
    if (!enabled) return
    if (effectiveTab === 'system' && allowSystem) {
      void fetchSystemLogs(0)
    } else if (effectiveTab === 'audit' && allowAudit) {
      void fetchAuditLogs(0)
    }
  }, [enabled, effectiveTab, allowSystem, allowAudit, fetchSystemLogs, fetchAuditLogs])

  const logStream = useLogsSubscription(
    {
      onConnect: () => {
        setStreamConnected(true)
        setStreamReconnecting(false)
        disconnectNotifiedRef.current = false
      },
      onStatusChange: (nextStatus: StreamConnectionStatus) => {
        setStreamConnected(nextStatus === 'connected')
        setStreamReconnecting(nextStatus === 'reconnecting')
      },
      onError: () => {
        setStreamConnected(false)
        setStreamReconnecting(true)
        if (!disconnectNotifiedRef.current) {
          disconnectNotifiedRef.current = true
          toast.error('Log stream disconnected. Reconnecting automatically...')
        }
      },
      onLog: (log) => {
        if (isPaused) return
        if (!streamedLogMatchesFilters(log)) return
        setSystemLogs((prev) => {
          if (prev.some((row) => row.id === log.id)) return prev
          return [log, ...prev.slice(0, limit - 1)]
        })
        setSystemTotal((prev) => prev + 1)
        if (log.level === 'error' || log.level === 'fatal') {
          setSystemStats((stats) =>
            stats
              ? { ...stats, recentErrors: stats.recentErrors + 1, totalLogs: stats.totalLogs + 1 }
              : stats,
          )
        } else if (log.level === 'warn') {
          setSystemStats((stats) =>
            stats
              ? { ...stats, recentWarnings: stats.recentWarnings + 1, totalLogs: stats.totalLogs + 1 }
              : stats,
          )
        } else {
          setSystemStats((stats) => (stats ? { ...stats, totalLogs: stats.totalLogs + 1 } : stats))
        }
      },
    },
    isStreaming && allowSystem && effectiveTab === 'system',
  )

  const handleExport = async () => {
    try {
      const startDate = dateRange.from ? dateRange.from.toISOString() : undefined
      const endDate = dateRange.to ? endOfDay(dateRange.to).toISOString() : undefined
      const payload =
        effectiveTab === 'audit'
          ? {
              format: 'json',
              includeAudit: true,
              includeSystem: false,
              auditFilters: {
                ...(searchQuery ? { search: searchQuery } : {}),
                ...(actionFilter !== '__all__' ? { actions: [actionFilter] } : {}),
                ...(resourceFilter !== '__all__' ? { resource: resourceFilter } : {}),
                ...(resourceIdFilter.trim() ? { resourceId: resourceIdFilter.trim() } : {}),
                ...(startDate ? { startDate } : {}),
                ...(endDate ? { endDate } : {}),
              },
            }
          : {
              format: 'json',
              includeAudit: false,
              includeSystem: true,
              systemFilters: {
                ...(searchQuery ? { search: searchQuery } : {}),
                ...(levelFilter !== '__all__' ? { levels: [levelFilter] } : {}),
                ...(sourceFilter !== '__all__' ? { sources: [sourceFilter] } : {}),
                ...(startDate ? { startDate } : {}),
                ...(endDate ? { endDate } : {}),
              },
            }

      const res = await api.post('/api/logs/export', payload)
      const exportPayload = res.data?.data ?? res.data
      const blob = new Blob([JSON.stringify(exportPayload, null, 2)], {
        type: 'application/json',
      })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      const stamp = new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19)
      a.download = `logs-${effectiveTab}-${stamp}.json`
      a.click()
      URL.revokeObjectURL(url)
      toast.success('Logs exported successfully')
    } catch {
      toast.error('Failed to export logs')
    }
  }

  const executeCleanup = async () => {
    try {
      const endpoint = effectiveTab === 'system' ? '/api/logs/system' : '/api/logs/audit'
      const res = await api.delete(endpoint)
      const deleted = res.data?.data?.deleted ?? 0
      toast.success(`Cleaned up ${deleted} logs`)
      setCleanupConfirmOpen(false)
      if (effectiveTab === 'system') {
        void fetchSystemLogs(0)
      } else {
        void fetchAuditLogs(0)
      }
      void fetchStats()
    } catch {
      toast.error('Failed to cleanup logs')
    }
  }

  const systemColumns = useMemo<LedgerColumn<SystemLog>[]>(
    () => [
      {
        id: 'timestamp',
        header: 'Timestamp',
        numeric: true,
        className: 'w-44 whitespace-nowrap',
        render: (log) => (
          <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
            {formatDateTime(log.timestamp, { includeSeconds: true })}
          </span>
        ),
      },
      {
        id: 'level',
        header: 'Level',
        className: 'w-28',
        render: (log) => {
          const meta = LEVEL_META[log.level] ?? LEVEL_META.info
          return <StatusMark tone={meta.tone} variant="tag" label={meta.label} />
        },
      },
      {
        id: 'source',
        header: 'Source',
        className: 'w-28',
        render: (log) => (
          <span className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
            {SOURCE_LABELS[log.source] ?? log.source}
          </span>
        ),
      },
      {
        id: 'message',
        header: 'Message',
        className: 'max-w-[440px]',
        render: (log) => (
          <span className="block truncate font-mono text-[0.8125rem] text-[var(--ae-text-primary)]">
            {log.message}
          </span>
        ),
      },
      {
        id: 'details',
        header: 'Context',
        align: 'right',
        className: 'w-20',
        render: (log) =>
          log.context || log.stackTrace ? (
            <Tag tone="mono">
              <FileJson size={12} strokeWidth={1.5} aria-hidden="true" />
              JSON
            </Tag>
          ) : null,
      },
    ],
    [],
  )

  const auditColumns = useMemo<LedgerColumn<AuditLog>[]>(
    () => [
      {
        id: 'timestamp',
        header: 'Timestamp',
        numeric: true,
        className: 'w-44 whitespace-nowrap',
        render: (log) => (
          <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
            {formatDateTime(log.timestamp, { includeSeconds: true })}
          </span>
        ),
      },
      {
        id: 'user',
        header: 'User',
        render: (log) => (
          <span className="inline-flex items-center gap-1.5 text-[0.8125rem] text-[var(--ae-text-primary)]">
            <User size={13} strokeWidth={1.5} className="text-[var(--ae-text-muted)]" aria-hidden="true" />
            <span>{log.username || 'System'}</span>
          </span>
        ),
      },
      {
        id: 'action',
        header: 'Action',
        render: (log) => (
          <Tag tone="neutral" className="capitalize">
            {log.action}
          </Tag>
        ),
      },
      {
        id: 'resource',
        header: 'Resource',
        render: (log) => <span className="capitalize text-[0.8125rem]">{log.resource}</span>,
      },
      {
        id: 'details',
        header: 'Resource ID',
        className: 'max-w-[200px]',
        render: (log) => (
          <span className="block truncate font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
            {log.resourceId ? `ID: ${log.resourceId}` : '—'}
          </span>
        ),
      },
      {
        id: 'ip',
        header: 'IP address',
        align: 'right',
        numeric: true,
        render: (log) => (
          <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
            {log.ipAddress || '—'}
          </span>
        ),
      },
    ],
    [],
  )

  const currentTotal = effectiveTab === 'system' ? systemTotal : auditTotal
  const currentOffset = effectiveTab === 'system' ? systemOffset : auditOffset
  const totalPages = Math.ceil(currentTotal / limit)
  const currentPage = Math.floor(currentOffset / limit) + 1

  const handlePageChange = (page: number) => {
    const offset = (page - 1) * limit
    if (effectiveTab === 'system') {
      void fetchSystemLogs(offset)
    } else {
      void fetchAuditLogs(offset)
    }
  }

  let streamStatusLabel = 'Stream'
  if (isStreaming) {
    if (isPaused) {
      streamStatusLabel = 'Paused'
    } else if (streamConnected) {
      streamStatusLabel = 'Live'
    } else if (streamReconnecting || logStream?.status === 'reconnecting') {
      streamStatusLabel = 'Reconnecting'
    } else {
      streamStatusLabel = 'Connecting'
    }
  }

  const showManualReconnect =
    isStreaming &&
    !isPaused &&
    !streamConnected &&
    (streamReconnecting || logStream?.status === 'reconnecting')

  return (
    <div className="space-y-4">
      <h2 className="sr-only">System Logs</h2>

      <AdminMetricRow
        items={[
          {
            key: 'total',
            label: 'Total logs',
            value: systemStats?.totalLogs?.toLocaleString('en-US') || 0,
            icon: Terminal,
            tone: 'neutral',
          },
          {
            key: 'errors',
            label: 'Errors (24h)',
            value: systemStats?.recentErrors || 0,
            icon: AlertCircle,
            tone: (systemStats?.recentErrors ?? 0) > 0 ? 'fault' : 'neutral',
          },
          {
            key: 'warnings',
            label: 'Warnings (24h)',
            value: systemStats?.recentWarnings || 0,
            icon: AlertTriangle,
            tone: (systemStats?.recentWarnings ?? 0) > 0 ? 'warn' : 'neutral',
          },
          {
            key: 'actions',
            label: 'User actions (24h)',
            value: auditStats?.recentActions || 0,
            icon: Activity,
            tone: 'neutral',
          },
        ]}
      />

      <div
        role="tablist"
        aria-label="Log stream category"
        className="inline-flex items-center gap-1 rounded-[var(--ae-radius-seg)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-1"
      >
        {allowSystem ? (
          <button
            type="button"
            role="tab"
            aria-selected={effectiveTab === 'system'}
            onClick={() => setActiveTab('system')}
            className={cn(
              'relative inline-flex h-8 items-center gap-2 rounded-[var(--ae-radius-sm)] px-3 text-[0.8125rem] font-medium',
              'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
              effectiveTab === 'system'
                ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
            )}
          >
            <Terminal size={14} strokeWidth={1.5} aria-hidden="true" />
            <span>System Logs</span>
            {effectiveTab === 'system' ? <Sightline orientation="horizontal" tone="accent" /> : null}
          </button>
        ) : null}
        {allowAudit ? (
          <button
            type="button"
            role="tab"
            aria-selected={effectiveTab === 'audit'}
            onClick={() => setActiveTab('audit')}
            className={cn(
              'relative inline-flex h-8 items-center gap-2 rounded-[var(--ae-radius-sm)] px-3 text-[0.8125rem] font-medium',
              'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
              effectiveTab === 'audit'
                ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
            )}
          >
            <Activity size={14} strokeWidth={1.5} aria-hidden="true" />
            <span>Audit Trail</span>
            {effectiveTab === 'audit' ? <Sightline orientation="horizontal" tone="accent" /> : null}
          </button>
        ) : null}
      </div>

      {effectiveTab === 'system' && allowSystem ? (
        <AdminPanel>
          <AdminPanelHeader
            title="System logs"
            actions={
              <>
                {isStreaming ? (
                  <ActionButton
                    variant="ghost"
                    size="icon"
                    className="h-8 w-8"
                    onClick={() => setIsPaused(!isPaused)}
                    title={isPaused ? 'Resume stream' : 'Pause stream'}
                    aria-label={isPaused ? 'Resume stream' : 'Pause stream'}
                  >
                    {isPaused ? (
                      <Play size={14} strokeWidth={1.5} aria-hidden="true" />
                    ) : (
                      <Pause size={14} strokeWidth={1.5} aria-hidden="true" />
                    )}
                  </ActionButton>
                ) : null}
                <ActionButton
                  variant={isStreaming ? 'primary' : 'outline'}
                  size="sm"
                  leadingIcon={<Radio size={14} strokeWidth={1.5} />}
                  onClick={() => {
                    const next = !isStreaming
                    setIsStreaming(next)
                    if (next) {
                      setIsPaused(false)
                      disconnectNotifiedRef.current = false
                    } else {
                      setStreamConnected(false)
                      setStreamReconnecting(false)
                    }
                  }}
                  title={isStreaming ? 'Disable real-time updates' : 'Enable real-time updates'}
                >
                  {streamStatusLabel}
                </ActionButton>
                {showManualReconnect ? (
                  <ActionButton
                    variant="outline"
                    size="sm"
                    leadingIcon={<RefreshCw size={14} strokeWidth={1.5} />}
                    onClick={() => {
                      disconnectNotifiedRef.current = false
                      logStream?.reconnect()
                    }}
                  >
                    Reconnect
                  </ActionButton>
                ) : null}
                {allowExport ? (
                  <ActionButton
                    variant="outline"
                    size="sm"
                    leadingIcon={<Download size={14} strokeWidth={1.5} />}
                    onClick={() => void handleExport()}
                  >
                    Export
                  </ActionButton>
                ) : null}
                {allowCleanup ? (
                  <ActionButton
                    variant="outline"
                    size="sm"
                    leadingIcon={<Trash2 size={14} strokeWidth={1.5} />}
                    onClick={() => setCleanupConfirmOpen(true)}
                  >
                    Cleanup
                  </ActionButton>
                ) : null}
                <AdminRefreshButton
                  onRefresh={() => fetchSystemLogs(0)}
                  isRefreshing={systemLoading}
                  iconOnly
                />
              </>
            }
          />

          <div className="flex flex-wrap items-center gap-2 border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-4 py-3">
            <Field
              wrapperClassName="w-48"
              leadingAdornment={<Search size={15} strokeWidth={1.5} aria-hidden="true" />}
              placeholder="Filter logs"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
            />
            <div className="w-36">
              <SelectField
                aria-label="Filter log level"
                value={levelFilter}
                onValueChange={setLevelFilter}
                options={LEVEL_OPTIONS}
              />
            </div>
            <div className="w-36">
              <SelectField
                aria-label="Filter log source"
                value={sourceFilter}
                onValueChange={setSourceFilter}
                options={SOURCE_OPTIONS}
              />
            </div>
            <Field
              wrapperClassName="w-36"
              aria-label="Start date"
              type="date"
              value={toDateInputValue(dateRange.from)}
              onChange={(e) =>
                setDateRange((prev) => ({
                  ...prev,
                  from: e.target.value ? new Date(`${e.target.value}T00:00:00`) : undefined,
                }))
              }
            />
            <Field
              wrapperClassName="w-36"
              aria-label="End date"
              type="date"
              value={toDateInputValue(dateRange.to)}
              onChange={(e) =>
                setDateRange((prev) => ({
                  ...prev,
                  to: e.target.value ? new Date(`${e.target.value}T00:00:00`) : undefined,
                }))
              }
            />
          </div>

          <AdminPanelBody className="p-0">
            {systemLoading ? (
              <div className="space-y-2 p-4">
                {Array.from({ length: 5 }).map((_, i) => (
                  <SkeletonBlock key={i} className="h-9 w-full" />
                ))}
              </div>
            ) : (
              <LedgerTable
                rows={systemLogs}
                columns={systemColumns}
                getRowKey={(log) => log.id}
                getRowStatus={(log) => (LEVEL_META[log.level] ?? LEVEL_META.info).rowStatus}
                getRowDegradedLabel={() => undefined}
                onRowClick={(log) => setSelectedLog(log)}
                caption="System logs"
                className="rounded-none border-0"
                emptyState={
                  <EmptyView
                    icon={Terminal}
                    title="No logs found"
                    className="rounded-none border-0 py-8"
                  />
                }
              />
            )}
          </AdminPanelBody>
        </AdminPanel>
      ) : null}

      {effectiveTab === 'audit' && allowAudit ? (
        <AdminPanel>
          <AdminPanelHeader
            title="Audit trail"
            actions={
              <>
                {allowExport ? (
                  <ActionButton
                    variant="outline"
                    size="sm"
                    leadingIcon={<Download size={14} strokeWidth={1.5} />}
                    onClick={() => void handleExport()}
                  >
                    Export
                  </ActionButton>
                ) : null}
                {allowCleanup ? (
                  <ActionButton
                    variant="outline"
                    size="sm"
                    leadingIcon={<Trash2 size={14} strokeWidth={1.5} />}
                    onClick={() => setCleanupConfirmOpen(true)}
                  >
                    Cleanup
                  </ActionButton>
                ) : null}
                <AdminRefreshButton
                  onRefresh={() => fetchAuditLogs(0)}
                  isRefreshing={auditLoading}
                  iconOnly
                />
              </>
            }
          />

          <div className="flex flex-wrap items-center gap-2 border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-4 py-3">
            <Field
              wrapperClassName="w-48"
              leadingAdornment={<Search size={15} strokeWidth={1.5} aria-hidden="true" />}
              placeholder="Filter audit trail"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
            />
            <div className="w-36">
              <SelectField
                aria-label="Filter action"
                value={actionFilter}
                onValueChange={setActionFilter}
                options={ACTION_OPTIONS}
              />
            </div>
            <div className="w-40">
              <SelectField
                aria-label="Filter resource"
                value={resourceFilter}
                onValueChange={setResourceFilter}
                options={AUDIT_RESOURCE_OPTIONS}
              />
            </div>
            <Field
              wrapperClassName="w-40"
              aria-label="Resource ID"
              placeholder="Resource ID"
              value={resourceIdFilter}
              onChange={(e) => setResourceIdFilter(e.target.value)}
            />
          </div>

          <AdminPanelBody className="p-0">
            {auditLoading ? (
              <div className="space-y-2 p-4">
                {Array.from({ length: 5 }).map((_, i) => (
                  <SkeletonBlock key={i} className="h-9 w-full" />
                ))}
              </div>
            ) : (
              <LedgerTable
                rows={auditLogs}
                columns={auditColumns}
                getRowKey={(log) => log.id}
                onRowClick={(log) => setSelectedLog(log)}
                caption="Audit trail"
                className="rounded-none border-0"
                emptyState={
                  <EmptyView
                    icon={Activity}
                    title="No audit logs found"
                    className="rounded-none border-0 py-8"
                  />
                }
              />
            )}
          </AdminPanelBody>
        </AdminPanel>
      ) : null}

      {totalPages > 1 ? (
        <div className="flex flex-wrap items-center justify-between gap-2 text-[0.8125rem]">
          <p className="tabular-nums text-[var(--ae-text-muted)]">
            Showing {currentOffset + 1}–{Math.min(currentOffset + limit, currentTotal)} of{' '}
            {currentTotal}
          </p>
          <div className="flex items-center gap-2">
            <ActionButton
              variant="outline"
              size="icon"
              className="h-8 w-8"
              aria-label="Previous page"
              onClick={() => handlePageChange(currentPage - 1)}
              disabled={currentPage === 1}
            >
              <ChevronLeft size={15} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
            <span className="tabular-nums text-[var(--ae-text-secondary)]">
              Page {currentPage} of {totalPages}
            </span>
            <ActionButton
              variant="outline"
              size="icon"
              className="h-8 w-8"
              aria-label="Next page"
              onClick={() => handlePageChange(currentPage + 1)}
              disabled={currentPage === totalPages}
            >
              <ChevronRight size={15} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
          </div>
        </div>
      ) : null}

      <VantageModal
        open={!!selectedLog}
        onOpenChange={(open) => {
          if (!open) setSelectedLog(null)
        }}
        size="lg"
        title="Log Details"
        description={
          selectedLog ? formatDateTime(selectedLog.timestamp, { includeSeconds: true }) : undefined
        }
        footer={
          <ActionButton variant="outline" size="sm" onClick={() => setSelectedLog(null)}>
            Close
          </ActionButton>
        }
      >
        {selectedLog ? (
          <div className="space-y-4">
            {'level' in selectedLog ? (
              <>
                <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-3">
                  <KeyValueRow
                    label="Level"
                    value={
                      <StatusMark
                        tone={(LEVEL_META[selectedLog.level] ?? LEVEL_META.info).tone}
                        variant="tag"
                        label={(LEVEL_META[selectedLog.level] ?? LEVEL_META.info).label}
                      />
                    }
                  />
                  <KeyValueRow
                    label="Source"
                    value={SOURCE_LABELS[selectedLog.source] ?? selectedLog.source}
                  />
                  {selectedLog.nodeId ? (
                    <KeyValueRow label="Node ID" value={selectedLog.nodeId} mono copyValue={selectedLog.nodeId} />
                  ) : null}
                  {selectedLog.serverId ? (
                    <KeyValueRow label="Server ID" value={selectedLog.serverId} mono copyValue={selectedLog.serverId} />
                  ) : null}
                </div>

                <div className="space-y-1.5">
                  <p className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
                    Message
                  </p>
                  <pre className="whitespace-pre-wrap rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-console)] p-3 font-mono text-[0.8125rem] leading-5 text-[var(--ae-console-text)]">
                    {selectedLog.message}
                  </pre>
                </div>

                {selectedLog.context ? (
                  <div className="space-y-1.5">
                    <p className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
                      Context
                    </p>
                    <pre className="overflow-auto rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-console)] p-3 font-mono text-[0.75rem] leading-5 text-[var(--ae-console-text)]">
                      {JSON.stringify(selectedLog.context, null, 2)}
                    </pre>
                  </div>
                ) : null}

                {selectedLog.stackTrace ? (
                  <div className="space-y-1.5">
                    <p className="text-[0.8125rem] font-medium text-[var(--ae-status-fault)]">
                      Stack trace
                    </p>
                    <pre className="overflow-auto rounded-[var(--ae-radius-sm)] border border-[var(--ae-status-fault)] bg-[var(--ae-status-fault-soft)] p-3 font-mono text-[0.75rem] leading-5 text-[var(--ae-status-fault-soft-fg)]">
                      {selectedLog.stackTrace}
                    </pre>
                  </div>
                ) : null}
              </>
            ) : (
              <>
                <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-3">
                  <KeyValueRow label="User" value={selectedLog.username || 'System'} />
                  <KeyValueRow label="Action" value={selectedLog.action} />
                  <KeyValueRow label="Resource" value={selectedLog.resource} />
                  {selectedLog.resourceId ? (
                    <KeyValueRow label="Resource ID" value={selectedLog.resourceId} mono copyValue={selectedLog.resourceId} />
                  ) : null}
                  {selectedLog.ipAddress ? (
                    <KeyValueRow label="IP address" value={selectedLog.ipAddress} mono copyValue={selectedLog.ipAddress} />
                  ) : null}
                </div>

                {selectedLog.userAgent ? (
                  <div className="space-y-1">
                    <p className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
                      User agent
                    </p>
                    <p className="text-[0.8125rem] text-[var(--ae-text-muted)]">
                      {selectedLog.userAgent}
                    </p>
                  </div>
                ) : null}

                {selectedLog.details ? (
                  <div className="space-y-1.5">
                    <p className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">
                      Details
                    </p>
                    <pre className="overflow-auto rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-console)] p-3 font-mono text-[0.75rem] leading-5 text-[var(--ae-console-text)]">
                      {JSON.stringify(selectedLog.details, null, 2)}
                    </pre>
                  </div>
                ) : null}
              </>
            )}
          </div>
        ) : null}
      </VantageModal>

      <ConfirmModal
        open={cleanupConfirmOpen}
        onOpenChange={setCleanupConfirmOpen}
        title="Delete old logs?"
        description="Delete logs older than 30 days? This cannot be undone."
        confirmLabel="Delete logs"
        destructive
        onConfirm={() => void executeCleanup()}
      />
    </div>
  )
}
