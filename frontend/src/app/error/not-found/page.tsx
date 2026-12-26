'use client'

import { Suspense } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { FileQuestion, ArrowLeft, Home } from 'lucide-react'
import { ActionButton } from '@/ui'
import { ErrorFrame, ErrorLoadingCanvas } from '../_components/error-frame'

function NotFoundContent() {
  const router = useRouter()
  const searchParams = useSearchParams()

  const attemptedPath = searchParams.get('path') || 'Unknown'
  const resourceType = searchParams.get('type') || 'page'

  return (
    <ErrorFrame
      code="404"
      icon={FileQuestion}
      tone="neutral"
      title="Not found"
      description={`The ${resourceType} you requested does not exist or was moved`}
      details={[{ label: 'Requested', value: attemptedPath, mono: true }]}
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

export default function NotFoundErrorPage() {
  return (
    <Suspense fallback={<ErrorLoadingCanvas />}>
      <NotFoundContent />
    </Suspense>
  )
}
