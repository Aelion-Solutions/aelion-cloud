'use client'

import Link from 'next/link'
import { useQuery } from '@tanstack/react-query'
import { api } from '@/lib/api'
import { formatMemory } from '@aelion/shared'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ScrollArea } from '@/components/ui/scroll-area'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Skeleton } from '@/components/ui/skeleton'
import { AlertCircle, Boxes, ExternalLink, RefreshCw } from 'lucide-react'
import type { NodeData } from './node-card'
import type { NodeInventoryApiResponse } from '@/types'

interface NodeInventoryDialogProps {
  node: NodeData | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function NodeInventoryDialog({ node, open, onOpenChange }: NodeInventoryDialogProps) {
  const { data, isLoading, isError, error, refetch, isFetching } = useQuery({
    queryKey: ['nodes', 'inventory', node?.id],
    queryFn: async () => {
      const response = await api.get(`/api/nodes/${node?.id}/inventory`)
      return response.data.data as NodeInventoryApiResponse
    },
    enabled: open && !!node?.id,
    refetchInterval: open ? 10000 : false,
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Boxes className="h-4 w-4" />
            Node Inventory
          </DialogTitle>
          <DialogDescription>
            {node ? `Live running-server snapshot for ${node.name}` : 'Live running-server snapshot'}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border px-3 py-2 text-sm">
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant="outline">Node: {node?.name || 'Unknown'}</Badge>
              <Badge variant="secondary">Running: {data?.runningServers.length ?? 0}</Badge>
              {data?.timestamp && (
                <Badge variant="outline">Updated: {new Date(data.timestamp).toLocaleTimeString()}</Badge>
              )}
              {typeof data?.allocated?.memory === 'number' && typeof data?.total?.memory === 'number' && (
                <Badge variant="outline">
                  RAM: {formatMemory(data.allocated.memory)} / {formatMemory(data.total.memory)}
                </Badge>
              )}
            </div>
            <Button variant="outline" size="sm" onClick={() => refetch()} disabled={isFetching}>
              <RefreshCw className="mr-2 h-3.5 w-3.5" />
              Refresh
            </Button>
          </div>

          {isLoading && (
            <div className="space-y-2">
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
            </div>
          )}

          {isError && (
            <div className="flex items-start gap-2 rounded-md border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">
              <AlertCircle className="mt-0.5 h-4 w-4" />
              <div>
                <p className="font-medium">Failed to load inventory</p>
                <p className="text-xs opacity-90">{(error as Error)?.message || 'Unknown error'}</p>
              </div>
            </div>
          )}

          {!isLoading && !isError && data?.message && (
            <div className="rounded-md border border-warning/30 bg-warning/5 px-3 py-2 text-sm text-warning">
              {data.message}
            </div>
          )}

          {!isLoading && !isError && (
            <div className="ae-panel overflow-hidden">
              <ScrollArea className="h-80">
                <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Server</TableHead>
                    <TableHead>Port</TableHead>
                    <TableHead className="text-right">Open</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(data?.runningServers.length ?? 0) === 0 ? (
                    <TableRow>
                      <TableCell colSpan={3} className="text-center text-muted-foreground">
                        No running servers reported by heartbeat.
                      </TableCell>
                    </TableRow>
                  ) : (
                    data?.runningServers.map((server) => (
                      <TableRow key={server.serverId}>
                        <TableCell>
                          <div className="flex flex-col">
                            <span className="font-medium">{server.serverName}</span>
                            <span className="text-xs text-muted-foreground">{server.serverId}</span>
                          </div>
                        </TableCell>
                        <TableCell>{server.port ?? 'N/A'}</TableCell>
                        <TableCell className="text-right">
                          <Button asChild variant="ghost" size="sm">
                            <Link href={`/servers/${server.serverId}`}>
                              View
                              <ExternalLink className="ml-1 h-3 w-3" />
                            </Link>
                          </Button>
                        </TableCell>
                      </TableRow>
                    ))
                  )}
                </TableBody>
              </Table>
              </ScrollArea>
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
