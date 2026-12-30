'use client'

import { useEffect, useState } from 'react'
import { KeyRound, Loader2 } from 'lucide-react'
import { Field, StatusMark } from '@/ui'
import { api } from '@/lib/api'
import type { SetupData } from '@/types/setup'
import { SetupDocsLink } from './setup-docs'

export type TokenVerifyStatus = 'idle' | 'checking' | 'valid' | 'invalid' | 'error'

interface TokenStepProps {
  formData: Pick<SetupData, 'setupToken'>
  updateFormData: (data: Partial<SetupData>) => void
  onVerifyStatusChange?: (status: TokenVerifyStatus) => void
}

const DEBOUNCE_MS = 350

export function TokenStep({ formData, updateFormData, onVerifyStatusChange }: TokenStepProps) {
  const [status, setStatus] = useState<TokenVerifyStatus>('idle')

  useEffect(() => {
    onVerifyStatusChange?.(status)
  }, [status, onVerifyStatusChange])

  useEffect(() => {
    const token = formData.setupToken.trim()
    if (!token) {
      setStatus('idle')
      return
    }

    setStatus('checking')
    const controller = new AbortController()
    const timer = window.setTimeout(async () => {
      try {
        const response = await api.get<{ success: boolean; data?: { valid: boolean } }>(
          '/api/setup/verify-token',
          {
            headers: { 'X-Setup-Token': token },
            signal: controller.signal,
          },
        )
        if (controller.signal.aborted) return
        const valid = Boolean(response.data.success && response.data.data?.valid)
        setStatus(valid ? 'valid' : 'invalid')
      } catch {
        if (controller.signal.aborted) return
        setStatus('error')
      }
    }, DEBOUNCE_MS)

    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [formData.setupToken])

  return (
    <div className="space-y-4">
      <div className="space-y-1.5">
        <h2 className="text-[1.125rem] font-medium leading-6 tracking-[-0.015em] text-[var(--ae-text-primary)]">
          Verify access
        </h2>
        <p className="text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">
          Confirm you control this panel before continuing
        </p>
        <SetupDocsLink step="token" />
      </div>

      <div className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-2.5">
        <KeyRound
          size={15}
          strokeWidth={1.5}
          className="mt-0.5 shrink-0 text-[var(--ae-text-muted)]"
          aria-hidden="true"
        />
        <div className="space-y-1 text-[0.75rem] leading-4 text-[var(--ae-text-secondary)]">
          <p className="font-medium text-[var(--ae-text-primary)]">Where to find the setup token</p>
          <p>
            The panel prints it to its log. Docker:{' '}
            <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-surface)] px-1 py-0.5 font-mono text-[var(--ae-text-primary)]">
              docker logs aelion-panel
            </code>{' '}
            Linux service:{' '}
            <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-surface)] px-1 py-0.5 font-mono text-[var(--ae-text-primary)]">
              sudo journalctl -u aelion-panel
            </code>
          </p>
        </div>
      </div>

      <div className="space-y-2">
        <Field
          id="setupToken"
          label="Setup token"
          placeholder="Paste the token from your backend logs"
          value={formData.setupToken}
          onChange={(e) => updateFormData({ setupToken: e.target.value })}
          className="font-mono"
          error={status === 'invalid' ? 'Token does not match this panel' : undefined}
        />

        {status === 'checking' ? (
          <p className="flex items-center gap-1.5 text-[0.75rem] text-[var(--ae-text-muted)]">
            <Loader2 size={13} strokeWidth={1.5} className="animate-spin" aria-hidden="true" />
            <span>Checking</span>
          </p>
        ) : null}

        {status === 'valid' ? <StatusMark tone="live" label="Token accepted" /> : null}

        {status === 'error' ? (
          <StatusMark tone="warn" label="Could not verify; try again" />
        ) : null}
      </div>
    </div>
  )
}
