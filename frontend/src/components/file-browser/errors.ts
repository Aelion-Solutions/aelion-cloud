import { getApiErrorMessage } from '@/lib/api'
import axios from 'axios'
import type { ApiResponse } from '@aelion/shared'

const FILE_BROWSER_ERROR_MESSAGES: Record<string, string> = {
  FILE_NODE_UNAVAILABLE:
    'Node is offline or unreachable - file operations need a connected daemon.',
  GROUP_MANAGED_SERVER:
    'This server is group-managed; file changes must be made via the template.',
}

/** Prefer known file-browser API error codes; otherwise fall back to the shared helper. */
export function getFileBrowserErrorMessage(error: unknown, fallback: string): string {
  if (axios.isAxiosError<ApiResponse<unknown>>(error)) {
    if (!error.response && error.code === 'ECONNABORTED') {
      return 'Request timed out. Large uploads may take longer - try Import ZIP or upload in smaller batches.'
    }
    const code = error.response?.data?.error?.code
    if (code && FILE_BROWSER_ERROR_MESSAGES[code]) {
      return FILE_BROWSER_ERROR_MESSAGES[code]
    }
  }
  return getApiErrorMessage(error, fallback)
}
