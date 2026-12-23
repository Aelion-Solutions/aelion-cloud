'use client'

import { Suspense } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'
import { AlertCircle, ArrowLeft, Home, RefreshCw } from 'lucide-react'
import { AppLoader } from '@/components/app-loader'

function BadRequestContent() {
  const router = useRouter()
  const searchParams = useSearchParams()
  
  const errorMessage = searchParams.get('message') || 'The request could not be processed'
  const errorDetails = searchParams.get('details')

  return (
    <div className="min-h-screen flex items-center justify-center bg-linear-to-br from-background to-muted p-4">
      <Card className="w-full max-w-md gap-0 py-0 text-center">
        <CardHeader className="space-y-2 px-6 py-6">
          <div className="flex justify-center mb-4">
            <div className="h-20 w-20 rounded-full bg-orange-500/10 flex items-center justify-center">
              <AlertCircle className="h-10 w-10 text-orange-500" />
            </div>
          </div>
          <CardTitle className="text-2xl font-bold">Bad Request</CardTitle>
          <CardDescription className="text-base">
            {errorMessage}
          </CardDescription>
        </CardHeader>
        {errorDetails && (
          <CardContent>
            <div className="p-4 rounded-lg bg-muted/50 text-sm text-left">
              <p className="text-muted-foreground font-mono text-xs">
                {errorDetails}
              </p>
            </div>
          </CardContent>
        )}
        <CardFooter className="flex gap-2">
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
            onClick={() => window.location.reload()}
          >
            <RefreshCw className="h-4 w-4 mr-2" />
            Retry
          </Button>
          <Button 
            className="flex-1"
            onClick={() => router.push('/dashboard')}
          >
            <Home className="h-4 w-4 mr-2" />
            Dashboard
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

export default function BadRequestPage() {
  return (
    <Suspense fallback={<LoadingFallback />}>
      <BadRequestContent />
    </Suspense>
  )
}
