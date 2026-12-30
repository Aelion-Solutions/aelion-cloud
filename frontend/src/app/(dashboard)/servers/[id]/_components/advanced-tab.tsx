'use client'

import Link from 'next/link'
import { ActionButton, Field, SwitchControl } from '@/ui'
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
            description="Advanced settings are managed by the group configuration"
            action={
              groupId ? (
                <ActionButton
                  variant="secondary"
                  size="sm"
                  leadingIcon={<Layers size={14} strokeWidth={1.5} />}
                  asChild
                >
                  <Link href={`/servers?groupId=${groupId}`}>Go to Group Settings</Link>
                </ActionButton>
              ) : undefined
            }
          />
        </TabBody>
      ) : (
        <form onSubmit={onSubmit}>
          <TabBody className="space-y-5">
            <section className="space-y-3">
              <TabSectionTitle>Runtime</TabSectionTitle>
              <Field
                id="advanced-jvmArgs"
                label="JVM Args"
                hint="Separate arguments with spaces"
                className="font-mono text-[0.8125rem]"
                value={settings.jvmArgs}
                onChange={(e) =>
                  onSettingsChange((prev) => ({ ...prev, jvmArgs: e.target.value }))
                }
                placeholder="-Xms512M -XX:+UseG1GC"
              />
            </section>

            <section className="space-y-3">
              <TabSectionTitle>Lifecycle</TabSectionTitle>
              <SwitchControl
                id="advanced-autoStart"
                label="Start after provision"
                description="Start when provisioning finishes"
                checked={settings.autoStart}
                onCheckedChange={(checked) =>
                  onSettingsChange((prev) => ({ ...prev, autoStart: checked }))
                }
              />
              <SwitchControl
                id="advanced-autoStartOnBoot"
                label="Auto-start on daemon boot"
                description="Start when the node restarts, even if stopped before"
                checked={settings.autoStartOnBoot}
                onCheckedChange={(checked) =>
                  onSettingsChange((prev) => ({ ...prev, autoStartOnBoot: checked }))
                }
              />
              <SwitchControl
                id="advanced-restartOnCrash"
                label="Restart on crash"
                description="Automatically restart if the process crashes"
                checked={settings.restartOnCrash}
                onCheckedChange={(checked) =>
                  onSettingsChange((prev) => ({ ...prev, restartOnCrash: checked }))
                }
              />
            </section>
          </TabBody>

          <TabFooter className="justify-end">
            <ActionButton type="submit" variant="primary" size="sm" disabled={isSaving}>
              {isSaving ? 'Saving…' : 'Save Changes'}
            </ActionButton>
          </TabFooter>
        </form>
      )}
    </TabShell>
  )
}
