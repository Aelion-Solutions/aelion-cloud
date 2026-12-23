import { useState } from 'react'
import { getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { PanelShell, PanelToolbar, PanelBody, PanelFooter, PanelEmpty } from '@/components/shell'
import { Badge } from '@/components/ui/badge'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/components/ui/alert-dialog'
import { Shield, Eye, EyeOff, Trash2, Monitor, Smartphone, Tablet, Globe, Clock, LogOut, ShieldCheck, ShieldOff } from 'lucide-react'
import { AppLoader } from '@/components/app-loader'
import { TwoFactorSetupDialog } from '@/components/two-factor-setup-dialog'

interface User {
  id: string
  username: string
  email: string
  twoFactorEnabled?: boolean
}

export interface Session {
  id: string
  deviceName: string | null
  ipAddress: string | null
  userAgent: string | null
  lastUsedAt: string
  createdAt: string
  expiresAt: string
  isCurrent: boolean
}

export interface SecurityTabProps {
  user: User | null
  sessions: Session[]
  sessionsLoading: boolean
  revokingSessionId: string | null
  revokingAllSessions: boolean
  onRevokeSession: (sessionId: string) => Promise<void>
  onRevokeAllOtherSessions: () => Promise<void>
  passwordData: { currentPassword: string; newPassword: string; confirmPassword: string }
  setPasswordData: (data: { currentPassword: string; newPassword: string; confirmPassword: string }) => void
  passwordLoading: boolean
  onPasswordChange: () => Promise<void>
  show2FASetup: boolean
  setShow2FASetup: (show: boolean) => void
  on2FASetupComplete: () => void
}

export function SecurityTab({
  user,
  sessions,
  sessionsLoading,
  revokingSessionId,
  revokingAllSessions,
  onRevokeSession,
  onRevokeAllOtherSessions,
  passwordData,
  setPasswordData,
  passwordLoading,
  onPasswordChange,
  show2FASetup,
  setShow2FASetup,
  on2FASetupComplete,
}: SecurityTabProps) {
  const [showPasswords, setShowPasswords] = useState({
    current: false,
    new: false,
    confirm: false,
  })
  const [showDisable2FADialog, setShowDisable2FADialog] = useState(false)
  const [disable2FAPassword, setDisable2FAPassword] = useState('')
  const [disable2FACode, setDisable2FACode] = useState('')
  const [disabling2FA, setDisabling2FA] = useState(false)

  const getDeviceIcon = (deviceName: string | null) => {
    if (!deviceName) return <Globe className="h-5 w-5" />
    const lowerDevice = deviceName.toLowerCase()
    if (lowerDevice.includes('mobile') || lowerDevice.includes('iphone') || lowerDevice.includes('android')) {
      return <Smartphone className="h-5 w-5" />
    }
    if (lowerDevice.includes('tablet') || lowerDevice.includes('ipad')) {
      return <Tablet className="h-5 w-5" />
    }
    return <Monitor className="h-5 w-5" />
  }

  const formatRelativeTime = (dateStr: string) => {
    const date = new Date(dateStr)
    const now = new Date()
    const diffMs = now.getTime() - date.getTime()
    const diffMins = Math.floor(diffMs / (1000 * 60))
    const diffHours = Math.floor(diffMs / (1000 * 60 * 60))
    const diffDays = Math.floor(diffMs / (1000 * 60 * 60 * 24))
    
    if (diffMins < 1) return 'Just now'
    if (diffMins < 60) return `${diffMins} minute${diffMins === 1 ? '' : 's'} ago`
    if (diffHours < 24) return `${diffHours} hour${diffHours === 1 ? '' : 's'} ago`
    if (diffDays < 7) return `${diffDays} day${diffDays === 1 ? '' : 's'} ago`
    return date.toLocaleDateString()
  }

  const handleDisable2FA = async () => {
    setDisabling2FA(true)
    try {
      const { api } = await import('@/lib/api')
      await api.post('/api/2fa/disable', {
        password: disable2FAPassword,
        code: disable2FACode,
      })
      setShowDisable2FADialog(false)
      setDisable2FAPassword('')
      setDisable2FACode('')
      on2FASetupComplete()
    } catch (error: unknown) {
      const { toast } = await import('sonner')
      toast.error(getApiErrorMessage(error, 'Failed to disable 2FA'))
    } finally {
      setDisabling2FA(false)
    }
  }

  return (
    <>
      <TwoFactorSetupDialog 
        open={show2FASetup} 
        onOpenChange={setShow2FASetup}
        onSuccess={on2FASetupComplete}
      />
      
      {/* Two-Factor Authentication */}
      <PanelShell>
        <PanelToolbar>
          <div>
            <p className="flex items-center gap-2 text-sm font-medium">
              {user?.twoFactorEnabled ? (
                <ShieldCheck className="h-4 w-4 text-success" />
              ) : (
                <ShieldOff className="h-4 w-4 text-muted-foreground" />
              )}
              Two-Factor Authentication
            </p>
            <p className="text-xs text-muted-foreground">
              Add an extra layer of security to your account using an authenticator app
            </p>
          </div>
        </PanelToolbar>
        <PanelBody>
          {user?.twoFactorEnabled ? (
            <div className="space-y-4">
              <div className="flex items-center gap-3 p-4 bg-success/10 rounded-lg border border-success/30">
                <ShieldCheck className="h-8 w-8 text-success" />
                <div>
                  <p className="font-medium text-success">2FA is enabled</p>
                  <p className="text-sm text-success/80">
                    Your account is protected with two-factor authentication
                  </p>
                </div>
              </div>
              <AlertDialog open={showDisable2FADialog} onOpenChange={setShowDisable2FADialog}>
                <AlertDialogTrigger asChild>
                  <Button variant="outline" className="text-destructive hover:text-destructive">
                    <ShieldOff className="h-4 w-4 mr-2" />
                    Disable 2FA
                  </Button>
                </AlertDialogTrigger>
                <AlertDialogContent>
                  <AlertDialogHeader>
                    <AlertDialogTitle>Disable Two-Factor Authentication?</AlertDialogTitle>
                    <AlertDialogDescription>
                      This will remove the extra security from your account. You&apos;ll only need your password to sign in.
                    </AlertDialogDescription>
                  </AlertDialogHeader>
                  <div className="space-y-4 py-4">
                    <div className="space-y-2">
                      <Label htmlFor="disable2FAPassword">Password</Label>
                      <Input
                        id="disable2FAPassword"
                        type="password"
                        value={disable2FAPassword}
                        onChange={(e) => setDisable2FAPassword(e.target.value)}
                        placeholder="Enter your password"
                      />
                    </div>
                    <div className="space-y-2">
                      <Label htmlFor="disable2FACode">Authentication Code</Label>
                      <Input
                        id="disable2FACode"
                        type="text"
                        inputMode="numeric"
                        pattern="[0-9]*"
                        maxLength={6}
                        value={disable2FACode}
                        onChange={(e) => setDisable2FACode(e.target.value.replace(/\D/g, ''))}
                        placeholder="Enter 6-digit code"
                      />
                      <p className="text-xs text-muted-foreground">
                        Enter a code from your authenticator app
                      </p>
                    </div>
                  </div>
                  <AlertDialogFooter>
                    <AlertDialogCancel onClick={() => {
                      setDisable2FAPassword('')
                      setDisable2FACode('')
                    }}>
                      Cancel
                    </AlertDialogCancel>
                    <AlertDialogAction
                      onClick={handleDisable2FA}
                      disabled={disabling2FA || !disable2FAPassword || disable2FACode.length < 6}
                      className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
                    >
                      {disabling2FA ? (
                        <>
                          <AppLoader size="sm" className="mr-2" />
                          Disabling...
                        </>
                      ) : (
                        'Disable 2FA'
                      )}
                    </AlertDialogAction>
                  </AlertDialogFooter>
                </AlertDialogContent>
              </AlertDialog>
            </div>
          ) : (
            <div className="space-y-4">
              <div className="flex items-center gap-3 p-4 bg-warning/10 rounded-lg border border-warning/30">
                <Shield className="h-8 w-8 text-warning" />
                <div>
                  <p className="font-medium text-warning">2FA is not enabled</p>
                  <p className="text-sm text-warning/80">
                    Enable two-factor authentication for additional security
                  </p>
                </div>
              </div>
              <Button onClick={() => setShow2FASetup(true)}>
                <ShieldCheck className="h-4 w-4 mr-2" />
                Enable 2FA
              </Button>
            </div>
          )}
        </PanelBody>
      </PanelShell>

      {/* Change Password */}
      <PanelShell>
        <PanelToolbar>
          <div>
            <p className="text-sm font-medium">Change Password</p>
            <p className="text-xs text-muted-foreground">Update your password to keep your account secure</p>
          </div>
        </PanelToolbar>
        <PanelBody className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="currentPassword">Current Password</Label>
            <div className="relative">
              <Input
                id="currentPassword"
                type={showPasswords.current ? 'text' : 'password'}
                value={passwordData.currentPassword}
                onChange={(e) => setPasswordData({ ...passwordData, currentPassword: e.target.value })}
                placeholder="Enter current password"
              />
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="absolute right-0 top-0 h-full"
                onClick={() => setShowPasswords({ ...showPasswords, current: !showPasswords.current })}
              >
                {showPasswords.current ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
              </Button>
            </div>
          </div>

          <div className="space-y-2">
            <Label htmlFor="newPassword">New Password</Label>
            <div className="relative">
              <Input
                id="newPassword"
                type={showPasswords.new ? 'text' : 'password'}
                value={passwordData.newPassword}
                onChange={(e) => setPasswordData({ ...passwordData, newPassword: e.target.value })}
                placeholder="Enter new password"
              />
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="absolute right-0 top-0 h-full"
                onClick={() => setShowPasswords({ ...showPasswords, new: !showPasswords.new })}
              >
                {showPasswords.new ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
              </Button>
            </div>
          </div>

          <div className="space-y-2">
            <Label htmlFor="confirmPassword">Confirm New Password</Label>
            <div className="relative">
              <Input
                id="confirmPassword"
                type={showPasswords.confirm ? 'text' : 'password'}
                value={passwordData.confirmPassword}
                onChange={(e) => setPasswordData({ ...passwordData, confirmPassword: e.target.value })}
                placeholder="Confirm new password"
              />
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="absolute right-0 top-0 h-full"
                onClick={() => setShowPasswords({ ...showPasswords, confirm: !showPasswords.confirm })}
              >
                {showPasswords.confirm ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
              </Button>
            </div>
          </div>

        </PanelBody>
        <PanelFooter>
          <Button 
            onClick={onPasswordChange} 
            disabled={passwordLoading || !passwordData.currentPassword || !passwordData.newPassword}
          >
            {passwordLoading ? (
              <>
                <AppLoader size="sm" className="mr-2" />
                Changing...
              </>
            ) : (
              'Change Password'
            )}
          </Button>
        </PanelFooter>
      </PanelShell>

      {/* Active Sessions */}
      <PanelShell>
        <PanelToolbar>
          <div>
            <p className="text-sm font-medium">Active Sessions</p>
            <p className="text-xs text-muted-foreground">Manage your active login sessions across devices</p>
          </div>
          {sessions.length > 1 && (
            <AlertDialog>
              <AlertDialogTrigger asChild>
                <Button variant="destructive" size="sm" disabled={revokingAllSessions}>
                  {revokingAllSessions ? (
                    <AppLoader size="sm" className="mr-2" />
                  ) : (
                    <LogOut className="h-4 w-4 mr-2" />
                  )}
                  Revoke All Others
                </Button>
              </AlertDialogTrigger>
              <AlertDialogContent>
                <AlertDialogHeader>
                  <AlertDialogTitle>Revoke all other sessions?</AlertDialogTitle>
                  <AlertDialogDescription>
                    This will log you out of all other devices. You&apos;ll only remain logged in on this device.
                  </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                  <AlertDialogCancel>Cancel</AlertDialogCancel>
                  <AlertDialogAction onClick={onRevokeAllOtherSessions}>
                    Revoke All
                  </AlertDialogAction>
                </AlertDialogFooter>
              </AlertDialogContent>
            </AlertDialog>
          )}
        </PanelToolbar>
        <PanelBody className="space-y-3">
          {sessionsLoading ? (
            <div className="flex items-center justify-center py-8">
              <AppLoader size="md" />
            </div>
          ) : sessions.length === 0 ? (
            <PanelEmpty title="No active sessions found" />
          ) : (
            sessions.map((session) => (
              <div
                key={session.id}
                className={`flex items-center justify-between p-4 border rounded-lg ${
                  session.isCurrent ? 'bg-primary/5 border-primary/20' : ''
                }`}
              >
                <div className="flex items-center gap-4">
                  <div className="h-10 w-10 rounded-full bg-primary/10 flex items-center justify-center">
                    {getDeviceIcon(session.deviceName)}
                  </div>
                  <div className="space-y-1">
                    <div className="flex items-center gap-2">
                      <p className="font-medium">
                        {session.deviceName || 'Unknown Device'}
                      </p>
                      {session.isCurrent && (
                        <Badge variant="default" className="text-xs">Current</Badge>
                      )}
                    </div>
                    <div className="flex items-center gap-3 text-sm text-muted-foreground">
                      {session.ipAddress && (
                        <span className="flex items-center gap-1">
                          <Globe className="h-3 w-3" />
                          {session.ipAddress}
                        </span>
                      )}
                      <span className="flex items-center gap-1">
                        <Clock className="h-3 w-3" />
                        {formatRelativeTime(session.lastUsedAt)}
                      </span>
                    </div>
                  </div>
                </div>
                {!session.isCurrent && (
                  <AlertDialog>
                    <AlertDialogTrigger asChild>
                      <Button
                        variant="ghost"
                        size="sm"
                        className="text-destructive hover:text-destructive"
                        disabled={revokingSessionId === session.id}
                      >
                        {revokingSessionId === session.id ? (
                          <AppLoader size="sm" />
                        ) : (
                          <Trash2 className="h-4 w-4" />
                        )}
                      </Button>
                    </AlertDialogTrigger>
                    <AlertDialogContent>
                      <AlertDialogHeader>
                        <AlertDialogTitle>Revoke session?</AlertDialogTitle>
                        <AlertDialogDescription>
                          This will log out the device &quot;{session.deviceName || 'Unknown Device'}&quot;.
                          They will need to sign in again to access the account.
                        </AlertDialogDescription>
                      </AlertDialogHeader>
                      <AlertDialogFooter>
                        <AlertDialogCancel>Cancel</AlertDialogCancel>
                        <AlertDialogAction onClick={() => onRevokeSession(session.id)}>
                          Revoke
                        </AlertDialogAction>
                      </AlertDialogFooter>
                    </AlertDialogContent>
                  </AlertDialog>
                )}
              </div>
            ))
          )}
        </PanelBody>
      </PanelShell>
    </>
  )
}
