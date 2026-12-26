'use client'

import { useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ArrowRightLeft, Layers, Server } from 'lucide-react'
import { toast } from 'sonner'
import type { ApiResponse } from '@aelion/shared'
import { api } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { cn } from '@/lib/utils'
import {
  ActionButton,
  PlayerHead,
  SelectField,
  VantageModal,
} from '@/ui'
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

const TRANSFER_FORM_ID = 'transfer-player-form'

export function TransferPlayerDialog({
  open,
  onOpenChange,
  player,
  servers,
  groups,
}: TransferPlayerDialogProps) {
  const queryClient = useQueryClient()
  const cancelRef = useRef<HTMLButtonElement>(null)
  const [targetType, setTargetType] = useState<'server' | 'group'>('server')
  const [targetServerId, setTargetServerId] = useState('')
  const [targetGroupId, setTargetGroupId] = useState('')
  const [trackedUuid, setTrackedUuid] = useState<string | null>(null)

  const currentUuid = open && player ? player.uuid : null
  if (currentUuid !== trackedUuid) {
    setTrackedUuid(currentUuid)
    setTargetType('server')
    setTargetServerId('')
    setTargetGroupId('')
  }

  const transferMutation = useMutation({
    mutationFn: async (payload: TransferPlayerPayload) => {
      if (!player) throw new Error('No player selected')
      const response = await api.post<ApiResponse<TransferPlayerResponse>>(
        `/api/players/${encodeURIComponent(player.uuid)}/transfer`,
        payload,
      )
      return response.data.data
    },
    onSuccess: (result) => {
      if (!player) return
      const dest = result?.target || (targetType === 'server' ? targetServerId : targetGroupId)
      toast.success(`Transferred ${player.username} to ${dest}`)
      void queryClient.invalidateQueries({ queryKey: ['players'] })
      onOpenChange(false)
    },
    onError: (error: unknown) => {
      const name = player?.username ?? 'player'
      toast.error(formatError(error, `Failed to transfer ${name}`))
    },
  })

  const selectedTarget = targetType === 'server' ? targetServerId : targetGroupId
  const canSubmit = Boolean(selectedTarget) && !transferMutation.isPending

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    if (!selectedTarget || !player) return
    const payload: TransferPlayerPayload =
      targetType === 'server' ? { targetServerId } : { targetGroupId }
    transferMutation.mutate(payload)
  }

  const handleOpenAutoFocus = (event: Event) => {
    event.preventDefault()
    cancelRef.current?.focus()
  }

  const serverOptions = servers.map((server) => ({
    value: server.id,
    label:
      player && server.id === player.serverId ? `${server.name} (Current)` : server.name,
    disabled: Boolean(player && server.id === player.serverId),
  }))

  const groupOptions = groups.map((group) => ({
    value: group.id,
    label:
      player && group.id === player.groupId ? `${group.name} (Current)` : group.name,
  }))

  return (
    <VantageModal
      open={open && Boolean(player)}
      onOpenChange={onOpenChange}
      size="sm"
      title="Transfer player"
      description={
        player ? (
          <>
            Move <span className="font-medium text-[var(--ae-text-primary)]">{player.username}</span> from{' '}
            <span className="font-medium text-[var(--ae-text-primary)]">
              {player.serverName || 'current server'}
            </span>{' '}
            to another server or group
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
        <>
          <ActionButton
            ref={cancelRef}
            variant="secondary"
            size="sm"
            onClick={() => onOpenChange(false)}
            disabled={transferMutation.isPending}
          >
            Cancel
          </ActionButton>
          <ActionButton
            type="submit"
            form={TRANSFER_FORM_ID}
            variant="primary"
            size="sm"
            loading={transferMutation.isPending}
            disabled={!canSubmit}
            leadingIcon={<ArrowRightLeft size={14} strokeWidth={1.5} />}
          >
            {transferMutation.isPending ? 'Transferring' : 'Transfer player'}
          </ActionButton>
        </>
      }
    >
      {player ? (
        <form id={TRANSFER_FORM_ID} onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <span className="text-[0.8125rem] font-medium leading-5 text-[var(--ae-text-primary)]">
              Transfer destination type
            </span>
            <div
              role="radiogroup"
              aria-label="Transfer destination type"
              className="grid grid-cols-2 gap-1 rounded-[var(--ae-radius-seg)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-1"
            >
              <button
                type="button"
                role="radio"
                aria-checked={targetType === 'server'}
                onClick={() => setTargetType('server')}
                className={cn(
                  'ae-hit-target flex h-8 items-center justify-center gap-1.5 rounded-[var(--ae-radius-sm)] px-3 text-[0.8125rem] font-medium',
                  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  targetType === 'server'
                    ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                    : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                <Server size={14} strokeWidth={1.5} aria-hidden="true" />
                Target server
              </button>
              <button
                type="button"
                role="radio"
                aria-checked={targetType === 'group'}
                onClick={() => setTargetType('group')}
                className={cn(
                  'ae-hit-target flex h-8 items-center justify-center gap-1.5 rounded-[var(--ae-radius-sm)] px-3 text-[0.8125rem] font-medium',
                  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  targetType === 'group'
                    ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                    : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                <Layers size={14} strokeWidth={1.5} aria-hidden="true" />
                Target group
              </button>
            </div>
          </div>

          {targetType === 'server' ? (
            <SelectField
              id="transfer-target-server"
              label="Target server"
              placeholder="Select a server"
              value={targetServerId}
              onValueChange={setTargetServerId}
              options={serverOptions}
              hint={servers.length === 0 ? 'No servers available' : undefined}
            />
          ) : (
            <SelectField
              id="transfer-target-group"
              label="Target group"
              placeholder="Select a server group"
              value={targetGroupId}
              onValueChange={setTargetGroupId}
              options={groupOptions}
              hint={groups.length === 0 ? 'No server groups available' : undefined}
            />
          )}
        </form>
      ) : null}
    </VantageModal>
  )
}
