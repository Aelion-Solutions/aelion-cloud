'use client'

import { SkeletonBlock } from '@/ui'

export function DashboardShellSkeleton() {
  return (
    <div
      data-slot="dashboard-shell-skeleton"
      className="pointer-events-none min-h-screen select-none bg-[var(--ae-bg-canvas)]"
    >
      {/* HorizonBar skeleton (52px desktop / 56px mobile) */}
      <header className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <div className="mx-auto flex h-14 max-w-[1440px] items-center justify-between gap-4 px-4 lg:h-[52px] lg:px-6">
          <div className="flex items-center gap-4">
            <SkeletonBlock className="h-6 w-28" />
            <div className="hidden items-center gap-1.5 rounded-[var(--ae-radius-seg)] bg-[var(--ae-bg-recessed)] p-1 lg:flex">
              {Array.from({ length: 6 }).map((_, idx) => (
                <SkeletonBlock key={idx} className="h-7 w-16" />
              ))}
            </div>
          </div>

          <div className="flex items-center gap-2">
            <SkeletonBlock className="hidden h-8 w-24 lg:block" />
            <SkeletonBlock className="h-8 w-28" />
            <SkeletonBlock radius="full" className="h-7 w-7" />
          </div>
        </div>
      </header>

      {/* Main Split-Horizon content skeleton */}
      <main className="mx-auto max-w-[1440px] space-y-5 px-4 py-5 lg:px-6 lg:py-6">
        <div className="flex items-end justify-between gap-4">
          <div className="space-y-2">
            <SkeletonBlock className="h-7 w-40" />
            <SkeletonBlock className="h-4 w-64" />
          </div>
          <SkeletonBlock className="h-9 w-24" />
        </div>

        <SkeletonBlock radius="md" className="h-11 w-full" />

        <div className="grid grid-cols-1 gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
          <SkeletonBlock radius="md" className="h-[320px] w-full" />
          <SkeletonBlock radius="md" className="h-[320px] w-full" />
        </div>

        <SkeletonBlock radius="md" className="h-56 w-full" />
      </main>
    </div>
  )
}
