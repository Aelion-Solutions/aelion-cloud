'use client'

import { ActionButton, PlayerHead } from '@/ui'
import { Trash2, UserPlus } from 'lucide-react'
import type { PlayerListEntry, PlayerListKind } from '@/lib/server-config'

const TITLES: Record<PlayerListKind, string> = {
  ops: 'Operators',
  whitelist: 'Whitelist',
  'banned-players': 'Banned players',
}

interface PlayerListTableProps {
  kind: PlayerListKind
  filename: string
  entries: PlayerListEntry[]
  saving: boolean
  onAddClick: () => void
  onRemove: (index: number) => void
}

export function PlayerListTable({
  kind,
  filename,
  entries,
  saving,
  onAddClick,
  onRemove,
}: PlayerListTableProps) {
  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-3">
        <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
          {TITLES[kind]} in <code className="font-mono text-[0.75rem]">{filename}</code>
        </p>
        <ActionButton
          type="button"
          size="sm"
          variant="secondary"
          leadingIcon={<UserPlus size={14} strokeWidth={1.5} />}
          onClick={onAddClick}
        >
          Add
        </ActionButton>
      </div>

      <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-left">
            <thead>
              <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
                <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                  Name
                </th>
                <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                  UUID
                </th>
                {kind === 'ops' && (
                  <th className="w-20 px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                    Level
                  </th>
                )}
                {kind === 'banned-players' && (
                  <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                    Reason
                  </th>
                )}
                <th className="w-12 px-4 py-2" />
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--ae-border-subtle)]">
              {entries.length === 0 ? (
                <tr>
                  <td
                    colSpan={kind === 'ops' || kind === 'banned-players' ? 4 : 3}
                    className="h-16 px-4 text-center text-[0.8125rem] text-[var(--ae-text-muted)]"
                  >
                    No entries
                  </td>
                </tr>
              ) : (
                entries.map((entry, index) => (
                  <tr
                    key={`${entry.uuid ?? ''}-${entry.name ?? ''}-${index}`}
                    className="transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                  >
                    <td className="px-4 py-2.5 text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                      <span className="inline-flex items-center gap-2">
                        {(entry.uuid || entry.name) && (
                          <PlayerHead
                            uuid={entry.uuid}
                            username={entry.name ?? entry.uuid}
                            size="sm"
                          />
                        )}
                        <span>{entry.name || '—'}</span>
                      </span>
                    </td>
                    <td className="px-4 py-2.5 font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                      {entry.uuid || '—'}
                    </td>
                    {kind === 'ops' && (
                      <td className="px-4 py-2.5 font-mono text-[0.8125rem] tabular-nums text-[var(--ae-text-primary)]">
                        {entry.level ?? 4}
                      </td>
                    )}
                    {kind === 'banned-players' && (
                      <td className="max-w-48 truncate px-4 py-2.5 text-[0.8125rem] text-[var(--ae-text-secondary)]">
                        {entry.reason || '—'}
                      </td>
                    )}
                    <td className="px-4 py-2.5 text-right">
                      <ActionButton
                        type="button"
                        variant="ghost"
                        size="sm"
                        className="h-7 w-7 p-0"
                        onClick={() => onRemove(index)}
                        disabled={saving}
                        aria-label="Remove entry"
                      >
                        <Trash2 size={14} strokeWidth={1.5} aria-hidden="true" />
                      </ActionButton>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}
