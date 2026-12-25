'use client'

import { useState, useEffect, useCallback } from 'react'
import { useSearchParams } from 'next/navigation'
import { useAuthStore } from '@/stores/auth'
import { api, getApiErrorMessage } from '@/lib/api'
import type { PermissionCategory } from '@/components/permission-checklist'
import { PageHeader } from '@/components/shell'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { User, Key, Shield, FolderOpen } from 'lucide-react'
import { toast } from 'sonner'
import { TwoFactorSetupDialog } from '@/components/two-factor-setup-dialog'
import { ProfileTab, SecurityTab, ApiKeysTab, SftpTab, type Session, type ApiKey } from './_components'

const ACCOUNT_TABS = ['profile', 'security', 'api-keys', 'sftp'] as const

function resolveAccountTab(tab: string | null | undefined): string {
  return tab && (ACCOUNT_TABS as readonly string[]).includes(tab) ? tab : 'profile'
}

export default function AccountSettingsPage() {
  const { user, setUser } = useAuthStore()
  const searchParams = useSearchParams()
  const [activeTab, setActiveTab] = useState(() => {
    if (typeof window !== 'undefined') {
      const tabFromUrl = new URLSearchParams(window.location.search).get('tab')
      return resolveAccountTab(tabFromUrl || sessionStorage.getItem('account-tab'))
    }
    return 'profile'
  })

  // Persist tab selection
  const handleTabChange = (tab: string) => {
    const next = resolveAccountTab(tab)
    setActiveTab(next)
    sessionStorage.setItem('account-tab', next)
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
    const tab = searchParams?.get('tab')
    
    if (tab) {
      setActiveTab(resolveAccountTab(tab))
    }
    
    if (setup2fa === 'true' && !user?.twoFactorEnabled) {
      // Auto-open 2FA setup dialog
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
      // Mark current session based on sessionId from store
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
    void fetchApiKeys()
  }, [fetchApiKeys])

  useEffect(() => {
    void fetchApiKeyPermissions()
  }, [fetchApiKeyPermissions])

  useEffect(() => {
    if (selectedApiKeyPermissions.length > 0 || permissionCategories.length === 0) {
      return
    }

    setSelectedApiKeyPermissions(
      permissionCategories.flatMap((category) => category.permissions.map((permission) => permission.key))
    )
  }, [permissionCategories, selectedApiKeyPermissions.length])

  useEffect(() => {
    void fetchSessions()
  }, [fetchSessions])

  const handleRevokeSession = async (sessionId: string) => {
    setRevokingSessionId(sessionId)
    try {
      await api.delete(`/api/users/me/sessions/${sessionId}`)
      toast.success('Session revoked successfully')
      setSessions(sessions.filter(s => s.id !== sessionId))
    } catch (error: unknown) {
      toast.error(getApiErrorMessage(error, 'Failed to revoke session'))
    } finally {
      setRevokingSessionId(null)
    }
  }

  const handleRevokeAllOtherSessions = async () => {
    setRevokingAllSessions(true)
    try {
      await api.post('/api/auth/revoke-all-sessions')
      toast.success('All other sessions have been revoked')
      // Keep only current session
      setSessions(sessions.filter(s => s.isCurrent))
    } catch (error: unknown) {
      toast.error(getApiErrorMessage(error, 'Failed to revoke sessions'))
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
      toast.success('Profile updated successfully')
    } catch (error: unknown) {
      toast.error(getApiErrorMessage(error, 'Failed to update profile'))
    } finally {
      setProfileLoading(false)
    }
  }

  const handleAvatarUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return

    // Client-side validation
    const allowedTypes = ['image/jpeg', 'image/png', 'image/gif', 'image/webp']
    if (!allowedTypes.includes(file.type)) {
      toast.error('Please upload a JPEG, PNG, GIF, or WebP image')
      return
    }

    if (file.size > 2 * 1024 * 1024) {
      toast.error('Image must be smaller than 2MB')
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
      toast.error(getApiErrorMessage(error, 'Failed to upload image'))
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
      toast.error(getApiErrorMessage(error, 'Failed to remove image'))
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
      toast.success('Password changed successfully')
      setPasswordData({ currentPassword: '', newPassword: '', confirmPassword: '' })
    } catch (error: unknown) {
      toast.error(getApiErrorMessage(error, 'Failed to change password'))
    } finally {
      setPasswordLoading(false)
    }
  }

  const handleCreateApiKey = async () => {
    if (!newKeyName.trim()) {
      toast.error('Please enter a name for the API key')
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
      toast.success('API key created successfully')
    } catch (error: unknown) {
      toast.error(getApiErrorMessage(error, 'Failed to create API key'))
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
      const err = error as { response?: { data?: { error?: { message?: string } } } }
      toast.error(err.response?.data?.error?.message || 'Failed to delete API key')
    }
  }

  const copyToClipboard = (text: string) => {
    void navigator.clipboard.writeText(text)
    toast.success('Copied to clipboard')
  }

  return (
    <div className="space-y-4">
      <PageHeader
        title="Account Settings"
        description="Manage your account preferences and security"
      />

      <Tabs value={activeTab} onValueChange={handleTabChange} className="space-y-4">
        <TabsList>
          <TabsTrigger value="profile" className="gap-2">
            <User className="h-4 w-4" />
            Profile
          </TabsTrigger>
          <TabsTrigger value="security" className="gap-2">
            <Shield className="h-4 w-4" />
            Security
          </TabsTrigger>
          <TabsTrigger value="api-keys" className="gap-2">
            <Key className="h-4 w-4" />
            API Keys
          </TabsTrigger>
          <TabsTrigger value="sftp" className="gap-2">
            <FolderOpen className="h-4 w-4" />
            SFTP
          </TabsTrigger>
        </TabsList>

        {/* Profile Tab */}
        <TabsContent value="profile" className="space-y-4">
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
        </TabsContent>

        {/* Security Tab */}
        <TabsContent value="security" className="space-y-4">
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
        </TabsContent>

        {/* API Keys Tab */}
        <TabsContent value="api-keys" className="space-y-4">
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
            onCreateApiKey={handleCreateApiKey}
            onDeleteApiKey={handleDeleteApiKey}
            copyToClipboard={copyToClipboard}
          />
        </TabsContent>

        <TabsContent value="sftp" className="space-y-4">
          <SftpTab />
        </TabsContent>
      </Tabs>
      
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
