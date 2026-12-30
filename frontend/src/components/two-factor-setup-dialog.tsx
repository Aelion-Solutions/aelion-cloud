'use client'

import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { copyText } from '@/lib/clipboard'
import { useAuthStore } from '@/stores/auth'
import { ActionButton, Divider, InlineNotice, VantageModal } from '@/ui'
import { toast } from 'sonner'
import {
  CheckCircle2,
  Copy,
  Eye,
  EyeOff,
  Minus,
  Shield,
} from 'lucide-react'
import Image from 'next/image'
import { OTPInput, REGEXP_ONLY_DIGITS, type SlotProps } from 'input-otp'
import { cn } from '@/lib/utils'

interface TwoFactorSetupDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Gets the answer of the verification, which is a full login when `setupToken` was used. */
  onSuccess?: (verified: unknown) => void
  /** Token from a login that was stopped because two-factor is required but not set up yet. */
  setupToken?: string
}

interface SetupData {
  secret: string
  qrCodeUrl: string
  backupCodes: string[]
}

function VantageOtpSlot({ slot }: { slot?: SlotProps }) {
  return (
    <div
      data-slot="vantage-otp-slot"
      data-active={slot?.isActive}
      className={cn(
        'relative flex h-11 w-9 items-center justify-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] font-mono text-[1rem] tabular-nums text-[var(--ae-text-primary)]',
        'transition-[border-color,background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] sm:h-12 sm:w-11',
        'data-[active=true]:border-[var(--ae-accent)] data-[active=true]:ring-2 data-[active=true]:ring-[var(--ae-accent)]/25',
      )}
    >
      <span>{slot?.char ?? ''}</span>
      {slot?.hasFakeCaret ? (
        <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
          <div className="h-5 w-px bg-[var(--ae-text-primary)] motion-safe:animate-pulse" />
        </div>
      ) : null}
    </div>
  )
}

export function TwoFactorSetupDialog({
  open,
  onOpenChange,
  onSuccess,
  setupToken,
}: TwoFactorSetupDialogProps) {
  const [step, setStep] = useState<'setup' | 'verify' | 'backup'>('setup')
  const [setupData, setSetupData] = useState<SetupData | null>(null)
  const [verificationCode, setVerificationCode] = useState('')
  const [isLoading, setIsLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [showSecret, setShowSecret] = useState(false)
  const [backupCodesCopied, setBackupCodesCopied] = useState(false)
  const lastAutoSubmittedCodeRef = useRef<string | null>(null)
  const verifiedRef = useRef<unknown>(null)
  const requestConfig = useMemo(
    () => (setupToken ? { headers: { Authorization: `Bearer ${setupToken}` } } : undefined),
    [setupToken],
  )

  const setUser = useAuthStore((state) => state.setUser)
  const clearTwoFactorSetupRequirement = useAuthStore((state) => state.clearTwoFactorSetupRequirement)
  const user = useAuthStore((state) => state.user)

  const handleSetup = async () => {
    setIsLoading(true)
    setError(null)

    try {
      const response = await api.post('/api/2fa/setup', undefined, requestConfig)
      setSetupData(response.data.data)
      setStep('verify')
    } catch (err: unknown) {
      setError(formatError(err, 'Failed to initialize 2FA setup'))
    } finally {
      setIsLoading(false)
    }
  }

  const handleVerify = useCallback(async () => {
    if (!verificationCode || verificationCode.length < 6) {
      setError('Please enter a valid 6-digit code')
      return
    }

    setIsLoading(true)
    setError(null)

    try {
      const response = await api.post(
        '/api/2fa/verify',
        { code: verificationCode },
        requestConfig,
      )
      verifiedRef.current = response.data.data

      if (user) {
        setUser({ ...user, twoFactorEnabled: true, twoFactorVerifiedAt: new Date().toISOString() })
      }

      clearTwoFactorSetupRequirement()

      setStep('backup')
      toast.success('Two-factor authentication enabled')
    } catch (err: unknown) {
      setError(formatError(err, 'Invalid verification code'))
    } finally {
      setIsLoading(false)
    }
  }, [verificationCode, user, setUser, clearTwoFactorSetupRequirement, requestConfig])

  useEffect(() => {
    if (step !== 'verify' || verificationCode.length !== 6 || isLoading) {
      if (verificationCode.length < 6 || step !== 'verify') {
        lastAutoSubmittedCodeRef.current = null
      }
      return
    }

    if (lastAutoSubmittedCodeRef.current === verificationCode) {
      return
    }

    lastAutoSubmittedCodeRef.current = verificationCode
    void handleVerify()
  }, [handleVerify, isLoading, step, verificationCode])

  const copyBackupCodes = () => {
    if (setupData?.backupCodes) {
      void copyText(setupData.backupCodes.join('\n')).then((ok) => {
        if (!ok) {
          toast.error('Could not copy to clipboard')
          return
        }
        setBackupCodesCopied(true)
        toast.success('Backup codes copied to clipboard')
      })
    }
  }

  const handleClose = () => {
    // The answer can hold codes that are shown only once, so wait for it.
    if (isLoading) return

    if (step === 'backup') {
      onSuccess?.(verifiedRef.current)
    }
    setStep('setup')
    setSetupData(null)
    setVerificationCode('')
    setError(null)
    setBackupCodesCopied(false)
    lastAutoSubmittedCodeRef.current = null
    onOpenChange(false)
  }

  const title =
    step === 'setup'
      ? 'Enable Two-Factor Authentication'
      : step === 'verify'
        ? 'Verify Your Authenticator'
        : 'Save Your Backup Codes'

  const description =
    step === 'setup'
      ? 'Add an extra layer of security to your account using an authenticator app'
      : step === 'verify'
        ? 'Scan the QR code with your authenticator app, then enter the verification code'
        : 'Save these backup codes in a safe place in case you lose access to your authenticator'

  return (
    <VantageModal
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) handleClose()
      }}
      size="sm"
      icon={
        <Shield
          size={18}
          strokeWidth={1.5}
          className="text-[var(--ae-status-live)]"
          aria-hidden="true"
        />
      }
      title={title}
      description={description}
    >
      <div className="space-y-4">
        {error ? <InlineNotice tone="fault" title={error} /> : null}

        {step === 'setup' ? (
          <div className="space-y-4">
            <div className="space-y-2 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-4 text-[0.875rem]">
              <p className="font-medium text-[var(--ae-text-primary)]">You&apos;ll need:</p>
              <ul className="list-inside list-disc space-y-1 text-[var(--ae-text-secondary)]">
                <li>An authenticator app (Google Authenticator, Authy, 1Password)</li>
                <li>Access to your phone or security device</li>
              </ul>
            </div>

            <ActionButton
              variant="primary"
              loading={isLoading}
              onClick={() => void handleSetup()}
              className="w-full"
            >
              Continue Setup
            </ActionButton>
          </div>
        ) : null}

        {step === 'verify' && setupData ? (
          <div className="space-y-4">
            <div className="flex justify-center rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-white p-4">
              <Image
                src={setupData.qrCodeUrl}
                alt="2FA QR Code"
                width={200}
                height={200}
                className="rounded-[var(--ae-radius-xs)]"
              />
            </div>

            <div className="space-y-2">
              <span className="text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                Can&apos;t scan? Enter this code manually:
              </span>
              <div className="flex items-center gap-2">
                <code className="flex-1 truncate rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2 font-mono text-[0.8125rem] text-[var(--ae-text-primary)]">
                  {showSecret ? setupData.secret : '••••••••••••••••'}
                </code>
                <ActionButton
                  variant="ghost"
                  size="icon"
                  aria-label={showSecret ? 'Hide setup secret' : 'Show setup secret'}
                  onClick={() => setShowSecret(!showSecret)}
                >
                  {showSecret ? (
                    <EyeOff size={16} strokeWidth={1.5} aria-hidden="true" />
                  ) : (
                    <Eye size={16} strokeWidth={1.5} aria-hidden="true" />
                  )}
                </ActionButton>
                <ActionButton
                  variant="ghost"
                  size="icon"
                  aria-label="Copy setup secret"
                  onClick={() => {
                    void copyText(setupData.secret).then((ok) => {
                      if (ok) toast.success('Secret copied')
                      else toast.error('Could not copy to clipboard')
                    })
                  }}
                >
                  <Copy size={16} strokeWidth={1.5} aria-hidden="true" />
                </ActionButton>
              </div>
            </div>

            <Divider />

            <div className="space-y-2">
              <label
                htmlFor="two-factor-setup-code"
                className="block text-[0.8125rem] font-medium text-[var(--ae-text-primary)]"
              >
                Verification Code
              </label>
              <OTPInput
                id="two-factor-setup-code"
                value={verificationCode}
                maxLength={6}
                pattern={REGEXP_ONLY_DIGITS}
                onChange={(value) => setVerificationCode(value.replace(/\D/g, '').slice(0, 6))}
                autoComplete="one-time-code"
                autoFocus
                containerClassName="flex max-w-full items-center justify-center gap-1.5 has-[:disabled]:opacity-50 sm:gap-2"
                className="disabled:cursor-not-allowed"
                render={({ slots }) => (
                  <>
                    <div className="flex items-center gap-1.5 sm:gap-2">
                      <VantageOtpSlot slot={slots[0]} />
                      <VantageOtpSlot slot={slots[1]} />
                      <VantageOtpSlot slot={slots[2]} />
                    </div>
                    <div role="separator" className="text-[var(--ae-text-muted)]">
                      <Minus size={14} strokeWidth={1.5} aria-hidden="true" />
                    </div>
                    <div className="flex items-center gap-1.5 sm:gap-2">
                      <VantageOtpSlot slot={slots[3]} />
                      <VantageOtpSlot slot={slots[4]} />
                      <VantageOtpSlot slot={slots[5]} />
                    </div>
                  </>
                )}
              />
            </div>

            <ActionButton
              variant="primary"
              loading={isLoading}
              disabled={isLoading || verificationCode.length < 6}
              onClick={() => void handleVerify()}
              className="w-full"
            >
              Verify & Enable
            </ActionButton>
          </div>
        ) : null}

        {step === 'backup' && setupData ? (
          <div className="space-y-4">
            <InlineNotice
              tone="warn"
              title="Save these codes somewhere safe"
              description="Each backup code can only be used once. Don't reload this page before you have saved them."
            />

            <div className="grid grid-cols-2 gap-2 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-3.5 font-mono text-[0.8125rem] tabular-nums text-[var(--ae-text-primary)]">
              {setupData.backupCodes.map((code, i) => (
                <div
                  key={i}
                  className="rounded-[var(--ae-radius-xs)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-2.5 py-1.5 text-center"
                >
                  {code}
                </div>
              ))}
            </div>

            <div className="space-y-2">
              <ActionButton
                variant="outline"
                onClick={copyBackupCodes}
                leadingIcon={
                  backupCodesCopied ? (
                    <CheckCircle2
                      size={16}
                      strokeWidth={1.5}
                      className="text-[var(--ae-status-live)]"
                    />
                  ) : (
                    <Copy size={16} strokeWidth={1.5} />
                  )
                }
                className="w-full"
              >
                {backupCodesCopied ? 'Copied' : 'Copy All Codes'}
              </ActionButton>

              <ActionButton variant="primary" onClick={handleClose} className="w-full">
                I&apos;ve Saved My Codes
              </ActionButton>
            </div>
          </div>
        ) : null}
      </div>
    </VantageModal>
  )
}
