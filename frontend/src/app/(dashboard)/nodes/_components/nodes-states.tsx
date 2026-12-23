'use client'

import Link from 'next/link'
import { PanelShell, PanelBody, PanelEmpty } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Network, Plus, AlertCircle } from 'lucide-react'
import { RefreshButton } from '@/components/refresh-button'

export function NodesContentSkeleton() {
  return (
    <>
      {/* Stats Cards */}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {[1, 2, 3, 4].map((i) => (
          <PanelShell key={i} className="border-0 bg-muted/30">
            <PanelBody className="py-3">
              <div className="flex items-center justify-between">
                <div className="space-y-2">
                  <Skeleton className="h-3 w-16" />
                  <Skeleton className="h-8 w-12" />
                </div>
                <Skeleton className="h-12 w-12 rounded-full" />
              </div>
            </PanelBody>
          </PanelShell>
        ))}
      </div>

      {/* Search & filters */}
      <div className="flex flex-col sm:flex-row gap-3">
        <Skeleton className="h-10 w-full max-w-md" />
        <div className="flex items-center gap-2">
          <Skeleton className="h-10 w-[140px]" />
          <Skeleton className="h-9 w-[74px]" />
        </div>
      </div>

      {/* Node Cards Grid */}
      <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        {[1, 2, 3].map((i) => (
          <PanelShell key={i}>
            <PanelBody className="space-y-4">
              <div className="flex items-start gap-3">
                <Skeleton className="h-11 w-11 rounded-lg" />
                <div className="flex-1 space-y-2">
                  <Skeleton className="h-5 w-32" />
                  <Skeleton className="h-4 w-40" />
                </div>
                <Skeleton className="h-8 w-8" />
              </div>
              <div className="grid grid-cols-4 gap-3">
                {[1, 2, 3, 4].map((j) => (
                  <Skeleton key={j} className="h-16 rounded-md" />
                ))}
              </div>
              <div className="space-y-2">
                <Skeleton className="h-1.5 w-full" />
                <Skeleton className="h-1.5 w-full" />
              </div>
            </PanelBody>
          </PanelShell>
        ))}
      </div>
    </>
  )
}

interface NodesEmptyStateProps {
  canCreate: boolean
  onCreateClick: () => void
}

export function NodesEmptyState({ canCreate, onCreateClick }: NodesEmptyStateProps) {
  return (
    <PanelShell>
      <PanelBody>
        <PanelEmpty
          icon={Network}
          title="No nodes registered"
          description="Add a node first, then register the daemon on that machine. After the node is Online, create a Minecraft server on it."
          action={
            <div className="flex flex-col items-center gap-2">
              <Button onClick={onCreateClick} disabled={!canCreate}>
                <Plus className="h-4 w-4 mr-2" />
                Add Your First Node
              </Button>
              <Link
                href="/docs/nodes/setup"
                className="text-xs text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
              >
                How to add and register a node
              </Link>
            </div>
          }
        />
      </PanelBody>
    </PanelShell>
  )
}

interface NodesErrorStateProps {
  error: Error | null
  onRetry: () => void
  isRetrying?: boolean
}

export function NodesErrorState({ error, onRetry, isRetrying = false }: NodesErrorStateProps) {
  return (
    <PanelShell>
      <PanelBody>
        <PanelEmpty
          icon={AlertCircle}
          title="Failed to load nodes"
          description={error?.message || 'An unexpected error occurred while loading nodes.'}
          action={
            <RefreshButton
              onRefresh={onRetry}
              isRefreshing={isRetrying}
              variant="outline"
              label="Try Again"
            />
          }
        />
      </PanelBody>
    </PanelShell>
  )
}
