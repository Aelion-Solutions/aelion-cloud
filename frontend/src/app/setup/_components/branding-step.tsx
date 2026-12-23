import type { SetupData } from '@/types/setup'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { SetupDocsLink } from './setup-docs'

interface BrandingStepProps {
  formData: Pick<SetupData, 'siteName' | 'siteDescription'>
  updateFormData: (data: Partial<SetupData>) => void
}

export function BrandingStep({ formData, updateFormData }: BrandingStepProps) {
  return (
    <div className="space-y-4">
      <div className="space-y-1">
        <h2 className="text-lg font-semibold tracking-tight text-foreground">Branding</h2>
        <p className="text-sm text-muted-foreground">
          Name this panel instance as it appears in the UI and browser tab.
        </p>
        <SetupDocsLink step="branding" />
      </div>

      <div className="space-y-3.5">
        <div className="space-y-1.5">
          <Label htmlFor="siteName" className="text-sm">Site name</Label>
          <Input
            id="siteName"
            placeholder="My Server Panel"
            value={formData.siteName}
            onChange={(e) => updateFormData({ siteName: e.target.value })}
            className="bg-muted/40 border-border"
          />
          <p className="text-[11px] text-muted-foreground">Header and browser title</p>
        </div>

        <div className="space-y-1.5">
          <Label htmlFor="siteDescription" className="text-sm">Description</Label>
          <Textarea
            id="siteDescription"
            placeholder="Minecraft server management"
            value={formData.siteDescription}
            onChange={(e) => updateFormData({ siteDescription: e.target.value })}
            className="min-h-20 resize-none bg-muted/40 border-border"
          />
          <p className="text-[11px] text-muted-foreground">Short label for this deployment</p>
        </div>
      </div>
    </div>
  )
}
