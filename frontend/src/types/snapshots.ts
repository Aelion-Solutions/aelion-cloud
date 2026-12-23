export const SNAPSHOT_INTERVAL_MIN = 5
export const SNAPSHOT_INTERVAL_MAX = 10080

export interface SnapshotScheduleFormData {
  enabled: boolean
  intervalMinutes: number
  includeWorlds: boolean
  includeLogs: boolean
  includeCache: boolean
}

export interface SnapshotOffsiteFormData {
  enabled: boolean
  provider: 'S3' | 'MinIO' | ''
  bucket: string
  region: string
  endpoint: string
  accessKeyId: string
  secretAccessKey: string
}

export interface RestoreSnapshotFormData {
  createSnapshot: boolean
  autoStart: boolean
}
