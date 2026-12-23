'use client'

import { useEffect, useMemo, useState } from 'react'
import { Button } from '@/components/ui/button'
import { toast } from 'sonner'
import {
  parsePlayerList,
  playerListFileName,
  serializePlayerList,
  type PlayerListEntry,
  type PlayerListKind,
} from '@/lib/server-config'
import {
  ConfigActionBar,
  ConfigFileNotices,
  RawEditorPanel,
  useServerConfigFile,
} from './config-file-helpers'
import { PlayerListAddDialog } from './player-list-add-dialog'
import { PlayerListTable } from './player-list-table'

interface PlayerListEditorProps {
  serverId: string
  kind: PlayerListKind
  isRunning?: boolean
  editMode?: 'form' | 'raw'
}

export function PlayerListEditor({
  serverId,
  kind,
  isRunning,
  editMode = 'form',
}: PlayerListEditorProps) {
  const filename = playerListFileName(kind)
  const file = useServerConfigFile({ serverId, path: filename })
  const [entries, setEntries] = useState<PlayerListEntry[]>([])
  const [baselineEntries, setBaselineEntries] = useState<PlayerListEntry[]>([])
  const [rawDraft, setRawDraft] = useState('')
  const [baselineRaw, setBaselineRaw] = useState('')
  const [addOpen, setAddOpen] = useState(false)

  useEffect(() => {
    if (file.loading) return
    setRawDraft(file.rawContent)
    setBaselineRaw(file.rawContent)
    try {
      const parsed = parsePlayerList(file.rawContent || '[]')
      setEntries(parsed)
      setBaselineEntries(parsed)
    } catch {
      setEntries([])
      setBaselineEntries([])
    }
  }, [file.rawContent, file.loading])

  const dirty = useMemo(() => {
    if (editMode === 'raw') return rawDraft !== baselineRaw
    return serializePlayerList(entries) !== serializePlayerList(baselineEntries)
  }, [editMode, rawDraft, baselineRaw, entries, baselineEntries])

  const handleReset = () => {
    setEntries(baselineEntries)
    setRawDraft(baselineRaw)
  }

  const handleSave = async () => {
    if (editMode === 'raw') {
      const ok = await file.save(rawDraft)
      if (ok) {
        setBaselineRaw(rawDraft)
        try {
          const parsed = parsePlayerList(rawDraft || '[]')
          setEntries(parsed)
          setBaselineEntries(parsed)
        } catch {
          /* validated on save */
        }
      }
      return
    }

    const content = serializePlayerList(entries)
    const ok = await file.save(content)
    if (ok) {
      setRawDraft(content)
      setBaselineRaw(content)
      setBaselineEntries(entries)
    }
  }

  if (file.loading) {
    return <p className="text-sm text-muted-foreground py-8">Loading {filename}…</p>
  }

  if (file.error) {
    return <p className="text-sm text-destructive py-8">{file.error}</p>
  }

  return (
    <div className="space-y-4">
      <ConfigFileNotices existed={file.existed} filename={filename} isRunning={isRunning} />

      {editMode === 'raw' ? (
        <RawEditorPanel content={rawDraft} onContentChange={setRawDraft} filename={filename} />
      ) : (
        <PlayerListTable
          kind={kind}
          filename={filename}
          entries={entries}
          saving={file.saving}
          onAddClick={() => setAddOpen(true)}
          onRemove={(index) => setEntries((prev) => prev.filter((_, i) => i !== index))}
        />
      )}

      <ConfigActionBar
        dirty={dirty}
        saving={file.saving}
        onReset={handleReset}
        onSave={() => void handleSave()}
      />

      <PlayerListAddDialog
        kind={kind}
        open={addOpen}
        onOpenChange={setAddOpen}
        onAdd={(entry) => setEntries((prev) => [...prev, entry])}
      />
    </div>
  )
}
