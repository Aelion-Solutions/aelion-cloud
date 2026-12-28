'use client'

import { useCallback, useMemo, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import {
  FileBrowser,
  createServerFileAdapter,
  createServerFileContentAdapter,
  isPathAffectedByDeletion,
  joinPath,
} from '@/components/file-browser'
import { FileEditorDialog } from '@/components/dialogs/file-editor-dialog'
import { PromptDialog } from '@/components/dialogs/prompt-dialog'
import { ActionButton, InlineNotice } from '@/ui'
import { toast } from 'sonner'
import { getFileBrowserErrorMessage } from './errors'

interface ServerFilesPanelProps {
  serverId: string
  canMutate: boolean
  isGroupManaged: boolean
}

interface EditingFileRef {
  path: string
  name: string
}

export function ServerFilesPanel({ serverId, canMutate, isGroupManaged }: ServerFilesPanelProps) {
  const queryClient = useQueryClient()
  const adapter = useMemo(() => createServerFileAdapter(serverId), [serverId])
  const [createFileDir, setCreateFileDir] = useState<string | null>(null)
  const [editingFile, setEditingFile] = useState<EditingFileRef | null>(null)

  const refresh = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: ['server-files', serverId] })
  }, [queryClient, serverId])

  const editorAdapter = useMemo(
    () =>
      editingFile
        ? createServerFileContentAdapter(serverId, editingFile.path, adapter)
        : undefined,
    [serverId, editingFile, adapter],
  )

  return (
    <div className="flex min-h-[480px] flex-col space-y-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4">
      {isGroupManaged && (
        <InlineNotice
          tone="warn"
          title="Temporary group-managed files"
          description="Files on group-managed servers are temporary and may be lost when recycled. Mutations are disabled"
        />
      )}
      <FileBrowser
        adapter={adapter}
        queryKey={['server-files', serverId]}
        headerExtra={
          isGroupManaged ? undefined : (
            <ActionButton size="sm" variant="secondary" asChild>
              <Link href="/account?tab=sftp">SFTP</Link>
            </ActionButton>
          )
        }
        features={{
          canMutate,
          entryPoint: false,
          createFilePresets: false,
        }}
        onCreateFile={(dir) => setCreateFileDir(dir)}
        onEditFile={(path, name) => setEditingFile({ path, name })}
        onDeleted={(deletedPaths) => {
          setEditingFile((current) =>
            current && isPathAffectedByDeletion(current.path, deletedPaths) ? null : current,
          )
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

      {editingFile && editorAdapter && (
        <FileEditorDialog
          key={editingFile.path}
          open
          onOpenChange={(open) => {
            if (!open) setEditingFile(null)
          }}
          adapter={editorAdapter}
          filePath={editingFile.path}
          fileName={editingFile.name}
          readOnly={!canMutate}
          onSaveSuccess={refresh}
        />
      )}
    </div>
  )
}
