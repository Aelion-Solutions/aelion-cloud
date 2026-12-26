import { Field, TextAreaField } from '@/ui'
import type { SetupData } from '@/types/setup'
import { SetupDocsLink } from './setup-docs'

interface BrandingStepProps {
  formData: Pick<SetupData, 'siteName' | 'siteDescription'>
  updateFormData: (data: Partial<SetupData>) => void
}

export function BrandingStep({ formData, updateFormData }: BrandingStepProps) {
  return (
    <div className="space-y-4">
      <div className="space-y-1.5">
        <h2 className="text-[1.125rem] font-medium leading-6 tracking-[-0.015em] text-[var(--ae-text-primary)]">
          Branding
        </h2>
        <p className="text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">
          Name this panel instance as it appears in the UI and browser tab
        </p>
        <SetupDocsLink step="branding" />
      </div>

      <div className="space-y-3.5">
        <Field
          id="siteName"
          label="Site name"
          placeholder="My Server Panel"
          hint="Header and browser title"
          value={formData.siteName}
          onChange={(e) => updateFormData({ siteName: e.target.value })}
        />

        <TextAreaField
          id="siteDescription"
          label="Description"
          placeholder="Minecraft server management"
          hint="Short label for this deployment"
          rows={3}
          value={formData.siteDescription}
          onChange={(e) => updateFormData({ siteDescription: e.target.value })}
          className="resize-none"
        />
      </div>
    </div>
  )
}
