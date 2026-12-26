'use client'

import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Loader2, Megaphone } from 'lucide-react'
import { toast } from 'sonner'
import { api, getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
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
import type { BroadcastType, ServerBroadcastPayload } from '@/types/api-responses'

interface ServerBroadcastDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  serverId: string
  serverName?: string
}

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
      toast.error(getApiErrorMessage(error, 'Failed to send broadcast'))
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
    <>
      <DialogHeader className="shrink-0">
        <DialogTitle className="flex items-center gap-2">
          <Megaphone className="h-4 w-4 text-primary" />
          Broadcast Message
        </DialogTitle>
        <DialogDescription>
          Send an announcement to all online players on{' '}
          <span className="font-medium text-foreground">{serverName || 'this server'}</span>.
        </DialogDescription>
      </DialogHeader>

      <form onSubmit={handleSubmit} className="flex min-h-0 flex-1 flex-col overflow-hidden">
        <div className="flex-1 space-y-4 overflow-y-auto py-3 pr-1">
          <div className="grid gap-1.5">
            <Label htmlFor="broadcast-type">Display Type</Label>
            <Select value={type} onValueChange={(v) => setType(v as BroadcastType)}>
              <SelectTrigger id="broadcast-type" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="chat">Chat Message</SelectItem>
                <SelectItem value="title">Screen Title</SelectItem>
                <SelectItem value="actionbar">Action Bar</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div className="grid gap-1.5">
            <Label htmlFor="broadcast-message">
              {type === 'title' ? 'Title' : 'Message'}
            </Label>
            <Textarea
              id="broadcast-message"
              value={message}
              onChange={(e) => setMessage(e.target.value)}
              placeholder={
                type === 'title'
                  ? 'Server Restarting Soon'
                  : 'Scheduled maintenance begins in 5 minutes.'
              }
              rows={3}
              required
            />
          </div>

          {type === 'title' && (
            <div className="grid gap-1.5">
              <Label htmlFor="broadcast-subtitle">Subtitle (Optional)</Label>
              <Input
                id="broadcast-subtitle"
                value={subtitle}
                onChange={(e) => setSubtitle(e.target.value)}
                placeholder="Please move to a safe area…"
              />
            </div>
          )}
        </div>

        <DialogFooter className="shrink-0">
          <Button type="button" variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={!canSubmit}>
            {broadcastMutation.isPending ? (
              <>
                <Loader2 className="mr-1.5 h-4 w-4 animate-spin" />
                Sending…
              </>
            ) : (
              <>
                <Megaphone className="mr-1.5 h-4 w-4" />
                Send Broadcast
              </>
            )}
          </Button>
        </DialogFooter>
      </form>
    </>
  )
}

export function ServerBroadcastDialog({
  open,
  onOpenChange,
  serverId,
  serverName,
}: ServerBroadcastDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[90vh] flex-col overflow-hidden sm:max-w-[480px]">
        {open && (
          <ServerBroadcastForm
            key={serverId}
            serverId={serverId}
            serverName={serverName}
            onClose={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}
