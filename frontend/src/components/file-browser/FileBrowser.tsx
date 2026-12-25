'use client'

import { useCallback, useMemo, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Progress } from '@/components/ui/progress'
import { ScrollArea } from '@/components/ui/scroll-area'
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
import { PromptDialog } from '@/components/dialogs/prompt-dialog'
import { FileTreeItem } from './file-tree-item'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { getFileBrowserErrorMessage } from './errors'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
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

  const { data, isLoading, isError, error, refetch } = useQuery({
    queryKey,
    queryFn: () => adapter.list(),
    staleTime: 0,
    refetchOnMount: 'always',
  })

  const files = useMemo(() => data?.files ?? [], [data?.files])
  const fileTree = useMemo(() => buildFileTree(files), [files])
  const directories = useMemo(
    () => files.filter((f) => f.isDirectory).map((f) => f.path).sort((a, b) => a.localeCompare(b)),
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

  const handleJumpToDir = useCallback((dirPath: string) => {
    setFocusedDir(dirPath)
    setSelectedPath(dirPath)
    setExpandedPaths((prev) => {
      const next = new Set(prev)
      for (const ancestor of buildAncestors(dirPath)) {
        next.add(ancestor)
      }
      return next
    })
  }, [])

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
    const ok = await runMutate(() => adapter.mkdir(folderPath), 'Folder created', 'Failed to create folder')
    if (ok) {
      setShowNewFolderInput(false)
      setNewFolderName('')
      setNewFolderParent(null)
      setExpandedPaths((prev) => new Set(prev).add(parentDir(folderPath) || folderPath))
    }
  }, [adapter, files, newFolderName, newFolderParent, selectedPath, activeFocusedDir, runMutate])

  const handleMove = useCallback(
    async (sourcePath: string, targetDir: string) => {
      const name = sourcePath.includes('/') ? sourcePath.slice(sourcePath.lastIndexOf('/') + 1) : sourcePath
      const destPath = joinPath(targetDir, name)
      await runMutate(() => adapter.move(sourcePath, destPath), 'Moved', 'Failed to move')
    },
    [adapter, runMutate],
  )

  const handleConfirmSingleDelete = useCallback(async () => {
    if (!deleteTarget || isSingleDeleting) return
    setIsSingleDeleting(true)
    try {
      const ok = await runMutate(() => adapter.delete(deleteTarget), 'Deleted', 'Delete failed')
      if (ok && selectedPath === deleteTarget) {
        setSelectedPath(null)
      }
      if (ok && focusedDir === deleteTarget) {
        setFocusedDir('')
      }
      setDeleteTarget(null)
    } finally {
      setIsSingleDeleting(false)
    }
  }, [adapter, deleteTarget, focusedDir, isSingleDeleting, runMutate, selectedPath])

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
        const deletedSet = new Set(deleted)
        setSelectedPaths((prev) => {
          const next = new Set(prev)
          for (const p of deletedSet) next.delete(p)
          return next
        })
        if (selectedPath && deletedSet.has(selectedPath)) {
          setSelectedPath(null)
        }
        invalidate()
      }

      notifyBulkDeleteOutcome(deleted, failed)
    } finally {
      setIsBulkDeleting(false)
      setBulkDeleteTargets(null)
    }
  }, [adapter, bulkDeleteTargets, invalidate, isBulkDeleting, selectedPath])

  const selectedNode = selectedPath ? findNodeByPath(fileTree, selectedPath) : null
  const selectedFile = selectedPath ? files.find((f) => f.path === selectedPath) : null
  const selectedDirInfo = selectedNode?.isDirectory ? countChildren(selectedNode) : null
  const dropUploadTarget = resolveUploadTargetPath(
    selectedPath ?? (activeFocusedDir || null),
    files,
  )

  const renderTreeContent = () => {
    if (isLoading) {
      return <div className="p-8 text-center text-muted-foreground">Loading…</div>
    }
    if (isError) {
      return (
        <div className="p-8 text-center space-y-3">
          <p className="text-sm text-destructive">
            {getFileBrowserErrorMessage(error, 'Failed to load files')}
          </p>
          <Button type="button" variant="outline" size="sm" onClick={() => void refetch()}>
            Retry
          </Button>
        </div>
      )
    }
    if (files.length === 0) {
      return <div className="p-8 text-center text-muted-foreground">No files yet</div>
    }
    if (searchQuery.trim().length > 0 && visibleTree.length === 0) {
      return (
        <div className="p-8 text-center space-y-2">
          <p className="text-sm text-muted-foreground">
            No files match &ldquo;{searchQuery.trim()}&rdquo;
          </p>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setSearchQuery('')}
          >
            Clear filter
          </Button>
        </div>
      )
    }
    if (visibleTree.length === 0) {
      return (
        <div className="p-8 text-center space-y-2">
          <p className="text-sm text-muted-foreground">This folder is empty</p>
          {activeFocusedDir && (
            <Button type="button" variant="outline" size="sm" onClick={handleJumpToRoot}>
              Back to Root
            </Button>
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
        onSelect={setSelectedPath}
        onToggleExpand={(path) => {
          setExpandedPaths((prev) => {
            const next = new Set(prev)
            if (next.has(path)) next.delete(path)
            else next.add(path)
            return next
          })
        }}
        onDelete={setDeleteTarget}
        onDownload={(path) => void adapter.download(path).catch(() => toast.error('Download failed'))}
        onDownloadZip={(path) => void adapter.downloadZip([path]).catch(() => toast.error('ZIP download failed'))}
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
    <div className={cn('flex flex-col gap-3 min-h-0 flex-1', className)}>
      <div className="flex items-center gap-6 py-3 px-4 bg-muted/50 rounded-lg text-sm flex-wrap">
        <div className="flex items-center gap-2">
          <Files className="h-4 w-4 text-muted-foreground" />
          <span className="text-muted-foreground">Files:</span>
          <span className="font-medium">{data?.fileCount ?? files.filter((f) => !f.isDirectory).length}</span>
        </div>
        <div className="flex items-center gap-2">
          <HardDrive className="h-4 w-4 text-muted-foreground" />
          <span className="text-muted-foreground">Size:</span>
          <span className="font-medium">{formatBytes(data?.totalSize ?? 0)}</span>
        </div>
        {updatedAtLabel && (
          <div className="flex items-center gap-2 text-muted-foreground">{updatedAtLabel}</div>
        )}
        <div className="ml-auto flex items-center gap-2">
          {headerExtra}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-label="Refresh files"
            onClick={() => void refetch()}
            disabled={isLoading}
          >
            <RefreshCw className={cn('h-4 w-4', isLoading && 'animate-spin')} />
          </Button>
        </div>
      </div>

      {features.canMutate && (
        <div className="flex items-center gap-2 flex-wrap">
          {features.upload && (
            <>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => fileInputRef.current?.click()}
                disabled={uploadMutation.isPending || extractZipMutation.isPending}
              >
                <Upload className="h-4 w-4 mr-2" />
                Upload Files
              </Button>
              <input
                ref={fileInputRef}
                type="file"
                multiple
                className="hidden"
                onChange={(e) => {
                  if (e.target.files?.length) uploadMutation.mutate(e.target.files)
                  e.target.value = ''
                }}
              />
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => folderInputRef.current?.click()}
                disabled={uploadMutation.isPending}
              >
                <Folder className="h-4 w-4 mr-2" />
                Upload Folder
              </Button>
              <input
                ref={folderInputRef}
                type="file"
                multiple
                className="hidden"
                onChange={(e) => {
                  if (e.target.files?.length) uploadMutation.mutate(e.target.files)
                  e.target.value = ''
                }}
                {...({ webkitdirectory: '', directory: '' } as React.InputHTMLAttributes<HTMLInputElement>)}
              />
            </>
          )}
          {features.extractZip && (
            <>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => zipInputRef.current?.click()}
                disabled={extractZipMutation.isPending}
              >
                <Archive className="h-4 w-4 mr-2" />
                Import ZIP
              </Button>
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
              <Input
                value={newFolderName}
                onChange={(e) => setNewFolderName(e.target.value)}
                placeholder="Folder name"
                className="h-8 w-40"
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
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-8 w-8"
                aria-label="Confirm new folder"
                onClick={() => void handleCreateFolder()}
              >
                <Check className="h-4 w-4" />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-8 w-8"
                aria-label="Cancel new folder"
                onClick={() => {
                  setShowNewFolderInput(false)
                  setNewFolderName('')
                  setNewFolderParent(null)
                }}
              >
                <X className="h-4 w-4" />
              </Button>
            </div>
          ) : (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => {
                setNewFolderParent(null)
                setShowNewFolderInput(true)
              }}
            >
              <FolderPlus className="h-4 w-4 mr-2" />
              New Folder
            </Button>
          )}
          <Button
            type="button"
            variant="outline"
            size="sm"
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
            <FilePlus className="h-4 w-4 mr-2" />
            New File
          </Button>
          {features.multiSelect && (
            <Button
              type="button"
              variant={isMultiSelectMode ? 'secondary' : 'outline'}
              size="sm"
              onClick={() => {
                setIsMultiSelectMode((v) => !v)
                setSelectedPaths(new Set())
              }}
            >
              <CheckSquare className="h-4 w-4 mr-2" />
              Select
            </Button>
          )}
          {isMultiSelectMode && selectedPaths.size > 0 && (
            <>
              {features.downloadZip && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => void adapter.downloadZip([...selectedPaths]).catch(() => toast.error('Download failed'))}
                >
                  <Download className="h-4 w-4 mr-2" />
                  ZIP ({selectedPaths.size})
                </Button>
              )}
              <Button
                type="button"
                variant="destructive"
                size="sm"
                disabled={isBulkDeleting}
                onClick={() => setBulkDeleteTargets([...selectedPaths])}
              >
                <Trash2 className="h-4 w-4 mr-2" />
                Delete ({selectedPaths.size})
              </Button>
            </>
          )}
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border/60 bg-muted/20 px-2.5 py-1.5">
        <nav
          aria-label="File path"
          className="flex items-center gap-1 text-xs text-muted-foreground overflow-x-auto min-w-0"
        >
          <button
            type="button"
            onClick={handleJumpToRoot}
            className={cn(
              'inline-flex items-center gap-1 rounded px-1.5 py-0.5 transition-colors hover:bg-accent hover:text-foreground shrink-0',
              breadcrumbSegments.length === 0 && !activeFocusedDir && 'font-medium text-foreground',
            )}
          >
            <Home className="h-3.5 w-3.5" />
            <span>Root</span>
          </button>
          {breadcrumbSegments.map((segment, index) => {
            const isLast = index === breadcrumbSegments.length - 1
            return (
              <span key={segment.path} className="inline-flex items-center gap-1 shrink-0">
                <ChevronRight className="h-3.5 w-3.5 text-muted-foreground/70" />
                <button
                  type="button"
                  onClick={() => handleJumpToDir(segment.path)}
                  className={cn(
                    'rounded px-1.5 py-0.5 transition-colors hover:bg-accent hover:text-foreground',
                    isLast && 'font-medium text-foreground',
                  )}
                >
                  {segment.label}
                </button>
              </span>
            )
          })}
        </nav>

        <div className="relative w-full sm:w-56 shrink-0">
          <Search className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted-foreground" />
          <Input
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="Filter files…"
            aria-label="Filter files"
            className="h-7 pl-8 pr-7 text-xs"
          />
          {searchQuery && (
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label="Clear file filter"
              className="absolute right-0.5 top-1/2 -translate-y-1/2 h-6 w-6"
              onClick={() => setSearchQuery('')}
            >
              <X className="h-3 w-3" />
            </Button>
          )}
        </div>
      </div>

      {uploadProgress !== null && (
        <div className="space-y-1">
          <div className="flex items-center gap-2 text-sm text-muted-foreground">
            <CloudUpload className="h-4 w-4" />
            Uploading… {uploadProgress}%
          </div>
          <Progress value={uploadProgress} />
        </div>
      )}

      <div
        data-testid="file-browser-dropzone"
        className={cn(
          'flex-1 min-h-[360px] flex flex-col border rounded-lg relative overflow-hidden',
          isDragging && features.canMutate && features.upload && 'ring-2 ring-primary',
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
            className="pointer-events-none absolute inset-0 z-10 flex flex-col items-center justify-center gap-2 rounded-lg border-2 border-dashed border-primary bg-background/85 backdrop-blur-[1px]"
          >
            <CloudUpload className="h-8 w-8 text-primary" />
            <p className="text-sm font-medium">Drop files or folders to upload</p>
            <p className="text-xs text-muted-foreground">
              Uploading to {dropUploadTarget ? `/${dropUploadTarget}` : 'Root'}
            </p>
          </div>
        )}
        <ScrollArea className="flex-1 min-h-[360px] max-h-[65vh] p-2">
          {renderTreeContent()}
        </ScrollArea>
      </div>

      {(selectedFile || selectedNode?.isDirectory) && (
        <div className="text-sm text-muted-foreground px-1">
          <span className="font-medium text-foreground">{selectedPath}</span>
          {selectedDirInfo && (
            <span className="ml-2">
              ({selectedDirInfo.files} files, {selectedDirInfo.folders} folders)
            </span>
          )}
          {selectedFile && !selectedFile.isDirectory && (
            <span className="ml-2">{formatBytes(selectedFile.size)}</span>
          )}
        </div>
      )}

      <AlertDialog
        open={!!deleteTarget}
        onOpenChange={(o) => {
          if (!o && !isSingleDeleting) setDeleteTarget(null)
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete?</AlertDialogTitle>
            <AlertDialogDescription>
              Permanently delete <code>{deleteTarget}</code>? This action cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={isSingleDeleting}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              disabled={isSingleDeleting}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={(e) => {
                e.preventDefault()
                void handleConfirmSingleDelete()
              }}
            >
              {isSingleDeleting ? 'Deleting…' : 'Delete'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog
        open={bulkDeleteTargets !== null}
        onOpenChange={(o) => {
          if (!o && !isBulkDeleting) setBulkDeleteTargets(null)
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              Delete {bulkDeleteTargets?.length ?? 0} item{bulkDeleteTargets?.length === 1 ? '' : 's'}?
            </AlertDialogTitle>
            <AlertDialogDescription>
              Permanently delete {bulkDeleteTargets?.length ?? 0} selected item
              {bulkDeleteTargets?.length === 1 ? '' : 's'}? This action cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          {bulkDeleteTargets && bulkDeleteTargets.length > 0 && (
            <ul className="max-h-36 overflow-y-auto rounded-md border bg-muted/40 px-3 py-2 text-xs font-mono space-y-1">
              {bulkDeleteTargets.slice(0, 5).map((path) => (
                <li key={path} className="truncate">
                  {path}
                </li>
              ))}
              {bulkDeleteTargets.length > 5 && (
                <li className="text-muted-foreground font-sans">
                  and {bulkDeleteTargets.length - 5} more…
                </li>
              )}
            </ul>
          )}
          <AlertDialogFooter>
            <AlertDialogCancel disabled={isBulkDeleting}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              disabled={isBulkDeleting}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={(e) => {
                e.preventDefault()
                void handleConfirmBulkDelete()
              }}
            >
              {isBulkDeleting
                ? 'Deleting…'
                : `Delete ${bulkDeleteTargets?.length ?? 0} item${bulkDeleteTargets?.length === 1 ? '' : 's'}`}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog
        open={!!showZipConfirm}
        onOpenChange={(o) => {
          if (!o) {
            setShowZipConfirm(null)
            setZipClearExisting(false)
          }
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Import ZIP?</AlertDialogTitle>
            <AlertDialogDescription>
              Extract <code>{showZipConfirm?.name}</code> into the current folder. Enabling replace
              clears the target folder before extracting - use carefully on worlds or configs.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <div className="flex items-start gap-2 px-1">
            <Checkbox
              id="zip-clear-existing"
              checked={zipClearExisting}
              onCheckedChange={(v) => setZipClearExisting(v === true)}
            />
            <Label htmlFor="zip-clear-existing" className="text-sm font-normal leading-snug">
              Replace existing files in the target folder
            </Label>
          </div>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                if (!showZipConfirm) return
                extractZipMutation.mutate({
                  file: showZipConfirm,
                  clearExisting: zipClearExisting,
                })
                setShowZipConfirm(null)
                setZipClearExisting(false)
              }}
            >
              Extract
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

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
          const ok = await runMutate(() => adapter.move(renamePrompt.path, dest), 'Renamed', 'Rename failed')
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
          const ok = await runMutate(() => adapter.copy(copyPrompt.path, dest), 'Copied', 'Copy failed')
          if (ok) setCopyPrompt(null)
          return ok
        }}
      />
    </div>
  )
}
