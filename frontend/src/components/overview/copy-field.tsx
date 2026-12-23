import { CopyButton } from '@/components/overview/copy-button'
import { cn } from '@/lib/utils'

interface CopyFieldProps {
  value: string
  label?: string
  className?: string
}

export function CopyField({ value, label, className }: CopyFieldProps) {
  return (
    <span className={cn('inline-flex items-center gap-1 min-w-0 max-w-full', className)}>
      <span className="font-mono text-sm truncate">{value}</span>
      <CopyButton value={value} label={label ?? 'Copy'} />
    </span>
  )
}
