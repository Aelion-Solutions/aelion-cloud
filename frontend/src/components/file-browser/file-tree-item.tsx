'use client'

import { cn } from '@/lib/utils'
import { Checkbox } from '@/components/ui/checkbox'
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
  ContextMenuTrigger,
} from '@/components/ui/context-menu'
import { isFileEditable } from '@aelion/shared'
import {
  Folder,
  FolderOpen,
  ChevronRight,
  ChevronDown,
  Trash2,
  Download,
  Pencil,
  Play,
  FolderInput,
  ArrowRight,
  FilePlus,
  FolderPlus,
  Upload,
  Archive,
  Copy,
  TextCursorInput,
} from 'lucide-react'
import { FileTreeNode, formatBytes, getFileIconClass } from './utils'
import type { FileBrowserFeatures } from './types'

export interface FileTreeItemProps {
  node: FileTreeNode
  level?: number
  selectedPath: string | null
  expandedPaths: Set<string>
  entryPointJar?: string | null
  directories: string[]
  draggedPath: string | null
  dropTargetPath: string | null
  isMultiSelectMode?: boolean
  selectedPaths?: Set<string>
  features: FileBrowserFeatures
  onSelect: (path: string) => void
  onToggleExpand: (path: string) => void
  onDelete: (path: string) => void
  onDownload: (path: string) => void
  onDownloadZip?: (path: string) => void
  onEdit?: (path: string, fileName: string) => void
  onSetEntryPoint?: (path: string) => void
  onMove?: (sourcePath: string, targetDir: string) => void
  onCopy?: (sourcePath: string) => void
  onRename?: (path: string, name: string) => void
  onNewFile?: (dirPath: string) => void
  onNewFolder?: (dirPath: string) => void
  onUploadHere?: (dirPath: string) => void
  onDragStart?: (path: string) => void
  onDragEnd?: () => void
  onDropTarget?: (targetPath: string | null) => void
  onToggleMultiSelect?: (path: string) => void
}

export function FileTreeItem({
  node,
  level = 0,
  selectedPath,
  expandedPaths,
  entryPointJar,
  directories,
  draggedPath,
  dropTargetPath,
  isMultiSelectMode,
  selectedPaths,
  features,
  onSelect,
  onToggleExpand,
  onDelete,
  onDownload,
  onDownloadZip,
  onEdit,
  onSetEntryPoint,
  onMove,
  onCopy,
  onRename,
  onNewFile,
  onNewFolder,
  onUploadHere,
  onDragStart,
  onDragEnd,
  onDropTarget,
  onToggleMultiSelect,
}: FileTreeItemProps) {
  const isExpanded = expandedPaths.has(node.path)
  const isSelected = selectedPath === node.path
  const isMultiSelected = selectedPaths?.has(node.path) || false
  const isJarFile = !node.isDirectory && node.name.toLowerCase().endsWith('.jar')
  const isEntryPoint = entryPointJar === node.path
  const isEditable = !node.isDirectory && isFileEditable(node.name)
  const canMutate = features.canMutate

  const isDragging = draggedPath === node.path
  const isDropTarget = dropTargetPath === node.path && node.isDirectory
  const isValidDropTarget =
    node.isDirectory && draggedPath && draggedPath !== node.path && !node.path.startsWith(draggedPath + '/')

  const moveTargets = directories.filter(
    (dir) =>
      dir !== node.path &&
      !dir.startsWith(node.path + '/') &&
      dir !== (node.path.includes('/') ? node.path.substring(0, node.path.lastIndexOf('/')) : ''),
  )

  const handleDragStart = (e: React.DragEvent) => {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', node.path)
    e.dataTransfer.setData('application/x-file-browser', node.path)
    onDragStart?.(node.path)
  }

  const handleDrop = (e: React.DragEvent) => {
    const types = e.dataTransfer.types
    if (!types.includes('application/x-file-browser') && !types.includes('application/x-template-file')) return
    if (!isValidDropTarget) return
    e.preventDefault()
    e.stopPropagation()
    const sourcePath =
      e.dataTransfer.getData('application/x-file-browser') ||
      e.dataTransfer.getData('application/x-template-file')
    if (sourcePath && onMove) onMove(sourcePath, node.path)
    onDragEnd?.()
  }

  const { icon: FileIcon, colorClass } = getFileIconClass(node.name)

  return (
    <div>
      <ContextMenu>
        <ContextMenuTrigger>
          <div
            role="button"
            tabIndex={0}
            draggable={!isMultiSelectMode && canMutate}
            onDragStart={handleDragStart}
            onDragEnd={() => onDragEnd?.()}
            onDragOver={(e) => {
              if (!isValidDropTarget) return
              e.preventDefault()
              e.dataTransfer.dropEffect = 'move'
              onDropTarget?.(node.path)
            }}
            onDrop={handleDrop}
            className={cn(
              'flex items-center gap-1 py-1 px-2 rounded cursor-pointer hover:bg-muted/70',
              isSelected && !isMultiSelectMode && 'bg-secondary text-secondary-foreground font-medium',
              isMultiSelected && 'bg-primary/20',
              isEntryPoint && 'bg-success/10 hover:bg-success/20',
              isDragging && 'opacity-50',
              isDropTarget && 'bg-primary/20 ring-2 ring-primary ring-inset',
            )}
            style={{ paddingLeft: `${level * 16 + 8}px` }}
            onClick={(e) => {
              if (isMultiSelectMode && !node.isDirectory) {
                e.stopPropagation()
                onToggleMultiSelect?.(node.path)
              } else {
                onSelect(node.path)
                if (node.isDirectory) onToggleExpand(node.path)
              }
            }}
            onKeyDown={(e) => {
              if (e.target !== e.currentTarget || (e.key !== 'Enter' && e.key !== ' ')) return
              e.preventDefault()
              if (isMultiSelectMode && !node.isDirectory) {
                onToggleMultiSelect?.(node.path)
              } else {
                onSelect(node.path)
                if (node.isDirectory) onToggleExpand(node.path)
              }
            }}
            onDoubleClick={() => {
              if (!isMultiSelectMode && isEditable && onEdit) onEdit(node.path, node.name)
            }}
          >
            {isMultiSelectMode && !node.isDirectory && (
              <Checkbox
                checked={isMultiSelected}
                onCheckedChange={() => onToggleMultiSelect?.(node.path)}
                onClick={(e) => e.stopPropagation()}
                className="mr-1"
              />
            )}
            {node.isDirectory ? (
              <>
                {isExpanded ? (
                  <ChevronDown className="h-4 w-4 text-muted-foreground shrink-0" />
                ) : (
                  <ChevronRight className="h-4 w-4 text-muted-foreground shrink-0" />
                )}
                {isExpanded ? (
                  <FolderOpen className="h-4 w-4 text-warning shrink-0" />
                ) : (
                  <Folder className="h-4 w-4 text-warning shrink-0" />
                )}
              </>
            ) : (
              <>
                {!isMultiSelectMode && <span className="w-4" />}
                <FileIcon className={cn('h-4 w-4 shrink-0', colorClass)} />
              </>
            )}
            <span className="truncate text-sm">{node.name}</span>
            {isEntryPoint && (
              <span className="ml-1 rounded bg-success/20 px-1.5 py-0.5 text-[10px] font-medium text-success">
                Entry Point
              </span>
            )}
            {node.isDirectory && node.dirSize !== undefined && node.dirSize > 0 && (
              <span className="ml-auto text-xs text-muted-foreground shrink-0">{formatBytes(node.dirSize)}</span>
            )}
            {node.file && (
              <span className="ml-auto text-xs text-muted-foreground shrink-0">{formatBytes(node.file.size)}</span>
            )}
          </div>
        </ContextMenuTrigger>
        <ContextMenuContent>
          {node.isDirectory && canMutate && (
            <>
              {onNewFolder && (
                <ContextMenuItem onClick={() => onNewFolder(node.path)}>
                  <FolderPlus className="h-4 w-4 mr-2" />
                  New Folder Here
                </ContextMenuItem>
              )}
              {onNewFile && (
                <ContextMenuItem onClick={() => onNewFile(node.path)}>
                  <FilePlus className="h-4 w-4 mr-2" />
                  New File Here
                </ContextMenuItem>
              )}
              {features.upload && onUploadHere && (
                <ContextMenuItem onClick={() => onUploadHere(node.path)}>
                  <Upload className="h-4 w-4 mr-2" />
                  Upload Here
                </ContextMenuItem>
              )}
              {features.downloadZip && onDownloadZip && (
                <ContextMenuItem onClick={() => onDownloadZip(node.path)}>
                  <Archive className="h-4 w-4 mr-2" />
                  Download as ZIP
                </ContextMenuItem>
              )}
              <ContextMenuSeparator />
            </>
          )}
          {!node.isDirectory && features.download && (
            <ContextMenuItem onClick={() => onDownload(node.path)}>
              <Download className="h-4 w-4 mr-2" />
              Download
            </ContextMenuItem>
          )}
          {isEditable && onEdit && (
            <ContextMenuItem onClick={() => onEdit(node.path, node.name)}>
              <Pencil className="h-4 w-4 mr-2" />
              Edit
            </ContextMenuItem>
          )}
          {features.rename && canMutate && onRename && (
            <ContextMenuItem onClick={() => onRename(node.path, node.name)}>
              <TextCursorInput className="h-4 w-4 mr-2" />
              Rename
            </ContextMenuItem>
          )}
          {features.copy && canMutate && onCopy && (
            <ContextMenuItem onClick={() => onCopy(node.path)}>
              <Copy className="h-4 w-4 mr-2" />
              Copy
            </ContextMenuItem>
          )}
          {features.entryPoint && isJarFile && onSetEntryPoint && (
            <>
              <ContextMenuSeparator />
              <ContextMenuItem onClick={() => onSetEntryPoint(node.path)} disabled={isEntryPoint}>
                <Play className="h-4 w-4 mr-2" />
                {isEntryPoint ? 'Current Entry Point' : 'Set as Entry Point'}
              </ContextMenuItem>
            </>
          )}
          {canMutate && onMove && (moveTargets.length > 0 || level > 0) && (
            <>
              <ContextMenuSeparator />
              <ContextMenuSub>
                <ContextMenuSubTrigger>
                  <FolderInput className="h-4 w-4 mr-2" />
                  Move to...
                </ContextMenuSubTrigger>
                <ContextMenuSubContent className="max-h-64 overflow-y-auto">
                  {level > 0 && (
                    <ContextMenuItem onClick={() => onMove(node.path, '')}>
                      <ArrowRight className="h-4 w-4 mr-2" />
                      Root
                    </ContextMenuItem>
                  )}
                  {moveTargets.map((dir) => (
                    <ContextMenuItem key={dir} onClick={() => onMove(node.path, dir)}>
                      <Folder className="h-4 w-4 mr-2 text-warning" />
                      {dir}
                    </ContextMenuItem>
                  ))}
                </ContextMenuSubContent>
              </ContextMenuSub>
            </>
          )}
          {canMutate && (
            <>
              <ContextMenuSeparator />
              <ContextMenuItem className="text-destructive" onClick={() => onDelete(node.path)}>
                <Trash2 className="h-4 w-4 mr-2" />
                Delete
              </ContextMenuItem>
            </>
          )}
        </ContextMenuContent>
      </ContextMenu>
      {node.isDirectory && isExpanded && node.children && (
        <div>
          {node.children.map((child) => (
            <FileTreeItem
              key={child.path}
              node={child}
              level={level + 1}
              selectedPath={selectedPath}
              expandedPaths={expandedPaths}
              entryPointJar={entryPointJar}
              directories={directories}
              draggedPath={draggedPath}
              dropTargetPath={dropTargetPath}
              isMultiSelectMode={isMultiSelectMode}
              selectedPaths={selectedPaths}
              features={features}
              onSelect={onSelect}
              onToggleExpand={onToggleExpand}
              onDelete={onDelete}
              onDownload={onDownload}
              onDownloadZip={onDownloadZip}
              onEdit={onEdit}
              onSetEntryPoint={onSetEntryPoint}
              onMove={onMove}
              onCopy={onCopy}
              onRename={onRename}
              onNewFile={onNewFile}
              onNewFolder={onNewFolder}
              onUploadHere={onUploadHere}
              onDragStart={onDragStart}
              onDragEnd={onDragEnd}
              onDropTarget={onDropTarget}
              onToggleMultiSelect={onToggleMultiSelect}
            />
          ))}
        </div>
      )}
    </div>
  )
}
