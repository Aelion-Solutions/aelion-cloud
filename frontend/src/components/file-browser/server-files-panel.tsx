'use client'

import { useCallback, useMemo, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { FileBrowser, createServerFileAdapter, joinPath } from '@/components/file-browser'
import { PromptDialog } from '@/components/dialogs/prompt-dialog'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { Download, FileWarning } from 'lucide-react'
import { toast } from 'sonner'
import { getFileBrowserErrorMessage } from './errors'
import Link from 'next/link'

interface ServerFilesPanelProps {
  serverId: string
  canMutate: boolean
  isGroupManaged: boolean
}

interface EditingFileState {
  path: string
  content: string
  initialContent: string
  encoding: string
  readOnly: boolean
  isBinary: boolean
}

export function ServerFilesPanel({ serverId, canMutate, isGroupManaged }: ServerFilesPanelProps) {
  const queryClient = useQueryClient()
  const adapter = useMemo(() => createServerFileAdapter(serverId), [serverId])
  const [createFileDir, setCreateFileDir] = useState<string | null>(null)
  const [editing, setEditing] = useState<EditingFileState | null>(null)
  const [saving, setSaving] = useState(false)
  const [discardConfirmOpen, setDiscardConfirmOpen] = useState(false)

  const refresh = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: ['server-files', serverId] })
  }, [queryClient, serverId])

  const isDirty = Boolean(
    editing && !editing.readOnly && !editing.isBinary && editing.content !== editing.initialContent,
  )

  const handleRequestClose = () => {
    if (saving) return
    if (isDirty) {
      setDiscardConfirmOpen(true)
      return
    }
    setEditing(null)
  }

  const handleSave = async () => {
    if (!editing || editing.readOnly || editing.isBinary || saving) return
    setSaving(true)
    try {
      await adapter.writeContent(editing.path, editing.content, editing.encoding)
      toast.success('File saved')
      setEditing(null)
      setDiscardConfirmOpen(false)
      refresh()
    } catch (err) {
      toast.error(getFileBrowserErrorMessage(err, 'Failed to save file'))
    } finally {
      setSaving(false)
    }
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
            const isBinary = encoding === 'base64'
            setEditing({
              path,
              content: isBinary ? '' : content.content,
              initialContent: isBinary ? '' : content.content,
              encoding,
              readOnly: isBinary || !canMutate,
              isBinary,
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

      <Dialog
        open={!!editing}
        onOpenChange={(open) => {
          if (!open) handleRequestClose()
        }}
      >
        <DialogContent className="sm:max-w-3xl max-h-[85vh] flex flex-col">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2 font-mono text-sm">
              <span className="truncate">{editing?.path}</span>
              {isDirty && (
                <Badge variant="outline" className="font-sans text-[10px]">
                  Unsaved
                </Badge>
              )}
            </DialogTitle>
          </DialogHeader>
          {editing?.isBinary ? (
            <div className="flex flex-col items-center justify-center gap-3 rounded-lg border border-dashed bg-muted/30 py-12 px-6 text-center">
              <FileWarning className="h-8 w-8 text-muted-foreground" />
              <div className="space-y-1">
                <p className="text-sm font-medium">Binary file cannot be edited as text</p>
                <p className="text-xs text-muted-foreground">
                  Download this file to inspect or modify it locally.
                </p>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => {
                  void adapter.download(editing.path).catch(() => toast.error('Download failed'))
                }}
              >
                <Download className="h-4 w-4 mr-2" />
                Download file
              </Button>
            </div>
          ) : (
            <Textarea
              className="min-h-[360px] font-mono text-xs"
              value={editing?.content ?? ''}
              readOnly={editing?.readOnly}
              onKeyDown={(e) => {
                if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
                  e.preventDefault()
                  void handleSave()
                }
              }}
              onChange={(e) =>
                setEditing((prev) => (prev ? { ...prev, content: e.target.value } : prev))
              }
            />
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={handleRequestClose} disabled={saving}>
              Close
            </Button>
            {editing && !editing.readOnly && !editing.isBinary && (
              <Button type="button" disabled={saving} onClick={() => void handleSave()}>
                {saving ? 'Saving…' : 'Save'}
              </Button>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <AlertDialog open={discardConfirmOpen} onOpenChange={setDiscardConfirmOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Discard unsaved changes?</AlertDialogTitle>
            <AlertDialogDescription>
              You have unsaved edits in <code>{editing?.path}</code>. Closing will discard them.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Keep editing</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={() => {
                setDiscardConfirmOpen(false)
                setEditing(null)
              }}
            >
              Discard changes
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
