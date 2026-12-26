'use client'

import { SwitchControl } from '@/ui'
import type { RemoteConfigTabProps } from './types'

export function FeaturesTab({ config, onUpdate }: RemoteConfigTabProps) {
  return (
    <div className="space-y-3">
      <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3.5 py-3">
        <SwitchControl
          label="Metrics Collection"
          description="Collect detailed performance metrics"
          checked={config.features?.metricsCollection ?? true}
          onCheckedChange={(v) => onUpdate('features', 'metricsCollection', v)}
        />
      </div>

      <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3.5 py-3">
        <SwitchControl
          label="Auto Update"
          description="Automatically update daemon when new versions are available"
          checked={config.features?.autoUpdate ?? false}
          onCheckedChange={(v) => onUpdate('features', 'autoUpdate', v)}
        />
      </div>

      <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-status-warn)] bg-[var(--ae-status-warn-soft)] px-3.5 py-3">
        <SwitchControl
          label="Debug Mode"
          description="Enable verbose logging (impacts performance)"
          checked={config.features?.debugMode ?? false}
          onCheckedChange={(v) => onUpdate('features', 'debugMode', v)}
        />
      </div>
    </div>
  )
}
