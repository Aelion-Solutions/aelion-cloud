import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, renderHook, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { create } from '@bufbuild/protobuf'
import {
  JobStatus,
  NodeLiveStatus,
  NodeResourcesSchema,
  NodeSchema,
  ServerSchema,
  ServerStatus,
  ServerType,
} from '@aelion/shared'
import type { NodeCardApiData } from '@/types/api-responses'
import {
  classifyJobStatusNotification,
  classifyNodeStatusNotification,
  classifyServerStatusNotification,
  emitBrowserNotification,
  formatJobStatusNotification,
  formatNodeStatusNotification,
  formatServerStatusNotification,
  getBrowserNotificationPermission,
  isBrowserNotificationSupported,
  requestBrowserNotificationPermission,
  sendBrowserNotification,
} from '@/lib/browser-notifications'
import {
  DEFAULT_BROWSER_NOTIFICATION_EVENTS,
  useBrowserNotificationsStore,
} from '@/stores/browser-notifications'
import { NotificationsTab } from '@/app/(dashboard)/account/_components/notifications-tab'
import { useDashboardPanelSync } from '@/hooks/use-dashboard-panel-sync'
import { useJobsPanelSync } from '@/hooks/use-jobs-panel-sync'
import type { usePanelSubscription } from '@/lib/rpc'
import { resetAuthStore, seedAuthUser } from './utils/auth'
import { makeJob, testUser } from './utils/fixtures'
import { getTestMocks } from './vitest.mocks'

type PanelHandlers = Parameters<typeof usePanelSubscription>[1]

const panelMock = vi.hoisted(() => {
  let latestHandlers: PanelHandlers | undefined
  const usePanelSubscriptionMock = vi.fn(
    (_options?: unknown, handlers?: PanelHandlers) => {
      latestHandlers = handlers
    },
  )
  return {
    usePanelSubscription: usePanelSubscriptionMock,
    getHandlers: () => latestHandlers,
    reset: () => {
      latestHandlers = undefined
      usePanelSubscriptionMock.mockClear()
    },
  }
})

vi.mock('@/lib/rpc', () => ({
  usePanelSubscription: panelMock.usePanelSubscription,
}))

interface MockNotificationInstance {
  title: string
  options?: NotificationOptions
  onclick: ((ev: Event) => unknown) | null
  close: ReturnType<typeof vi.fn>
}

function installNotificationMock(permission: NotificationPermission = 'granted') {
  const instances: MockNotificationInstance[] = []
  const requestPermission = vi.fn(async (): Promise<NotificationPermission> => {
    MockNotification.permission = permission
    return permission
  })

  class MockNotification {
    static permission: NotificationPermission = permission
    static requestPermission = requestPermission
    title: string
    options?: NotificationOptions
    onclick: ((ev: Event) => unknown) | null = null
    close = vi.fn()

    constructor(title: string, options?: NotificationOptions) {
      this.title = title
      this.options = options
      instances.push(this)
    }
  }

  Object.defineProperty(window, 'Notification', {
    configurable: true,
    writable: true,
    value: MockNotification,
  })

  return { MockNotification, instances, requestPermission }
}

function setDocumentHidden(hidden: boolean) {
  Object.defineProperty(document, 'hidden', {
    configurable: true,
    get: () => hidden,
  })
}

describe('browser notifications store', () => {
  beforeEach(() => {
    localStorage.clear()
    useBrowserNotificationsStore.getState().reset()
  })

  it('starts opted out with sensible defaults and updates/resets preferences', () => {
    const initial = useBrowserNotificationsStore.getState()
    expect(initial.enabled).toBe(false)
    expect(initial.onlyWhenHidden).toBe(true)
    expect(initial.events).toEqual(DEFAULT_BROWSER_NOTIFICATION_EVENTS)

    initial.setEnabled(true)
    initial.setOnlyWhenHidden(false)
    initial.setEventEnabled('serverOnline', true)
    initial.setEventEnabled('jobCompleted', false)

    expect(useBrowserNotificationsStore.getState()).toMatchObject({
      enabled: true,
      onlyWhenHidden: false,
      events: {
        ...DEFAULT_BROWSER_NOTIFICATION_EVENTS,
        serverOnline: true,
        jobCompleted: false,
      },
    })

    useBrowserNotificationsStore.getState().reset()
    expect(useBrowserNotificationsStore.getState()).toMatchObject({
      enabled: false,
      onlyWhenHidden: true,
      events: DEFAULT_BROWSER_NOTIFICATION_EVENTS,
    })
  })
})

describe('browser notifications library', () => {
  const originalNotification = window.Notification
  const originalFocus = window.focus

  beforeEach(() => {
    vi.clearAllMocks()
    useBrowserNotificationsStore.getState().reset()
    setDocumentHidden(true)
    window.focus = vi.fn()
  })

  afterEach(() => {
    Object.defineProperty(window, 'Notification', {
      configurable: true,
      writable: true,
      value: originalNotification,
    })
    window.focus = originalFocus
    setDocumentHidden(false)
  })

  it('handles unsupported environments safely', async () => {
    Object.defineProperty(window, 'Notification', {
      configurable: true,
      writable: true,
      value: undefined,
    })

    expect(isBrowserNotificationSupported()).toBe(false)
    expect(getBrowserNotificationPermission()).toBe('unsupported')
    expect(await requestBrowserNotificationPermission()).toBe('unsupported')
    expect(sendBrowserNotification({ title: 'Hello', body: 'World' })).toBeNull()
  })

  it('gates delivery on permission and hidden state, and handles click safely', () => {
    const { MockNotification, instances } = installNotificationMock('denied')
    expect(getBrowserNotificationPermission()).toBe('denied')
    expect(sendBrowserNotification({ title: 'Blocked', body: 'Nope' })).toBeNull()
    expect(instances).toHaveLength(0)

    MockNotification.permission = 'granted'
    setDocumentHidden(false)
    expect(
      sendBrowserNotification({ title: 'Hidden only', body: 'Skip', requireHidden: true }),
    ).toBeNull()
    expect(instances).toHaveLength(0)

    const onNavigate = vi.fn()
    const created = sendBrowserNotification({
      title: 'Server crashed',
      body: 'Lobby-1 crashed.',
      tag: 'aelion-server-1',
      href: '/servers/1',
      requireHidden: false,
      onNavigate,
    })
    expect(created).not.toBeNull()
    expect(instances).toHaveLength(1)
    expect(instances[0]?.title).toBe('Server crashed')
    expect(instances[0]?.options).toMatchObject({
      body: 'Lobby-1 crashed.',
      tag: 'aelion-server-1',
      icon: '/favicon.ico',
    })

    instances[0]?.onclick?.(new Event('click'))
    expect(window.focus).toHaveBeenCalled()
    expect(instances[0]?.close).toHaveBeenCalled()
    expect(onNavigate).toHaveBeenCalledWith('/servers/1')

    // Reject protocol-relative external redirects
    const externalNavigate = vi.fn()
    sendBrowserNotification({
      title: 'Unsafe',
      body: 'Should not redirect externally',
      href: '//evil.example/path',
      onNavigate: externalNavigate,
    })
    instances[1]?.onclick?.(new Event('click'))
    expect(externalNavigate).not.toHaveBeenCalled()
  })

  it('emits only when master toggle and event toggle are enabled', () => {
    const { instances } = installNotificationMock('granted')

    expect(
      emitBrowserNotification('serverCrashed', { title: 'Down', body: 'srv-1' }),
    ).toBeNull()
    expect(instances).toHaveLength(0)

    useBrowserNotificationsStore.getState().setEnabled(true)
    useBrowserNotificationsStore.getState().setEventEnabled('serverOnline', false)
    expect(
      emitBrowserNotification('serverOnline', { title: 'Up', body: 'srv-1' }),
    ).toBeNull()

    emitBrowserNotification('serverCrashed', { title: 'Down', body: 'srv-1' })
    expect(instances).toHaveLength(1)
  })

  it('classifies transitions without duplicate or initial-load alerts', () => {
    expect(classifyServerStatusNotification(undefined, ServerStatus.CRASHED)).toBeNull()
    expect(classifyServerStatusNotification(ServerStatus.CRASHED, ServerStatus.CRASHED)).toBeNull()
    expect(classifyServerStatusNotification(ServerStatus.RUNNING, ServerStatus.CRASHED)).toBe(
      'serverCrashed',
    )
    expect(classifyServerStatusNotification(ServerStatus.RUNNING, ServerStatus.ERROR)).toBe(
      'serverCrashed',
    )
    expect(classifyServerStatusNotification(ServerStatus.RUNNING, ServerStatus.STOPPED)).toBe(
      'serverOffline',
    )
    // Crash -> stopped follow-up should not emit a second serverOffline event.
    expect(classifyServerStatusNotification(ServerStatus.CRASHED, ServerStatus.STOPPED)).toBeNull()
    expect(classifyServerStatusNotification(ServerStatus.STARTING, ServerStatus.RUNNING)).toBe(
      'serverOnline',
    )

    expect(classifyNodeStatusNotification(undefined, NodeLiveStatus.OFFLINE)).toBeNull()
    expect(classifyNodeStatusNotification(NodeLiveStatus.ONLINE, NodeLiveStatus.OFFLINE)).toBe(
      'nodeOffline',
    )
    expect(classifyNodeStatusNotification(NodeLiveStatus.ONLINE, NodeLiveStatus.ERROR)).toBe(
      'nodeOffline',
    )
    expect(classifyNodeStatusNotification(NodeLiveStatus.OFFLINE, NodeLiveStatus.ONLINE)).toBe(
      'nodeOnline',
    )

    expect(classifyJobStatusNotification(undefined, JobStatus.COMPLETED)).toBeNull()
    expect(classifyJobStatusNotification(JobStatus.PROCESSING, JobStatus.FAILED)).toBe('jobFailed')
    expect(classifyJobStatusNotification(JobStatus.PROCESSING, JobStatus.COMPLETED)).toBe(
      'jobCompleted',
    )
    expect(classifyJobStatusNotification(JobStatus.FAILED, JobStatus.FAILED)).toBeNull()
  })

  it('formats concise human-readable payloads', () => {
    expect(formatServerStatusNotification('Lobby-1', ServerStatus.CRASHED)).toEqual({
      title: 'Server crashed',
      body: 'Lobby-1 crashed.',
    })
    expect(formatNodeStatusNotification('Edge-1', NodeLiveStatus.OFFLINE)).toEqual({
      title: 'Node offline',
      body: 'Edge-1 disconnected.',
    })
    expect(
      formatJobStatusNotification({
        type: 'server.deploy',
        status: JobStatus.FAILED,
        resourceId: 'srv-1',
        error: 'Node offline',
      }),
    ).toEqual({
      title: 'Job failed',
      body: 'Server deploy (srv-1): Node offline',
    })
    expect(
      formatJobStatusNotification({
        type: 'template.sync',
        status: JobStatus.COMPLETED,
      }),
    ).toEqual({
      title: 'Job completed',
      body: 'Template sync completed.',
    })
  })
})

describe('NotificationsTab', () => {
  const { toastMocks } = getTestMocks()
  const originalNotification = window.Notification

  beforeEach(() => {
    vi.clearAllMocks()
    useBrowserNotificationsStore.getState().reset()
    setDocumentHidden(false)
  })

  afterEach(() => {
    Object.defineProperty(window, 'Notification', {
      configurable: true,
      writable: true,
      value: originalNotification,
    })
  })

  it('requests permission, sends a test notification, toggles events, and resets defaults', async () => {
    const { MockNotification, instances, requestPermission } = installNotificationMock('default')
    requestPermission.mockImplementationOnce(async () => {
      MockNotification.permission = 'granted'
      return 'granted'
    })

    render(<NotificationsTab />)

    const allowBtn = await screen.findByRole('button', { name: /Allow notifications/i })
    fireEvent.click(allowBtn)

    await waitFor(() => {
      expect(requestPermission).toHaveBeenCalledTimes(1)
      expect(useBrowserNotificationsStore.getState().enabled).toBe(true)
      expect(toastMocks.success).toHaveBeenCalledWith('Browser notifications enabled')
    })

    fireEvent.click(screen.getByRole('button', { name: /Send test/i }))
    expect(instances).toHaveLength(1)
    expect(instances[0]?.title).toBe('Aelion Cloud')

    const serverOnlineSwitch = screen.getByRole('switch', { name: /Server online/i })
    fireEvent.click(serverOnlineSwitch)
    expect(useBrowserNotificationsStore.getState().events.serverOnline).toBe(true)

    fireEvent.click(screen.getByRole('button', { name: /Reset defaults/i }))
    expect(useBrowserNotificationsStore.getState().enabled).toBe(false)
    expect(useBrowserNotificationsStore.getState().events.serverOnline).toBe(false)
  })

  it('shows blocked state when browser permission is denied', async () => {
    installNotificationMock('denied')

    render(<NotificationsTab />)

    expect(await screen.findByText('Blocked')).toBeInTheDocument()
    expect(screen.getByText(/Notifications blocked/i)).toBeInTheDocument()
    expect(screen.getByRole('switch', { name: /Enable browser notifications/i })).toBeDisabled()
    expect(screen.getByRole('button', { name: /Send test/i })).toBeDisabled()
  })
})

describe('panel sync browser notification wiring', () => {
  const originalNotification = window.Notification

  beforeEach(() => {
    vi.clearAllMocks()
    panelMock.reset()
    resetAuthStore()
    seedAuthUser(testUser)
    useBrowserNotificationsStore.getState().reset()
    useBrowserNotificationsStore.getState().setEnabled(true)
    setDocumentHidden(true)
  })

  afterEach(() => {
    Object.defineProperty(window, 'Notification', {
      configurable: true,
      writable: true,
      value: originalNotification,
    })
    setDocumentHidden(false)
  })

  it('fires notifications for live server crash and node disconnect transitions', () => {
    const { instances } = installNotificationMock('granted')
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, gcTime: 0 } },
    })

    queryClient.setQueryData<NodeCardApiData[]>(['nodes'], [
      {
        id: 'node-1',
        name: 'Edge-1',
        hostname: 'edge-1.example.test',
        status: null,
        liveStatus: 'online',
        resources: { cpu: 8, memory: 16384, disk: 500000 },
        allocatedResources: { cpu: 0, memory: 0, disk: 0 },
        tags: [],
        reservedPorts: [],
        createdAt: '2026-06-24T00:00:00.000Z',
        updatedAt: '2026-06-24T00:00:00.000Z',
        isConnected: true,
      },
    ])

    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    )
    renderHook(() => useDashboardPanelSync(true), { wrapper })
    const handlers = panelMock.getHandlers()!

    // Server enters via created snapshot (STARTING) -> no alert, then crashes -> alert
    handlers.onServerCreated?.(
      create(ServerSchema, {
        id: 'srv-1',
        name: 'Lobby-1',
        type: ServerType.LOBBY,
        status: ServerStatus.STARTING,
        memory: 1024,
      }),
    )
    expect(instances).toHaveLength(0)

    handlers.onServerStatus?.({ serverId: 'srv-1', status: ServerStatus.CRASHED })
    expect(instances).toHaveLength(1)
    expect(instances[0]?.title).toBe('Server crashed')
    expect(instances[0]?.options?.tag).toBe('aelion-server-srv-1')

    // Restart missed while the stream was closed: the refetched list decides -> alert again
    handlers.onConnect?.()
    queryClient.setQueryData(['servers'], [{ id: 'srv-1', name: 'Lobby-1', status: ServerStatus.RUNNING }])
    handlers.onServerStatus?.({ serverId: 'srv-1', status: ServerStatus.CRASHED })
    expect(instances).toHaveLength(2)
    instances.pop()

    // Cached online node disconnects -> alert
    handlers.onNodeDisconnected?.('node-1')
    expect(instances).toHaveLength(2)
    expect(instances[1]?.title).toBe('Node offline')
    expect(instances[1]?.options?.body).toBe('Edge-1 disconnected.')

    // Unseen node updated snapshot does not spam
    handlers.onNodeUpdated?.(
      create(NodeSchema, {
        id: 'node-2',
        name: 'Edge-2',
        hostname: 'edge-2.example.test',
        resources: create(NodeResourcesSchema, { cpu: 4, memory: 8192, disk: 100000 }),
        isConnected: false,
      }),
    )
    expect(instances).toHaveLength(2)
  })

  it('fires notifications when a tracked job transitions to failed or completed', () => {
    const { instances } = installNotificationMock('granted')
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, gcTime: 0 } },
    })

    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    )
    renderHook(() => useJobsPanelSync(true), { wrapper })
    const handlers = panelMock.getHandlers()!

    // Initial terminal replay should not spam
    handlers.onJobUpdated?.(makeJob({ id: 'job-replay', status: JobStatus.COMPLETED }))
    expect(instances).toHaveLength(0)

    // Processing -> Failed fires once
    handlers.onJobUpdated?.(makeJob({ id: 'job-1', status: JobStatus.PROCESSING, progress: 50 }))
    expect(instances).toHaveLength(0)

    handlers.onJobUpdated?.(
      makeJob({ id: 'job-1', status: JobStatus.FAILED, progress: 100, error: 'Disk full' }),
    )
    expect(instances).toHaveLength(1)
    expect(instances[0]?.title).toBe('Job failed')
    expect(instances[0]?.options?.body).toContain('Disk full')

    // Duplicate Failed does not fire again
    handlers.onJobUpdated?.(
      makeJob({ id: 'job-1', status: JobStatus.FAILED, progress: 100, error: 'Disk full' }),
    )
    expect(instances).toHaveLength(1)
  })
})
