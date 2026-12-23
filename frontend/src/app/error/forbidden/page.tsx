'use client'

import { Suspense } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'
import { ShieldX, ArrowLeft, Home, LogIn } from 'lucide-react'
import { useAuthStore } from '@/stores/auth'
import { AppLoader } from '@/components/app-loader'

function ForbiddenContent() {
  const router = useRouter()
  const searchParams = useSearchParams()
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)
  const user = useAuthStore((state) => state.user)
  
  const attemptedPath = searchParams.get('path') || 'this page'
  const requiredRole = searchParams.get('role')
  const requiredPermission = searchParams.get('permission')

  return (
    <div className="min-h-screen flex items-center justify-center bg-linear-to-br from-background to-muted p-4">
      <Card className="w-full max-w-md gap-0 py-0 text-center">
        <CardHeader className="space-y-2 px-6 py-6">
          <div className="flex justify-center mb-4">
            <div className="h-20 w-20 rounded-full bg-destructive/10 flex items-center justify-center">
              <ShieldX className="h-10 w-10 text-destructive" />
            </div>
          </div>
          <CardTitle className="text-2xl font-bold">Access Denied</CardTitle>
          <CardDescription className="text-base">
            You don&apos;t have permission to access this page
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="p-4 rounded-lg bg-muted/50 text-sm text-left space-y-2">
            <p className="text-muted-foreground">
              <span className="font-medium text-foreground">Attempted:</span> {attemptedPath}
            </p>
            {isAuthenticated && user && (
              <p className="text-muted-foreground">
                <span className="font-medium text-foreground">Your role:</span> {user.role}
              </p>
            )}
            {requiredRole && (
              <p className="text-muted-foreground">
                <span className="font-medium text-foreground">Required role:</span> {requiredRole}
              </p>
            )}
            {requiredPermission && (
              <p className="text-muted-foreground">
                <span className="font-medium text-foreground">Required permission:</span> {requiredPermission}
              </p>
            )}
          </div>
          
          <p className="text-sm text-muted-foreground">
            If you believe this is an error, please contact your administrator.
          </p>
        </CardContent>
        <CardFooter className="flex flex-col gap-2">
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
              className="flex-1"
              onClick={() => router.push('/dashboard')}
            >
              <Home className="h-4 w-4 mr-2" />
              Dashboard
            </Button>
          </div>
          {!isAuthenticated && (
            <Button 
              variant="secondary"
              className="w-full"
              onClick={() => router.push(`/login?redirect=${encodeURIComponent(attemptedPath)}&reason=forbidden`)}
            >
              <LogIn className="h-4 w-4 mr-2" />
              Sign in with different account
            </Button>
          )}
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

export default function ForbiddenPage() {
  return (
    <Suspense fallback={<LoadingFallback />}>
      <ForbiddenContent />
    </Suspense>
  )
}
