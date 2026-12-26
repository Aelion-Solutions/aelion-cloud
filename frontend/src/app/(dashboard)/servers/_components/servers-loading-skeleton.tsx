'use client'

import { SkeletonBlock } from '@/ui'

function ServerGroupSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
      <div className="flex items-center justify-between border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-4 py-2.5">
        <div className="flex items-center gap-2">
          <SkeletonBlock className="h-4 w-4" radius="xs" />
          <SkeletonBlock className="h-4 w-32" radius="xs" />
          <SkeletonBlock className="h-5 w-20" radius="sm" />
        </div>
        <SkeletonBlock className="h-3.5 w-20" radius="xs" />
      </div>
      <div className="divide-y divide-[var(--ae-border-subtle)]">
        {Array.from({ length: rows }).map((_, i) => (
          <div key={i} className="flex items-center justify-between gap-4 px-5 py-3">
            <div className="flex items-center gap-3">
              <SkeletonBlock className="h-4 w-4" radius="xs" />
              <SkeletonBlock className="h-4 w-36" radius="xs" />
            </div>
            <div className="hidden items-center gap-6 md:flex">
              <SkeletonBlock className="h-4 w-16" radius="xs" />
              <SkeletonBlock className="h-4 w-16" radius="xs" />
              <SkeletonBlock className="h-4 w-20" radius="xs" />
              <SkeletonBlock className="h-7 w-24" radius="sm" />
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

export function ServersLoadingSkeleton() {
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <SkeletonBlock className="h-9 w-full sm:max-w-xs" radius="sm" />
        <SkeletonBlock className="h-9 w-64" radius="sm" />
      </div>
      <div className="space-y-3">
        <ServerGroupSkeleton rows={3} />
        <ServerGroupSkeleton rows={2} />
      </div>
    </div>
  )
}
