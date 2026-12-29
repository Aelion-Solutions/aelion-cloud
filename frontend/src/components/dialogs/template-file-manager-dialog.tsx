'use client'

import { useCallback, useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { ServerTemplate } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { ActionButton, VantageModal } from '@/ui'
import { FileEditorDialog } from '@/components/dialogs/file-editor-dialog'
import { CreateFileDialog } from '@/components/dialogs/create-file-dialog'
import {
  FileBrowser,
  createTemplateFileAdapter,
  formatRelativeTime,
  isPathAffectedByDeletion,
} from '@/components/file-browser'
import { toast } from 'sonner'
import { Files } from 'lucide-react'

interface TemplateFileManagerDialogProps {
  template: ServerTemplate
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function TemplateFileManagerDialog({
  template,
  open,
  onOpenChange,
}: TemplateFileManagerDialogProps) {
  const queryClient = useQueryClient()
  const adapter = useMemo(() => createTemplateFileAdapter(template.id), [template.id])
  const [hasChanges, setHasChanges] = useState(false)
  const [showSyncPrompt, setShowSyncPrompt] = useState(false)
  const [editingFile, setEditingFile] = useState<{ path: string; name: string } | null>(null)
  const [showCreateFileDialog, setShowCreateFileDialog] = useState(false)
  const [createFileDir, setCreateFileDir] = useState('')

  const markChanged = useCallback(() => {
    setHasChanges(true)
    // Every edit is a new version, so the sync state shown on the page is out of date.
    void queryClient.invalidateQueries({ queryKey: ['templates'] })
  }, [queryClient])

  const syncMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post(`/api/templates/${template.id}/sync`, { syncAll: true })
      return response.data.data
    },
    onSuccess: (data: { jobId?: string } | undefined) => {
      if (data?.jobId) {
        toast.info('Template sync started', { description: 'This may take a second.' })
      } else {
        toast.success('Template sync queued')
      }
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      setEditingFile(null)
      setHasChanges(false)
      setShowSyncPrompt(false)
      onOpenChange(false)
    },
    onError: (error: unknown) => {
      setShowSyncPrompt(false)
      toast.error(getApiErrorMessage(error, 'Failed to sync template'))
    },
  })

  const entryPointMutation = useMutation({
    mutationFn: async (entryPointJar: string) => {
      await api.put(`/api/templates/${template.id}/entrypoint`, { entryPointJar })
    },
    onSuccess: () => {
      toast.success('Entry point updated')
      markChanged()
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to set entry point'))
    },
  })

  const handleDialogOpenChange = useCallback(
    (nextOpen: boolean) => {
      if (!nextOpen && hasChanges) {
        setShowSyncPrompt(true)
        return
      }
      if (!nextOpen) {
        setHasChanges(false)
        setEditingFile(null)
      }
      onOpenChange(nextOpen)
    },
    [hasChanges, onOpenChange],
  )

  if (!open) return null

  return (
    <>
      <VantageModal
        open={open}
        onOpenChange={handleDialogOpenChange}
        size="xl"
        className="w-[95vw] sm:max-w-[1100px]"
        bodyClassName="flex min-h-0 flex-1 overflow-hidden p-4 sm:px-6"
        title={`Manage Files: ${template.name}`}
        icon={
          <Files
            size={18}
            strokeWidth={1.5}
            className="text-[var(--ae-text-secondary)]"
            aria-hidden="true"
          />
        }
        description="Upload, organize, and manage template files. These files will be copied when creating servers from this template."
      >
        <div className="flex min-h-0 flex-1 overflow-hidden">
          <FileBrowser
            adapter={adapter}
            queryKey={['template-files', template.id]}
            features={{
              entryPoint: true,
              createFilePresets: true,
            }}
            entryPointJar={template.entryPointJar}
            onSetEntryPoint={(path) => entryPointMutation.mutate(path)}
            onEditFile={(path, name) => setEditingFile({ path, name })}
            onCreateFile={(dir) => {
              setCreateFileDir(dir)
              setShowCreateFileDialog(true)
            }}
            onDeleted={(deletedPaths) => {
              setEditingFile((current) =>
                current && isPathAffectedByDeletion(current.path, deletedPaths) ? null : current,
              )
            }}
            onChanged={markChanged}
            className={
              editingFile
                ? 'w-[38%] min-w-[280px] max-w-[420px] shrink-0 border-r border-[var(--ae-border-subtle)] pr-3'
                : undefined
            }
            updatedAtLabel={
              template.updatedAt ? `Updated ${formatRelativeTime(template.updatedAt)}` : undefined
            }
          />
          {editingFile ? (
            <FileEditorDialog
              key={editingFile.path}
              open
              embedded
              onOpenChange={(o) => {
                if (!o) setEditingFile(null)
              }}
              templateId={template.id}
              filePath={editingFile.path}
              fileName={editingFile.name}
              onSaveSuccess={markChanged}
            />
          ) : (
            <div className="hidden flex-1 items-center justify-center border-l border-[var(--ae-border-subtle)] px-6 text-[0.875rem] text-[var(--ae-text-muted)] lg:flex">
              Select a file to edit it here.
            </div>
          )}
        </div>
      </VantageModal>

      <VantageModal
        open={showSyncPrompt}
        onOpenChange={setShowSyncPrompt}
        size="sm"
        title="Sync template to nodes?"
        description="You changed template files. Queue a sync so nodes pick up the updates?"
        footer={
          <>
            <ActionButton
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => {
                setEditingFile(null)
                setHasChanges(false)
                setShowSyncPrompt(false)
                onOpenChange(false)
              }}
            >
              Skip
            </ActionButton>
            <ActionButton
              type="button"
              variant="primary"
              size="sm"
              loading={syncMutation.isPending}
              onClick={() => syncMutation.mutate()}
            >
              Sync now
            </ActionButton>
          </>
        }
      >
        <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">
          Nodes need the updated template bundle before new servers can use your file changes.
        </p>
      </VantageModal>

      <CreateFileDialog
        open={showCreateFileDialog}
        onOpenChange={setShowCreateFileDialog}
        templateId={template.id}
        currentPath={createFileDir}
        directories={[]}
        onFileCreated={() => {
          markChanged()
          void queryClient.invalidateQueries({ queryKey: ['template-files', template.id] })
        }}
      />
    </>
  )
}
