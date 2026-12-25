'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import type { ApiResponse, RestServerGroup } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Loader2 } from 'lucide-react'
import { toast } from 'sonner'

const DEFAULT_KICK_MESSAGE = 'This lobby is closing. Please rejoin shortly.'

interface CapacityDrainGroup {
  id: string
  name: string
  type?: string
}

interface CapacityDrainDialogProps {
  group: CapacityDrainGroup | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

function isLobbyGroup(type: string | undefined): boolean {
  return (type || '').toLowerCase() === 'lobby'
}

export function CapacityDrainDialog({ group, open, onOpenChange }: CapacityDrainDialogProps) {
  const queryClient = useQueryClient()
  const [kickMessage, setKickMessage] = useState(DEFAULT_KICK_MESSAGE)
  const lobby = isLobbyGroup(group?.type)

  const drainMutation = useMutation({
    mutationFn: async () => {
      if (!group) {
        throw new Error('No group selected')
      }
      const trimmed = kickMessage.trim()
      const response = await api.post<ApiResponse<RestServerGroup>>(
        `/api/groups/${group.id}/drain-capacity`,
        { kickMessage: trimmed || undefined },
      )
      return response.data.data
    },
    onSuccess: (updated) => {
      if (updated) {
        queryClient.setQueryData<RestServerGroup[]>(['groups'], (current) => {
          if (!Array.isArray(current)) return current
          return current.map((item) => (item.id === updated.id ? { ...item, ...updated } : item))
        })
      }
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
      void queryClient.invalidateQueries({ queryKey: ['servers'] })
      toast.success('Capacity drain started', {
        description: lobby
          ? 'Lobby players will be kicked; empty servers stop and delete.'
          : 'Players transfer to a lobby when possible; empty servers stop and delete.',
      })
      onOpenChange(false)
    },
    onError: (mutationError: unknown) => {
      toast.error(getApiErrorMessage(mutationError, 'Failed to start capacity drain'))
    },
  })

  return (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        if (next) {
          setKickMessage(DEFAULT_KICK_MESSAGE)
        }
        onOpenChange(next)
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Drain capacity?</AlertDialogTitle>
          <AlertDialogDescription asChild>
            <div className="space-y-2 text-xs text-muted-foreground">
              <p>
                This removes ephemeral group-managed servers for{' '}
                <span className="font-medium text-foreground">{group?.name}</span>.
              </p>
              <ul className="list-disc list-inside space-y-1 text-sm">
                <li>New players stop being directed to those servers.</li>
                {lobby ? (
                  <li>Online players are kicked with the message below.</li>
                ) : (
                  <li>Online players transfer to a joinable same-owner lobby when one exists.</li>
                )}
                <li>Empty servers are stopped, then deleted.</li>
              </ul>
              <div className="space-y-1.5 pt-1">
                <Label htmlFor="capacity-drain-kick-message" className="text-foreground">
                  Kick message{lobby ? '' : ' (used if this group is a lobby)'}
                </Label>
                <Input
                  id="capacity-drain-kick-message"
                  value={kickMessage}
                  onChange={(e) => setKickMessage(e.target.value)}
                  placeholder={DEFAULT_KICK_MESSAGE}
                  disabled={drainMutation.isPending}
                />
              </div>
              <p className="text-sm">
                Scaling must stay paused until the drain finishes or is cancelled.
              </p>
            </div>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={drainMutation.isPending}>Cancel</AlertDialogCancel>
          <Button
            variant="destructive"
            disabled={drainMutation.isPending || !group}
            onClick={() => drainMutation.mutate()}
          >
            {drainMutation.isPending ? (
              <>
                <Loader2 className="h-4 w-4 mr-2 animate-spin" />
                Starting…
              </>
            ) : (
              'Start drain'
            )}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
