import { randomUuid } from '@/lib/random-uuid'

const IDEMPOTENCY_WINDOW_MS = 10_000

interface CacheEntry {
  key: string
  expiresAt: number
}

const cache = new Map<string, CacheEntry>()

function generateKey(): string {
  return randomUuid()
}

function cleanupExpired(now: number): void {
  for (const [scope, entry] of cache.entries()) {
    if (entry.expiresAt <= now) {
      cache.delete(scope)
    }
  }
}

export function getIdempotencyKey(scope: string): string {
  const now = Date.now()
  cleanupExpired(now)

  const existing = cache.get(scope)
  if (existing && existing.expiresAt > now) {
    return existing.key
  }

  const key = generateKey()
  cache.set(scope, { key, expiresAt: now + IDEMPOTENCY_WINDOW_MS })
  return key
}

export function clearIdempotencyKey(scope: string): void {
  cache.delete(scope)
}
