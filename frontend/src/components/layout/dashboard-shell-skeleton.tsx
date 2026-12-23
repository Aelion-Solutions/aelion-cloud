'use client'

import { Skeleton } from '@/components/ui/skeleton'
import { PageHeaderSkeleton, CardGridSkeleton } from '@/components/ui/table-skeleton'
import { cn } from '@/lib/utils'

export function DashboardShellSkeleton() {
  return (
    <div className="min-h-screen bg-background pointer-events-none select-none">
      {/* Sidebar */}
      <aside className="fixed inset-y-0 left-0 z-40 w-64 bg-card border-r hidden lg:block">
        <div className="flex flex-col h-full">
          {/* Logo */}
          <div className="flex items-center gap-3 px-6 py-5 border-b">
            <Skeleton className="h-10 w-10 rounded-xl" />
            <div className="flex-1 space-y-2">
              <Skeleton className="h-5 w-28" />
              <Skeleton className="h-3 w-36" />
            </div>
          </div>

          {/* Nav rows */}
          <nav className="flex-1 px-3 py-4 space-y-4">
            <div className="space-y-1">
              <Skeleton className="h-3 w-16 mx-3 mb-2" />
              {Array.from({ length: 4 }).map((_, i) => (
                <Skeleton key={i} className="h-9 w-full rounded-lg" />
              ))}
            </div>
            <div className="space-y-1">
              <Skeleton className="h-3 w-20 mx-3 mb-2" />
              {Array.from({ length: 3 }).map((_, i) => (
                <Skeleton key={i} className="h-9 w-full rounded-lg" />
              ))}
            </div>
          </nav>

          {/* Footer user area */}
          <div className="p-3 border-t space-y-2">
            <div className="flex items-center justify-between px-2">
              <Skeleton className="h-6 w-20" />
              <div className="flex items-center gap-1">
                <Skeleton className="h-8 w-8 rounded" />
                <Skeleton className="h-8 w-8 rounded" />
              </div>
            </div>
            <div className="flex items-center gap-3 px-3 py-2">
              <Skeleton className="h-8 w-8 rounded-full" />
              <div className="flex-1 space-y-1.5">
                <Skeleton className="h-4 w-24" />
                <Skeleton className="h-3 w-16" />
              </div>
            </div>
          </div>
        </div>
      </aside>

      {/* Main content */}
      <main className={cn('lg:pl-64')}>
        <div className="p-6 lg:p-8 space-y-6">
          <PageHeaderSkeleton />
          <div className="flex items-center gap-4">
            <Skeleton className="h-10 w-64" />
            <Skeleton className="h-9 w-24" />
            <Skeleton className="h-9 w-20" />
          </div>
          <CardGridSkeleton cards={6} columns={3} />
        </div>
      </main>
    </div>
  )
}
