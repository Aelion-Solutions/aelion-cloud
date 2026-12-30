'use client'

import { useCallback, useEffect, useState } from 'react'
import { Check, Loader2, RefreshCw } from 'lucide-react'
import { ActionButton, Field, InlineNotice, StatusMark } from '@/ui'
import { api } from '@/lib/api'
import type { SetupData } from '@/types/setup'
import {
  getHealthGuidance,
  getHealthLabel,
  getHealthStatusKind,
  getHealthStatusLabel,
} from './health-checks'
import { setupTokenFromText } from './setup-token'
import { StepHeading } from './step-heading'
import { useSetupHealth } from './use-setup-health'

type TokenStatus = 'idle' | 'checking' | 'valid' | 'invalid' | 'error' | 'limited' | 'finished'

interface ConnectStepProps {
  formData: Pick<SetupData, 'setupToken'>
  updateFormData: (data: Partial<SetupData>) => void
  onReadyChange: (ready: boolean) => void
}

const DEBOUNCE_MS = 350

const TOKEN_ERRORS: Partial<Record<TokenStatus, string>> = {
  invalid: 'This token does not belong to this panel. Copy it again from the server.',
  error: 'The panel could not check the token. Try again in a moment.',
  limited: 'Too many tries. Wait up to 15 minutes, then check again.',
  finished: 'Setup is already finished. Reload this page to sign in.',
}

function CommandLine({ label, command }: { label: string; command: string }) {
  return (
    <div className="space-y-1">
      <p>{label}</p>
      <code className="block overflow-x-auto rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-surface)] px-2 py-1.5 font-mono text-[0.75rem] whitespace-nowrap text-[var(--ae-text-primary)]">
        {command}
      </code>
    </div>
  )
}

export function ConnectStep({ formData, updateFormData, onReadyChange }: ConnectStepProps) {
  const { checks, healthLoading, healthError, ready: servicesReady, recheck } = useSetupHealth()
  const [tokenStatus, setTokenStatus] = useState<TokenStatus>('idle')
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const token = formData.setupToken.trim()
    if (!token) {
      setTokenStatus('idle')
      return
    }

    setTokenStatus('checking')
    const controller = new AbortController()
    const timer = window.setTimeout(async () => {
      try {
        const response = await api.get<{ success: boolean; data?: { valid: boolean } }>(
          '/api/setup/verify-token',
          { headers: { 'X-Setup-Token': token }, signal: controller.signal },
        )
        if (controller.signal.aborted) return
        setTokenStatus(response.data.success && response.data.data?.valid ? 'valid' : 'invalid')
      } catch (error: unknown) {
        if (controller.signal.aborted) return
        const code = (error as { response?: { status?: number } }).response?.status
        setTokenStatus(code === 429 ? 'limited' : code === 403 ? 'finished' : 'error')
      }
    }, DEBOUNCE_MS)

    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [formData.setupToken, attempt])

  const isReady = servicesReady && tokenStatus === 'valid'
  useEffect(() => {
    onReadyChange(isReady)
  }, [isReady, onReadyChange])

  const checkAgain = useCallback(() => {
    void recheck()
    setAttempt((count) => count + 1)
  }, [recheck])

  const checkAgainButton = (
    <ActionButton
      variant="secondary"
      loading={healthLoading || tokenStatus === 'checking'}
      leadingIcon={<RefreshCw size={15} strokeWidth={1.5} />}
      onClick={checkAgain}
      className="w-full"
    >
      Check again
    </ActionButton>
  )

  // Without its services the panel cannot check a token either, so show only the real problem.
  if (healthError) {
    return (
      <div className="space-y-5">
        <StepHeading
          title="Your panel needs a fix first"
          description={
            checks
              ? 'It runs, but it cannot reach something it needs. Fix this on the server, then check again.'
              : 'The panel could not tell whether everything it needs is running.'
          }
        />
        {checks ? (
          <ul className="divide-y divide-[var(--ae-border-subtle)] rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5">
            {Object.entries(checks).map(([service, check]) => {
              const kind = getHealthStatusKind(service, check)
              const guidance = getHealthGuidance(service, check)
              return (
                <li key={service} className="space-y-1 py-2.5">
                  <div className="flex items-center justify-between gap-3 text-[0.8125rem] leading-5">
                    <span className="font-medium text-[var(--ae-text-primary)]">
                      {getHealthLabel(service)}
                    </span>
                    <StatusMark
                      tone={kind === 'ok' ? 'live' : kind === 'missing' ? 'fault' : 'neutral'}
                      label={getHealthStatusLabel(kind)}
                    />
                  </div>
                  {guidance ? (
                    <p className="text-[0.75rem] leading-4 break-words text-[var(--ae-text-secondary)]">
                      {guidance}
                    </p>
                  ) : null}
                </li>
              )
            })}
          </ul>
        ) : (
          <InlineNotice tone="fault" title={healthError} />
        )}
        {checkAgainButton}
      </div>
    )
  }

  return (
    <div className="space-y-5">
      <StepHeading
        title="Connect to your panel"
        description="Enter the setup token from your server. It proves that this panel is yours."
      />

      <div className="space-y-2">
        <Field
          id="setupToken"
          label="Setup token"
          placeholder="Paste the token or the whole setup link"
          autoComplete="off"
          autoFocus
          spellCheck={false}
          value={formData.setupToken}
          onChange={(e) => updateFormData({ setupToken: setupTokenFromText(e.target.value) })}
          className="font-mono"
          error={TOKEN_ERRORS[tokenStatus]}
        />
        {tokenStatus === 'checking' ? (
          <p className="flex items-center gap-1.5 text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
            <Loader2 size={13} strokeWidth={1.5} className="animate-spin" aria-hidden="true" />
            <span>Checking the token</span>
          </p>
        ) : null}
        {tokenStatus === 'valid' ? (
          <p
            role="status"
            className="flex items-center gap-1.5 text-[0.75rem] leading-4 text-[var(--ae-status-live)]"
          >
            <Check size={13} strokeWidth={2} aria-hidden="true" />
            <span>Token accepted</span>
          </p>
        ) : null}
      </div>

      {tokenStatus !== 'valid' ? (
        <div className="space-y-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-3 text-[0.8125rem] leading-5 text-[var(--ae-text-secondary)]">
          <p className="font-medium text-[var(--ae-text-primary)]">Where do I find the token?</p>
          <p>
            The installer shows a setup link at the end. If you no longer have it, run one of these
            on the server and look for SETUP TOKEN:
          </p>
          <CommandLine
            label="Installed with the installer"
            command="sudo journalctl -u aelion-panel | grep -A 2 'SETUP TOKEN'"
          />
          <CommandLine
            label="Running in Docker"
            command="docker logs aelion-panel 2>&1 | grep -A 2 'SETUP TOKEN'"
          />
        </div>
      ) : null}

      {tokenStatus === 'error' || tokenStatus === 'limited' ? checkAgainButton : null}
    </div>
  )
}
