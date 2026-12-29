'use client'

import { JobStatus, NodeLiveStatus, ServerStatus } from '@aelion/shared'
import type { PanelJobUpdate } from '@/lib/rpc'
import {
  useBrowserNotificationsStore,
  type BrowserNotificationEventKey,
} from '@/stores/browser-notifications'

export type BrowserNotificationPermission = NotificationPermission | 'unsupported'

export interface BrowserNotificationPayload {
  title: string
  body: string
  tag?: string
  href?: string
  icon?: string
  requireHidden?: boolean
  onNavigate?: (href: string) => void
}

const ACTIVE_SERVER_STATUSES = new Set<ServerStatus>([
  ServerStatus.RUNNING,
  ServerStatus.STARTING,
  ServerStatus.STOPPING,
  ServerStatus.RESTARTING,
  ServerStatus.PROVISIONING,
])

const NON_RUNNING_SERVER_STATUSES = new Set<ServerStatus>([
  ServerStatus.STOPPED,
  ServerStatus.STARTING,
  ServerStatus.RESTARTING,
  ServerStatus.PROVISIONING,
  ServerStatus.CRASHED,
  ServerStatus.ERROR,
])

function isSafeRelativeHref(href: string): boolean {
  return href.startsWith('/') && !href.startsWith('//')
}

export function isBrowserNotificationSupported(): boolean {
  return typeof window !== 'undefined' && typeof window.Notification === 'function'
}

export function getBrowserNotificationPermission(): BrowserNotificationPermission {
  if (!isBrowserNotificationSupported()) {
    return 'unsupported'
  }
  return window.Notification.permission
}

export async function requestBrowserNotificationPermission(): Promise<BrowserNotificationPermission> {
  if (!isBrowserNotificationSupported()) {
    return 'unsupported'
  }
  try {
    return await window.Notification.requestPermission()
  } catch {
    return getBrowserNotificationPermission()
  }
}

export function sendBrowserNotification({
  title,
  body,
  tag,
  href,
  icon = '/favicon.ico',
  requireHidden = false,
  onNavigate,
}: BrowserNotificationPayload): Notification | null {
  if (!isBrowserNotificationSupported()) {
    return null
  }
  if (window.Notification.permission !== 'granted') {
    return null
  }
  if (requireHidden && typeof document !== 'undefined' && !document.hidden) {
    return null
  }

  let notification: Notification
  try {
    notification = new window.Notification(title, {
      body,
      tag,
      icon,
    })
  } catch {
    return null
  }

  notification.onclick = () => {
    try {
      window.focus()
    } catch {
      // Ignore focus errors in restricted browser contexts.
    }
    notification.close()
    if (href && isSafeRelativeHref(href)) {
      if (onNavigate) {
        onNavigate(href)
      } else if (`${window.location.pathname}${window.location.search}` !== href) {
        window.location.assign(href)
      }
    }
  }

  return notification
}

export function emitBrowserNotification(
  eventKey: BrowserNotificationEventKey,
  payload: Omit<BrowserNotificationPayload, 'requireHidden'>,
): Notification | null {
  const { enabled, onlyWhenHidden, events } = useBrowserNotificationsStore.getState()
  if (!enabled || !events[eventKey]) {
    return null
  }
  return sendBrowserNotification({
    ...payload,
    requireHidden: onlyWhenHidden,
  })
}

export function classifyServerStatusNotification(
  prev: ServerStatus | undefined,
  next: ServerStatus,
): BrowserNotificationEventKey | null {
  if (prev === undefined || prev === next) {
    return null
  }
  if (next === ServerStatus.CRASHED || next === ServerStatus.ERROR) {
    return 'serverCrashed'
  }
  if (next === ServerStatus.STOPPED && ACTIVE_SERVER_STATUSES.has(prev)) {
    return 'serverOffline'
  }
  if (next === ServerStatus.RUNNING && NON_RUNNING_SERVER_STATUSES.has(prev)) {
    return 'serverOnline'
  }
  return null
}

export function classifyNodeStatusNotification(
  prev: NodeLiveStatus | undefined,
  next: NodeLiveStatus,
): BrowserNotificationEventKey | null {
  if (prev === undefined || prev === next) {
    return null
  }
  if (next === NodeLiveStatus.OFFLINE || next === NodeLiveStatus.ERROR) {
    return 'nodeOffline'
  }
  if (next === NodeLiveStatus.ONLINE) {
    return 'nodeOnline'
  }
  return null
}

export function classifyJobStatusNotification(
  prev: JobStatus | undefined,
  next: JobStatus,
): BrowserNotificationEventKey | null {
  if (prev === undefined || prev === next) {
    return null
  }
  if (next === JobStatus.FAILED) {
    return 'jobFailed'
  }
  if (next === JobStatus.COMPLETED) {
    return 'jobCompleted'
  }
  return null
}

export function formatServerStatusNotification(
  serverName: string,
  status: ServerStatus,
): { title: string; body: string } {
  switch (status) {
    case ServerStatus.CRASHED:
      return { title: 'Server crashed', body: `${serverName} crashed.` }
    case ServerStatus.ERROR:
      return { title: 'Server error', body: `${serverName} entered an error state.` }
    case ServerStatus.STOPPED:
      return { title: 'Server stopped', body: `${serverName} stopped.` }
    case ServerStatus.RUNNING:
      return { title: 'Server online', body: `${serverName} is now running.` }
    default:
      return { title: 'Server status changed', body: `${serverName} status updated.` }
  }
}

export function formatNodeStatusNotification(
  nodeName: string,
  status: NodeLiveStatus,
): { title: string; body: string } {
  switch (status) {
    case NodeLiveStatus.ERROR:
      return { title: 'Node error', body: `${nodeName} entered an error state.` }
    case NodeLiveStatus.OFFLINE:
      return { title: 'Node offline', body: `${nodeName} disconnected.` }
    case NodeLiveStatus.ONLINE:
      return { title: 'Node online', body: `${nodeName} is back online.` }
    default:
      return { title: 'Node status changed', body: `${nodeName} status updated.` }
  }
}

function formatJobTypeLabel(type: string): string {
  const trimmed = type.trim()
  if (!trimmed || trimmed === 'unknown') return 'Job'
  const words = trimmed.replace(/[._-]+/g, ' ')
  return words.charAt(0).toUpperCase() + words.slice(1)
}

export function formatJobStatusNotification(
  job: Pick<PanelJobUpdate, 'type' | 'status' | 'resourceId' | 'error'>,
): { title: string; body: string } {
  const label = formatJobTypeLabel(job.type)
  const target = job.resourceId ? ` (${job.resourceId})` : ''
  if (job.status === JobStatus.FAILED) {
    const detail = job.error?.trim()
    return {
      title: 'Job failed',
      body: detail ? `${label}${target}: ${detail}` : `${label}${target} failed.`,
    }
  }
  return {
    title: 'Job completed',
    body: `${label}${target} completed.`,
  }
}
