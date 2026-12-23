/** Backend health + mail settings shapes (not protobuf). */

export interface MailSettings {
  enabled: boolean
  host: string
  port: number
  secure: boolean
  user: string
  password: string
  from: string
}

export interface StatusIssue {
  severity: string
  message: string
  detail?: string
}

export interface SystemMemoryUsage {
  process: MemoryUsageMetric
  system: MemoryUsageMetric
}

export interface MemoryUsageMetric {
  used: number
  total: number
  percentage: number
  label?: string
}

export interface SystemServerInfo {
  hostname: string
  platform: string
  arch: string
  cpus: number
  cpuModel: string
  osType?: string
  osRelease: string
  nodeEnv?: string
}

export interface SystemHealth {
  status: string
  statusIssues: StatusIssue[]
  uptime: number
  version: string
  /** Go runtime version (JSON key retained as nodeVersion for API compatibility). */
  nodeVersion: string
  memoryUsage: SystemMemoryUsage
  serverInfo: SystemServerInfo
}
