import { describe, it, expect } from 'vitest'
import {
  ServerSoftware,
  ServerStatus,
} from '../src/generated/aelion/cloud/v2/types/server_pb.js'
import { JobStatus, JobType } from '../src/generated/aelion/cloud/v2/types/job_pb.js'
import {
  formatJobStatusLabel,
  formatJobTypeLabel,
  formatServerStatusLabel,
  GROUP_MODE_OPTIONS_STRINGS,
  GROUP_SCALE_ACTION_OPTIONS_STRINGS,
  GROUP_STATUS_OPTIONS_STRINGS,
  isProvisioningServerStatus,
  JOB_STATUS_OPTIONS_STRINGS,
  JOB_TYPE_OPTIONS_STRINGS,
  PERSISTED_NODE_STATUS_OPTIONS_STRINGS,
  PLAYER_DISTRIBUTION_STRATEGY_OPTIONS_STRINGS,
  PROXY_RELATION_ROLE_OPTIONS_STRINGS,
  PROXY_SERVER_SOFTWARE,
  SCALING_METRIC_OPTIONS_STRINGS,
  SERVER_ACCESS_LEVEL_OPTIONS_STRINGS,
  SERVER_SOFTWARE_OPTIONS_STRINGS,
  SERVER_TYPE_OPTIONS_STRINGS,
  STATIC_TEMPLATE_POLICY_OPTIONS_STRINGS,
  TEMPLATE_CATEGORY_OPTIONS_STRINGS,
} from '../src/enum-ui.js'

describe('enum-ui helpers', () => {
  it('formats server status labels from wire strings and proto enums', () => {
    expect(formatServerStatusLabel('running')).toBe('Running')
    expect(formatServerStatusLabel('provisioning')).toBe('Provisioning')
    expect(formatServerStatusLabel('custom_status')).toBe('custom_status')

    expect(formatServerStatusLabel(ServerStatus.STARTING)).toBe('Starting')
    expect(formatServerStatusLabel(ServerStatus.CRASHED)).toBe('Crashed')
    expect(formatServerStatusLabel(ServerStatus.UNSPECIFIED)).toBe('Stopped')
  })

  it('detects provisioning server status across string, raw status, and enum inputs', () => {
    expect(isProvisioningServerStatus(ServerStatus.STARTING, 'provisioning')).toBe(true)
    expect(isProvisioningServerStatus(ServerStatus.STARTING, 'PROVISIONING')).toBe(true)
    expect(isProvisioningServerStatus(ServerStatus.PROVISIONING)).toBe(true)
    expect(isProvisioningServerStatus('provisioning')).toBe(true)
    expect(isProvisioningServerStatus('PROVISIONING')).toBe(true)
    expect(isProvisioningServerStatus(ServerStatus.RUNNING, 'running')).toBe(false)
    expect(isProvisioningServerStatus('stopped')).toBe(false)
  })

  it('formats job status labels from wire strings and proto enums', () => {
    expect(formatJobStatusLabel('pending')).toBe('Pending')
    expect(formatJobStatusLabel('completed')).toBe('Completed')
    expect(formatJobStatusLabel('unknown_state')).toBe('unknown_state')

    expect(formatJobStatusLabel(JobStatus.PROCESSING)).toBe('Processing')
    expect(formatJobStatusLabel(JobStatus.FAILED)).toBe('Failed')
    expect(formatJobStatusLabel(JobStatus.CANCELLED)).toBe('Cancelled')
  })

  it('formats job type labels from wire strings and proto enums', () => {
    expect(formatJobTypeLabel('server.start')).toBe('Start Server')
    expect(formatJobTypeLabel('plugin.prefetch')).toBe('Prefetch Plugin')
    expect(formatJobTypeLabel('custom.job')).toBe('custom.job')

    expect(formatJobTypeLabel(JobType.SERVER_BACKUP)).toBe('Backup Server')
    expect(formatJobTypeLabel(JobType.GROUP_TEMPLATE_ROLLOUT)).toBe('Group Template Rollout')
  })

  it('exposes consistent UI option lists', () => {
    expect(PROXY_SERVER_SOFTWARE).toEqual([ServerSoftware.VELOCITY, ServerSoftware.BUNGEECORD])
    expect(SERVER_SOFTWARE_OPTIONS_STRINGS).toContain('paper')
    expect(SERVER_TYPE_OPTIONS_STRINGS).toContain('proxy')
    expect(PLAYER_DISTRIBUTION_STRATEGY_OPTIONS_STRINGS).toContain('balance')
    expect(SCALING_METRIC_OPTIONS_STRINGS).toContain('utilization')
    expect(TEMPLATE_CATEGORY_OPTIONS_STRINGS).toContain('lobby')
    expect(GROUP_STATUS_OPTIONS_STRINGS).toContain('active')
    expect(STATIC_TEMPLATE_POLICY_OPTIONS_STRINGS).toContain('enforce')
    expect(GROUP_SCALE_ACTION_OPTIONS_STRINGS).toContain('scale_up')
    expect(GROUP_MODE_OPTIONS_STRINGS).toEqual(['static', 'autoscaled'])
    expect(PROXY_RELATION_ROLE_OPTIONS_STRINGS).toContain('backend')
    expect(SERVER_ACCESS_LEVEL_OPTIONS_STRINGS).toContain('owner')
    expect(PERSISTED_NODE_STATUS_OPTIONS_STRINGS).toEqual(['maintenance', 'error'])
    expect(JOB_TYPE_OPTIONS_STRINGS).toContain('server.start')
    expect(JOB_STATUS_OPTIONS_STRINGS).toContain('completed')
  })
})
