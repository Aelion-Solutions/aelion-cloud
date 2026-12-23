'use client'

import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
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
        <p className="text-sm text-muted-foreground">
          {TITLES[kind]} in <code className="text-xs">{filename}</code>
        </p>
        <Button type="button" size="sm" variant="outline" onClick={onAddClick}>
          <UserPlus className="h-4 w-4 mr-1.5" />
          Add
        </Button>
      </div>
      <div className="ae-panel overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Name</TableHead>
              <TableHead>UUID</TableHead>
              {kind === 'ops' && <TableHead className="w-20">Level</TableHead>}
              {kind === 'banned-players' && <TableHead>Reason</TableHead>}
              <TableHead className="w-12" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {entries.length === 0 ? (
              <TableRow>
                <TableCell
                  colSpan={kind === 'ops' || kind === 'banned-players' ? 4 : 3}
                  className="text-center text-muted-foreground h-16"
                >
                  No entries
                </TableCell>
              </TableRow>
            ) : (
              entries.map((entry, index) => (
                <TableRow key={`${entry.uuid ?? ''}-${entry.name ?? ''}-${index}`}>
                  <TableCell className="font-medium">{entry.name || '-'}</TableCell>
                  <TableCell className="font-mono text-xs text-muted-foreground">
                    {entry.uuid || '-'}
                  </TableCell>
                  {kind === 'ops' && <TableCell>{entry.level ?? 4}</TableCell>}
                  {kind === 'banned-players' && (
                    <TableCell className="max-w-48 truncate">{entry.reason || '-'}</TableCell>
                  )}
                  <TableCell>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="h-7 w-7"
                      onClick={() => onRemove(index)}
                      disabled={saving}
                      aria-label="Remove entry"
                    >
                      <Trash2 className="h-4 w-4" />
                    </Button>
                  </TableCell>
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  )
}
