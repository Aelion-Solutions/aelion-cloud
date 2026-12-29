import { FileCode, FileText, FileArchive, FileImage, File } from 'lucide-react'
import {
  formatBytes,
  formatRelativeTime,
  getFileCategory,
  FileCategory,
} from '@aelion/shared'
import type { FileBrowserEntry } from './types'

export { formatBytes, formatRelativeTime }

export interface FileTreeNode {
  name: string
  path: string
  isDirectory: boolean
  children?: FileTreeNode[]
  file?: FileBrowserEntry
  dirSize?: number
}

export function getFileIconClass(filename: string): { icon: typeof File; colorClass: string } {
  const category = getFileCategory(filename)
  switch (category) {
    case FileCategory.JAR:
      return { icon: FileCode, colorClass: 'text-[var(--ae-status-warn)]' }
    case FileCategory.CONFIG:
      return { icon: FileText, colorClass: 'text-[var(--ae-status-active)]' }
    case FileCategory.ARCHIVE:
      return { icon: FileArchive, colorClass: 'text-[var(--ae-accent)]' }
    case FileCategory.IMAGE:
      return { icon: FileImage, colorClass: 'text-[var(--ae-status-live)]' }
    case FileCategory.SCRIPT:
      return { icon: FileCode, colorClass: 'text-[var(--ae-text-secondary)]' }
    default:
      return { icon: File, colorClass: 'text-[var(--ae-text-muted)]' }
  }
}

/** Pass `sizes: false` for partial listings, where folder sizes would be too small. */
export function buildFileTree(
  files: FileBrowserEntry[],
  { sizes = true }: { sizes?: boolean } = {},
): FileTreeNode[] {
  const root: FileTreeNode[] = []
  const nodeMap = new Map<string, FileTreeNode>()

  const sortedFiles = [...files].sort((a, b) => {
    const aDepth = a.path.split('/').length
    const bDepth = b.path.split('/').length
    if (aDepth !== bDepth) return aDepth - bDepth
    return a.path.localeCompare(b.path)
  })

  for (const file of sortedFiles) {
    const parts = file.path.split('/')
    let currentPath = ''
    let currentLevel = root

    for (let i = 0; i < parts.length; i++) {
      const part = parts[i]
      const isLast = i === parts.length - 1
      currentPath = currentPath ? `${currentPath}/${part}` : part

      let node = nodeMap.get(currentPath)

      if (!node) {
        const isDirectoryEntry = file.isDirectory === true && isLast
        const isDir = !isLast || isDirectoryEntry
        node = {
          name: part,
          path: currentPath,
          isDirectory: isDir,
          children: isDir ? [] : undefined,
          file: isLast && !file.isDirectory ? file : undefined,
          dirSize: 0,
        }
        nodeMap.set(currentPath, node)
        currentLevel.push(node)
      }

      if (node && node.children) {
        currentLevel = node.children
      }
    }
  }

  const accumulate = (nodes: FileTreeNode[]): number => {
    let total = 0
    for (const node of nodes) {
      if (node.isDirectory && node.children) {
        node.dirSize = accumulate(node.children)
        total += node.dirSize
      } else if (node.file) {
        total += node.file.size
      }
    }
    return total
  }
  if (sizes) accumulate(root)

  const sortNodes = (nodes: FileTreeNode[]) => {
    nodes.sort((a, b) => {
      if (a.isDirectory !== b.isDirectory) return a.isDirectory ? -1 : 1
      return a.name.localeCompare(b.name, undefined, { sensitivity: 'base' })
    })
    for (const n of nodes) {
      if (n.children) sortNodes(n.children)
    }
  }
  sortNodes(root)
  return root
}

export function findNodeByPath(nodes: FileTreeNode[], path: string): FileTreeNode | null {
  for (const node of nodes) {
    if (node.path === path) return node
    if (node.children) {
      const found = findNodeByPath(node.children, path)
      if (found) return found
    }
  }
  return null
}

export function countChildren(node: FileTreeNode): { files: number; folders: number } {
  let files = 0
  let folders = 0
  const walk = (n: FileTreeNode) => {
    for (const child of n.children ?? []) {
      if (child.isDirectory) {
        folders++
        walk(child)
      } else {
        files++
      }
    }
  }
  walk(node)
  return { files, folders }
}

export function filterFileTree(
  nodes: FileTreeNode[],
  rawQuery: string,
): { nodes: FileTreeNode[]; expandedPaths: Set<string> } {
  const query = rawQuery.trim().toLowerCase()
  const expandedPaths = new Set<string>()
  if (!query) return { nodes, expandedPaths }

  const filterNodes = (items: FileTreeNode[]): FileTreeNode[] => {
    const matched: FileTreeNode[] = []
    for (const node of items) {
      const selfMatches =
        node.name.toLowerCase().includes(query) || node.path.toLowerCase().includes(query)

      if (node.isDirectory && node.children) {
        const filteredChildren = filterNodes(node.children)
        if (filteredChildren.length > 0) {
          expandedPaths.add(node.path)
          matched.push({ ...node, children: filteredChildren })
        } else if (selfMatches) {
          matched.push(node)
        }
      } else if (selfMatches) {
        matched.push(node)
      }
    }
    return matched
  }

  return { nodes: filterNodes(nodes), expandedPaths }
}

function trimSlashes(value: string): string {
  let start = 0
  let end = value.length
  while (start < end && value.charCodeAt(start) === 47) start++
  while (end > start && value.charCodeAt(end - 1) === 47) end--
  return value.slice(start, end)
}

/**
 * Returns true if `filePath` equals any path in `deletedPaths` or lives inside
 * any deleted directory in `deletedPaths`.
 */
export function isPathAffectedByDeletion(filePath: string, deletedPaths: string[]): boolean {
  const normalizedTarget = trimSlashes(filePath)
  if (!normalizedTarget) return false
  return deletedPaths.some((rawDeleted) => {
    const normalizedDeleted = trimSlashes(rawDeleted)
    if (!normalizedDeleted) return false
    return (
      normalizedTarget === normalizedDeleted ||
      normalizedTarget.startsWith(`${normalizedDeleted}/`)
    )
  })
}
