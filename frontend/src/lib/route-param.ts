export const DYNAMIC_ROUTE_PLACEHOLDER = '__dynamic__'

function normalizeParamValue(param: string | string[] | undefined | null): string {
  const raw = Array.isArray(param) ? param[0] : param
  if (typeof raw !== 'string') return ''
  const trimmed = raw.trim()
  if (!trimmed || trimmed === DYNAMIC_ROUTE_PLACEHOLDER) return ''
  return trimmed
}

function extractSegmentParam(path: string | null | undefined, segment: string): string {
  if (!path) return ''
  const prefix = `/${segment}/`
  if (!path.startsWith(prefix)) return ''

  const startIndex = prefix.length
  let endIndex = path.length
  for (let i = startIndex; i < path.length; i += 1) {
    const ch = path[i]
    if (ch === '/' || ch === '?' || ch === '#') {
      endIndex = i
      break
    }
  }

  const rawSegment = path.slice(startIndex, endIndex).trim()
  if (!rawSegment || rawSegment === DYNAMIC_ROUTE_PLACEHOLDER) return ''

  try {
    const decoded = decodeURIComponent(rawSegment).trim()
    return decoded && decoded !== DYNAMIC_ROUTE_PLACEHOLDER ? decoded : ''
  } catch {
    return rawSegment
  }
}

/**
 * Resolves a dynamic App Router route parameter in Next.js static export (`output: 'export'`).
 * When embedded backends rewrite `/<segment>/<id>` to `<segment>/__dynamic__/index.html`,
 * `useParams()` hydrates with `'__dynamic__'`; this falls back to `pathname` and finally
 * `window.location.pathname`, returning `''` if still unresolved.
 */
export function resolveDynamicRouteParam(
  param: string | string[] | undefined | null,
  pathname: string | null | undefined,
  segment: string,
): string {
  const fromParam = normalizeParamValue(param)
  if (fromParam) return fromParam

  const fromPathname = extractSegmentParam(pathname, segment)
  if (fromPathname) return fromPathname

  if (typeof window !== 'undefined') {
    return extractSegmentParam(window.location.pathname, segment)
  }

  return ''
}
