import { describe, it, expect } from 'vitest'
import { VERSION, PRODUCT_NAME } from '../src/project.js'

describe('project metadata', () => {
  it('has a version', () => {
    expect(VERSION).toBeTruthy()
    expect(typeof VERSION).toBe('string')
    expect(VERSION).toMatch(/^\d+\.\d+\.\d+/)
  })

  it('has a project name', () => {
    expect(PRODUCT_NAME).toBeTruthy()
    expect(typeof PRODUCT_NAME).toBe('string')
  })
})
