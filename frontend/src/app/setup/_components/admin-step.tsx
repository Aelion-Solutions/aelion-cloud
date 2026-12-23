import type { SetupData } from '@/types/setup'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Switch } from '@/components/ui/switch'
import { Shield } from 'lucide-react'
import { SetupDocsLink } from './setup-docs'

interface AdminStepProps {
  formData: Pick<SetupData, 'adminUsername' | 'adminEmail' | 'adminPassword'>
  updateFormData: (data: Partial<SetupData>) => void
  useCustomPassword: boolean
  setUseCustomPassword: (value: boolean) => void
  confirmPassword: string
  setConfirmPassword: (value: string) => void
}

export function AdminStep({
  formData,
  updateFormData,
  useCustomPassword,
  setUseCustomPassword,
  confirmPassword,
  setConfirmPassword,
}: AdminStepProps) {
  return (
    <div className="space-y-4">
      <div className="space-y-1">
        <h2 className="text-lg font-semibold tracking-tight text-foreground">Admin account</h2>
        <p className="text-sm text-muted-foreground">
          Create the first operator account for this panel.
        </p>
        <SetupDocsLink step="admin" />
      </div>

      <div className="space-y-3.5">
        <div className="space-y-1.5">
          <Label htmlFor="adminUsername" className="text-sm">Username</Label>
          <Input
            id="adminUsername"
            placeholder="admin"
            value={formData.adminUsername}
            onChange={(e) => updateFormData({ adminUsername: e.target.value })}
            className="bg-muted/40 border-border"
          />
          <p className="text-[11px] text-muted-foreground">Used for panel login</p>
        </div>

        <div className="space-y-1.5">
          <Label htmlFor="adminEmail" className="text-sm">Email</Label>
          <Input
            id="adminEmail"
            type="email"
            placeholder="admin@example.com"
            value={formData.adminEmail}
            onChange={(e) => updateFormData({ adminEmail: e.target.value })}
            className="bg-muted/40 border-border"
          />
          <p className="text-[11px] text-muted-foreground">Recovery and notifications</p>
        </div>

        <div className="flex items-center justify-between rounded-sm border border-border/80 bg-muted/20 px-3 py-2.5">
          <div className="space-y-0.5">
            <Label className="text-sm">Custom password</Label>
            <p className="text-[11px] text-muted-foreground">Off = auto-generate (recommended)</p>
          </div>
          <Switch
            checked={useCustomPassword}
            onCheckedChange={setUseCustomPassword}
          />
        </div>

        {useCustomPassword ? (
          <>
            <div className="space-y-1.5">
              <Label htmlFor="adminPassword" className="text-sm">Password</Label>
              <Input
                id="adminPassword"
                type="password"
                placeholder="••••••••••••"
                value={formData.adminPassword}
                onChange={(e) => updateFormData({ adminPassword: e.target.value })}
                className="bg-muted/40 border-border"
              />
              <p className="text-[11px] text-muted-foreground">Minimum 8 characters</p>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="confirmPassword" className="text-sm">Confirm password</Label>
              <Input
                id="confirmPassword"
                type="password"
                placeholder="••••••••••••"
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
                className="bg-muted/40 border-border"
              />
              {confirmPassword && formData.adminPassword !== confirmPassword && (
                <p className="text-[11px] text-destructive">Passwords do not match</p>
              )}
            </div>
          </>
        ) : (
          <Alert className="border-border/80 bg-muted/20 py-2.5">
            <Shield className="h-3.5 w-3.5 text-muted-foreground" />
            <AlertTitle className="text-sm">Auto-generated password</AlertTitle>
            <AlertDescription className="text-[11px] text-muted-foreground">
              A 20-character password will be created. You&apos;ll see it on the final screen - copy it before leaving.
            </AlertDescription>
          </Alert>
        )}
      </div>
    </div>
  )
}
