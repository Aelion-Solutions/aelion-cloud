'use client'

import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import type { RemoteConfigTabProps } from './types'

export function FeaturesTab({ config, onUpdate }: RemoteConfigTabProps) {
  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <div className="space-y-0.5">
          <Label>Metrics Collection</Label>
          <p className="text-xs text-muted-foreground">
            Collect detailed performance metrics
          </p>
        </div>
        <Switch
          checked={config.features?.metricsCollection ?? true}
          onCheckedChange={(v) => onUpdate('features', 'metricsCollection', v)}
        />
      </div>

      <div className="flex items-center justify-between">
        <div className="space-y-0.5">
          <Label>Auto Update</Label>
          <p className="text-xs text-muted-foreground">
            Automatically update daemon when new versions are available
          </p>
        </div>
        <Switch
          checked={config.features?.autoUpdate ?? false}
          onCheckedChange={(v) => onUpdate('features', 'autoUpdate', v)}
        />
      </div>

      <div className="flex items-center justify-between">
        <div className="space-y-0.5">
          <Label className="text-warning">Debug Mode</Label>
          <p className="text-xs text-muted-foreground">
            Enable verbose logging (impacts performance)
          </p>
        </div>
        <Switch
          checked={config.features?.debugMode ?? false}
          onCheckedChange={(v) => onUpdate('features', 'debugMode', v)}
        />
      </div>
    </div>
  )
}
