'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ArrowRightLeft, Layers, Loader2, Server } from 'lucide-react'
import { toast } from 'sonner'
import type { ApiResponse } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import type {
  LivePlayer,
  TransferPlayerPayload,
  TransferPlayerResponse,
} from '@/types/api-responses'

export interface TransferTargetOption {
  id: string
  name: string
}

interface TransferPlayerDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  player: LivePlayer | null
  servers: TransferTargetOption[]
  groups: TransferTargetOption[]
}

function TransferPlayerForm({
  player,
  servers,
  groups,
  onClose,
}: {
  player: LivePlayer
  servers: TransferTargetOption[]
  groups: TransferTargetOption[]
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [targetType, setTargetType] = useState<'server' | 'group'>('server')
  const [targetServerId, setTargetServerId] = useState('')
  const [targetGroupId, setTargetGroupId] = useState('')

  const transferMutation = useMutation({
    mutationFn: async (payload: TransferPlayerPayload) => {
      const response = await api.post<ApiResponse<TransferPlayerResponse>>(
        `/api/players/${encodeURIComponent(player.uuid)}/transfer`,
        payload,
      )
      return response.data.data
    },
    onSuccess: (result) => {
      const dest = result?.target || (targetType === 'server' ? targetServerId : targetGroupId)
      toast.success(`Transferred ${player.username} to ${dest}`)
      void queryClient.invalidateQueries({ queryKey: ['players'] })
      onClose()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, `Failed to transfer ${player.username}`))
    },
  })

  const selectedTarget = targetType === 'server' ? targetServerId : targetGroupId
  const canSubmit = Boolean(selectedTarget) && !transferMutation.isPending

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    if (!selectedTarget) return
    const payload: TransferPlayerPayload =
      targetType === 'server'
        ? { targetServerId }
        : { targetGroupId }
    transferMutation.mutate(payload)
  }

  return (
    <>
      <DialogHeader className="shrink-0">
        <DialogTitle className="flex items-center gap-2">
          <ArrowRightLeft className="h-4 w-4 text-primary" />
          Transfer Player
        </DialogTitle>
        <DialogDescription>
          Move <span className="font-medium text-foreground">{player.username}</span> from{' '}
          <span className="font-medium text-foreground">{player.serverName || 'current server'}</span>{' '}
          to another server or server group.
        </DialogDescription>
      </DialogHeader>

      <form onSubmit={handleSubmit} className="flex min-h-0 flex-1 flex-col overflow-hidden">
        <div className="flex-1 space-y-4 overflow-y-auto py-3 pr-1">
          <div className="space-y-2">
            <Label>Transfer Destination Type</Label>
            <div
              role="radiogroup"
              aria-label="Transfer destination type"
              className="grid grid-cols-2 gap-2"
            >
              <button
                type="button"
                role="radio"
                aria-checked={targetType === 'server'}
                onClick={() => setTargetType('server')}
                className={`flex items-center justify-center gap-2 rounded-md border px-3 py-2 text-xs font-medium transition-colors ${
                  targetType === 'server'
                    ? 'border-primary bg-primary/10 text-primary'
                    : 'border-border bg-background text-muted-foreground hover:bg-muted/50 hover:text-foreground'
                }`}
              >
                <Server className="h-3.5 w-3.5 shrink-0" />
                Target Server
              </button>
              <button
                type="button"
                role="radio"
                aria-checked={targetType === 'group'}
                onClick={() => setTargetType('group')}
                className={`flex items-center justify-center gap-2 rounded-md border px-3 py-2 text-xs font-medium transition-colors ${
                  targetType === 'group'
                    ? 'border-primary bg-primary/10 text-primary'
                    : 'border-border bg-background text-muted-foreground hover:bg-muted/50 hover:text-foreground'
                }`}
              >
                <Layers className="h-3.5 w-3.5 shrink-0" />
                Target Group
              </button>
            </div>
          </div>

          {targetType === 'server' ? (
            <div className="grid gap-1.5">
              <Label htmlFor="transfer-target-server">Target Server</Label>
              <Select value={targetServerId} onValueChange={setTargetServerId}>
                <SelectTrigger id="transfer-target-server" className="w-full">
                  <SelectValue placeholder="Select a server…" />
                </SelectTrigger>
                <SelectContent>
                  {servers.map((server) => (
                    <SelectItem
                      key={server.id}
                      value={server.id}
                      disabled={server.id === player.serverId}
                    >
                      {server.name}
                      {server.id === player.serverId ? ' (Current)' : ''}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {servers.length === 0 && (
                <p className="text-xs text-muted-foreground">No servers available.</p>
              )}
            </div>
          ) : (
            <div className="grid gap-1.5">
              <Label htmlFor="transfer-target-group">Target Group</Label>
              <Select value={targetGroupId} onValueChange={setTargetGroupId}>
                <SelectTrigger id="transfer-target-group" className="w-full">
                  <SelectValue placeholder="Select a server group…" />
                </SelectTrigger>
                <SelectContent>
                  {groups.map((group) => (
                    <SelectItem key={group.id} value={group.id}>
                      {group.name}
                      {group.id === player.groupId ? ' (Current)' : ''}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {groups.length === 0 && (
                <p className="text-xs text-muted-foreground">No server groups available.</p>
              )}
            </div>
          )}
        </div>

        <DialogFooter className="shrink-0">
          <Button type="button" variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={!canSubmit}>
            {transferMutation.isPending ? (
              <>
                <Loader2 className="mr-1.5 h-4 w-4 animate-spin" />
                Transferring…
              </>
            ) : (
              <>
                <ArrowRightLeft className="mr-1.5 h-4 w-4" />
                Transfer Player
              </>
            )}
          </Button>
        </DialogFooter>
      </form>
    </>
  )
}

export function TransferPlayerDialog({
  open,
  onOpenChange,
  player,
  servers,
  groups,
}: TransferPlayerDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[90vh] flex-col overflow-hidden sm:max-w-[460px]">
        {open && player && (
          <TransferPlayerForm
            key={player.uuid}
            player={player}
            servers={servers}
            groups={groups}
            onClose={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}
