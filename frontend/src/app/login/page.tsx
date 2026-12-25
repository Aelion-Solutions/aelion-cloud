'use client'

import { useState, useEffect, Suspense } from 'react'
import Image from 'next/image'
import { useRouter, useSearchParams } from 'next/navigation'
import { useAuthStore } from '@/stores/auth'
import { useAuthReady } from '@/components/providers'
import { useBrandingStore } from '@/stores/branding'
import { useConnectionStore } from '@/stores/connection'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'
import { clearCsrfTokenCache } from '@/lib/csrf'
import { sanitizeRedirectPath } from '@/lib/safe-redirect'
import { PRODUCT_NAME_SHORT } from '@aelion/shared'
import { api } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'
import { WifiOff, ArrowRight, LogIn, ShieldAlert, Clock, Settings, Eye, EyeOff } from 'lucide-react'
import { AelionLogo } from '@/components/aelion-logo'
import { AppLoader } from '@/components/app-loader'
import { toast } from 'sonner'
import Link from 'next/link'
import { Checkbox } from '@/components/ui/checkbox'
import { CopyrightFooter } from '@/components/copyright-footer'
import { TwoFactorVerifyDialog } from '@/components/two-factor-verify-dialog'
import { RecoveryKeyDialog } from '@/components/dialogs/recovery-key-dialog'

function LoginContent() {
  const router = useRouter()
  const searchParams = useSearchParams()
  const { isReady } = useAuthReady()
  const login = useAuthStore((state) => state.login)
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)
  const isHydrated = useAuthStore((state) => state.isHydrated)
  const connectionStatus = useConnectionStore((state) => state.status)
  const { branding } = useBrandingStore()
  const { siteName, siteDescription, logoUrl } = branding
  const [isLoading, setIsLoading] = useState(false)
  const [isCheckingSetup, setIsCheckingSetup] = useState(true)
  const [showPassword, setShowPassword] = useState(false)
  const [showForgotHelp, setShowForgotHelp] = useState(false)
  const [rememberMe, setRememberMe] = useState(false)
  const [formData, setFormData] = useState({
    username: '',
    password: '',
  })
  
  // 2FA state
  const [show2FADialog, setShow2FADialog] = useState(false)
  const [twoFactorToken, setTwoFactorToken] = useState<string | null>(null)
  const [twoFactorUsername, setTwoFactorUsername] = useState('')
  const [twoFactorError, setTwoFactorError] = useState<string | null>(null)
  
  // Recovery key state (shown on first admin login)
  const [showRecoveryKeyDialog, setShowRecoveryKeyDialog] = useState(false)
  const [recoveryKey, setRecoveryKey] = useState<string | null>(null)
  const [pendingRedirect, setPendingRedirect] = useState<string | null>(null)
  
  const rawRedirect = searchParams?.get('redirect') ?? searchParams?.get('returnUrl')
  const redirectTo = sanitizeRedirectPath(rawRedirect, '/dashboard')
  const redirectReason = searchParams?.get('reason') || null

  // Check if setup is required
  useEffect(() => {
    const checkSetup = async () => {
      try {
        const response = await api.get('/api/setup/status')
        if (response.data.data?.setupRequired) {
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
          router.push('/setup')
          return
        }
      } catch {
        // If setup endpoint fails, continue to login
      } finally {
        setIsCheckingSetup(false)
      }
    }
    
    void checkSetup()
  }, [router])

  // Redirect if already logged in (but not if showing recovery key dialog)
  useEffect(() => {
    if (isHydrated && isReady && isAuthenticated && !showRecoveryKeyDialog) {
      router.replace(redirectTo)
    }
  }, [isAuthenticated, isHydrated, isReady, router, redirectTo, showRecoveryKeyDialog])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    
    if (connectionStatus !== 'connected') {
      toast.error('Cannot sign in while offline. Please wait for connection.')
      return
    }
    
    setIsLoading(true)

    try {
      const response = await api.post('/api/auth/login', { ...formData, rememberMe })
      const data = response.data.data
      
      // Check if 2FA is required
      if (data.requiresTwoFactor) {
        setTwoFactorToken(data.twoFactorToken)
        setTwoFactorUsername(data.user?.username || formData.username)
        setTwoFactorError(null)
        setShow2FADialog(true)
        setIsLoading(false)
        return
      }
      
      // Regular login (no 2FA or 2FA already verified)
      const { user, accessToken, expiresAt, refreshExpiresAt, sessionId, requiresTwoFactorSetup, recoveryKey: returnedRecoveryKey } = data
      
      login(user, accessToken, expiresAt, refreshExpiresAt, sessionId, requiresTwoFactorSetup)
      
      // Check if this is first admin login with recovery key
      if (returnedRecoveryKey) {
        setRecoveryKey(returnedRecoveryKey)
        setPendingRedirect(requiresTwoFactorSetup ? '/account?tab=security&setup2fa=true' : redirectTo)
        setShowRecoveryKeyDialog(true)
        return
      }
      
      // Check if 2FA is enforced but user hasn't set it up
      if (requiresTwoFactorSetup) {
        toast.warning('Two-factor authentication is required. Please set it up now.')
        router.push('/account?tab=security&setup2fa=true')
        return
      }
      
      toast.success('Welcome back!')
      router.push(redirectTo)
    } catch (error: unknown) {
      const err = error as { response?: { status?: number; data?: { error?: { message?: string } } } }
      const message = err.response?.data?.error?.message || 'Invalid credentials'
      if (err.response?.status === 429) {
        toast.error('Too many login attempts. Please try again later.')
      } else {
        toast.error(message)
      }
    } finally {
      setIsLoading(false)
    }
  }
  
  const handle2FAVerify = async (code: string) => {
    if (!twoFactorToken) return
    
    setIsLoading(true)
    setTwoFactorError(null)
    
    try {
      const response = await api.post('/api/auth/login', {
        username: formData.username,
        password: formData.password,
        totpCode: code,
        twoFactorToken,
        rememberMe,
      })
      
      const { user, accessToken, expiresAt, refreshExpiresAt, sessionId } = response.data.data
      
      login(user, accessToken, expiresAt, refreshExpiresAt, sessionId)
      setShow2FADialog(false)
      toast.success('Welcome back!')
      router.push(redirectTo)
    } catch (error: unknown) {
      const err = error as { response?: { data?: { error?: { code?: string; message?: string } } } }
      const errorCode = err.response?.data?.error?.code
      const message = err.response?.data?.error?.message || 'Invalid verification code'
      
      if (errorCode === '2FA_TOKEN_EXPIRED') {
        setShow2FADialog(false)
        setTwoFactorToken(null)
        toast.error('Verification expired. Please sign in again.')
      } else {
        setTwoFactorError(message)
      }
    } finally {
      setIsLoading(false)
    }
  }
  
  const handleRecoveryKeyAcknowledge = () => {
    setShowRecoveryKeyDialog(false)
    toast.success('Welcome! Your instance is ready.')
    router.push(pendingRedirect || redirectTo)
  }
  
  const getRedirectLabel = (path: string) => {
    const labels: Record<string, string> = {
      '/dashboard': 'Dashboard',
      '/servers': 'Servers',
      '/nodes': 'Nodes',
      '/groups': 'Groups',
      '/templates': 'Templates',
      '/users': 'Users',
      '/admin': 'Administration',
      '/account': 'Account',
      '/logs': 'Logs',
    }
    // Check for dynamic routes
    if (path.startsWith('/servers/')) return 'Server Details'
    return labels[path] || path
  }

  // Show loading while checking auth state or setup
  if (!isHydrated || !isReady || isCheckingSetup) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-linear-to-br from-background to-muted">
        <AppLoader size="lg" />
      </div>
    )
  }

  // Already authenticated, will redirect (unless showing recovery key dialog)
  if (isAuthenticated && !showRecoveryKeyDialog) {
    return null
  }
  
  // If showing recovery key dialog, just show the dialog on a clean background
  if (showRecoveryKeyDialog && recoveryKey) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-linear-to-br from-background to-muted">
        <RecoveryKeyDialog
          open={showRecoveryKeyDialog}
          recoveryKey={recoveryKey}
          onAcknowledge={handleRecoveryKeyAcknowledge}
        />
      </div>
    )
  }
  
  const isOffline = connectionStatus !== 'connected' && connectionStatus !== 'connecting'

  return (
    <div className="min-h-screen flex flex-col bg-linear-to-br from-background to-muted">
      {/* Main Content - Centered */}
      <div className="flex-1 flex items-center justify-center p-4">
        <Card className="w-full max-w-md gap-0 py-0">
          <CardHeader className="space-y-2 px-6 py-6 text-center">
            <div className="flex justify-center mb-4">
              {logoUrl ? (
                <Image 
                  src={logoUrl} 
                  alt={siteName || 'Logo'} 
                  width={64} 
                  height={64} 
                  className="h-16 w-16 rounded-full object-contain"
                />
              ) : (
                <AelionLogo size="lg" variant="icon" />
              )}
            </div>
            <CardTitle className="text-2xl font-bold">{siteName || PRODUCT_NAME_SHORT}</CardTitle>
            <CardDescription>
              {siteDescription || 'Sign in to manage your Minecraft servers'}
            </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4 px-6 pb-6">
          {/* Offline Banner with Setup Suggestion */}
          {isOffline && (
            <div className="mb-4 p-3 rounded-lg bg-warning/10 border border-warning/30">
              <div className="flex items-center gap-3 mb-2">
                <WifiOff className="h-5 w-5 text-warning shrink-0" />
                <div className="text-sm">
                  <p className="font-medium text-warning">Server Unavailable</p>
                  <p className="text-muted-foreground">Unable to connect to the backend. Sign in is temporarily disabled.</p>
                </div>
              </div>
              <div className="mt-3 pt-3 border-t border-warning/20">
                <p className="text-xs text-muted-foreground mb-2">
                  Is this a fresh installation? The backend may need to be configured.
                </p>
                <Link href="/setup">
                  <Button variant="outline" size="sm" className="w-full border-warning/30 text-warning hover:bg-warning/10">
                    <Settings className="h-3 w-3 mr-2" />
                    Go to Setup Wizard
                  </Button>
                </Link>
              </div>
            </div>
          )}
          
          {/* Redirect reason banner */}
          {redirectReason === 'unauthorized' && !isOffline && (
            <div className="mb-4 p-3 rounded-lg bg-primary/10 border border-primary/30 flex items-center gap-3">
              <LogIn className="h-5 w-5 text-primary shrink-0" />
              <div className="text-sm">
                <p className="font-medium text-primary">Authentication Required</p>
                <p className="text-muted-foreground">Please sign in to access that page.</p>
              </div>
            </div>
          )}
          
          {redirectReason === 'forbidden' && !isOffline && (
            <div className="mb-4 p-3 rounded-lg bg-destructive/10 border border-destructive/30 flex items-center gap-3">
              <ShieldAlert className="h-5 w-5 text-destructive shrink-0" />
              <div className="text-sm">
                <p className="font-medium text-destructive">Access Denied</p>
                <p className="text-muted-foreground">You don&apos;t have permission to access that page.</p>
              </div>
            </div>
          )}
          
          {redirectReason === 'session_expired' && !isOffline && (
            <div className="mb-4 p-3 rounded-lg bg-warning/10 border border-warning/30 flex items-center gap-3">
              <Clock className="h-5 w-5 text-warning shrink-0" />
              <div className="text-sm">
                <p className="font-medium text-warning">Session Expired</p>
                <p className="text-muted-foreground">Your session has expired. Please sign in again.</p>
              </div>
            </div>
          )}
          
          <form onSubmit={handleSubmit} className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="username">Username or email</Label>
              <Input
                id="username"
                type="text"
                placeholder="Enter username or email"
                value={formData.username}
                onChange={(e) => setFormData({ ...formData, username: e.target.value })}
                required
                autoComplete="username"
                disabled={isOffline}
              />
            </div>
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <Label htmlFor="password">Password</Label>
                <button
                  type="button"
                  onClick={() => setShowForgotHelp((prev) => !prev)}
                  aria-expanded={showForgotHelp}
                  className="text-xs text-primary hover:text-primary/80 transition-colors"
                >
                  Forgot password?
                </button>
              </div>
              {showForgotHelp && (
                <div
                  role="status"
                  className="rounded-md border border-border/70 bg-muted/50 px-3 py-2 text-xs text-muted-foreground"
                >
                  Password resets are handled by your panel administrator. Contact an administrator
                  to reset your password.
                </div>
              )}
              <div className="relative">
                <Input
                  id="password"
                  type={showPassword ? 'text' : 'password'}
                  placeholder="Enter your password"
                  value={formData.password}
                  onChange={(e) => setFormData({ ...formData, password: e.target.value })}
                  required
                  autoComplete="current-password"
                  disabled={isOffline}
                  className="pr-10"
                />
                <button
                  type="button"
                  aria-label={showPassword ? 'Hide secret' : 'Reveal secret'}
                  onClick={() => setShowPassword(!showPassword)}
                  className="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground transition-colors"
                  tabIndex={-1}
                >
                  {showPassword ? (
                    <EyeOff className="h-4 w-4" />
                  ) : (
                    <Eye className="h-4 w-4" />
                  )}
                </button>
              </div>
            </div>
            <div className="flex items-center space-x-2">
              <Checkbox 
                id="remember" 
                checked={rememberMe}
                onCheckedChange={(checked) => setRememberMe(checked === true)}
                disabled={isOffline}
              />
              <Label 
                htmlFor="remember" 
                className="text-sm font-normal text-muted-foreground cursor-pointer"
              >
                Remember me
              </Label>
            </div>
            <Button type="submit" className="w-full" disabled={isLoading || isOffline}>
              {isLoading ? (
                <>
                  <AppLoader size="sm" className="mr-2" />
                  Signing in...
                </>
              ) : isOffline ? (
                'Offline'
              ) : (
                'Sign In'
              )}
            </Button>
          </form>
        </CardContent>
        
        {/* Redirect destination footer */}
        {redirectTo !== '/dashboard' && !isOffline && (
          <CardFooter className="justify-center border-t px-6 py-4">
            <p className="text-sm text-muted-foreground flex items-center gap-1">
              <ArrowRight className="h-3 w-3" />
              You&apos;ll be redirected to <span className="font-medium text-foreground">{getRedirectLabel(redirectTo)}</span>
            </p>
          </CardFooter>
        )}
      </Card>
      </div>
      
      {/* Copyright Footer - Fixed at bottom */}
      <footer className="py-6 text-center border-t border-border/50">
        <CopyrightFooter variant="minimal" showInfoButton />
        <div className="mt-2 text-xs text-muted-foreground">
          <Link href="/docs" className="hover:text-foreground transition-colors">
            Documentation
          </Link>
        </div>
      </footer>
      
      {/* 2FA Verification Dialog */}
      <TwoFactorVerifyDialog
        open={show2FADialog}
        onOpenChange={(open) => {
          setShow2FADialog(open)
          if (!open) {
            setTwoFactorToken(null)
            setTwoFactorError(null)
          }
        }}
        username={twoFactorUsername}
        onVerify={handle2FAVerify}
        isLoading={isLoading}
        error={twoFactorError}
      />
    </div>
  )
}

function LoadingFallback() {
  return (
    <div className="min-h-screen flex items-center justify-center bg-linear-to-br from-background to-muted">
      <AppLoader size="lg" />
    </div>
  )
}

export default function LoginPage() {
  return (
    <Suspense fallback={<LoadingFallback />}>
      <LoginContent />
    </Suspense>
  )
}
