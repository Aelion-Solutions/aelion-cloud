'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ActionButton, Field, InlineNotice, SwitchControl, VantageModal } from '@/ui'
import { api, getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'

export type NodeMaintenanceMode = 'cordon' | 'drain'

interface NodeDrainDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  node: { id: string; name: string } | null
  mode: NodeMaintenanceMode
}

function NodeDrainDialogContent({
  open,
  onOpenChange,
  node,
  mode,
}: NodeDrainDialogProps) {
  const queryClient = useQueryClient()
  const [reason, setReason] = useState('')
  const [stopStandalone, setStopStandalone] = useState(false)
  const [graceTimeoutSeconds, setGraceTimeoutSeconds] = useState('60')

  const maintenanceMutation = useMutation({
    mutationFn: async () => {
      if (!node) return
      if (mode === 'cordon') {
        const body = reason.trim() ? { reason: reason.trim() } : {}
        await api.post(`/api/nodes/${encodeURIComponent(node.id)}/cordon`, body)
        return
      }
      const parsedGrace = Math.max(5, Math.min(600, Math.round(Number(graceTimeoutSeconds) || 60)))
      await api.post(`/api/nodes/${encodeURIComponent(node.id)}/drain`, {
        ...(reason.trim() ? { reason: reason.trim() } : {}),
        stopStandalone,
        graceTimeoutSeconds: parsedGrace,
      })
    },
    onSuccess: () => {
      toast.success(
        mode === 'cordon'
          ? `Node ${node?.name ?? ''} cordoned (new placements blocked)`
          : `Drain started on node ${node?.name ?? ''}`,
      )
      onOpenChange(false)
      void queryClient.invalidateQueries({ queryKey: ['nodes'] })
      if (node?.id) {
        void queryClient.invalidateQueries({ queryKey: ['node', node.id] })
        void queryClient.invalidateQueries({ queryKey: ['node-drain-status', node.id] })
      }
    },
    onError: (error) => {
      toast.error(
        getApiErrorMessage(
          error,
          mode === 'cordon' ? 'Failed to cordon node' : 'Failed to start node drain',
        ),
      )
    },
  })

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    maintenanceMutation.mutate()
  }

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="md"
      title={
        mode === 'cordon'
          ? `Cordon Node: ${node?.name ?? ''}`
          : `Drain (Evacuate) Node: ${node?.name ?? ''}`
      }
      description={
        mode === 'cordon'
          ? 'Mark this node unschedulable for new servers while leaving existing servers running.'
          : 'Cordon this node, start replacements for its group servers on other nodes, and move the players.'
      }
      footer={
        <>
          <ActionButton type="button" variant="secondary" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton
            type="submit"
            form="node-drain-form"
            variant={mode === 'drain' ? 'danger-outline' : 'primary'}
            loading={maintenanceMutation.isPending}
            disabled={!node}
          >
            {maintenanceMutation.isPending
              ? mode === 'cordon'
                ? 'Cordoning...'
                : 'Starting Drain...'
              : mode === 'cordon'
                ? 'Cordon Node'
                : 'Drain Node'}
          </ActionButton>
        </>
      }
    >
      <form id="node-drain-form" onSubmit={handleSubmit}>
        <div className="space-y-4">
          <Field
            id="node-drain-reason"
            label="Maintenance Reason (Optional)"
            value={reason}
            placeholder="OS kernel patching / daemon upgrade"
            onChange={(e) => setReason(e.target.value)}
          />

          {mode === 'drain' && (
            <>
              <Field
                id="node-drain-grace"
                label="Player Evacuation Grace Timeout (seconds)"
                type="number"
                min={5}
                max={600}
                value={graceTimeoutSeconds}
                onChange={(e) => setGraceTimeoutSeconds(e.target.value)}
              />

              <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-3">
                <SwitchControl
                  id="node-drain-stop-standalone"
                  label="Stop standalone servers"
                  description="Gracefully stop stateful standalone servers (worlds are preserved and never deleted). Leave off to report them as blocking."
                  checked={stopStandalone}
                  onCheckedChange={setStopStandalone}
                />
              </div>

              <InlineNotice
                tone="warn"
                title="Group server evacuation"
                description="Group-managed servers will be replaced on healthy nodes and removed once players evacuate."
              />
            </>
          )}
        </div>
      </form>
    </VantageModal>
  )
}

export function NodeDrainDialog({ open, onOpenChange, node, mode }: NodeDrainDialogProps) {
  const dialogKey = `${node?.id ?? ''}:${mode}:${open ? 'open' : 'closed'}`

  return (
    <NodeDrainDialogContent
      key={dialogKey}
      open={open}
      onOpenChange={onOpenChange}
      node={node}
      mode={mode}
    />
  )
}
