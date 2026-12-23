import type { SetupData } from '@/types/setup'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { AlertTriangle } from 'lucide-react'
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
      <div className="space-y-1">
        <h2 className="text-lg font-semibold tracking-tight text-foreground">Public panel URL</h2>
        <p className="text-sm text-muted-foreground">
          The origin this instance will advertise to daemons, plugins, and generated links.
        </p>
        <SetupDocsLink step="urls" />
      </div>

      <Alert className="border-border/80 bg-muted/20 py-2.5">
        <AlertTriangle className="h-3.5 w-3.5 text-muted-foreground" />
        <AlertDescription className="text-[11px] text-muted-foreground">
          Use the hostname or IP where browsers and nodes can actually reach this panel. Localhost
          defaults only work when you browse from this machine.
        </AlertDescription>
      </Alert>

      {warnings.map((warning) => (
        <Alert key={warning} className="border-amber-500/30 bg-amber-500/10 py-2.5">
          <AlertTriangle className="h-3.5 w-3.5 text-amber-600 dark:text-amber-400" />
          <AlertDescription className="text-[11px] text-amber-800 dark:text-amber-200/90">
            {warning}
          </AlertDescription>
        </Alert>
      ))}

      <div className="space-y-1.5">
        <Label htmlFor="panelUrl" className="text-sm">Public panel URL</Label>
        <Input
          id="panelUrl"
          type="url"
          placeholder="https://panel.example.com"
          value={panelUrl}
          onChange={(e) => setPanelUrl(e.target.value)}
          className="bg-muted/40 border-border"
        />
        <p className="text-[11px] text-muted-foreground">Dashboard, /api, and /rpc share this origin</p>
      </div>
    </div>
  )
}
