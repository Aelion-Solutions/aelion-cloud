'use client'

import { useState, useEffect } from 'react'
import { Mail, Send } from 'lucide-react'
import {
  ActionButton,
  Divider,
  Field,
  SkeletonBlock,
  SwitchControl,
} from '@/ui'
import { useMailSettings } from './hooks'
import { BackendOfflineNotice } from './backend-offline-notice'
import { useSettingsContext } from './settings-context'
import { AdminPanel, AdminPanelBody, AdminPanelHeader } from './admin-surface'

interface MailTabProps {
  enabled: boolean
}

function MailTabSkeleton() {
  return (
    <div className="space-y-4">
      <AdminPanel>
        <AdminPanelHeader title={<SkeletonBlock className="h-4 w-28" />} />
        <AdminPanelBody className="space-y-3">
          <SkeletonBlock className="h-10 w-full" />
          <div className="grid gap-3 md:grid-cols-2">
            <SkeletonBlock className="h-14 w-full" />
            <SkeletonBlock className="h-14 w-full" />
            <SkeletonBlock className="h-14 w-full" />
            <SkeletonBlock className="h-14 w-full" />
          </div>
          <SkeletonBlock className="h-14 w-full" />
        </AdminPanelBody>
      </AdminPanel>
      <AdminPanel>
        <AdminPanelHeader title={<SkeletonBlock className="h-4 w-32" />} />
        <AdminPanelBody>
          <SkeletonBlock className="h-9 w-full" />
        </AdminPanelBody>
      </AdminPanel>
    </div>
  )
}

export function MailTab({ enabled }: MailTabProps) {
  const { data, isLoading, isError, refetch, isFetching, testMutation } = useMailSettings(enabled)
  const { settings, updateSettings, setOriginalSettings } = useSettingsContext()
  const mail = settings.mail
  const [testEmailAddress, setTestEmailAddress] = useState('')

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
    <div className="space-y-4">
      <h2 className="sr-only">Mail Configuration</h2>

      {isError ? (
        <BackendOfflineNotice onRetry={() => void refetch()} isRetrying={isFetching} />
      ) : null}

      <AdminPanel>
        <AdminPanelHeader icon={Mail} title="SMTP Settings" />
        <AdminPanelBody className="space-y-4">
          <SwitchControl
            id="mailEnabled"
            label="Enable email"
            description="Deliver system and security notifications over SMTP"
            checked={mail.enabled}
            onCheckedChange={(checked) => handleChange('enabled', checked)}
          />

          <Divider />

          <div className="grid gap-4 md:grid-cols-2">
            <Field
              id="mailHost"
              label="SMTP Host"
              value={mail.host}
              onChange={(e) => handleChange('host', e.target.value)}
              placeholder="smtp.example.com"
              disabled={!mail.enabled}
            />
            <Field
              id="mailPort"
              label="SMTP Port"
              type="number"
              value={mail.port}
              onChange={(e) => handleChange('port', Number.parseInt(e.target.value, 10) || 587)}
              placeholder="587"
              disabled={!mail.enabled}
            />
          </div>

          <SwitchControl
            id="mailSecure"
            label="Use TLS/SSL"
            description="Require encrypted transport when connecting to the mail server"
            checked={mail.secure}
            onCheckedChange={(checked) => handleChange('secure', checked)}
            disabled={!mail.enabled}
          />

          <div className="grid gap-4 md:grid-cols-2">
            <Field
              id="mailUser"
              label="SMTP Username"
              value={mail.user}
              onChange={(e) => handleChange('user', e.target.value)}
              placeholder="user@example.com"
              disabled={!mail.enabled}
            />
            <Field
              id="mailPassword"
              label="SMTP Password"
              type="password"
              value={mail.password}
              onChange={(e) => handleChange('password', e.target.value)}
              placeholder="Enter SMTP password"
              disabled={!mail.enabled}
            />
          </div>

          <Field
            id="mailFrom"
            label="From Address"
            value={mail.from}
            onChange={(e) => handleChange('from', e.target.value)}
            placeholder="noreply@example.com"
            disabled={!mail.enabled}
          />
        </AdminPanelBody>
      </AdminPanel>

      <AdminPanel>
        <AdminPanelHeader
          title="Send test email"
          description="Verify SMTP credentials and delivery to a target inbox"
        />
        <AdminPanelBody>
          <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
            <Field
              wrapperClassName="flex-1"
              aria-label="Test recipient email"
              value={testEmailAddress}
              onChange={(e) => setTestEmailAddress(e.target.value)}
              placeholder="test@example.com"
              type="email"
              disabled={!mail.enabled}
            />
            <ActionButton
              variant="primary"
              loading={testMutation.isPending}
              disabled={!mail.enabled || !testEmailAddress || testMutation.isPending}
              leadingIcon={<Send size={15} strokeWidth={1.5} />}
              onClick={() => {
                testMutation.mutate(testEmailAddress)
                if (testMutation.isSuccess) setTestEmailAddress('')
              }}
            >
              Send
            </ActionButton>
          </div>
        </AdminPanelBody>
      </AdminPanel>
    </div>
  )
}
