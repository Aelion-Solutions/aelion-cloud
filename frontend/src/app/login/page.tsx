'use client'

import { useState, useEffect, Suspense } from 'react'
import Image from 'next/image'
import Link from 'next/link'
import { useRouter, useSearchParams } from 'next/navigation'
import { ArrowRight, Eye, EyeOff, Settings } from 'lucide-react'
import { toast } from 'sonner'
import { PRODUCT_NAME_SHORT } from '@aelion/shared'
import { ActionButton, CheckboxControl, Field, InlineNotice } from '@/ui'
import { useAuthStore } from '@/stores/auth'
import { useAuthReady } from '@/components/providers'
import { useBrandingStore } from '@/stores/branding'
import { useConnectionStore } from '@/stores/connection'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'
import { clearCsrfTokenCache } from '@/lib/csrf'
import { formatError } from '@/lib/format-error'
import { useT, type MessageKey, type TranslateFn } from '@/lib/i18n'
import { sanitizeRedirectPath } from '@/lib/safe-redirect'
import { api } from '@/lib/api'
import { AelionLogo } from '@/components/aelion-logo'
import { AppLoader } from '@/components/app-loader'
import { CopyrightFooter } from '@/components/copyright-footer'
import { LanguageSwitcher } from '@/components/language-switcher'
import { TwoFactorSetupDialog } from '@/components/two-factor-setup-dialog'
import { TwoFactorVerifyDialog } from '@/components/two-factor-verify-dialog'
import { RecoveryKeyDialog } from '@/components/dialogs/recovery-key-dialog'

type LoginArgs = Parameters<ReturnType<typeof useAuthStore.getState>['login']>

interface LoginSuccessData {
  user: LoginArgs[0]
  accessToken: LoginArgs[1]
  expiresAt: LoginArgs[2]
  refreshExpiresAt: LoginArgs[3]
  sessionId: LoginArgs[4]
  requiresTwoFactorSetup?: LoginArgs[5]
  recoveryKey?: string | null
}

const REDIRECT_LABEL_KEYS: Record<string, MessageKey> = {
  '/dashboard': 'nav.dashboard',
  '/servers': 'nav.servers',
  '/players': 'nav.players',
  '/nodes': 'nav.nodes',
  '/groups': 'nav.groups',
  '/templates': 'nav.templates',
  '/users': 'nav.users',
  '/admin': 'nav.administration',
  '/account': 'login.redirect.account',
  '/logs': 'login.redirect.logs',
}

function getRedirectLabel(path: string, t: TranslateFn): string {
  if (path.startsWith('/servers/')) return t('login.redirect.serverDetails')
  const key = REDIRECT_LABEL_KEYS[path]
  return key ? t(key) : path
}

function LoginContent() {
  const t = useT()
  const router = useRouter()
  const searchParams = useSearchParams()
  const { isReady } = useAuthReady()
  const login = useAuthStore((state) => state.login)
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)
  const isHydrated = useAuthStore((state) => state.isHydrated)
  const connectionStatus = useConnectionStore((state) => state.status)
  const { branding } = useBrandingStore()
  const { siteName, siteDescription, logoUrl } = branding
  const [isLoading, setIsLoading] = useState(false)
  const [isCheckingSetup, setIsCheckingSetup] = useState(true)
  const [showPassword, setShowPassword] = useState(false)
  const [showForgotHelp, setShowForgotHelp] = useState(false)
  const [rememberMe, setRememberMe] = useState(false)
  const [formData, setFormData] = useState({
    username: '',
    password: '',
  })

  // 2FA state
  const [show2FADialog, setShow2FADialog] = useState(false)
  const [twoFactorToken, setTwoFactorToken] = useState<string | null>(null)
  const [twoFactorUsername, setTwoFactorUsername] = useState('')
  const [twoFactorError, setTwoFactorError] = useState<string | null>(null)

  const [enrollmentToken, setEnrollmentToken] = useState<string | null>(null)

  // Recovery key state (shown on first admin login)
  const [showRecoveryKeyDialog, setShowRecoveryKeyDialog] = useState(false)
  const [recoveryKey, setRecoveryKey] = useState<string | null>(null)
  const [pendingRedirect, setPendingRedirect] = useState<string | null>(null)

  const rawRedirect = searchParams?.get('redirect') ?? searchParams?.get('returnUrl')
  const redirectTo = sanitizeRedirectPath(rawRedirect, '/dashboard')
  const redirectReason = searchParams?.get('reason') || null

  // Check if setup is required
  useEffect(() => {
    const checkSetup = async () => {
      try {
        const response = await api.get('/api/setup/status')
        if (response.data.data?.setupRequired) {
          useAuthStore.getState().stopTokenRefreshTimer()
          clearCsrfTokenCache()
          useAuthStore.setState({
            user: null,
            accessToken: null,
            sessionId: null,
            accessTokenExpiresAt: null,
            refreshTokenExpiresAt: null,
            isAuthenticated: false,
            requiresTwoFactorSetup: false,
            isRefreshing: false,
            _refreshPromise: null,
          })
          useRuntimeSettingsStore.getState().clearCache()
          router.push('/setup')
          return
        }
      } catch {
        // If setup endpoint fails, continue to login
      } finally {
        setIsCheckingSetup(false)
      }
    }

    void checkSetup()
  }, [router])

  // Redirect if already logged in (but not if showing recovery key dialog)
  useEffect(() => {
    if (isHydrated && isReady && isAuthenticated && !showRecoveryKeyDialog) {
      router.replace(redirectTo)
    }
  }, [isAuthenticated, isHydrated, isReady, router, redirectTo, showRecoveryKeyDialog])

  const finishLogin = (data: LoginSuccessData) => {
    const {
      user,
      accessToken,
      expiresAt,
      refreshExpiresAt,
      sessionId,
      requiresTwoFactorSetup,
      recoveryKey: returnedRecoveryKey,
    } = data

    login(user, accessToken, expiresAt, refreshExpiresAt, sessionId, requiresTwoFactorSetup)

    // Check if this is first admin login with recovery key
    if (returnedRecoveryKey) {
      setRecoveryKey(returnedRecoveryKey)
      setPendingRedirect(
        requiresTwoFactorSetup ? '/account?tab=security&setup2fa=true' : redirectTo,
      )
      setShowRecoveryKeyDialog(true)
      return
    }

    // Check if 2FA is enforced but user hasn't set it up
    if (requiresTwoFactorSetup) {
      toast.warning('Two-factor authentication is required')
      router.push('/account?tab=security&setup2fa=true')
      return
    }

    toast.success('Signed in')
    router.push(redirectTo)
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()

    if (connectionStatus !== 'connected') {
      toast.error('Cannot sign in while offline. Please wait for connection.')
      return
    }

    setIsLoading(true)

    try {
      const response = await api.post('/api/auth/login', { ...formData, rememberMe })
      const data = response.data.data

      // Two-factor is required, but this account has no authenticator app yet
      if (data.requiresTwoFactorSetup && data.setupToken) {
        setEnrollmentToken(data.setupToken)
        return
      }

      // Check if 2FA is required
      if (data.requiresTwoFactor) {
        setTwoFactorToken(data.twoFactorToken)
        setTwoFactorUsername(data.user?.username || formData.username)
        setTwoFactorError(null)
        setShow2FADialog(true)
        setIsLoading(false)
        return
      }

      finishLogin(data)
    } catch (error: unknown) {
      const err = error as { response?: { status?: number } }
      if (err.response?.status === 429) {
        toast.error('Too many login attempts. Please try again later.')
      } else {
        toast.error(formatError(error, 'Invalid credentials'))
      }
    } finally {
      setIsLoading(false)
    }
  }

  const handle2FAVerify = async (code: string) => {
    if (!twoFactorToken) return

    setIsLoading(true)
    setTwoFactorError(null)

    try {
      const response = await api.post('/api/auth/login', {
        username: formData.username,
        password: formData.password,
        totpCode: code,
        twoFactorToken,
        rememberMe,
      })

      const { user, accessToken, expiresAt, refreshExpiresAt, sessionId } = response.data.data

      login(user, accessToken, expiresAt, refreshExpiresAt, sessionId)
      setShow2FADialog(false)
      toast.success('Signed in')
      router.push(redirectTo)
    } catch (error: unknown) {
      const err = error as { response?: { data?: { error?: { code?: string } } } }
      const errorCode = err.response?.data?.error?.code

      if (errorCode === '2FA_TOKEN_EXPIRED') {
        setShow2FADialog(false)
        setTwoFactorToken(null)
        toast.error('Verification expired. Please sign in again.')
      } else {
        setTwoFactorError(formatError(error, 'Invalid verification code'))
      }
    } finally {
      setIsLoading(false)
    }
  }

  const handleRecoveryKeyAcknowledge = () => {
    setShowRecoveryKeyDialog(false)
    toast.success('Instance ready')
    router.push(pendingRedirect || redirectTo)
  }

  // Show loading while checking auth state or setup
  if (!isHydrated || !isReady || isCheckingSetup) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--ae-bg-canvas)]">
        <AppLoader size="lg" />
      </div>
    )
  }

  // Already authenticated, will redirect (unless showing recovery key dialog)
  if (isAuthenticated && !showRecoveryKeyDialog) {
    return null
  }

  // If showing recovery key dialog, show it on the quiet Vantage canvas
  if (showRecoveryKeyDialog && recoveryKey) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--ae-bg-canvas)] p-4">
        <RecoveryKeyDialog
          open={showRecoveryKeyDialog}
          recoveryKey={recoveryKey}
          onAcknowledge={handleRecoveryKeyAcknowledge}
        />
      </div>
    )
  }

  const isOffline = connectionStatus !== 'connected' && connectionStatus !== 'connecting'

  return (
    <div className="flex min-h-screen flex-col bg-[var(--ae-bg-canvas)]">
      {/* Main Content - Centered */}
      <main className="flex flex-1 items-center justify-center p-4">
        <section className="w-full max-w-md rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          <div className="space-y-3 px-6 pt-6 pb-5 text-center">
            <div className="flex justify-center">
              {logoUrl ? (
                <Image
                  src={logoUrl}
                  alt={siteName || 'Logo'}
                  width={48}
                  height={48}
                  className="h-12 w-12 rounded-[var(--ae-radius-sm)] object-contain"
                />
              ) : (
                <AelionLogo size="lg" variant="icon" />
              )}
            </div>
            <div className="space-y-1">
              <h1 className="text-[1.5rem] font-medium leading-8 tracking-[-0.015em] text-[var(--ae-text-primary)]">
                {siteName || PRODUCT_NAME_SHORT}
              </h1>
              <p className="text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">
                {siteDescription || t('login.subtitle')}
              </p>
            </div>
          </div>

          <div className="space-y-4 px-6 pb-6">
            {/* Offline Notice with Setup Shortcut */}
            {isOffline ? (
              <div className="space-y-2.5">
                <InlineNotice
                  tone="warn"
                  title={t('login.serverUnavailableTitle')}
                  description={t('login.serverUnavailableDesc')}
                />
                <div className="flex items-center justify-between gap-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2">
                  <p className="text-[0.75rem] leading-4 text-[var(--ae-text-secondary)]">
                    {t('login.freshInstall')}
                  </p>
                  <ActionButton variant="outline" size="sm" asChild>
                    <Link href="/setup">
                      <Settings size={14} strokeWidth={1.5} aria-hidden="true" />
                      <span>{t('login.setupWizard')}</span>
                    </Link>
                  </ActionButton>
                </div>
              </div>
            ) : null}

            {/* Redirect reason notices */}
            {redirectReason === 'unauthorized' && !isOffline ? (
              <InlineNotice
                tone="active"
                title={t('login.authRequiredTitle')}
                description={t('login.authRequiredDesc')}
              />
            ) : null}

            {redirectReason === 'forbidden' && !isOffline ? (
              <InlineNotice
                tone="fault"
                title={t('common.accessDenied')}
                description={t('login.accessDeniedDesc')}
              />
            ) : null}

            {redirectReason === 'session_expired' && !isOffline ? (
              <InlineNotice
                tone="warn"
                title={t('login.sessionExpiredTitle')}
                description={t('login.sessionExpiredDesc')}
              />
            ) : null}

            <form onSubmit={handleSubmit} className="space-y-4">
              <Field
                id="username"
                label={t('login.usernameLabel')}
                type="text"
                placeholder={t('login.usernameLabel')}
                value={formData.username}
                onChange={(e) => setFormData({ ...formData, username: e.target.value })}
                required
                autoComplete="username"
                disabled={isOffline}
              />

              <div className="flex flex-col gap-1.5">
                <div className="flex items-center justify-between gap-2">
                  <label
                    htmlFor="password"
                    className="text-[0.8125rem] font-medium leading-5 text-[var(--ae-text-primary)]"
                  >
                    {t('login.passwordLabel')}
                  </label>
                  <button
                    type="button"
                    onClick={() => setShowForgotHelp((prev) => !prev)}
                    aria-expanded={showForgotHelp}
                    className="text-[0.75rem] font-medium text-[var(--ae-accent)] transition-colors duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-accent-hover)]"
                  >
                    {t('login.forgotPassword')}
                  </button>
                </div>

                {showForgotHelp ? (
                  <div
                    role="status"
                    className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2 text-[0.75rem] leading-4 text-[var(--ae-text-secondary)]"
                  >
                    {t('login.forgotPasswordHelp')}
                  </div>
                ) : null}

                <Field
                  id="password"
                  type={showPassword ? 'text' : 'password'}
                  placeholder={t('login.passwordLabel')}
                  value={formData.password}
                  onChange={(e) => setFormData({ ...formData, password: e.target.value })}
                  required
                  autoComplete="current-password"
                  disabled={isOffline}
                  className="pr-10"
                  trailingAdornment={
                    <button
                      type="button"
                      aria-label={showPassword ? t('login.hideSecret') : t('login.revealSecret')}
                      onClick={() => setShowPassword(!showPassword)}
                      className="inline-flex h-7 w-7 items-center justify-center rounded-[var(--ae-radius-xs)] text-[var(--ae-text-muted)] transition-colors duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
                      tabIndex={-1}
                    >
                      {showPassword ? (
                        <EyeOff size={16} strokeWidth={1.5} aria-hidden="true" />
                      ) : (
                        <Eye size={16} strokeWidth={1.5} aria-hidden="true" />
                      )}
                    </button>
                  }
                />
              </div>

              <CheckboxControl
                id="remember"
                label={t('login.rememberMe')}
                checked={rememberMe}
                onCheckedChange={(checked) => setRememberMe(checked === true)}
                disabled={isOffline}
              />

              <ActionButton
                type="submit"
                variant="primary"
                loading={isLoading}
                disabled={isLoading || isOffline}
                className="w-full"
              >
                {isLoading ? t('login.signingIn') : isOffline ? t('common.offline') : t('login.signIn')}
              </ActionButton>
            </form>
          </div>

          {/* Redirect destination footer */}
          {redirectTo !== '/dashboard' && !isOffline ? (
            <div className="flex items-center justify-center border-t border-[var(--ae-border-subtle)] px-6 py-3.5">
              <p className="flex items-center gap-1.5 text-[0.8125rem] text-[var(--ae-text-secondary)]">
                <ArrowRight size={14} strokeWidth={1.5} aria-hidden="true" />
                <span>
                  {t('login.redirectingTo')}{' '}
                  <span className="font-medium text-[var(--ae-text-primary)]">
                    {getRedirectLabel(redirectTo, t)}
                  </span>
                </span>
              </p>
            </div>
          ) : null}
        </section>
      </main>

      {/* Copyright Footer */}
      <footer className="border-t border-[var(--ae-border-subtle)] py-5 text-center">
        <CopyrightFooter variant="minimal" showInfoButton showLogo={false} />
        <div className="mt-2 flex flex-wrap items-center justify-center gap-3 text-[0.75rem] text-[var(--ae-text-muted)]">
          <Link
            href="/docs"
            className="transition-colors duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
          >
            {t('common.documentation')}
          </Link>
          <span aria-hidden="true">·</span>
          <LanguageSwitcher variant="compact" />
        </div>
      </footer>

      <TwoFactorSetupDialog
        open={enrollmentToken !== null}
        setupToken={enrollmentToken ?? undefined}
        onOpenChange={(open) => {
          if (!open) setEnrollmentToken(null)
        }}
        onSuccess={(verified) => finishLogin(verified as LoginSuccessData)}
      />

      {/* 2FA Verification Dialog */}
      <TwoFactorVerifyDialog
        open={show2FADialog}
        onOpenChange={(open) => {
          setShow2FADialog(open)
          if (!open) {
            setTwoFactorToken(null)
            setTwoFactorError(null)
          }
        }}
        username={twoFactorUsername}
        onVerify={handle2FAVerify}
        isLoading={isLoading}
        error={twoFactorError}
      />
    </div>
  )
}

function LoadingFallback() {
  return (
    <div className="flex min-h-screen items-center justify-center bg-[var(--ae-bg-canvas)]">
      <AppLoader size="lg" />
    </div>
  )
}

export default function LoginPage() {
  return (
    <Suspense fallback={<LoadingFallback />}>
      <LoginContent />
    </Suspense>
  )
}
