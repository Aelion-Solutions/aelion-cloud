/**
 * Validates and sanitizes redirect query parameters (`redirect` / `returnUrl`)
 * to prevent Open Redirect vulnerabilities.
 *
 * Strictly accepts ONLY relative same-origin paths starting with a single `/`.
 * Rejects protocol-relative (`//evil.com`), backslash (`/\evil.com`), absolute
 * URLs (`https://...`), script schemes (`javascript:...`), control characters,
 * and self-referential `/login` loops.
 */

const SAFE_DUMMY_ORIGIN = 'https://aelion.invalid'

function hasControlCharacters(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i)
    if (code <= 0x1f || code === 0x7f) {
      return true
    }
  }
  return false
}

export function sanitizeRedirectPath(
  raw: string | null | undefined,
  fallback = '/dashboard',
): string {
  if (!raw || typeof raw !== 'string') {
    return fallback
  }

  if (hasControlCharacters(raw)) {
    return fallback
  }

  if (!raw.startsWith('/') || raw.startsWith('//')) {
    return fallback
  }

  if (raw.includes('\\')) {
    return fallback
  }

  const parsed = new URL(raw, SAFE_DUMMY_ORIGIN)
  if (
    parsed.origin !== SAFE_DUMMY_ORIGIN
    || !parsed.pathname.startsWith('/')
    || parsed.pathname.startsWith('//')
  ) {
    return fallback
  }

  if (parsed.pathname === '/login' || parsed.pathname.startsWith('/login/')) {
    return fallback
  }

  return `${parsed.pathname}${parsed.search}${parsed.hash}`
}
