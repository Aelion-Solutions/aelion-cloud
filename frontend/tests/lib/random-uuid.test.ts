import { afterEach, describe, expect, it, vi } from 'vitest'
import { randomUuid } from '@/lib/random-uuid'

describe('randomUuid', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('uses crypto.randomUUID when present', () => {
    const randomUUID = vi.fn(() => '11111111-2222-4333-8444-555555555555')
    vi.stubGlobal('crypto', {
      randomUUID,
      getRandomValues: crypto.getRandomValues.bind(crypto),
    })
    expect(randomUuid()).toBe('11111111-2222-4333-8444-555555555555')
    expect(randomUUID).toHaveBeenCalledTimes(1)
  })

  it('falls back to RFC 4122 v4 via getRandomValues', () => {
    const getRandomValues = vi.fn((bytes: Uint8Array) => {
      bytes.set(Uint8Array.from({ length: bytes.length }, (_, i) => i))
      return bytes
    })
    vi.stubGlobal('crypto', { getRandomValues })
    expect(randomUuid()).toBe('00010203-0405-4607-8809-0a0b0c0d0e0f')
  })
})
