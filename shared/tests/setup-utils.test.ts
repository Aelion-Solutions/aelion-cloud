import { describe, it, expect } from 'vitest'
import { inferSetupUrls } from '../src/utils/setup-utils.js'

describe('inferSetupUrls', () => {
  it('returns the same origin for both advertised URLs', () => {
    expect(inferSetupUrls('https://panel.example.com')).toEqual({
      frontendUrl: 'https://panel.example.com',
      backendUrl: 'https://panel.example.com',
    })
  })

  it('maps localhost:3000 Next HMR to the panel on :8080', () => {
    expect(inferSetupUrls('http://localhost:3000')).toEqual({
      frontendUrl: 'http://localhost:8080',
      backendUrl: 'http://localhost:8080',
    })
    expect(inferSetupUrls('http://127.0.0.1:3000')).toEqual({
      frontendUrl: 'http://127.0.0.1:8080',
      backendUrl: 'http://127.0.0.1:8080',
    })
  })

  it('keeps combined panel origin on :8080', () => {
    expect(inferSetupUrls('http://localhost:8080')).toEqual({
      frontendUrl: 'http://localhost:8080',
      backendUrl: 'http://localhost:8080',
    })
  })
})
