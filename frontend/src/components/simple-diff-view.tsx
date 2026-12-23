'use client'

import { useMemo } from 'react'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'
import { Plus, Minus } from 'lucide-react'

interface DiffLine {
  type: 'added' | 'removed' | 'unchanged' | 'context'
  content: string
  lineNumber?: { old?: number; new?: number }
}

interface SimpleDiffViewProps {
  originalContent: string
  modifiedContent: string
  className?: string
  maxHeight?: string
}

function computeDiff(original: string, modified: string): DiffLine[] {
  const originalLines = original.split('\n')
  const modifiedLines = modified.split('\n')
  
  const result: DiffLine[] = []
  let oldLineNum = 1
  let newLineNum = 1
  
  // Simple line-by-line diff algorithm
  // Use LCS-based approach for better diff quality
  const lcs = computeLCS(originalLines, modifiedLines)
  
  let oldIdx = 0
  let newIdx = 0
  let lcsIdx = 0
  
  while (oldIdx < originalLines.length || newIdx < modifiedLines.length) {
    // Check if current lines match LCS
    const inLCS = lcsIdx < lcs.length && 
      oldIdx < originalLines.length && 
      newIdx < modifiedLines.length &&
      originalLines[oldIdx] === lcs[lcsIdx] && 
      modifiedLines[newIdx] === lcs[lcsIdx]
    
    if (inLCS) {
      // Lines match - unchanged
      result.push({
        type: 'unchanged',
        content: originalLines[oldIdx],
        lineNumber: { old: oldLineNum++, new: newLineNum++ }
      })
      oldIdx++
      newIdx++
      lcsIdx++
    } else {
      // Check if old line should be removed
      const oldInLCS = lcsIdx < lcs.length && oldIdx < originalLines.length && originalLines[oldIdx] === lcs[lcsIdx]
      const newInLCS = lcsIdx < lcs.length && newIdx < modifiedLines.length && modifiedLines[newIdx] === lcs[lcsIdx]
      
      if (oldIdx < originalLines.length && !oldInLCS && (!newInLCS || newIdx >= modifiedLines.length)) {
        result.push({
          type: 'removed',
          content: originalLines[oldIdx],
          lineNumber: { old: oldLineNum++ }
        })
        oldIdx++
      } else if (newIdx < modifiedLines.length) {
        result.push({
          type: 'added',
          content: modifiedLines[newIdx],
          lineNumber: { new: newLineNum++ }
        })
        newIdx++
      } else if (oldIdx < originalLines.length) {
        result.push({
          type: 'removed',
          content: originalLines[oldIdx],
          lineNumber: { old: oldLineNum++ }
        })
        oldIdx++
      }
    }
  }
  
  return result
}

function computeLCS(a: string[], b: string[]): string[] {
  const m = a.length
  const n = b.length
  
  // DP table for LCS length
  const dp: number[][] = Array.from({ length: m + 1 }, () => Array(n + 1).fill(0))
  
  for (let i = 1; i <= m; i++) {
    for (let j = 1; j <= n; j++) {
      if (a[i - 1] === b[j - 1]) {
        dp[i][j] = dp[i - 1][j - 1] + 1
      } else {
        dp[i][j] = Math.max(dp[i - 1][j], dp[i][j - 1])
      }
    }
  }
  
  // Backtrack to find LCS
  const result: string[] = []
  let i = m, j = n
  while (i > 0 && j > 0) {
    if (a[i - 1] === b[j - 1]) {
      result.unshift(a[i - 1])
      i--
      j--
    } else if (dp[i - 1][j] > dp[i][j - 1]) {
      i--
    } else {
      j--
    }
  }
  
  return result
}

export function SimpleDiffView({ 
  originalContent, 
  modifiedContent,
  className,
  maxHeight = '300px'
}: SimpleDiffViewProps) {
  const diffLines = useMemo(
    () => computeDiff(originalContent, modifiedContent),
    [originalContent, modifiedContent]
  )
  
  const stats = useMemo(() => {
    let added = 0
    let removed = 0
    diffLines.forEach(line => {
      if (line.type === 'added') added++
      if (line.type === 'removed') removed++
    })
    return { added, removed }
  }, [diffLines])
  
  if (stats.added === 0 && stats.removed === 0) {
    return (
      <div className={cn('text-center py-8 text-sm text-muted-foreground', className)}>
        No changes detected
      </div>
    )
  }
  
  return (
    <div className={cn('border rounded-lg overflow-hidden', className)}>
      <div className="flex items-center justify-between px-3 py-2 bg-muted/50 border-b">
        <span className="text-sm font-medium">Changes</span>
        <div className="flex items-center gap-2">
          {stats.added > 0 && (
            <Badge variant="outline" className="text-xs gap-1 text-success border-success/50">
              <Plus className="h-3 w-3" />
              {stats.added} added
            </Badge>
          )}
          {stats.removed > 0 && (
            <Badge variant="outline" className="text-xs gap-1 text-destructive border-destructive/50">
              <Minus className="h-3 w-3" />
              {stats.removed} removed
            </Badge>
          )}
        </div>
      </div>
      <ScrollArea style={{ maxHeight }} className="font-mono text-xs">
        <div className="p-0">
          {diffLines.map((line, index) => (
            <div
              key={index}
              className={cn(
                'flex',
                line.type === 'added' && 'bg-success/10',
                line.type === 'removed' && 'bg-destructive/10',
                line.type === 'unchanged' && 'bg-transparent hover:bg-muted/30'
              )}
            >
              {/* Line numbers */}
              <div className="flex shrink-0 border-r border-muted">
                <span className={cn(
                  'w-10 px-2 py-0.5 text-right select-none',
                  line.type === 'removed' ? 'text-destructive bg-destructive/10' : 'text-muted-foreground',
                  line.type === 'added' && 'text-transparent'
                )}>
                  {line.lineNumber?.old || ''}
                </span>
                <span className={cn(
                  'w-10 px-2 py-0.5 text-right select-none',
                  line.type === 'added' ? 'text-success bg-success/10' : 'text-muted-foreground',
                  line.type === 'removed' && 'text-transparent'
                )}>
                  {line.lineNumber?.new || ''}
                </span>
              </div>
              
              {/* Change indicator */}
              <div className={cn(
                'w-6 flex items-center justify-center shrink-0 border-r border-muted',
                line.type === 'added' && 'text-success bg-success/10',
                line.type === 'removed' && 'text-destructive bg-destructive/10'
              )}>
                {line.type === 'added' && <Plus className="h-3 w-3" />}
                {line.type === 'removed' && <Minus className="h-3 w-3" />}
              </div>
              
              {/* Content */}
              <pre className={cn(
                'flex-1 px-3 py-0.5 overflow-x-auto whitespace-pre',
                line.type === 'added' && 'text-success',
                line.type === 'removed' && 'text-destructive line-through opacity-70'
              )}>
                {line.content || ' '}
              </pre>
            </div>
          ))}
        </div>
      </ScrollArea>
    </div>
  )
}
