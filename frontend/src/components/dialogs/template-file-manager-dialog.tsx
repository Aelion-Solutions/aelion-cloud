'use client'

import { useCallback, useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import type { ServerTemplate } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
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
import { FileEditorDialog } from '@/components/dialogs/file-editor-dialog'
import { CreateFileDialog } from '@/components/dialogs/create-file-dialog'
import {
  FileBrowser,
  createTemplateFileAdapter,
  formatRelativeTime,
} from '@/components/file-browser'
import { toast } from 'sonner'
import { Files } from 'lucide-react'

interface TemplateFileManagerDialogProps {
  template: ServerTemplate
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function TemplateFileManagerDialog({ template, open, onOpenChange }: TemplateFileManagerDialogProps) {
  const queryClient = useQueryClient()
  const adapter = useMemo(() => createTemplateFileAdapter(template.id), [template.id])
  const [hasChanges, setHasChanges] = useState(false)
  const [showSyncPrompt, setShowSyncPrompt] = useState(false)
  const [editingFile, setEditingFile] = useState<{ path: string; name: string } | null>(null)
  const [showCreateFileDialog, setShowCreateFileDialog] = useState(false)
  const [createFileDir, setCreateFileDir] = useState('')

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
      setHasChanges(false)
      setShowSyncPrompt(false)
      onOpenChange(false)
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to sync template'))
    },
  })

  const entryPointMutation = useMutation({
    mutationFn: async (entryPointJar: string) => {
      await api.put(`/api/templates/${template.id}/entrypoint`, { entryPointJar })
    },
    onSuccess: () => {
      toast.success('Entry point updated')
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      setHasChanges(true)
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
      if (!nextOpen) setHasChanges(false)
      onOpenChange(nextOpen)
    },
    [hasChanges, onOpenChange],
  )

  if (!open) return null

  return (
    <>
      <Dialog open={open} onOpenChange={handleDialogOpenChange}>
        <DialogContent className="sm:max-w-[1100px] w-[95vw] max-h-[90vh] flex flex-col">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <Files className="h-5 w-5" />
              Manage Files: {template.name}
            </DialogTitle>
            <DialogDescription>
              Upload, organize, and manage template files. These files will be copied when creating servers from this
              template.
            </DialogDescription>
          </DialogHeader>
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
              onChanged={() => setHasChanges(true)}
              className={editingFile ? 'w-[38%] min-w-[280px] max-w-[420px] shrink-0 border-r pr-3' : undefined}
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
                onSaveSuccess={() => setHasChanges(true)}
              />
            ) : (
              <div className="hidden lg:flex flex-1 items-center justify-center text-sm text-muted-foreground border-l px-6">
                Select a file to edit it here.
              </div>
            )}
          </div>
        </DialogContent>
      </Dialog>

      <AlertDialog open={showSyncPrompt} onOpenChange={setShowSyncPrompt}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Sync template to nodes?</AlertDialogTitle>
            <AlertDialogDescription>
              You changed template files. Queue a sync so nodes pick up the updates?
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel
              onClick={() => {
                setHasChanges(false)
                setShowSyncPrompt(false)
                onOpenChange(false)
              }}
            >
              Skip
            </AlertDialogCancel>
            <AlertDialogAction onClick={() => syncMutation.mutate()} disabled={syncMutation.isPending}>
              Sync now
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <CreateFileDialog
        open={showCreateFileDialog}
        onOpenChange={setShowCreateFileDialog}
        templateId={template.id}
        currentPath={createFileDir}
        directories={[]}
        onFileCreated={() => {
          setHasChanges(true)
          void queryClient.invalidateQueries({ queryKey: ['template-files', template.id] })
        }}
      />
    </>
  )
}
