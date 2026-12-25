'use client'

import { useEffect } from 'react'
import { PanelShell, PanelToolbar, PanelBody } from '@/components/shell'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Separator } from '@/components/ui/separator'
import { Skeleton } from '@/components/ui/skeleton'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Shield, ShieldCheck, AlertTriangle } from 'lucide-react'
import { useSecuritySettings } from './hooks'
import { BackendOfflineNotice } from './backend-offline-notice'
import { useSettingsContext } from './settings-context'

interface SecurityTabProps {
  enabled: boolean
}

function SecurityTabSkeleton() {
  return (
    <div className="space-y-3">
      {[1, 2, 3].map((i) => (
        <PanelShell key={i}>
          <PanelToolbar>
            <Skeleton className="h-4 w-40" />
          </PanelToolbar>
          <PanelBody className="space-y-3">
            <div className="grid gap-3 md:grid-cols-2">
              <div className="space-y-2"><Skeleton className="h-3.5 w-32" /><Skeleton className="h-9 w-full" /></div>
              <div className="space-y-2"><Skeleton className="h-3.5 w-36" /><Skeleton className="h-9 w-full" /></div>
            </div>
          </PanelBody>
        </PanelShell>
      ))}
    </div>
  )
}

export function SecurityTab({ enabled }: SecurityTabProps) {
  const { data, isLoading, isError, refetch, isFetching } = useSecuritySettings(enabled)
  const { settings, updateSettings, setOriginalSettings } = useSettingsContext()
  const security = settings.security
  
  // Sync loaded data to context
  useEffect(() => {
    if (data) {
      setOriginalSettings('security', data)
    }
  }, [data, setOriginalSettings])
  
  if (isLoading) {
    return <SecurityTabSkeleton />
  }

  const handleChange = (field: string, value: string | number | boolean) => {
    updateSettings('security', { [field]: value })
  }

  return (
    <div className="space-y-3">
      <h2 className="sr-only">Security Settings</h2>
      
      {isError && (
        <BackendOfflineNotice onRetry={() => refetch()} isRetrying={isFetching} />
      )}
      
      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Shield className="h-4 w-4" />
            Session & Authentication
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="sessionTimeout">Session Timeout (minutes)</Label>
              <Input
                id="sessionTimeout"
                type="number"
                value={security.sessionTimeout}
                onChange={(e) => handleChange('sessionTimeout', Number.parseInt(e.target.value) || 15)}
                placeholder="15"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="refreshTokenDays">Refresh Token Validity (days)</Label>
              <Input
                id="refreshTokenDays"
                type="number"
                value={security.refreshTokenDays}
                onChange={(e) => handleChange('refreshTokenDays', Number.parseInt(e.target.value) || 7)}
                placeholder="7"
              />
            </div>
          </div>
          
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="maxLoginAttempts">Max Login Attempts</Label>
              <Input
                id="maxLoginAttempts"
                type="number"
                value={security.maxLoginAttempts}
                onChange={(e) => handleChange('maxLoginAttempts', Number.parseInt(e.target.value) || 5)}
                placeholder="5"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="lockoutDuration">Lockout Duration (minutes)</Label>
              <Input
                id="lockoutDuration"
                type="number"
                value={security.lockoutDuration}
                onChange={(e) => handleChange('lockoutDuration', Number.parseInt(e.target.value) || 15)}
                placeholder="15"
              />
            </div>
          </div>
        </PanelBody>
      </PanelShell>
      
      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Shield className="h-4 w-4" />
            Registration Settings
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="flex items-center justify-between">
            <div className="space-y-0.5">
              <Label htmlFor="requireEmailVerification">Require Email Verification</Label>
              <p className="text-xs text-muted-foreground">New users must verify their email</p>
            </div>
            <Switch
              id="requireEmailVerification"
              checked={security.requireEmailVerification}
              onCheckedChange={(checked) => handleChange('requireEmailVerification', checked)}
            />
          </div>
          
          <Separator />
          
          <div className="flex items-center justify-between">
            <div className="space-y-0.5">
              <Label htmlFor="allowRegistration">Allow Public Registration</Label>
              <p className="text-xs text-muted-foreground">Allow anyone to create an account</p>
            </div>
            <Switch
              id="allowRegistration"
              checked={security.allowRegistration}
              onCheckedChange={(checked) => handleChange('allowRegistration', checked)}
            />
          </div>
        </PanelBody>
      </PanelShell>
      
      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <ShieldCheck className="h-4 w-4" />
            Two-Factor Authentication
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="flex items-center justify-between">
            <div className="space-y-0.5">
              <Label htmlFor="twoFactorEnabled">Require 2FA for All Users</Label>
              <p className="text-xs text-muted-foreground">
                Users must set up 2FA to access the panel
              </p>
            </div>
            <Switch
              id="twoFactorEnabled"
              checked={security.twoFactorEnabled}
              onCheckedChange={(checked) => handleChange('twoFactorEnabled', checked)}
            />
          </div>
          
          {security.twoFactorEnabled && (
            <Alert className="bg-warning/10 border-warning/30">
              <AlertTriangle className="h-4 w-4 text-warning" />
              <AlertDescription className="text-warning">
                Users without 2FA enabled will be required to set it up on their next login.
                Users will not be able to disable 2FA while enforcement is active.
              </AlertDescription>
            </Alert>
          )}
        </PanelBody>
      </PanelShell>
    </div>
  )
}
