'use client'

import { useMemo, useState } from 'react'
import Link from 'next/link'
import { useQuery } from '@tanstack/react-query'
import { AlertTriangle, CheckCircle2, PackageCheck, RefreshCw } from 'lucide-react'
import { PanelShell, PanelToolbar, PanelBody, PanelEmpty } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'
import type { PluginInventoryResponse } from '@/types/api-responses'

interface PluginInventorySectionProps {
  enabled: boolean
}

function formatSize(bytes?: number): string {
  if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes <= 0) return '-'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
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

  const flattenedRows = useMemo(() => {
    const servers = inventoryQuery.data?.servers ?? []
    const rows: Array<{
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
    }> = []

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

  return (
    <PanelShell>
      <PanelToolbar className="flex-wrap gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <PackageCheck className="h-4 w-4 text-muted-foreground" />
          <p className="text-sm font-medium">Fleet JAR Drift Inventory</p>
          {driftedCount > 0 ? (
            <Badge
              variant="outline"
              className="border-amber-500/40 bg-amber-500/15 text-xs text-amber-800 dark:text-amber-300"
            >
              <AlertTriangle className="mr-1 h-3 w-3" />
              {driftedCount} drifted
            </Badge>
          ) : flattenedRows.length > 0 ? (
            <Badge
              variant="outline"
              className="border-emerald-500/35 bg-emerald-500/15 text-xs text-emerald-800 dark:text-emerald-300"
            >
              <CheckCircle2 className="mr-1 h-3 w-3" />
              All synced
            </Badge>
          ) : null}
        </div>
        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant={driftedOnly ? 'default' : 'outline'}
            size="sm"
            aria-pressed={driftedOnly}
            onClick={() => setDriftedOnly((prev) => !prev)}
          >
            {driftedOnly ? 'Showing drifted' : 'Drifted only'}
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={inventoryQuery.isFetching}
            onClick={() => void inventoryQuery.refetch()}
          >
            <RefreshCw
              className={cn('mr-1.5 h-3.5 w-3.5', inventoryQuery.isFetching && 'animate-spin')}
            />
            Scan
          </Button>
        </div>
      </PanelToolbar>
      <PanelBody className="p-0">
        {inventoryQuery.isLoading ? (
          <div className="space-y-2 p-4">
            <Skeleton className="h-8 w-full" />
            <Skeleton className="h-8 w-full" />
          </div>
        ) : visibleRows.length === 0 ? (
          <PanelEmpty
            icon={PackageCheck}
            title={
              driftedOnly
                ? 'No drifted plugin JARs detected'
                : 'No plugin inventory reported'
            }
            description={
              driftedOnly
                ? 'Every scanned server matches the expected plugin version.'
                : 'Connected daemons report installed plugin JARs and version drift here.'
            }
            className="py-6"
          />
        ) : (
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Server</TableHead>
                  <TableHead>Plugin / JAR</TableHead>
                  <TableHead>Installed</TableHead>
                  <TableHead className="hidden sm:table-cell">Expected</TableHead>
                  <TableHead>Drift</TableHead>
                  <TableHead className="hidden text-right md:table-cell">Size</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {visibleRows.map((row) => (
                  <TableRow
                    key={row.key}
                    className={row.drifted ? 'bg-amber-500/5' : undefined}
                  >
                    <TableCell className="align-middle font-medium">
                      <Link href={`/servers/${row.serverId}`} className="hover:underline">
                        {row.serverName}
                      </Link>
                    </TableCell>
                    <TableCell className="h-auto whitespace-normal py-2.5 align-middle">
                      <p className="text-sm font-medium">{row.name || row.filename}</p>
                      <p className="font-mono text-xs text-muted-foreground">{row.filename}</p>
                    </TableCell>
                    <TableCell className="align-middle font-mono text-xs">
                      {row.version ? `v${row.version}` : 'unknown'}
                    </TableCell>
                    <TableCell className="hidden align-middle font-mono text-xs text-muted-foreground sm:table-cell">
                      {row.expectedVersion ? `v${row.expectedVersion}` : '-'}
                    </TableCell>
                    <TableCell className="align-middle">
                      {row.drifted ? (
                        <Badge
                          variant="outline"
                          className="border-amber-500/40 bg-amber-500/15 text-xs text-amber-800 dark:text-amber-300"
                        >
                          Drifted
                        </Badge>
                      ) : (
                        <Badge
                          variant="outline"
                          className="border-emerald-500/35 bg-emerald-500/15 text-xs text-emerald-800 dark:text-emerald-300"
                        >
                          Synced
                        </Badge>
                      )}
                    </TableCell>
                    <TableCell className="hidden align-middle text-right text-xs text-muted-foreground tabular-nums md:table-cell">
                      {formatSize(row.sizeBytes)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </PanelBody>
    </PanelShell>
  )
}
