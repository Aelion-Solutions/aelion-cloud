import type { NodeRemoteConfig } from '../generated/aelion/cloud/v2/types/node_pb.js'

export const DEFAULT_NODE_REMOTE_CONFIG = {
  resources: {
    cpuWarningThreshold: 80,
    memoryWarningThreshold: 85,
    diskWarningThreshold: 90,
  },
  java: {
    autoDetect: true,
  },
  heartbeat: {
    interval: 30000,
    timeout: 90000,
  },
  backups: {
    autoBackup: false,
    interval: 86400000,
    maxBackups: 5,
    compress: true,
  },
  console: {
    bufferSize: 1000,
    flushInterval: 100,
  },
  features: {
    autoUpdate: false,
    metricsCollection: true,
    debugMode: false,
  },
  environment: {},
  version: 0,
} as NodeRemoteConfig
