'use client'

import { Suspense } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { ServerCrash, ArrowLeft, Home, RefreshCw } from 'lucide-react'
import { ActionButton } from '@/ui'
import { ErrorFrame, ErrorLoadingCanvas, type ErrorDetailItem } from '../_components/error-frame'

function ServerErrorContent() {
  const router = useRouter()
  const searchParams = useSearchParams()

  const errorCode = searchParams.get('code') || '500'
  const errorId = searchParams.get('id')

  const details: ErrorDetailItem[] = [{ label: 'Error code', value: errorCode, mono: true }]
  if (errorId) {
    details.push({ label: 'Reference ID', value: errorId, mono: true })
  }

  return (
    <ErrorFrame
      code={errorCode}
      icon={ServerCrash}
      tone="fault"
      title="Server error"
      description="The control plane encountered an unexpected error"
      details={details}
      note="Retry the request or share the reference ID with an administrator"
      primaryAction={
        <ActionButton
          variant="primary"
          className="w-full"
          leadingIcon={<RefreshCw size={16} strokeWidth={1.5} />}
          onClick={() => window.location.reload()}
        >
          Try again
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
            onClick={() => router.push('/dashboard')}
          >
            Dashboard
          </ActionButton>
        </>
      }
    />
  )
}

export default function ServerErrorPage() {
  return (
    <Suspense fallback={<ErrorLoadingCanvas />}>
      <ServerErrorContent />
    </Suspense>
  )
}
