'use client'

import { useMemo, useState } from 'react'
import Link from 'next/link'
import { useQuery } from '@tanstack/react-query'
import { PackageCheck, RefreshCw } from 'lucide-react'
import { api } from '@/lib/api'
import { formatBytes } from '@/lib/format-memory'
import { cn } from '@/lib/utils'
import {
  ActionButton,
  EmptyView,
  LedgerTable,
  SkeletonBlock,
  StatusMark,
  type LedgerColumn,
} from '@/ui'
import type { PluginInventoryResponse } from '@/types/api-responses'
import { AdminPanel, AdminPanelBody, AdminPanelHeader } from './admin-surface'

interface PluginInventorySectionProps {
  enabled: boolean
}

interface FlattenedPluginRow {
  key: string
  serverId: string
  serverName: string
  filename: string
  name?: string
  version?: string
  expectedVersion?: string
  sizeBytes?: number
  sha256?: string
  drifted: boolean
}

export function PluginInventorySection({ enabled }: PluginInventorySectionProps) {
  const [driftedOnly, setDriftedOnly] = useState(false)

  const inventoryQuery = useQuery({
    queryKey: ['plugins', 'inventory'],
    enabled,
    retry: false,
    queryFn: async (): Promise<PluginInventoryResponse | null> => {
      try {
        const response = await api.get('/api/plugins/inventory')
        const data = response.data?.data as PluginInventoryResponse | undefined
        if (!data || !Array.isArray(data.servers)) return { servers: [] }
        return data
      } catch {
        return null
      }
    },
  })

  const flattenedRows = useMemo<FlattenedPluginRow[]>(() => {
    const servers = inventoryQuery.data?.servers ?? []
    const rows: FlattenedPluginRow[] = []

    for (const srv of servers) {
      for (const plugin of srv.plugins ?? []) {
        rows.push({
          key: `${srv.serverId}:${plugin.filename}`,
          serverId: srv.serverId,
          serverName: srv.serverName || srv.serverId,
          filename: plugin.filename,
          name: plugin.name,
          version: plugin.version,
          expectedVersion: plugin.expectedVersion,
          sizeBytes: plugin.sizeBytes,
          sha256: plugin.sha256,
          drifted: Boolean(plugin.drifted),
        })
      }
    }
    return rows
  }, [inventoryQuery.data?.servers])

  const driftedCount = useMemo(
    () => flattenedRows.filter((row) => row.drifted).length,
    [flattenedRows],
  )

  const visibleRows = useMemo(
    () => (driftedOnly ? flattenedRows.filter((row) => row.drifted) : flattenedRows),
    [driftedOnly, flattenedRows],
  )

  const columns = useMemo<LedgerColumn<FlattenedPluginRow>[]>(
    () => [
      {
        id: 'server',
        header: 'Server',
        render: (row) => (
          <Link
            href={`/servers/${row.serverId}`}
            className="font-medium text-[var(--ae-accent)] hover:underline underline-offset-2"
          >
            {row.serverName}
          </Link>
        ),
      },
      {
        id: 'plugin',
        header: 'Plugin / JAR',
        render: (row) => (
          <div className="min-w-0">
            <p className="font-medium text-[var(--ae-text-primary)]">
              {row.name || row.filename}
            </p>
            <p className="font-mono text-[0.75rem] text-[var(--ae-text-muted)]">{row.filename}</p>
          </div>
        ),
      },
      {
        id: 'installed',
        header: 'Installed',
        numeric: true,
        render: (row) => <span>{row.version ? `v${row.version}` : 'unknown'}</span>,
      },
      {
        id: 'expected',
        header: 'Expected',
        numeric: true,
        render: (row) => (
          <span className="text-[var(--ae-text-muted)]">
            {row.expectedVersion ? `v${row.expectedVersion}` : '—'}
          </span>
        ),
      },
      {
        id: 'drift',
        header: 'Drift',
        render: (row) =>
          row.drifted ? (
            <StatusMark tone="warn" variant="tag" label="Drifted" />
          ) : (
            <StatusMark tone="live" variant="tag" label="Synced" />
          ),
      },
      {
        id: 'size',
        header: 'Size',
        align: 'right',
        numeric: true,
        render: (row) => (
          <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
            {typeof row.sizeBytes === 'number' && row.sizeBytes > 0
              ? formatBytes(row.sizeBytes)
              : '—'}
          </span>
        ),
      },
    ],
    [],
  )

  return (
    <AdminPanel>
      <AdminPanelHeader
        icon={PackageCheck}
        title="Fleet JAR drift inventory"
        badge={
          driftedCount > 0 ? (
            <StatusMark tone="warn" variant="tag" label={`${driftedCount} drifted`} />
          ) : flattenedRows.length > 0 ? (
            <StatusMark tone="live" variant="tag" label="All synced" />
          ) : undefined
        }
        actions={
          <>
            <ActionButton
              variant={driftedOnly ? 'primary' : 'outline'}
              size="sm"
              aria-pressed={driftedOnly}
              onClick={() => setDriftedOnly((prev) => !prev)}
            >
              {driftedOnly ? 'Showing drifted' : 'Drifted only'}
            </ActionButton>
            <ActionButton
              variant="outline"
              size="sm"
              disabled={inventoryQuery.isFetching}
              leadingIcon={
                <RefreshCw
                  size={14}
                  strokeWidth={1.5}
                  className={cn(inventoryQuery.isFetching ? 'animate-spin' : undefined)}
                />
              }
              onClick={() => void inventoryQuery.refetch()}
            >
              Scan
            </ActionButton>
          </>
        }
      />
      <AdminPanelBody className="p-0">
        {inventoryQuery.isLoading ? (
          <div className="space-y-2 p-4">
            <SkeletonBlock className="h-8 w-full" />
            <SkeletonBlock className="h-8 w-full" />
          </div>
        ) : (
          <LedgerTable
            rows={visibleRows}
            columns={columns}
            getRowKey={(row) => row.key}
            getRowStatus={(row) => (row.drifted ? 'warn' : 'live')}
            getRowDegradedLabel={(row) => (row.drifted ? 'Drift' : undefined)}
            caption="Fleet plugin JAR inventory"
            className="rounded-none border-0"
            emptyState={
              <EmptyView
                icon={PackageCheck}
                title={
                  driftedOnly
                    ? 'No drifted plugin JARs detected'
                    : 'No plugin inventory reported'
                }
                description={
                  driftedOnly
                    ? 'Every scanned server matches the expected plugin version'
                    : 'Connected daemons report installed plugin JARs and version drift here'
                }
                className="rounded-none border-0 py-8"
              />
            }
          />
        )}
      </AdminPanelBody>
    </AdminPanel>
  )
}
