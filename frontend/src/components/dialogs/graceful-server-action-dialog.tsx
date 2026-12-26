'use client'

import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Loader2, ShieldAlert } from 'lucide-react'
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { api } from '@/lib/api'
import type { GracefulActionPayload } from '@/types/api-responses'

const COUNTDOWN_PRESETS = [15, 30, 60] as const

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

function GracefulServerActionForm({
  serverName,
  initialAction,
  allowStop,
  loading,
  onCancel,
  onConfirm,
}: {
  serverName: string
  initialAction: 'stop' | 'restart'
  allowStop: boolean
  loading: boolean
  onCancel: () => void
  onConfirm: (action: 'stop' | 'restart', payload: GracefulActionPayload) => void
}) {
  const [action, setAction] = useState<'stop' | 'restart'>(allowStop ? initialAction : 'restart')
  const [countdownSeconds, setCountdownSeconds] = useState('30')
  const [transferGroupId, setTransferGroupId] = useState('__default__')
  const [message, setMessage] = useState('')

  const groupsQuery = useQuery({
    queryKey: ['groups', 'graceful-drain-targets'],
    retry: false,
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

  return (
    <>
      <DialogHeader className="shrink-0">
        <DialogTitle>Graceful {action === 'stop' ? 'Stop' : 'Restart'} (Drain)</DialogTitle>
        <DialogDescription>
          Mark <span className="font-medium text-foreground">{serverName}</span> unjoinable in
          Aero, broadcast countdown warnings, and evacuate online players before executing.
        </DialogDescription>
      </DialogHeader>

      <form onSubmit={handleSubmit} className="flex min-h-0 flex-1 flex-col overflow-hidden">
        <div className="flex-1 space-y-4 overflow-y-auto py-3 pr-2">
          {allowStop && (
            <div className="grid gap-1.5">
              <Label htmlFor="graceful-action-type">Action</Label>
              <Select
                value={action}
                onValueChange={(value) => setAction(value as 'stop' | 'restart')}
              >
                <SelectTrigger id="graceful-action-type" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="restart">Graceful Restart (Drain &amp; Restart)</SelectItem>
                  <SelectItem value="stop">Graceful Stop (Drain &amp; Stop)</SelectItem>
                </SelectContent>
              </Select>
            </div>
          )}

          <div className="space-y-2">
            <div className="grid gap-1.5">
              <Label htmlFor="graceful-countdown">Countdown (seconds)</Label>
              <Input
                id="graceful-countdown"
                type="number"
                min={0}
                max={600}
                value={countdownSeconds}
                onChange={(e) => setCountdownSeconds(e.target.value)}
              />
            </div>
            <div className="flex items-center gap-1.5">
              {COUNTDOWN_PRESETS.map((preset) => (
                <Button
                  key={preset}
                  type="button"
                  variant={Number(countdownSeconds) === preset ? 'secondary' : 'outline'}
                  size="sm"
                  className="h-6 px-2 text-xs"
                  onClick={() => setCountdownSeconds(String(preset))}
                >
                  {preset}s
                </Button>
              ))}
            </div>
          </div>

          <div className="grid gap-1.5">
            <Label htmlFor="graceful-transfer-group">Transfer Players To (Optional)</Label>
            <Select value={transferGroupId} onValueChange={setTransferGroupId}>
              <SelectTrigger id="graceful-transfer-group" className="w-full">
                <SelectValue placeholder="Default fallback lobby" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="__default__">Default fallback lobby</SelectItem>
                {groups.map((grp) => (
                  <SelectItem key={grp.id} value={grp.id}>
                    {grp.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          <div className="grid gap-1.5">
            <Label htmlFor="graceful-broadcast-message">Broadcast Message (Optional)</Label>
            <Input
              id="graceful-broadcast-message"
              value={message}
              placeholder="Server is restarting for maintenance..."
              onChange={(e) => setMessage(e.target.value)}
            />
          </div>

          <div className="flex items-start gap-2 rounded-md border bg-muted/20 p-2.5 text-xs text-muted-foreground">
            <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0 text-amber-600 dark:text-amber-300" />
            <span>
              New joins are blocked immediately. Online players receive warnings and are
              transferred before the server process stops.
            </span>
          </div>
        </div>

        <DialogFooter className="shrink-0 border-t pt-3">
          <Button type="button" variant="outline" onClick={onCancel}>
            Cancel
          </Button>
          <Button type="submit" disabled={loading}>
            {loading ? (
              <>
                <Loader2 className="mr-1.5 h-4 w-4 animate-spin" />
                Draining...
              </>
            ) : action === 'stop' ? (
              'Start Graceful Stop'
            ) : (
              'Start Graceful Restart'
            )}
          </Button>
        </DialogFooter>
      </form>
    </>
  )
}

export function GracefulServerActionDialog({
  open,
  onOpenChange,
  serverName,
  initialAction,
  allowStop,
  loading,
  onConfirm,
}: GracefulServerActionDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[90vh] flex-col overflow-hidden sm:max-w-[500px]">
        {open && (
          <GracefulServerActionForm
            key={`${initialAction}:${String(allowStop)}`}
            serverName={serverName}
            initialAction={initialAction}
            allowStop={allowStop}
            loading={loading}
            onCancel={() => onOpenChange(false)}
            onConfirm={onConfirm}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}
