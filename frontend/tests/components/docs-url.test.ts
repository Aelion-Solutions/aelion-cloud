import { describe, expect, it } from 'vitest'
import { tokenizeUrl } from '@/components/docs/docs-url'

describe('tokenizeUrl', () => {
  it('splits scheme, host, and port', () => {
    expect(tokenizeUrl('http://localhost:8080')).toEqual([
      { kind: 'scheme', value: 'http' },
      { kind: 'sep', value: '://' },
      { kind: 'host', value: 'localhost' },
      { kind: 'sep', value: ':' },
      { kind: 'port', value: '8080' },
    ])
  })

  it('keeps path and query', () => {
    expect(tokenizeUrl('https://example.com/api?x=1')).toEqual([
      { kind: 'scheme', value: 'https' },
      { kind: 'sep', value: '://' },
      { kind: 'host', value: 'example.com' },
      { kind: 'path', value: '/api' },
      { kind: 'query', value: '?x=1' },
    ])
  })

  it('falls back for non-urls', () => {
    expect(tokenizeUrl('not a url')).toEqual([{ kind: 'plain', value: 'not a url' }])
  })
})
