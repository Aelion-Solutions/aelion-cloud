'use client'

import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Slider } from '@/components/ui/slider'
import { Input } from '@/components/ui/input'
import { Separator } from '@/components/ui/separator'
import { Cpu, Database, HardDrive, AlertCircle } from 'lucide-react'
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
    <div className="space-y-3">
      <div className="space-y-3">
        <h4 className="text-sm font-medium flex items-center gap-2">
          <AlertCircle className="h-4 w-4 text-warning" />
          Warning Thresholds
        </h4>
        <p className="text-xs text-muted-foreground">
          Alerts will trigger when resource usage exceeds these percentages.
        </p>

        <div className="grid gap-6">
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <Label className="flex items-center gap-2">
                <Cpu className="h-4 w-4" />
                CPU Warning
              </Label>
              <span className="text-sm font-medium">
                {cpuWarning}%
              </span>
            </div>
            <Slider
              value={[cpuWarning]}
              onValueChange={([v]: number[]) => onUpdate('resources', 'cpuWarningThreshold', v)}
              min={50}
              max={99}
              step={1}
            />
          </div>

          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <Label className="flex items-center gap-2">
                <Database className="h-4 w-4" />
                Memory Warning
              </Label>
              <span className="text-sm font-medium">
                {memoryWarning}%
              </span>
            </div>
            <Slider
              value={[memoryWarning]}
              onValueChange={([v]: number[]) => onUpdate('resources', 'memoryWarningThreshold', v)}
              min={50}
              max={99}
              step={1}
            />
          </div>

          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <Label className="flex items-center gap-2">
                <HardDrive className="h-4 w-4" />
                Disk Warning
              </Label>
              <span className="text-sm font-medium">
                {diskWarning}%
              </span>
            </div>
            <Slider
              value={[diskWarning]}
              onValueChange={([v]: number[]) => onUpdate('resources', 'diskWarningThreshold', v)}
              min={50}
              max={99}
              step={1}
            />
          </div>
        </div>
      </div>

      <Separator />

      <div className="space-y-3">
        <h4 className="text-sm font-medium">Java Configuration</h4>
        
        <div className="flex items-center justify-between">
          <div className="space-y-0.5">
            <Label>Auto-detect Java</Label>
            <p className="text-xs text-muted-foreground">
              Automatically find Java installations
            </p>
          </div>
          <Switch
            checked={config.java?.autoDetect ?? true}
            onCheckedChange={(v) => onUpdate('java', 'autoDetect', v)}
          />
        </div>

        <div className="space-y-2">
          <Label htmlFor="preferredJava">Preferred Java Version</Label>
          <Input
            id="preferredJava"
            type="number"
            min={8}
            max={25}
            placeholder="17"
            value={config.java?.preferredVersion ?? ''}
            onChange={(e) => onUpdate('java', 'preferredVersion', e.target.value ? Number.parseInt(e.target.value) : undefined)}
          />
          <p className="text-xs text-muted-foreground">
            Leave empty to use any available version
          </p>
        </div>
      </div>
    </div>
  )
}
