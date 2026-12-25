/**
 * Shared Configuration Utilities
 * 
 * Helper functions for working with configuration objects.
 */

import { DeepPartial } from './types.js'

/**
 * Deep merge two objects, with source overriding target
 */
export function deepMerge<T extends Record<string, any>>(target: T, source: DeepPartial<T>): T {
  const result: Record<string, any> = { ...target }
  
  for (const key in source) {
    const sourceValue = source[key]
    const targetValue = target[key]
    
    if (sourceValue === undefined) continue
    
    if (
      sourceValue !== null &&
      typeof sourceValue === 'object' &&
      !Array.isArray(sourceValue) &&
      targetValue !== null &&
      typeof targetValue === 'object' &&
      !Array.isArray(targetValue)
    ) {
      result[key] = deepMerge(targetValue, sourceValue as any)
    } else {
      result[key] = sourceValue as any
    }
  }
  
  return result as T
}

/**
 * Get a nested value from an object using dot notation
 */
export function getNestedValue<T>(obj: T, path: string): any {
  return path.split('.').reduce((current: any, key) => current?.[key], obj)
}

/**
 * Set a nested value in an object using dot notation
 */
export function setNestedValue<T extends Record<string, any>>(obj: T, path: string, value: any): T {
  const keys = path.split('.')
  const lastKey = keys.pop()!
  const target = keys.reduce((current: any, key) => {
    if (!(key in current)) current[key] = {}
    return current[key]
  }, obj)
  target[lastKey] = value
  return obj
}

/**
 * Parse a string value to the appropriate type
 */
export function parseValue(value: string, type: 'string' | 'number' | 'boolean' | 'array'): any {
  switch (type) {
    case 'number':
      return Number.parseInt(value, 10)
    case 'boolean':
      return value === 'true' || value === '1'
    case 'array':
      return value.split(',').map(s => s.trim())
    default:
      return value
  }
}

/**
 * Validate that all required config values are present
 */
export function validateConfig<T extends Record<string, any>>(
  config: T, 
  required: string[]
): { valid: boolean; missing: string[] } {
  const missing: string[] = []
  
  for (const path of required) {
    const value = getNestedValue(config, path)
    if (value === undefined || value === null || value === '') {
      missing.push(path)
    }
  }
  
  return { valid: missing.length === 0, missing }
}

/**
 * Create a frozen (immutable) config object
 */
export function freezeConfig<T extends Record<string, any>>(config: T): Readonly<T> {
  return Object.freeze(
    Object.keys(config).reduce((acc, key) => {
      const value = (config as any)[key]
      ;(acc as any)[key] = value !== null && typeof value === 'object' && !Array.isArray(value)
        ? freezeConfig(value)
        : value
      return acc
    }, {} as T)
  )
}
