'use client'

import { useMemo } from 'react'
import { Tag } from '@/ui'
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

// Cap O(m * n) LCS DP matrix cells to ~1M (~4 MiB Int32Array) so huge configs/logs cannot freeze or OOM the tab.
const MAX_LCS_CELLS = 1_000_000

interface DiffComputation {
  lines: DiffLine[]
  tooLargeForInlineDiff: boolean
}

function computeDiff(original: string, modified: string): DiffComputation {
  const originalLines = original.split('\n')
  const modifiedLines = modified.split('\n')

  // Strip shared prefix and suffix first to minimize the LCS problem size.
  let prefixLen = 0
  const minLen = Math.min(originalLines.length, modifiedLines.length)
  while (prefixLen < minLen && originalLines[prefixLen] === modifiedLines[prefixLen]) {
    prefixLen += 1
  }

  let suffixLen = 0
  while (
    suffixLen < minLen - prefixLen &&
    originalLines[originalLines.length - 1 - suffixLen] ===
      modifiedLines[modifiedLines.length - 1 - suffixLen]
  ) {
    suffixLen += 1
  }

  const midOriginal = originalLines.slice(prefixLen, originalLines.length - suffixLen)
  const midModified = modifiedLines.slice(prefixLen, modifiedLines.length - suffixLen)

  if (midOriginal.length * midModified.length > MAX_LCS_CELLS) {
    return { lines: [], tooLargeForInlineDiff: true }
  }

  const result: DiffLine[] = []
  let oldLineNum = 1
  let newLineNum = 1

  for (let i = 0; i < prefixLen; i += 1) {
    result.push({
      type: 'unchanged',
      content: originalLines[i],
      lineNumber: { old: oldLineNum++, new: newLineNum++ },
    })
  }

  const lcs = computeLCS(midOriginal, midModified)

  let oldIdx = 0
  let newIdx = 0
  let lcsIdx = 0

  while (oldIdx < midOriginal.length || newIdx < midModified.length) {
    const inLCS =
      lcsIdx < lcs.length &&
      oldIdx < midOriginal.length &&
      newIdx < midModified.length &&
      midOriginal[oldIdx] === lcs[lcsIdx] &&
      midModified[newIdx] === lcs[lcsIdx]

    if (inLCS) {
      result.push({
        type: 'unchanged',
        content: midOriginal[oldIdx],
        lineNumber: { old: oldLineNum++, new: newLineNum++ },
      })
      oldIdx++
      newIdx++
      lcsIdx++
    } else {
      const oldInLCS =
        lcsIdx < lcs.length &&
        oldIdx < midOriginal.length &&
        midOriginal[oldIdx] === lcs[lcsIdx]
      const newInLCS =
        lcsIdx < lcs.length &&
        newIdx < midModified.length &&
        midModified[newIdx] === lcs[lcsIdx]

      if (
        oldIdx < midOriginal.length &&
        !oldInLCS &&
        (!newInLCS || newIdx >= midModified.length)
      ) {
        result.push({
          type: 'removed',
          content: midOriginal[oldIdx],
          lineNumber: { old: oldLineNum++ },
        })
        oldIdx++
      } else if (newIdx < midModified.length) {
        result.push({
          type: 'added',
          content: midModified[newIdx],
          lineNumber: { new: newLineNum++ },
        })
        newIdx++
      } else if (oldIdx < midOriginal.length) {
        result.push({
          type: 'removed',
          content: midOriginal[oldIdx],
          lineNumber: { old: oldLineNum++ },
        })
        oldIdx++
      }
    }
  }

  for (let i = originalLines.length - suffixLen; i < originalLines.length; i += 1) {
    result.push({
      type: 'unchanged',
      content: originalLines[i],
      lineNumber: { old: oldLineNum++, new: newLineNum++ },
    })
  }

  return { lines: result, tooLargeForInlineDiff: false }
}

function computeLCS(a: string[], b: string[]): string[] {
  const m = a.length
  const n = b.length
  if (m === 0 || n === 0) return []

  const width = n + 1
  const dp = new Int32Array((m + 1) * width)

  for (let i = 1; i <= m; i++) {
    const rowOffset = i * width
    const prevRowOffset = (i - 1) * width
    for (let j = 1; j <= n; j++) {
      if (a[i - 1] === b[j - 1]) {
        dp[rowOffset + j] = dp[prevRowOffset + j - 1] + 1
      } else {
        const up = dp[prevRowOffset + j]
        const left = dp[rowOffset + j - 1]
        dp[rowOffset + j] = up > left ? up : left
      }
    }
  }

  const result: string[] = []
  let i = m
  let j = n
  while (i > 0 && j > 0) {
    if (a[i - 1] === b[j - 1]) {
      result.push(a[i - 1])
      i--
      j--
    } else if (dp[(i - 1) * width + j] > dp[i * width + j - 1]) {
      i--
    } else {
      j--
    }
  }

  result.reverse()
  return result
}

export function SimpleDiffView({
  originalContent,
  modifiedContent,
  className,
  maxHeight = '300px',
}: SimpleDiffViewProps) {
  const { lines: diffLines, tooLargeForInlineDiff } = useMemo(
    () => computeDiff(originalContent, modifiedContent),
    [originalContent, modifiedContent],
  )

  const stats = useMemo(() => {
    let added = 0
    let removed = 0
    diffLines.forEach((line) => {
      if (line.type === 'added') added++
      if (line.type === 'removed') removed++
    })
    return { added, removed }
  }, [diffLines])

  if (tooLargeForInlineDiff) {
    return (
      <div
        className={cn(
          'rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/50 px-4 py-6 text-center text-[0.875rem] text-[var(--ae-text-muted)]',
          className,
        )}
      >
        File changes are too large for inline diff preview
      </div>
    )
  }

  if (stats.added === 0 && stats.removed === 0) {
    return (
      <div
        className={cn(
          'py-8 text-center text-[0.875rem] text-[var(--ae-text-muted)]',
          className,
        )}
      >
        No changes detected
      </div>
    )
  }

  return (
    <div
      className={cn(
        'overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]',
        className,
      )}
    >
      <div className="flex items-center justify-between border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2">
        <span className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
          Changes
        </span>
        <div className="flex items-center gap-2">
          {stats.added > 0 && (
            <Tag tone="live" className="font-mono tabular-nums">
              <Plus size={12} strokeWidth={1.5} aria-hidden="true" />
              {stats.added} added
            </Tag>
          )}
          {stats.removed > 0 && (
            <Tag tone="fault" className="font-mono tabular-nums">
              <Minus size={12} strokeWidth={1.5} aria-hidden="true" />
              {stats.removed} removed
            </Tag>
          )}
        </div>
      </div>

      <div style={{ maxHeight }} className="overflow-auto font-mono text-[0.75rem] tabular-nums">
        {diffLines.map((line, index) => (
          <div
            key={index}
            className={cn(
              'flex',
              line.type === 'added' && 'bg-[var(--ae-status-live-soft)]',
              line.type === 'removed' && 'bg-[var(--ae-status-fault-soft)]',
              line.type === 'unchanged' && 'bg-transparent hover:bg-[var(--ae-bg-hover)]',
            )}
          >
            <div className="flex shrink-0 border-r border-[var(--ae-border-subtle)]">
              <span
                className={cn(
                  'w-10 select-none px-2 py-0.5 text-right',
                  line.type === 'removed'
                    ? 'text-[var(--ae-status-fault-soft-fg)]'
                    : 'text-[var(--ae-text-muted)]',
                  line.type === 'added' && 'text-transparent',
                )}
              >
                {line.lineNumber?.old || ''}
              </span>
              <span
                className={cn(
                  'w-10 select-none px-2 py-0.5 text-right',
                  line.type === 'added'
                    ? 'text-[var(--ae-status-live-soft-fg)]'
                    : 'text-[var(--ae-text-muted)]',
                  line.type === 'removed' && 'text-transparent',
                )}
              >
                {line.lineNumber?.new || ''}
              </span>
            </div>

            <div
              className={cn(
                'flex w-6 shrink-0 items-center justify-center border-r border-[var(--ae-border-subtle)]',
                line.type === 'added' && 'text-[var(--ae-status-live-soft-fg)]',
                line.type === 'removed' && 'text-[var(--ae-status-fault-soft-fg)]',
              )}
            >
              {line.type === 'added' && <Plus size={12} strokeWidth={1.5} aria-hidden="true" />}
              {line.type === 'removed' && <Minus size={12} strokeWidth={1.5} aria-hidden="true" />}
            </div>

            <pre
              className={cn(
                'flex-1 overflow-x-auto whitespace-pre px-3 py-0.5',
                line.type === 'added' && 'text-[var(--ae-status-live-soft-fg)]',
                line.type === 'removed' &&
                  'text-[var(--ae-status-fault-soft-fg)] line-through opacity-80',
                line.type === 'unchanged' && 'text-[var(--ae-text-primary)]',
              )}
            >
              {line.content || ' '}
            </pre>
          </div>
        ))}
      </div>
    </div>
  )
}
