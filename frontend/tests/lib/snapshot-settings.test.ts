import { describe, expect, it } from 'vitest'
import {
  flatToSnapshotForms,
  scheduleFormToFlatPayload,
  offsiteFormToFlatPayload,
  formatOffsiteTargetLabel,
} from '@/lib/snapshot-settings'

describe('snapshot-settings mappers', () => {
  it('maps flat REST response to form state', () => {
    const forms = flatToSnapshotForms({
      scheduleEnabled: true,
      intervalMinutes: 60,
      includeWorlds: true,
      includeLogs: true,
      includeCache: false,
      offsiteEnabled: true,
      offsiteTarget: 'minio',
      offsiteConfig: {
        bucket: 'backups',
        endpoint: 'minio.local:9000',
        accessKeyId: 'key-id',
      },
    })

    expect(forms.schedule).toEqual({
      enabled: true,
      intervalMinutes: 60,
      includeWorlds: true,
      includeLogs: true,
      includeCache: false,
    })
    expect(forms.offsite).toMatchObject({
      enabled: true,
      provider: 'MinIO',
      bucket: 'backups',
      endpoint: 'minio.local:9000',
      accessKeyId: 'key-id',
      secretAccessKey: '',
    })
  })

  it('maps schedule form to flat PUT payload', () => {
    expect(
      scheduleFormToFlatPayload({
        enabled: false,
        intervalMinutes: 120,
        includeWorlds: false,
        includeLogs: true,
        includeCache: true,
      }),
    ).toEqual({
      scheduleEnabled: false,
      intervalMinutes: 120,
      includeWorlds: false,
      includeLogs: true,
      includeCache: true,
    })
  })

  it('maps offsite form to flat PUT payload with provider conversion', () => {
    expect(
      offsiteFormToFlatPayload({
        enabled: true,
        provider: 'S3',
        bucket: 'my-bucket',
        region: 'eu-west-1',
        endpoint: '',
        accessKeyId: 'AKIA',
        secretAccessKey: 'secret',
      }),
    ).toEqual({
      offsiteEnabled: true,
      offsiteTarget: 's3',
      offsiteConfig: {
        bucket: 'my-bucket',
        region: 'eu-west-1',
        accessKeyId: 'AKIA',
        secretAccessKey: 'secret',
      },
    })
  })

  it('formats offsite status label', () => {
    expect(formatOffsiteTargetLabel(false)).toBe('Disabled')
    expect(formatOffsiteTargetLabel(true, 's3', 'prod-backups')).toBe('S3 (prod-backups)')
  })
})
