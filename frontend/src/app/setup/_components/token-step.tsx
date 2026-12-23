'use client'

import { useEffect, useState } from 'react'
import type { SetupData } from '@/types/setup'
import { api } from '@/lib/api'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { CheckCircle2, KeyRound, Loader2, XCircle } from 'lucide-react'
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
      <div className="space-y-1">
        <h2 className="text-lg font-semibold tracking-tight text-foreground">Verify access</h2>
        <p className="text-sm text-muted-foreground">
          Confirm you control this backend before continuing.
        </p>
        <SetupDocsLink step="token" />
      </div>

      <Alert className="border-border/80 bg-muted/20 py-2.5">
        <KeyRound className="h-3.5 w-3.5 text-muted-foreground" />
        <AlertTitle className="text-sm">Setup token</AlertTitle>
        <AlertDescription className="text-[11px] text-muted-foreground">
          Printed to the backend/panel process&apos;s own startup output. Docker:
          <code className="mx-1 rounded bg-muted px-1 py-0.5">docker compose -f docker/docker-compose.yml logs -f panel</code>
          Bare metal: check the terminal running the backend.
        </AlertDescription>
      </Alert>

      <div className="space-y-1.5">
        <Label htmlFor="setupToken" className="text-sm">Setup token</Label>
        <Input
          id="setupToken"
          placeholder="Paste the token from your backend logs"
          value={formData.setupToken}
          onChange={(e) => updateFormData({ setupToken: e.target.value })}
          className="bg-muted/40 border-border font-mono"
          aria-invalid={status === 'invalid'}
        />
        {status === 'checking' && (
          <p className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
            <Loader2 className="h-3 w-3 animate-spin" />
            Checking…
          </p>
        )}
        {status === 'valid' && (
          <p className="flex items-center gap-1.5 text-[11px] text-success">
            <CheckCircle2 className="h-3 w-3" />
            Token accepted
          </p>
        )}
        {status === 'invalid' && (
          <p className="flex items-center gap-1.5 text-[11px] text-destructive">
            <XCircle className="h-3 w-3" />
            Token does not match this panel
          </p>
        )}
        {status === 'error' && (
          <p className="text-[11px] text-muted-foreground">Could not verify; try again</p>
        )}
      </div>
    </div>
  )
}
