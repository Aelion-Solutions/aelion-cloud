import type { SetupData } from '@/types/setup'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Smartphone } from 'lucide-react'
import { DEFAULT_SECURITY } from '@aelion/shared'
import { SetupDocsLink } from './setup-docs'

interface SecurityStepProps {
  formData: Pick<SetupData, 'allowRegistration' | 'requireEmailVerification' | 'twoFactorEnabled' | 'sessionTimeout' | 'maxLoginAttempts'>
  updateFormData: (data: Partial<SetupData>) => void
}

export function SecurityStep({ formData, updateFormData }: SecurityStepProps) {
  return (
    <div className="space-y-4">
      <div className="space-y-1">
        <h2 className="text-lg font-semibold tracking-tight text-foreground">Security</h2>
        <p className="text-sm text-muted-foreground">
          Defaults for registration, sessions, and authentication on this panel.
        </p>
        <SetupDocsLink step="security" />
      </div>

      <div className="space-y-2">
        <div className="flex items-center justify-between rounded-sm border border-border/80 bg-muted/20 px-3 py-2.5">
          <div className="space-y-0.5">
            <Label className="text-sm">Allow user registration</Label>
            <p className="text-[11px] text-muted-foreground">Users can create their own accounts</p>
          </div>
          <Switch
            checked={formData.allowRegistration}
            onCheckedChange={(checked) => updateFormData({ allowRegistration: checked })}
          />
        </div>

        <div className="flex items-center justify-between rounded-sm border border-border/80 bg-muted/20 px-3 py-2.5">
          <div className="space-y-0.5">
            <Label className="text-sm">Require email verification</Label>
            <p className="text-[11px] text-muted-foreground">Verify email before granting access</p>
          </div>
          <Switch
            checked={formData.requireEmailVerification}
            onCheckedChange={(checked) => updateFormData({ requireEmailVerification: checked })}
          />
        </div>

        <div className="flex items-center justify-between rounded-sm border border-border/80 bg-muted/20 px-3 py-2.5">
          <div className="space-y-0.5">
            <div className="flex items-center gap-2">
              <Label className="text-sm">Two-factor authentication</Label>
              <span className="rounded-sm border border-border px-1 py-0.5 text-[10px] font-medium text-muted-foreground">
                Recommended
              </span>
            </div>
            <p className="flex items-center gap-1 text-[11px] text-muted-foreground">
              <Smartphone className="h-3 w-3" />
              Enable TOTP-based 2FA for accounts
            </p>
          </div>
          <Switch
            checked={formData.twoFactorEnabled}
            onCheckedChange={(checked) => updateFormData({ twoFactorEnabled: checked })}
          />
        </div>

        <div className="space-y-1.5 rounded-sm border border-border/80 bg-muted/20 px-3 py-2.5">
          <Label htmlFor="sessionTimeout" className="text-sm">Session timeout (hours)</Label>
          <Input
            id="sessionTimeout"
            type="number"
            min="1"
            max="720"
            value={formData.sessionTimeout}
            onChange={(e) => updateFormData({ sessionTimeout: e.target.value })}
            className="bg-muted/40 border-border"
          />
          <p className="text-[11px] text-muted-foreground">
            Idle logout window (default: {DEFAULT_SECURITY.sessionTimeout} min)
          </p>
        </div>

        <div className="space-y-1.5 rounded-sm border border-border/80 bg-muted/20 px-3 py-2.5">
          <Label htmlFor="maxLoginAttempts" className="text-sm">Max login attempts</Label>
          <Input
            id="maxLoginAttempts"
            type="number"
            min="3"
            max="20"
            value={formData.maxLoginAttempts}
            onChange={(e) => updateFormData({ maxLoginAttempts: Number.parseInt(e.target.value) || DEFAULT_SECURITY.maxLoginAttempts })}
            className="bg-muted/40 border-border"
          />
          <p className="text-[11px] text-muted-foreground">
            Failed attempts before lockout (default: {DEFAULT_SECURITY.maxLoginAttempts})
          </p>
        </div>
      </div>
    </div>
  )
}
