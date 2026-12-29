import type { CollectedUploadFile } from '@/lib/collect-dropped-files'

/** Normalized file/folder entry for the shared file browser. */
export interface FileBrowserEntry {
  name: string
  path: string
  isDirectory: boolean
  size: number
  modifiedAt?: string
  checksum?: string
}

export interface FileBrowserListResult {
  files: FileBrowserEntry[]
  fileCount?: number
  totalSize?: number
}

export interface FileBrowserContent {
  path: string
  content: string
  encoding?: string
}

export interface FileBrowserUploadProgress {
  uploadedFiles: number
  totalFiles: number
  percent: number
}

export interface FileBrowserAdapter {
  /**
   * When set, `list` returns only the direct children of the given directory and
   * the browser asks for a folder when it is opened. Otherwise `list` returns the whole tree.
   */
  lazy?: boolean
  list: (path?: string) => Promise<FileBrowserListResult>
  readContent: (path: string) => Promise<FileBrowserContent>
  writeContent: (path: string, content: string, encoding?: string) => Promise<void>
  mkdir: (path: string) => Promise<void>
  move: (sourcePath: string, destPath: string) => Promise<void>
  copy: (sourcePath: string, destPath: string) => Promise<void>
  delete: (path: string) => Promise<void>
  upload: (
    entries: CollectedUploadFile[],
    options: {
      selectedPath?: string | null
      existingFiles?: FileBrowserEntry[]
      onProgress?: (progress: FileBrowserUploadProgress) => void
    },
  ) => Promise<{ uploadedCount: number }>
  download: (path: string) => Promise<void>
  downloadZip: (paths: string[]) => Promise<void>
  extractZip: (
    file: File,
    targetPath?: string,
    options?: { clearExisting?: boolean },
  ) => Promise<void>
}

export interface FileBrowserFeatures {
  canMutate: boolean
  upload: boolean
  download: boolean
  downloadZip: boolean
  extractZip: boolean
  copy: boolean
  rename: boolean
  multiSelect: boolean
  entryPoint: boolean
  createFilePresets: boolean
}

export const DEFAULT_FILE_BROWSER_FEATURES: FileBrowserFeatures = {
  canMutate: true,
  upload: true,
  download: true,
  downloadZip: true,
  extractZip: true,
  copy: true,
  rename: true,
  multiSelect: true,
  entryPoint: false,
  createFilePresets: false,
}

export function parentDir(path: string): string {
  const idx = path.lastIndexOf('/')
  return idx >= 0 ? path.slice(0, idx) : ''
}

function trimTrailingSlashes(value: string): string {
  let end = value.length
  while (end > 0 && value.charCodeAt(end - 1) === 47) {
    end--
  }
  return value.slice(0, end)
}

export function joinPath(dir: string, name: string): string {
  const clean = name.replace(/^\/+/, '').replace(/\.\./g, '')
  if (!dir) return clean
  return `${trimTrailingSlashes(dir)}/${clean}`
}

export function renamePath(sourcePath: string, newName: string): string {
  return joinPath(parentDir(sourcePath), newName.trim())
}

export function resolveUploadTargetPath(
  selectedPath: string | null,
  files: Array<{ path: string; isDirectory?: boolean }>,
): string {
  if (!selectedPath) return ''
  const selected = files.find((f) => f.path === selectedPath)
  if (!selected) return selectedPath
  if (selected.isDirectory) return selectedPath
  return parentDir(selectedPath)
}
