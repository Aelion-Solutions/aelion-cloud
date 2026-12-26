'use client'

import { Field, SwitchControl } from '@/ui'
import type { RemoteConfigTabProps } from './types'

export function SnapshotsTab({ config, onUpdate }: RemoteConfigTabProps) {
  return (
    <div className="space-y-3">
      <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3.5 py-3">
        <SwitchControl
          label="Auto Snapshot"
          description="Automatically capture local snapshots on schedule"
          checked={config.backups?.autoBackup ?? false}
          onCheckedChange={(v) => onUpdate('backups', 'autoBackup', v)}
        />
      </div>

      <Field
        id="backupInterval"
        label="Snapshot Interval (hours)"
        type="number"
        min={1}
        max={168}
        value={Math.round((config.backups?.interval ?? 86400000) / 3600000)}
        onChange={(e) =>
          onUpdate('backups', 'interval', Number.parseInt(e.target.value, 10) * 3600000)
        }
        disabled={!config.backups?.autoBackup}
      />

      <Field
        id="maxBackups"
        label="Max Snapshots to Keep"
        type="number"
        min={1}
        max={50}
        value={config.backups?.maxBackups ?? 5}
        onChange={(e) =>
          onUpdate('backups', 'maxBackups', Number.parseInt(e.target.value, 10))
        }
      />

      <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3.5 py-3">
        <SwitchControl
          label="Compress Snapshots"
          description="Use gzip compression to save space"
          checked={config.backups?.compress ?? true}
          onCheckedChange={(v) => onUpdate('backups', 'compress', v)}
        />
      </div>
    </div>
  )
}
