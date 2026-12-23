import { config } from '@/config'

function toAbsoluteApiUrl(path: string, baseUrl: string): string {
  return new URL(path, `${baseUrl.replace(/\/+$/, '')}/`).toString()
}

export function buildApiUrl(path: `/${string}`): string {
  const configuredBaseUrl = config.api.baseUrl.trim()

  if (typeof window === 'undefined') {
    return toAbsoluteApiUrl(path, configuredBaseUrl)
  }

  try {
    const configuredUrl = new URL(configuredBaseUrl, window.location.origin)

    if (configuredUrl.origin === window.location.origin) {
      return path
    }

    return toAbsoluteApiUrl(path, configuredUrl.origin)
  } catch {
    return path
  }
}