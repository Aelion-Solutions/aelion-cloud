'use client'

import type { ReactNode } from 'react'
import { Field, SelectField, SwitchControl } from '@/ui'
import type { VelocityImportantValues } from '@/lib/server-config'

const VELOCITY_FORWARDING_OPTIONS = [
  { value: 'none', label: 'none' },
  { value: 'legacy', label: 'legacy' },
  { value: 'modern', label: 'modern' },
  { value: 'bungeeguard', label: 'bungeeguard' },
] as const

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

interface VelocityConfigFormProps {
  draft: VelocityImportantValues
  onChange: (draft: VelocityImportantValues) => void
}

export function VelocityConfigForm({ draft, onChange }: VelocityConfigFormProps) {
  const setField = <K extends keyof VelocityImportantValues>(
    key: K,
    value: VelocityImportantValues[K],
  ) => {
    onChange({ ...draft, [key]: value })
  }

  return (
    <div className="space-y-3">
      <div className="border-b border-[var(--ae-border-subtle)] pb-1.5">
        <h3 className="text-[0.8125rem] font-medium text-[var(--ae-text-secondary)]">Listener</h3>
      </div>
      <div className="space-y-2.5">
        <FieldRow label="Bind" hint="Host:port the proxy listens on">
          <Field
            aria-label="Bind"
            wrapperClassName="w-44"
            className="h-8 font-mono text-[0.8125rem]"
            value={draft.bind}
            onChange={(e) => setField('bind', e.target.value)}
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
        <FieldRow label="Show max players">
          <Field
            aria-label="Show max players"
            wrapperClassName="w-24"
            className="h-8 text-[0.8125rem]"
            type="number"
            value={draft['show-max-players']}
            onChange={(e) => setField('show-max-players', e.target.value)}
          />
        </FieldRow>
        <FieldRow label="Player info forwarding">
          <SelectField
            aria-label="Player info forwarding"
            value={draft['player-info-forwarding-mode'] || 'modern'}
            onValueChange={(v) => setField('player-info-forwarding-mode', v)}
            options={VELOCITY_FORWARDING_OPTIONS}
            className="w-40"
            triggerClassName="h-8 text-[0.8125rem]"
          />
        </FieldRow>
        <SwitchControl
          id="vel-online"
          label="Online mode"
          description="Proxy authenticates players"
          checked={draft['online-mode'] !== 'false'}
          onCheckedChange={(checked) => setField('online-mode', checked ? 'true' : 'false')}
        />
      </div>
    </div>
  )
}
