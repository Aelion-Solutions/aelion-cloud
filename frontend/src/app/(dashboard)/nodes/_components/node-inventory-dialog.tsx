'use client'

import Link from 'next/link'
import { useQuery } from '@tanstack/react-query'
import { Boxes, ExternalLink, RefreshCw } from 'lucide-react'
import { api } from '@/lib/api'
import { formatTime } from '@/lib/format-date'
import { formatError } from '@/lib/format-error'
import { formatMemoryRatio } from '@/lib/format-memory'
import {
  ActionButton,
  EmptyView,
  InlineNotice,
  SkeletonBlock,
  Tag,
  VantageModal,
} from '@/ui'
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
    enabled: open && Boolean(node?.id),
    refetchInterval: open ? 10000 : false,
  })

  const runningServers = data?.runningServers ?? []

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title="Node inventory"
      description={
        node ? `Live running-server snapshot for ${node.name}` : 'Live running-server snapshot'
      }
      icon={<Boxes size={18} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />}
      footer={
        <ActionButton variant="secondary" size="sm" onClick={() => onOpenChange(false)}>
          Close
        </ActionButton>
      }
    >
      <div className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2">
          <div className="flex flex-wrap items-center gap-1.5">
            <Tag tone="neutral">Node: {node?.name || 'Unknown'}</Tag>
            <Tag tone="mono">Running: {runningServers.length}</Tag>
            {data?.timestamp ? (
              <Tag tone="mono">Updated: {formatTime(data.timestamp, { includeSeconds: true })}</Tag>
            ) : null}
            {typeof data?.allocated?.memory === 'number' && typeof data?.total?.memory === 'number' ? (
              <Tag tone="mono">
                RAM: {formatMemoryRatio(data.allocated.memory, data.total.memory)}
              </Tag>
            ) : null}
          </div>
          <ActionButton
            variant="outline"
            size="sm"
            onClick={() => void refetch()}
            loading={isFetching}
            leadingIcon={<RefreshCw size={14} strokeWidth={1.5} />}
          >
            Refresh
          </ActionButton>
        </div>

        {isLoading ? (
          <div className="space-y-2">
            <SkeletonBlock className="h-10 w-full" />
            <SkeletonBlock className="h-10 w-full" />
            <SkeletonBlock className="h-10 w-full" />
          </div>
        ) : null}

        {isError ? (
          <InlineNotice
            tone="fault"
            title="Failed to load inventory"
            description={formatError(error, 'Unable to load node inventory')}
          />
        ) : null}

        {!isLoading && !isError && data?.message ? (
          <InlineNotice tone="warn" title={data.message} />
        ) : null}

        {!isLoading && !isError ? (
          runningServers.length === 0 ? (
            <EmptyView
              icon={Boxes}
              title="No running servers reported"
              description="Running server instances reported by the node heartbeat will appear here"
            />
          ) : (
            <div className="max-h-80 overflow-auto rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
              <table className="w-full border-collapse text-left">
                <thead>
                  <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
                    <th scope="col" className="px-4 py-2.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Server
                    </th>
                    <th scope="col" className="px-3 py-2.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Port
                    </th>
                    <th scope="col" className="px-4 py-2.5 text-right text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Open
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--ae-border-subtle)]">
                  {runningServers.map((server) => (
                    <tr
                      key={server.serverId}
                      className="transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                    >
                      <td className="px-4 py-2.5">
                        <div className="flex flex-col">
                          <span className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                            {server.serverName}
                          </span>
                          <span className="font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                            {server.serverId}
                          </span>
                        </div>
                      </td>
                      <td className="px-3 py-2.5 font-mono text-[0.8125rem] tabular-nums text-[var(--ae-text-secondary)]">
                        {server.port ?? '—'}
                      </td>
                      <td className="px-4 py-2.5 text-right">
                        <ActionButton asChild variant="outline" size="sm">
                          <Link href={`/servers/${server.serverId}`}>
                            View
                            <ExternalLink size={12} strokeWidth={1.5} aria-hidden="true" />
                          </Link>
                        </ActionButton>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )
        ) : null}
      </div>
    </VantageModal>
  )
}
