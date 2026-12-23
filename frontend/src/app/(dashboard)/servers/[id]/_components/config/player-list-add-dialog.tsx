'use client'

import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Switch } from '@/components/ui/switch'
import { toast } from 'sonner'
import type { PlayerListEntry, PlayerListKind } from '@/lib/server-config'

const TITLES: Record<PlayerListKind, string> = {
  ops: 'Operators',
  whitelist: 'Whitelist',
  'banned-players': 'Banned players',
}

function buildPlayerListEntry(
  kind: PlayerListKind,
  draftName: string,
  draftUuid: string,
  draftLevel: string,
  draftBypass: boolean,
  draftReason: string,
): PlayerListEntry | null {
  if (!draftName.trim() && !draftUuid.trim()) {
    toast.error('Name or UUID is required')
    return null
  }

  const entry: PlayerListEntry = {}
  if (draftName.trim()) entry.name = draftName.trim()
  if (draftUuid.trim()) entry.uuid = draftUuid.trim()

  if (kind === 'ops') {
    const level = Number.parseInt(draftLevel, 10)
    entry.level = Number.isFinite(level) ? level : 4
    entry.bypassesPlayerLimit = draftBypass
  }

  if (kind === 'banned-players') {
    entry.reason = draftReason.trim() || 'Banned via Aelion Cloud'
    entry.created = new Date().toISOString()
    entry.source = 'Aelion Cloud'
    entry.expires = null
  }

  return entry
}

interface PlayerListAddDialogProps {
  kind: PlayerListKind
  open: boolean
  onOpenChange: (open: boolean) => void
  onAdd: (entry: PlayerListEntry) => void
}

export function PlayerListAddDialog({
  kind,
  open,
  onOpenChange,
  onAdd,
}: PlayerListAddDialogProps) {
  const [draftName, setDraftName] = useState('')
  const [draftUuid, setDraftUuid] = useState('')
  const [draftLevel, setDraftLevel] = useState('4')
  const [draftBypass, setDraftBypass] = useState(false)
  const [draftReason, setDraftReason] = useState('')

  const resetDraft = () => {
    setDraftName('')
    setDraftUuid('')
    setDraftLevel('4')
    setDraftBypass(false)
    setDraftReason('')
  }

  const handleAdd = () => {
    const entry = buildPlayerListEntry(kind, draftName, draftUuid, draftLevel, draftBypass, draftReason)
    if (!entry) return
    onAdd(entry)
    onOpenChange(false)
    resetDraft()
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Add to {TITLES[kind].toLowerCase()}</DialogTitle>
        </DialogHeader>
        <div className="space-y-3 py-2">
          <div className="space-y-1.5">
            <Label htmlFor="player-name">Name</Label>
            <Input
              id="player-name"
              className="h-8"
              value={draftName}
              onChange={(e) => setDraftName(e.target.value)}
              placeholder="PlayerName"
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="player-uuid">UUID</Label>
            <Input
              id="player-uuid"
              value={draftUuid}
              onChange={(e) => setDraftUuid(e.target.value)}
              placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
              className="h-8 font-mono text-sm"
            />
          </div>
          {kind === 'ops' && (
            <>
              <div className="space-y-1.5">
                <Label htmlFor="op-level">Op level (1–4)</Label>
                <Input
                  id="op-level"
                  type="number"
                  min={1}
                  max={4}
                  className="h-8 w-24"
                  value={draftLevel}
                  onChange={(e) => setDraftLevel(e.target.value)}
                />
              </div>
              <div className="flex items-center justify-between gap-4 py-1">
                <Label htmlFor="op-bypass" className="cursor-pointer">
                  Bypass player limit
                </Label>
                <Switch id="op-bypass" checked={draftBypass} onCheckedChange={setDraftBypass} />
              </div>
            </>
          )}
          {kind === 'banned-players' && (
            <div className="space-y-1.5">
              <Label htmlFor="ban-reason">Reason</Label>
              <Input
                id="ban-reason"
                className="h-8"
                value={draftReason}
                onChange={(e) => setDraftReason(e.target.value)}
                placeholder="Banned via Aelion Cloud"
              />
            </div>
          )}
        </div>
        <DialogFooter>
          <Button type="button" variant="outline" size="sm" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button type="button" size="sm" onClick={handleAdd}>
            Add
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}