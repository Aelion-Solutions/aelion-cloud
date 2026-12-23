'use client'

import Link from 'next/link'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Layers, Lock } from 'lucide-react'
import { TabBody, TabEmpty, TabFooter, TabSectionTitle, TabShell } from './tab-shell'

export interface AdvancedSettingsForm {
  autoStart: boolean
  autoStartOnBoot: boolean
  restartOnCrash: boolean
  jvmArgs: string
}

interface AdvancedTabProps {
  isGroupManaged: boolean
  groupId?: string | null
  settings: AdvancedSettingsForm
  onSettingsChange: (updater: (prev: AdvancedSettingsForm) => AdvancedSettingsForm) => void
  onSubmit: (e: React.FormEvent) => void
  isSaving: boolean
}

export function AdvancedTab({
  isGroupManaged,
  groupId,
  settings,
  onSettingsChange,
  onSubmit,
  isSaving,
}: AdvancedTabProps) {
  return (
    <TabShell>
      {isGroupManaged ? (
        <TabBody>
          <TabEmpty
            icon={Lock}
            title="Managed by group"
            description="Advanced settings are managed by the group configuration."
          />
          {groupId && (
            <div className="flex justify-center pb-2">
              <Link href={`/servers?groupId=${groupId}`}>
                <Button variant="outline" size="sm">
                  <Layers className="h-3.5 w-3.5 mr-1.5" />
                  Go to Group Settings
                </Button>
              </Link>
            </div>
          )}
        </TabBody>
      ) : (
        <form onSubmit={onSubmit}>
          <TabBody className="space-y-5">
            <section className="space-y-3">
              <TabSectionTitle>Runtime</TabSectionTitle>
              <div className="space-y-1.5">
                <Label htmlFor="advanced-jvmArgs" className="text-sm font-medium">
                  JVM Args
                </Label>
                <Input
                  id="advanced-jvmArgs"
                  className="h-8 font-mono text-sm"
                  value={settings.jvmArgs}
                  onChange={(e) =>
                    onSettingsChange((prev) => ({ ...prev, jvmArgs: e.target.value }))
                  }
                  placeholder="-Xms512M -XX:+UseG1GC"
                />
                <p className="text-xs text-muted-foreground">Separate arguments with spaces.</p>
              </div>
            </section>

            <section className="space-y-2">
              <TabSectionTitle>Lifecycle</TabSectionTitle>
              <SwitchSetting
                id="advanced-autoStart"
                label="Start after provision"
                hint="Start when provisioning finishes"
                checked={settings.autoStart}
                onCheckedChange={(checked) =>
                  onSettingsChange((prev) => ({ ...prev, autoStart: checked }))
                }
              />
              <SwitchSetting
                id="advanced-autoStartOnBoot"
                label="Auto-start on daemon boot"
                hint="Start when the daemon reconnects if stopped"
                checked={settings.autoStartOnBoot}
                onCheckedChange={(checked) =>
                  onSettingsChange((prev) => ({ ...prev, autoStartOnBoot: checked }))
                }
              />
              <SwitchSetting
                id="advanced-restartOnCrash"
                label="Restart on crash"
                hint="Automatically restart if the process crashes"
                checked={settings.restartOnCrash}
                onCheckedChange={(checked) =>
                  onSettingsChange((prev) => ({ ...prev, restartOnCrash: checked }))
                }
              />
            </section>
          </TabBody>

          <TabFooter className="justify-end">
            <Button type="submit" size="sm" disabled={isSaving}>
              {isSaving ? 'Saving…' : 'Save Changes'}
            </Button>
          </TabFooter>
        </form>
      )}
    </TabShell>
  )
}

function SwitchSetting({
  id,
  label,
  hint,
  checked,
  onCheckedChange,
}: {
  id: string
  label: string
  hint: string
  checked: boolean
  onCheckedChange: (checked: boolean) => void
}) {
  return (
    <div className="flex items-center justify-between gap-4 py-1.5">
      <div className="min-w-0">
        <Label htmlFor={id} className="cursor-pointer text-sm font-medium">
          {label}
        </Label>
        <p className="text-xs text-muted-foreground">{hint}</p>
      </div>
      <Switch id={id} checked={checked} onCheckedChange={onCheckedChange} />
    </div>
  )
}
