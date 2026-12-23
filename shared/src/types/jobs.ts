import type { JobType, JobStatus } from '../generated/aelion/cloud/v2/types/job_pb.js';

/** REST / internal job shape (ISO date strings, JSON payload). */
export interface JobData {
  id: string;
  type: JobType;
  status: JobStatus;
  priority: number;
  payload: unknown;
  result?: unknown;
  error?: string;
  resourceType?: string;
  resourceId?: string;
  progress: number;
  createdAt: string;
  startedAt?: string;
  completedAt?: string;
  createdBy?: string;
  attempts: number;
  maxAttempts: number;
  queueName: string;
  cancelRequestedAt?: string;
  cancelRequestedBy?: string;
}

export interface CreateJobOptions {
  type: JobType | string;
  payload: unknown;
  priority?: number;
  createdBy?: string;
  maxAttempts?: number;
  queueName?: string;
  resourceType?: string;
  resourceId?: string;
  messageId?: string;
}

export interface JobFilterInput {
  type?: JobType[] | JobType | string[];
  status?: JobStatus[] | JobStatus | string[];
  createdBy?: string;
  resourceType?: string;
  resourceId?: string;
  limit?: number;
  offset?: number;
}

export interface JobStatsResult {
  total: number;
  pending: number;
  processing: number;
  completed: number;
  failed: number;
  cancelled: number;
  byType: Record<string, number>;
}

export interface JobProgressUpdate {
  jobId: string;
  progress: number;
  /** Serialized to JSON by the job queue when persisted. */
  result?: unknown;
}

export interface JobCompletionResult {
  success: boolean;
  data?: string;
  error?: string;
  completedAt?: string;
}

export interface DaemonTemplateApplyPayload {
  serverId: string;
  templateId: string;
  serverName: string;
  memory: number;
  port: number;
  javaPath: string;
  jvmArgs: string[];
  serverArgs: string[];
  environment: Record<string, string>;
  restartOnCrash: boolean;
  maxRestarts: number;
  overwriteFiles: boolean;
  restartAfterApply: boolean;
  createSnapshot: boolean;
}

export interface RestApplyTemplateRequest {
  templateId: string;
  overwriteFiles?: boolean;
  restartAfterApply?: boolean;
  createSnapshot?: boolean;
}

export interface RestApplyTemplateResult {
  jobId: string;
  serverId: string;
  templateId: string;
  message: string;
}
