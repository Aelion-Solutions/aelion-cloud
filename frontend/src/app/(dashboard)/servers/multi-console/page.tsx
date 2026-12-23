'use client'

import { Suspense } from 'react'
import { PageHeader, PanelShell, PanelBody } from '@/components/shell'
import { MultiConsoleContent } from './multi-console-content'

function MultiConsoleFallback() {
  return (
    <div className="space-y-4">
      <PageHeader title="Multi Console" description="Run one command on multiple servers" />
      <PanelShell>
        <PanelBody>
          <p className="text-sm text-muted-foreground">Loading multi console…</p>
        </PanelBody>
      </PanelShell>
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
