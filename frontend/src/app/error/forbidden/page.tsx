'use client'

import { Suspense } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { ShieldX, ArrowLeft, Home, LogIn } from 'lucide-react'
import { ActionButton } from '@/ui'
import { useAuthStore } from '@/stores/auth'
import { ErrorFrame, ErrorLoadingCanvas, type ErrorDetailItem } from '../_components/error-frame'

function ForbiddenContent() {
  const router = useRouter()
  const searchParams = useSearchParams()
  const isAuthenticated = useAuthStore((state) => state.isAuthenticated)
  const user = useAuthStore((state) => state.user)

  const attemptedPath = searchParams.get('path') || 'this page'
  const requiredRole = searchParams.get('role')
  const requiredPermission = searchParams.get('permission')

  const details: ErrorDetailItem[] = [
    { label: 'Attempted', value: attemptedPath, mono: attemptedPath.startsWith('/') },
  ]
  if (isAuthenticated && user) {
    details.push({ label: 'Your role', value: user.role })
  }
  if (requiredRole) {
    details.push({ label: 'Required role', value: requiredRole })
  }
  if (requiredPermission) {
    details.push({ label: 'Required permission', value: requiredPermission, mono: true })
  }

  return (
    <ErrorFrame
      code="403"
      icon={ShieldX}
      tone="fault"
      title="Access denied"
      description="You do not have permission to access this page"
      details={details}
      note="Contact an administrator if you require access"
      primaryAction={
        isAuthenticated ? (
          <ActionButton
            variant="primary"
            className="w-full"
            leadingIcon={<Home size={16} strokeWidth={1.5} />}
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
              router.push(`/login?redirect=${encodeURIComponent(attemptedPath)}&reason=forbidden`)
            }
          >
            Sign in with different account
          </ActionButton>
        )
      }
      secondaryActions={
        <>
          <ActionButton
            variant="outline"
            size="sm"
            className="flex-1"
            leadingIcon={<ArrowLeft size={14} strokeWidth={1.5} />}
            onClick={() => router.back()}
          >
            Go back
          </ActionButton>
          {!isAuthenticated ? (
            <ActionButton
              variant="outline"
              size="sm"
              className="flex-1"
              leadingIcon={<Home size={14} strokeWidth={1.5} />}
              onClick={() => router.push('/dashboard')}
            >
              Dashboard
            </ActionButton>
          ) : null}
        </>
      }
    />
  )
}

export default function ForbiddenPage() {
  return (
    <Suspense fallback={<ErrorLoadingCanvas />}>
      <ForbiddenContent />
    </Suspense>
  )
}
