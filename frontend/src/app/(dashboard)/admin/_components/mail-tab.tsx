'use client'

import { useState, useEffect } from 'react'
import { PanelShell, PanelToolbar, PanelBody } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Separator } from '@/components/ui/separator'
import { Skeleton } from '@/components/ui/skeleton'
import { Mail, Send, Loader2 } from 'lucide-react'
import { useMailSettings } from './hooks'
import { BackendOfflineNotice } from './backend-offline-notice'
import { useSettingsContext } from './settings-context'

interface MailTabProps {
  enabled: boolean
}

function MailTabSkeleton() {
  return (
    <div className="space-y-3">
      <PanelShell>
        <PanelToolbar>
          <Skeleton className="h-4 w-28" />
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="flex items-center justify-between">
            <Skeleton className="h-4 w-24" />
            <Skeleton className="h-5 w-9 rounded-full" />
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2"><Skeleton className="h-3.5 w-20" /><Skeleton className="h-9 w-full" /></div>
            <div className="space-y-2"><Skeleton className="h-3.5 w-20" /><Skeleton className="h-9 w-full" /></div>
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2"><Skeleton className="h-3.5 w-28" /><Skeleton className="h-9 w-full" /></div>
            <div className="space-y-2"><Skeleton className="h-3.5 w-28" /><Skeleton className="h-9 w-full" /></div>
          </div>
          <Skeleton className="h-9 w-full" />
        </PanelBody>
      </PanelShell>
      <PanelShell>
        <PanelToolbar>
          <Skeleton className="h-4 w-32" />
        </PanelToolbar>
        <PanelBody>
          <Skeleton className="h-9 w-full" />
        </PanelBody>
      </PanelShell>
    </div>
  )
}

export function MailTab({ enabled }: MailTabProps) {
  const { data, isLoading, isError, refetch, isFetching, testMutation } = useMailSettings(enabled)
  const { settings, updateSettings, setOriginalSettings } = useSettingsContext()
  const mail = settings.mail
  const [testEmailAddress, setTestEmailAddress] = useState('')
  
  // Sync loaded data to context
  useEffect(() => {
    if (data) {
      setOriginalSettings('mail', data)
    }
  }, [data, setOriginalSettings])
  
  if (isLoading) {
    return <MailTabSkeleton />
  }

  const handleChange = (field: string, value: string | number | boolean) => {
    updateSettings('mail', { [field]: value })
  }

  return (
    <div className="space-y-3">
      <h2 className="sr-only">Mail Configuration</h2>
      
      {isError && (
        <BackendOfflineNotice onRetry={() => refetch()} isRetrying={isFetching} />
      )}
      
      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Mail className="h-4 w-4" />
            SMTP Settings
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="flex items-center justify-between">
            <div className="space-y-0.5">
              <Label htmlFor="mailEnabled">Enable Email</Label>
              <p className="text-xs text-muted-foreground">Enable email notifications</p>
            </div>
            <Switch
              id="mailEnabled"
              checked={mail.enabled}
              onCheckedChange={(checked) => handleChange('enabled', checked)}
            />
          </div>
          
          <Separator />
          
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="mailHost">SMTP Host</Label>
              <Input
                id="mailHost"
                value={mail.host}
                onChange={(e) => handleChange('host', e.target.value)}
                placeholder="smtp.example.com"
                disabled={!mail.enabled}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="mailPort">SMTP Port</Label>
              <Input
                id="mailPort"
                type="number"
                value={mail.port}
                onChange={(e) => handleChange('port', Number.parseInt(e.target.value) || 587)}
                placeholder="587"
                disabled={!mail.enabled}
              />
            </div>
          </div>
          
          <div className="flex items-center justify-between">
            <div className="space-y-0.5">
              <Label htmlFor="mailSecure">Use TLS/SSL</Label>
              <p className="text-xs text-muted-foreground">Enable secure connection</p>
            </div>
            <Switch
              id="mailSecure"
              checked={mail.secure}
              onCheckedChange={(checked) => handleChange('secure', checked)}
              disabled={!mail.enabled}
            />
          </div>
          
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="mailUser">SMTP Username</Label>
              <Input
                id="mailUser"
                value={mail.user}
                onChange={(e) => handleChange('user', e.target.value)}
                placeholder="user@example.com"
                disabled={!mail.enabled}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="mailPassword">SMTP Password</Label>
              <Input
                id="mailPassword"
                type="password"
                value={mail.password}
                onChange={(e) => handleChange('password', e.target.value)}
                placeholder="••••••••"
                disabled={!mail.enabled}
              />
            </div>
          </div>
          
          <div className="space-y-2">
            <Label htmlFor="mailFrom">From Address</Label>
            <Input
              id="mailFrom"
              value={mail.from}
              onChange={(e) => handleChange('from', e.target.value)}
              placeholder="noreply@example.com"
              disabled={!mail.enabled}
            />
          </div>
        </PanelBody>
      </PanelShell>
      
      <PanelShell>
        <PanelToolbar>
          <p className="text-sm font-medium">Send Test Email</p>
        </PanelToolbar>
        <PanelBody>
          <div className="flex gap-2">
            <Input
              value={testEmailAddress}
              onChange={(e) => setTestEmailAddress(e.target.value)}
              placeholder="test@example.com"
              type="email"
              disabled={!mail.enabled}
            />
            <Button 
              onClick={() => {
                testMutation.mutate(testEmailAddress)
                if (testMutation.isSuccess) setTestEmailAddress('')
              }}
              disabled={!mail.enabled || !testEmailAddress || testMutation.isPending}
            >
              {testMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <><Send className="mr-2 h-4 w-4" /> Send</>
              )}
            </Button>
          </div>
        </PanelBody>
      </PanelShell>
    </div>
  )
}
