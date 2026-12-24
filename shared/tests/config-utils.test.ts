import { describe, it, expect } from 'vitest'
import {
  deepMerge,
  freezeConfig,
  getNestedValue,
  parseValue,
  setNestedValue,
  validateConfig,
} from '../src/config/utils.js'

describe('config utils', () => {
  describe('deepMerge', () => {
    it('recursively merges nested plain objects without mutating target', () => {
      const target = {
        app: { name: 'Aelion', debug: false, tags: ['a', 'b'] },
        port: 8080,
        nested: { a: 1, b: 2 },
      }
      const merged = deepMerge(target, {
        app: { debug: true, tags: ['c'] },
        nested: { b: 20 },
      })

      expect(merged).toEqual({
        app: { name: 'Aelion', debug: true, tags: ['c'] },
        port: 8080,
        nested: { a: 1, b: 20 },
      })
      expect(target.app.debug).toBe(false)
      expect(target.nested.b).toBe(2)
    })

    it('skips undefined source properties and replaces null/primitive/array values', () => {
      const target: Record<string, unknown> = {
        keep: 'original',
        nullable: { a: 1 },
        list: [1, 2],
        scalarToObj: 'plain',
      }
      const merged = deepMerge(target, {
        keep: undefined,
        nullable: null,
        list: [3],
        scalarToObj: { nested: true },
      })

      expect(merged).toEqual({
        keep: 'original',
        nullable: null,
        list: [3],
        scalarToObj: { nested: true },
      })
    })
  })

  describe('getNestedValue and setNestedValue', () => {
    it('reads nested values by dot path and returns undefined for missing branches', () => {
      const obj = { server: { http: { port: 8080 } }, empty: null as unknown }
      expect(getNestedValue(obj, 'server.http.port')).toBe(8080)
      expect(getNestedValue(obj, 'server.missing.port')).toBeUndefined()
      expect(getNestedValue(obj, 'empty.key')).toBeUndefined()
    })

    it('creates intermediate objects when setting nested values', () => {
      const obj: Record<string, unknown> = { existing: { a: 1 } }
      const returned = setNestedValue(obj, 'existing.b', 2)
      setNestedValue(obj, 'deep.nested.flag', true)

      expect(returned).toBe(obj)
      expect(obj).toEqual({
        existing: { a: 1, b: 2 },
        deep: { nested: { flag: true } },
      })
    })
  })

  describe('parseValue', () => {
    it('parses number, boolean, array, and string values', () => {
      expect(parseValue('42', 'number')).toBe(42)
      expect(parseValue('true', 'boolean')).toBe(true)
      expect(parseValue('1', 'boolean')).toBe(true)
      expect(parseValue('false', 'boolean')).toBe(false)
      expect(parseValue('0', 'boolean')).toBe(false)
      expect(parseValue('alpha, beta , gamma', 'array')).toEqual(['alpha', 'beta', 'gamma'])
      expect(parseValue('hello', 'string')).toBe('hello')
    })
  })

  describe('validateConfig', () => {
    it('reports valid when all required paths are non-empty (including 0 and false)', () => {
      const cfg = {
        db: { url: 'postgres://localhost/db', pool: 0 },
        features: { auth: false },
      }
      expect(validateConfig(cfg, ['db.url', 'db.pool', 'features.auth'])).toEqual({
        valid: true,
        missing: [],
      })
    })

    it('collects missing, null, and empty-string required paths', () => {
      const cfg = {
        db: { url: '', password: null },
      }
      expect(validateConfig(cfg, ['db.url', 'db.password', 'jwt.secret'])).toEqual({
        valid: false,
        missing: ['db.url', 'db.password', 'jwt.secret'],
      })
    })
  })

  describe('freezeConfig', () => {
    it('recursively freezes nested objects while leaving arrays and nulls intact', () => {
      const cfg = freezeConfig({
        app: { name: 'Aelion', nested: { port: 8080 } },
        tags: ['edge'],
        optional: null as string | null,
      })

      expect(Object.isFrozen(cfg)).toBe(true)
      expect(Object.isFrozen(cfg.app)).toBe(true)
      expect(Object.isFrozen(cfg.app.nested)).toBe(true)
      expect(cfg.tags).toEqual(['edge'])
      expect(cfg.optional).toBeNull()
    })
  })
})
