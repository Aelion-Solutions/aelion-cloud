'use client'

import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Megaphone } from 'lucide-react'
import { toast } from 'sonner'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { ActionButton, Field, SelectField, TextAreaField, VantageModal } from '@/ui'
import type { BroadcastType, ServerBroadcastPayload } from '@/types/api-responses'

interface ServerBroadcastDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  serverId: string
  serverName?: string
}

const BROADCAST_TYPE_OPTIONS = [
  { value: 'chat', label: 'Chat Message' },
  { value: 'title', label: 'Screen Title' },
  { value: 'actionbar', label: 'Action Bar' },
] as const

function ServerBroadcastForm({
  serverId,
  serverName,
  onClose,
}: {
  serverId: string
  serverName?: string
  onClose: () => void
}) {
  const [type, setType] = useState<BroadcastType>('chat')
  const [message, setMessage] = useState('')
  const [subtitle, setSubtitle] = useState('')

  const broadcastMutation = useMutation({
    mutationFn: async (payload: ServerBroadcastPayload) => {
      await api.post(`/api/servers/${encodeURIComponent(serverId)}/broadcast`, payload)
    },
    onSuccess: () => {
      toast.success(`Broadcast sent to ${serverName || 'server'}`)
      onClose()
    },
    onError: (error: unknown) => {
      toast.error(formatError(getApiErrorMessage(error, 'Failed to send broadcast'), 'Failed to send broadcast'))
    },
  })

  const trimmedMessage = message.trim()
  const canSubmit = trimmedMessage.length > 0 && !broadcastMutation.isPending

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    if (!trimmedMessage) return
    const payload: ServerBroadcastPayload = {
      type,
      message: trimmedMessage,
    }
    if (type === 'title' && subtitle.trim()) {
      payload.subtitle = subtitle.trim()
    }
    broadcastMutation.mutate(payload)
  }

  return (
    <form id="server-broadcast-form" onSubmit={handleSubmit} className="space-y-4">
      <SelectField
        id="broadcast-type"
        label="Display Type"
        value={type}
        onValueChange={(v) => setType(v as BroadcastType)}
        options={BROADCAST_TYPE_OPTIONS}
      />

      <TextAreaField
        id="broadcast-message"
        label={type === 'title' ? 'Title' : 'Message'}
        value={message}
        onChange={(e) => setMessage(e.target.value)}
        placeholder={
          type === 'title'
            ? 'Server restarting soon'
            : 'Scheduled maintenance begins in 5 minutes'
        }
        rows={3}
      />

      {type === 'title' && (
        <Field
          id="broadcast-subtitle"
          label="Subtitle (Optional)"
          value={subtitle}
          onChange={(e) => setSubtitle(e.target.value)}
          placeholder="Move to a safe area"
        />
      )}

      <div className="flex items-center justify-end gap-2 pt-2">
        <ActionButton type="button" variant="secondary" size="sm" onClick={onClose}>
          Cancel
        </ActionButton>
        <ActionButton
          type="submit"
          variant="primary"
          size="sm"
          loading={broadcastMutation.isPending}
          disabled={!canSubmit}
          leadingIcon={<Megaphone size={14} strokeWidth={1.5} />}
        >
          {broadcastMutation.isPending ? 'Sending' : 'Send Broadcast'}
        </ActionButton>
      </div>
    </form>
  )
}

export function ServerBroadcastDialog({
  open,
  onOpenChange,
  serverId,
  serverName,
}: ServerBroadcastDialogProps) {
  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="sm"
      title="Broadcast Message"
      description={
        <>
          Send an announcement to all online players on{' '}
          <span className="font-mono font-medium text-[var(--ae-text-primary)]">
            {serverName || 'this server'}
          </span>
        </>
      }
      icon={<Megaphone size={16} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" />}
    >
      {open && (
        <ServerBroadcastForm
          key={serverId}
          serverId={serverId}
          serverName={serverName}
          onClose={() => onOpenChange(false)}
        />
      )}
    </VantageModal>
  )
}
