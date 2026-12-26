'use client'

import { Suspense } from 'react'
import { PageBand, SkeletonBlock } from '@/ui'
import { MultiConsoleContent } from './multi-console-content'

function MultiConsoleFallback() {
  return (
    <div className="space-y-4">
      <PageBand title="Multi Console" description="Run one command on multiple servers" />
      <div className="rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4">
        <SkeletonBlock className="h-64 w-full" radius="sm" />
      </div>
    </div>
  )
}

export default function MultiConsolePage() {
  return (
    <Suspense fallback={<MultiConsoleFallback />}>
      <MultiConsoleContent />
    </Suspense>
  )
}
