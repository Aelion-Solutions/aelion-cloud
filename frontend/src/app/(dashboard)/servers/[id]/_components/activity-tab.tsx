'use client'

import { useCallback, useEffect, useState } from 'react'
import { api } from '@/lib/api'
import { usePermission } from '@/hooks/use-permission'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ActivitySquare, ChevronLeft, ChevronRight, RefreshCw, ShieldAlert } from 'lucide-react'
import { cn } from '@/lib/utils'
import { toast } from 'sonner'
import {
  TabBody,
  TabEmpty,
  TabFooter,
  TabShell,
  TabToolbar,
} from './tab-shell'

interface ActivityTabProps {
  serverId: string
}

interface AuditLogRow {
  id: string
  action: string
  resource: string
  resourceId?: string
  userId?: string
  username?: string
  details?: Record<string, unknown>
  ipAddress?: string
  createdAt?: string
  timestamp?: string
}

interface SystemLogRow {
  id: string
  source: string
  level: string
  message: string
  createdAt?: string
  timestamp?: string
}

function formatAuditDetails(details?: Record<string, unknown>): string {
  if (!details) return '-'
  const entries = Object.entries(details).filter(([, v]) => v !== undefined && v !== null && v !== '')
  if (entries.length === 0) return '-'
  return entries
    .map(([key, value]) => {
      const label = key
        .replace(/([a-z])([A-Z])/g, '$1 $2')
        .replaceAll('_', ' ')
        .toLowerCase()
      const formattedValue =
        typeof value === 'object' ? JSON.stringify(value) : String(value)
      return `${label}: ${formattedValue}`
    })
    .join(' · ')
}

function formatLogTimestamp(row: { createdAt?: string; timestamp?: string }): string {
  const raw = row.timestamp ?? row.createdAt
  if (!raw) return '-'
  const date = new Date(raw)
  return Number.isNaN(date.getTime()) ? '-' : date.toLocaleString()
}

const LIMIT = 25

export function ActivityTab({ serverId }: ActivityTabProps) {
  const { checkPermission } = usePermission()
  const canReadAudit = checkPermission('logs.audit')
  const canReadSystem = checkPermission('logs.read')

  const defaultTab = canReadAudit ? 'audit' : canReadSystem ? 'system' : 'audit'
  const [activeTab, setActiveTab] = useState<'audit' | 'system'>(defaultTab)

  const [auditLogs, setAuditLogs] = useState<AuditLogRow[]>([])
  const [auditTotal, setAuditTotal] = useState(0)
  const [auditOffset, setAuditOffset] = useState(0)
  const [auditLoading, setAuditLoading] = useState(false)

  const [systemLogs, setSystemLogs] = useState<SystemLogRow[]>([])
  const [systemTotal, setSystemTotal] = useState(0)
  const [systemOffset, setSystemOffset] = useState(0)
  const [systemLoading, setSystemLoading] = useState(false)

  const fetchAuditLogs = useCallback(
    async (offset = 0) => {
      if (!canReadAudit) return
      setAuditLoading(true)
      try {
        const params = new URLSearchParams({
          limit: String(LIMIT),
          offset: String(offset),
          resource: 'servers',
          resourceId: serverId,
        })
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
    [canReadAudit, serverId],
  )

  const fetchSystemLogs = useCallback(
    async (offset = 0) => {
      if (!canReadSystem) return
      setSystemLoading(true)
      try {
        const params = new URLSearchParams({
          limit: String(LIMIT),
          offset: String(offset),
          serverId,
        })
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
    [canReadSystem, serverId],
  )

  useEffect(() => {
    if (activeTab === 'audit') {
      void fetchAuditLogs(0)
    } else {
      void fetchSystemLogs(0)
    }
  }, [activeTab, fetchAuditLogs, fetchSystemLogs])

  if (!canReadAudit && !canReadSystem) {
    return (
      <TabShell>
        <TabBody>
          <TabEmpty
            icon={ShieldAlert}
            title="Insufficient permissions"
            description="You need logs.read or logs.audit to view server activity."
          />
        </TabBody>
      </TabShell>
    )
  }

  const currentTotal = activeTab === 'audit' ? auditTotal : systemTotal
  const currentOffset = activeTab === 'audit' ? auditOffset : systemOffset
  const currentLoading = activeTab === 'audit' ? auditLoading : systemLoading
  const totalPages = Math.max(1, Math.ceil(currentTotal / LIMIT))
  const currentPage = Math.floor(currentOffset / LIMIT) + 1

  const handlePageChange = (page: number) => {
    const offset = (page - 1) * LIMIT
    if (activeTab === 'audit') {
      void fetchAuditLogs(offset)
    } else {
      void fetchSystemLogs(offset)
    }
  }

  return (
    <TabShell>
      <Tabs value={activeTab} onValueChange={(v) => setActiveTab(v as 'audit' | 'system')} className="gap-0">
        <TabToolbar>
          <TabsList className="h-8">
            {canReadAudit && (
              <TabsTrigger value="audit" className="h-7 px-2.5 text-xs">
                <ActivitySquare className="h-3.5 w-3.5 mr-1.5" />
                Audit
              </TabsTrigger>
            )}
            {canReadSystem && (
              <TabsTrigger value="system" className="h-7 px-2.5 text-xs">
                System
              </TabsTrigger>
            )}
          </TabsList>
          <Button
            variant="outline"
            size="sm"
            className="h-7"
            onClick={() =>
              activeTab === 'audit'
                ? fetchAuditLogs(currentOffset)
                : fetchSystemLogs(currentOffset)
            }
          >
            <RefreshCw className={cn('h-3.5 w-3.5 mr-1.5', currentLoading && 'animate-spin')} />
            Refresh
          </Button>
        </TabToolbar>

        <TabBody className="pt-3">
          <TabsContent value="audit" className="mt-0">
            {auditLoading && auditLogs.length === 0 ? (
              <p className="py-8 text-center text-sm text-muted-foreground">Loading audit logs…</p>
            ) : auditLogs.length === 0 ? (
              <TabEmpty
                title="No audit events"
                description="Lifecycle and configuration changes for this server will appear here."
              />
            ) : (
              <div className="ae-panel overflow-hidden">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead className="w-40">Time</TableHead>
                      <TableHead className="w-36">Action</TableHead>
                      <TableHead className="w-40">User</TableHead>
                      <TableHead>Details</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {auditLogs.map((log) => {
                      const formattedDetails = formatAuditDetails(log.details)
                      return (
                        <TableRow key={log.id}>
                          <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
                            {formatLogTimestamp(log)}
                          </TableCell>
                          <TableCell>
                            <Badge variant="outline">{log.action}</Badge>
                          </TableCell>
                          <TableCell className="text-xs text-muted-foreground">
                            {log.username || log.userId || 'System'}
                          </TableCell>
                          <TableCell
                            className="text-xs text-muted-foreground max-w-md truncate"
                            title={formattedDetails !== '-' ? formattedDetails : undefined}
                          >
                            {formattedDetails}
                          </TableCell>
                        </TableRow>
                      )
                    })}
                  </TableBody>
                </Table>
              </div>
            )}
          </TabsContent>

          <TabsContent value="system" className="mt-0">
            {systemLoading && systemLogs.length === 0 ? (
              <p className="py-8 text-center text-sm text-muted-foreground">Loading system logs…</p>
            ) : systemLogs.length === 0 ? (
              <TabEmpty
                title="No system logs"
                description="Daemon and backend events for this server will appear here."
              />
            ) : (
              <div className="ae-panel overflow-hidden">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead className="w-40">Time</TableHead>
                      <TableHead className="w-24">Level</TableHead>
                      <TableHead className="w-28">Source</TableHead>
                      <TableHead>Message</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {systemLogs.map((log) => (
                      <TableRow key={log.id}>
                        <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
                          {formatLogTimestamp(log)}
                        </TableCell>
                        <TableCell>
                          <Badge
                            variant={
                              log.level === 'error' || log.level === 'fatal'
                                ? 'destructive'
                                : 'secondary'
                            }
                          >
                            {log.level}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-xs">{log.source}</TableCell>
                        <TableCell className="text-xs max-w-lg truncate">{log.message}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            )}
          </TabsContent>
        </TabBody>

        {currentTotal > LIMIT && (
          <TabFooter>
            <p className="text-xs text-muted-foreground">
              Page {currentPage} of {totalPages} ({currentTotal} total)
            </p>
            <div className="flex gap-1.5">
              <Button
                variant="outline"
                size="sm"
                className="h-7 w-7 px-0"
                disabled={currentPage <= 1 || currentLoading}
                onClick={() => handlePageChange(currentPage - 1)}
              >
                <ChevronLeft className="h-4 w-4" />
              </Button>
              <Button
                variant="outline"
                size="sm"
                className="h-7 w-7 px-0"
                disabled={currentPage >= totalPages || currentLoading}
                onClick={() => handlePageChange(currentPage + 1)}
              >
                <ChevronRight className="h-4 w-4" />
              </Button>
            </div>
          </TabFooter>
        )}
      </Tabs>
    </TabShell>
  )
}
