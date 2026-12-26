'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2, UserX } from 'lucide-react'
import { toast } from 'sonner'
import type { ApiResponse } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import type {
  KickPlayerPayload,
  KickPlayerResponse,
  LivePlayer,
} from '@/types/api-responses'

interface KickPlayerDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  player: LivePlayer | null
}

function KickPlayerForm({
  player,
  onClose,
}: {
  player: LivePlayer
  onClose: () => void
}) {
  const queryClient = useQueryClient()
  const [reason, setReason] = useState('')

  const kickMutation = useMutation({
    mutationFn: async (payload: KickPlayerPayload) => {
      const response = await api.post<ApiResponse<KickPlayerResponse>>(
        `/api/players/${encodeURIComponent(player.uuid)}/kick`,
        payload,
      )
      return response.data.data
    },
    onSuccess: () => {
      toast.success(`Kicked ${player.username} from the network`)
      void queryClient.invalidateQueries({ queryKey: ['players'] })
      onClose()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, `Failed to kick ${player.username}`))
    },
  })

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    const trimmed = reason.trim()
    const payload: KickPlayerPayload = trimmed ? { reason: trimmed } : {}
    kickMutation.mutate(payload)
  }

  return (
    <>
      <DialogHeader className="shrink-0">
        <DialogTitle className="flex items-center gap-2 text-destructive">
          <UserX className="h-4 w-4" />
          Kick Player
        </DialogTitle>
        <DialogDescription>
          Disconnect <span className="font-medium text-foreground">{player.username}</span> from{' '}
          <span className="font-medium text-foreground">{player.proxyServerName || player.serverName || 'the network'}</span>.
        </DialogDescription>
      </DialogHeader>

      <form onSubmit={handleSubmit} className="flex min-h-0 flex-1 flex-col overflow-hidden">
        <div className="flex-1 space-y-4 overflow-y-auto py-3 pr-1">
          <div className="grid gap-1.5">
            <Label htmlFor="kick-player-reason">Reason (Optional)</Label>
            <Input
              id="kick-player-reason"
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="e.g. Maintenance, rule violation, AFK…"
              maxLength={256}
            />
            <p className="text-xs text-muted-foreground">
              Shown to the player on their disconnect screen if provided.
            </p>
          </div>
        </div>

        <DialogFooter className="shrink-0">
          <Button type="button" variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button
            type="submit"
            variant="destructive"
            disabled={kickMutation.isPending}
          >
            {kickMutation.isPending ? (
              <>
                <Loader2 className="mr-1.5 h-4 w-4 animate-spin" />
                Kicking…
              </>
            ) : (
              <>
                <UserX className="mr-1.5 h-4 w-4" />
                Kick Player
              </>
            )}
          </Button>
        </DialogFooter>
      </form>
    </>
  )
}

export function KickPlayerDialog({
  open,
  onOpenChange,
  player,
}: KickPlayerDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[90vh] flex-col overflow-hidden sm:max-w-[440px]">
        {open && player && (
          <KickPlayerForm
            key={player.uuid}
            player={player}
            onClose={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}
