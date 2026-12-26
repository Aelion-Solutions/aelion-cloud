'use client'

import { useRef, useState } from 'react'
import * as AlertDialogPrimitive from '@radix-ui/react-alert-dialog'
import { getApiErrorMessage } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format-date'
import { formatError } from '@/lib/format-error'
import {
  ActionButton,
  EmptyView,
  Field,
  InlineNotice,
  Keycap,
  Sightline,
  SkeletonBlock,
  StatusMark,
  Tag,
} from '@/ui'
import {
  AlertTriangle,
  Eye,
  EyeOff,
  Trash2,
  Monitor,
  Smartphone,
  Tablet,
  Globe,
  Clock,
  LogOut,
  ShieldCheck,
  ShieldOff,
} from 'lucide-react'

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
  setPasswordData: (data: {
    currentPassword: string
    newPassword: string
    confirmPassword: string
  }) => void
  passwordLoading: boolean
  onPasswordChange: () => Promise<void>
  setShow2FASetup: (show: boolean) => void
  on2FASetupComplete: () => void
}

function getDeviceIcon(deviceName: string | null) {
  if (!deviceName) return <Globe size={16} strokeWidth={1.5} aria-hidden="true" />
  const lowerDevice = deviceName.toLowerCase()
  if (
    lowerDevice.includes('mobile') ||
    lowerDevice.includes('iphone') ||
    lowerDevice.includes('android')
  ) {
    return <Smartphone size={16} strokeWidth={1.5} aria-hidden="true" />
  }
  if (lowerDevice.includes('tablet') || lowerDevice.includes('ipad')) {
    return <Tablet size={16} strokeWidth={1.5} aria-hidden="true" />
  }
  return <Monitor size={16} strokeWidth={1.5} aria-hidden="true" />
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
  const [revokeAllConfirmOpen, setRevokeAllConfirmOpen] = useState(false)
  const [sessionToRevoke, setSessionToRevoke] = useState<Session | null>(null)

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
      toast.error(
        formatError(getApiErrorMessage(error, 'Failed to disable 2FA'), 'Failed to disable 2FA'),
      )
    } finally {
      setDisabling2FA(false)
    }
  }

  return (
    <div className="space-y-4">
      {/* Two-Factor Authentication */}
      <section
        aria-label="Two-factor authentication"
        className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
      >
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--ae-border-subtle)] px-5 py-3.5">
          <div>
            <h2 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
              Two-factor authentication
            </h2>
            <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
              Add an extra layer of security using an authenticator app
            </p>
          </div>
          <StatusMark
            tone={user?.twoFactorEnabled ? 'live' : 'warn'}
            variant="tag"
            label={user?.twoFactorEnabled ? '2FA is enabled' : '2FA is not enabled'}
          />
        </div>

        <div className="space-y-4 p-5">
          {user?.twoFactorEnabled ? (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-status-live-soft)] px-4 py-3 text-[var(--ae-status-live-soft-fg)]">
              <div className="flex items-center gap-3">
                <ShieldCheck size={18} strokeWidth={1.5} aria-hidden="true" />
                <div>
                  <p className="text-[0.875rem] font-medium">Authenticator app active</p>
                  <p className="text-[0.75rem] opacity-90">
                    Your account requires a verification code at sign-in
                  </p>
                </div>
              </div>
              <ActionButton
                variant="danger-outline"
                size="sm"
                leadingIcon={<ShieldOff size={14} strokeWidth={1.5} />}
                onClick={() => setShowDisable2FADialog(true)}
              >
                Disable 2FA
              </ActionButton>
            </div>
          ) : (
            <InlineNotice
              tone="warn"
              title="Two-factor authentication is off"
              description="Enable an authenticator app to protect your account"
              action={
                <ActionButton
                  variant="primary"
                  size="sm"
                  leadingIcon={<ShieldCheck size={14} strokeWidth={1.5} />}
                  onClick={() => setShow2FASetup(true)}
                >
                  Enable 2FA
                </ActionButton>
              }
            />
          )}
        </div>
      </section>

      {/* Change Password */}
      <section
        aria-label="Change password"
        className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
      >
        <div className="border-b border-[var(--ae-border-subtle)] px-5 py-3.5">
          <h2 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
            Change password
          </h2>
          <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
            Update your password to keep your account secure
          </p>
        </div>

        <div className="max-w-xl space-y-4 p-5">
          <Field
            id="currentPassword"
            label="Current password"
            type={showPasswords.current ? 'text' : 'password'}
            value={passwordData.currentPassword}
            onChange={(e) =>
              setPasswordData({ ...passwordData, currentPassword: e.target.value })
            }
            placeholder="Enter current password"
            trailingAdornment={
              <button
                type="button"
                aria-label={showPasswords.current ? 'Hide secret' : 'Reveal secret'}
                onClick={() =>
                  setShowPasswords({ ...showPasswords, current: !showPasswords.current })
                }
                className="inline-flex h-7 w-7 items-center justify-center rounded-[var(--ae-radius-xs)] text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]"
              >
                {showPasswords.current ? (
                  <EyeOff size={15} strokeWidth={1.5} aria-hidden="true" />
                ) : (
                  <Eye size={15} strokeWidth={1.5} aria-hidden="true" />
                )}
              </button>
            }
          />

          <Field
            id="newPassword"
            label="New password"
            type={showPasswords.new ? 'text' : 'password'}
            value={passwordData.newPassword}
            onChange={(e) => setPasswordData({ ...passwordData, newPassword: e.target.value })}
            placeholder="Enter new password"
            trailingAdornment={
              <button
                type="button"
                aria-label={showPasswords.new ? 'Hide secret' : 'Reveal secret'}
                onClick={() => setShowPasswords({ ...showPasswords, new: !showPasswords.new })}
                className="inline-flex h-7 w-7 items-center justify-center rounded-[var(--ae-radius-xs)] text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]"
              >
                {showPasswords.new ? (
                  <EyeOff size={15} strokeWidth={1.5} aria-hidden="true" />
                ) : (
                  <Eye size={15} strokeWidth={1.5} aria-hidden="true" />
                )}
              </button>
            }
          />

          <Field
            id="confirmPassword"
            label="Confirm new password"
            type={showPasswords.confirm ? 'text' : 'password'}
            value={passwordData.confirmPassword}
            onChange={(e) =>
              setPasswordData({ ...passwordData, confirmPassword: e.target.value })
            }
            placeholder="Confirm new password"
            trailingAdornment={
              <button
                type="button"
                aria-label={showPasswords.confirm ? 'Hide secret' : 'Reveal secret'}
                onClick={() =>
                  setShowPasswords({ ...showPasswords, confirm: !showPasswords.confirm })
                }
                className="inline-flex h-7 w-7 items-center justify-center rounded-[var(--ae-radius-xs)] text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]"
              >
                {showPasswords.confirm ? (
                  <EyeOff size={15} strokeWidth={1.5} aria-hidden="true" />
                ) : (
                  <Eye size={15} strokeWidth={1.5} aria-hidden="true" />
                )}
              </button>
            }
          />
        </div>

        <div className="flex items-center justify-end border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-5 py-3">
          <ActionButton
            variant="primary"
            loading={passwordLoading}
            disabled={
              passwordLoading || !passwordData.currentPassword || !passwordData.newPassword
            }
            onClick={() => void onPasswordChange()}
          >
            {passwordLoading ? 'Updating' : 'Change password'}
          </ActionButton>
        </div>
      </section>

      {/* Active Sessions */}
      <section
        aria-label="Active sessions"
        className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
      >
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--ae-border-subtle)] px-5 py-3.5">
          <div>
            <h2 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
              Active sessions
            </h2>
            <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
              Manage active login sessions across your devices
            </p>
          </div>
          {sessions.length > 1 ? (
            <ActionButton
              variant="danger-outline"
              size="sm"
              loading={revokingAllSessions}
              leadingIcon={<LogOut size={14} strokeWidth={1.5} />}
              onClick={() => setRevokeAllConfirmOpen(true)}
            >
              Revoke all others
            </ActionButton>
          ) : null}
        </div>

        <div className="divide-y divide-[var(--ae-border-subtle)]">
          {sessionsLoading ? (
            <div className="space-y-2.5 p-5">
              <SkeletonBlock className="h-14 w-full" />
              <SkeletonBlock className="h-14 w-full" />
            </div>
          ) : sessions.length === 0 ? (
            <div className="p-5">
              <EmptyView title="No active sessions found" className="border-0 bg-transparent py-6" />
            </div>
          ) : (
            sessions.map((session) => {
              const deviceLabel = session.deviceName || 'Unknown device'
              return (
                <div
                  key={session.id}
                  data-active={session.isCurrent ? 'true' : undefined}
                  className="ae-status-row relative flex items-center justify-between gap-4 py-3.5 pl-6 pr-5 transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                >
                  <Sightline
                    orientation="status-line"
                    tone={session.isCurrent ? 'live' : 'muted'}
                  />
                  <div className="flex min-w-0 items-center gap-3">
                    <span className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)]">
                      {getDeviceIcon(session.deviceName)}
                    </span>
                    <div className="min-w-0 space-y-0.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <p className="truncate text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                          {deviceLabel}
                        </p>
                        {session.isCurrent ? <Tag tone="live">Current</Tag> : null}
                      </div>
                      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                        {session.ipAddress ? (
                          <span className="inline-flex items-center gap-1">
                            <Globe size={12} strokeWidth={1.5} aria-hidden="true" />
                            <span>{session.ipAddress}</span>
                          </span>
                        ) : null}
                        <span className="inline-flex items-center gap-1">
                          <Clock size={12} strokeWidth={1.5} aria-hidden="true" />
                          <span>{formatRelativeTime(session.lastUsedAt)}</span>
                        </span>
                      </div>
                    </div>
                  </div>

                  {!session.isCurrent ? (
                    <ActionButton
                      variant="ghost"
                      size="icon"
                      aria-label={`Revoke session ${deviceLabel}`}
                      loading={revokingSessionId === session.id}
                      onClick={() => setSessionToRevoke(session)}
                      className="text-[var(--ae-status-fault)] hover:bg-[var(--ae-status-fault-soft)] hover:text-[var(--ae-status-fault)]"
                    >
                      <Trash2 size={15} strokeWidth={1.5} aria-hidden="true" />
                    </ActionButton>
                  ) : null}
                </div>
              )
            })
          )}
        </div>
      </section>

      {/* Disable 2FA AlertDialog */}
      <SecurityConfirmDialog
        open={showDisable2FADialog}
        onOpenChange={(open) => {
          setShowDisable2FADialog(open)
          if (!open) {
            setDisable2FAPassword('')
            setDisable2FACode('')
          }
        }}
        title="Disable two-factor authentication?"
        description="This removes two-factor verification from your account. Sign-in will only require your password."
        confirmLabel={disabling2FA ? 'Disabling' : 'Disable 2FA'}
        loading={disabling2FA}
        disabled={disabling2FA || !disable2FAPassword || disable2FACode.length < 6}
        onConfirm={handleDisable2FA}
      >
        <div className="space-y-3 pt-1">
          <Field
            id="disable2FAPassword"
            label="Password"
            type="password"
            value={disable2FAPassword}
            onChange={(e) => setDisable2FAPassword(e.target.value)}
            placeholder="Enter your password"
          />
          <Field
            id="disable2FACode"
            label="Authentication code"
            type="text"
            inputMode="numeric"
            pattern="[0-9]*"
            maxLength={6}
            value={disable2FACode}
            onChange={(e) => setDisable2FACode(e.target.value.replace(/\D/g, ''))}
            placeholder="Enter 6-digit code"
            hint="Enter the current code from your authenticator app"
          />
        </div>
      </SecurityConfirmDialog>

      {/* Revoke Single Session AlertDialog */}
      <SecurityConfirmDialog
        open={!!sessionToRevoke}
        onOpenChange={(open) => !open && setSessionToRevoke(null)}
        title="Revoke session?"
        description={`This signs out "${sessionToRevoke?.deviceName || 'Unknown device'}". They will need to sign in again to access the account.`}
        confirmLabel="Revoke"
        loading={!!sessionToRevoke && revokingSessionId === sessionToRevoke.id}
        onConfirm={async () => {
          if (!sessionToRevoke) return
          const id = sessionToRevoke.id
          setSessionToRevoke(null)
          await onRevokeSession(id)
        }}
      />

      {/* Revoke All Other Sessions AlertDialog */}
      <SecurityConfirmDialog
        open={revokeAllConfirmOpen}
        onOpenChange={setRevokeAllConfirmOpen}
        title="Revoke all other sessions?"
        description="This signs you out on all other devices while keeping your current session active."
        confirmLabel="Revoke all"
        loading={revokingAllSessions}
        onConfirm={async () => {
          setRevokeAllConfirmOpen(false)
          await onRevokeAllOtherSessions()
        }}
      />
    </div>
  )
}

function SecurityConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  loading = false,
  disabled = false,
  onConfirm,
  children,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  description: string
  confirmLabel: string
  loading?: boolean
  disabled?: boolean
  onConfirm: () => void | Promise<void>
  children?: React.ReactNode
}) {
  const cancelRef = useRef<HTMLButtonElement>(null)

  return (
    <AlertDialogPrimitive.Root open={open} onOpenChange={onOpenChange}>
      <AlertDialogPrimitive.Portal>
        <AlertDialogPrimitive.Overlay className="fixed inset-0 z-50 bg-black/55 backdrop-blur-[2px]" />
        <AlertDialogPrimitive.Content
          onOpenAutoFocus={(event) => {
            event.preventDefault()
            cancelRef.current?.focus()
          }}
          className="fixed left-1/2 top-1/2 z-50 flex max-h-[90vh] w-[calc(100vw-2rem)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-[var(--ae-radius-lg)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] text-[var(--ae-text-primary)] shadow-xl sm:max-w-md"
        >
          <div className="flex shrink-0 items-start gap-2.5 border-b border-[var(--ae-border-subtle)] px-6 py-4">
            <span
              aria-hidden="true"
              className="mt-0.5 inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-[var(--ae-radius-sm)] bg-[var(--ae-status-fault-soft)] text-[var(--ae-status-fault)]"
            >
              <AlertTriangle size={14} strokeWidth={1.5} />
            </span>
            <div className="min-w-0">
              <AlertDialogPrimitive.Title className="text-[1rem] font-medium leading-6 text-[var(--ae-text-primary)]">
                {title}
              </AlertDialogPrimitive.Title>
            </div>
          </div>

          <div className="min-h-0 flex-1 space-y-3 overflow-y-auto px-6 py-5">
            <AlertDialogPrimitive.Description className="text-[0.875rem] leading-relaxed text-[var(--ae-text-secondary)]">
              {description}
            </AlertDialogPrimitive.Description>
            {children}
          </div>

          <div className="flex shrink-0 items-center justify-between gap-2 border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-6 py-3.5">
            <span className="hidden items-center gap-1.5 text-[0.75rem] text-[var(--ae-text-muted)] sm:inline-flex">
              <Keycap>Esc</Keycap>
              <span>Dismiss</span>
            </span>
            <div className="ml-auto flex items-center gap-2">
              <AlertDialogPrimitive.Cancel asChild>
                <ActionButton
                  ref={cancelRef}
                  variant="secondary"
                  size="sm"
                  disabled={loading}
                >
                  Cancel
                </ActionButton>
              </AlertDialogPrimitive.Cancel>
              <ActionButton
                variant="danger"
                size="sm"
                loading={loading}
                disabled={disabled || loading}
                onClick={() => void onConfirm()}
              >
                {confirmLabel}
              </ActionButton>
            </div>
          </div>
        </AlertDialogPrimitive.Content>
      </AlertDialogPrimitive.Portal>
    </AlertDialogPrimitive.Root>
  )
}
