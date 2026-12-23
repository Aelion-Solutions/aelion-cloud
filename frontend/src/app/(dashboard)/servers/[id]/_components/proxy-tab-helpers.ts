import {
  isProxySoftware,
  ServerStatus,
  serverSoftwareFromJSON,
  serverStatusFromJSON,
  type ServerSoftware,
} from '@aelion/shared'
import type { ProxyTabProps } from './proxy-tab-types'

export function softwareIsProxy(software: ProxyTabProps['software']): boolean {
  if (software == null) return false
  try {
    if (typeof software === 'number') {
      return isProxySoftware(software as ServerSoftware)
    }
    return isProxySoftware(serverSoftwareFromJSON(String(software)))
  } catch {
    return false
  }
}

export function statusBadgeVariant(status: string): 'default' | 'secondary' | 'destructive' | 'outline' {
  switch (serverStatusFromJSON(status)) {
    case ServerStatus.RUNNING:
      return 'default'
    case ServerStatus.STARTING:
    case ServerStatus.STOPPING:
    case ServerStatus.RESTARTING:
    case ServerStatus.PROVISIONING:
      return 'outline'
    case ServerStatus.CRASHED:
    case ServerStatus.ERROR:
      return 'destructive'
    default:
      return 'secondary'
  }
}

export function isRunningOrStarting(status: string): boolean {
  const parsed = serverStatusFromJSON(status)
  return parsed === ServerStatus.RUNNING || parsed === ServerStatus.STARTING
}
