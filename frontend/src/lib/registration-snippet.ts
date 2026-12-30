import { VERSION } from '@aelion/shared'
import { config } from '@/config'

const INSTALLER_URL =
  'https://raw.githubusercontent.com/Aelion-Solutions/aelion-cloud/devel/scripts/install.sh'

export type RegistrationSnippetFormat = 'installer' | 'daemonctl' | 'aelion-daemon' | 'token'

export const REGISTRATION_SNIPPET_OPTIONS: { value: RegistrationSnippetFormat; label: string }[] = [
  { value: 'installer', label: 'Install command (Linux)' },
  { value: 'daemonctl', label: 'daemonctl command' },
  { value: 'aelion-daemon', label: 'aelion-daemon command' },
  { value: 'token', label: 'Raw token' },
]

export function getRegistrationBackendUrl(): string {
  const configured = config.api.baseUrl?.replace(/\/$/, '')
  if (configured) {
    return configured
  }

  if (typeof window !== 'undefined') {
    const { protocol, hostname, port } = window.location
    if ((hostname === 'localhost' || hostname === '127.0.0.1') && port === '3000') {
      return `${protocol}//${hostname}:8080`
    }
    return window.location.origin
  }

  return 'http://localhost:8080'
}

export function buildRegistrationSnippet(
  format: RegistrationSnippetFormat,
  token: string,
  backendUrl?: string,
): string {
  if (format === 'token') {
    return token
  }

  const url = backendUrl ?? getRegistrationBackendUrl()
  if (format === 'installer') {
    return `curl -fsSL ${INSTALLER_URL} | sudo bash -s -- node --version "v${VERSION}" --panel-url "${url}" --token "${token}"`
  }
  const cli = format === 'daemonctl' ? 'daemonctl' : 'aelion-daemon'
  return `${cli} register --token "${token}" --panel-url "${url}"`
}
