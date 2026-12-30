'use client'

import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { useRouter } from 'next/navigation'
import { ArrowLeft, ArrowRight, Check } from 'lucide-react'
import {
  PRODUCT_NAME_SHORT,
  PRODUCT_TAGLINE,
  DEFAULT_SECURITY,
  buildSetupSubmissionPayload,
  getVersionString,
  inferSetupUrls,
} from '@aelion/shared'
import { ActionButton, InlineNotice } from '@/ui'
import { api } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { clearCsrfTokenCache } from '@/lib/csrf'
import type { SetupData } from '@/types/setup'
import { AppLoader } from '@/components/app-loader'
import { CopyrightFooter } from '@/components/copyright-footer'
import { AelionLogo } from '@/components/aelion-logo'
import { useAuthStore } from '@/stores/auth'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'
import { AccountStep } from './_components/account-step'
import { CompleteStep } from './_components/complete-step'
import { ConnectStep } from './_components/connect-step'
import { OfflineStep } from './_components/offline-step'
import { PanelStep } from './_components/panel-step'
import { SetupDocsLink } from './_components/setup-docs'
import { SetupStepper, type WizardStepId } from './_components/setup-stepper'
import { validateAccount, validatePanel, type SetupErrors } from './_components/setup-validation'

type StepId = 'loading' | 'offline' | WizardStepId | 'complete'

const OFFLINE_RETRY_MS = 5_000

const PREVIOUS_STEP: Partial<Record<StepId, WizardStepId>> = {
  account: 'connect',
  panel: 'account',
}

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

/** A reverse proxy also answers with an error while the panel is down, but not in this format. */
function isPanelError(body: unknown): boolean {
  return typeof body === 'object' && body !== null && 'error' in body
}

/** The answer to a submit can get lost, or another tab can be faster. */
async function isSetupFinished(): Promise<boolean> {
  try {
    const response = await api.get('/api/setup/status')
    return response.data.data?.setupRequired === false
  } catch {
    return false
  }
}

interface SetupResult {
  admin: {
    username: string
    email: string
    password: string
  }
}

export default function SetupPage() {
  const router = useRouter()
  const [currentStep, setCurrentStep] = useState<StepId>('loading')
  const [connectionError, setConnectionError] = useState('')
  const [isRetrying, setIsRetrying] = useState(false)
  const [isConnected, setIsConnected] = useState(false)
  const [showErrors, setShowErrors] = useState(false)
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [submitError, setSubmitError] = useState<string | null>(null)
  const [isFinished, setIsFinished] = useState(false)
  const [result, setResult] = useState<SetupResult | null>(null)
  const formRef = useRef<HTMLFormElement>(null)

  const [formData, setFormData] = useState<SetupData>(() => ({
    setupToken: setupTokenFromLink(),
    adminUsername: 'admin',
    adminEmail: '',
    adminPassword: '',
    siteName: PRODUCT_NAME_SHORT,
    siteDescription: PRODUCT_TAGLINE,
    ...inferSetupUrls(
      typeof window !== 'undefined' ? window.location.origin : 'http://localhost:3000',
    ),
    allowRegistration: DEFAULT_SECURITY.allowRegistration,
    requireEmailVerification: DEFAULT_SECURITY.requireEmailVerification,
    sessionTimeout: DEFAULT_SECURITY.sessionTimeout,
    maxLoginAttempts: DEFAULT_SECURITY.maxLoginAttempts,
    twoFactorEnabled: DEFAULT_SECURITY.twoFactorEnabled,
  }))

  // With the installer link there is nothing to do in the first step, so skip it once.
  const skipConnectRef = useRef(formData.setupToken !== '')

  // Keep the token out of the address bar and the browser history.
  useEffect(() => {
    if (window.location.hash.startsWith('#token=')) {
      window.history.replaceState(null, '', window.location.pathname + window.location.search)
    }
  }, [])

  // Checks can overlap while the panel starts. A late answer must not leave a step again.
  const hasStartedRef = useRef(false)

  const checkPanel = useCallback(async () => {
    try {
      const response = await api.get('/api/setup/status')
      if (hasStartedRef.current) return
      if (response.data.data && !response.data.data.setupRequired) {
        router.push('/login')
        return
      }
      clearStaleClientStateForSetup()
      hasStartedRef.current = true
      setCurrentStep('connect')
    } catch (error: unknown) {
      if (hasStartedRef.current) return
      const { response } = error as { response?: { status: number; data?: unknown } }
      if (isPanelError(response?.data)) {
        // The panel runs; the first step shows which service is missing.
        hasStartedRef.current = true
        setCurrentStep('connect')
        return
      }
      setConnectionError(
        response?.status === 404
          ? 'Something else answers at this address, not the panel'
          : 'The panel does not answer yet',
      )
      setCurrentStep('offline')
    }
  }, [router])

  useEffect(() => {
    void checkPanel()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    if (currentStep !== 'offline') return
    const timer = window.setInterval(() => void checkPanel(), OFFLINE_RETRY_MS)
    return () => window.clearInterval(timer)
  }, [currentStep, checkPanel])

  const retryNow = async () => {
    setIsRetrying(true)
    await checkPanel()
    setIsRetrying(false)
  }

  const updateFormData = useCallback((updates: Partial<SetupData>) => {
    setFormData((prev) => ({ ...prev, ...updates }))
  }, [])

  const goTo = useCallback((step: WizardStepId) => {
    setShowErrors(false)
    setSubmitError(null)
    setCurrentStep(step)
  }, [])

  const handleConnectReady = useCallback(
    (ready: boolean) => {
      setIsConnected(ready)
      if (ready && skipConnectRef.current) {
        skipConnectRef.current = false
        goTo('account')
      }
    },
    [goTo],
  )

  const stepErrors: SetupErrors =
    currentStep === 'account'
      ? validateAccount(formData)
      : currentStep === 'panel'
        ? validatePanel(formData)
        : {}
  const visibleErrors = showErrors ? stepErrors : {}

  const submitSetup = async () => {
    setIsSubmitting(true)
    setSubmitError(null)
    const panelUrl = formData.backendUrl.trim().replace(/\/+$/, '')

    try {
      const response = await api.post(
        '/api/setup/complete',
        {
          ...buildSetupSubmissionPayload(
            { ...formData, frontendUrl: panelUrl, backendUrl: panelUrl },
            true,
          ),
          // Lets a retry go on when an earlier try created the account and then failed.
          currentPassword: formData.adminPassword,
        },
        { headers: { 'X-Setup-Token': formData.setupToken } },
      )
      if (!response.data.success || !response.data.data) {
        throw new Error(response.data.error?.message || 'Setup failed')
      }
      clearStaleClientStateForSetup()
      await useRuntimeSettingsStore.getState().initialize()
      setResult(response.data.data)
      setCurrentStep('complete')
    } catch (error: unknown) {
      setSubmitError(formatError(error, 'Setup failed'))
      setIsFinished(await isSetupFinished())
    } finally {
      setIsSubmitting(false)
    }
  }

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault()
    if (isSubmitting) return

    if (Object.keys(stepErrors).length > 0) {
      setShowErrors(true)
      // The invalid fields are marked with the next render.
      requestAnimationFrame(() => {
        formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
      })
      return
    }

    if (currentStep === 'connect') {
      if (isConnected) goTo('account')
    } else if (currentStep === 'account') {
      goTo('panel')
    } else if (currentStep === 'panel') {
      void submitSetup()
    }
  }

  if (currentStep === 'loading') {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-4 bg-[var(--ae-bg-canvas)]">
        <AelionLogo size="lg" variant="icon" />
        <AppLoader size="md" />
        <p className="text-[0.875rem] text-[var(--ae-text-muted)]">Preparing setup</p>
      </div>
    )
  }

  const previousStep = PREVIOUS_STEP[currentStep]
  const isLastStep = currentStep === 'panel'

  return (
    <div className="flex min-h-screen flex-col bg-[var(--ae-bg-canvas)]">
      <main className="flex flex-1 flex-col items-center px-4 py-8 sm:py-12">
        <div className="w-full max-w-lg space-y-6">
          <header className="flex flex-col items-center gap-3 text-center">
            <AelionLogo size="lg" variant="icon" />
            <h1 className="text-[1.5rem] font-medium leading-8 tracking-[-0.015em] text-[var(--ae-text-primary)]">
              Set up {PRODUCT_NAME_SHORT}
            </h1>
          </header>

          {currentStep !== 'offline' ? (
            <SetupStepper currentStep={currentStep} onSelect={goTo} disabled={isSubmitting} />
          ) : null}

          <section className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-5 sm:p-6">
            {currentStep === 'offline' ? (
              <OfflineStep
                error={connectionError}
                isRetrying={isRetrying}
                onRetry={() => void retryNow()}
              />
            ) : currentStep === 'complete' ? (
              result ? (
                <CompleteStep
                  admin={result.admin}
                  onSignIn={() => router.push('/login?redirect=/nodes')}
                />
              ) : null
            ) : (
              <form ref={formRef} noValidate onSubmit={handleSubmit} className="space-y-6">
                {currentStep === 'connect' ? (
                  <ConnectStep
                    formData={formData}
                    updateFormData={updateFormData}
                    onReadyChange={handleConnectReady}
                  />
                ) : currentStep === 'account' ? (
                  <AccountStep
                    formData={formData}
                    updateFormData={updateFormData}
                    errors={visibleErrors}
                  />
                ) : (
                  <PanelStep
                    formData={formData}
                    updateFormData={updateFormData}
                    errors={visibleErrors}
                  />
                )}

                {isFinished ? (
                  <InlineNotice
                    tone="active"
                    title="Setup is already finished"
                    description="The panel has an administrator account. If you created it here, sign in with the details you entered."
                    action={
                      <ActionButton
                        variant="secondary"
                        size="sm"
                        onClick={() => router.push('/login')}
                      >
                        Go to sign-in
                      </ActionButton>
                    }
                  />
                ) : submitError ? (
                  <InlineNotice
                    tone="fault"
                    title="Setup could not be finished"
                    description={submitError}
                  />
                ) : null}

                <div className="flex items-center gap-3">
                  {previousStep ? (
                    <ActionButton
                      variant="secondary"
                      disabled={isSubmitting}
                      leadingIcon={<ArrowLeft size={15} strokeWidth={1.5} />}
                      onClick={() => goTo(previousStep)}
                    >
                      Back
                    </ActionButton>
                  ) : null}
                  <ActionButton
                    type="submit"
                    variant="primary"
                    className="flex-1"
                    loading={isSubmitting}
                    disabled={currentStep === 'connect' && !isConnected}
                    trailingIcon={
                      isLastStep ? (
                        <Check size={15} strokeWidth={1.5} />
                      ) : (
                        <ArrowRight size={15} strokeWidth={1.5} />
                      )
                    }
                  >
                    {isSubmitting ? 'Finishing' : isLastStep ? 'Finish setup' : 'Continue'}
                  </ActionButton>
                </div>
              </form>
            )}
          </section>

          <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
            <SetupDocsLink step={currentStep} />
            <span className="text-[0.75rem] leading-4 tabular-nums text-[var(--ae-text-muted)]">
              {getVersionString()}
            </span>
          </div>
        </div>
      </main>

      <footer className="border-t border-[var(--ae-border-subtle)] py-3 text-center">
        <CopyrightFooter variant="minimal" showInfoButton showLogo={false} />
      </footer>
    </div>
  )
}
