import { describe, expect, it } from 'vitest'
import { create } from '@bufbuild/protobuf'
import { timestampFromDate } from '@bufbuild/protobuf/wkt'
import {
  JobSchema,
  JobType,
  JobStatus as V2JobStatus,
  LogEntrySchema,
  LogLevel,
  LogSource,
  ServerStatsSchema,
  type Job,
  type LogEntry,
  type ServerStats,
} from '@aelion/shared'
import { logEntryToSystemLog, protoJobToPanelJob, serverStatsToPoint } from '@/lib/rpc'

describe('protoJobToPanelJob', () => {
  it('maps tracking job payloads the jobs drawer expects', () => {
    const createdAt = timestampFromDate(new Date('2026-06-24T10:00:00Z'))
    const completedAt = timestampFromDate(new Date('2026-06-24T10:05:00Z'))

    const panelJob = protoJobToPanelJob(create(JobSchema, {
      id: 'job-1',
      type: JobType.SERVER_START,
      status: V2JobStatus.PROCESSING,
      progress: 42,
      result: JSON.stringify({ stage: 'start_requested', serverId: 'srv-1', action: 'start' }),
      resourceType: 'server',
      resourceId: 'srv-1',
      createdAt,
      completedAt,
      createdBy: 'user-1',
      attempts: 1,
      maxAttempts: 1,
      queueName: 'jobs.tracking',
    }) as Job)

    expect(panelJob).toMatchObject({
      id: 'job-1',
      type: 'server.start',
      progress: 42,
      resourceType: 'server',
      resourceId: 'srv-1',
      createdBy: 'user-1',
      result: { stage: 'start_requested', serverId: 'srv-1', action: 'start' },
    })
    expect(panelJob.createdAt).toBe('2026-06-24T10:00:00.000Z')
    expect(panelJob.completedAt).toBe('2026-06-24T10:05:00.000Z')
  })

  it('maps deploy tracking jobs used during server creation', () => {
    const panelJob = protoJobToPanelJob(create(JobSchema, {
      id: 'job-deploy',
      type: JobType.SERVER_DEPLOY,
      status: V2JobStatus.PROCESSING,
      progress: 60,
      result: JSON.stringify({ stage: 'provisioning', serverId: 'srv-new' }),
      attempts: 1,
      maxAttempts: 1,
      queueName: 'jobs.tracking',
    }) as Job)

    expect(panelJob.type).toBe('server.deploy')
    expect(panelJob.result).toEqual({ stage: 'provisioning', serverId: 'srv-new' })
  })

  it('keeps non-JSON daemon errors readable in the drawer', () => {
    const panelJob = protoJobToPanelJob(create(JobSchema, {
      id: 'job-2',
      type: JobType.SERVER_STOP,
      status: V2JobStatus.FAILED,
      progress: 0,
      result: 'Node unavailable for stop',
      error: 'Node unavailable for stop',
      attempts: 1,
      maxAttempts: 1,
      queueName: 'jobs.tracking',
    }) as Job)

    expect(panelJob.type).toBe('server.stop')
    expect(panelJob.result).toBe('Node unavailable for stop')
    expect(panelJob.error).toBe('Node unavailable for stop')
  })

  it('survives legacy double-encoded progress payloads from the API', () => {
    const onceEncoded = JSON.stringify({ stage: 'start_requested', action: 'start' })
    const doubleEncoded = JSON.stringify(onceEncoded)

    const panelJob = protoJobToPanelJob(create(JobSchema, {
      id: 'job-legacy',
      type: JobType.SERVER_START,
      status: V2JobStatus.PROCESSING,
      progress: 20,
      result: doubleEncoded,
      attempts: 1,
      maxAttempts: 1,
      queueName: 'jobs.tracking',
    }) as Job)

    // First parse only - still a JSON string, not an object.
    expect(panelJob.result).toBe(onceEncoded)
  })
})

describe('logEntryToSystemLog', () => {
  it('maps admin log stream enums for the logs tab', () => {
    const entry = logEntryToSystemLog(create(LogEntrySchema, {
      id: 'log-1',
      source: LogSource.RPC,
      level: LogLevel.WARN,
      message: 'panel subscribe denied',
      context: JSON.stringify({ userId: 'user-1' }),
      nodeId: 'node-1',
      timestamp: timestampFromDate(new Date('2026-06-24T11:00:00Z')),
    }) as LogEntry)

    expect(entry).toMatchObject({
      id: 'log-1',
      source: 'rpc',
      level: 'warn',
      message: 'panel subscribe denied',
      context: { userId: 'user-1' },
      nodeId: 'node-1',
    })
    expect(entry.timestamp).toBe('2026-06-24T11:00:00.000Z')
  })

  it('preserves malformed context instead of breaking the stream', () => {
    const entry = logEntryToSystemLog(create(LogEntrySchema, {
      id: 'log-2',
      source: LogSource.BACKEND,
      level: LogLevel.INFO,
      message: 'hello',
      context: '{bad json',
    }) as LogEntry)

    expect(entry.context).toEqual({ raw: '{bad json' })
  })
})

describe('serverStatsToPoint', () => {
  it('maps panel server stats for metrics charts', () => {
    const point = serverStatsToPoint(create(ServerStatsSchema, {
      serverId: 'srv-1',
      cpu: 42.5,
      memory: 1024,
      memoryMax: 2048,
      players: 3,
      uptime: 3600,
      timestamp: timestampFromDate(new Date('2026-06-26T12:00:00Z')),
    }) as ServerStats)

    expect(point).toMatchObject({
      serverId: 'srv-1',
      cpu: 42.5,
      memory: 1024,
      memoryMax: 2048,
      players: 3,
      uptime: 3600,
    })
    expect(point.timestamp).toBe('2026-06-26T12:00:00.000Z')
  })
})
