import type { QueryKey } from '@tanstack/react-query'
import type { ApiResponse } from '@aelion/shared'
import { api } from '@/lib/api'
import type { FileBrowserAdapter, FileBrowserContent } from './types'

export interface FileContentLoadResult {
  content: string
  encoding?: string
  isBinary?: boolean
}

export interface FileContentAdapter {
  loadContent: () => Promise<FileContentLoadResult>
  saveContent: (content: string) => Promise<void>
  downloadUrl?: string
  downloadFile?: () => Promise<void>
  supportsTemplateVariables?: boolean
  invalidateKeys?: QueryKey[]
}

function encodePathSegments(filePath: string): string {
  return filePath
    .split('/')
    .map((segment) => encodeURIComponent(segment))
    .join('/')
}

function triggerBlobDownload(data: BlobPart, filePath: string): void {
  const blob = new Blob([data])
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filePath.split('/').pop() || 'download'
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(url)
}

export function createTemplateFileContentAdapter(
  templateId: string,
  filePath: string,
): FileContentAdapter {
  const encodedPath = encodePathSegments(filePath)
  const encodedTemplateId = encodeURIComponent(templateId)
  const contentUrl = `/api/templates/${encodedTemplateId}/files/${encodedPath}/content`
  const fileUrl = `/api/templates/${encodedTemplateId}/files/${encodedPath}`
  return {
    async loadContent() {
      const response = await api.get<ApiResponse<{ content?: string }>>(contentUrl)
      return {
        content: response.data.data?.content || '',
        encoding: 'utf-8',
        isBinary: false,
      }
    },
    async saveContent(content: string) {
      await api.put(contentUrl, { content })
    },
    downloadUrl: fileUrl,
    async downloadFile() {
      const response = await api.get<Blob>(fileUrl, { responseType: 'blob' })
      triggerBlobDownload(response.data, filePath)
    },
    supportsTemplateVariables: true,
    invalidateKeys: [
      ['template', templateId],
      ['template-files', templateId],
    ],
  }
}

export function createServerFileContentAdapter(
  serverId: string,
  filePath: string,
  browserAdapter?: Pick<FileBrowserAdapter, 'readContent' | 'writeContent' | 'download'>,
): FileContentAdapter {
  let activeEncoding = 'utf-8'
  const base = `/api/servers/${serverId}/files`

  return {
    async loadContent() {
      let payload: FileBrowserContent | undefined
      if (browserAdapter) {
        payload = await browserAdapter.readContent(filePath)
      } else {
        const response = await api.get<ApiResponse<FileBrowserContent>>(`${base}/content`, {
          params: { path: filePath },
        })
        payload = response.data.data
      }
      const encoding = payload?.encoding || 'utf-8'
      activeEncoding = encoding
      const isBinary = encoding === 'base64'
      return {
        content: isBinary ? '' : (payload?.content ?? ''),
        encoding,
        isBinary,
      }
    },
    async saveContent(content: string) {
      if (browserAdapter) {
        await browserAdapter.writeContent(filePath, content, activeEncoding)
        return
      }
      await api.put(`${base}/content`, {
        path: filePath,
        content,
        encoding: activeEncoding,
      })
    },
    downloadUrl: `${base}/download?path=${encodeURIComponent(filePath)}`,
    downloadFile: browserAdapter
      ? () => browserAdapter.download(filePath)
      : async () => {
          const response = await api.get<Blob>(`${base}/download`, {
            params: { path: filePath },
            responseType: 'blob',
          })
          triggerBlobDownload(response.data, filePath)
        },
    supportsTemplateVariables: false,
    invalidateKeys: [['server-files', serverId]],
  }
}
