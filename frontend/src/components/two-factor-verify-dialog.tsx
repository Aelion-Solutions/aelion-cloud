'use client'

import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import {
  InputOTP,
  InputOTPGroup,
  InputOTPSeparator,
  InputOTPSlot,
} from '@/components/ui/input-otp'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { 
  Shield, 
  AlertTriangle,
  Loader2,
  KeyRound,
  LifeBuoy,
} from 'lucide-react'
import {
  REGEXP_ONLY_DIGITS,
  REGEXP_ONLY_DIGITS_AND_CHARS,
} from 'input-otp'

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
    <Dialog open={open} onOpenChange={onOpenChange}>
      <TwoFactorVerifyDialogContent
        key={open ? 'open' : 'closed'}
        username={username}
        onVerify={onVerify}
        isLoading={isLoading}
        error={error}
      />
    </Dialog>
  )
}

function TwoFactorVerifyDialogContent({
  username,
  onVerify,
  isLoading = false,
  error,
}: Pick<TwoFactorVerifyDialogProps, 'username' | 'onVerify' | 'isLoading' | 'error'>) {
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
      <DialogContent className="max-w-[calc(100vw-2rem)] overflow-x-hidden border-border/70 sm:max-w-md">
        <DialogHeader className="min-w-0">
          <DialogTitle className="flex items-center gap-2">
            <Shield className="h-5 w-5 text-success" />
            Two-Factor Authentication
          </DialogTitle>
          <DialogDescription>
            Sign in as <strong>{username}</strong> with the current code from your authenticator app.
          </DialogDescription>
        </DialogHeader>
        
        <form onSubmit={(e) => {
          e.preventDefault()
          void handleSubmit()
        }} className="min-w-0 w-full space-y-4">
          {error && (
            <Alert variant="destructive">
              <AlertTriangle className="h-4 w-4" />
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}

          {useBackupCode ? (
            <Alert className="border-warning/30 bg-warning/8 text-warning [&>svg]:text-warning">
              <LifeBuoy className="h-4 w-4" />
              <AlertDescription>
                Recovery mode uses a one-time backup code. After a successful sign-in, that code becomes invalid.
              </AlertDescription>
            </Alert>
          ) : null}
          
          <div className="min-w-0 space-y-2">
            <Label htmlFor="totp-code">
              {useBackupCode ? 'Backup code' : 'Authenticator code'}
            </Label>
            <p className="text-sm text-muted-foreground">
              {useBackupCode
                ? 'Use one of the recovery codes you saved when 2FA was enabled.'
                : 'Open your authenticator app and enter the code shown for this account.'}
            </p>
            {useBackupCode ? (
              <div className="min-w-0 overflow-hidden rounded-2xl border border-warning/25 bg-linear-to-br from-warning/10 via-background to-background p-4 shadow-sm">
                <InputOTP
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
                    <InputOTPSlot index={0} className="h-11 w-10 border-warning/35 bg-background/80 text-sm sm:h-12 sm:w-11 sm:text-base" />
                    <InputOTPSlot index={1} className="h-11 w-10 border-warning/35 bg-background/80 text-sm sm:h-12 sm:w-11 sm:text-base" />
                    <InputOTPSlot index={2} className="h-11 w-10 border-warning/35 bg-background/80 text-sm sm:h-12 sm:w-11 sm:text-base" />
                    <InputOTPSlot index={3} className="h-11 w-10 border-warning/35 bg-background/80 text-sm sm:h-12 sm:w-11 sm:text-base" />
                  </InputOTPGroup>
                  <InputOTPSeparator className="text-warning/80" />
                  <InputOTPGroup className="min-w-0 shrink gap-1">
                    <InputOTPSlot index={4} className="h-11 w-10 border-warning/35 bg-background/80 text-sm sm:h-12 sm:w-11 sm:text-base" />
                    <InputOTPSlot index={5} className="h-11 w-10 border-warning/35 bg-background/80 text-sm sm:h-12 sm:w-11 sm:text-base" />
                    <InputOTPSlot index={6} className="h-11 w-10 border-warning/35 bg-background/80 text-sm sm:h-12 sm:w-11 sm:text-base" />
                    <InputOTPSlot index={7} className="h-11 w-10 border-warning/35 bg-background/80 text-sm sm:h-12 sm:w-11 sm:text-base" />
                  </InputOTPGroup>
                </InputOTP>
                <p className="mt-3 text-center text-xs uppercase tracking-[0.24em] text-warning/80">
                  Recovery Code
                </p>
              </div>
            ) : (
              <InputOTP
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
          
          <Button 
            type="submit"
            disabled={isLoading || code.length < expectedLength}
            className="w-full"
          >
            {isLoading && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
            Verify
          </Button>
          
          <div className="text-center">
            <Button
              type="button"
              variant="link"
              className="text-sm text-muted-foreground"
              onClick={() => {
                setUseBackupCode(!useBackupCode)
                setCode('')
                lastAutoSubmittedCodeRef.current = null
              }}
            >
              <KeyRound className="mr-1 h-3 w-3" />
              {useBackupCode ? 'Use authenticator app' : 'Use a backup code instead'}
            </Button>
          </div>
        </form>
      </DialogContent>
  )
}
