import { describe, it, expect } from 'vitest'
import { VERSION, PRODUCT_NAME } from '../src/project.js'
import {
  PROJECT,
  getCopyrightNotice,
  getFullVersionString,
  getVersionString,
  LEGAL_TEXTS,
} from '../src/project-helpers.js'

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

  it('formats copyright, version strings, and exposes aggregated project metadata', () => {
    expect(getCopyrightNotice()).toContain(String(new Date().getFullYear()))
    expect(getVersionString()).toContain(`v${VERSION}`)
    expect(getFullVersionString()).toContain(`v${VERSION}`)
    expect(LEGAL_TEXTS.disclaimer).toContain(PRODUCT_NAME)
    expect(PROJECT.version).toBe(VERSION)
  })
})
