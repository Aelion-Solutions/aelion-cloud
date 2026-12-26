'use client'

import { Divider, Field, ResourceSlider, SwitchControl } from '@/ui'
import { AlertCircle } from 'lucide-react'
import type { NodeRemoteConfig } from '@aelion/shared'

interface ResourcesTabProps {
  config: NodeRemoteConfig
  onUpdate: <K extends keyof NodeRemoteConfig>(
    section: K,
    field: keyof NonNullable<NodeRemoteConfig[K]>,
    value: unknown
  ) => void
}

function finiteOr(value: number | undefined, fallback: number): number {
  return typeof value === 'number' && Number.isFinite(value) ? value : fallback
}

export function ResourcesTab({ config, onUpdate }: ResourcesTabProps) {
  const cpuWarning = finiteOr(config.resources?.cpuWarningThreshold, 80)
  const memoryWarning = finiteOr(config.resources?.memoryWarningThreshold, 85)
  const diskWarning = finiteOr(config.resources?.diskWarningThreshold, 90)

  return (
    <div className="space-y-4">
      <section className="space-y-3">
        <div>
          <h4 className="flex items-center gap-2 text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
            <AlertCircle
              size={16}
              strokeWidth={1.5}
              className="text-[var(--ae-status-warn)]"
              aria-hidden="true"
            />
            Warning Thresholds
          </h4>
          <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
            Alerts trigger when resource usage exceeds these percentages
          </p>
        </div>

        <div className="space-y-4 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4">
          <ResourceSlider
            label="CPU Warning"
            value={cpuWarning}
            onChange={(v) => onUpdate('resources', 'cpuWarningThreshold', v)}
            min={50}
            max={99}
            step={1}
            unit="%"
            showBounds={false}
          />

          <Divider />

          <ResourceSlider
            label="Memory Warning"
            value={memoryWarning}
            onChange={(v) => onUpdate('resources', 'memoryWarningThreshold', v)}
            min={50}
            max={99}
            step={1}
            unit="%"
            showBounds={false}
          />

          <Divider />

          <ResourceSlider
            label="Disk Warning"
            value={diskWarning}
            onChange={(v) => onUpdate('resources', 'diskWarningThreshold', v)}
            min={50}
            max={99}
            step={1}
            unit="%"
            showBounds={false}
          />
        </div>
      </section>

      <Divider />

      <section className="space-y-3">
        <h4 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
          Java Configuration
        </h4>

        <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3.5 py-3">
          <SwitchControl
            label="Auto-detect Java"
            description="Automatically find Java installations"
            checked={config.java?.autoDetect ?? true}
            onCheckedChange={(v) => onUpdate('java', 'autoDetect', v)}
          />
        </div>

        <Field
          id="preferredJava"
          label="Preferred Java Version"
          hint="Leave empty to use any available version"
          type="number"
          min={8}
          max={25}
          placeholder="17"
          value={config.java?.preferredVersion ?? ''}
          onChange={(e) =>
            onUpdate(
              'java',
              'preferredVersion',
              e.target.value ? Number.parseInt(e.target.value, 10) : undefined,
            )
          }
        />
      </section>
    </div>
  )
}
