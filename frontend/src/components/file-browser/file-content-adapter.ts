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

export function createTemplateFileContentAdapter(
  templateId: string,
  filePath: string,
): FileContentAdapter {
  const contentUrl = `/api/templates/${templateId}/files/${filePath}/content`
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
    downloadUrl: `/api/templates/${templateId}/files/${filePath}`,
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
    downloadFile: browserAdapter ? () => browserAdapter.download(filePath) : undefined,
    supportsTemplateVariables: false,
    invalidateKeys: [['server-files', serverId]],
  }
}
