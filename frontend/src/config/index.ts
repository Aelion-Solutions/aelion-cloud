/**
 * AELION CLOUD - FRONTEND CONFIGURATION
 * =====================================
 * 
 * This is the central configuration file for the frontend application.
 * All configurable values should be defined here with sensible defaults.
 * 
 * CUSTOMIZATION:
 * - Environment variables (prefixed with NEXT_PUBLIC_) override defaults
 * - For build-time constants, modify the defaults below
 * - For runtime configuration, use environment variables
 * 
 * ENVIRONMENT VARIABLE NAMING:
 * - All frontend env vars must be prefixed with NEXT_PUBLIC_
 * - Use SCREAMING_SNAKE_CASE: NEXT_PUBLIC_API_URL
 * - Nested values use double underscore: NEXT_PUBLIC_CONNECTION__HEALTH_CHECK_INTERVAL
 */

import type { FrontendConfig, DeepPartial } from '@aelion/shared'
import { VERSION, PRODUCT_NAME_SHORT, PRODUCT_DESCRIPTION } from '@aelion/shared'

type FrontendTheme = FrontendConfig['ui']['defaultTheme']

function getEnvTheme(key: string): FrontendTheme | undefined {
  const value = getEnvString(key, '')
  return value === 'light' || value === 'dark' || value === 'system' ? value : undefined
}

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function getDefaultBackendOrigin(): string {
  if (typeof window !== 'undefined') {
    if (window.location.protocol === 'https:') {
      return window.location.origin
    }

    const hostname = window.location.hostname
    if (hostname === 'localhost' || hostname === '127.0.0.1') {
      return ''
    }

    return window.location.origin
  }

  return ''
}

const defaults: FrontendConfig = {
  app: {
    name: PRODUCT_NAME_SHORT,
    description: PRODUCT_DESCRIPTION,
    version: VERSION,
  },
  
  api: {
    baseUrl: getDefaultBackendOrigin(),
    timeout: 30000, // 30 seconds
  },

  rpcUrl: '/rpc',
  
  connection: {
    healthCheckIntervalConnected: 90000,   // 90 seconds when healthy
    healthCheckIntervalDisconnected: 5000, // 5 seconds when trying to reconnect
    healthCheckIntervalError: 10000,       // 10 seconds in error state
    healthCheckTimeout: 8000,              // 8 second timeout for health checks
    failuresBeforeError: 5,                // Show error state after 5 failures
    autoRetryEnabled: true,
  },
  
  ui: {
    defaultTheme: 'system',
    allowThemeSwitch: true,
    toastPosition: 'top-right',
    consoleBufferSize: 1000,
  },
  
  features: {
    registration: false,        // Disabled by default for security
    fileManager: true,
    templates: true,
    multiNode: true,
    auditLog: true,
    branding: true,
  },
  
  dev: {
    debug: false,
    showQueryDevtools: false,
    logApiRequests: false,
  },
}

function getEnvString(key: string, fallback: string): string {
  if (typeof window === 'undefined') {
    // Server-side
    return process.env[key] ?? fallback
  }
  // Client-side - only NEXT_PUBLIC_ vars are available
  return (process.env[key] as string) ?? fallback
}

function getEnvNumber(key: string, fallback: number): number {
  const value = getEnvString(key, '')
  if (!value) return fallback
  const parsed = Number.parseInt(value, 10)
  return Number.isNaN(parsed) ? fallback : parsed
}

function getEnvBoolean(key: string, fallback: boolean): boolean {
  const value = getEnvString(key, '')
  if (!value) return fallback
  return value === 'true' || value === '1'
}

function loadConfig(): FrontendConfig {
  const envOverrides: DeepPartial<FrontendConfig> = {
    app: {
      name: getEnvString('NEXT_PUBLIC_APP_NAME', '') || undefined,
      version: getEnvString('NEXT_PUBLIC_APP_VERSION', '') || undefined,
    },
    
    api: {
      baseUrl: getEnvString('NEXT_PUBLIC_API_URL', '') || undefined,
      timeout: getEnvNumber('NEXT_PUBLIC_API_TIMEOUT', 0) || undefined,
    },

    rpcUrl: getEnvString('NEXT_PUBLIC_RPC_URL', '') || undefined,
    
    connection: {
      healthCheckIntervalConnected: getEnvNumber('NEXT_PUBLIC_CONNECTION_HEALTH_INTERVAL_CONNECTED', 0) || undefined,
      healthCheckIntervalDisconnected: getEnvNumber('NEXT_PUBLIC_CONNECTION_HEALTH_INTERVAL_DISCONNECTED', 0) || undefined,
      healthCheckIntervalError: getEnvNumber('NEXT_PUBLIC_CONNECTION_HEALTH_INTERVAL_ERROR', 0) || undefined,
      healthCheckTimeout: getEnvNumber('NEXT_PUBLIC_CONNECTION_HEALTH_TIMEOUT', 0) || undefined,
      failuresBeforeError: getEnvNumber('NEXT_PUBLIC_CONNECTION_FAILURES_BEFORE_ERROR', 0) || undefined,
      autoRetryEnabled: process.env.NEXT_PUBLIC_CONNECTION_AUTO_RETRY !== undefined 
        ? getEnvBoolean('NEXT_PUBLIC_CONNECTION_AUTO_RETRY', true) 
        : undefined,
    },
    
    ui: {
      defaultTheme: getEnvTheme('NEXT_PUBLIC_UI_DEFAULT_THEME'),
      allowThemeSwitch: process.env.NEXT_PUBLIC_UI_ALLOW_THEME_SWITCH !== undefined
        ? getEnvBoolean('NEXT_PUBLIC_UI_ALLOW_THEME_SWITCH', true)
        : undefined,
      consoleBufferSize: getEnvNumber('NEXT_PUBLIC_UI_CONSOLE_BUFFER_SIZE', 0) || undefined,
    },
    
    features: {
      registration: process.env.NEXT_PUBLIC_FEATURE_REGISTRATION !== undefined
        ? getEnvBoolean('NEXT_PUBLIC_FEATURE_REGISTRATION', false)
        : undefined,
      fileManager: process.env.NEXT_PUBLIC_FEATURE_FILE_MANAGER !== undefined
        ? getEnvBoolean('NEXT_PUBLIC_FEATURE_FILE_MANAGER', true)
        : undefined,
      templates: process.env.NEXT_PUBLIC_FEATURE_TEMPLATES !== undefined
        ? getEnvBoolean('NEXT_PUBLIC_FEATURE_TEMPLATES', true)
        : undefined,
      multiNode: process.env.NEXT_PUBLIC_FEATURE_MULTI_NODE !== undefined
        ? getEnvBoolean('NEXT_PUBLIC_FEATURE_MULTI_NODE', true)
        : undefined,
      auditLog: process.env.NEXT_PUBLIC_FEATURE_AUDIT_LOG !== undefined
        ? getEnvBoolean('NEXT_PUBLIC_FEATURE_AUDIT_LOG', true)
        : undefined,
      branding: process.env.NEXT_PUBLIC_FEATURE_BRANDING !== undefined
        ? getEnvBoolean('NEXT_PUBLIC_FEATURE_BRANDING', true)
        : undefined,
    },
    
    dev: {
      debug: process.env.NEXT_PUBLIC_DEBUG !== undefined
        ? getEnvBoolean('NEXT_PUBLIC_DEBUG', false)
        : undefined,
      showQueryDevtools: process.env.NEXT_PUBLIC_SHOW_QUERY_DEVTOOLS !== undefined
        ? getEnvBoolean('NEXT_PUBLIC_SHOW_QUERY_DEVTOOLS', false)
        : undefined,
      logApiRequests: process.env.NEXT_PUBLIC_LOG_API_REQUESTS !== undefined
        ? getEnvBoolean('NEXT_PUBLIC_LOG_API_REQUESTS', false)
        : undefined,
    },
  }
  
  // Deep merge defaults with env overrides
  const merged = deepMerge(defaults, envOverrides)

  return {
    ...merged,
    rpcUrl: merged.rpcUrl
      ? merged.rpcUrl.replace(/\/$/, '')
      : '/rpc',
  }
}

// Simple deep merge for this file (to avoid import issues)
function deepMerge<T>(target: T, source: DeepPartial<T>): T {
  const result = { ...(target as Record<string, unknown>) }
  const sourceRecord = source as Record<string, unknown>
  const targetRecord = target as Record<string, unknown>
  
  for (const key in sourceRecord) {
    const sourceValue = sourceRecord[key]
    const targetValue = targetRecord[key]
    
    if (sourceValue === undefined) continue
    
    if (
      isPlainObject(sourceValue) &&
      isPlainObject(targetValue)
    ) {
      result[key] = deepMerge(targetValue, sourceValue as DeepPartial<typeof targetValue>)
    } else {
      result[key] = sourceValue
    }
  }
  
  return result as T
}

/**
 * The main configuration object for the frontend.
 * Import this wherever you need config values:
 * 
 * ```ts
 * import { config } from '@/config'
 * 
 * const apiUrl = config.api.baseUrl
 * ```
 */
export const config: Readonly<FrontendConfig> = Object.freeze(loadConfig())

// Type exports
export type { FrontendConfig }
