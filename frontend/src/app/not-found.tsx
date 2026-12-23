'use client'

import { useState } from 'react'
import { useRouter } from 'next/navigation'
import { useAuthStore } from '@/stores/auth'
import { useAuthReady } from '@/components/providers'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'
import { FileQuestion, ArrowLeft, LogIn, LayoutDashboard } from 'lucide-react'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import { AppLoader } from '@/components/app-loader'

function getInitialPath(): string {
  if (typeof window === 'undefined') return ''
  return window.location.pathname
}

function NotFoundCard({ currentPath, isAuthenticated }: { currentPath: string; isAuthenticated: boolean }) {
  const router = useRouter()
  
  return (
    <Card className="w-full max-w-md gap-0 border-2 py-0 text-center">
      <CardHeader className="space-y-2 px-6 py-6">
        <div className="flex justify-center mb-4">
          <div className="h-20 w-20 rounded-full bg-orange-500/10 flex items-center justify-center">
            <FileQuestion className="h-10 w-10 text-orange-500" />
          </div>
        </div>
        <CardTitle className="text-2xl font-bold">Page Not Found</CardTitle>
        <CardDescription className="text-base">
          {isAuthenticated 
            ? "The page you're looking for doesn't exist or has been moved."
            : "This page doesn't exist. You may need to sign in to access this resource."}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {currentPath && currentPath !== '/' && (
          <div className="p-4 rounded-lg bg-muted text-sm">
            <p className="text-muted-foreground">
              <span className="font-medium text-foreground">Requested:</span>{' '}
              <code className="bg-background px-1.5 py-0.5 rounded text-xs">{currentPath}</code>
            </p>
          </div>
        )}
      </CardContent>
      <CardFooter className="flex gap-2">
        <Button 
          variant="outline" 
          className="flex-1"
          onClick={() => router.back()}
        >
          <ArrowLeft className="h-4 w-4 mr-2" />
          Go Back
        </Button>
        {isAuthenticated ? (
          <Button 
            className="flex-1"
            onClick={() => router.push('/dashboard')}
          >
            <LayoutDashboard className="h-4 w-4 mr-2" />
            Dashboard
          </Button>
        ) : (
          <Button 
            className="flex-1"
            onClick={() => router.push(currentPath ? `/login?redirect=${encodeURIComponent(currentPath)}` : '/login')}
          >
            <LogIn className="h-4 w-4 mr-2" />
            Sign In
          </Button>
        )}
      </CardFooter>
    </Card>
  )
}

export default function NotFound() {
  const { isReady } = useAuthReady()
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)
  const isHydrated = useAuthStore((state) => state.isHydrated)
  const [currentPath] = useState<string>(getInitialPath)

  // Show loading while checking auth
  if (!isHydrated || !isReady) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-linear-to-br from-background to-muted">
        <AppLoader size="lg" />
      </div>
    )
  }

  // Authenticated user 404 - use dashboard layout
  if (isAuthenticated) {
    return (
      <LayoutSidebar>
        <div className="flex items-center justify-center min-h-[calc(100vh-8rem)]">
          <NotFoundCard currentPath={currentPath} isAuthenticated={true} />
        </div>
      </LayoutSidebar>
    )
  }

  // Not authenticated 404 - standalone page
  return (
    <div className="min-h-screen flex items-center justify-center bg-linear-to-br from-background to-muted p-4">
      <NotFoundCard currentPath={currentPath} isAuthenticated={false} />
    </div>
  )
}
