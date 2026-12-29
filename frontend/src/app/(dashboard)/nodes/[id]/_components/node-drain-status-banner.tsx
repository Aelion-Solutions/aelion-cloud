'use client'

import Link from 'next/link'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Droplets, Undo2 } from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import {
  ActionButton,
  InlineNotice,
  StatusMark,
  type InlineNoticeTone,
  type StatusTone,
} from '@/ui'
import type { NodeDrainPhase, NodeDrainStatus } from '@/types/api-responses'

interface NodeDrainStatusBannerProps {
  nodeId: string
  /** Live state of the node, so that a drain started elsewhere shows up here too. */
  isDraining: boolean
  canUpdate: boolean
  onOpenDrainDialog: () => void
}

function getPhaseTone(phase: NodeDrainPhase): StatusTone {
  switch (phase) {
    case 'drained':
      return 'live'
    case 'blocked':
      return 'fault'
    case 'draining':
      return 'active'
    default:
      return 'warn'
  }
}

function getNoticeTone(phase: NodeDrainPhase): InlineNoticeTone {
  if (phase === 'blocked') return 'fault'
  if (phase === 'draining') return 'active'
  return 'warn'
}

function formatPhaseLabel(phase: NodeDrainPhase): string {
  switch (phase) {
    case 'cordoned':
      return 'Cordoned'
    case 'draining':
      return 'Draining'
    case 'blocked':
      return 'Blocked'
    case 'drained':
      return 'Drained'
    default:
      return 'Idle'
  }
}

export function NodeDrainStatusBanner({
  nodeId,
  isDraining,
  canUpdate,
  onOpenDrainDialog,
}: NodeDrainStatusBannerProps) {
  const queryClient = useQueryClient()

  const statusQuery = useQuery({
    queryKey: ['node-drain-status', nodeId, isDraining],
    enabled: Boolean(nodeId),
    retry: false,
    refetchInterval: (query) => {
      const data = query.state.data as NodeDrainStatus | null | undefined
      return isDraining || data?.isDraining ? 4000 : false
    },
    queryFn: async (): Promise<NodeDrainStatus | null> => {
      try {
        const response = await api.get(`/api/nodes/${encodeURIComponent(nodeId)}/drain-status`)
        return (response.data?.data ?? null) as NodeDrainStatus | null
      } catch {
        return null
      }
    },
  })

  const undrainMutation = useMutation({
    mutationFn: async () => {
      await api.post(`/api/nodes/${encodeURIComponent(nodeId)}/drain/stop`)
    },
    onSuccess: () => {
      toast.success('Node undrained — accepting new server placements')
      void queryClient.invalidateQueries({ queryKey: ['node', nodeId] })
      void queryClient.invalidateQueries({ queryKey: ['node-drain-status', nodeId] })
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
    },
    onError: (error) => {
      toast.error(formatError(error, 'Failed to undrain node'))
    },
  })

  const status = statusQuery.data
  if (!status || (!status.isDraining && status.phase === 'idle')) {
    return null
  }

  const blocking = status.blockingStandalone ?? []
  const phaseTone = getPhaseTone(status.phase)

  const actionControls = canUpdate ? (
    <div className="flex flex-wrap items-center gap-2">
      {status.phase === 'cordoned' ? (
        <ActionButton
          variant="outline"
          size="sm"
          onClick={onOpenDrainDialog}
          leadingIcon={<Droplets size={14} strokeWidth={1.5} />}
        >
          Drain (Evacuate)
        </ActionButton>
      ) : null}
      <ActionButton
        variant="secondary"
        size="sm"
        loading={undrainMutation.isPending}
        disabled={undrainMutation.isPending}
        onClick={() => undrainMutation.mutate()}
        leadingIcon={<Undo2 size={14} strokeWidth={1.5} />}
      >
        Undrain
      </ActionButton>
    </div>
  ) : null

  const detailContent = (
    <span className="block space-y-1.5">
      <span className="block font-mono text-[0.75rem] tabular-nums">
        Remaining servers:{' '}
        <span className="font-medium text-[var(--ae-text-primary)]">{status.remainingServers}</span>
        {' · '}
        Remaining players:{' '}
        <span className="font-medium text-[var(--ae-text-primary)]">{status.remainingPlayers}</span>
        {status.drainReason ? ` · Reason: ${status.drainReason}` : ''}
      </span>
      {status.stoppedServers ? (
        <span className="block text-[0.75rem]">
          {status.stoppedServers} stopped server{status.stoppedServers === 1 ? '' : 's'} stay
          {status.stoppedServers === 1 ? 's' : ''} on this node.
        </span>
      ) : null}
      {status.error ? (
        <span className="block text-[0.75rem] text-[var(--ae-status-fault)]">{status.error}</span>
      ) : null}
      {blocking.length > 0 ? (
        <span className="block space-y-1 pt-0.5">
          <span className="block text-[0.75rem] font-medium text-[var(--ae-text-primary)]">
            Standalone servers to stop or move yourself ({blocking.length})
          </span>
          <span className="flex flex-wrap gap-1.5">
            {blocking.map((srv) => (
              <Link
                key={srv.id}
                href={`/servers/${srv.id}`}
                className="inline-flex items-center gap-1 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] px-2 py-0.5 text-[0.75rem] text-[var(--ae-text-primary)] hover:border-[var(--ae-border-control-hover)] hover:underline underline-offset-2"
              >
                <span className="font-medium">{srv.name}</span>
                <span className="font-mono text-[var(--ae-text-muted)]">
                  ({srv.status}
                  {srv.currentPlayers > 0 ? ` · ${srv.currentPlayers} online` : ''})
                </span>
              </Link>
            ))}
          </span>
        </span>
      ) : null}
    </span>
  )

  const titleNode = (
    <span className="inline-flex flex-wrap items-center gap-2">
      <span>Node Maintenance Active</span>
      <StatusMark variant="tag" tone={phaseTone} label={formatPhaseLabel(status.phase)} />
    </span>
  )

  if (status.phase === 'drained') {
    return (
      <div
        role="status"
        data-slot="node-drain-banner"
        className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-status-live)] bg-[var(--ae-status-live-soft)] px-4 py-3 text-[var(--ae-status-live-soft-fg)]"
      >
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-center gap-2 text-[0.875rem] font-medium">
            <StatusMark tone="live" />
            {titleNode}
          </div>
          {detailContent}
        </div>
        {actionControls ? <div className="shrink-0">{actionControls}</div> : null}
      </div>
    )
  }

  return (
    <InlineNotice
      tone={getNoticeTone(status.phase)}
      title={titleNode}
      description={detailContent}
      action={actionControls}
    />
  )
}
