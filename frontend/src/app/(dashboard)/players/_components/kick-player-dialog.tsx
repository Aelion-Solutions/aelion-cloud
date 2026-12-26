'use client'

import { useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { UserX } from 'lucide-react'
import { toast } from 'sonner'
import type { ApiResponse } from '@aelion/shared'
import { api } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import {
  ActionButton,
  Field,
  Keycap,
  PlayerHead,
  VantageModal,
} from '@/ui'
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

const KICK_FORM_ID = 'kick-player-form'

export function KickPlayerDialog({
  open,
  onOpenChange,
  player,
}: KickPlayerDialogProps) {
  const queryClient = useQueryClient()
  const cancelRef = useRef<HTMLButtonElement>(null)
  const [reason, setReason] = useState('')
  const [trackedUuid, setTrackedUuid] = useState<string | null>(null)

  const currentUuid = open && player ? player.uuid : null
  if (currentUuid !== trackedUuid) {
    setTrackedUuid(currentUuid)
    setReason('')
  }

  const kickMutation = useMutation({
    mutationFn: async (payload: KickPlayerPayload) => {
      if (!player) throw new Error('No player selected')
      const response = await api.post<ApiResponse<KickPlayerResponse>>(
        `/api/players/${encodeURIComponent(player.uuid)}/kick`,
        payload,
      )
      return response.data.data
    },
    onSuccess: () => {
      if (!player) return
      toast.success(`Kicked ${player.username} from the network`)
      void queryClient.invalidateQueries({ queryKey: ['players'] })
      onOpenChange(false)
    },
    onError: (error: unknown) => {
      const name = player?.username ?? 'player'
      toast.error(formatError(error, `Failed to kick ${name}`))
    },
  })

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    if (!player) return
    const trimmed = reason.trim()
    const payload: KickPlayerPayload = trimmed ? { reason: trimmed } : {}
    kickMutation.mutate(payload)
  }

  const handleOpenAutoFocus = (event: Event) => {
    event.preventDefault()
    cancelRef.current?.focus()
  }

  return (
    <VantageModal
      open={open && Boolean(player)}
      onOpenChange={onOpenChange}
      size="sm"
      title="Kick player"
      description={
        player ? (
          <>
            Disconnect <span className="font-medium text-[var(--ae-text-primary)]">{player.username}</span> from{' '}
            <span className="font-medium text-[var(--ae-text-primary)]">
              {player.proxyServerName || player.serverName || 'the network'}
            </span>
          </>
        ) : undefined
      }
      icon={
        player ? (
          <PlayerHead uuid={player.uuid} username={player.username} size="lg" />
        ) : undefined
      }
      onOpenAutoFocus={handleOpenAutoFocus}
      footer={
        <div className="flex w-full items-center justify-between gap-2">
          <span className="hidden items-center gap-1.5 text-[0.75rem] text-[var(--ae-text-muted)] sm:inline-flex">
            <Keycap>Esc</Keycap>
            <span>Dismiss</span>
          </span>
          <div className="ml-auto flex items-center gap-2">
            <ActionButton
              ref={cancelRef}
              variant="secondary"
              size="sm"
              onClick={() => onOpenChange(false)}
              disabled={kickMutation.isPending}
            >
              Cancel
            </ActionButton>
            <ActionButton
              type="submit"
              form={KICK_FORM_ID}
              variant="danger"
              size="sm"
              loading={kickMutation.isPending}
              disabled={kickMutation.isPending}
              leadingIcon={<UserX size={14} strokeWidth={1.5} />}
            >
              {kickMutation.isPending ? 'Kicking' : 'Kick player'}
            </ActionButton>
          </div>
        </div>
      }
    >
      {player ? (
        <form id={KICK_FORM_ID} onSubmit={handleSubmit} className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
            <span>
              Server:{' '}
              <span className="text-[var(--ae-text-primary)]">
                {player.serverName || player.serverId || '—'}
              </span>
            </span>
            {player.proxyServerName ? (
              <span>
                Proxy:{' '}
                <span className="text-[var(--ae-text-primary)]">{player.proxyServerName}</span>
              </span>
            ) : null}
          </div>

          <Field
            id="kick-player-reason"
            label="Reason (optional)"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder="Maintenance, rule violation, AFK"
            hint="Shown to the player on their disconnect screen if provided"
            maxLength={256}
          />
        </form>
      ) : null}
    </VantageModal>
  )
}
