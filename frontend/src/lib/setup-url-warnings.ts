function normalizeHostName(host: string): string {
  return host.trim().toLowerCase().replace(/^\[|\]$/g, '')
}

function isLoopbackHost(host: string): boolean {
  return host === 'localhost' || host === '127.0.0.1' || host === '::1' || host.startsWith('127.')
}

function isPrivateRfc1918(host: string): boolean {
  if (host.startsWith('10.') || host.startsWith('192.168.')) return true
  if (!host.startsWith('172.')) return false
  const secondOctet = Number(host.split('.')[1])
  return Number.isInteger(secondOctet) && secondOctet >= 16 && secondOctet <= 31
}

/**
 * Mirrors backend `isTrustedInsecureHost` (localhost + RFC1918).
 * Cookie auth allows HTTP only for these hosts.
 */
export function isTrustedInsecureHost(host: string | null | undefined): boolean {
  if (!host) return false
  const normalized = normalizeHostName(host)
  return isLoopbackHost(normalized) || isPrivateRfc1918(normalized)
}

function hostnameFromUrl(url: string): string | null {
  try {
    return new URL(url).hostname.toLowerCase()
  } catch {
    return null
  }
}

function pageHostname(explicit?: string): string {
  if (explicit) return explicit.trim().toLowerCase()
  if (typeof window !== 'undefined') return window.location.hostname.toLowerCase()
  return ''
}

function hasLocalhostConfiguredUrl(panelUrl: string): boolean {
  return isLoopbackHost(hostnameFromUrl(panelUrl) ?? '')
}

function hasPublicHttpUrl(panelUrl: string): boolean {
  try {
    const parsed = new URL(panelUrl)
    return parsed.protocol === 'http:' && !isTrustedInsecureHost(parsed.hostname)
  } catch {
    return false
  }
}

/**
 * Setup wizard warnings when the advertised panel origin does not match how the browser
 * reached the page, or when public HTTP would break cookie login.
 */
export function getSetupUrlWarnings(
  panelUrl: string,
  pageHost?: string,
): string[] {
  const warnings: string[] = []
  const host = pageHostname(pageHost)

  if (host && !isTrustedInsecureHost(host) && hasLocalhostConfiguredUrl(panelUrl)) {
    warnings.push(
      'You are on a non-local host, but the panel URL still uses localhost. Use the hostname or IP where browsers (and later daemons) can reach the panel.',
    )
  }

  if (host && isTrustedInsecureHost(host) && hasLocalhostConfiguredUrl(panelUrl)) {
    warnings.push(
      'Nodes and plugins connect to this address, and localhost only works on this computer. If you opened the panel through an SSH tunnel, enter the address of the server, for example https://panel.example.com or http://192.168.1.10.',
    )
  }

  if (hasPublicHttpUrl(panelUrl)) {
    warnings.push(
      'The panel URL uses HTTP on a public host. Cookie login requires HTTPS unless you use localhost or a private-network address.',
    )
  }

  return warnings
}
