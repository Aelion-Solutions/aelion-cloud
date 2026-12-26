'use client'

import type { ReactNode } from 'react'
import { Field, SwitchControl } from '@/ui'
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
        <span className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">{label}</span>
        {hint && <p className="text-[0.75rem] text-[var(--ae-text-muted)]">{hint}</p>}
      </div>
      <div className="shrink-0">{children}</div>
    </div>
  )
}

interface BungeeConfigFormProps {
  draft: BungeeImportantValues
  onChange: (draft: BungeeImportantValues) => void
}

export function BungeeConfigForm({ draft, onChange }: BungeeConfigFormProps) {
  const setField = <K extends keyof BungeeImportantValues>(
    key: K,
    value: BungeeImportantValues[K],
  ) => {
    onChange({ ...draft, [key]: value })
  }

  return (
    <div className="space-y-3">
      <div className="border-b border-[var(--ae-border-subtle)] pb-1.5">
        <h3 className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">Listener</h3>
      </div>
      <div className="space-y-2.5">
        <FieldRow label="Listener host">
          <Field
            aria-label="Listener host"
            wrapperClassName="w-44"
            className="h-8 font-mono text-[0.8125rem]"
            value={draft.host}
            onChange={(e) => setField('host', e.target.value)}
            placeholder="0.0.0.0:25565"
          />
        </FieldRow>
        <FieldRow label="MOTD">
          <Field
            aria-label="MOTD"
            wrapperClassName="w-full max-w-xl"
            className="h-8 text-[0.8125rem]"
            value={draft.motd}
            onChange={(e) => setField('motd', e.target.value)}
          />
        </FieldRow>
        <FieldRow label="Max players">
          <Field
            aria-label="Max players"
            wrapperClassName="w-24"
            className="h-8 text-[0.8125rem]"
            type="number"
            value={draft.max_players}
            onChange={(e) => setField('max_players', e.target.value)}
          />
        </FieldRow>
        <SwitchControl
          id="bungee-online"
          label="Online mode"
          checked={draft.online_mode !== 'false'}
          onCheckedChange={(checked) => setField('online_mode', checked ? 'true' : 'false')}
        />
        <SwitchControl
          id="bungee-forward"
          label="IP forwarding"
          checked={draft.ip_forward === 'true'}
          onCheckedChange={(checked) => setField('ip_forward', checked ? 'true' : 'false')}
        />
      </div>
    </div>
  )
}
