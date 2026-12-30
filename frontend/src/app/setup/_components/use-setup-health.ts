import { useCallback, useEffect, useState } from 'react'
import { api } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import {
  areHealthChecksReady,
  buildHealthMessage,
  extractHealthChecks,
  omitDaemonHealthChecks,
  type HealthChecks,
} from './health-checks'

function resolveHealthFromError(err: unknown): {
  checks: HealthChecks | null
  error: string | null
  ready: boolean
} {
  const axiosErr = err as {
    code?: string
    message?: string
    response?: { data?: unknown; status?: number }
  }

  const checkObj = extractHealthChecks(axiosErr.response?.data)
  if (checkObj) {
    const setupChecks = omitDaemonHealthChecks(checkObj)
    return {
      checks: setupChecks,
      error: buildHealthMessage(setupChecks),
      ready: areHealthChecksReady(setupChecks),
    }
  }

  const reason = formatError(err, 'Unknown error')
  const fallbackError = axiosErr.response?.status
    ? `Health check failed (${axiosErr.response.status}): ${reason}`
    : `Health check failed: ${reason}`

  return { checks: null, error: fallbackError, ready: false }
}

/** Checks the services the panel needs. `recheck` runs the check again. */
export function useSetupHealth() {
  const [checks, setChecks] = useState<HealthChecks | null>(null)
  const [healthLoading, setHealthLoading] = useState(true)
  const [healthError, setHealthError] = useState<string | null>(null)
  const [ready, setReady] = useState(false)

  const recheck = useCallback(async () => {
    setHealthLoading(true)
    try {
      const res = await api.get('/api/health/ready')
      const found = extractHealthChecks(res.data)
      const setupChecks = found ? omitDaemonHealthChecks(found) : null
      setChecks(setupChecks)
      setHealthError(
        setupChecks
          ? buildHealthMessage(setupChecks)
          : 'Health endpoint response missing checks payload',
      )
      setReady(setupChecks ? areHealthChecksReady(setupChecks) : false)
    } catch (err: unknown) {
      const resolved = resolveHealthFromError(err)
      setChecks(resolved.checks)
      setHealthError(resolved.error)
      setReady(resolved.ready)
    } finally {
      setHealthLoading(false)
    }
  }, [])

  useEffect(() => {
    void recheck()
  }, [recheck])

  return { checks, healthLoading, healthError, ready, recheck }
}
