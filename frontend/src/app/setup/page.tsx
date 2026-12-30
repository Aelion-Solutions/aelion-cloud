'use client'

import { useState, useEffect, useCallback } from 'react'
import Link from 'next/link'
import { useRouter } from 'next/navigation'
import {
  ArrowRight,
  ArrowLeft,
  CheckCircle2,
  RefreshCw,
  BookOpen,
  ExternalLink,
} from 'lucide-react'
import { toast } from 'sonner'
import {
  PRODUCT_NAME_SHORT,
  PRODUCT_TAGLINE,
  DEFAULT_SECURITY,
  buildSetupSubmissionPayload,
  getVersionString,
  inferSetupUrls,
  isValidSetupEmail,
} from '@aelion/shared'
import { ActionButton, InlineNotice, Sightline } from '@/ui'
import { api } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { clearCsrfTokenCache } from '@/lib/csrf'
import { cn } from '@/lib/utils'
import type { SetupData } from '@/types/setup'
import { AppLoader } from '@/components/app-loader'
import { CopyrightFooter } from '@/components/copyright-footer'
import { AelionLogo } from '@/components/aelion-logo'
import { useAuthStore } from '@/stores/auth'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'
import { ConnectionStep } from './_components/connection-step'
import { WelcomeStep } from './_components/welcome-step'
import { TokenStep, type TokenVerifyStatus } from './_components/token-step'
import { AdminStep } from './_components/admin-step'
import { BrandingStep } from './_components/branding-step'
import { UrlsStep } from './_components/urls-step'
import { SecurityStep } from './_components/security-step'
import { CompleteStep } from './_components/complete-step'
import { SETUP_DOCS, SetupDocsLink, type SetupDocsStep } from './_components/setup-docs'

const WIZARD_STEPS = [
  { id: 'welcome', title: 'Environment', description: 'Dependencies and preflight' },
  { id: 'token', title: 'Verify access', description: 'Setup token' },
  { id: 'admin', title: 'Admin account', description: 'Panel operator credentials' },
  { id: 'branding', title: 'Branding', description: 'Site name and description' },
  { id: 'urls', title: 'URLs', description: 'Public panel origin' },
  { id: 'security', title: 'Security', description: 'Access and session defaults' },
] as const

const STEPS = [{ id: 'connection' }, ...WIZARD_STEPS, { id: 'complete' }] as const

type StepId = (typeof STEPS)[number]['id']

/** Drop stale auth/settings when this origin still has setup pending (or just finished). */
function clearStaleClientStateForSetup() {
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
}

// The installer prints a link that carries the setup token in the fragment,
// which browsers never send to the server.
function setupTokenFromLink(): string {
  if (typeof window === 'undefined') return ''
  return new URLSearchParams(window.location.hash.slice(1)).get('token') ?? ''
}

interface SetupResult {
  admin: {
    username: string
    email: string
    password: string
  }
  message: string
}

export default function SetupPage() {
  const router = useRouter()
  const [isLoading, setIsLoading] = useState(true)
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [currentStep, setCurrentStep] = useState<StepId>('welcome')
  const [setupComplete, setSetupComplete] = useState<SetupResult | null>(null)
  const [backendOffline, setBackendOffline] = useState(false)
  const [isRetrying, setIsRetrying] = useState(false)
  const [connectionError, setConnectionError] = useState<string | null>(null)
  const [servicesReady, setServicesReady] = useState(false)
  const handleHealthCheck = useCallback((ready: boolean) => {
    setServicesReady(ready)
  }, [])
  const handleHealthLoading = useCallback(() => {}, [])
  const initialUrls = inferSetupUrls(
    typeof window !== 'undefined' ? window.location.origin : 'http://localhost:3000',
  )
  const [formData, setFormData] = useState<SetupData>({
    setupToken: setupTokenFromLink(),
    adminUsername: 'admin',
    adminEmail: '',
    adminPassword: '',
    siteName: PRODUCT_NAME_SHORT,
    siteDescription: PRODUCT_TAGLINE,
    frontendUrl: initialUrls.frontendUrl,
    backendUrl: initialUrls.backendUrl,
    allowRegistration: DEFAULT_SECURITY.allowRegistration,
    requireEmailVerification: DEFAULT_SECURITY.requireEmailVerification,
    sessionTimeout: DEFAULT_SECURITY.sessionTimeout,
    maxLoginAttempts: DEFAULT_SECURITY.maxLoginAttempts,
    twoFactorEnabled: DEFAULT_SECURITY.twoFactorEnabled,
  })

  const [customPassword, setCustomPassword] = useState(false)
  const [confirmPassword, setConfirmPassword] = useState('')
  const [tokenVerifyStatus, setTokenVerifyStatus] = useState<TokenVerifyStatus>('idle')

  // Keep the token out of the address bar and the browser history.
  useEffect(() => {
    if (window.location.hash.startsWith('#token=')) {
      window.history.replaceState(null, '', window.location.pathname + window.location.search)
    }
  }, [])

  const handleCustomPasswordChange = useCallback((value: boolean) => {
    setCustomPassword(value)

    if (!value) {
      setConfirmPassword('')
      setFormData((prev) => ({ ...prev, adminPassword: '' }))
    }
  }, [])

  const checkBackendConnection = useCallback(async () => {
    setConnectionError(null)

    try {
      const response = await api.get('/api/setup/status')

      setBackendOffline(false)

      if (response.data.data && !response.data.data.setupRequired) {
        router.push('/login')
        return true
      }
      clearStaleClientStateForSetup()
      return false
    } catch (error: unknown) {
      const err = error as {
        code?: string
        message?: string
        response?: { status: number; data?: { message?: string } }
      }

      if (
        err.code === 'ERR_NETWORK' ||
        err.code === 'ECONNABORTED' ||
        err.code === 'ERR_BAD_REQUEST' ||
        err.message?.includes('Network Error') ||
        err.message?.includes('timeout') ||
        !err.response
      ) {
        setBackendOffline(true)
        setConnectionError('The panel is not ready — start it and its dependencies, then retry')
      } else if (err.response?.status === 404) {
        setConnectionError('Panel reachable but setup endpoint not found')
        setBackendOffline(true)
      } else if (err.response?.status) {
        setBackendOffline(false)
        setConnectionError(`Panel returned error: ${err.response.status}`)
      } else {
        setBackendOffline(true)
        setConnectionError(`Failed to reach the panel: ${formatError(error, 'Unknown error')}`)
      }
      return false
    }
  }, [router])

  useEffect(() => {
    const checkSetup = async () => {
      setConnectionError(null)

      try {
        const response = await api.get('/api/setup/status')

        if (response.data.data && !response.data.data.setupRequired) {
          router.push('/login')
          return
        }
        clearStaleClientStateForSetup()
        setBackendOffline(false)
        setCurrentStep('welcome')
      } catch (error: unknown) {
        const err = error as { code?: string; message?: string; response?: { status: number } }

        if (
          err.code === 'ERR_NETWORK' ||
          err.message?.includes('Network Error') ||
          err.code === 'ECONNABORTED'
        ) {
          setBackendOffline(true)
          setCurrentStep('connection')
          setConnectionError('The panel is not ready — start it and its dependencies, then retry')
        } else if (err.response?.status === 404) {
          setBackendOffline(true)
          setCurrentStep('connection')
          setConnectionError('Panel reachable but setup endpoint not found')
        } else {
          setBackendOffline(false)
          setCurrentStep('welcome')
        }
      } finally {
        setIsLoading(false)
      }
    }

    void checkSetup()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const retryBackendConnection = async () => {
    setIsRetrying(true)
    await checkBackendConnection()
    setIsRetrying(false)
  }

  const updateFormData = useCallback((updates: Partial<SetupData>) => {
    setFormData((prev) => ({ ...prev, ...updates }))
  }, [])

  const canGoNext = () => {
    if (backendOffline && currentStep !== 'connection') return false

    switch (currentStep) {
      case 'connection':
        return !backendOffline
      case 'welcome':
        return servicesReady
      case 'token':
        return tokenVerifyStatus === 'valid'
      case 'admin':
        if (!formData.adminUsername.trim() || !isValidSetupEmail(formData.adminEmail)) return false
        if (customPassword) {
          if (formData.adminPassword.length < 8) return false
          if (formData.adminPassword !== confirmPassword) return false
        }
        return true
      case 'branding':
        return formData.siteName.trim().length > 0
      case 'urls':
        return (formData.backendUrl || formData.frontendUrl).trim().length > 0
      case 'security':
        return true
      default:
        return true
    }
  }

  const goNext = () => {
    const idx = STEPS.findIndex((s) => s.id === currentStep)
    if (idx < STEPS.length - 1) {
      if (currentStep === 'security') {
        void handleSubmit()
      } else {
        const nextStep = currentStep === 'connection' ? 'welcome' : STEPS[idx + 1].id
        setCurrentStep(nextStep)
      }
    }
  }

  const goBack = () => {
    const idx = STEPS.findIndex((s) => s.id === currentStep)
    if (idx > 0) {
      const prev = STEPS[idx - 1].id
      if (prev === 'connection' && !backendOffline) {
        setCurrentStep('welcome')
        return
      }
      setCurrentStep(prev)
    }
  }

  const handleSubmit = async () => {
    setIsSubmitting(true)

    try {
      const response = await api.post(
        '/api/setup/complete',
        buildSetupSubmissionPayload(formData, customPassword),
        { headers: { 'X-Setup-Token': formData.setupToken } },
      )

      if (response.data.success && response.data.data) {
        clearStaleClientStateForSetup()
        await useRuntimeSettingsStore.getState().initialize()
        setSetupComplete(response.data.data)
        setCurrentStep('complete')
        toast.success('Setup complete')
      } else {
        throw new Error(response.data.error?.message || 'Setup failed')
      }
    } catch (error: unknown) {
      toast.error(formatError(error, 'Setup failed'))
    } finally {
      setIsSubmitting(false)
    }
  }

  const goToLogin = () => {
    router.push('/login')
  }

  if (isLoading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--ae-bg-canvas)]">
        <div className="flex flex-col items-center gap-4">
          <AelionLogo size="lg" variant="icon" />
          <div className="flex flex-col items-center gap-2">
            <AppLoader size="md" />
            <p className="text-[0.875rem] text-[var(--ae-text-muted)]">Preparing setup</p>
          </div>
        </div>
      </div>
    )
  }

  const renderStepContent = () => {
    switch (currentStep) {
      case 'connection':
        return (
          <ConnectionStep
            checkBackendConnection={checkBackendConnection}
            isRetrying={isRetrying}
            setIsRetrying={setIsRetrying}
            connectionError={connectionError}
            backendOffline={backendOffline}
          />
        )
      case 'welcome':
        return (
          <WelcomeStep
            onHealthCheck={handleHealthCheck}
            onHealthLoading={handleHealthLoading}
          />
        )
      case 'token':
        return (
          <TokenStep
            formData={formData}
            updateFormData={updateFormData}
            onVerifyStatusChange={setTokenVerifyStatus}
          />
        )
      case 'admin':
        return (
          <AdminStep
            formData={formData}
            updateFormData={updateFormData}
            useCustomPassword={customPassword}
            setUseCustomPassword={handleCustomPasswordChange}
            confirmPassword={confirmPassword}
            setConfirmPassword={setConfirmPassword}
          />
        )
      case 'branding':
        return <BrandingStep formData={formData} updateFormData={updateFormData} />
      case 'urls':
        return <UrlsStep formData={formData} updateFormData={updateFormData} />
      case 'security':
        return <SecurityStep formData={formData} updateFormData={updateFormData} />
      case 'complete':
        return setupComplete ? (
          <CompleteStep setupComplete={setupComplete} goToLogin={goToLogin} />
        ) : null
    }
  }

  const wizardStepIndex = WIZARD_STEPS.findIndex((s) => s.id === currentStep)
  const showStepper = currentStep !== 'complete' && currentStep !== 'connection'
  const isFirstWizardStep = currentStep === 'welcome'
  const stepLabel =
    wizardStepIndex >= 0
      ? `Step ${wizardStepIndex + 1} of ${WIZARD_STEPS.length}`
      : currentStep === 'connection'
        ? 'Panel not ready'
        : 'Complete'
  const docsStep: SetupDocsStep =
    currentStep in SETUP_DOCS ? (currentStep as SetupDocsStep) : 'welcome'

  return (
    <div className="flex min-h-screen flex-col bg-[var(--ae-bg-canvas)]">
      <main className="flex flex-1 flex-col items-center justify-center px-4 py-6 sm:px-6">
        <div className="flex w-full max-w-5xl min-h-[min(700px,calc(100vh-6rem))] flex-col overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          {/* Single top brand & step header — ONE owl emblem for the entire setup frame */}
          <header className="flex items-center justify-between gap-4 border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-5 py-3.5">
            <div className="flex min-w-0 items-center gap-2.5">
              <AelionLogo size="sm" variant="icon" />
              <span className="text-[0.9375rem] font-medium tracking-[-0.01em] text-[var(--ae-text-primary)]">
                {PRODUCT_NAME_SHORT}
              </span>
              <span className="text-[var(--ae-border-control)]" aria-hidden="true">
                /
              </span>
              <span className="truncate text-[0.8125rem] text-[var(--ae-text-secondary)]">
                Initial setup
              </span>
            </div>

            <div className="flex shrink-0 items-center gap-3">
              <span className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-secondary)]">
                {stepLabel}
              </span>
              <div className="md:hidden">
                <SetupDocsLink step={docsStep} />
              </div>
            </div>
          </header>

          {/* Mobile step progress bar */}
          {showStepper ? (
            <div className="flex gap-1 border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-5 py-2 md:hidden">
              {WIZARD_STEPS.map((step, idx) => (
                <span
                  key={step.id}
                  className={cn(
                    'h-1 flex-1 rounded-full transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                    wizardStepIndex === idx
                      ? 'bg-[var(--ae-accent)]'
                      : wizardStepIndex > idx
                        ? 'bg-[var(--ae-status-live)]'
                        : 'bg-[var(--ae-border-subtle)]',
                  )}
                />
              ))}
            </div>
          ) : null}

          {/* Two-column body */}
          <div className="flex min-h-0 flex-1">
            {/* Left step rail */}
            <aside className="hidden w-[232px] shrink-0 flex-col border-r border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-4 md:flex lg:w-[252px]">
              {showStepper ? (
                <nav className="flex flex-1 flex-col gap-1" aria-label="Setup steps">
                  {WIZARD_STEPS.map((step, idx) => {
                    const isActive = step.id === currentStep
                    const isPast = wizardStepIndex > idx
                    return (
                      <div
                        key={step.id}
                        aria-current={isActive ? 'step' : undefined}
                        className={cn(
                          'relative flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] py-2.5 pr-2.5 pl-3.5',
                          isActive &&
                            'bg-[var(--ae-bg-surface)] border border-[var(--ae-border-subtle)]',
                        )}
                      >
                        {isActive ? (
                          <Sightline
                            orientation="vertical"
                            tone="accent"
                            className="absolute left-1.5 top-1/2 -translate-y-1/2"
                          />
                        ) : isPast ? (
                          <Sightline
                            orientation="vertical"
                            tone="live"
                            className="absolute left-1.5 top-1/2 -translate-y-1/2"
                          />
                        ) : null}

                        <span
                          className={cn(
                            'mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-[var(--ae-radius-xs)] border font-mono text-[0.75rem] font-medium tabular-nums',
                            isActive &&
                              'border-[var(--ae-accent)] bg-[var(--ae-accent-soft)] text-[var(--ae-accent-soft-fg)]',
                            isPast &&
                              'border-transparent bg-[var(--ae-status-live-soft)] text-[var(--ae-status-live-soft-fg)]',
                            !isActive &&
                              !isPast &&
                              'border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] text-[var(--ae-text-muted)]',
                          )}
                        >
                          {isPast ? (
                            <CheckCircle2 size={12} strokeWidth={1.5} aria-hidden="true" />
                          ) : (
                            idx + 1
                          )}
                        </span>
                        <div className="min-w-0">
                          <p
                            className={cn(
                              'text-[0.8125rem] font-medium leading-4',
                              isActive
                                ? 'text-[var(--ae-text-primary)]'
                                : isPast
                                  ? 'text-[var(--ae-text-secondary)]'
                                  : 'text-[var(--ae-text-muted)]',
                            )}
                          >
                            {step.title}
                          </p>
                          <p className="mt-0.5 text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
                            {step.description}
                          </p>
                        </div>
                      </div>
                    )
                  })}
                </nav>
              ) : (
                <div className="flex-1 text-[0.8125rem] leading-5 text-[var(--ae-text-secondary)]">
                  {currentStep === 'connection' ? (
                    <p>Start the panel and its dependencies, then retry</p>
                  ) : (
                    <p>Control plane ready — sign in with the admin account you created</p>
                  )}
                </div>
              )}

              <div className="mt-auto space-y-3 pt-4">
                <div className="space-y-1.5 border-t border-[var(--ae-border-subtle)] pt-3">
                  <p className="text-[0.75rem] font-medium text-[var(--ae-text-secondary)]">
                    Documentation
                  </p>
                  <SetupDocsLink step={docsStep} compact={false} className="w-full" />
                  {docsStep !== 'welcome' ? (
                    <Link
                      href="/docs/setup"
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex items-center gap-1.5 text-[0.75rem] text-[var(--ae-text-muted)] transition-colors duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
                    >
                      <BookOpen size={13} strokeWidth={1.5} className="shrink-0" aria-hidden="true" />
                      <span>All setup docs</span>
                      <ExternalLink
                        size={12}
                        strokeWidth={1.5}
                        className="shrink-0 opacity-75"
                        aria-hidden="true"
                      />
                    </Link>
                  ) : null}
                </div>
                <div className="space-y-0.5 font-mono text-[0.75rem] leading-4 text-[var(--ae-text-muted)] tabular-nums">
                  <p>{getVersionString()}</p>
                  <p
                    className="truncate"
                    title={`${process.env.NEXT_PUBLIC_GIT_BRANCH ?? 'unknown'} @ ${process.env.NEXT_PUBLIC_GIT_SHA ?? 'unknown'}`}
                  >
                    {process.env.NEXT_PUBLIC_GIT_BRANCH ?? 'unknown'}
                    <span className="opacity-50"> · </span>
                    {process.env.NEXT_PUBLIC_GIT_SHA ?? 'unknown'}
                  </p>
                </div>
              </div>
            </aside>

            {/* Right step content pane */}
            <div className="flex min-w-0 flex-1 flex-col">
              {backendOffline && currentStep !== 'connection' ? (
                <div className="border-b border-[var(--ae-border-subtle)] px-5 py-3 sm:px-6">
                  <InlineNotice
                    tone="fault"
                    title="Panel not ready"
                    description="Start the panel and its dependencies, then retry"
                    action={
                      <ActionButton
                        variant="outline"
                        size="sm"
                        loading={isRetrying}
                        leadingIcon={<RefreshCw size={14} strokeWidth={1.5} />}
                        onClick={retryBackendConnection}
                      >
                        Retry
                      </ActionButton>
                    }
                  />
                </div>
              ) : null}

              <div className="flex flex-1 flex-col px-5 py-5 sm:px-6 sm:py-6">
                <div className="flex-1">{renderStepContent()}</div>

                {currentStep !== 'complete' ? (
                  <div className="mt-6 flex items-center justify-between gap-3 border-t border-[var(--ae-border-subtle)] pt-4">
                    <ActionButton
                      variant="ghost"
                      size="sm"
                      disabled={isFirstWizardStep || currentStep === 'connection'}
                      tabIndex={isFirstWizardStep || currentStep === 'connection' ? -1 : undefined}
                      leadingIcon={<ArrowLeft size={14} strokeWidth={1.5} />}
                      onClick={goBack}
                    >
                      Back
                    </ActionButton>

                    <ActionButton
                      variant="primary"
                      size="md"
                      loading={isSubmitting}
                      disabled={!canGoNext() || isSubmitting}
                      trailingIcon={
                        currentStep === 'security' ? (
                          <CheckCircle2 size={15} strokeWidth={1.5} />
                        ) : (
                          <ArrowRight size={15} strokeWidth={1.5} />
                        )
                      }
                      onClick={goNext}
                      className="min-w-[8.5rem]"
                    >
                      {isSubmitting
                        ? 'Finishing'
                        : currentStep === 'security'
                          ? 'Complete setup'
                          : 'Continue'}
                    </ActionButton>
                  </div>
                ) : null}
              </div>
            </div>
          </div>
        </div>
      </main>

      <footer className="border-t border-[var(--ae-border-subtle)] py-3 text-center">
        <CopyrightFooter variant="minimal" showInfoButton showLogo={false} />
      </footer>
    </div>
  )
}
