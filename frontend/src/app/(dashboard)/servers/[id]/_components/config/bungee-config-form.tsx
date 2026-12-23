'use client'

import type { ReactNode } from 'react'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import type { BungeeImportantValues } from '@/lib/server-config'

function FieldRow({
  label,
  hint,
  children,
}: {
  label: string
  hint?: string
  children: ReactNode
}) {
  return (
    <div className="flex flex-col gap-1.5 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
      <div className="min-w-0 sm:max-w-[14rem]">
        <Label className="text-sm font-medium">{label}</Label>
        {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
      </div>
      <div className="shrink-0">{children}</div>
    </div>
  )
}

function SwitchRow({
  id,
  label,
  hint,
  checked,
  onCheckedChange,
}: {
  id: string
  label: string
  hint?: string
  checked: boolean
  onCheckedChange: (checked: boolean) => void
}) {
  return (
    <div className="flex items-center justify-between gap-4 py-1.5">
      <div className="min-w-0">
        <Label htmlFor={id} className="cursor-pointer text-sm font-medium">
          {label}
        </Label>
        {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
      </div>
      <Switch id={id} checked={checked} onCheckedChange={onCheckedChange} />
    </div>
  )
}

interface BungeeConfigFormProps {
  draft: BungeeImportantValues
  onChange: (draft: BungeeImportantValues) => void
}

export function BungeeConfigForm({ draft, onChange }: BungeeConfigFormProps) {
  const setField = <K extends keyof BungeeImportantValues>(key: K, value: BungeeImportantValues[K]) => {
    onChange({ ...draft, [key]: value })
  }

  return (
    <div className="space-y-3">
      <div className="border-b border-border/60 pb-1.5">
        <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
          Listener
        </h3>
      </div>
      <div className="space-y-2.5">
        <FieldRow label="Listener host">
          <Input
            className="h-8 w-44"
            value={draft.host}
            onChange={(e) => setField('host', e.target.value)}
            placeholder="0.0.0.0:25565"
          />
        </FieldRow>
        <FieldRow label="MOTD">
          <Input
            className="h-8 w-full max-w-xl"
            value={draft.motd}
            onChange={(e) => setField('motd', e.target.value)}
          />
        </FieldRow>
        <FieldRow label="Max players">
          <Input
            className="h-8 w-24"
            type="number"
            value={draft.max_players}
            onChange={(e) => setField('max_players', e.target.value)}
          />
        </FieldRow>
        <SwitchRow
          id="bungee-online"
          label="Online mode"
          checked={draft.online_mode !== 'false'}
          onCheckedChange={(checked) => setField('online_mode', checked ? 'true' : 'false')}
        />
        <SwitchRow
          id="bungee-forward"
          label="IP forwarding"
          checked={draft.ip_forward === 'true'}
          onCheckedChange={(checked) => setField('ip_forward', checked ? 'true' : 'false')}
        />
      </div>
    </div>
  )
}
