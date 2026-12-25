'use client'

import { useCallback, useEffect, useRef, useState } from 'react'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth'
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
import { Separator } from '@/components/ui/separator'
import { toast } from 'sonner'
import { 
  Shield, 
  Copy, 
  CheckCircle2, 
  AlertTriangle,
  Loader2,
  Eye,
  EyeOff,
} from 'lucide-react'
import Image from 'next/image'
import { REGEXP_ONLY_DIGITS } from 'input-otp'

interface TwoFactorSetupDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSuccess?: () => void
}

interface SetupData {
  secret: string
  qrCodeUrl: string
  backupCodes: string[]
}

export function TwoFactorSetupDialog({ 
  open, 
  onOpenChange,
  onSuccess,
}: TwoFactorSetupDialogProps) {
  const [step, setStep] = useState<'setup' | 'verify' | 'backup'>('setup')
  const [setupData, setSetupData] = useState<SetupData | null>(null)
  const [verificationCode, setVerificationCode] = useState('')
  const [isLoading, setIsLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [showSecret, setShowSecret] = useState(false)
  const [backupCodesCopied, setBackupCodesCopied] = useState(false)
  const lastAutoSubmittedCodeRef = useRef<string | null>(null)
  
  const setUser = useAuthStore((state) => state.setUser)
  const clearTwoFactorSetupRequirement = useAuthStore((state) => state.clearTwoFactorSetupRequirement)
  const user = useAuthStore((state) => state.user)
  
  const handleSetup = async () => {
    setIsLoading(true)
    setError(null)
    
    try {
      const response = await api.post('/api/2fa/setup')
      setSetupData(response.data.data)
      setStep('verify')
    } catch (err: unknown) {
      const error = err as { response?: { data?: { error?: { message?: string } } } }
      setError(error.response?.data?.error?.message || 'Failed to initialize 2FA setup')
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
      await api.post('/api/2fa/verify', { code: verificationCode })
      
      if (user) {
        setUser({ ...user, twoFactorEnabled: true, twoFactorVerifiedAt: new Date().toISOString() })
      }
      
      clearTwoFactorSetupRequirement()
      
      setStep('backup')
      toast.success('Two-factor authentication enabled!')
    } catch (err: unknown) {
      const error = err as { response?: { data?: { error?: { message?: string } } } }
      setError(error.response?.data?.error?.message || 'Invalid verification code')
    } finally {
      setIsLoading(false)
    }
  }, [verificationCode, user, setUser, clearTwoFactorSetupRequirement])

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
      void navigator.clipboard.writeText(setupData.backupCodes.join('\n'))
      setBackupCodesCopied(true)
      toast.success('Backup codes copied to clipboard')
    }
  }
  
  const handleClose = () => {
    if (step === 'backup') {
      onSuccess?.()
    }
    setStep('setup')
    setSetupData(null)
    setVerificationCode('')
    setError(null)
    setBackupCodesCopied(false)
    lastAutoSubmittedCodeRef.current = null
    onOpenChange(false)
  }
  
  return (
    <Dialog open={open} onOpenChange={handleClose}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Shield className="h-5 w-5 text-success" />
            {step === 'setup' && 'Enable Two-Factor Authentication'}
            {step === 'verify' && 'Verify Your Authenticator'}
            {step === 'backup' && 'Save Your Backup Codes'}
          </DialogTitle>
          <DialogDescription>
            {step === 'setup' && 'Add an extra layer of security to your account using an authenticator app.'}
            {step === 'verify' && 'Scan the QR code with your authenticator app, then enter the verification code.'}
            {step === 'backup' && 'Save these backup codes in a safe place. You can use them if you lose access to your authenticator.'}
          </DialogDescription>
        </DialogHeader>
        
        {error && (
          <Alert variant="destructive">
            <AlertTriangle className="h-4 w-4" />
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}
        
        {step === 'setup' && (
          <div className="space-y-4">
            <div className="p-4 bg-muted/50 rounded-lg space-y-2 text-sm">
              <p className="font-medium">You&apos;ll need:</p>
              <ul className="list-disc list-inside text-muted-foreground space-y-1">
                <li>An authenticator app (Google Authenticator, Authy, 1Password, etc.)</li>
                <li>Access to your phone or security device</li>
              </ul>
            </div>
            
            <Button onClick={handleSetup} disabled={isLoading} className="w-full">
              {isLoading && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
              Continue Setup
            </Button>
          </div>
        )}
        
        {step === 'verify' && setupData && (
          <div className="space-y-4">
            {/* QR Code */}
            <div className="flex justify-center p-4 bg-white rounded-lg">
              <Image 
                src={setupData.qrCodeUrl} 
                alt="2FA QR Code" 
                width={200}
                height={200}
                className="rounded"
              />
            </div>
            
            {/* Manual entry */}
            <div className="space-y-2">
              <Label className="text-xs text-muted-foreground">
                Can&apos;t scan? Enter this code manually:
              </Label>
              <div className="flex items-center gap-2">
                <code className="flex-1 px-3 py-2 bg-muted rounded text-sm font-mono truncate">
                  {showSecret ? setupData.secret : '••••••••••••••••'}
                </code>
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={() => setShowSecret(!showSecret)}
                >
                  {showSecret ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={() => {
                    void navigator.clipboard.writeText(setupData.secret)
                    toast.success('Secret copied')
                  }}
                >
                  <Copy className="h-4 w-4" />
                </Button>
              </div>
            </div>
            
            <Separator />
            
            {/* Verification code input */}
            <div className="space-y-2">
              <Label htmlFor="code">Verification Code</Label>
              <InputOTP
                value={verificationCode}
                maxLength={6}
                pattern={REGEXP_ONLY_DIGITS}
                onChange={(value) => setVerificationCode(value.replace(/\D/g, '').slice(0, 6))}
                autoComplete="one-time-code"
                autoFocus
                containerClassName="justify-center"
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
            </div>
            
            <Button 
              onClick={handleVerify} 
              disabled={isLoading || verificationCode.length < 6}
              className="w-full"
            >
              {isLoading && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
              Verify & Enable
            </Button>
          </div>
        )}
        
        {step === 'backup' && setupData && (
          <div className="space-y-4">
            <Alert className="bg-warning/10 border-warning/30">
              <AlertTriangle className="h-4 w-4 text-warning" />
              <AlertDescription className="text-warning">
                <strong>Important:</strong> Save these codes somewhere safe. Each code can only be used once.
              </AlertDescription>
            </Alert>
            
            <div className="grid grid-cols-2 gap-2 p-4 bg-muted/50 rounded-lg font-mono text-sm">
              {setupData.backupCodes.map((code, i) => (
                <div key={i} className="px-2 py-1 bg-background rounded">
                  {code}
                </div>
              ))}
            </div>
            
            <Button
              variant="outline"
              onClick={copyBackupCodes}
              className="w-full"
            >
              {backupCodesCopied ? (
                <>
                  <CheckCircle2 className="mr-2 h-4 w-4 text-success" />
                  Copied!
                </>
              ) : (
                <>
                  <Copy className="mr-2 h-4 w-4" />
                  Copy All Codes
                </>
              )}
            </Button>
            
            <Button onClick={handleClose} className="w-full">
              I&apos;ve Saved My Codes
            </Button>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
