import { SkeletonBlock } from '@/ui'

export default function ServerDetailLoading() {
  return (
    <div className="space-y-6">
      <SkeletonBlock className="h-4 w-40" radius="xs" />
      <div className="space-y-2.5">
        <div className="flex flex-wrap items-center gap-2">
          <SkeletonBlock className="h-8 w-48" radius="sm" />
          <SkeletonBlock className="h-6 w-20" radius="sm" />
          <SkeletonBlock className="h-6 w-24" radius="sm" />
        </div>
        <SkeletonBlock className="h-4 w-72" radius="xs" />
        <div className="grid grid-cols-2 gap-x-4 gap-y-2 pt-1 sm:grid-cols-3 lg:grid-cols-4">
          {Array.from({ length: 6 }).map((_, i) => (
            <div key={i} className="space-y-1">
              <SkeletonBlock className="h-3 w-14" radius="xs" />
              <SkeletonBlock className="h-4 w-24" radius="xs" />
            </div>
          ))}
        </div>
      </div>
      <SkeletonBlock className="h-9 w-full max-w-xl" radius="sm" />
      <SkeletonBlock className="h-64 w-full" radius="md" />
    </div>
  )
}
