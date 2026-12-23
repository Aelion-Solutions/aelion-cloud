/**
 * Shared Configuration Types
 * 
 * These types define the structure for all configurable values across Aelion Cloud.
 * Each app has its own config file that implements the relevant interfaces.
 */

// ============================================================================
// FRONTEND CONFIG
// ============================================================================

export interface FrontendConfig {
  /** Application metadata */
  app: {
    /** Application name shown in UI */
    name: string
    /** Application description for meta tags */
    description: string
    /** Version string */
    version: string
  }
  
  /** API connection settings */
  api: {
    /** Backend API base URL */
    baseUrl: string
    /** Request timeout in milliseconds */
    timeout: number
  }
  
  /** Connect-RPC base URL (usually same as API) */
  rpcUrl: string
  
  /** Connection health monitoring */
  connection: {
    /** Health check interval when connected (ms) */
    healthCheckIntervalConnected: number
    /** Health check interval when disconnected (ms) */
    healthCheckIntervalDisconnected: number
    /** Health check interval when in error state (ms) */
    healthCheckIntervalError: number
    /** Request timeout for health checks (ms) */
    healthCheckTimeout: number
    /** Number of failures before showing error state */
    failuresBeforeError: number
    /** Enable auto-retry on connection loss */
    autoRetryEnabled: boolean
  }
  
  /** UI/UX settings */
  ui: {
    /** Default theme: 'light' | 'dark' | 'system' */
    defaultTheme: 'light' | 'dark' | 'system'
    /** Enable theme switching */
    allowThemeSwitch: boolean
    /** Toast notification position */
    toastPosition: 'top-left' | 'top-right' | 'top-center' | 'bottom-left' | 'bottom-right' | 'bottom-center'
    /** Console scroll buffer size (lines) */
    consoleBufferSize: number
  }
  
  /** Feature flags */
  features: {
    /** Enable user registration */
    registration: boolean
    /** Enable file manager */
    fileManager: boolean
    /** Enable server templates */
    templates: boolean
    /** Enable multi-node support */
    multiNode: boolean
    /** Enable audit logging view */
    auditLog: boolean
    /** Enable branding customization */
    branding: boolean
  }
  
  /** Developer/debug settings */
  dev: {
    /** Enable debug mode (extra logging) */
    debug: boolean
    /** Show React Query devtools */
    showQueryDevtools: boolean
    /** Log API requests to console */
    logApiRequests: boolean
  }
}

// ============================================================================
// BACKEND CONFIG
// ============================================================================

export interface BackendConfig {
  /** Server settings */
  server: {
    /** HTTP port */
    port: number
    /** Environment: 'development' | 'production' | 'test' */
    env: 'development' | 'production' | 'test'
    /** Trust proxy (for reverse proxy setups) */
    trustProxy: boolean
  }
  
  /** Database settings */
  database: {
    /** PostgreSQL connection URL */
    url: string
    /** Database client (always 'pg' for PostgreSQL) */
    client: 'pg'
    /** Enable query logging */
    logging: boolean
  }

  /** Redis cache settings (required for production) */
  redis: {
    /** Redis connection URL */
    url: string
    /** Enable Redis (if false, falls back to in-memory cache) */
    enabled: boolean
  }
  
  /** JWT authentication */
  jwt: {
    /** Access token secret */
    secret: string
    /** Refresh token secret */
    refreshSecret: string
    /** Access token expiry */
    expiresIn: string
    /** Refresh token expiry */
    refreshExpiresIn: string
  }
  
  /** CORS settings */
  cors: {
    /** Allowed origins (array or '*') */
    origins: string[]
    /** Allow credentials */
    credentials: boolean
  }
  
  /** Daemon Connect-RPC server (backend listens; daemons connect outbound) */
  daemon: {
    /** Port the backend binds for inbound daemon Connect-RPC sessions */
    rpcPort: number
    /** Timeout for daemon control requests (ms) */
    timeout: number
    /** Bind address for daemon HTTP/2 RPC (cleartext h2c or TLS) */
    rpcBindHost: string
    /** Allow cleartext h2c on all interfaces (isolated Docker networks only) */
    rpcAllowCleartext: boolean
    /** Optional TLS for direct encrypted daemon RPC (no reverse proxy) */
    rpcTls?: {
      certPath: string
      keyPath: string
      caPath?: string
    }
  }
  
  /** Logging settings */
  logging: {
    /** Log level: 'debug' | 'info' | 'warn' | 'error' */
    level: 'debug' | 'info' | 'warn' | 'error'
    /** Log to file */
    file: boolean
    /** Log file path */
    filePath: string
    /** Max log file size (MB) */
    maxFileSize: number
    /** Max number of log files to keep */
    maxFiles: number
  }
  
  /** File upload settings */
  uploads: {
    /** Upload directory path */
    path: string
    /** Max file size (bytes) */
    maxFileSize: number
    /** Allowed avatar file types */
    avatarTypes: string[]
    /** Max avatar dimensions (pixels) */
    avatarMaxDimension: number
  }
  
  /** Rate limiting */
  rateLimit: {
    /** Enable rate limiting */
    enabled: boolean
    /** Window duration (ms) */
    windowMs: number
    /** Max requests per window */
    maxRequests: number
  }
  
  /** Minecraft server defaults */
  minecraft: {
    /** Default Java executable path */
    defaultJavaPath: string
    /** Default server memory (MB) */
    defaultMemory: number
    /** Maximum allowed memory (MB) */
    maxMemory: number
    /** Server startup timeout (ms) */
    startupTimeout: number
    /** Graceful shutdown timeout (ms) */
    shutdownTimeout: number
  }
  
  /** Security settings */
  security: {
    /** Bcrypt salt rounds */
    bcryptRounds: number
    /** Minimum password length */
    minPasswordLength: number
    /** Require password complexity */
    requirePasswordComplexity: boolean
    /** Session timeout (ms) */
    sessionTimeout: number
  }

  /** Email settings */
  email: {
    /** SMTP server hostname */
    smtpHost: string
    /** SMTP server port */
    smtpPort: number
    /** Use TLS/SSL */
    smtpSecure: boolean
    /** SMTP username (optional) */
    smtpUser: string
    /** SMTP password (optional) */
    smtpPass: string
    /** From email address */
    smtpFrom: string
  }
}

// ============================================================================
// DAEMON CONFIG
// ============================================================================

export interface DaemonAppConfig {
  /** Node identification */
  node: {
    /** Unique node ID (auto-generated if empty) */
    id: string
    /** Human-readable node name */
    name: string
    /** Node location/description */
    location: string
  }
  
  /** API connection */
  api: {
    /** Backend API URL */
    url: string
    /** Connection timeout (ms) */
    timeout: number
  }
  
  /** File paths */
  paths: {
    /** Server installations directory */
    servers: string
    /** Template storage directory */
    templates: string
    /** Log files directory */
    logs: string
    /** Backup storage directory */
    backups: string
  }
  
  /** Java settings */
  java: {
    /** Default Java executable */
    defaultPath: string
    /** Auto-detect Java installations */
    autoDetect: boolean
  }
  
  /** Heartbeat/health reporting */
  heartbeat: {
    /** Heartbeat interval (ms) */
    interval: number
    /** Timeout before marking as offline (ms) */
    timeout: number
  }
  
  /** Resource limits */
  resources: {
    /** Available CPU cores */
    cpuCores: number
    /** Available memory (MB) */
    memory: number
    /** Available disk space (MB) */
    disk: number
    /** CPU usage warning threshold (%) */
    cpuWarningThreshold: number
    /** Memory usage warning threshold (%) */
    memoryWarningThreshold: number
    /** Disk usage warning threshold (%) */
    diskWarningThreshold: number
  }
  
  /** Console streaming */
  console: {
    /** Max lines to buffer */
    bufferSize: number
    /** Flush interval (ms) */
    flushInterval: number
  }
  
  /** Backup settings */
  backups: {
    /** Enable automatic backups */
    autoBackup: boolean
    /** Backup interval (ms) */
    interval: number
    /** Max backups to keep per server */
    maxBackups: number
    /** Compress backups */
    compress: boolean
  }
}

// ============================================================================
// HELPER TYPES
// ============================================================================

/** Deep partial type for config overrides */
export type DeepPartial<T> = {
  [P in keyof T]?: T[P] extends object ? DeepPartial<T[P]> : T[P]
}

/** Extract environment variable mapping */
export type EnvMapping<T> = {
  [K in keyof T]: T[K] extends object 
    ? EnvMapping<T[K]> 
    : string // env var name
}
