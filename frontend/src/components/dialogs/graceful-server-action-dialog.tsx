'use client'

import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  ActionButton,
  Field,
  InlineNotice,
  SelectField,
  VantageModal,
  type SelectOption,
} from '@/ui'
import { api } from '@/lib/api'
import type { GracefulActionPayload } from '@/types/api-responses'

const COUNTDOWN_PRESETS = [15, 30, 60] as const

const ACTION_OPTIONS: readonly SelectOption[] = [
  { value: 'restart', label: 'Graceful Restart (Drain & Restart)' },
  { value: 'stop', label: 'Graceful Stop (Drain & Stop)' },
]

interface GracefulServerActionDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  serverName: string
  initialAction: 'stop' | 'restart'
  allowStop: boolean
  loading: boolean
  onConfirm: (action: 'stop' | 'restart', payload: GracefulActionPayload) => void
}

interface GroupOption {
  id: string
  name: string
}

function GracefulServerActionModal({
  open,
  onOpenChange,
  serverName,
  initialAction,
  allowStop,
  loading,
  onConfirm,
}: GracefulServerActionDialogProps) {
  const [action, setAction] = useState<'stop' | 'restart'>(allowStop ? initialAction : 'restart')
  const [countdownSeconds, setCountdownSeconds] = useState('30')
  const [transferGroupId, setTransferGroupId] = useState('__default__')
  const [message, setMessage] = useState('')

  const groupsQuery = useQuery({
    queryKey: ['groups', 'graceful-drain-targets'],
    retry: false,
    enabled: open,
    queryFn: async (): Promise<GroupOption[]> => {
      try {
        const response = await api.get('/api/groups')
        const raw = response.data?.data
        return Array.isArray(raw) ? (raw as GroupOption[]) : []
      } catch {
        return []
      }
    },
  })

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault()
    const parsedCountdown = Math.max(0, Math.min(600, Math.round(Number(countdownSeconds) || 30)))
    const payload: GracefulActionPayload = {
      gracefulDrain: true,
      countdownSeconds: parsedCountdown,
    }
    if (transferGroupId && transferGroupId !== '__default__') {
      payload.transferGroupId = transferGroupId
    }
    if (message.trim()) {
      payload.message = message.trim()
    }
    onConfirm(action, payload)
  }

  const groups = groupsQuery.data ?? []
  const groupOptions: SelectOption[] = [
    { value: '__default__', label: 'Default fallback lobby' },
    ...groups.map((grp) => ({ value: grp.id, label: grp.name })),
  ]

  const formId = 'graceful-server-action-form'

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="md"
      title={`Graceful ${action === 'stop' ? 'Stop' : 'Restart'} (Drain)`}
      description={
        <>
          Mark <span className="font-medium text-[var(--ae-text-primary)]">{serverName}</span>{' '}
          unjoinable in Aero, broadcast countdown warnings, and evacuate online players before
          executing.
        </>
      }
      footer={
        <>
          <ActionButton type="button" variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton type="submit" form={formId} variant="primary" loading={loading}>
            {loading
              ? 'Draining'
              : action === 'stop'
                ? 'Start Graceful Stop'
                : 'Start Graceful Restart'}
          </ActionButton>
        </>
      }
    >
      <form id={formId} onSubmit={handleSubmit}>
        <div className="space-y-4">
          {allowStop && (
            <SelectField
              id="graceful-action-type"
              label="Action"
              value={action}
              onValueChange={(value) => setAction(value as 'stop' | 'restart')}
              options={ACTION_OPTIONS}
            />
          )}

          <div className="space-y-2">
            <Field
              id="graceful-countdown"
              label="Countdown (seconds)"
              type="number"
              min={0}
              max={600}
              value={countdownSeconds}
              onChange={(e) => setCountdownSeconds(e.target.value)}
            />
            <div className="flex flex-wrap items-center gap-1.5">
              {COUNTDOWN_PRESETS.map((preset) => (
                <ActionButton
                  key={preset}
                  type="button"
                  variant={Number(countdownSeconds) === preset ? 'primary' : 'outline'}
                  size="sm"
                  onClick={() => setCountdownSeconds(String(preset))}
                >
                  {preset}s
                </ActionButton>
              ))}
            </div>
          </div>

          <SelectField
            id="graceful-transfer-group"
            label="Transfer Players To (Optional)"
            value={transferGroupId}
            onValueChange={setTransferGroupId}
            placeholder="Default fallback lobby"
            options={groupOptions}
          />

          <Field
            id="graceful-broadcast-message"
            label="Broadcast Message (Optional)"
            value={message}
            placeholder="Server is restarting for maintenance"
            onChange={(e) => setMessage(e.target.value)}
          />

          <InlineNotice
            tone="warn"
            title="New joins are blocked immediately"
            description="Online players receive warnings and are transferred before the server process stops."
          />
        </div>
      </form>
    </VantageModal>
  )
}

export function GracefulServerActionDialog(props: GracefulServerActionDialogProps) {
  return (
    <GracefulServerActionModal
      key={`${String(props.open)}:${props.initialAction}:${String(props.allowStop)}`}
      {...props}
    />
  )
}
