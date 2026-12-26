'use client'

import { useState } from 'react'
import { useRouter } from 'next/navigation'
import { FileQuestion, ArrowLeft, LogIn, LayoutDashboard } from 'lucide-react'
import { ActionButton } from '@/ui'
import { useAuthStore } from '@/stores/auth'
import { useAuthReady } from '@/components/providers'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import { ErrorFrame, ErrorLoadingCanvas } from '@/app/error/_components/error-frame'

function getInitialPath(): string {
  if (typeof window === 'undefined') return ''
  return window.location.pathname
}

function NotFoundCard({
  currentPath,
  isAuthenticated,
}: {
  currentPath: string
  isAuthenticated: boolean
}) {
  const router = useRouter()

  return (
    <ErrorFrame
      standalone={false}
      code="404"
      icon={FileQuestion}
      tone="neutral"
      title="Page not found"
      description={
        isAuthenticated
          ? 'The page you requested does not exist or was moved'
          : 'This page does not exist or requires signing in'
      }
      details={
        currentPath && currentPath !== '/'
          ? [{ label: 'Requested', value: currentPath, mono: true }]
          : undefined
      }
      primaryAction={
        isAuthenticated ? (
          <ActionButton
            variant="primary"
            className="w-full"
            leadingIcon={<LayoutDashboard size={16} strokeWidth={1.5} />}
            onClick={() => router.push('/dashboard')}
          >
            Dashboard
          </ActionButton>
        ) : (
          <ActionButton
            variant="primary"
            className="w-full"
            leadingIcon={<LogIn size={16} strokeWidth={1.5} />}
            onClick={() =>
              router.push(
                currentPath ? `/login?redirect=${encodeURIComponent(currentPath)}` : '/login',
              )
            }
          >
            Sign in
          </ActionButton>
        )
      }
      secondaryActions={
        <ActionButton
          variant="outline"
          size="sm"
          className="w-full"
          leadingIcon={<ArrowLeft size={14} strokeWidth={1.5} />}
          onClick={() => router.back()}
        >
          Go back
        </ActionButton>
      }
    />
  )
}

export default function NotFound() {
  const { isReady } = useAuthReady()
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)
  const isHydrated = useAuthStore((state) => state.isHydrated)
  const [currentPath] = useState<string>(getInitialPath)

  // Show loading while checking auth
  if (!isHydrated || !isReady) {
    return <ErrorLoadingCanvas />
  }

  // Authenticated user 404 - use dashboard layout
  if (isAuthenticated) {
    return (
      <LayoutSidebar>
        <div className="flex min-h-[calc(100vh-8rem)] items-center justify-center p-4">
          <NotFoundCard currentPath={currentPath} isAuthenticated={true} />
        </div>
      </LayoutSidebar>
    )
  }

  // Not authenticated 404 - standalone page
  return (
    <main className="flex min-h-screen items-center justify-center bg-[var(--ae-bg-canvas)] p-4">
      <NotFoundCard currentPath={currentPath} isAuthenticated={false} />
    </main>
  )
}
