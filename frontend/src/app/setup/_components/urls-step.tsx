import { AlertTriangle } from 'lucide-react'
import { Field, InlineNotice } from '@/ui'
import type { SetupData } from '@/types/setup'
import { getSetupUrlWarnings } from '@/lib/setup-url-warnings'
import { SetupDocsLink } from './setup-docs'

interface UrlsStepProps {
  formData: Pick<SetupData, 'frontendUrl' | 'backendUrl'>
  updateFormData: (data: Partial<SetupData>) => void
}

export function UrlsStep({ formData, updateFormData }: UrlsStepProps) {
  const panelUrl = formData.backendUrl || formData.frontendUrl
  const warnings = getSetupUrlWarnings(panelUrl)

  const setPanelUrl = (value: string) => {
    updateFormData({ frontendUrl: value, backendUrl: value })
  }

  return (
    <div className="space-y-4">
      <div className="space-y-1.5">
        <h2 className="text-[1.125rem] font-medium leading-6 tracking-[-0.015em] text-[var(--ae-text-primary)]">
          Public panel URL
        </h2>
        <p className="text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">
          The origin this instance advertises to daemons, plugins, and generated links
        </p>
        <SetupDocsLink step="urls" />
      </div>

      <div className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-2.5 text-[0.75rem] leading-4 text-[var(--ae-text-secondary)]">
        <AlertTriangle
          size={15}
          strokeWidth={1.5}
          className="mt-0.5 shrink-0 text-[var(--ae-text-muted)]"
          aria-hidden="true"
        />
        <p>
          Use the hostname or IP where browsers and nodes reach this panel — localhost defaults
          only work when browsing from this machine
        </p>
      </div>

      {warnings.map((warning) => (
        <InlineNotice key={warning} tone="warn" title={warning} />
      ))}

      <Field
        id="panelUrl"
        label="Public panel URL"
        type="url"
        placeholder="https://panel.example.com"
        hint="Dashboard, /api, and /rpc share this origin"
        value={panelUrl}
        onChange={(e) => setPanelUrl(e.target.value)}
      />
    </div>
  )
}
