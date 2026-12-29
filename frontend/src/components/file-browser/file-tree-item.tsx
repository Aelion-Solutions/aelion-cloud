'use client'

import * as ContextMenuPrimitive from '@radix-ui/react-context-menu'
import { ActionButton, CheckboxControl, Tag } from '@/ui'
import { cn } from '@/lib/utils'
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
import type { DirectoryStatus } from './use-file-listing'

const MENU_CONTENT_CLASS =
  'z-50 min-w-[11rem] overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-1 text-[var(--ae-text-primary)] shadow-md'

const MENU_ITEM_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] outline-none ' +
  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] ' +
  'data-[highlighted]:bg-[var(--ae-bg-elevated)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

const MENU_SEPARATOR_CLASS = 'my-1 h-px bg-[var(--ae-border-subtle)]'

/** Stands in for the children of an open folder that has none to show. */
export function DirectoryNote({
  status,
  level = 0,
  onRetry,
}: {
  status: DirectoryStatus | undefined
  level?: number
  onRetry: () => void
}) {
  return (
    <div
      className="flex items-center gap-2 px-2 py-1.5 text-[0.8125rem] text-[var(--ae-text-muted)]"
      style={{ paddingLeft: `${level * 16 + 28}px` }}
    >
      {status === 'error' ? (
        <>
          <span className="text-[var(--ae-status-fault)]">Failed to load this folder</span>
          <ActionButton type="button" variant="outline" size="sm" onClick={onRetry}>
            Retry
          </ActionButton>
        </>
      ) : status === 'loaded' ? (
        'This folder is empty'
      ) : (
        'Loading files'
      )}
    </div>
  )
}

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
  /** Load state of opened folders. Only set when folders are loaded on demand. */
  directoryStatus?: ReadonlyMap<string, DirectoryStatus>
  onRetryDirectory?: (path: string) => void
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
  directoryStatus,
  onRetryDirectory,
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
    node.isDirectory &&
    draggedPath &&
    draggedPath !== node.path &&
    !node.path.startsWith(draggedPath + '/')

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
    if (
      !types.includes('application/x-file-browser') &&
      !types.includes('application/x-template-file')
    ) {
      return
    }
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
      <ContextMenuPrimitive.Root>
        <ContextMenuPrimitive.Trigger asChild>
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
              'flex cursor-pointer items-center gap-1.5 rounded-[var(--ae-radius-sm)] px-2 py-1.5 text-[0.8125rem] text-[var(--ae-text-primary)]',
              'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
              'hover:bg-[var(--ae-bg-hover)]',
              isSelected && !isMultiSelectMode && 'bg-[var(--ae-bg-elevated)] font-medium',
              isMultiSelected && 'bg-[var(--ae-accent-soft)]',
              isEntryPoint && 'bg-[var(--ae-status-live-soft)]',
              isDragging && 'opacity-50',
              isDropTarget && 'bg-[var(--ae-accent-soft)] ring-2 ring-[var(--ae-accent)] ring-inset',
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
              <CheckboxControl
                checked={isMultiSelected}
                onCheckedChange={() => onToggleMultiSelect?.(node.path)}
                onClick={(e) => e.stopPropagation()}
                className="mr-1"
              />
            )}
            {node.isDirectory ? (
              <>
                {isExpanded ? (
                  <ChevronDown
                    size={14}
                    strokeWidth={1.5}
                    className="shrink-0 text-[var(--ae-text-muted)]"
                    aria-hidden="true"
                  />
                ) : (
                  <ChevronRight
                    size={14}
                    strokeWidth={1.5}
                    className="shrink-0 text-[var(--ae-text-muted)]"
                    aria-hidden="true"
                  />
                )}
                {isExpanded ? (
                  <FolderOpen
                    size={16}
                    strokeWidth={1.5}
                    className="shrink-0 text-[var(--ae-status-warn)]"
                    aria-hidden="true"
                  />
                ) : (
                  <Folder
                    size={16}
                    strokeWidth={1.5}
                    className="shrink-0 text-[var(--ae-status-warn)]"
                    aria-hidden="true"
                  />
                )}
              </>
            ) : (
              <>
                {!isMultiSelectMode && <span className="w-3.5 shrink-0" />}
                <FileIcon
                  size={16}
                  strokeWidth={1.5}
                  className={cn('shrink-0', colorClass)}
                  aria-hidden="true"
                />
              </>
            )}
            <span className="truncate">{node.name}</span>
            {isEntryPoint && (
              <Tag tone="live" className="ml-1">
                Entry Point
              </Tag>
            )}
            {node.isDirectory && node.dirSize !== undefined && node.dirSize > 0 && (
              <span className="ml-auto shrink-0 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                {formatBytes(node.dirSize)}
              </span>
            )}
            {node.file && (
              <span className="ml-auto shrink-0 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                {formatBytes(node.file.size)}
              </span>
            )}
          </div>
        </ContextMenuPrimitive.Trigger>

        <ContextMenuPrimitive.Portal>
          <ContextMenuPrimitive.Content className={MENU_CONTENT_CLASS}>
            {node.isDirectory && canMutate && (
              <>
                {onNewFolder && (
                  <ContextMenuPrimitive.Item
                    className={MENU_ITEM_CLASS}
                    onSelect={() => onNewFolder(node.path)}
                  >
                    <FolderPlus size={14} strokeWidth={1.5} aria-hidden="true" />
                    New Folder Here
                  </ContextMenuPrimitive.Item>
                )}
                {onNewFile && (
                  <ContextMenuPrimitive.Item
                    className={MENU_ITEM_CLASS}
                    onSelect={() => onNewFile(node.path)}
                  >
                    <FilePlus size={14} strokeWidth={1.5} aria-hidden="true" />
                    New File Here
                  </ContextMenuPrimitive.Item>
                )}
                {features.upload && onUploadHere && (
                  <ContextMenuPrimitive.Item
                    className={MENU_ITEM_CLASS}
                    onSelect={() => onUploadHere(node.path)}
                  >
                    <Upload size={14} strokeWidth={1.5} aria-hidden="true" />
                    Upload Here
                  </ContextMenuPrimitive.Item>
                )}
                {features.downloadZip && onDownloadZip && (
                  <ContextMenuPrimitive.Item
                    className={MENU_ITEM_CLASS}
                    onSelect={() => onDownloadZip(node.path)}
                  >
                    <Archive size={14} strokeWidth={1.5} aria-hidden="true" />
                    Download as ZIP
                  </ContextMenuPrimitive.Item>
                )}
                <ContextMenuPrimitive.Separator className={MENU_SEPARATOR_CLASS} />
              </>
            )}
            {!node.isDirectory && features.download && (
              <ContextMenuPrimitive.Item
                className={MENU_ITEM_CLASS}
                onSelect={() => onDownload(node.path)}
              >
                <Download size={14} strokeWidth={1.5} aria-hidden="true" />
                Download
              </ContextMenuPrimitive.Item>
            )}
            {isEditable && onEdit && (
              <ContextMenuPrimitive.Item
                className={MENU_ITEM_CLASS}
                onSelect={() => onEdit(node.path, node.name)}
              >
                <Pencil size={14} strokeWidth={1.5} aria-hidden="true" />
                Edit
              </ContextMenuPrimitive.Item>
            )}
            {features.rename && canMutate && onRename && (
              <ContextMenuPrimitive.Item
                className={MENU_ITEM_CLASS}
                onSelect={() => onRename(node.path, node.name)}
              >
                <TextCursorInput size={14} strokeWidth={1.5} aria-hidden="true" />
                Rename
              </ContextMenuPrimitive.Item>
            )}
            {features.copy && canMutate && onCopy && (
              <ContextMenuPrimitive.Item
                className={MENU_ITEM_CLASS}
                onSelect={() => onCopy(node.path)}
              >
                <Copy size={14} strokeWidth={1.5} aria-hidden="true" />
                Copy
              </ContextMenuPrimitive.Item>
            )}
            {features.entryPoint && isJarFile && onSetEntryPoint && (
              <>
                <ContextMenuPrimitive.Separator className={MENU_SEPARATOR_CLASS} />
                <ContextMenuPrimitive.Item
                  className={MENU_ITEM_CLASS}
                  disabled={isEntryPoint}
                  onSelect={() => onSetEntryPoint(node.path)}
                >
                  <Play size={14} strokeWidth={1.5} aria-hidden="true" />
                  {isEntryPoint ? 'Current Entry Point' : 'Set as Entry Point'}
                </ContextMenuPrimitive.Item>
              </>
            )}
            {canMutate && onMove && (moveTargets.length > 0 || level > 0) && (
              <>
                <ContextMenuPrimitive.Separator className={MENU_SEPARATOR_CLASS} />
                <ContextMenuPrimitive.Sub>
                  <ContextMenuPrimitive.SubTrigger className={MENU_ITEM_CLASS}>
                    <FolderInput size={14} strokeWidth={1.5} aria-hidden="true" />
                    <span className="flex-1">Move to</span>
                    <ChevronRight size={14} strokeWidth={1.5} aria-hidden="true" />
                  </ContextMenuPrimitive.SubTrigger>
                  <ContextMenuPrimitive.Portal>
                    <ContextMenuPrimitive.SubContent
                      className={cn(MENU_CONTENT_CLASS, 'max-h-64 overflow-y-auto')}
                    >
                      {level > 0 && (
                        <ContextMenuPrimitive.Item
                          className={MENU_ITEM_CLASS}
                          onSelect={() => onMove(node.path, '')}
                        >
                          <ArrowRight size={14} strokeWidth={1.5} aria-hidden="true" />
                          Root
                        </ContextMenuPrimitive.Item>
                      )}
                      {moveTargets.map((dir) => (
                        <ContextMenuPrimitive.Item
                          key={dir}
                          className={MENU_ITEM_CLASS}
                          onSelect={() => onMove(node.path, dir)}
                        >
                          <Folder
                            size={14}
                            strokeWidth={1.5}
                            className="text-[var(--ae-status-warn)]"
                            aria-hidden="true"
                          />
                          {dir}
                        </ContextMenuPrimitive.Item>
                      ))}
                    </ContextMenuPrimitive.SubContent>
                  </ContextMenuPrimitive.Portal>
                </ContextMenuPrimitive.Sub>
              </>
            )}
            {canMutate && (
              <>
                <ContextMenuPrimitive.Separator className={MENU_SEPARATOR_CLASS} />
                <ContextMenuPrimitive.Item
                  className={cn(MENU_ITEM_CLASS, 'text-[var(--ae-status-fault)]')}
                  onSelect={() => onDelete(node.path)}
                >
                  <Trash2 size={14} strokeWidth={1.5} aria-hidden="true" />
                  Delete
                </ContextMenuPrimitive.Item>
              </>
            )}
          </ContextMenuPrimitive.Content>
        </ContextMenuPrimitive.Portal>
      </ContextMenuPrimitive.Root>

      {node.isDirectory && isExpanded && node.children && (
        <div>
          {node.children.length === 0 && directoryStatus && (
            <DirectoryNote
              status={directoryStatus.get(node.path)}
              level={level + 1}
              onRetry={() => onRetryDirectory?.(node.path)}
            />
          )}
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
              directoryStatus={directoryStatus}
              onRetryDirectory={onRetryDirectory}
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
