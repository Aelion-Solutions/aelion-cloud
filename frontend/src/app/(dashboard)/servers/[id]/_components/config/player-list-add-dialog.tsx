'use client'

import { useState } from 'react'
import { ActionButton, Field, SwitchControl, VantageModal } from '@/ui'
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
    const entry = buildPlayerListEntry(
      kind,
      draftName,
      draftUuid,
      draftLevel,
      draftBypass,
      draftReason,
    )
    if (!entry) return
    onAdd(entry)
    onOpenChange(false)
    resetDraft()
  }

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="sm"
      title={`Add to ${TITLES[kind].toLowerCase()}`}
      footer={
        <>
          <ActionButton
            type="button"
            variant="secondary"
            size="sm"
            onClick={() => onOpenChange(false)}
          >
            Cancel
          </ActionButton>
          <ActionButton type="button" variant="primary" size="sm" onClick={handleAdd}>
            Add
          </ActionButton>
        </>
      }
    >
      <div className="space-y-3">
        <Field
          id="player-name"
          label="Name"
          value={draftName}
          onChange={(e) => setDraftName(e.target.value)}
          placeholder="PlayerName"
        />
        <Field
          id="player-uuid"
          label="UUID"
          value={draftUuid}
          onChange={(e) => setDraftUuid(e.target.value)}
          placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
          className="font-mono text-[0.8125rem]"
        />
        {kind === 'ops' && (
          <>
            <Field
              id="op-level"
              label="Op level (1–4)"
              type="number"
              min={1}
              max={4}
              wrapperClassName="w-28"
              value={draftLevel}
              onChange={(e) => setDraftLevel(e.target.value)}
            />
            <SwitchControl
              id="op-bypass"
              label="Bypass player limit"
              checked={draftBypass}
              onCheckedChange={setDraftBypass}
            />
          </>
        )}
        {kind === 'banned-players' && (
          <Field
            id="ban-reason"
            label="Reason"
            value={draftReason}
            onChange={(e) => setDraftReason(e.target.value)}
            placeholder="Banned via Aelion Cloud"
          />
        )}
      </div>
    </VantageModal>
  )
}
