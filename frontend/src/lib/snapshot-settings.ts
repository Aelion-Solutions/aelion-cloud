import type {
  SnapshotOffsiteFormData,
  SnapshotScheduleFormData,
} from '@/types/snapshots'

export interface SnapshotSettingsRestResponse {
  scheduleEnabled: boolean
  intervalMinutes: number
  includeWorlds: boolean
  includeLogs: boolean
  includeCache: boolean
  lastRunAt?: string | null
  offsiteEnabled: boolean
  offsiteTarget?: string | null
  offsiteConfig?: Record<string, unknown>
}

export interface SnapshotSettingsForms {
  schedule: SnapshotScheduleFormData
  offsite: SnapshotOffsiteFormData
}

function offsiteTargetToProvider(target?: string | null): SnapshotOffsiteFormData['provider'] {
  if (target === 's3') return 'S3'
  if (target === 'minio') return 'MinIO'
  return ''
}

function providerToOffsiteTarget(provider: SnapshotOffsiteFormData['provider']): 's3' | 'minio' | null {
  if (provider === 'S3') return 's3'
  if (provider === 'MinIO') return 'minio'
  return null
}

export function flatToSnapshotForms(data: SnapshotSettingsRestResponse): SnapshotSettingsForms {
  const config = data.offsiteConfig ?? {}
  return {
    schedule: {
      enabled: data.scheduleEnabled ?? false,
      intervalMinutes: data.intervalMinutes ?? 1440,
      includeWorlds: data.includeWorlds !== false,
      includeLogs: data.includeLogs ?? false,
      includeCache: data.includeCache ?? false,
    },
    offsite: {
      enabled: data.offsiteEnabled ?? false,
      provider: offsiteTargetToProvider(data.offsiteTarget),
      bucket: typeof config.bucket === 'string' ? config.bucket : '',
      region: typeof config.region === 'string' ? config.region : 'us-east-1',
      endpoint: typeof config.endpoint === 'string' ? config.endpoint : '',
      accessKeyId: typeof config.accessKeyId === 'string' ? config.accessKeyId : '',
      secretAccessKey: '',
    },
  }
}

export function scheduleFormToFlatPayload(form: SnapshotScheduleFormData): Partial<SnapshotSettingsRestResponse> {
  return {
    scheduleEnabled: form.enabled,
    intervalMinutes: form.intervalMinutes,
    includeWorlds: form.includeWorlds,
    includeLogs: form.includeLogs,
    includeCache: form.includeCache,
  }
}

export function offsiteFormToFlatPayload(form: SnapshotOffsiteFormData): Partial<SnapshotSettingsRestResponse> {
  const payload: Partial<SnapshotSettingsRestResponse> = {
    offsiteEnabled: form.enabled,
    offsiteTarget: providerToOffsiteTarget(form.provider),
  }

  if (form.enabled) {
    const config: Record<string, unknown> = {
      bucket: form.bucket,
    }
    if (form.provider === 'S3') {
      config.region = form.region
    }
    if (form.provider === 'MinIO' && form.endpoint) {
      config.endpoint = form.endpoint
    }
    if (form.accessKeyId) {
      config.accessKeyId = form.accessKeyId
    }
    if (form.secretAccessKey) {
      config.secretAccessKey = form.secretAccessKey
    }
    payload.offsiteConfig = config
  }

  return payload
}

export function formatOffsiteTargetLabel(
  enabled: boolean,
  target?: string | null,
  bucket?: string,
): string {
  if (!enabled) return 'Disabled'
  const provider = offsiteTargetToProvider(target)
  const bucketLabel = bucket ? ` (${bucket})` : ''
  return `${provider || target || 'Unknown'}${bucketLabel}`
}
