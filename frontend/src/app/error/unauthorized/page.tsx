'use client'

import { Suspense } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'
import { Lock, LogIn, ArrowLeft, Home } from 'lucide-react'
import { AppLoader } from '@/components/app-loader'

function UnauthorizedContent() {
  const router = useRouter()
  const searchParams = useSearchParams()
  
  const attemptedPath = searchParams.get('path') || '/dashboard'
  const reason = searchParams.get('reason')

  const getMessage = () => {
    switch (reason) {
      case 'session_expired':
        return 'Your session has expired. Please sign in again to continue.'
      case 'token_invalid':
        return 'Your authentication token is invalid. Please sign in again.'
      default:
        return 'You need to be signed in to access this page.'
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center bg-linear-to-br from-background to-muted p-4">
      <Card className="w-full max-w-md gap-0 py-0 text-center">
        <CardHeader className="space-y-2 px-6 py-6">
          <div className="flex justify-center mb-4">
            <div className="h-20 w-20 rounded-full bg-warning/10 flex items-center justify-center">
              <Lock className="h-10 w-10 text-warning" />
            </div>
          </div>
          <CardTitle className="text-2xl font-bold">Authentication Required</CardTitle>
          <CardDescription className="text-base">
            {getMessage()}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="p-4 rounded-lg bg-muted/50 text-sm">
            <p className="text-muted-foreground">
              <span className="font-medium text-foreground">Destination:</span> {attemptedPath}
            </p>
          </div>
        </CardContent>
        <CardFooter className="flex flex-col gap-2">
          <Button 
            className="w-full"
            onClick={() => router.push(`/login?redirect=${encodeURIComponent(attemptedPath)}&reason=unauthorized`)}
          >
            <LogIn className="h-4 w-4 mr-2" />
            Sign In
          </Button>
          <div className="flex gap-2 w-full">
            <Button 
              variant="outline" 
              className="flex-1"
              onClick={() => router.back()}
            >
              <ArrowLeft className="h-4 w-4 mr-2" />
              Go Back
            </Button>
            <Button 
              variant="outline"
              className="flex-1"
              onClick={() => router.push('/')}
            >
              <Home className="h-4 w-4 mr-2" />
              Home
            </Button>
          </div>
        </CardFooter>
      </Card>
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

export default function UnauthorizedPage() {
  return (
    <Suspense fallback={<LoadingFallback />}>
      <UnauthorizedContent />
    </Suspense>
  )
}
