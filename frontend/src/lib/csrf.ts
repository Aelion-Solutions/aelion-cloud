import axios from 'axios'
import { buildApiUrl } from '@/lib/api-url'

let csrfToken: string | null = null
let csrfTokenPromise: Promise<string> | null = null

export function clearCsrfTokenCache() {
  csrfToken = null
  csrfTokenPromise = null
}

export async function getCsrfToken(forceRefresh = false): Promise<string> {
  if (!forceRefresh && csrfToken) {
    return csrfToken
  }

  if (!forceRefresh && csrfTokenPromise) {
    return csrfTokenPromise
  }

  csrfTokenPromise = axios
    .get(buildApiUrl('/api/auth/csrf-token'), {
      withCredentials: true,
      headers: {
        'Cache-Control': 'no-store',
      },
    })
    .then((response) => {
      const nextToken = response.data.data.csrfToken as string | null | undefined
      if (!nextToken) {
        throw new Error('CSRF token response was empty')
      }

      csrfToken = nextToken
      return nextToken
    })
    .finally(() => {
      csrfTokenPromise = null
    })

  return csrfTokenPromise
}