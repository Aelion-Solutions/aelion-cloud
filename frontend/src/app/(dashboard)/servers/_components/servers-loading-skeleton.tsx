'use client'

import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

function ServerTableRowSkeleton() {
  return (
    <TableRow>
      <TableCell>
        <Skeleton className="h-2.5 w-2.5 rounded-full" />
      </TableCell>
      <TableCell>
        <Skeleton className="h-4 w-32" />
      </TableCell>
      <TableCell>
        <Skeleton className="h-5 w-20 rounded-full" />
      </TableCell>
      <TableCell>
        <Skeleton className="h-4 w-12" />
      </TableCell>
      <TableCell>
        <Skeleton className="h-4 w-16" />
      </TableCell>
      <TableCell>
        <Skeleton className="h-4 w-20" />
      </TableCell>
      <TableCell className="text-right">
        <div className="flex items-center justify-end gap-1">
          <Skeleton className="h-7 w-7 rounded" />
          <Skeleton className="h-7 w-7 rounded" />
        </div>
      </TableCell>
    </TableRow>
  )
}

function ServerGroupSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <div className="ae-panel overflow-hidden">
      <div className="flex w-full items-center justify-between border-b border-border/60 px-3 py-2">
        <div className="flex items-center gap-2">
          <Skeleton className="h-3.5 w-3.5" />
          <Skeleton className="h-3.5 w-3.5" />
          <Skeleton className="h-4 w-28" />
          <Skeleton className="h-5 w-24 rounded-full" />
        </div>
        <Skeleton className="h-3.5 w-20" />
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead className="w-10" />
            <TableHead>Name</TableHead>
            <TableHead>Status</TableHead>
            <TableHead>Port</TableHead>
            <TableHead>Players</TableHead>
            <TableHead>Memory</TableHead>
            <TableHead className="text-right">Actions</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {Array.from({ length: rows }).map((_, i) => (
            <ServerTableRowSkeleton key={i} />
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

export function ServersLoadingSkeleton() {
  return (
    <>
      <div className="flex items-center gap-4">
        <Skeleton className="h-10 flex-1 max-w-sm" />
        <div className="flex items-center gap-2">
          <Skeleton className="h-9 w-24" />
          <Skeleton className="h-9 w-20" />
        </div>
        <div className="flex items-center gap-2">
          <Skeleton className="h-9 w-24" />
          <Skeleton className="h-9 w-28" />
        </div>
      </div>

      <div className="space-y-2">
        <ServerGroupSkeleton rows={3} />
        <ServerGroupSkeleton rows={2} />
      </div>
    </>
  )
}
