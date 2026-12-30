export interface ServiceCheck {
  ok: boolean
  detail?: string
}

export type HealthChecks = Record<string, ServiceCheck>

export type HealthStatusKind = 'ok' | 'missing' | 'not_configured' | 'deferred'

const SERVICE_LABELS: Record<string, string> = {
  database: 'Database',
  redis: 'Redis',
  daemonConnections: 'Daemon',
}

function isObjectRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object'
}

function isServiceCheck(value: unknown): value is ServiceCheck {
  return isObjectRecord(value) && typeof value.ok === 'boolean'
}

function toHealthChecks(value: unknown): HealthChecks | null {
  if (!isObjectRecord(value)) {
    return null
  }

  const entries = Object.entries(value)
  if (entries.length === 0) {
    return null
  }

  if (!entries.every(([, check]) => isServiceCheck(check))) {
    return null
  }

  return Object.fromEntries(entries) as HealthChecks
}

export function extractHealthChecks(payload: unknown): HealthChecks | null {
  if (!isObjectRecord(payload)) {
    return null
  }

  const candidates: unknown[] = [
    payload.checks,
    isObjectRecord(payload.data) ? payload.data.checks : undefined,
    isObjectRecord(payload.error) && isObjectRecord(payload.error.details)
      ? payload.error.details.checks
      : undefined,
  ]

  for (const candidate of candidates) {
    const checks = toHealthChecks(candidate)
    if (checks) {
      return checks
    }
  }

  return null
}

function formatServiceLabel(service: string): string {
  return SERVICE_LABELS[service] ?? service.replace(/([a-z])([A-Z])/g, '$1 $2')
}

function normalizeDetail(detail?: string): string {
  return (detail ?? '').trim().toLowerCase()
}

export function getHealthStatusKind(service: string, check: ServiceCheck): HealthStatusKind {
  const detail = normalizeDetail(check.detail)

  if (service === 'daemonConnections' && check.ok && detail.includes('no nodes')) {
    return 'deferred'
  }

  if (check.ok && (detail === 'disabled' || detail.includes('not configured'))) {
    return 'not_configured'
  }

  if (!check.ok) {
    return 'missing'
  }

  return 'ok'
}

export function getHealthStatusLabel(kind: HealthStatusKind): string {
  switch (kind) {
    case 'ok':
      return 'Connected'
    case 'missing':
      return 'Not reachable'
    case 'not_configured':
      return 'Not configured'
    case 'deferred':
      return 'Available'
  }
}

/** Adds what the panel reported, unless it only repeats that the service is unavailable. */
function withDetail(advice: string, detail?: string): string {
  return detail && !/^\w+ unavailable$/i.test(detail) ? `${advice} (${detail})` : advice
}

export function getHealthGuidance(service: string, check: ServiceCheck): string | null {
  const kind = getHealthStatusKind(service, check)
  const detail = check.detail?.trim()

  switch (service) {
    case 'database':
      if (kind === 'missing') {
        return withDetail('Start PostgreSQL and check DATABASE_URL', detail)
      }
      return null
    case 'redis':
      if (kind === 'not_configured') {
        return 'Redis not configured - required for production'
      }
      if (kind === 'missing') {
        return withDetail('Start Redis and check REDIS_URL', detail)
      }
      return null
    case 'daemonConnections':
      if (kind === 'deferred') {
        return 'Daemon not connected - you can connect a node after setup'
      }
      if (kind === 'missing') {
        return detail
          ? `Daemon nodes offline - ${detail}`
          : 'Registered nodes are offline - reconnect a daemon or remove stale nodes'
      }
      return null
    default:
      if (kind === 'missing') {
        return detail ?? 'Unavailable'
      }
      if (kind === 'not_configured') {
        return 'Not configured'
      }
      return null
  }
}

export function buildHealthMessage(checks: HealthChecks): string | null {
  const failed = Object.entries(checks)
    .filter(([, check]) => !check.ok)
    .map(([service, check]) => getHealthGuidance(service, check) ?? `${formatServiceLabel(service)}: unavailable`)

  return failed.length > 0 ? failed.join(' · ') : null
}

export function getHealthLabel(service: string): string {
  return formatServiceLabel(service)
}

/** Setup wizard only cares about control-plane deps; nodes are registered after setup. */
export function omitDaemonHealthChecks(checks: HealthChecks): HealthChecks {
  const { daemonConnections: _daemon, ...rest } = checks
  return rest
}

export function areHealthChecksReady(checks: HealthChecks): boolean {
  return Object.values(checks).every((check) => check.ok)
}
