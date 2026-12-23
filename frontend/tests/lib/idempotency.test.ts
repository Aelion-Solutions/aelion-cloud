import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

describe('idempotency keys', () => {
  beforeEach(() => {
    vi.resetModules()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('returns a UUID from crypto.randomUUID and reuses it within the window', async () => {
    const randomUUID = vi.fn(() => '11111111-2222-4333-8444-555555555555')
    vi.stubGlobal('crypto', {
      randomUUID,
      getRandomValues: crypto.getRandomValues.bind(crypto),
    })

    const { getIdempotencyKey, clearIdempotencyKey } = await import('@/lib/idempotency')
    clearIdempotencyKey('servers:create')

    const first = getIdempotencyKey('servers:create')
    const second = getIdempotencyKey('servers:create')

    expect(first).toBe('11111111-2222-4333-8444-555555555555')
    expect(second).toBe(first)
    expect(randomUUID).toHaveBeenCalledTimes(1)
  })

  it('falls back to RFC 4122 v4 when randomUUID is unavailable', async () => {
    const getRandomValues = vi.fn((bytes: Uint8Array) => {
      bytes.set(Uint8Array.from({ length: bytes.length }, (_, i) => i))
      return bytes
    })
    vi.stubGlobal('crypto', { getRandomValues })

    const { getIdempotencyKey, clearIdempotencyKey } = await import('@/lib/idempotency')
    clearIdempotencyKey('servers:action:1:start')

    const key = getIdempotencyKey('servers:action:1:start')

    expect(getRandomValues).toHaveBeenCalledTimes(1)
    expect(key).toBe('00010203-0405-4607-8809-0a0b0c0d0e0f')
  })

  it('throws when no secure RNG is available', async () => {
    vi.stubGlobal('crypto', {})

    const { getIdempotencyKey, clearIdempotencyKey } = await import('@/lib/idempotency')
    clearIdempotencyKey('scope')

    expect(() => getIdempotencyKey('scope')).toThrow('Secure random generator unavailable')
  })

  it('does not use Math.random for key generation', async () => {
    const mathRandom = vi.spyOn(Math, 'random')
    const { getIdempotencyKey, clearIdempotencyKey } = await import('@/lib/idempotency')
    clearIdempotencyKey('no-math-random')

    getIdempotencyKey('no-math-random')

    expect(mathRandom).not.toHaveBeenCalled()
  })
})
