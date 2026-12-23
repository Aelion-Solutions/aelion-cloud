'use client'

import { Suspense } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'
import { ServerCrash, ArrowLeft, Home, RefreshCw } from 'lucide-react'
import { AppLoader } from '@/components/app-loader'

function ServerErrorContent() {
  const router = useRouter()
  const searchParams = useSearchParams()
  
  const errorCode = searchParams.get('code') || '500'
  const errorId = searchParams.get('id')

  return (
    <div className="min-h-screen flex items-center justify-center bg-linear-to-br from-background to-muted p-4">
      <Card className="w-full max-w-md gap-0 py-0 text-center">
        <CardHeader className="space-y-2 px-6 py-6">
          <div className="flex justify-center mb-4">
            <div className="h-20 w-20 rounded-full bg-destructive/10 flex items-center justify-center">
              <ServerCrash className="h-10 w-10 text-destructive" />
            </div>
          </div>
          <CardTitle className="text-2xl font-bold">Server Error</CardTitle>
          <CardDescription className="text-base">
            Something went wrong on our end. We&apos;re working on it!
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="p-4 rounded-lg bg-muted/50 text-sm space-y-1">
            <p className="text-muted-foreground">
              <span className="font-medium text-foreground">Error Code:</span> {errorCode}
            </p>
            {errorId && (
              <p className="text-muted-foreground">
                <span className="font-medium text-foreground">Reference ID:</span>{' '}
                <code className="text-xs bg-muted px-1 py-0.5 rounded">{errorId}</code>
              </p>
            )}
          </div>
          
          <p className="text-sm text-muted-foreground">
            If this problem persists, please contact support with the reference ID above.
          </p>
        </CardContent>
        <CardFooter className="flex flex-col gap-2">
          <div className="flex gap-2 w-full">
            <Button 
              variant="outline"
              className="flex-1"
              onClick={() => window.location.reload()}
            >
              <RefreshCw className="h-4 w-4 mr-2" />
              Try Again
            </Button>
            <Button 
              className="flex-1"
              onClick={() => router.push('/dashboard')}
            >
              <Home className="h-4 w-4 mr-2" />
              Dashboard
            </Button>
          </div>
          <Button 
            variant="ghost" 
            className="w-full text-muted-foreground"
            onClick={() => router.back()}
          >
            <ArrowLeft className="h-4 w-4 mr-2" />
            Go Back
          </Button>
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

export default function ServerErrorPage() {
  return (
    <Suspense fallback={<LoadingFallback />}>
      <ServerErrorContent />
    </Suspense>
  )
}
