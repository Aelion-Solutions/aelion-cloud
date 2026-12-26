'use client'

import { Suspense } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { Lock, LogIn, ArrowLeft, Home } from 'lucide-react'
import { ActionButton } from '@/ui'
import { ErrorFrame, ErrorLoadingCanvas } from '../_components/error-frame'

function UnauthorizedContent() {
  const router = useRouter()
  const searchParams = useSearchParams()

  const attemptedPath = searchParams.get('path') || '/dashboard'
  const reason = searchParams.get('reason')

  const getMessage = () => {
    switch (reason) {
      case 'session_expired':
        return 'Your session has expired — sign in again to continue'
      case 'token_invalid':
        return 'Your authentication token is invalid — sign in again'
      default:
        return 'Sign in to access this page'
    }
  }

  return (
    <ErrorFrame
      code="401"
      icon={Lock}
      tone="warn"
      title="Authentication required"
      description={getMessage()}
      details={[{ label: 'Destination', value: attemptedPath, mono: true }]}
      primaryAction={
        <ActionButton
          variant="primary"
          className="w-full"
          leadingIcon={<LogIn size={16} strokeWidth={1.5} />}
          onClick={() =>
            router.push(`/login?redirect=${encodeURIComponent(attemptedPath)}&reason=unauthorized`)
          }
        >
          Sign in
        </ActionButton>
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
          <ActionButton
            variant="outline"
            size="sm"
            className="flex-1"
            leadingIcon={<Home size={14} strokeWidth={1.5} />}
            onClick={() => router.push('/')}
          >
            Home
          </ActionButton>
        </>
      }
    />
  )
}

export default function UnauthorizedPage() {
  return (
    <Suspense fallback={<ErrorLoadingCanvas />}>
      <UnauthorizedContent />
    </Suspense>
  )
}
