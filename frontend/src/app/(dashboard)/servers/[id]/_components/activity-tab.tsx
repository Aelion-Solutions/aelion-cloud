'use client'

import { useCallback, useEffect, useState } from 'react'
import { api } from '@/lib/api'
import { formatDateTime } from '@/lib/format-date'
import { usePermission } from '@/hooks/use-permission'
import { ActionButton, Sightline, Tag } from '@/ui'
import { ChevronLeft, ChevronRight, RefreshCw, ShieldAlert } from 'lucide-react'
import { cn } from '@/lib/utils'
import { toast } from 'sonner'
import { TabBody, TabEmpty, TabFooter, TabShell, TabToolbar } from './tab-shell'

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
  if (!details) return '—'
  const entries = Object.entries(details).filter(
    ([, v]) => v !== undefined && v !== null && v !== '',
  )
  if (entries.length === 0) return '—'
  return entries
    .map(([key, value]) => {
      const label = key
        .replace(/([a-z])([A-Z])/g, '$1 $2')
        .replaceAll('_', ' ')
        .toLowerCase()
      const formattedValue = typeof value === 'object' ? JSON.stringify(value) : String(value)
      return `${label}: ${formattedValue}`
    })
    .join(' · ')
}

function formatLogTimestamp(row: { createdAt?: string; timestamp?: string }): string {
  return formatDateTime(row.timestamp ?? row.createdAt, { includeSeconds: true })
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
            description="You need logs.read or logs.audit to view server activity"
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
      <TabToolbar>
        <div role="tablist" aria-label="Activity log stream" className="flex items-center gap-4">
          {canReadAudit && (
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === 'audit'}
              onClick={() => setActiveTab('audit')}
              className={cn(
                'ae-sightline-host relative py-1 text-[0.8125rem] font-medium',
                activeTab === 'audit'
                  ? 'text-[var(--ae-text-primary)]'
                  : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
              )}
            >
              Audit
              {activeTab === 'audit' && (
                <span className="pointer-events-none absolute inset-x-0 -bottom-2.5 flex justify-center">
                  <Sightline orientation="horizontal" tone="accent" />
                </span>
              )}
            </button>
          )}
          {canReadSystem && (
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === 'system'}
              onClick={() => setActiveTab('system')}
              className={cn(
                'ae-sightline-host relative py-1 text-[0.8125rem] font-medium',
                activeTab === 'system'
                  ? 'text-[var(--ae-text-primary)]'
                  : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
              )}
            >
              System
              {activeTab === 'system' && (
                <span className="pointer-events-none absolute inset-x-0 -bottom-2.5 flex justify-center">
                  <Sightline orientation="horizontal" tone="accent" />
                </span>
              )}
            </button>
          )}
        </div>

        <ActionButton
          variant="secondary"
          size="sm"
          leadingIcon={
            <RefreshCw
              size={14}
              strokeWidth={1.5}
              className={cn(currentLoading && 'animate-spin')}
            />
          }
          onClick={() =>
            activeTab === 'audit'
              ? void fetchAuditLogs(currentOffset)
              : void fetchSystemLogs(currentOffset)
          }
        >
          Refresh
        </ActionButton>
      </TabToolbar>

      <TabBody className="pt-3">
        {activeTab === 'audit' ? (
          auditLoading && auditLogs.length === 0 ? (
            <p className="py-8 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
              Loading audit logs
            </p>
          ) : auditLogs.length === 0 ? (
            <TabEmpty
              title="No audit events"
              description="Lifecycle and configuration changes for this server will appear here"
            />
          ) : (
            <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
              <div className="overflow-x-auto">
                <table className="w-full border-collapse text-left">
                  <thead>
                    <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
                      <th className="w-44 px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                        Time
                      </th>
                      <th className="w-36 px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                        Action
                      </th>
                      <th className="w-40 px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                        User
                      </th>
                      <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                        Details
                      </th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[var(--ae-border-subtle)]">
                    {auditLogs.map((log) => {
                      const formattedDetails = formatAuditDetails(log.details)
                      return (
                        <tr
                          key={log.id}
                          className="transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                        >
                          <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                            {formatLogTimestamp(log)}
                          </td>
                          <td className="px-4 py-2.5">
                            <Tag tone="mono">{log.action}</Tag>
                          </td>
                          <td className="px-4 py-2.5 text-[0.8125rem] text-[var(--ae-text-secondary)]">
                            {log.username || log.userId || 'System'}
                          </td>
                          <td
                            className="max-w-md truncate px-4 py-2.5 text-[0.8125rem] text-[var(--ae-text-secondary)]"
                            title={formattedDetails !== '—' ? formattedDetails : undefined}
                          >
                            {formattedDetails}
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            </div>
          )
        ) : systemLoading && systemLogs.length === 0 ? (
          <p className="py-8 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
            Loading system logs
          </p>
        ) : systemLogs.length === 0 ? (
          <TabEmpty
            title="No system logs"
            description="Daemon and backend events for this server will appear here"
          />
        ) : (
          <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-left">
                <thead>
                  <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
                    <th className="w-44 px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Time
                    </th>
                    <th className="w-24 px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Level
                    </th>
                    <th className="w-28 px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Source
                    </th>
                    <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Message
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--ae-border-subtle)]">
                  {systemLogs.map((log) => (
                    <tr
                      key={log.id}
                      className="transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                    >
                      <td className="whitespace-nowrap px-4 py-2.5 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                        {formatLogTimestamp(log)}
                      </td>
                      <td className="px-4 py-2.5">
                        <Tag
                          tone={
                            log.level === 'error' || log.level === 'fatal'
                              ? 'fault'
                              : log.level === 'warn'
                                ? 'warn'
                                : 'neutral'
                          }
                        >
                          {log.level}
                        </Tag>
                      </td>
                      <td className="px-4 py-2.5 font-mono text-[0.75rem] text-[var(--ae-text-secondary)]">
                        {log.source}
                      </td>
                      <td className="max-w-lg truncate px-4 py-2.5 text-[0.8125rem] text-[var(--ae-text-primary)]">
                        {log.message}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}
      </TabBody>

      {currentTotal > LIMIT && (
        <TabFooter>
          <p className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
            Page {currentPage} of {totalPages} ({currentTotal} total)
          </p>
          <div className="flex gap-1.5">
            <ActionButton
              variant="secondary"
              size="sm"
              className="h-7 w-7 p-0"
              aria-label="Previous page"
              disabled={currentPage <= 1 || currentLoading}
              onClick={() => handlePageChange(currentPage - 1)}
            >
              <ChevronLeft size={14} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
            <ActionButton
              variant="secondary"
              size="sm"
              className="h-7 w-7 p-0"
              aria-label="Next page"
              disabled={currentPage >= totalPages || currentLoading}
              onClick={() => handlePageChange(currentPage + 1)}
            >
              <ChevronRight size={14} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
          </div>
        </TabFooter>
      )}
    </TabShell>
  )
}
