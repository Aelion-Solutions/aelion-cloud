'use client'

import { useMemo, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { FileBrowser, createServerFileAdapter, joinPath } from '@/components/file-browser'
import { PromptDialog } from '@/components/dialogs/prompt-dialog'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { toast } from 'sonner'
import { getFileBrowserErrorMessage } from './errors'
import Link from 'next/link'

interface ServerFilesPanelProps {
  serverId: string
  canMutate: boolean
  isGroupManaged: boolean
}

export function ServerFilesPanel({ serverId, canMutate, isGroupManaged }: ServerFilesPanelProps) {
  const queryClient = useQueryClient()
  const adapter = useMemo(() => createServerFileAdapter(serverId), [serverId])
  const [createFileDir, setCreateFileDir] = useState<string | null>(null)
  const [editing, setEditing] = useState<{
    path: string
    content: string
    encoding: string
    readOnly: boolean
  } | null>(null)
  const [saving, setSaving] = useState(false)

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: ['server-files', serverId] })
  }

  return (
    <div className="rounded-lg border border-border/70 bg-card/30 p-4 space-y-3">
      {isGroupManaged && (
        <div className="flex items-start gap-2 rounded-md border border-warning/35 bg-warning/10 px-3 py-2 text-xs text-warning">
          Files on group-managed servers are temporary and may be lost when recycled. Mutations are disabled.
        </div>
      )}
      <FileBrowser
        adapter={adapter}
        queryKey={['server-files', serverId]}
        headerExtra={
          isGroupManaged ? undefined : (
            <Button size="sm" variant="outline" className="h-8" asChild>
              <Link href="/account?tab=sftp">SFTP</Link>
            </Button>
          )
        }
        features={{
          canMutate,
          entryPoint: false,
          createFilePresets: false,
        }}
        onCreateFile={(dir) => setCreateFileDir(dir)}
        onEditFile={async (path) => {
          try {
            const content = await adapter.readContent(path)
            const encoding = content.encoding || 'utf-8'
            setEditing({
              path,
              content: content.content,
              encoding,
              readOnly: encoding === 'base64' || !canMutate,
            })
          } catch (err) {
            toast.error(getFileBrowserErrorMessage(err, 'Failed to open file'))
          }
        }}
      />

      <PromptDialog
        open={createFileDir !== null}
        onOpenChange={(o) => !o && setCreateFileDir(null)}
        title="New File"
        description="Create an empty file"
        label="File name"
        placeholder="server.properties"
        confirmLabel="Create"
        onConfirm={async (name) => {
          const path = joinPath(createFileDir ?? '', name)
          try {
            await adapter.writeContent(path, '', 'utf-8')
            toast.success('File created')
            setCreateFileDir(null)
            refresh()
            return true
          } catch (err) {
            toast.error(getFileBrowserErrorMessage(err, 'Failed to create file'))
            return false
          }
        }}
      />

      <Dialog open={!!editing} onOpenChange={(o) => !o && setEditing(null)}>
        <DialogContent className="sm:max-w-3xl max-h-[85vh] flex flex-col">
          <DialogHeader>
            <DialogTitle className="font-mono text-sm">{editing?.path}</DialogTitle>
          </DialogHeader>
          <Textarea
            className="min-h-[360px] font-mono text-xs"
            value={editing?.content ?? ''}
            readOnly={editing?.readOnly}
            onChange={(e) => setEditing((prev) => (prev ? { ...prev, content: e.target.value } : prev))}
          />
          <DialogFooter>
            <Button variant="outline" onClick={() => setEditing(null)}>
              Close
            </Button>
            {editing && !editing.readOnly && (
              <Button
                disabled={saving}
                onClick={async () => {
                  if (!editing) return
                  setSaving(true)
                  try {
                    await adapter.writeContent(editing.path, editing.content, editing.encoding)
                    toast.success('File saved')
                    setEditing(null)
                    refresh()
                  } catch (err) {
                    toast.error(getFileBrowserErrorMessage(err, 'Failed to save file'))
                  } finally {
                    setSaving(false)
                  }
                }}
              >
                Save
              </Button>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
