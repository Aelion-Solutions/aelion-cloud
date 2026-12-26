'use client'

import { Suspense } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { AlertCircle, ArrowLeft, Home, RefreshCw } from 'lucide-react'
import { ActionButton } from '@/ui'
import { formatError } from '@/lib/format-error'
import { ErrorFrame, ErrorLoadingCanvas } from '../_components/error-frame'

function BadRequestContent() {
  const router = useRouter()
  const searchParams = useSearchParams()

  const rawMessage = searchParams.get('message')
  const errorMessage = rawMessage
    ? formatError(rawMessage, 'The request could not be processed')
    : 'The request could not be processed'
  const errorDetails = searchParams.get('details')

  return (
    <ErrorFrame
      code="400"
      icon={AlertCircle}
      tone="warn"
      title="Bad request"
      description={errorMessage}
      details={errorDetails ? [{ label: 'Details', value: errorDetails, mono: true }] : undefined}
      primaryAction={
        <ActionButton
          variant="primary"
          className="w-full"
          leadingIcon={<Home size={16} strokeWidth={1.5} />}
          onClick={() => router.push('/dashboard')}
        >
          Dashboard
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
            leadingIcon={<RefreshCw size={14} strokeWidth={1.5} />}
            onClick={() => window.location.reload()}
          >
            Retry
          </ActionButton>
        </>
      }
    />
  )
}

export default function BadRequestPage() {
  return (
    <Suspense fallback={<ErrorLoadingCanvas />}>
      <BadRequestContent />
    </Suspense>
  )
}
