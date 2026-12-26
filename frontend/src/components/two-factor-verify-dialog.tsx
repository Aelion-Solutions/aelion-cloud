'use client'

import { useEffect, useRef, useState } from 'react'
import {
  InputOTP,
  InputOTPGroup,
  InputOTPSeparator,
  InputOTPSlot,
} from '@/components/ui/input-otp'
import { ActionButton, InlineNotice, VantageModal } from '@/ui'
import { Shield, KeyRound } from 'lucide-react'
import { REGEXP_ONLY_DIGITS, REGEXP_ONLY_DIGITS_AND_CHARS } from 'input-otp'

interface TwoFactorVerifyDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  username: string
  onVerify: (code: string) => Promise<void>
  isLoading?: boolean
  error?: string | null
}

export function TwoFactorVerifyDialog({
  open,
  onOpenChange,
  username,
  onVerify,
  isLoading = false,
  error,
}: TwoFactorVerifyDialogProps) {
  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="sm"
      icon={
        <Shield size={18} strokeWidth={1.5} className="text-[var(--ae-status-live)]" aria-hidden="true" />
      }
      title="Two-Factor Authentication"
      description={
        <>
          Sign in as <strong className="font-medium text-[var(--ae-text-primary)]">{username}</strong> with the current code from your authenticator app.
        </>
      }
    >
      <TwoFactorVerifyDialogBody
        key={open ? 'open' : 'closed'}
        onVerify={onVerify}
        isLoading={isLoading}
        error={error}
      />
    </VantageModal>
  )
}

function TwoFactorVerifyDialogBody({
  onVerify,
  isLoading = false,
  error,
}: Pick<TwoFactorVerifyDialogProps, 'onVerify' | 'isLoading' | 'error'>) {
  const [code, setCode] = useState('')
  const [useBackupCode, setUseBackupCode] = useState(false)
  const lastAutoSubmittedCodeRef = useRef<string | null>(null)
  const expectedLength = useBackupCode ? 8 : 6

  const handleSubmit = async () => {
    if (code.length < expectedLength || isLoading) return
    await onVerify(code)
  }

  useEffect(() => {
    if (useBackupCode || code.length !== 6 || isLoading) {
      if (code.length < 6 || useBackupCode) {
        lastAutoSubmittedCodeRef.current = null
      }
      return
    }

    if (lastAutoSubmittedCodeRef.current === code) {
      return
    }

    lastAutoSubmittedCodeRef.current = code
    void onVerify(code)
  }, [code, isLoading, onVerify, useBackupCode])

  const handleCodeChange = (value: string) => {
    if (useBackupCode) {
      setCode(value.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 8))
    } else {
      setCode(value.replace(/\D/g, '').slice(0, 6))
    }
  }

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        void handleSubmit()
      }}
      className="w-full min-w-0 space-y-4"
    >
      {error ? <InlineNotice tone="fault" title={error} /> : null}

      {useBackupCode ? (
        <InlineNotice
          tone="warn"
          title="Recovery mode uses a one-time backup code. After a successful sign-in, that code becomes invalid."
        />
      ) : null}

      <div className="min-w-0 space-y-2">
        <label
          htmlFor="totp-code"
          className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]"
        >
          {useBackupCode ? 'Backup code' : 'Authenticator code'}
        </label>
        <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
          {useBackupCode
            ? 'Use one of the recovery codes you saved when 2FA was enabled.'
            : 'Open your authenticator app and enter the code shown for this account.'}
        </p>

        {useBackupCode ? (
          <div className="min-w-0 overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-status-warn)] bg-[var(--ae-status-warn-soft)] p-4">
            <InputOTP
              id="totp-code"
              value={code}
              onChange={handleCodeChange}
              maxLength={expectedLength}
              pattern={REGEXP_ONLY_DIGITS_AND_CHARS}
              pasteTransformer={(value) => value.replace(/-/g, '').toUpperCase()}
              autoComplete="one-time-code"
              disabled={isLoading}
              autoFocus
              containerClassName="max-w-full justify-center"
            >
              <InputOTPGroup className="min-w-0 shrink gap-1">
                <InputOTPSlot index={0} className="h-11 w-10 border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] font-mono text-sm sm:h-12 sm:w-11 sm:text-base" />
                <InputOTPSlot index={1} className="h-11 w-10 border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] font-mono text-sm sm:h-12 sm:w-11 sm:text-base" />
                <InputOTPSlot index={2} className="h-11 w-10 border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] font-mono text-sm sm:h-12 sm:w-11 sm:text-base" />
                <InputOTPSlot index={3} className="h-11 w-10 border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] font-mono text-sm sm:h-12 sm:w-11 sm:text-base" />
              </InputOTPGroup>
              <InputOTPSeparator className="text-[var(--ae-status-warn)]" />
              <InputOTPGroup className="min-w-0 shrink gap-1">
                <InputOTPSlot index={4} className="h-11 w-10 border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] font-mono text-sm sm:h-12 sm:w-11 sm:text-base" />
                <InputOTPSlot index={5} className="h-11 w-10 border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] font-mono text-sm sm:h-12 sm:w-11 sm:text-base" />
                <InputOTPSlot index={6} className="h-11 w-10 border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] font-mono text-sm sm:h-12 sm:w-11 sm:text-base" />
                <InputOTPSlot index={7} className="h-11 w-10 border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] font-mono text-sm sm:h-12 sm:w-11 sm:text-base" />
              </InputOTPGroup>
            </InputOTP>
            <p className="mt-3 text-center text-[0.75rem] font-medium text-[var(--ae-status-warn-soft-fg)]">
              Recovery code
            </p>
          </div>
        ) : (
          <InputOTP
            id="totp-code"
            value={code}
            onChange={handleCodeChange}
            maxLength={expectedLength}
            pattern={REGEXP_ONLY_DIGITS}
            pasteTransformer={(value) => value.replace(/-/g, '').toUpperCase()}
            autoComplete="one-time-code"
            disabled={isLoading}
            autoFocus
            containerClassName="max-w-full justify-center"
          >
            <InputOTPGroup>
              <InputOTPSlot index={0} />
              <InputOTPSlot index={1} />
              <InputOTPSlot index={2} />
            </InputOTPGroup>
            <InputOTPSeparator />
            <InputOTPGroup>
              <InputOTPSlot index={3} />
              <InputOTPSlot index={4} />
              <InputOTPSlot index={5} />
            </InputOTPGroup>
          </InputOTP>
        )}
      </div>

      <ActionButton
        type="submit"
        variant="primary"
        loading={isLoading}
        disabled={isLoading || code.length < expectedLength}
        className="w-full"
      >
        Verify
      </ActionButton>

      <div className="text-center">
        <ActionButton
          type="button"
          variant="ghost"
          size="sm"
          leadingIcon={<KeyRound size={14} strokeWidth={1.5} />}
          onClick={() => {
            setUseBackupCode(!useBackupCode)
            setCode('')
            lastAutoSubmittedCodeRef.current = null
          }}
        >
          {useBackupCode ? 'Use authenticator app' : 'Use a backup code instead'}
        </ActionButton>
      </div>
    </form>
  )
}
