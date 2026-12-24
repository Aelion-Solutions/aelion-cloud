import { describe, it, expect } from 'vitest'
import { create } from '@bufbuild/protobuf'
import { JobSchema, JobStatus, JobType } from '../src/generated/aelion/cloud/v2/types/job_pb.js'
import { protoMessageFromJson, protoMessageToJson } from '../src/rest-json.js'

describe('rest-json helpers', () => {
  it('serializes and parses proto messages symmetrically', () => {
    const original = create(JobSchema, {
      id: 'job-42',
      type: JobType.SERVER_RESTART,
      status: JobStatus.PROCESSING,
      priority: 5,
      progress: 55,
      attempts: 1,
      maxAttempts: 3,
      queueName: 'default',
    })

    const json = protoMessageToJson(JobSchema, original)
    const parsed = protoMessageFromJson(JobSchema, json)

    expect(parsed.id).toBe('job-42')
    expect(parsed.type).toBe(JobType.SERVER_RESTART)
    expect(parsed.status).toBe(JobStatus.PROCESSING)
    expect(parsed.progress).toBe(55)
  })
})
