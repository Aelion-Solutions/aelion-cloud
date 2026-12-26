'use client'

import Link from 'next/link'
import { AlertCircle, Network, Plus } from 'lucide-react'
import { formatError } from '@/lib/format-error'
import { RefreshButton } from '@/components/refresh-button'
import { ActionButton, EmptyView, SkeletonBlock } from '@/ui'

export function NodesContentSkeleton() {
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-3 gap-3">
        {[1, 2, 3].map((i) => (
          <SkeletonBlock key={i} radius="md" className="h-16 w-full" />
        ))}
      </div>

      <div className="flex flex-col gap-3 sm:flex-row">
        <SkeletonBlock className="h-9 w-full max-w-md" />
        <div className="flex items-center gap-2">
          <SkeletonBlock className="h-9 w-[140px]" />
          <SkeletonBlock className="h-9 w-[76px]" />
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        {[1, 2, 3].map((i) => (
          <div
            key={i}
            className="space-y-4 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4"
          >
            <div className="flex items-start gap-3">
              <SkeletonBlock className="h-10 w-10" />
              <div className="flex-1 space-y-2">
                <SkeletonBlock className="h-5 w-32" />
                <SkeletonBlock className="h-4 w-40" />
              </div>
              <SkeletonBlock className="h-8 w-8" />
            </div>
            <div className="grid grid-cols-4 gap-2">
              {[1, 2, 3, 4].map((j) => (
                <SkeletonBlock key={j} className="h-14" />
              ))}
            </div>
            <div className="space-y-2">
              <SkeletonBlock className="h-2 w-full" />
              <SkeletonBlock className="h-2 w-full" />
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

interface NodesEmptyStateProps {
  canCreate: boolean
  onCreateClick: () => void
}

export function NodesEmptyState({ canCreate, onCreateClick }: NodesEmptyStateProps) {
  return (
    <EmptyView
      icon={Network}
      title="No nodes registered"
      description="Add a node first, then register the daemon on that machine so you can deploy Minecraft servers on it"
      action={
        <div className="flex flex-col items-center gap-2">
          <ActionButton
            variant="primary"
            size="md"
            onClick={onCreateClick}
            disabled={!canCreate}
            leadingIcon={<Plus size={16} strokeWidth={1.5} />}
          >
            Add your first node
          </ActionButton>
          <Link
            href="/docs/nodes/setup"
            className="text-[0.75rem] text-[var(--ae-text-muted)] underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline"
          >
            How to add and register a node
          </Link>
        </div>
      }
    />
  )
}

interface NodesErrorStateProps {
  error: Error | null
  onRetry: () => void
  isRetrying?: boolean
}

export function NodesErrorState({ error, onRetry, isRetrying = false }: NodesErrorStateProps) {
  return (
    <EmptyView
      icon={AlertCircle}
      title="Failed to load nodes"
      description={formatError(error, 'An unexpected error occurred while loading nodes')}
      action={
        <RefreshButton
          onRefresh={onRetry}
          isRefreshing={isRetrying}
          variant="outline"
          label="Try again"
        />
      }
    />
  )
}
