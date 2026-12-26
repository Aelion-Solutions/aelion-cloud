'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, Loader2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { api, getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'

export type NodeMaintenanceMode = 'cordon' | 'drain'

interface NodeDrainDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  node: { id: string; name: string } | null
  mode: NodeMaintenanceMode
}

function NodeDrainDialogForm({
  node,
  mode,
  onClose,
}: {
  node: { id: string; name: string } | null
  mode: NodeMaintenanceMode
  onClose: () => void
}) {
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
      onClose()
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
    <form onSubmit={handleSubmit} className="flex min-h-0 flex-1 flex-col overflow-hidden">
      <div className="flex-1 space-y-4 overflow-y-auto py-3 pr-2">
        <div className="grid gap-1.5">
          <Label htmlFor="node-drain-reason">Maintenance Reason (Optional)</Label>
          <Input
            id="node-drain-reason"
            value={reason}
            placeholder="OS kernel patching / daemon upgrade"
            onChange={(e) => setReason(e.target.value)}
          />
        </div>

        {mode === 'drain' && (
          <>
            <div className="grid gap-1.5">
              <Label htmlFor="node-drain-grace">Player Evacuation Grace Timeout (seconds)</Label>
              <Input
                id="node-drain-grace"
                type="number"
                min={5}
                max={600}
                value={graceTimeoutSeconds}
                onChange={(e) => setGraceTimeoutSeconds(e.target.value)}
              />
            </div>

            <div className="flex items-center justify-between gap-3 rounded-lg border p-3">
              <div>
                <Label htmlFor="node-drain-stop-standalone" className="cursor-pointer text-sm">
                  Stop standalone servers
                </Label>
                <p className="text-xs text-muted-foreground">
                  Gracefully stop stateful standalone servers (worlds are preserved and never
                  deleted). Leave off to report them as blocking.
                </p>
              </div>
              <Switch
                id="node-drain-stop-standalone"
                checked={stopStandalone}
                onCheckedChange={setStopStandalone}
              />
            </div>

            <div className="flex items-start gap-2 rounded-md border border-amber-500/35 bg-amber-500/10 p-2.5 text-xs text-amber-800 dark:text-amber-300">
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
              <span>
                Group-managed servers will be replaced on healthy nodes and removed once players
                evacuate.
              </span>
            </div>
          </>
        )}
      </div>

      <DialogFooter className="shrink-0 border-t pt-3">
        <Button type="button" variant="outline" onClick={onClose}>
          Cancel
        </Button>
        <Button
          type="submit"
          variant={mode === 'drain' ? 'destructive' : 'default'}
          disabled={!node || maintenanceMutation.isPending}
        >
          {maintenanceMutation.isPending ? (
            <>
              <Loader2 className="mr-1.5 h-4 w-4 animate-spin" />
              {mode === 'cordon' ? 'Cordoning...' : 'Starting Drain...'}
            </>
          ) : mode === 'cordon' ? (
            'Cordon Node'
          ) : (
            'Drain Node'
          )}
        </Button>
      </DialogFooter>
    </form>
  )
}

export function NodeDrainDialog({
  open,
  onOpenChange,
  node,
  mode,
}: NodeDrainDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[90vh] flex-col overflow-hidden sm:max-w-[500px]">
        <DialogHeader className="shrink-0">
          <DialogTitle>
            {mode === 'cordon'
              ? `Cordon Node: ${node?.name ?? ''}`
              : `Drain (Evacuate) Node: ${node?.name ?? ''}`}
          </DialogTitle>
          <DialogDescription>
            {mode === 'cordon'
              ? 'Mark this node unschedulable for new servers while leaving existing servers running.'
              : 'Cordon this node, surge replacements for group servers on healthy nodes, and evacuate players.'}
          </DialogDescription>
        </DialogHeader>

        {open && (
          <NodeDrainDialogForm
            key={`${node?.id ?? ''}:${mode}`}
            node={node}
            mode={mode}
            onClose={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}
