'use client'

import { useCallback, useMemo, useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  ActionButton,
  CheckboxControl,
  ConfirmModal,
  Field,
  ProgressMeter,
} from '@/ui'
import { PromptDialog } from '@/components/dialogs/prompt-dialog'
import { DirectoryNote, FileTreeItem } from './file-tree-item'
import { useFileListing } from './use-file-listing'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { getFileBrowserErrorMessage } from './errors'
import {
  Folder,
  Upload,
  Trash2,
  Download,
  FolderPlus,
  FilePlus,
  HardDrive,
  Files,
  RefreshCw,
  X,
  Check,
  Archive,
  CheckSquare,
  CloudUpload,
  ChevronRight,
  Search,
  Home,
} from 'lucide-react'
import { collectFilesFromDataTransfer, collectFilesFromFileList } from '@/lib/collect-dropped-files'
import {
  DEFAULT_FILE_BROWSER_FEATURES,
  joinPath,
  parentDir,
  renamePath,
  resolveUploadTargetPath,
  type FileBrowserAdapter,
  type FileBrowserFeatures,
} from './types'
import {
  buildFileTree,
  countChildren,
  filterFileTree,
  findNodeByPath,
  formatBytes,
  isPathAffectedByDeletion,
} from './utils'

function notifyBulkDeleteOutcome(
  deleted: string[],
  failed: Array<{ path: string; message: string }>,
): void {
  if (failed.length === 0) {
    toast.success(`Deleted ${deleted.length} item${deleted.length === 1 ? '' : 's'}`)
    return
  }
  if (deleted.length === 0) {
    toast.error(failed[0]?.message || 'Failed to delete selected items')
    return
  }
  toast.error(
    `Deleted ${deleted.length} item${deleted.length === 1 ? '' : 's'}, failed to delete ${failed.length} (${failed[0]?.path})`,
  )
}

function buildAncestors(path: string): string[] {
  if (!path) return []
  const parts = path.split('/').filter(Boolean)
  const ancestors: string[] = []
  let current = ''
  for (const part of parts) {
    current = current ? `${current}/${part}` : part
    ancestors.push(current)
  }
  return ancestors
}

export interface FileBrowserProps {
  adapter: FileBrowserAdapter
  queryKey: unknown[]
  features?: Partial<FileBrowserFeatures>
  entryPointJar?: string | null
  onSetEntryPoint?: (path: string) => void
  onEditFile?: (path: string, name: string) => void
  onCreateFile?: (dirPath: string) => void
  onDeleted?: (deletedPaths: string[]) => void
  onChanged?: () => void
  className?: string
  headerExtra?: React.ReactNode
  updatedAtLabel?: string
}

export function FileBrowser({
  adapter,
  queryKey,
  features: featureOverrides,
  entryPointJar,
  onSetEntryPoint,
  onEditFile,
  onCreateFile,
  onDeleted,
  onChanged,
  className,
  headerExtra,
  updatedAtLabel,
}: FileBrowserProps) {
  const features: FileBrowserFeatures = { ...DEFAULT_FILE_BROWSER_FEATURES, ...featureOverrides }
  const queryClient = useQueryClient()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const folderInputRef = useRef<HTMLInputElement>(null)
  const zipInputRef = useRef<HTMLInputElement>(null)
  const uploadTargetRef = useRef<string | null>(null)

  const [selectedPath, setSelectedPath] = useState<string | null>(null)
  const [focusedDir, setFocusedDir] = useState<string>('')
  const [searchQuery, setSearchQuery] = useState<string>('')
  const [expandedPaths, setExpandedPaths] = useState<Set<string>>(new Set())
  const [isDragging, setIsDragging] = useState(false)
  const [uploadProgress, setUploadProgress] = useState<number | null>(null)
  const [showNewFolderInput, setShowNewFolderInput] = useState(false)
  const [newFolderName, setNewFolderName] = useState('')
  const [newFolderParent, setNewFolderParent] = useState<string | null>(null)
  const [draggedPath, setDraggedPath] = useState<string | null>(null)
  const [dropTargetPath, setDropTargetPath] = useState<string | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<string | null>(null)
  const [isSingleDeleting, setIsSingleDeleting] = useState(false)
  const [bulkDeleteTargets, setBulkDeleteTargets] = useState<string[] | null>(null)
  const [isBulkDeleting, setIsBulkDeleting] = useState(false)
  const [showZipConfirm, setShowZipConfirm] = useState<File | null>(null)
  const [zipClearExisting, setZipClearExisting] = useState(false)
  const [selectedPaths, setSelectedPaths] = useState<Set<string>>(new Set())
  const [isMultiSelectMode, setIsMultiSelectMode] = useState(false)
  const [renamePrompt, setRenamePrompt] = useState<{ path: string; name: string } | null>(null)
  const [copyPrompt, setCopyPrompt] = useState<{ path: string; name: string } | null>(null)
  const dragCounterRef = useRef(0)

  const {
    lazy,
    data,
    files,
    isLoading,
    isError,
    error,
    statusByPath,
    openDirectories,
    forgetDirectories,
    refresh,
    retryDirectory,
  } = useFileListing(adapter, queryKey)

  const fileTree = useMemo(() => buildFileTree(files, { sizes: !lazy }), [files, lazy])
  const directories = useMemo(
    () =>
      files
        .filter((f) => f.isDirectory)
        .map((f) => f.path)
        .sort((a, b) => a.localeCompare(b)),
    [files],
  )

  const scopedDirNode = useMemo(() => {
    if (!focusedDir) return null
    const found = findNodeByPath(fileTree, focusedDir)
    return found?.isDirectory ? found : null
  }, [fileTree, focusedDir])

  const activeFocusedDir = scopedDirNode ? scopedDirNode.path : ''

  const scopedTree = useMemo(
    () => (scopedDirNode ? (scopedDirNode.children ?? []) : fileTree),
    [scopedDirNode, fileTree],
  )

  const { nodes: visibleTree, expandedPaths: searchExpandedPaths } = useMemo(
    () => filterFileTree(scopedTree, searchQuery),
    [scopedTree, searchQuery],
  )

  const effectiveExpandedPaths = useMemo(() => {
    if (searchExpandedPaths.size === 0) return expandedPaths
    const merged = new Set(expandedPaths)
    for (const p of searchExpandedPaths) merged.add(p)
    return merged
  }, [expandedPaths, searchExpandedPaths])

  const breadcrumbDirPath = useMemo(() => {
    if (selectedPath) {
      const node = findNodeByPath(fileTree, selectedPath)
      if (node?.isDirectory) return node.path
      const parent = parentDir(selectedPath)
      if (parent) return parent
    }
    return activeFocusedDir
  }, [selectedPath, fileTree, activeFocusedDir])

  const breadcrumbSegments = useMemo(() => {
    if (!breadcrumbDirPath) return []
    const parts = breadcrumbDirPath.split('/').filter(Boolean)
    const segments: Array<{ label: string; path: string }> = []
    let current = ''
    for (const part of parts) {
      current = current ? `${current}/${part}` : part
      segments.push({ label: part, path: current })
    }
    return segments
  }, [breadcrumbDirPath])

  const handleJumpToRoot = useCallback(() => {
    setFocusedDir('')
    setSelectedPath(null)
  }, [])

  const expandDirectories = useCallback(
    (paths: string[]) => {
      openDirectories(paths)
      setExpandedPaths((prev) => new Set([...prev, ...paths]))
    },
    [openDirectories],
  )

  const handleJumpToDir = useCallback(
    (dirPath: string) => {
      setFocusedDir(dirPath)
      setSelectedPath(dirPath)
      expandDirectories(buildAncestors(dirPath))
    },
    [expandDirectories],
  )

  const invalidate = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey })
    onChanged?.()
  }, [queryClient, queryKey, onChanged])

  const runMutate = useCallback(
    async (fn: () => Promise<unknown>, success: string, errMsg: string) => {
      try {
        await fn()
        toast.success(success)
        invalidate()
        return true
      } catch (err) {
        toast.error(getFileBrowserErrorMessage(err, errMsg))
        return false
      }
    },
    [invalidate],
  )

  const uploadMutation = useMutation({
    mutationFn: async (fileList: FileList | File[]) => {
      const entries = collectFilesFromFileList(fileList)
      const selected = uploadTargetRef.current ?? selectedPath ?? (activeFocusedDir || null)
      uploadTargetRef.current = null
      return adapter.upload(entries, {
        selectedPath: selected,
        existingFiles: files,
        onProgress: ({ percent }) => setUploadProgress(percent),
      })
    },
    onSuccess: (result) => {
      setUploadProgress(null)
      toast.success(`Uploaded ${result.uploadedCount} file(s)`)
      invalidate()
    },
    onError: (err) => {
      setUploadProgress(null)
      toast.error(getFileBrowserErrorMessage(err, 'Upload failed'))
    },
  })

  const extractZipMutation = useMutation({
    mutationFn: async ({ file, clearExisting }: { file: File; clearExisting: boolean }) => {
      const activeSelection = selectedPath ?? (activeFocusedDir || null)
      const target =
        activeSelection && files.find((f) => f.path === activeSelection)?.isDirectory
          ? activeSelection
          : activeSelection
            ? parentDir(activeSelection)
            : ''
      await adapter.extractZip(file, target, { clearExisting })
    },
    onSuccess: () => {
      toast.success('ZIP extracted')
      invalidate()
    },
    onError: (err) => toast.error(getFileBrowserErrorMessage(err, 'ZIP extract failed')),
  })

  const handleCreateFolder = useCallback(async () => {
    if (!newFolderName.trim()) return
    let folderPath = newFolderName.trim()
    const parent = newFolderParent ?? selectedPath ?? (activeFocusedDir || null)
    if (parent) {
      const selected = files.find((f) => f.path === parent)
      if (selected?.isDirectory) {
        folderPath = joinPath(parent, folderPath)
      } else if (selected) {
        folderPath = joinPath(parentDir(parent), folderPath)
      } else {
        folderPath = joinPath(parent, folderPath)
      }
    }
    const ok = await runMutate(
      () => adapter.mkdir(folderPath),
      'Folder created',
      'Failed to create folder',
    )
    if (ok) {
      setShowNewFolderInput(false)
      setNewFolderName('')
      setNewFolderParent(null)
      expandDirectories([parentDir(folderPath) || folderPath])
    }
  }, [
    adapter,
    files,
    newFolderName,
    newFolderParent,
    selectedPath,
    activeFocusedDir,
    runMutate,
    expandDirectories,
  ])

  const dropDirectories = useCallback(
    (paths: string[]) => {
      forgetDirectories(paths)
      setExpandedPaths(
        (prev) => new Set([...prev].filter((path) => !isPathAffectedByDeletion(path, paths))),
      )
    },
    [forgetDirectories],
  )

  const moveEntry = useCallback(
    async (sourcePath: string, destPath: string) => {
      await adapter.move(sourcePath, destPath)
      dropDirectories([sourcePath])
    },
    [adapter, dropDirectories],
  )

  const handleMove = useCallback(
    async (sourcePath: string, targetDir: string) => {
      const name = sourcePath.includes('/')
        ? sourcePath.slice(sourcePath.lastIndexOf('/') + 1)
        : sourcePath
      const destPath = joinPath(targetDir, name)
      await runMutate(() => moveEntry(sourcePath, destPath), 'Moved', 'Failed to move')
    },
    [moveEntry, runMutate],
  )

  const handleConfirmSingleDelete = useCallback(async () => {
    if (!deleteTarget || isSingleDeleting) return
    setIsSingleDeleting(true)
    try {
      const ok = await runMutate(
        async () => {
          await adapter.delete(deleteTarget)
          dropDirectories([deleteTarget])
        },
        'Deleted',
        'Delete failed',
      )
      if (ok) {
        const deletedPaths = [deleteTarget]
        if (selectedPath && isPathAffectedByDeletion(selectedPath, deletedPaths)) {
          setSelectedPath(null)
        }
        if (focusedDir && isPathAffectedByDeletion(focusedDir, deletedPaths)) {
          setFocusedDir('')
        }
        onDeleted?.(deletedPaths)
      }
      setDeleteTarget(null)
    } finally {
      setIsSingleDeleting(false)
    }
  }, [
    adapter,
    deleteTarget,
    dropDirectories,
    focusedDir,
    isSingleDeleting,
    onDeleted,
    runMutate,
    selectedPath,
  ])

  const handleConfirmBulkDelete = useCallback(async () => {
    if (!bulkDeleteTargets || bulkDeleteTargets.length === 0 || isBulkDeleting) return
    setIsBulkDeleting(true)
    const deleted: string[] = []
    const failed: Array<{ path: string; message: string }> = []
    try {
      for (const path of bulkDeleteTargets) {
        try {
          await adapter.delete(path)
          deleted.push(path)
        } catch (err) {
          failed.push({ path, message: getFileBrowserErrorMessage(err, `Failed to delete ${path}`) })
        }
      }

      if (deleted.length > 0) {
        setSelectedPaths((prev) => {
          const next = new Set(prev)
          for (const p of prev) {
            if (isPathAffectedByDeletion(p, deleted)) next.delete(p)
          }
          return next
        })
        if (selectedPath && isPathAffectedByDeletion(selectedPath, deleted)) {
          setSelectedPath(null)
        }
        if (focusedDir && isPathAffectedByDeletion(focusedDir, deleted)) {
          setFocusedDir('')
        }
        onDeleted?.(deleted)
        dropDirectories(deleted)
        invalidate()
      }

      notifyBulkDeleteOutcome(deleted, failed)
    } finally {
      setIsBulkDeleting(false)
      setBulkDeleteTargets(null)
    }
  }, [
    adapter,
    bulkDeleteTargets,
    dropDirectories,
    focusedDir,
    invalidate,
    isBulkDeleting,
    onDeleted,
    selectedPath,
  ])

  const selectedNode = selectedPath ? findNodeByPath(fileTree, selectedPath) : null
  const selectedFile = selectedPath ? files.find((f) => f.path === selectedPath) : null
  const selectedDirInfo = selectedNode?.isDirectory && !lazy ? countChildren(selectedNode) : null
  const dropUploadTarget = resolveUploadTargetPath(
    selectedPath ?? (activeFocusedDir || null),
    files,
  )

  const renderTreeContent = () => {
    if (isLoading) {
      return (
        <div className="p-8 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
          Loading files
        </div>
      )
    }
    if (isError) {
      return (
        <div className="space-y-3 p-8 text-center">
          <p className="text-[0.8125rem] text-[var(--ae-status-fault)]">
            {getFileBrowserErrorMessage(error, 'Failed to load files')}
          </p>
          <ActionButton type="button" variant="outline" size="sm" onClick={refresh}>
            Retry
          </ActionButton>
        </div>
      )
    }
    if (files.length === 0) {
      return (
        <div className="p-8 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
          No files yet
        </div>
      )
    }
    if (searchQuery.trim().length > 0 && visibleTree.length === 0) {
      return (
        <div className="space-y-2 p-8 text-center">
          <p className="text-[0.8125rem] text-[var(--ae-text-muted)]">
            No files match &ldquo;{searchQuery.trim()}&rdquo;
          </p>
          <ActionButton
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setSearchQuery('')}
          >
            Clear filter
          </ActionButton>
        </div>
      )
    }
    if (lazy && activeFocusedDir && scopedTree.length === 0) {
      const status = statusByPath.get(activeFocusedDir)
      if (status !== 'loaded') {
        return (
          <DirectoryNote status={status} onRetry={() => retryDirectory(activeFocusedDir)} />
        )
      }
    }
    if (visibleTree.length === 0) {
      return (
        <div className="space-y-2 p-8 text-center">
          <p className="text-[0.8125rem] text-[var(--ae-text-muted)]">This folder is empty</p>
          {activeFocusedDir && (
            <ActionButton type="button" variant="outline" size="sm" onClick={handleJumpToRoot}>
              Back to Root
            </ActionButton>
          )}
        </div>
      )
    }
    return visibleTree.map((node) => (
      <FileTreeItem
        key={node.path}
        node={node}
        selectedPath={selectedPath}
        expandedPaths={effectiveExpandedPaths}
        entryPointJar={entryPointJar}
        directories={directories}
        draggedPath={draggedPath}
        dropTargetPath={dropTargetPath}
        isMultiSelectMode={isMultiSelectMode}
        selectedPaths={selectedPaths}
        features={features}
        directoryStatus={lazy ? statusByPath : undefined}
        onRetryDirectory={retryDirectory}
        onSelect={setSelectedPath}
        onToggleExpand={(path) => {
          openDirectories([path])
          setExpandedPaths((prev) => {
            const next = new Set(prev)
            if (next.has(path)) next.delete(path)
            else next.add(path)
            return next
          })
        }}
        onDelete={setDeleteTarget}
        onDownload={(path) =>
          void adapter.download(path).catch(() => toast.error('Download failed'))
        }
        onDownloadZip={(path) =>
          void adapter.downloadZip([path]).catch(() => toast.error('ZIP download failed'))
        }
        onEdit={onEditFile}
        onSetEntryPoint={onSetEntryPoint}
        onMove={features.canMutate ? handleMove : undefined}
        onCopy={
          features.copy && features.canMutate
            ? (path) => {
                const name = path.includes('/') ? path.slice(path.lastIndexOf('/') + 1) : path
                setCopyPrompt({ path, name: `${name}.copy` })
              }
            : undefined
        }
        onRename={
          features.rename && features.canMutate
            ? (path, name) => setRenamePrompt({ path, name })
            : undefined
        }
        onNewFile={
          features.canMutate
            ? (dir) => {
                setSelectedPath(dir)
                onCreateFile?.(dir)
              }
            : undefined
        }
        onNewFolder={
          features.canMutate
            ? (dir) => {
                setNewFolderParent(dir)
                setShowNewFolderInput(true)
              }
            : undefined
        }
        onUploadHere={
          features.upload && features.canMutate
            ? (dir) => {
                uploadTargetRef.current = dir
                fileInputRef.current?.click()
              }
            : undefined
        }
        onDragStart={setDraggedPath}
        onDragEnd={() => {
          setDraggedPath(null)
          setDropTargetPath(null)
        }}
        onDropTarget={setDropTargetPath}
        onToggleMultiSelect={(path) => {
          setSelectedPaths((prev) => {
            const next = new Set(prev)
            if (next.has(path)) next.delete(path)
            else next.add(path)
            return next
          })
        }}
      />
    ))
  }

  return (
    <div className={cn('flex min-h-0 flex-1 flex-col gap-3', className)}>
      <div className="flex flex-wrap items-center gap-6 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-4 py-2.5 text-[0.8125rem]">
        {!lazy && (
          <>
            <div className="flex items-center gap-2">
              <Files
                size={15}
                strokeWidth={1.5}
                className="text-[var(--ae-text-muted)]"
                aria-hidden="true"
              />
              <span className="text-[var(--ae-text-muted)]">Files</span>
              <span className="font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
                {data?.fileCount ?? files.filter((f) => !f.isDirectory).length}
              </span>
            </div>
            <div className="flex items-center gap-2">
              <HardDrive
                size={15}
                strokeWidth={1.5}
                className="text-[var(--ae-text-muted)]"
                aria-hidden="true"
              />
              <span className="text-[var(--ae-text-muted)]">Size</span>
              <span className="font-mono font-medium tabular-nums text-[var(--ae-text-primary)]">
                {formatBytes(data?.totalSize ?? 0)}
              </span>
            </div>
          </>
        )}
        {updatedAtLabel && (
          <div className="flex items-center gap-2 text-[var(--ae-text-muted)]">
            {updatedAtLabel}
          </div>
        )}
        <div className="ml-auto flex items-center gap-2">
          {headerExtra}
          <ActionButton
            type="button"
            variant="ghost"
            size="sm"
            aria-label="Refresh files"
            onClick={refresh}
            disabled={isLoading}
          >
            <RefreshCw
              size={15}
              strokeWidth={1.5}
              className={cn(isLoading && 'animate-spin')}
              aria-hidden="true"
            />
          </ActionButton>
        </div>
      </div>

      {features.canMutate && (
        <div className="flex flex-wrap items-center gap-2">
          {features.upload && (
            <>
              <ActionButton
                type="button"
                variant="secondary"
                size="sm"
                leadingIcon={<Upload size={14} strokeWidth={1.5} />}
                onClick={() => fileInputRef.current?.click()}
                disabled={uploadMutation.isPending || extractZipMutation.isPending}
              >
                Upload Files
              </ActionButton>
              <input
                ref={fileInputRef}
                type="file"
                multiple
                className="hidden"
                onChange={(e) => {
                  // Copy the list: resetting the value below also empties the live FileList.
                  if (e.target.files?.length) uploadMutation.mutate(Array.from(e.target.files))
                  e.target.value = ''
                }}
              />
              <ActionButton
                type="button"
                variant="secondary"
                size="sm"
                leadingIcon={<Folder size={14} strokeWidth={1.5} />}
                onClick={() => folderInputRef.current?.click()}
                disabled={uploadMutation.isPending}
              >
                Upload Folder
              </ActionButton>
              <input
                ref={folderInputRef}
                type="file"
                multiple
                className="hidden"
                onChange={(e) => {
                  if (e.target.files?.length) uploadMutation.mutate(Array.from(e.target.files))
                  e.target.value = ''
                }}
                {...({
                  webkitdirectory: '',
                  directory: '',
                } as React.InputHTMLAttributes<HTMLInputElement>)}
              />
            </>
          )}
          {features.extractZip && (
            <>
              <ActionButton
                type="button"
                variant="secondary"
                size="sm"
                leadingIcon={<Archive size={14} strokeWidth={1.5} />}
                onClick={() => zipInputRef.current?.click()}
                disabled={extractZipMutation.isPending}
              >
                Import ZIP
              </ActionButton>
              <input
                ref={zipInputRef}
                type="file"
                accept=".zip"
                className="hidden"
                onChange={(e) => {
                  const file = e.target.files?.[0]
                  if (file) setShowZipConfirm(file)
                  e.target.value = ''
                }}
              />
            </>
          )}
          {showNewFolderInput ? (
            <div className="flex items-center gap-1">
              <Field
                value={newFolderName}
                onChange={(e) => setNewFolderName(e.target.value)}
                placeholder="Folder name"
                className="h-7 w-40 text-[0.8125rem]"
                autoFocus
                onKeyDown={(e) => {
                  if (e.key === 'Enter') void handleCreateFolder()
                  if (e.key === 'Escape') {
                    setShowNewFolderInput(false)
                    setNewFolderName('')
                    setNewFolderParent(null)
                  }
                }}
              />
              <ActionButton
                type="button"
                variant="ghost"
                size="sm"
                className="h-7 w-7 p-0"
                aria-label="Confirm new folder"
                onClick={() => void handleCreateFolder()}
              >
                <Check size={14} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
              <ActionButton
                type="button"
                variant="ghost"
                size="sm"
                className="h-7 w-7 p-0"
                aria-label="Cancel new folder"
                onClick={() => {
                  setShowNewFolderInput(false)
                  setNewFolderName('')
                  setNewFolderParent(null)
                }}
              >
                <X size={14} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
            </div>
          ) : (
            <ActionButton
              type="button"
              variant="secondary"
              size="sm"
              leadingIcon={<FolderPlus size={14} strokeWidth={1.5} />}
              onClick={() => {
                setNewFolderParent(null)
                setShowNewFolderInput(true)
              }}
            >
              New Folder
            </ActionButton>
          )}
          <ActionButton
            type="button"
            variant="secondary"
            size="sm"
            leadingIcon={<FilePlus size={14} strokeWidth={1.5} />}
            onClick={() => {
              const activeSelection = selectedPath ?? (activeFocusedDir || null)
              const dir =
                activeSelection && files.find((f) => f.path === activeSelection)?.isDirectory
                  ? activeSelection
                  : activeSelection
                    ? parentDir(activeSelection)
                    : ''
              onCreateFile?.(dir)
            }}
          >
            New File
          </ActionButton>
          {features.multiSelect && (
            <ActionButton
              type="button"
              variant={isMultiSelectMode ? 'primary' : 'secondary'}
              size="sm"
              leadingIcon={<CheckSquare size={14} strokeWidth={1.5} />}
              onClick={() => {
                setIsMultiSelectMode((v) => !v)
                setSelectedPaths(new Set())
              }}
            >
              Select
            </ActionButton>
          )}
          {isMultiSelectMode && selectedPaths.size > 0 && (
            <>
              {features.downloadZip && (
                <ActionButton
                  type="button"
                  variant="secondary"
                  size="sm"
                  leadingIcon={<Download size={14} strokeWidth={1.5} />}
                  onClick={() =>
                    void adapter
                      .downloadZip([...selectedPaths])
                      .catch(() => toast.error('Download failed'))
                  }
                >
                  ZIP ({selectedPaths.size})
                </ActionButton>
              )}
              <ActionButton
                type="button"
                variant="danger-outline"
                size="sm"
                leadingIcon={<Trash2 size={14} strokeWidth={1.5} />}
                disabled={isBulkDeleting}
                onClick={() => setBulkDeleteTargets([...selectedPaths])}
              >
                Delete ({selectedPaths.size})
              </ActionButton>
            </>
          )}
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-2.5 py-1.5">
        <nav
          aria-label="File path"
          className="flex min-w-0 items-center gap-1 overflow-x-auto text-[0.75rem] text-[var(--ae-text-muted)]"
        >
          <button
            type="button"
            onClick={handleJumpToRoot}
            className={cn(
              'inline-flex shrink-0 items-center gap-1 rounded-[var(--ae-radius-xs)] px-1.5 py-0.5',
              'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
              'hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]',
              breadcrumbSegments.length === 0 &&
                !activeFocusedDir &&
                'font-medium text-[var(--ae-text-primary)]',
            )}
          >
            <Home size={13} strokeWidth={1.5} aria-hidden="true" />
            <span>Root</span>
          </button>
          {breadcrumbSegments.map((segment, index) => {
            const isLast = index === breadcrumbSegments.length - 1
            return (
              <span key={segment.path} className="inline-flex shrink-0 items-center gap-1">
                <ChevronRight
                  size={13}
                  strokeWidth={1.5}
                  className="text-[var(--ae-text-muted)]"
                  aria-hidden="true"
                />
                <button
                  type="button"
                  onClick={() => handleJumpToDir(segment.path)}
                  className={cn(
                    'rounded-[var(--ae-radius-xs)] px-1.5 py-0.5',
                    'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                    'hover:bg-[var(--ae-bg-elevated)] hover:text-[var(--ae-text-primary)]',
                    isLast && 'font-medium text-[var(--ae-text-primary)]',
                  )}
                >
                  {segment.label}
                </button>
              </span>
            )
          })}
        </nav>

        <div className="relative w-full shrink-0 sm:w-56">
          <Search
            size={14}
            strokeWidth={1.5}
            aria-hidden="true"
            className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--ae-text-muted)]"
          />
          <input
            type="text"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="Filter files"
            aria-label="Filter files"
            className="h-7 w-full rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)] pl-8 pr-7 text-[0.75rem] text-[var(--ae-text-primary)] placeholder:text-[var(--ae-text-placeholder)]"
          />
          {searchQuery && (
            <ActionButton
              type="button"
              variant="ghost"
              size="sm"
              aria-label="Clear file filter"
              className="absolute right-0.5 top-1/2 h-6 w-6 -translate-y-1/2 p-0"
              onClick={() => setSearchQuery('')}
            >
              <X size={12} strokeWidth={1.5} aria-hidden="true" />
            </ActionButton>
          )}
        </div>
      </div>

      {uploadProgress !== null && (
        <div className="space-y-1.5">
          <div className="flex items-center gap-2 text-[0.8125rem] text-[var(--ae-text-secondary)]">
            <CloudUpload size={15} strokeWidth={1.5} aria-hidden="true" />
            <span className="tabular-nums">Uploading {uploadProgress}%</span>
          </div>
          <ProgressMeter value={uploadProgress} max={100} size="sm" />
        </div>
      )}

      {lazy && searchQuery.trim().length > 0 && (
        <p className="px-1 text-[0.75rem] text-[var(--ae-text-muted)]">
          The filter covers the folders you have opened
        </p>
      )}

      <div
        data-testid="file-browser-dropzone"
        className={cn(
          'relative flex min-h-[360px] flex-1 flex-col overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]',
          isDragging &&
            features.canMutate &&
            features.upload &&
            'ring-2 ring-[var(--ae-accent)]',
        )}
        onDragEnter={(e) => {
          if (!features.canMutate || !features.upload) return
          if (e.dataTransfer?.types?.includes('application/x-file-browser')) return
          e.preventDefault()
          dragCounterRef.current++
          setIsDragging(true)
        }}
        onDragLeave={(e) => {
          if (e.dataTransfer?.types?.includes('application/x-file-browser')) return
          dragCounterRef.current = Math.max(0, dragCounterRef.current - 1)
          if (dragCounterRef.current === 0) setIsDragging(false)
        }}
        onDragOver={(e) => e.preventDefault()}
        onDrop={async (e) => {
          e.preventDefault()
          dragCounterRef.current = 0
          setIsDragging(false)
          if (!features.canMutate || !features.upload) return
          if (e.dataTransfer.types.includes('application/x-file-browser')) return
          const entries = await collectFilesFromDataTransfer(e.dataTransfer)
          if (entries.length) {
            try {
              await adapter.upload(entries, {
                selectedPath: selectedPath ?? (activeFocusedDir || null),
                existingFiles: files,
                onProgress: ({ percent }) => setUploadProgress(percent),
              })
              setUploadProgress(null)
              toast.success(`Uploaded ${entries.length} file(s)`)
              invalidate()
            } catch (err) {
              setUploadProgress(null)
              toast.error(getFileBrowserErrorMessage(err, 'Upload failed'))
            }
          }
        }}
      >
        {isDragging && features.canMutate && features.upload && (
          <div
            data-testid="file-browser-drop-overlay"
            className="pointer-events-none absolute inset-0 z-10 flex flex-col items-center justify-center gap-2 rounded-[var(--ae-radius-md)] border-2 border-dashed border-[var(--ae-accent)] bg-[var(--ae-bg-surface)]/90 backdrop-blur-[1px]"
          >
            <CloudUpload
              size={28}
              strokeWidth={1.5}
              className="text-[var(--ae-accent)]"
              aria-hidden="true"
            />
            <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
              Drop files or folders to upload
            </p>
            <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
              Uploading to {dropUploadTarget ? `/${dropUploadTarget}` : 'Root'}
            </p>
          </div>
        )}
        <div className="min-h-[360px] max-h-[65vh] flex-1 overflow-y-auto p-2">
          {renderTreeContent()}
        </div>
      </div>

      {/* Always present, so that the rows do not move between the two clicks of a double click. */}
      <div className="min-h-5 truncate px-1 text-[0.8125rem] leading-5 text-[var(--ae-text-muted)]">
        {(selectedFile || selectedNode?.isDirectory) && (
          <>
            <span className="font-mono font-medium text-[var(--ae-text-primary)]">
              {selectedPath}
            </span>
            {selectedDirInfo && (
              <span className="ml-2 tabular-nums">
                ({selectedDirInfo.files} files, {selectedDirInfo.folders} folders)
              </span>
            )}
            {selectedFile && !selectedFile.isDirectory && (
              <span className="ml-2 font-mono tabular-nums">
                {formatBytes(selectedFile.size)}
              </span>
            )}
          </>
        )}
      </div>

      <ConfirmModal
        open={!!deleteTarget}
        onOpenChange={(o) => {
          if (!o && !isSingleDeleting) setDeleteTarget(null)
        }}
        title="Delete?"
        description={
          <>
            Permanently delete <code className="font-mono">{deleteTarget}</code>? This action cannot
            be undone
          </>
        }
        confirmLabel={isSingleDeleting ? 'Deleting' : 'Delete'}
        loading={isSingleDeleting}
        onConfirm={handleConfirmSingleDelete}
      />

      <ConfirmModal
        open={bulkDeleteTargets !== null}
        onOpenChange={(o) => {
          if (!o && !isBulkDeleting) setBulkDeleteTargets(null)
        }}
        title={`Delete ${bulkDeleteTargets?.length ?? 0} item${bulkDeleteTargets?.length === 1 ? '' : 's'}?`}
        description={`Permanently delete ${bulkDeleteTargets?.length ?? 0} selected item${bulkDeleteTargets?.length === 1 ? '' : 's'}? This action cannot be undone`}
        confirmLabel={
          isBulkDeleting
            ? 'Deleting'
            : `Delete ${bulkDeleteTargets?.length ?? 0} item${bulkDeleteTargets?.length === 1 ? '' : 's'}`
        }
        loading={isBulkDeleting}
        onConfirm={handleConfirmBulkDelete}
      >
        {bulkDeleteTargets && bulkDeleteTargets.length > 0 && (
          <ul className="max-h-36 space-y-1 overflow-y-auto rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2 font-mono text-[0.75rem]">
            {bulkDeleteTargets.slice(0, 5).map((path) => (
              <li key={path} className="truncate text-[var(--ae-text-primary)]">
                {path}
              </li>
            ))}
            {bulkDeleteTargets.length > 5 && (
              <li className="font-sans text-[var(--ae-text-muted)]">
                and {bulkDeleteTargets.length - 5} more…
              </li>
            )}
          </ul>
        )}
      </ConfirmModal>

      <ConfirmModal
        open={!!showZipConfirm}
        onOpenChange={(o) => {
          if (!o) {
            setShowZipConfirm(null)
            setZipClearExisting(false)
          }
        }}
        title="Import ZIP?"
        description={
          <>
            Extract <code className="font-mono">{showZipConfirm?.name}</code> into the current
            folder. Enabling replace clears the target folder before extracting
          </>
        }
        confirmLabel="Extract"
        destructive={false}
        onConfirm={() => {
          if (!showZipConfirm) return
          extractZipMutation.mutate({
            file: showZipConfirm,
            clearExisting: zipClearExisting,
          })
          setShowZipConfirm(null)
          setZipClearExisting(false)
        }}
      >
        <CheckboxControl
          id="zip-clear-existing"
          label="Replace existing files in the target folder"
          checked={zipClearExisting}
          onCheckedChange={(v) => setZipClearExisting(v === true)}
        />
      </ConfirmModal>

      <PromptDialog
        open={!!renamePrompt}
        onOpenChange={(o) => !o && setRenamePrompt(null)}
        title="Rename"
        description="Enter a new name"
        label="Name"
        defaultValue={renamePrompt?.name ?? ''}
        confirmLabel="Rename"
        onConfirm={async (value) => {
          if (!renamePrompt) return false
          const dest = renamePath(renamePrompt.path, value)
          const ok = await runMutate(
            () => moveEntry(renamePrompt.path, dest),
            'Renamed',
            'Rename failed',
          )
          if (ok) setRenamePrompt(null)
          return ok
        }}
      />

      <PromptDialog
        open={!!copyPrompt}
        onOpenChange={(o) => !o && setCopyPrompt(null)}
        title="Copy"
        description="Enter destination file or folder name in the same directory"
        label="Name"
        defaultValue={copyPrompt?.name ?? ''}
        confirmLabel="Copy"
        onConfirm={async (value) => {
          if (!copyPrompt) return false
          const dest = joinPath(parentDir(copyPrompt.path), value.trim())
          const ok = await runMutate(
            () => adapter.copy(copyPrompt.path, dest),
            'Copied',
            'Copy failed',
          )
          if (ok) setCopyPrompt(null)
          return ok
        }}
      />
    </div>
  )
}
