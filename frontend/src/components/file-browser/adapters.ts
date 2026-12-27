import { api } from '@/lib/api'
import type { ApiResponse } from '@aelion/shared'
import type { CollectedUploadFile } from '@/lib/collect-dropped-files'
import type {
  FileBrowserAdapter,
  FileBrowserContent,
  FileBrowserEntry,
  FileBrowserListResult,
  FileBrowserUploadProgress,
} from './types'
import { resolveUploadTargetPath } from './types'

const UPLOAD_BATCH_SIZE = 100
const UPLOAD_TIMEOUT_MS = 10 * 60 * 1000

async function downloadBlob(url: string, body: unknown | null, filename: string, params?: Record<string, string>) {
  const response = body
    ? await api.post(url, body, { responseType: 'blob', timeout: UPLOAD_TIMEOUT_MS })
    : await api.get(url, { responseType: 'blob', timeout: UPLOAD_TIMEOUT_MS, params })
  const blobUrl = window.URL.createObjectURL(new Blob([response.data]))
  const link = document.createElement('a')
  link.href = blobUrl
  link.setAttribute('download', filename)
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.URL.revokeObjectURL(blobUrl)
}

async function uploadBatches(
  endpoint: string,
  entries: CollectedUploadFile[],
  targetPath: string,
  onProgress?: (progress: FileBrowserUploadProgress) => void,
): Promise<number> {
  let uploadedCount = 0
  const totalFiles = entries.length
  for (let offset = 0; offset < entries.length; offset += UPLOAD_BATCH_SIZE) {
    const batch = entries.slice(offset, offset + UPLOAD_BATCH_SIZE)
    const formData = new FormData()
    if (targetPath) formData.append('targetPath', targetPath)
    formData.append('relativePaths', JSON.stringify(batch.map((e) => e.relativePath)))
    for (const entry of batch) {
      formData.append('files', entry.file, entry.file.name)
    }
    const response = await api.post<ApiResponse<{ uploadedCount?: number }>>(endpoint, formData, {
      timeout: UPLOAD_TIMEOUT_MS,
    })
    uploadedCount += response.data.data?.uploadedCount ?? batch.length
    onProgress?.({
      uploadedFiles: Math.min(offset + batch.length, totalFiles),
      totalFiles,
      percent: Math.min(100, Math.round(((offset + batch.length) / totalFiles) * 100)),
    })
  }
  return uploadedCount
}

function normalizeTemplateFiles(raw: unknown[]): FileBrowserEntry[] {
  return (raw ?? []).map((item) => {
    const f = item as Record<string, unknown>
    const path = String(f.path ?? '')
    const name = String(f.name ?? (path.includes('/') ? path.slice(path.lastIndexOf('/') + 1) : path))
    return {
      name,
      path,
      isDirectory: Boolean(f.isDirectory),
      size: Number(f.size ?? 0),
      modifiedAt: f.modifiedAt ? String(f.modifiedAt) : f.uploadedAt ? String(f.uploadedAt) : undefined,
      checksum: f.checksum ? String(f.checksum) : undefined,
    }
  })
}

function normalizeServerFiles(raw: unknown[]): FileBrowserEntry[] {
  return (raw ?? []).map((item) => {
    const f = item as Record<string, unknown>
    const typ = String(f.type ?? '')
    return {
      name: String(f.name ?? ''),
      path: String(f.path ?? ''),
      isDirectory: typ === 'directory' || Boolean(f.isDirectory),
      size: Number(f.size ?? 0),
      modifiedAt: f.modified ? String(f.modified) : undefined,
    }
  })
}

/** Flatten server directory listings into a recursive tree by walking directories. */
async function listServerRecursive(serverId: string, path = ''): Promise<FileBrowserEntry[]> {
  const response = await api.get<ApiResponse<unknown[]>>(`/api/servers/${serverId}/files`, {
    params: { path },
  })
  const entries = normalizeServerFiles(response.data.data ?? [])
  const out: FileBrowserEntry[] = []
  for (const entry of entries) {
    out.push(entry)
    if (entry.isDirectory) {
      const children = await listServerRecursive(serverId, entry.path)
      out.push(...children)
    }
  }
  return out
}

function encodeTemplatePath(path: string): string {
  return path
    .split('/')
    .map((segment) => encodeURIComponent(segment))
    .join('/')
}

export function createTemplateFileAdapter(templateId: string): FileBrowserAdapter {
  const base = `/api/templates/${encodeURIComponent(templateId)}/files`
  return {
    async list(): Promise<FileBrowserListResult> {
      const response = await api.get<ApiResponse<{ files?: unknown[]; fileCount?: number; totalSize?: number } | unknown[]>>(base)
      const data = response.data.data
      if (Array.isArray(data)) {
        const files = normalizeTemplateFiles(data)
        return { files, fileCount: files.filter((f) => !f.isDirectory).length, totalSize: files.reduce((s, f) => s + (f.isDirectory ? 0 : f.size), 0) }
      }
      const obj = (data ?? {}) as { files?: unknown[]; fileCount?: number; totalSize?: number }
      const files = normalizeTemplateFiles(obj.files ?? [])
      return { files, fileCount: obj.fileCount, totalSize: obj.totalSize }
    },
    async readContent(path) {
      const response = await api.get<ApiResponse<FileBrowserContent>>(`${base}/${encodeTemplatePath(path)}/content`)
      return response.data.data as FileBrowserContent
    },
    async writeContent(path, content) {
      await api.put(`${base}/${encodeTemplatePath(path)}/content`, { content })
    },
    async mkdir(path) {
      await api.post(`${base}/folder`, { path })
    },
    async move(sourcePath, destPath) {
      // Send both field names so older and newer panel handlers both accept rename/move.
      await api.post(`${base}/move`, { sourcePath, destPath, targetPath: destPath })
    },
    async copy(sourcePath, destPath) {
      await api.post(`${base}/copy`, { sourcePath, destPath, targetPath: destPath })
    },
    async delete(path) {
      await api.delete(`${base}/${encodeTemplatePath(path)}`)
    },
    async upload(entries, options) {
      const targetPath = resolveUploadTargetPath(options.selectedPath ?? null, options.existingFiles ?? [])
      const uploadedCount = await uploadBatches(base, entries, targetPath, options.onProgress)
      return { uploadedCount }
    },
    async download(path) {
      await downloadBlob(`${base}/${encodeTemplatePath(path)}`, null, path.split('/').pop() || 'file')
    },
    async downloadZip(paths) {
      await downloadBlob(`${base}/download-zip`, { paths }, paths.length === 1 ? `${paths[0].split('/').pop()}.zip` : 'files.zip')
    },
    async extractZip(file, targetPath = '', options) {
      const formData = new FormData()
      formData.append('zipFile', file)
      if (targetPath) formData.append('targetPath', targetPath)
      if (options?.clearExisting) formData.append('clearExisting', 'true')
      await api.post(`${base}/extract-zip`, formData, { timeout: UPLOAD_TIMEOUT_MS })
    },
  }
}

export function createServerFileAdapter(serverId: string): FileBrowserAdapter {
  const base = `/api/servers/${serverId}/files`
  return {
    async list(): Promise<FileBrowserListResult> {
      const files = await listServerRecursive(serverId)
      return {
        files,
        fileCount: files.filter((f) => !f.isDirectory).length,
        totalSize: files.reduce((s, f) => s + (f.isDirectory ? 0 : f.size), 0),
      }
    },
    async readContent(path) {
      const response = await api.get<ApiResponse<FileBrowserContent>>(`${base}/content`, { params: { path } })
      return response.data.data as FileBrowserContent
    },
    async writeContent(path, content, encoding = 'utf-8') {
      await api.put(`${base}/content`, { path, content, encoding })
    },
    async mkdir(path) {
      await api.post(`${base}/directories`, { path })
    },
    async move(sourcePath, destPath) {
      await api.post(`${base}/move`, { sourcePath, destPath, targetPath: destPath })
    },
    async copy(sourcePath, destPath) {
      await api.post(`${base}/copy`, { sourcePath, destPath, targetPath: destPath })
    },
    async delete(path) {
      await api.delete(base, { params: { path } })
    },
    async upload(entries, options) {
      const targetPath = resolveUploadTargetPath(options.selectedPath ?? null, options.existingFiles ?? [])
      const uploadedCount = await uploadBatches(base, entries, targetPath, options.onProgress)
      return { uploadedCount }
    },
    async download(path) {
      await downloadBlob(`${base}/download`, null, path.split('/').pop() || 'file', { path })
    },
    async downloadZip(paths) {
      await downloadBlob(`${base}/download-zip`, { paths }, paths.length === 1 ? `${paths[0].split('/').pop()}.zip` : 'files.zip')
    },
    async extractZip(file, targetPath = '', options) {
      const formData = new FormData()
      formData.append('zipFile', file)
      if (targetPath) formData.append('targetPath', targetPath)
      if (options?.clearExisting) formData.append('clearExisting', 'true')
      await api.post(`${base}/extract-zip`, formData, { timeout: UPLOAD_TIMEOUT_MS })
    },
  }
}
