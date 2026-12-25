'use client'

import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Input } from '@/components/ui/input'
import type { RemoteConfigTabProps } from './types'

export function SnapshotsTab({ config, onUpdate }: RemoteConfigTabProps) {
  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <div className="space-y-0.5">
          <Label>Auto Snapshot</Label>
          <p className="text-xs text-muted-foreground">
            Automatically capture local snapshots on schedule
          </p>
        </div>
        <Switch
          checked={config.backups?.autoBackup ?? false}
          onCheckedChange={(v) => onUpdate('backups', 'autoBackup', v)}
        />
      </div>

      <div className="space-y-2">
        <Label htmlFor="backupInterval">Snapshot Interval (hours)</Label>
        <Input
          id="backupInterval"
          type="number"
          min={1}
          max={168}
          value={Math.round((config.backups?.interval ?? 86400000) / 3600000)}
          onChange={(e) => onUpdate('backups', 'interval', Number.parseInt(e.target.value) * 3600000)}
          disabled={!config.backups?.autoBackup}
        />
      </div>

      <div className="space-y-2">
        <Label htmlFor="maxBackups">Max Snapshots to Keep</Label>
        <Input
          id="maxBackups"
          type="number"
          min={1}
          max={50}
          value={config.backups?.maxBackups ?? 5}
          onChange={(e) => onUpdate('backups', 'maxBackups', Number.parseInt(e.target.value))}
        />
      </div>

      <div className="flex items-center justify-between">
        <div className="space-y-0.5">
          <Label>Compress Snapshots</Label>
          <p className="text-xs text-muted-foreground">
            Use gzip compression to save space
          </p>
        </div>
        <Switch
          checked={config.backups?.compress ?? true}
          onCheckedChange={(v) => onUpdate('backups', 'compress', v)}
        />
      </div>
    </div>
  )
}
