import { useEffect, useState } from 'react'
import { api } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import {
  areHealthChecksReady,
  buildHealthMessage,
  extractHealthChecks,
  omitDaemonHealthChecks,
  type HealthChecks,
} from './health-checks'

interface UseWelcomeHealthParams {
  onHealthCheck: (ready: boolean) => void
  onHealthLoading: (loading: boolean) => void
}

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

export function useWelcomeHealth({ onHealthCheck, onHealthLoading }: UseWelcomeHealthParams) {
  const [checks, setChecks] = useState<HealthChecks | null>(null)
  const [healthLoading, setHealthLoading] = useState(true)
  const [healthError, setHealthError] = useState<string | null>(null)

  useEffect(() => {
    onHealthLoading(true)
    const checkHealth = async () => {
      try {
        const res = await api.get('/api/health/ready')

        const checkObj = extractHealthChecks(res.data)
        if (!checkObj) {
          setHealthError('Health endpoint response missing checks payload')
          setChecks(null)
          onHealthCheck(false)
        } else {
          const setupChecks = omitDaemonHealthChecks(checkObj)
          setChecks(setupChecks)
          setHealthError(buildHealthMessage(setupChecks))
          onHealthCheck(areHealthChecksReady(setupChecks))
        }
      } catch (err: unknown) {
        const resolved = resolveHealthFromError(err)
        setChecks(resolved.checks)
        setHealthError(resolved.error)
        onHealthCheck(resolved.ready)
      } finally {
        setHealthLoading(false)
        onHealthLoading(false)
      }
    }
    void checkHealth()
  }, [onHealthCheck, onHealthLoading])

  return { checks, healthLoading, healthError }
}
