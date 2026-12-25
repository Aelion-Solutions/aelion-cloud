'use client'

import { useState, useEffect, useCallback } from 'react'
import { useRouter } from 'next/navigation'
import { api } from '@/lib/api'
import { PRODUCT_NAME_SHORT, PRODUCT_TAGLINE, DEFAULT_SECURITY, buildSetupSubmissionPayload, getVersionString, inferSetupUrls } from '@aelion/shared'
import type { SetupData } from '@/types/setup'
import { Button } from '@/components/ui/button'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { toast } from 'sonner'
import {
  ArrowRight,
  ArrowLeft,
  WifiOff,
  CheckCircle2,
  RefreshCw,
  BookOpen,
  ExternalLink,
} from 'lucide-react'
import Link from 'next/link'
import { AppLoader } from '@/components/app-loader'
import { CopyrightFooter } from '@/components/copyright-footer'
import { AelionLogo } from '@/components/aelion-logo'
import { ConnectionStep } from './_components/connection-step'
import { WelcomeStep } from './_components/welcome-step'
import { TokenStep, type TokenVerifyStatus } from './_components/token-step'
import { AdminStep } from './_components/admin-step'
import { BrandingStep } from './_components/branding-step'
import { UrlsStep } from './_components/urls-step'
import { SecurityStep } from './_components/security-step'
import { CompleteStep } from './_components/complete-step'
import { SETUP_DOCS, SetupDocsLink, type SetupDocsStep } from './_components/setup-docs'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'
import { clearCsrfTokenCache } from '@/lib/csrf'

const WIZARD_STEPS = [
  { id: 'welcome', title: 'Welcome', description: 'Dependencies & overview' },
  { id: 'token', title: 'Verify Access', description: 'Setup token' },
  { id: 'admin', title: 'Admin Account', description: 'Panel operator credentials' },
  { id: 'branding', title: 'Branding', description: 'Site name & description' },
  { id: 'urls', title: 'URLs', description: 'Public panel origin' },
  { id: 'security', title: 'Security', description: 'Access & session defaults' },
] as const

const STEPS = [
  { id: 'connection' },
  ...WIZARD_STEPS,
  { id: 'complete' },
] as const

type StepId = typeof STEPS[number]['id']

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
  const handleHealthLoading = useCallback(() => {
  }, [])
  const initialUrls = inferSetupUrls(
    typeof window !== 'undefined' ? window.location.origin : 'http://localhost:3000',
  )
  const [formData, setFormData] = useState<SetupData>({
    setupToken: '',
    adminUsername: 'admin',
    adminEmail: '',
    adminPassword: '',
    siteName: PRODUCT_NAME_SHORT,
    siteDescription: PRODUCT_TAGLINE,
    frontendUrl: initialUrls.frontendUrl,
    backendUrl: initialUrls.backendUrl,
    allowRegistration: DEFAULT_SECURITY.allowRegistration,
    requireEmailVerification: DEFAULT_SECURITY.requireEmailVerification,
    sessionTimeout: `${DEFAULT_SECURITY.refreshTokenDays}d`,
    maxLoginAttempts: DEFAULT_SECURITY.maxLoginAttempts,
    twoFactorEnabled: DEFAULT_SECURITY.twoFactorEnabled,
  })

  const [customPassword, setCustomPassword] = useState(false)
  const [confirmPassword, setConfirmPassword] = useState('')
  const [tokenVerifyStatus, setTokenVerifyStatus] = useState<TokenVerifyStatus>('idle')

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
      const err = error as { code?: string; message?: string; response?: { status: number; data?: { message?: string } } }

      if (err.code === 'ERR_NETWORK' || err.code === 'ECONNABORTED' || err.code === 'ERR_BAD_REQUEST' ||
          err.message?.includes('Network Error') || err.message?.includes('timeout') || !err.response) {
        setBackendOffline(true)
        setConnectionError('The panel is not ready. Start it and its dependencies, then retry.')
      } else if (err.response?.status === 404) {
        setConnectionError('Panel reachable but setup endpoint not found.')
        setBackendOffline(true)
      } else if (err.response?.status) {
        setBackendOffline(false)
        setConnectionError(`Panel returned error: ${err.response.status}. Setup may still work.`)
      } else {
        setBackendOffline(true)
        setConnectionError(`Failed to reach the panel: ${err.message || 'Unknown error'}`)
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

        if (err.code === 'ERR_NETWORK' || err.message?.includes('Network Error') || err.code === 'ECONNABORTED') {
          setBackendOffline(true)
          setCurrentStep('connection')
          setConnectionError('The panel is not ready. Start it and its dependencies, then retry.')
        } else if (err.response?.status === 404) {
          setBackendOffline(true)
          setCurrentStep('connection')
          setConnectionError('Panel reachable but setup endpoint not found.')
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
    setFormData(prev => ({ ...prev, ...updates }))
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
        if (!formData.adminUsername || !formData.adminEmail) return false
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
    const idx = STEPS.findIndex(s => s.id === currentStep)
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
    const idx = STEPS.findIndex(s => s.id === currentStep)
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
        toast.success('Setup completed successfully!')
      } else {
        throw new Error(response.data.error?.message || 'Setup failed')
      }
    } catch (error: unknown) {
      const err = error as { response?: { data?: { error?: { message?: string } } }, message?: string }
      const message = err.response?.data?.error?.message || err.message || 'Setup failed'
      toast.error(message)
    } finally {
      setIsSubmitting(false)
    }
  }

  const goToLogin = () => {
    router.push('/login')
  }

  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-background">
        <div className="flex flex-col items-center gap-4">
          <AelionLogo size="lg" variant="wordmark" />
          <div className="flex flex-col items-center gap-2">
            <AppLoader size="md" />
            <p className="text-muted-foreground text-sm">Preparing setup…</p>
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
        return setupComplete ? <CompleteStep setupComplete={setupComplete} goToLogin={goToLogin} /> : null
    }
  }

  const wizardStepIndex = WIZARD_STEPS.findIndex(s => s.id === currentStep)
  const showStepper = currentStep !== 'complete' && currentStep !== 'connection'
  const isFirstWizardStep = currentStep === 'welcome'
  const stepLabel =
    wizardStepIndex >= 0
      ? `Step ${wizardStepIndex + 1} of ${WIZARD_STEPS.length}`
      : currentStep === 'connection'
        ? 'Panel not ready'
        : null
  const docsStep: SetupDocsStep =
    currentStep in SETUP_DOCS ? (currentStep as SetupDocsStep) : 'welcome'

  return (
    <div className="min-h-screen flex flex-col bg-background">
      <div
        className="pointer-events-none fixed inset-0 opacity-[0.35]"
        style={{
          backgroundImage:
            'linear-gradient(rgba(255,255,255,0.015) 1px, transparent 1px), linear-gradient(90deg, rgba(255,255,255,0.015) 1px, transparent 1px)',
          backgroundSize: '48px 48px',
        }}
      />

      <div className="relative flex flex-1 flex-col items-center justify-center px-4 py-6 sm:px-6">
        <div className="flex w-full max-w-5xl min-h-[min(720px,calc(100vh-6rem))] overflow-hidden rounded-md border border-border/80 bg-card">
          {/* Left rail */}
          <aside className="hidden w-[240px] shrink-0 flex-col border-r border-border/80 bg-muted/20 p-5 md:flex lg:w-[260px]">
            <div className="mb-6">
              <AelionLogo size="md" variant="wordmark" />
              <p className="mt-3 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
                Initial setup
              </p>
              {stepLabel && (
                <p className="mt-1 text-sm text-foreground">{stepLabel}</p>
              )}
            </div>

            {showStepper ? (
              <nav className="flex flex-1 flex-col gap-0.5" aria-label="Setup steps">
                {WIZARD_STEPS.map((step, idx) => {
                  const isActive = step.id === currentStep
                  const isPast = wizardStepIndex > idx
                  return (
                    <div
                      key={step.id}
                      className={cn(
                        'flex items-start gap-3 rounded-sm px-2 py-2.5',
                        isActive && 'bg-background border border-border/70',
                      )}
                    >
                      <span
                        className={cn(
                          'mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-sm border text-[11px] font-semibold tabular-nums',
                          isActive && 'border-primary bg-primary/10 text-primary',
                          isPast && 'border-success/40 bg-success/10 text-success',
                          !isActive && !isPast && 'border-border text-muted-foreground',
                        )}
                      >
                        {isPast ? <CheckCircle2 className="h-3.5 w-3.5" /> : idx + 1}
                      </span>
                      <div className="min-w-0 pt-0.5">
                        <p
                          className={cn(
                            'text-sm font-medium leading-none',
                            isActive ? 'text-foreground' : isPast ? 'text-foreground/80' : 'text-muted-foreground',
                          )}
                        >
                          {step.title}
                        </p>
                        <p className="mt-1 text-[11px] leading-snug text-muted-foreground">
                          {step.description}
                        </p>
                      </div>
                    </div>
                  )
                })}
              </nav>
            ) : (
              <div className="flex-1 text-xs text-muted-foreground leading-relaxed">
                {currentStep === 'connection' ? (
                  <p>Start the panel and its dependencies, then retry.</p>
                ) : (
                  <p>Control plane is ready. Sign in with the admin account you just created.</p>
                )}
              </div>
            )}

            <div className="mt-auto space-y-3 pt-4">
              <div className="space-y-1.5 border-t border-border/60 pt-3">
                <p className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
                  Documentation
                </p>
                <SetupDocsLink step={docsStep} compact={false} className="w-full" />
                {docsStep !== 'welcome' && (
                  <Link
                    href="/docs/setup"
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex items-center gap-1.5 text-[11px] text-muted-foreground transition-colors hover:text-foreground"
                  >
                    <BookOpen className="h-3 w-3 shrink-0" />
                    All setup docs
                    <ExternalLink className="h-3 w-3 shrink-0 opacity-70" />
                  </Link>
                )}
              </div>
              <div className="space-y-0.5 font-mono text-[10px] leading-snug text-muted-foreground tabular-nums">
                <p>{getVersionString()}</p>
                <p
                  className="truncate"
                  title={`${process.env.NEXT_PUBLIC_GIT_BRANCH ?? 'unknown'} @ ${process.env.NEXT_PUBLIC_GIT_SHA ?? 'unknown'}`}
                >
                  {process.env.NEXT_PUBLIC_GIT_BRANCH ?? 'unknown'}
                  <span className="text-muted-foreground/50"> · </span>
                  {process.env.NEXT_PUBLIC_GIT_SHA ?? 'unknown'}
                </p>
              </div>
            </div>
          </aside>

          {/* Right pane */}
          <div className="flex min-w-0 flex-1 flex-col">
            {/* Mobile step indicator */}
            {showStepper && (
              <div className="flex items-center justify-between gap-3 border-b border-border/80 px-4 py-3 md:hidden">
                <div className="flex items-center gap-2 min-w-0">
                  <AelionLogo size="sm" variant="icon" />
                  <span className="truncate text-sm font-medium">{stepLabel}</span>
                </div>
                <div className="flex shrink-0 items-center gap-2">
                  <SetupDocsLink step={docsStep} />
                  <div className="flex gap-1">
                    {WIZARD_STEPS.map((step, idx) => (
                      <span
                        key={step.id}
                        className={cn(
                          'h-1.5 w-4 rounded-sm',
                          wizardStepIndex === idx
                            ? 'bg-primary'
                            : wizardStepIndex > idx
                              ? 'bg-success/70'
                              : 'bg-muted',
                        )}
                      />
                    ))}
                  </div>
                </div>
              </div>
            )}

            {backendOffline && currentStep !== 'connection' && (
              <div className="border-b border-destructive/20 px-5 py-3">
                <Alert className="bg-destructive/10 border-destructive/30 py-2">
                  <WifiOff className="h-4 w-4 text-destructive" />
                  <AlertTitle className="text-destructive text-sm">Panel not ready</AlertTitle>
                  <AlertDescription className="text-destructive/80 text-xs">
                    <div className="mt-1 flex flex-wrap items-center gap-2">
                      <span>Start the panel and its dependencies, then retry.</span>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={retryBackendConnection}
                        disabled={isRetrying}
                        className="h-7 border-destructive/30 text-destructive hover:bg-destructive/10"
                      >
                        {isRetrying ? (
                          <AppLoader size="sm" className="mr-1" />
                        ) : (
                          <RefreshCw className="mr-1 h-3 w-3" />
                        )}
                        Retry
                      </Button>
                    </div>
                  </AlertDescription>
                </Alert>
              </div>
            )}

            <div className="flex flex-1 flex-col px-5 py-5 sm:px-6 sm:py-6">
              <div className="flex-1">{renderStepContent()}</div>

              {currentStep !== 'complete' && (
                <div className="mt-5 flex items-center justify-between gap-3 border-t border-border/80 pt-4">
                  <div className="flex items-center gap-3">
                    {isFirstWizardStep || currentStep === 'connection' ? (
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled
                        className="h-8 px-2 text-muted-foreground/40 pointer-events-none"
                        tabIndex={-1}
                      >
                        <ArrowLeft className="mr-1.5 h-3.5 w-3.5" />
                        Back
                      </Button>
                    ) : (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={goBack}
                        className="h-8 text-muted-foreground hover:text-foreground"
                      >
                        <ArrowLeft className="mr-1.5 h-3.5 w-3.5" />
                        Back
                      </Button>
                    )}
                    {stepLabel && (
                      <span className="hidden text-xs text-muted-foreground sm:inline md:hidden">
                        {stepLabel}
                      </span>
                    )}
                  </div>

                  <Button
                    size="sm"
                    onClick={goNext}
                    disabled={!canGoNext() || isSubmitting}
                    className="h-8 min-w-[7.5rem]"
                  >
                    {isSubmitting ? (
                      <>
                        <AppLoader size="sm" className="mr-1.5" />
                        Finishing…
                      </>
                    ) : currentStep === 'security' ? (
                      <>
                        Complete setup
                        <CheckCircle2 className="ml-1.5 h-3.5 w-3.5" />
                      </>
                    ) : (
                      <>
                        Continue
                        <ArrowRight className="ml-1.5 h-3.5 w-3.5" />
                      </>
                    )}
                  </Button>
                </div>
              )}
            </div>
          </div>
        </div>
      </div>

      <footer className="relative border-t border-border/50 py-3 text-center">
        <CopyrightFooter variant="minimal" showInfoButton />
      </footer>
    </div>
  )
}
