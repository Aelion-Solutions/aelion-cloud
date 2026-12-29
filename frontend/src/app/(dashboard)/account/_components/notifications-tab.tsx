'use client'

import { useCallback, useState, useSyncExternalStore } from 'react'
import { ActionButton, Divider, InlineNotice, SwitchControl, Tag } from '@/ui'
import { Bell, BellOff, RotateCcw, Send } from 'lucide-react'
import { toast } from 'sonner'
import { useMounted } from '@/hooks'
import {
  getBrowserNotificationPermission,
  requestBrowserNotificationPermission,
  sendBrowserNotification,
  type BrowserNotificationPermission,
} from '@/lib/browser-notifications'
import {
  useBrowserNotificationsStore,
  type BrowserNotificationEventKey,
} from '@/stores/browser-notifications'

interface EventToggleItem {
  key: BrowserNotificationEventKey
  label: string
  description: string
}

const EVENT_GROUPS: Array<{ title: string; items: EventToggleItem[] }> = [
  {
    title: 'Servers',
    items: [
      {
        key: 'serverCrashed',
        label: 'Server crashed or errored',
        description: 'Notify when a server crashes or enters an error state.',
      },
      {
        key: 'serverOffline',
        label: 'Server stopped',
        description: 'Notify when a running or starting server stops.',
      },
      {
        key: 'serverOnline',
        label: 'Server online',
        description: 'Notify when a server finishes starting and is running.',
      },
    ],
  },
  {
    title: 'Nodes',
    items: [
      {
        key: 'nodeOffline',
        label: 'Node offline or errored',
        description: 'Notify when a daemon node disconnects or reports an error.',
      },
      {
        key: 'nodeOnline',
        label: 'Node online',
        description: 'Notify when a node reconnects and comes back online.',
      },
    ],
  },
  {
    title: 'Jobs',
    items: [
      {
        key: 'jobFailed',
        label: 'Job failed',
        description: 'Notify when a background deploy, backup, or sync job fails.',
      },
      {
        key: 'jobCompleted',
        label: 'Job completed',
        description: 'Notify when a background job completes successfully.',
      },
    ],
  },
]

function getPermissionMeta(permission: BrowserNotificationPermission): {
  label: string
  tone: 'live' | 'fault' | 'warn' | 'neutral'
} {
  switch (permission) {
    case 'granted':
      return { label: 'Allowed', tone: 'live' }
    case 'denied':
      return { label: 'Blocked', tone: 'fault' }
    case 'default':
      return { label: 'Not requested', tone: 'warn' }
    case 'unsupported':
      return { label: 'Unsupported', tone: 'neutral' }
  }
}

function subscribePermissionChange(onStoreChange: () => void): () => void {
  document.addEventListener('visibilitychange', onStoreChange)
  window.addEventListener('focus', onStoreChange)
  return () => {
    document.removeEventListener('visibilitychange', onStoreChange)
    window.removeEventListener('focus', onStoreChange)
  }
}

export function NotificationsTab() {
  const mounted = useMounted()
  const enabled = useBrowserNotificationsStore((state) => state.enabled)
  const onlyWhenHidden = useBrowserNotificationsStore((state) => state.onlyWhenHidden)
  const events = useBrowserNotificationsStore((state) => state.events)
  const setEnabled = useBrowserNotificationsStore((state) => state.setEnabled)
  const setOnlyWhenHidden = useBrowserNotificationsStore((state) => state.setOnlyWhenHidden)
  const setEventEnabled = useBrowserNotificationsStore((state) => state.setEventEnabled)
  const reset = useBrowserNotificationsStore((state) => state.reset)

  const livePermission = useSyncExternalStore<BrowserNotificationPermission>(
    subscribePermissionChange,
    getBrowserNotificationPermission,
    () => 'default',
  )
  const [requestedPermission, setRequestedPermission] =
    useState<BrowserNotificationPermission | null>(null)
  const permission =
    requestedPermission !== null && livePermission === 'default'
      ? requestedPermission
      : livePermission

  const updatePermission = useCallback((next: BrowserNotificationPermission) => {
    setRequestedPermission(next)
  }, [])

  const supported = mounted && permission !== 'unsupported'
  const isGranted = mounted && permission === 'granted'
  const isDenied = mounted && permission === 'denied'
  const controlsDisabled = !isGranted || !enabled
  const permissionMeta = getPermissionMeta(mounted ? permission : 'default')

  const handleRequestPermission = async (): Promise<BrowserNotificationPermission> => {
    const next = await requestBrowserNotificationPermission()
    updatePermission(next)
    if (next === 'granted') {
      setEnabled(true)
      toast.success('Browser notifications enabled')
    } else if (next === 'denied') {
      setEnabled(false)
      toast.error('Browser notifications were blocked. Allow them in your browser site settings.')
    } else if (next === 'unsupported') {
      toast.error('This browser does not support desktop notifications')
    }
    return next
  }

  const handleMasterToggle = (nextEnabled: boolean) => {
    if (!nextEnabled) {
      setEnabled(false)
      return
    }
    if (!supported) {
      toast.error('This browser does not support desktop notifications')
      return
    }
    if (permission === 'granted') {
      setEnabled(true)
      return
    }
    if (permission === 'denied') {
      toast.error('Browser notifications are blocked. Allow them in your browser site settings.')
      return
    }
    void handleRequestPermission()
  }

  const handleSendTest = () => {
    const notification = sendBrowserNotification({
      title: 'Aelion Cloud',
      body: 'Browser notifications are working in this browser.',
      tag: 'aelion-test-notification',
      href: '/account?tab=notifications',
    })
    if (notification) {
      toast.success('Test notification sent')
    } else {
      toast.error('Could not display a browser notification. Check your browser settings.')
    }
  }

  return (
    <section
      aria-label="Browser notifications"
      className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]"
    >
      <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--ae-border-subtle)] px-5 py-3.5">
        <div>
          <h2 className="text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
            Browser notifications
          </h2>
          <p className="mt-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
            Receive desktop alerts for live server, node, and job events while this panel is open
          </p>
        </div>

        <Tag tone={permissionMeta.tone} className="shrink-0">
          {permissionMeta.label}
        </Tag>
      </div>

      <div className="space-y-5 p-5">
        {mounted && permission === 'unsupported' ? (
          <InlineNotice
            tone="warn"
            title="Desktop notifications unavailable"
            description="Your current browser or connection context does not expose the Web Notification API. Use a supported browser over HTTPS or localhost."
          />
        ) : null}

        {isDenied ? (
          <InlineNotice
            tone="fault"
            title="Notifications blocked"
            description="Browser permission is currently denied for this site. Re-enable notifications in your browser site settings, then return to this tab."
          />
        ) : null}

        <div className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-4 py-3">
          <div className="flex items-center gap-3">
            {isGranted && enabled ? (
              <Bell
                size={16}
                strokeWidth={1.5}
                className="shrink-0 text-[var(--ae-text-primary)]"
                aria-hidden="true"
              />
            ) : (
              <BellOff
                size={16}
                strokeWidth={1.5}
                className="shrink-0 text-[var(--ae-text-muted)]"
                aria-hidden="true"
              />
            )}
            <div>
              <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                Browser permission
              </p>
              <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
                {isGranted
                  ? 'Allowed in this browser. Preferences below are saved locally on this device.'
                  : 'Grant permission once to let Aelion Cloud display desktop alerts.'}
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {supported && permission === 'default' ? (
              <ActionButton
                variant="primary"
                size="sm"
                leadingIcon={<Bell size={14} strokeWidth={1.5} />}
                onClick={() => void handleRequestPermission()}
              >
                Allow notifications
              </ActionButton>
            ) : null}
            <ActionButton
              variant="secondary"
              size="sm"
              disabled={!isGranted}
              leadingIcon={<Send size={14} strokeWidth={1.5} />}
              onClick={handleSendTest}
            >
              Send test
            </ActionButton>
          </div>
        </div>

        <div className="space-y-4">
          <SwitchControl
            id="browser-notifications-enabled"
            label="Enable browser notifications"
            description="Deliver alerts from the live panel event stream on this device."
            checked={enabled && isGranted}
            disabled={!supported || isDenied}
            onCheckedChange={handleMasterToggle}
          />
          <SwitchControl
            id="browser-notifications-hidden-only"
            label="Only when tab is in the background"
            description="Avoid desktop popups while you are actively viewing the panel."
            checked={onlyWhenHidden}
            disabled={controlsDisabled}
            onCheckedChange={setOnlyWhenHidden}
          />
        </div>

        <Divider />

        <div className="space-y-5">
          {EVENT_GROUPS.map((group) => (
            <div key={group.title} className="space-y-3">
              <h3 className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                {group.title}
              </h3>
              <div className="space-y-3.5">
                {group.items.map((item) => (
                  <SwitchControl
                    key={item.key}
                    id={`browser-notification-${item.key}`}
                    label={item.label}
                    description={item.description}
                    checked={events[item.key]}
                    disabled={controlsDisabled}
                    onCheckedChange={(checked) => setEventEnabled(item.key, checked)}
                  />
                ))}
              </div>
            </div>
          ))}
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-5 py-3">
        <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
          Stored locally in this browser profile.
        </p>
        <ActionButton
          variant="secondary"
          size="sm"
          leadingIcon={<RotateCcw size={14} strokeWidth={1.5} />}
          onClick={() => {
            reset()
            toast.success('Notification preferences reset')
          }}
        >
          Reset defaults
        </ActionButton>
      </div>
    </section>
  )
}
