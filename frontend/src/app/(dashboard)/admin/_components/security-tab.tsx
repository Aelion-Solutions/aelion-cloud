'use client'

import { useEffect } from 'react'
import { Shield, ShieldCheck } from 'lucide-react'
import {
  Divider,
  Field,
  InlineNotice,
  SkeletonBlock,
  SwitchControl,
} from '@/ui'
import { useSecuritySettings } from './hooks'
import { BackendOfflineNotice } from './backend-offline-notice'
import { useSettingsContext } from './settings-context'
import { AdminPanel, AdminPanelBody, AdminPanelHeader } from './admin-surface'

interface SecurityTabProps {
  enabled: boolean
}

function SecurityTabSkeleton() {
  return (
    <div className="space-y-4">
      {[1, 2, 3].map((i) => (
        <AdminPanel key={i}>
          <AdminPanelHeader title={<SkeletonBlock className="h-4 w-40" />} />
          <AdminPanelBody className="grid gap-3 md:grid-cols-2">
            <SkeletonBlock className="h-14 w-full" />
            <SkeletonBlock className="h-14 w-full" />
          </AdminPanelBody>
        </AdminPanel>
      ))}
    </div>
  )
}

export function SecurityTab({ enabled }: SecurityTabProps) {
  const { data, isLoading, isError, refetch, isFetching } = useSecuritySettings(enabled)
  const { settings, updateSettings, setOriginalSettings } = useSettingsContext()
  const security = settings.security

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
    <div className="space-y-4">
      <h2 className="sr-only">Security Settings</h2>

      {isError ? (
        <BackendOfflineNotice onRetry={() => void refetch()} isRetrying={isFetching} />
      ) : null}

      <AdminPanel>
        <AdminPanelHeader icon={Shield} title="Session & Authentication" />
        <AdminPanelBody className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <Field
              id="sessionTimeout"
              label="Session Timeout (minutes)"
              type="number"
              value={security.sessionTimeout}
              onChange={(e) => handleChange('sessionTimeout', Number.parseInt(e.target.value, 10) || 15)}
              placeholder="15"
            />
            <Field
              id="refreshTokenDays"
              label="Refresh Token Validity (days)"
              type="number"
              value={security.refreshTokenDays}
              onChange={(e) => handleChange('refreshTokenDays', Number.parseInt(e.target.value, 10) || 7)}
              placeholder="7"
            />
          </div>

          <div className="grid gap-4 md:grid-cols-2">
            <Field
              id="maxLoginAttempts"
              label="Max Login Attempts"
              type="number"
              value={security.maxLoginAttempts}
              onChange={(e) => handleChange('maxLoginAttempts', Number.parseInt(e.target.value, 10) || 5)}
              placeholder="5"
            />
            <Field
              id="lockoutDuration"
              label="Lockout Duration (minutes)"
              type="number"
              value={security.lockoutDuration}
              onChange={(e) => handleChange('lockoutDuration', Number.parseInt(e.target.value, 10) || 15)}
              placeholder="15"
            />
          </div>
        </AdminPanelBody>
      </AdminPanel>

      <AdminPanel>
        <AdminPanelHeader icon={Shield} title="Registration settings" />
        <AdminPanelBody className="space-y-4">
          <SwitchControl
            id="requireEmailVerification"
            label="Require Email Verification"
            description="New accounts must verify their email address before signing in"
            checked={security.requireEmailVerification}
            onCheckedChange={(checked) => handleChange('requireEmailVerification', checked)}
          />

          <Divider />

          <SwitchControl
            id="allowRegistration"
            label="Allow Public Registration"
            description="Allow new users to self-register accounts"
            checked={security.allowRegistration}
            onCheckedChange={(checked) => handleChange('allowRegistration', checked)}
          />
        </AdminPanelBody>
      </AdminPanel>

      <AdminPanel>
        <AdminPanelHeader icon={ShieldCheck} title="Two-factor authentication" />
        <AdminPanelBody className="space-y-4">
          <SwitchControl
            id="twoFactorEnabled"
            label="Require 2FA for All Users"
            description="Require every user account to enroll in two-factor authentication"
            checked={security.twoFactorEnabled}
            onCheckedChange={(checked) => handleChange('twoFactorEnabled', checked)}
          />

          {security.twoFactorEnabled ? (
            <InlineNotice
              tone="warn"
              title="Mandatory 2FA enforcement active"
              description="Users without 2FA enabled will be required to set it up on their next login and cannot disable 2FA while enforcement is active"
            />
          ) : null}
        </AdminPanelBody>
      </AdminPanel>
    </div>
  )
}
