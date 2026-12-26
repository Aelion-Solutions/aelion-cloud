'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import type { ApiResponse, RestServerGroup } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { ConfirmModal, Field } from '@/ui'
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
    <ConfirmModal
      open={open}
      onOpenChange={(next) => {
        if (next) {
          setKickMessage(DEFAULT_KICK_MESSAGE)
        }
        onOpenChange(next)
      }}
      title="Drain capacity?"
      destructive
      loading={drainMutation.isPending}
      disabled={!group}
      confirmLabel={drainMutation.isPending ? 'Starting…' : 'Start drain'}
      onConfirm={() => drainMutation.mutate()}
      description={
        <div className="space-y-2 text-[0.8125rem] text-[var(--ae-text-secondary)]">
          <p>
            This removes ephemeral group-managed servers for{' '}
            <span className="font-medium text-[var(--ae-text-primary)]">{group?.name}</span>.
          </p>
          <ul className="list-inside list-disc space-y-1 text-[0.875rem]">
            <li>New players stop being directed to those servers.</li>
            {lobby ? (
              <li>Online players are kicked with the message below.</li>
            ) : (
              <li>Online players transfer to a joinable same-owner lobby when one exists.</li>
            )}
            <li>Empty servers are stopped, then deleted.</li>
          </ul>
        </div>
      }
    >
      <div className="space-y-3 pt-1">
        <Field
          id="capacity-drain-kick-message"
          label={`Kick message${lobby ? '' : ' (used if this group is a lobby)'}`}
          value={kickMessage}
          onChange={(e) => setKickMessage(e.target.value)}
          placeholder={DEFAULT_KICK_MESSAGE}
          disabled={drainMutation.isPending}
        />
        <p className="text-[0.8125rem] text-[var(--ae-text-muted)]">
          Scaling must stay paused until the drain finishes or is cancelled.
        </p>
      </div>
    </ConfirmModal>
  )
}
