'use client'

import { Skeleton } from '@/components/ui/skeleton'
import { PanelBody, PanelShell, PanelToolbar } from '@/components/shell'
import { cn } from '@/lib/utils'

interface TableSkeletonProps {
  rows?: number
  columns?: number
  showHeader?: boolean
  className?: string
}

export function TableSkeleton({ 
  rows = 5, 
  columns = 4, 
  showHeader = true,
  className 
}: TableSkeletonProps) {
  return (
    <PanelShell className={className}>
      {showHeader && (
        <PanelToolbar>
          <Skeleton className="h-5 w-28" />
          <Skeleton className="h-8 w-20" />
        </PanelToolbar>
      )}
      <PanelBody className={cn(showHeader ? 'pt-3' : undefined)}>
        <div className="mb-3 border-b border-border/60 pb-2">
          <div className="flex gap-4">
            {Array.from({ length: columns }).map((_, i) => (
              <Skeleton 
                key={i} 
                className={cn(
                  "h-3.5",
                  i === 0 ? "w-1/4" : "w-1/6"
                )} 
              />
            ))}
          </div>
        </div>
        
        <div className="space-y-3">
          {Array.from({ length: rows }).map((_, rowIndex) => (
            <div key={rowIndex} className="flex items-center gap-4">
              {Array.from({ length: columns }).map((_, colIndex) => (
                <Skeleton 
                  key={colIndex} 
                  className={cn(
                    "h-4",
                    colIndex === 0 ? "w-1/4" : "w-1/6"
                  )} 
                />
              ))}
            </div>
          ))}
        </div>
      </PanelBody>
    </PanelShell>
  )
}

interface ListSkeletonProps {
  items?: number
  showAvatar?: boolean
  showBadge?: boolean
  className?: string
}

export function ListSkeleton({ 
  items = 5, 
  showAvatar = true,
  showBadge = true,
  className 
}: ListSkeletonProps) {
  return (
    <PanelShell className={className}>
      <div className="divide-y divide-border/60">
        {Array.from({ length: items }).map((_, i) => (
          <div key={i} className="flex items-center justify-between px-4 py-3">
            <div className="flex items-center gap-3">
              {showAvatar && (
                <Skeleton className="h-8 w-8 rounded-full" />
              )}
              <div className="space-y-1.5">
                <Skeleton className="h-3.5 w-28" />
                <Skeleton className="h-3 w-40" />
              </div>
            </div>
            <div className="flex items-center gap-2">
              {showBadge && (
                <Skeleton className="h-5 w-14 rounded-full" />
              )}
              <Skeleton className="h-7 w-7 rounded" />
            </div>
          </div>
        ))}
      </div>
    </PanelShell>
  )
}

interface CardGridSkeletonProps {
  cards?: number
  columns?: 2 | 3 | 4
  className?: string
}

export function CardGridSkeleton({ 
  cards = 6, 
  columns = 3,
  className 
}: CardGridSkeletonProps) {
  const gridCols = {
    2: 'md:grid-cols-2',
    3: 'md:grid-cols-2 lg:grid-cols-3',
    4: 'md:grid-cols-2 lg:grid-cols-4',
  }
  
  return (
    <div className={cn("grid gap-3", gridCols[columns], className)}>
      {Array.from({ length: cards }).map((_, i) => (
        <PanelShell key={i}>
          <PanelBody>
            <div className="mb-3 flex items-center justify-between">
              <div className="space-y-1.5">
                <Skeleton className="h-3.5 w-20" />
                <Skeleton className="h-5 w-14" />
              </div>
              <Skeleton className="h-8 w-8 rounded" />
            </div>
            <Skeleton className="h-2 w-full" />
          </PanelBody>
        </PanelShell>
      ))}
    </div>
  )
}

interface StatsSkeletonProps {
  count?: number
  className?: string
}

export function StatsSkeleton({ count = 4, className }: StatsSkeletonProps) {
  return (
    <div className={cn("grid gap-3 md:grid-cols-2 lg:grid-cols-4", className)}>
      {Array.from({ length: count }).map((_, i) => (
        <PanelShell key={i}>
          <PanelBody>
            <div className="flex items-center justify-between">
              <div className="space-y-1.5">
                <Skeleton className="h-3.5 w-16" />
                <Skeleton className="h-6 w-14" />
              </div>
              <Skeleton className="h-7 w-7 rounded" />
            </div>
          </PanelBody>
        </PanelShell>
      ))}
    </div>
  )
}

interface PageHeaderSkeletonProps {
  titleWidth?: string
  subtitleWidth?: string
  showCta?: boolean
  ctaWidth?: string
  className?: string
}

export function PageHeaderSkeleton({
  titleWidth = 'w-32',
  subtitleWidth = 'w-48',
  showCta = true,
  ctaWidth = 'w-36',
  className,
}: PageHeaderSkeletonProps) {
  return (
    <div className={cn('flex items-center justify-between', className)}>
      <div className="space-y-1.5">
        <Skeleton className={cn('h-7', titleWidth)} />
        <Skeleton className={cn('h-4', subtitleWidth)} />
      </div>
      {showCta && <Skeleton className={cn('h-8', ctaWidth)} />}
    </div>
  )
}

interface ResourceCardGridSkeletonProps {
  cards?: number
  variant?: 'template' | 'group'
  className?: string
}

function TemplateCardSkeleton() {
  return (
    <PanelShell>
      <PanelToolbar>
        <Skeleton className="h-5 w-32" />
        <Skeleton className="h-7 w-7 rounded" />
      </PanelToolbar>
      <PanelBody className="space-y-2.5">
        {['Software', 'Minecraft', 'Category', 'Nodes', 'Files', 'Synced'].map((label) => (
          <div key={label} className="flex items-center justify-between">
            <Skeleton className="h-3.5 w-16" />
            <Skeleton className="h-5 w-20 rounded-full" />
          </div>
        ))}
        <div className="flex items-center gap-3 border-t border-border/60 pt-2">
          <Skeleton className="h-3.5 w-16" />
          <Skeleton className="h-3.5 w-20" />
          <Skeleton className="ml-auto h-3.5 w-24" />
        </div>
      </PanelBody>
    </PanelShell>
  )
}

function GroupCardSkeleton() {
  return (
    <PanelShell className="flex flex-col">
      <PanelToolbar>
        <div className="flex flex-wrap items-center gap-2">
          <Skeleton className="h-5 w-28" />
          <Skeleton className="h-5 w-20 rounded-full" />
          <Skeleton className="h-5 w-14 rounded-full" />
        </div>
        <Skeleton className="h-7 w-7 rounded" />
      </PanelToolbar>
      <PanelBody className="flex-1 space-y-3">
        <Skeleton className="h-3.5 w-full max-w-xs" />
        <div className="grid grid-cols-2 gap-2">
          <div className="flex items-center gap-2">
            <Skeleton className="h-3.5 w-3.5 rounded" />
            <Skeleton className="h-3.5 w-14" />
            <Skeleton className="h-3.5 w-5" />
          </div>
          <div className="flex items-center gap-2">
            <Skeleton className="h-3.5 w-3.5 rounded" />
            <Skeleton className="h-3.5 w-24" />
          </div>
        </div>
        <div className="space-y-2.5 border-t border-border/60 pt-2.5">
          <div className="flex items-center justify-between">
            <Skeleton className="h-3.5 w-20" />
            <Skeleton className="h-7 w-16 rounded-md" />
          </div>
          <div className="flex items-center justify-between">
            <Skeleton className="h-3.5 w-14" />
            <Skeleton className="h-3.5 w-16" />
          </div>
          <div className="flex items-center justify-between">
            <Skeleton className="h-3.5 w-16" />
            <Skeleton className="h-3.5 w-20" />
          </div>
        </div>
      </PanelBody>
    </PanelShell>
  )
}

export function ResourceCardGridSkeleton({
  cards = 6,
  variant = 'template',
  className,
}: ResourceCardGridSkeletonProps) {
  const gridCols =
    variant === 'template'
      ? 'md:grid-cols-2 lg:grid-cols-3'
      : 'md:grid-cols-2 xl:grid-cols-3'

  const CardSkeleton = variant === 'group' ? GroupCardSkeleton : TemplateCardSkeleton

  return (
    <div className={cn('grid gap-3', gridCols, className)}>
      {Array.from({ length: cards }).map((_, i) => (
        <CardSkeleton key={i} />
      ))}
    </div>
  )
}
