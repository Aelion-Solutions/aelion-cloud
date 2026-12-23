import type { ApiResponse, FileContent } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { DEFAULT_FILE_TEMPLATES } from '@/lib/config-validation'

function isMissingFileError(error: unknown): boolean {
  const status = (error as { response?: { status?: number } })?.response?.status
  const message = getApiErrorMessage(error, '')
  return (
    status === 404
    || /not\s+found|no such file|does not exist|ENOENT/i.test(message)
  )
}

function seedContentForMissingFile(path: string): string {
  const basename = path.split('/').pop() ?? path
  return DEFAULT_FILE_TEMPLATES[basename.toLowerCase()] ?? (basename.endsWith('.json') ? '[]\n' : '')
}

export async function loadServerFileContent(
  serverId: string,
  path: string,
): Promise<{ content: string; existed: boolean }> {
  try {
    const response = await api.get<ApiResponse<FileContent>>(`/api/servers/${serverId}/files/content`, {
      params: { path },
    })
    return { content: response.data.data?.content ?? '', existed: true }
  } catch (error: unknown) {
    if (isMissingFileError(error)) {
      return { content: seedContentForMissingFile(path), existed: false }
    }
    throw error
  }
}

export async function saveServerFileContent(
  serverId: string,
  path: string,
  content: string,
): Promise<void> {
  await api.put(`/api/servers/${serverId}/files/content`, {
    path,
    content,
    encoding: 'utf-8',
  })
}
