'use client'

import { Suspense, useCallback, useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'next/navigation'
import { useAuthStore } from '@/stores/auth'
import { hasPermission } from '@/components/layout/navigation-config'
import { useSessionTab } from '@/hooks/use-session-tab'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { useT, type MessageKey } from '@/lib/i18n'
import type { PermissionCategory } from '@/components/permission-checklist'
import { PageBand, Sightline } from '@/ui'
import { User, Key, Shield, FolderOpen, Bell } from 'lucide-react'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { TwoFactorSetupDialog } from '@/components/two-factor-setup-dialog'
import {
  ProfileTab,
  SecurityTab,
  ApiKeysTab,
  SftpTab,
  NotificationsTab,
  type Session,
  type ApiKey,
} from './_components'

const ACCOUNT_TABS = ['profile', 'security', 'api-keys', 'sftp', 'notifications'] as const

const TAB_ITEMS: ReadonlyArray<{
  id: (typeof ACCOUNT_TABS)[number]
  labelKey: MessageKey
  icon: typeof User
}> = [
  { id: 'profile', labelKey: 'account.tab.profile', icon: User },
  { id: 'security', labelKey: 'account.tab.security', icon: Shield },
  { id: 'api-keys', labelKey: 'account.tab.apiKeys', icon: Key },
  { id: 'sftp', labelKey: 'account.tab.sftp', icon: FolderOpen },
  { id: 'notifications', labelKey: 'account.tab.notifications', icon: Bell },
] as const

function AccountSettingsContent() {
  const t = useT()
  const { user, setUser } = useAuthStore()
  const canReadApiKeys = hasPermission(user, 'api_keys.read')
  const canCreateApiKeys = hasPermission(user, 'api_keys.create')
  const canDeleteApiKeys = hasPermission(user, 'api_keys.delete')
  const hasInitializedPermissionsRef = useRef(false)
  const searchParams = useSearchParams()
  const [activeTab, setActiveTab] = useSessionTab('account-tab', '', 'profile', {
    allowedTabs: ACCOUNT_TABS,
  })

  const handleTabChange = (tab: string) => {
    setActiveTab(tab)
  }

  // Profile state
  const [profileLoading, setProfileLoading] = useState(false)
  const [profile, setProfile] = useState({
    username: '',
    email: '',
  })

  // Avatar state
  const [avatarUploading, setAvatarUploading] = useState(false)

  // Password state
  const [passwordLoading, setPasswordLoading] = useState(false)
  const [passwordData, setPasswordData] = useState({
    currentPassword: '',
    newPassword: '',
    confirmPassword: '',
  })

  // Two-Factor Authentication state
  const [show2FASetup, setShow2FASetup] = useState(false)

  // API Keys state
  const [apiKeys, setApiKeys] = useState<ApiKey[]>([])
  const [apiKeysLoading, setApiKeysLoading] = useState(true)
  const [newKeyName, setNewKeyName] = useState('')
  const [newKeyExpiry, setNewKeyExpiry] = useState('')
  const [permissionCategories, setPermissionCategories] = useState<PermissionCategory[]>([])
  const [permissionCategoriesLoading, setPermissionCategoriesLoading] = useState(true)
  const [selectedApiKeyPermissions, setSelectedApiKeyPermissions] = useState<string[]>([])
  const [creatingKey, setCreatingKey] = useState(false)
  const [newlyCreatedKey, setNewlyCreatedKey] = useState<string | null>(null)

  // Sessions state
  const [sessions, setSessions] = useState<Session[]>([])
  const [sessionsLoading, setSessionsLoading] = useState(true)
  const [revokingSessionId, setRevokingSessionId] = useState<string | null>(null)
  const [revokingAllSessions, setRevokingAllSessions] = useState(false)
  const currentSessionId = useAuthStore((state) => state.sessionId)

  useEffect(() => {
    if (user) {
      setProfile({
        username: user.username || '',
        email: user.email || '',
      })
    }
  }, [user])

  useEffect(() => {
    const setup2fa = searchParams?.get('setup2fa')
    if (setup2fa === 'true' && !user?.twoFactorEnabled) {
      setShow2FASetup(true)
    }
  }, [searchParams, user?.twoFactorEnabled])

  const fetchApiKeys = useCallback(async () => {
    try {
      const response = await api.get('/api/users/me/api-keys')
      setApiKeys(response.data.data || [])
    } catch (error) {
      console.error('Failed to fetch API keys:', error)
    } finally {
      setApiKeysLoading(false)
    }
  }, [])

  const fetchApiKeyPermissions = useCallback(async () => {
    setPermissionCategoriesLoading(true)
    try {
      const response = await api.get('/api/users/me/api-key-permissions')
      setPermissionCategories(response.data.data || [])
    } catch (error) {
      console.error('Failed to fetch API key permissions:', error)
    } finally {
      setPermissionCategoriesLoading(false)
    }
  }, [])

  const fetchSessions = useCallback(async () => {
    try {
      const response = await api.get('/api/users/me/sessions')
      const sessionsWithCurrent = (response.data.data || []).map((session: Session) => ({
        ...session,
        isCurrent: session.id === currentSessionId,
      }))
      setSessions(sessionsWithCurrent)
    } catch (error) {
      console.error('Failed to fetch sessions:', error)
    } finally {
      setSessionsLoading(false)
    }
  }, [currentSessionId])

  useEffect(() => {
    if (!canReadApiKeys) {
      setApiKeysLoading(false)
      return
    }
    void fetchApiKeys()
  }, [canReadApiKeys, fetchApiKeys])

  useEffect(() => {
    if (!canReadApiKeys) {
      setPermissionCategoriesLoading(false)
      return
    }
    void fetchApiKeyPermissions()
  }, [canReadApiKeys, fetchApiKeyPermissions])

  useEffect(() => {
    if (hasInitializedPermissionsRef.current || permissionCategories.length === 0) {
      return
    }

    hasInitializedPermissionsRef.current = true
    setSelectedApiKeyPermissions(
      permissionCategories.flatMap((category) =>
        category.permissions.map((permission) => permission.key),
      ),
    )
  }, [permissionCategories])

  useEffect(() => {
    void fetchSessions()
  }, [fetchSessions])

  const handleRevokeSession = async (sessionId: string) => {
    setRevokingSessionId(sessionId)
    try {
      await api.delete(`/api/users/me/sessions/${sessionId}`)
      toast.success('Session revoked')
      setSessions((prev) => prev.filter((s) => s.id !== sessionId))
    } catch (error: unknown) {
      toast.error(
        formatError(getApiErrorMessage(error, 'Failed to revoke session'), 'Failed to revoke session'),
      )
    } finally {
      setRevokingSessionId(null)
    }
  }

  const handleRevokeAllOtherSessions = async () => {
    setRevokingAllSessions(true)
    try {
      await api.delete('/api/users/me/sessions')
      toast.success('All other sessions revoked')
      setSessions((prev) => prev.filter((s) => s.isCurrent))
    } catch (error: unknown) {
      toast.error(
        formatError(
          getApiErrorMessage(error, 'Failed to revoke sessions'),
          'Failed to revoke sessions',
        ),
      )
    } finally {
      setRevokingAllSessions(false)
    }
  }

  const handleProfileSave = async () => {
    setProfileLoading(true)
    try {
      await api.put('/api/users/me', {
        email: profile.email,
      })
      if (user) {
        setUser({ ...user, email: profile.email })
      }
      toast.success('Profile updated')
    } catch (error: unknown) {
      toast.error(
        formatError(
          getApiErrorMessage(error, 'Failed to update profile'),
          'Failed to update profile',
        ),
      )
    } finally {
      setProfileLoading(false)
    }
  }

  const handleAvatarUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return

    const allowedTypes = ['image/jpeg', 'image/png', 'image/gif', 'image/webp']
    if (!allowedTypes.includes(file.type)) {
      toast.error('Upload a JPEG, PNG, GIF, or WebP image')
      return
    }

    if (file.size > 2 * 1024 * 1024) {
      toast.error('Image must be smaller than 2 MiB')
      return
    }

    setAvatarUploading(true)
    try {
      const formData = new FormData()
      formData.append('avatar', file)

      const response = await api.post('/api/users/me/avatar', formData, {
        headers: { 'Content-Type': 'multipart/form-data' },
      })

      if (response.data.data.user) {
        setUser(response.data.data.user)
      }
      toast.success('Profile picture updated')
    } catch (error: unknown) {
      toast.error(
        formatError(getApiErrorMessage(error, 'Failed to upload image'), 'Failed to upload image'),
      )
    } finally {
      setAvatarUploading(false)
    }
  }

  const handleAvatarDelete = async () => {
    setAvatarUploading(true)
    try {
      const response = await api.delete('/api/users/me/avatar')
      if (response.data.data.user) {
        setUser(response.data.data.user)
      }
      toast.success('Profile picture removed')
    } catch (error: unknown) {
      toast.error(
        formatError(getApiErrorMessage(error, 'Failed to remove image'), 'Failed to remove image'),
      )
    } finally {
      setAvatarUploading(false)
    }
  }

  const handlePasswordChange = async () => {
    if (passwordData.newPassword !== passwordData.confirmPassword) {
      toast.error('New passwords do not match')
      return
    }

    if (passwordData.newPassword.length < 8) {
      toast.error('Password must be at least 8 characters')
      return
    }

    setPasswordLoading(true)
    try {
      await api.put('/api/users/me/password', {
        currentPassword: passwordData.currentPassword,
        newPassword: passwordData.newPassword,
      })
      toast.success('Password updated')
      setPasswordData({ currentPassword: '', newPassword: '', confirmPassword: '' })
    } catch (error: unknown) {
      toast.error(
        formatError(
          getApiErrorMessage(error, 'Failed to change password'),
          'Failed to change password',
        ),
      )
    } finally {
      setPasswordLoading(false)
    }
  }

  const handleCreateApiKey = async () => {
    if (!newKeyName.trim()) {
      toast.error('Enter a name for the API key')
      return
    }

    setCreatingKey(true)
    try {
      const response = await api.post('/api/users/me/api-keys', {
        name: newKeyName,
        expiresAt: newKeyExpiry || null,
        permissions: selectedApiKeyPermissions,
      })
      setNewlyCreatedKey(response.data.data.key)
      setNewKeyName('')
      setNewKeyExpiry('')
      void fetchApiKeys()
      toast.success('API key created')
    } catch (error: unknown) {
      toast.error(
        formatError(
          getApiErrorMessage(error, 'Failed to create API key'),
          'Failed to create API key',
        ),
      )
    } finally {
      setCreatingKey(false)
    }
  }

  const handleDeleteApiKey = async (keyId: string) => {
    try {
      await api.delete(`/api/users/me/api-keys/${keyId}`)
      void fetchApiKeys()
      toast.success('API key deleted')
    } catch (error: unknown) {
      toast.error(
        formatError(
          getApiErrorMessage(error, 'Failed to delete API key'),
          'Failed to delete API key',
        ),
      )
    }
  }

  const copyToClipboard = (text: string) => {
    if (typeof navigator !== 'undefined' && navigator.clipboard) {
      void navigator.clipboard.writeText(text)
    }
    toast.success('Copied to clipboard')
  }

  return (
    <div className="space-y-5">
      <PageBand
        title={t('account.title')}
        description={t('account.description')}
      />

      {/* Horizontal Vantage Tabs — 1px hairline + flush hover-expanding Sightline */}
      <div
        role="tablist"
        aria-label={t('account.sectionsLabel')}
        className="flex items-center gap-6 overflow-x-auto border-b border-[var(--ae-border-subtle)]"
      >
        {TAB_ITEMS.map((tab) => {
          const Icon = tab.icon
          const active = activeTab === tab.id
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => handleTabChange(tab.id)}
              className={cn(
                'ae-sightline-host ae-hit-target relative inline-flex items-center gap-2 pb-3 pt-1 text-[0.875rem] font-medium whitespace-nowrap transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                active
                  ? 'text-[var(--ae-text-primary)]'
                  : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
              )}
            >
              <Icon size={15} strokeWidth={1.5} aria-hidden="true" />
              <span>{t(tab.labelKey)}</span>
              <span className="pointer-events-none absolute inset-x-0 bottom-0 flex justify-center">
                <Sightline orientation="horizontal" tone="accent" active={active} />
              </span>
            </button>
          )
        })}
      </div>

      <div role="tabpanel" className="space-y-4">
        {activeTab === 'profile' ? (
          <ProfileTab
            user={user}
            profile={profile}
            setProfile={setProfile}
            profileLoading={profileLoading}
            avatarUploading={avatarUploading}
            onProfileSave={handleProfileSave}
            onAvatarUpload={handleAvatarUpload}
            onAvatarDelete={handleAvatarDelete}
          />
        ) : null}

        {activeTab === 'security' ? (
          <SecurityTab
            user={user}
            sessions={sessions}
            sessionsLoading={sessionsLoading}
            revokingSessionId={revokingSessionId}
            revokingAllSessions={revokingAllSessions}
            onRevokeSession={handleRevokeSession}
            onRevokeAllOtherSessions={handleRevokeAllOtherSessions}
            passwordData={passwordData}
            setPasswordData={setPasswordData}
            passwordLoading={passwordLoading}
            onPasswordChange={handlePasswordChange}
            setShow2FASetup={setShow2FASetup}
            on2FASetupComplete={() => {
              if (user) {
                setUser({ ...user, twoFactorEnabled: false })
              }
            }}
          />
        ) : null}

        {activeTab === 'api-keys' ? (
          <ApiKeysTab
            apiKeys={apiKeys}
            apiKeysLoading={apiKeysLoading}
            permissionCategories={permissionCategories}
            permissionCategoriesLoading={permissionCategoriesLoading}
            selectedPermissions={selectedApiKeyPermissions}
            setSelectedPermissions={setSelectedApiKeyPermissions}
            newKeyName={newKeyName}
            setNewKeyName={setNewKeyName}
            newKeyExpiry={newKeyExpiry}
            setNewKeyExpiry={setNewKeyExpiry}
            newlyCreatedKey={newlyCreatedKey}
            setNewlyCreatedKey={setNewlyCreatedKey}
            creatingKey={creatingKey}
            canRead={canReadApiKeys}
            canCreate={canCreateApiKeys}
            canDelete={canDeleteApiKeys}
            onCreateApiKey={handleCreateApiKey}
            onDeleteApiKey={handleDeleteApiKey}
            copyToClipboard={copyToClipboard}
          />
        ) : null}

        {activeTab === 'sftp' ? <SftpTab /> : null}

        {activeTab === 'notifications' ? <NotificationsTab /> : null}
      </div>

      {/* Two-Factor Authentication Setup Dialog (single mount) */}
      <TwoFactorSetupDialog
        open={show2FASetup}
        onOpenChange={setShow2FASetup}
        onSuccess={() => {
          if (user && !user.twoFactorEnabled) {
            setUser({ ...user, twoFactorEnabled: true })
          }
          setShow2FASetup(false)
        }}
      />
    </div>
  )
}

export default function AccountSettingsPage() {
  return (
    <Suspense fallback={null}>
      <AccountSettingsContent />
    </Suspense>
  )
}
