'use client'

import type { ReactNode } from 'react'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import type { VelocityImportantValues } from '@/lib/server-config'

const VELOCITY_FORWARDING = ['none', 'legacy', 'modern', 'bungeeguard'] as const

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

interface VelocityConfigFormProps {
  draft: VelocityImportantValues
  onChange: (draft: VelocityImportantValues) => void
}

export function VelocityConfigForm({ draft, onChange }: VelocityConfigFormProps) {
  const setField = <K extends keyof VelocityImportantValues>(key: K, value: VelocityImportantValues[K]) => {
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
        <FieldRow label="Bind" hint="Host:port the proxy listens on">
          <Input
            className="h-8 w-44"
            value={draft.bind}
            onChange={(e) => setField('bind', e.target.value)}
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
        <FieldRow label="Show max players">
          <Input
            className="h-8 w-24"
            type="number"
            value={draft['show-max-players']}
            onChange={(e) => setField('show-max-players', e.target.value)}
          />
        </FieldRow>
        <FieldRow label="Player info forwarding">
          <Select
            value={draft['player-info-forwarding-mode'] || 'modern'}
            onValueChange={(v) => setField('player-info-forwarding-mode', v)}
          >
            <SelectTrigger className="h-8 w-40">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {VELOCITY_FORWARDING.map((mode) => (
                <SelectItem key={mode} value={mode}>
                  {mode}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </FieldRow>
        <SwitchRow
          id="vel-online"
          label="Online mode"
          hint="Proxy authenticates players"
          checked={draft['online-mode'] !== 'false'}
          onCheckedChange={(checked) => setField('online-mode', checked ? 'true' : 'false')}
        />
      </div>
    </div>
  )
}
