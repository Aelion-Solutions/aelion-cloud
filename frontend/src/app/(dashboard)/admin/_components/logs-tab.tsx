'use client'

import { useState, useEffect, useCallback, useRef } from 'react'
import { format, subDays, endOfDay } from 'date-fns'
import { api } from '@/lib/api'
import { useLogsSubscription, type StreamConnectionStatus } from '@/lib/rpc'
import { toast } from 'sonner'
import { PanelShell, PanelToolbar, PanelBody, MetricStrip } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Badge } from '@/components/ui/badge'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Calendar } from '@/components/ui/calendar'
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog'
import { RefreshButton } from '@/components/refresh-button'
import { 
  Activity, 
  Search, 
  RefreshCw, 
  Download, 
  Trash2,
  AlertCircle,
  AlertTriangle,
  Info,
  Bug,
  Skull,
  CalendarIcon,
  ChevronLeft,
  ChevronRight,
  Radio,
  FileJson,
  User,
  Server,
  Database,
  Globe,
  Zap,
  Terminal,
  Monitor,
  Settings2,
  Pause,
  Play,
} from 'lucide-react'
import { cn } from '@/lib/utils'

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
}

const levelConfig: Record<string, { icon: React.ComponentType<{ className?: string }>; color: string; label: string }> = {
  debug: { icon: Bug, color: 'text-muted-foreground bg-muted', label: 'Debug' },
  info: { icon: Info, color: 'text-primary bg-primary/10', label: 'Info' },
  warn: { icon: AlertTriangle, color: 'text-warning bg-warning/10', label: 'Warning' },
  error: { icon: AlertCircle, color: 'text-destructive bg-destructive/10', label: 'Error' },
  fatal: { icon: Skull, color: 'text-destructive bg-destructive/20', label: 'Fatal' },
}

// Source configuration
const sourceConfig: Record<string, { icon: React.ComponentType<{ className?: string }>; label: string }> = {
  backend: { icon: Server, label: 'Backend' },
  daemon: { icon: Terminal, label: 'Daemon' },
  database: { icon: Database, label: 'Database' },
  api: { icon: Globe, label: 'API' },
  socket: { icon: Zap, label: 'RPC (legacy)' },
  rpc: { icon: Zap, label: 'RPC' },
  client: { icon: Monitor, label: 'Client' },
  node: { icon: Server, label: 'Node' },
  server: { icon: Terminal, label: 'MC Server' },
  jobs: { icon: Activity, label: 'Jobs' },
  system: { icon: Settings2, label: 'System' },
}

// Action icons
const actionIcons: Record<string, React.ComponentType<{ className?: string }>> = {
  login: User,
  logout: User,
  create: Activity,
  update: Activity,
  delete: Trash2,
  start: Play,
  stop: Pause,
  restart: RefreshCw,
  command: Terminal,
}

const auditResourceOptions = [
  '__all__',
  'auth',
  'users',
  'servers',
  'nodes',
  'groups',
  'templates',
  'roles',
  'settings',
  'logs',
  'console',
  'jobs',
] as const

export function LogsTab({ enabled, canReadSystem, canReadAudit }: LogsTabProps) {
  const allowSystem = enabled && (canReadSystem ?? true)
  const allowAudit = enabled && (canReadAudit ?? true)
  const [activeTab, setActiveTab] = useState<'system' | 'audit'>(() =>
    allowSystem ? 'system' : 'audit',
  )
  let effectiveTab: 'system' | 'audit' = activeTab
  if (activeTab === 'system' && !allowSystem) {
    effectiveTab = 'audit'
  } else if (activeTab === 'audit' && !allowAudit) {
    effectiveTab = 'system'
  }
  
  // System logs state
  const [systemLogs, setSystemLogs] = useState<SystemLog[]>([])
  const [systemStats, setSystemStats] = useState<LogStats | null>(null)
  const [systemLoading, setSystemLoading] = useState(true)
  const [systemTotal, setSystemTotal] = useState(0)
  const [systemOffset, setSystemOffset] = useState(0)
  
  // Audit logs state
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
  
  // Real-time via Connect-RPC SubscribeLogs
  const [isStreaming, setIsStreaming] = useState(true)
  const [isPaused, setIsPaused] = useState(false)
  const [streamConnected, setStreamConnected] = useState(false)
  const [streamReconnecting, setStreamReconnecting] = useState(false)
  const disconnectNotifiedRef = useRef(false)
  const [selectedLog, setSelectedLog] = useState<SystemLog | AuditLog | null>(null)
  const [cleanupConfirmOpen, setCleanupConfirmOpen] = useState(false)
  
  const limit = 50

  const streamedLogMatchesFilters = useCallback((log: SystemLog) => {
    if (searchQuery) {
      const q = searchQuery.toLowerCase()
      if (!log.message.toLowerCase().includes(q) && !log.source.toLowerCase().includes(q)) {
        return false
      }
    }
    if (levelFilter !== '__all__' && log.level !== levelFilter) return false
    if (sourceFilter !== '__all__' && log.source !== sourceFilter && !(sourceFilter === 'rpc' && log.source === 'socket')) {
      return false
    }
    const ts = new Date(log.timestamp).getTime()
    if (dateRange.from && ts < dateRange.from.getTime()) return false
    if (dateRange.to && ts > endOfDay(dateRange.to).getTime()) return false
    return true
  }, [searchQuery, levelFilter, sourceFilter, dateRange])

  const fetchSystemLogs = useCallback(async (offset = 0) => {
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
  }, [allowSystem, searchQuery, levelFilter, sourceFilter, dateRange])

  const fetchAuditLogs = useCallback(async (offset = 0) => {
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
  }, [allowAudit, searchQuery, actionFilter, resourceFilter, resourceIdFilter, dateRange])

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

  // Initial fetch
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
          setSystemStats((stats) => stats
            ? { ...stats, recentErrors: stats.recentErrors + 1, totalLogs: stats.totalLogs + 1 }
            : stats)
        } else if (log.level === 'warn') {
          setSystemStats((stats) => stats
            ? { ...stats, recentWarnings: stats.recentWarnings + 1, totalLogs: stats.totalLogs + 1 }
            : stats)
        } else {
          setSystemStats((stats) => stats
            ? { ...stats, totalLogs: stats.totalLogs + 1 }
            : stats)
        }
      },
    },
    isStreaming && allowSystem && effectiveTab === 'system',
  )

  const handleExport = async () => {
    try {
      const params = new URLSearchParams()
      params.set('type', effectiveTab)
      if (dateRange.from) params.set('startDate', dateRange.from.toISOString())
      if (dateRange.to) params.set('endDate', endOfDay(dateRange.to).toISOString())
      if (searchQuery) params.set('search', searchQuery)

      let exportPath = '/api/logs/export'
      if (effectiveTab === 'audit') {
        exportPath = '/api/logs/audit/export'
        params.set('format', 'json')
        if (actionFilter !== '__all__') params.set('action', actionFilter)
        if (resourceFilter !== '__all__') params.set('resource', resourceFilter)
        if (resourceIdFilter.trim()) params.set('resourceId', resourceIdFilter.trim())
      } else {
        exportPath = '/api/logs/system/export'
        if (levelFilter !== '__all__') params.set('level', levelFilter)
        if (sourceFilter !== '__all__') params.set('source', sourceFilter)
      }
      
      const res = await api.get(`${exportPath}?${params}`, { responseType: 'blob' })
      const blob = new Blob([res.data], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `logs-${effectiveTab}-${format(new Date(), 'yyyy-MM-dd-HHmmss')}.json`
      a.click()
      URL.revokeObjectURL(url)
      toast.success('Logs exported successfully')
    } catch {
      toast.error('Failed to export logs')
    }
  }

  // Cleanup old logs
  const handleCleanup = () => {
    setCleanupConfirmOpen(true)
  }

  const executeCleanup = async () => {
    try {
      const res = await api.delete(`/api/logs/cleanup?type=${effectiveTab}`)
      const { deletedAudit, deletedSystem } = res.data.data
      toast.success(`Cleaned up ${effectiveTab === 'system' ? deletedSystem : deletedAudit} logs`)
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

  // Pagination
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
      streamStatusLabel = 'Reconnecting…'
    } else {
      streamStatusLabel = 'Connecting…'
    }
  }

  const showManualReconnect =
    isStreaming && !isPaused && !streamConnected && (streamReconnecting || logStream?.status === 'reconnecting')

  return (
    <div className="space-y-3">
      <h2 className="sr-only">System Logs</h2>

      <MetricStrip
        items={[
          { key: 'total', label: 'Total Logs', value: systemStats?.totalLogs?.toLocaleString() || 0, icon: Terminal, tone: 'default' },
          { key: 'errors', label: 'Errors (24h)', value: systemStats?.recentErrors || 0, icon: AlertCircle, tone: 'destructive' },
          { key: 'warnings', label: 'Warnings (24h)', value: systemStats?.recentWarnings || 0, icon: AlertTriangle, tone: 'warning' },
          { key: 'actions', label: 'User Actions (24h)', value: auditStats?.recentActions || 0, icon: Activity, tone: 'default' },
        ]}
      />

      <Tabs value={effectiveTab} onValueChange={(v) => setActiveTab(v as 'system' | 'audit')}>
        <TabsList>
          {allowSystem && (
            <TabsTrigger value="system" className="gap-2">
              <Terminal className="h-4 w-4" />
              System Logs
            </TabsTrigger>
          )}
          {allowAudit && (
            <TabsTrigger value="audit" className="gap-2">
              <Activity className="h-4 w-4" />
              Audit Trail
            </TabsTrigger>
          )}
        </TabsList>

        <TabsContent value="system" className="mt-3">
          <PanelShell>
            <PanelToolbar>
              <div className="flex flex-1 flex-wrap items-center gap-2">
                <div className="relative">
                  <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
                  <Input
                    placeholder="Search..."
                    value={searchQuery}
                    onChange={(e) => setSearchQuery(e.target.value)}
                    className="pl-9 h-8 w-[180px]"
                  />
                </div>
                <Select value={levelFilter} onValueChange={setLevelFilter}>
                  <SelectTrigger className="w-[120px] h-8">
                    <SelectValue placeholder="Level" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="__all__">All Levels</SelectItem>
                    {Object.entries(levelConfig).map(([key, config]) => (
                      <SelectItem key={key} value={key}>
                        <span className="flex items-center gap-2">
                          <config.icon className="h-4 w-4" />
                          {config.label}
                        </span>
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <Select value={sourceFilter} onValueChange={setSourceFilter}>
                  <SelectTrigger className="w-[120px] h-8">
                    <SelectValue placeholder="Source" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="__all__">All Sources</SelectItem>
                    {Object.entries(sourceConfig).map(([key, config]) => (
                      <SelectItem key={key} value={key}>
                        <span className="flex items-center gap-2">
                          <config.icon className="h-4 w-4" />
                          {config.label}
                        </span>
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <Popover>
                  <PopoverTrigger asChild>
                    <Button variant="outline" size="sm" className="h-8 w-[180px] justify-start text-left font-normal">
                      <CalendarIcon className="mr-2 h-4 w-4" />
                      {dateRange.from ? (
                        dateRange.to ? (
                          <>
                            {format(dateRange.from, 'MMM d')} - {format(dateRange.to, 'MMM d')}
                          </>
                        ) : (
                          format(dateRange.from, 'MMM d, yyyy')
                        )
                      ) : (
                        'Pick date range'
                      )}
                    </Button>
                  </PopoverTrigger>
                  <PopoverContent className="w-auto p-0" align="end">
                    <Calendar
                      mode="range"
                      selected={{ from: dateRange.from, to: dateRange.to }}
                      onSelect={(range) => setDateRange({ from: range?.from, to: range?.to })}
                      autoFocus
                    />
                  </PopoverContent>
                </Popover>
              </div>
              <div className="flex items-center gap-2">
                {isStreaming && (
                  <Button
                    variant="ghost"
                    size="sm"
                    className="h-7"
                    onClick={() => setIsPaused(!isPaused)}
                    title={isPaused ? 'Resume stream' : 'Pause stream'}
                  >
                    {isPaused ? (
                      <Play className="h-4 w-4" />
                    ) : (
                      <Pause className="h-4 w-4" />
                    )}
                  </Button>
                )}
                <Button
                  variant={isStreaming ? 'default' : 'outline'}
                  size="sm"
                  className="h-7 text-xs"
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
                  <Radio className={cn('h-3.5 w-3.5 mr-1.5', isStreaming && !isPaused && streamConnected && 'animate-pulse text-destructive')} />
                  {streamStatusLabel}
                </Button>
                {showManualReconnect && (
                  <Button
                    variant="outline"
                    size="sm"
                    className="h-7 text-xs"
                    onClick={() => {
                      disconnectNotifiedRef.current = false
                      logStream?.reconnect()
                    }}
                  >
                    <RefreshCw className="h-3.5 w-3.5 mr-1.5" />
                    Reconnect
                  </Button>
                )}
                <Button variant="outline" size="sm" className="h-7 text-xs" onClick={handleExport}>
                  <Download className="h-3.5 w-3.5 mr-1.5" />
                  Export
                </Button>
                <Button variant="outline" size="sm" className="h-7 text-xs" onClick={handleCleanup}>
                  <Trash2 className="h-3.5 w-3.5 mr-1.5" />
                  Cleanup
                </Button>
                <RefreshButton
                  onRefresh={() => fetchSystemLogs(0)}
                  isRefreshing={systemLoading}
                  iconOnly
                  size="sm"
                  className="h-7 w-7"
                />
              </div>
            </PanelToolbar>
            <PanelBody className="p-0">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-40">Timestamp</TableHead>
                    <TableHead className="w-[90px]">Level</TableHead>
                    <TableHead className="w-[90px]">Source</TableHead>
                    <TableHead>Message</TableHead>
                    <TableHead className="w-20">Details</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {systemLoading ? (
                    Array.from({ length: 5 }).map((_, i) => (
                      <TableRow key={i}>
                        <TableCell><Skeleton className="h-4 w-28" /></TableCell>
                        <TableCell><Skeleton className="h-5 w-16" /></TableCell>
                        <TableCell><Skeleton className="h-4 w-16" /></TableCell>
                        <TableCell><Skeleton className="h-4 w-full max-w-md" /></TableCell>
                        <TableCell><Skeleton className="h-5 w-14" /></TableCell>
                      </TableRow>
                    ))
                  ) : systemLogs.length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={5} className="py-4 text-center text-muted-foreground">
                        No logs found
                      </TableCell>
                    </TableRow>
                  ) : (
                    systemLogs.map((log) => {
                      const level = levelConfig[log.level] || levelConfig.info
                      const source = sourceConfig[log.source] || sourceConfig.system
                      const LevelIcon = level.icon
                      const SourceIcon = source.icon
                      
                      return (
                        <TableRow
                          key={log.id}
                          className="cursor-pointer"
                          onClick={() => setSelectedLog(log)}
                        >
                          <TableCell className="font-mono text-xs text-muted-foreground">
                            {format(new Date(log.timestamp), 'MMM d, HH:mm:ss')}
                          </TableCell>
                          <TableCell>
                            <Badge variant="secondary" className={cn('gap-1', level.color)}>
                              <LevelIcon className="h-3 w-3" />
                              {level.label}
                            </Badge>
                          </TableCell>
                          <TableCell>
                            <span className="flex items-center gap-1 text-sm">
                              <SourceIcon className="h-3 w-3 text-muted-foreground" />
                              {source.label}
                            </span>
                          </TableCell>
                          <TableCell className="max-w-md truncate font-mono text-sm">
                            {log.message}
                          </TableCell>
                          <TableCell>
                            {(log.context || log.stackTrace) && (
                              <Badge variant="outline" className="gap-1">
                                <FileJson className="h-3 w-3" />
                              </Badge>
                            )}
                          </TableCell>
                        </TableRow>
                      )
                    })
                  )}
                </TableBody>
              </Table>
            </PanelBody>
          </PanelShell>
        </TabsContent>

        <TabsContent value="audit" className="mt-3">
          <PanelShell>
            <PanelToolbar>
              <div className="flex flex-1 flex-wrap items-center gap-2">
                <div className="relative">
                  <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
                  <Input
                    placeholder="Search..."
                    value={searchQuery}
                    onChange={(e) => setSearchQuery(e.target.value)}
                    className="pl-9 h-8 w-[180px]"
                  />
                </div>
                <Select value={actionFilter} onValueChange={setActionFilter}>
                  <SelectTrigger className="w-[120px] h-8">
                    <SelectValue placeholder="Action" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="__all__">All Actions</SelectItem>
                    <SelectItem value="login">Login</SelectItem>
                    <SelectItem value="logout">Logout</SelectItem>
                    <SelectItem value="create">Create</SelectItem>
                    <SelectItem value="update">Update</SelectItem>
                    <SelectItem value="delete">Delete</SelectItem>
                    <SelectItem value="start">Start</SelectItem>
                    <SelectItem value="stop">Stop</SelectItem>
                  </SelectContent>
                </Select>
                <Select value={resourceFilter} onValueChange={setResourceFilter}>
                  <SelectTrigger className="min-w-[148px] w-auto h-8">
                    <SelectValue placeholder="Resource" />
                  </SelectTrigger>
                  <SelectContent>
                    {auditResourceOptions.map((resource) => (
                      <SelectItem key={resource} value={resource}>
                        {resource === '__all__' ? 'All Resources' : resource}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <Input
                  placeholder="Resource ID"
                  value={resourceIdFilter}
                  onChange={(e) => setResourceIdFilter(e.target.value)}
                  className="h-8 w-40"
                />
                <Popover>
                  <PopoverTrigger asChild>
                    <Button variant="outline" size="sm" className="h-8 w-[180px] justify-start text-left font-normal">
                      <CalendarIcon className="mr-2 h-4 w-4" />
                      {dateRange.from ? (
                        dateRange.to ? (
                          <>
                            {format(dateRange.from, 'MMM d')} - {format(dateRange.to, 'MMM d')}
                          </>
                        ) : (
                          format(dateRange.from, 'MMM d, yyyy')
                        )
                      ) : (
                        'Pick date range'
                      )}
                    </Button>
                  </PopoverTrigger>
                  <PopoverContent className="w-auto p-0" align="end">
                    <Calendar
                      mode="range"
                      selected={{ from: dateRange.from, to: dateRange.to }}
                      onSelect={(range) => setDateRange({ from: range?.from, to: range?.to })}
                      autoFocus
                    />
                  </PopoverContent>
                </Popover>
              </div>
              <div className="flex items-center gap-2">
                <Button variant="outline" size="sm" className="h-7 text-xs" onClick={handleExport}>
                  <Download className="h-3.5 w-3.5 mr-1.5" />
                  Export
                </Button>
                <Button variant="outline" size="sm" className="h-7 text-xs" onClick={handleCleanup}>
                  <Trash2 className="h-3.5 w-3.5 mr-1.5" />
                  Cleanup
                </Button>
                <RefreshButton
                  onRefresh={() => fetchAuditLogs(0)}
                  isRefreshing={auditLoading}
                  iconOnly
                  size="sm"
                  className="h-7 w-7"
                />
              </div>
            </PanelToolbar>
            <PanelBody className="p-0">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-40">Timestamp</TableHead>
                    <TableHead className="w-[100px]">User</TableHead>
                    <TableHead className="w-[90px]">Action</TableHead>
                    <TableHead className="w-[100px]">Resource</TableHead>
                    <TableHead>Details</TableHead>
                    <TableHead className="w-[100px]">IP</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {auditLoading ? (
                    Array.from({ length: 5 }).map((_, i) => (
                      <TableRow key={i}>
                        <TableCell><Skeleton className="h-4 w-28" /></TableCell>
                        <TableCell><Skeleton className="h-4 w-20" /></TableCell>
                        <TableCell><Skeleton className="h-5 w-16" /></TableCell>
                        <TableCell><Skeleton className="h-4 w-16" /></TableCell>
                        <TableCell><Skeleton className="h-4 w-full max-w-xs" /></TableCell>
                        <TableCell><Skeleton className="h-4 w-20" /></TableCell>
                      </TableRow>
                    ))
                  ) : auditLogs.length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={6} className="py-4 text-center text-muted-foreground">
                        No audit logs found
                      </TableCell>
                    </TableRow>
                  ) : (
                    auditLogs.map((log) => {
                      const ActionIcon = actionIcons[log.action] || Activity
                      
                      return (
                        <TableRow
                          key={log.id}
                          className="cursor-pointer"
                          onClick={() => setSelectedLog(log)}
                        >
                          <TableCell className="font-mono text-xs text-muted-foreground">
                            {format(new Date(log.timestamp), 'MMM d, HH:mm:ss')}
                          </TableCell>
                          <TableCell>
                            <span className="flex items-center gap-2">
                              <User className="h-3 w-3 text-muted-foreground" />
                              {log.username || 'System'}
                            </span>
                          </TableCell>
                          <TableCell>
                            <Badge variant="outline" className="gap-1 capitalize">
                              <ActionIcon className="h-3 w-3" />
                              {log.action}
                            </Badge>
                          </TableCell>
                          <TableCell className="capitalize">{log.resource}</TableCell>
                          <TableCell className="max-w-xs truncate text-sm text-muted-foreground">
                            {log.resourceId ? `ID: ${log.resourceId}` : '-'}
                          </TableCell>
                          <TableCell className="font-mono text-xs text-muted-foreground">
                            {log.ipAddress || '-'}
                          </TableCell>
                        </TableRow>
                      )
                    })
                  )}
                </TableBody>
              </Table>
            </PanelBody>
          </PanelShell>
        </TabsContent>
      </Tabs>

      {totalPages > 1 && (
        <div className="flex items-center justify-between">
          <p className="text-sm text-muted-foreground">
            Showing {currentOffset + 1}-{Math.min(currentOffset + limit, currentTotal)} of {currentTotal}
          </p>
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={() => handlePageChange(currentPage - 1)}
              disabled={currentPage === 1}
            >
              <ChevronLeft className="h-4 w-4" />
            </Button>
            <span className="text-sm">
              Page {currentPage} of {totalPages}
            </span>
            <Button
              variant="outline"
              size="sm"
              onClick={() => handlePageChange(currentPage + 1)}
              disabled={currentPage === totalPages}
            >
              <ChevronRight className="h-4 w-4" />
            </Button>
          </div>
        </div>
      )}

      <Dialog open={!!selectedLog} onOpenChange={() => setSelectedLog(null)}>
        <DialogContent className="max-w-2xl max-h-[80vh] overflow-auto">
          <DialogHeader>
            <DialogTitle>Log Details</DialogTitle>
            <DialogDescription>
              {selectedLog && format(new Date(selectedLog.timestamp), 'PPpp')}
            </DialogDescription>
          </DialogHeader>
          
          {selectedLog && (
            <div className="space-y-4">
              {'level' in selectedLog ? (
                <>
                  <div className="grid grid-cols-2 gap-4">
                    <div>
                      <p className="text-sm text-muted-foreground">Level</p>
                      <Badge className={cn('mt-1', levelConfig[selectedLog.level]?.color)}>
                        {levelConfig[selectedLog.level]?.label || selectedLog.level}
                      </Badge>
                    </div>
                    <div>
                      <p className="text-sm text-muted-foreground">Source</p>
                      <p className="font-medium capitalize">{selectedLog.source}</p>
                    </div>
                    {selectedLog.nodeId && (
                      <div>
                        <p className="text-sm text-muted-foreground">Node ID</p>
                        <p className="font-mono text-sm">{selectedLog.nodeId}</p>
                      </div>
                    )}
                    {selectedLog.serverId && (
                      <div>
                        <p className="text-sm text-muted-foreground">Server ID</p>
                        <p className="font-mono text-sm">{selectedLog.serverId}</p>
                      </div>
                    )}
                  </div>
                  
                  <div>
                    <p className="text-sm text-muted-foreground mb-1">Message</p>
                    <pre className="p-3 bg-muted rounded-md font-mono text-sm whitespace-pre-wrap">
                      {selectedLog.message}
                    </pre>
                  </div>
                  
                  {selectedLog.context && (
                    <div>
                      <p className="text-sm text-muted-foreground mb-1">Context</p>
                      <pre className="p-3 bg-muted rounded-md font-mono text-xs overflow-auto">
                        {JSON.stringify(selectedLog.context, null, 2)}
                      </pre>
                    </div>
                  )}
                  
                  {selectedLog.stackTrace && (
                    <div>
                      <p className="text-sm text-muted-foreground mb-1">Stack Trace</p>
                      <pre className="p-3 bg-destructive/10 rounded-md font-mono text-xs overflow-auto text-destructive">
                        {selectedLog.stackTrace}
                      </pre>
                    </div>
                  )}
                </>
              ) : (
                <>
                  <div className="grid grid-cols-2 gap-4">
                    <div>
                      <p className="text-sm text-muted-foreground">User</p>
                      <p className="font-medium">{selectedLog.username || 'System'}</p>
                    </div>
                    <div>
                      <p className="text-sm text-muted-foreground">Action</p>
                      <Badge variant="outline" className="capitalize mt-1">{selectedLog.action}</Badge>
                    </div>
                    <div>
                      <p className="text-sm text-muted-foreground">Resource</p>
                      <p className="font-medium capitalize">{selectedLog.resource}</p>
                    </div>
                    {selectedLog.resourceId && (
                      <div>
                        <p className="text-sm text-muted-foreground">Resource ID</p>
                        <p className="font-mono text-sm">{selectedLog.resourceId}</p>
                      </div>
                    )}
                    {selectedLog.ipAddress && (
                      <div>
                        <p className="text-sm text-muted-foreground">IP Address</p>
                        <p className="font-mono text-sm">{selectedLog.ipAddress}</p>
                      </div>
                    )}
                  </div>
                  
                  {selectedLog.userAgent && (
                    <div>
                      <p className="text-sm text-muted-foreground mb-1">User Agent</p>
                      <p className="text-sm text-muted-foreground">{selectedLog.userAgent}</p>
                    </div>
                  )}
                  
                  {selectedLog.details && (
                    <div>
                      <p className="text-sm text-muted-foreground mb-1">Details</p>
                      <pre className="p-3 bg-muted rounded-md font-mono text-xs overflow-auto">
                        {JSON.stringify(selectedLog.details, null, 2)}
                      </pre>
                    </div>
                  )}
                </>
              )}
            </div>
          )}
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={cleanupConfirmOpen}
        onOpenChange={setCleanupConfirmOpen}
        title="Delete old logs?"
        description="Delete logs older than 30 days? This cannot be undone."
        confirmLabel="Delete logs"
        variant="destructive"
        onConfirm={() => void executeCleanup()}
      />
    </div>
  )
}
