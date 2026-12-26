import axios from 'axios'
import type { ApiResponse } from '@aelion/shared'
import { getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'

const FILE_BROWSER_ERROR_MESSAGES: Record<string, string> = {
  FILE_NODE_UNAVAILABLE:
    'Node is offline or unreachable — file operations need a connected daemon',
  GROUP_MANAGED_SERVER:
    'This server is group-managed — file changes must be made via the template',
}

/** Prefer known file-browser API error codes; otherwise translate cleanly via formatError. */
export function getFileBrowserErrorMessage(error: unknown, fallback: string): string {
  if (axios.isAxiosError<ApiResponse<unknown>>(error)) {
    if (!error.response && error.code === 'ECONNABORTED') {
      return 'Request timed out — try Import ZIP or upload in smaller batches'
    }
    const code = error.response?.data?.error?.code
    if (code && FILE_BROWSER_ERROR_MESSAGES[code]) {
      return FILE_BROWSER_ERROR_MESSAGES[code]
    }
  }
  const resolved = getApiErrorMessage(error, fallback)
  if (resolved === fallback) {
    return fallback
  }
  return formatError(resolved, fallback)
}
