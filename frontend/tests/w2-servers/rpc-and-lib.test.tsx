import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, render, waitFor } from '@testing-library/react'
import { QueryClient } from '@tanstack/react-query'
import {
  ConsoleLineType,
  GroupStatus,
  JobStatus,
  JobType as V2JobType,
  LogLevel as V2LogLevel,
  LogSource as V2LogSource,
  ServerManagementType,
  ServerStatus,
} from '@aelion/shared'
import type { Job, LogEntry, PanelEvent, ConsoleEvent } from '@aelion/shared'
import { ConnectError } from '@connectrpc/connect'
import { resetAuthStore, seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { TEST_PUBLIC_HOST, TEST_PUBLIC_IP, createAsyncStream } from './helpers'
import {
  disconnectRpc,
  logEntryToSystemLog,
  panelClient,
  protoJobToPanelJob,
  sendConsoleCommand,
  serverStatsToPoint,
  useConsoleStream,
  useLogsSubscription,
  usePanelSubscription,
  type PanelSubscriptionCallbacks,
} from '@/lib/rpc'
import {
  mergeGroupUpdate,
  patchDashboardNodeLiveFields,
  patchDashboardServerStatus,
  removeGroupFromList,
  removeServerFromList,
  resolveCapacityDrainForMerge,
  syncGroupMembershipOnServerChange,
  upsertGroupInList,
  upsertNodeInList,
  upsertServerInList,
} from '@/lib/dashboard-panel-cache'
import {
  getServerDisplayStatus,
  getServerDisplayStatusRaw,
  normalizeServerFromApi,
  normalizeServersFromApi,
} from '@/lib/server-normalize'
import {
  bulkActionDisabledReason,
  bulkSummaryToastLevel,
  capMultiConsoleIds,
  classifyBulkTargets,
  formatBulkSummaryToast,
  pruneSelectedIds,
  selectAllVisibleIds,
} from '@/lib/server-bulk-actions'
import {
  buildWorkloadHealthIssues,
  countErrorGroups,
  countProblemServers,
  isGroupErrorStatus,
} from '@/lib/workload-health'
import {
  findVariablesInContent,
  getPreviewValues,
  getVariablesByCategory,
  highlightVariables,
  replaceVariables,
} from '@/lib/template-variables'
import { buildApiUrl } from '@/lib/api-url'
import {
  applyDebugSourceHeader,
  createDebugHeaders,
  DEBUG_SOURCE_HEADER,
  deriveDebugSourceFromPath,
  mergeDebugHeaders,
} from '@/lib/debug-request-source'
import {
  buildRegistrationSnippet,
  getRegistrationBackendUrl,
} from '@/lib/registration-snippet'
import {
  getSetupUrlWarnings,
  isTrustedInsecureHost,
} from '@/lib/setup-url-warnings'
import {
  flatToSnapshotForms,
  formatOffsiteTargetLabel,
  offsiteFormToFlatPayload,
} from '@/lib/snapshot-settings'
import { clearIdempotencyKey, getIdempotencyKey } from '@/lib/idempotency'
import { canManageJobs, canReadAllJobs, canReadJobs, getJobDetail, openJobsDrawer } from '@/lib/jobs-ui'
import { config } from '@/config'

describe('RPC streaming hooks, event demuxing, mappers, and command helpers', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    resetAuthStore()
    seedAuthUser(testAdmin, 'jwt-test-token')
  })

  afterEach(() => {
    disconnectRpc()
  })

  it('maps all proto job types and log sources/levels with fallback handling', () => {
    const allJobTypes = [
      [V2JobType.SERVER_START, 'server.start'],
      [V2JobType.SERVER_STOP, 'server.stop'],
      [V2JobType.SERVER_RESTART, 'server.restart'],
      [V2JobType.SERVER_BACKUP, 'server.backup'],
      [V2JobType.SERVER_RESTORE, 'server.restore'],
      [V2JobType.SERVER_DEPLOY, 'server.deploy'],
      [V2JobType.NODE_SYNC, 'node.sync'],
      [V2JobType.NODE_CLEANUP, 'node.cleanup'],
      [V2JobType.SYSTEM_BACKUP, 'system.backup'],
      [V2JobType.SYSTEM_CLEANUP, 'system.cleanup'],
      [V2JobType.TEMPLATE_SYNC, 'template.sync'],
      [V2JobType.TEMPLATE_DEPLOY, 'template.deploy'],
      [V2JobType.GROUP_TEMPLATE_ROLLOUT, 'group.template_rollout'],
      [V2JobType.PLUGIN_PREFETCH, 'plugin.prefetch'],
      [999 as V2JobType, 'unknown'],
    ] as const

    for (const [protoType, expected] of allJobTypes) {
      const mapped = protoJobToPanelJob({
        id: `j-${expected}`,
        type: protoType,
        status: JobStatus.COMPLETED,
        progress: 100,
        result: expected === 'unknown' ? 'plain-text-result' : '{"ok":true}',
      } as unknown as Job)
      expect(mapped.type).toBe(expected)
      expect(mapped.result).toEqual(expected === 'unknown' ? 'plain-text-result' : { ok: true })
    }

    const sources = [
      [V2LogSource.BACKEND, 'backend'],
      [V2LogSource.DAEMON, 'daemon'],
      [V2LogSource.DATABASE, 'database'],
      [V2LogSource.API, 'api'],
      [V2LogSource.RPC, 'rpc'],
      [V2LogSource.CLIENT, 'client'],
      [V2LogSource.NODE, 'node'],
      [V2LogSource.SERVER, 'server'],
      [V2LogSource.JOBS, 'jobs'],
      [V2LogSource.SYSTEM, 'system'],
      [999 as V2LogSource, 'system'],
    ] as const

    for (const [src, expected] of sources) {
      const entry = logEntryToSystemLog({
        id: `l-${expected}`,
        source: src,
        level: V2LogLevel.DEBUG,
        message: 'msg',
        context: expected === 'backend' ? '{"a":1}' : 'not-json',
      } as unknown as LogEntry)
      expect(entry.source).toBe(expected)
      expect(entry.level).toBe('debug')
      expect(entry.context).toEqual(expected === 'backend' ? { a: 1 } : { raw: 'not-json' })
    }

    const levels = [
      [V2LogLevel.INFO, 'info'],
      [V2LogLevel.WARN, 'warn'],
      [V2LogLevel.ERROR, 'error'],
      [V2LogLevel.FATAL, 'fatal'],
      [999 as V2LogLevel, 'info'],
    ] as const
    for (const [lvl, expected] of levels) {
      expect(
        logEntryToSystemLog({ id: 'x', source: V2LogSource.API, level: lvl, message: 'm' } as unknown as LogEntry).level,
      ).toBe(expected)
    }

    const point = serverStatsToPoint({
      serverId: 'srv-1',
      cpu: 12,
      memory: 512,
      memoryMax: 2048,
      players: 3,
      uptime: 60,
      tps: 20,
    } as Parameters<typeof serverStatsToPoint>[0])
    expect(point.serverId).toBe('srv-1')
    expect(point.timestamp).toBeTruthy()
  })

  it('demuxes every PanelEvent variant in usePanelSubscription, isolates callback throws, and cleans up on unmount', async () => {
    const events: PanelEvent[] = [
      { event: { case: 'serverStatusChanged', value: { serverId: 's1', status: ServerStatus.RUNNING, bootDurationMs: BigInt(1200) } } },
      { event: { case: 'serverStatusChanged', value: { serverId: 's2', status: ServerStatus.STOPPED, bootDurationMs: 500 } } },
      { event: { case: 'serverStats', value: { serverId: 's1', cpu: 25, memory: 1024, memoryMax: 2048, players: 4, uptime: 100 } } },
      { event: { case: 'serverUpdated', value: { id: 's1' } } },
      { event: { case: 'serverCreated', value: { id: 's2' } } },
      { event: { case: 'serverDeleted', value: 's2' } },
      { event: { case: 'groupCreated', value: { id: 'g1' } } },
      { event: { case: 'groupUpdated', value: { id: 'g1' } } },
      { event: { case: 'groupDeleted', value: 'g1' } },
      { event: { case: 'nodeUpdated', value: { id: 'n1' } } },
      { event: { case: 'jobUpdated', value: { id: 'j1', type: V2JobType.SERVER_START, status: JobStatus.PROCESSING, progress: 50 } } },
      { event: { case: 'nodeStatusChanged', value: { nodeId: 'n1', status: 1 } } },
      { event: { case: 'nodeHeartbeat', value: { nodeId: 'n1' } } },
      { event: { case: 'nodeHardware', value: {} } },
      { event: { case: 'nodeConnected', value: 'n1' } },
      { event: { case: 'nodeDisconnected', value: 'n1' } },
      { event: { case: 'nodeRegistered', value: { nodeId: 'n1' } } },
      { event: { case: 'nodeLocked', value: { nodeId: 'n1' } } },
      { event: { case: 'error', value: { message: 'panel err' } } },
      { event: { case: undefined, value: undefined } },
    ] as unknown as PanelEvent[]

    vi.spyOn(panelClient, 'subscribe').mockImplementation((_req, opts) =>
      createAsyncStream(events, { waitForAbort: opts?.signal }) as ReturnType<typeof panelClient.subscribe>,
    )

    const cbs: PanelSubscriptionCallbacks = {
      onConnect: vi.fn(),
      onServerStatus: vi.fn(),
      onServerStats: vi.fn(),
      onServerUpdated: vi.fn(() => {
        throw new Error('handler boom')
      }),
      onServerCreated: vi.fn(),
      onServerDeleted: vi.fn(),
      onGroupCreated: vi.fn(),
      onGroupUpdated: vi.fn(),
      onGroupDeleted: vi.fn(),
      onNodeUpdated: vi.fn(),
      onJobUpdated: vi.fn(),
      onNodeStatus: vi.fn(),
      onNodeHeartbeat: vi.fn(),
      onNodeHardware: vi.fn(),
      onNodeConnected: vi.fn(),
      onNodeDisconnected: vi.fn(),
      onNodeRegistered: vi.fn(),
      onNodeLocked: vi.fn(),
      onError: vi.fn(),
    }

    function Harness() {
      usePanelSubscription({ serverIds: ['s1'], nodeIds: ['n1'], includeJobs: true }, cbs)
      return null
    }

    const { unmount } = render(<Harness />)
    await waitFor(() => {
      expect(cbs.onNodeLocked).toHaveBeenCalledWith({ nodeId: 'n1' })
    })
    expect(cbs.onConnect).toHaveBeenCalled()
    expect(cbs.onServerStatus).toHaveBeenCalledWith({ serverId: 's1', status: ServerStatus.RUNNING, bootDurationMs: 1200 })
    expect(cbs.onServerStatus).toHaveBeenCalledWith({ serverId: 's2', status: ServerStatus.STOPPED, bootDurationMs: 500 })
    expect(cbs.onServerStats).toHaveBeenCalled()
    expect(cbs.onServerCreated).toHaveBeenCalled()
    expect(cbs.onServerDeleted).toHaveBeenCalledWith('s2')
    expect(cbs.onGroupCreated).toHaveBeenCalled()
    expect(cbs.onGroupUpdated).toHaveBeenCalled()
    expect(cbs.onGroupDeleted).toHaveBeenCalledWith('g1')
    expect(cbs.onNodeUpdated).toHaveBeenCalled()
    expect(cbs.onJobUpdated).toHaveBeenCalled()
    expect(cbs.onNodeStatus).toHaveBeenCalled()
    expect(cbs.onNodeHeartbeat).toHaveBeenCalled()
    expect(cbs.onNodeHardware).toHaveBeenCalled()
    expect(cbs.onNodeConnected).toHaveBeenCalledWith('n1')
    expect(cbs.onNodeDisconnected).toHaveBeenCalledWith('n1')
    expect(cbs.onNodeRegistered).toHaveBeenCalledWith({ nodeId: 'n1' })
    expect(cbs.onError).toHaveBeenCalledTimes(2)

    unmount()
  })

  it('streams console events (line/history/error/catch) and log subscriptions (fn + object callbacks) and sends commands', async () => {
    const consoleEvents: ConsoleEvent[] = [
      { event: { case: 'line', value: { type: ConsoleLineType.CONSOLE_LINE_STDERR, content: 'stderr line' } } },
      { event: { case: 'line', value: { type: ConsoleLineType.CONSOLE_LINE_SYSTEM, content: 'sys line' } } },
      { event: { case: 'line', value: { type: ConsoleLineType.CONSOLE_LINE_COMMAND, content: 'cmd line' } } },
      { event: { case: 'line', value: { type: ConsoleLineType.CONSOLE_LINE_STDOUT, content: 'out line' } } },
      { event: { case: 'history', value: { lines: [{ type: ConsoleLineType.CONSOLE_LINE_STDOUT, content: 'hist' }] } } },
      { event: { case: 'error', value: { message: 'console err' } } },
    ] as unknown as ConsoleEvent[]

    vi.spyOn(panelClient, 'openConsole').mockImplementation(() =>
      createAsyncStream(consoleEvents, { errorAfter: new Error('stream closed') }) as ReturnType<typeof panelClient.openConsole>,
    )

    const onOutput = vi.fn()
    const onHistory = vi.fn()
    const onConsoleError = vi.fn()

    function ConsoleHarness() {
      useConsoleStream('srv-1', { onOutput, onHistory, onError: onConsoleError }, true)
      return null
    }
    const cView = render(<ConsoleHarness />)
    await waitFor(() => {
      expect(onConsoleError).toHaveBeenCalledTimes(2)
    })
    expect(onOutput).toHaveBeenCalledTimes(4)
    expect(onOutput).toHaveBeenCalledWith(expect.objectContaining({ type: 'error', content: 'stderr line' }))
    expect(onOutput).toHaveBeenCalledWith(expect.objectContaining({ type: 'system', content: 'sys line' }))
    expect(onOutput).toHaveBeenCalledWith(expect.objectContaining({ type: 'command', content: 'cmd line' }))
    expect(onHistory).toHaveBeenCalledWith([expect.objectContaining({ type: 'info', content: 'hist' })])
    cView.unmount()

    // Logs subscription with function callback + object callback with error
    vi.spyOn(panelClient, 'subscribeLogs')
      .mockImplementationOnce(() =>
        createAsyncStream(
          [{ id: 'log-1', source: V2LogSource.BACKEND, level: V2LogLevel.INFO, message: 'booted' } as unknown as LogEntry],
          {},
        ) as ReturnType<typeof panelClient.subscribeLogs>,
      )
      .mockImplementationOnce(() =>
        createAsyncStream([], { errorAfter: new Error('logs down') }) as ReturnType<typeof panelClient.subscribeLogs>,
      )

    const fnLog = vi.fn()
    function FnLogsHarness() {
      useLogsSubscription(fnLog, true)
      return null
    }
    const l1 = render(<FnLogsHarness />)
    await waitFor(() => {
      expect(fnLog).toHaveBeenCalledWith(expect.objectContaining({ id: 'log-1', source: 'backend' }))
    })
    l1.unmount()

    const onConnect = vi.fn()
    const onLogErr = vi.fn()
    function ObjLogsHarness() {
      useLogsSubscription({ onConnect, onError: onLogErr }, true)
      return null
    }
    const l2 = render(<ObjLogsHarness />)
    await waitFor(() => {
      expect(onLogErr).toHaveBeenCalled()
    })
    // Immediate stream failure before headers/events must not trigger onConnect
    expect(onConnect).not.toHaveBeenCalled()
    l2.unmount()

    // sendConsoleCommand success & failure
    const sendSpy = vi.spyOn(panelClient, 'sendConsoleCommand')
    sendSpy.mockResolvedValueOnce({ success: true } as Awaited<ReturnType<typeof panelClient.sendConsoleCommand>>)
    await expect(sendConsoleCommand('srv-1', 'list')).resolves.toBeUndefined()

    sendSpy.mockResolvedValueOnce({ success: false, error: 'server stopped' } as Awaited<ReturnType<typeof panelClient.sendConsoleCommand>>)
    await expect(sendConsoleCommand('srv-1', 'list')).rejects.toBeInstanceOf(ConnectError)

    // disconnectRpc cleans up active controllers safely
    act(() => {
      disconnectRpc()
    })
  })
})

describe('Remaining lib utilities edge cases', () => {
  it('covers dashboard-panel-cache capacity drain, membership sync, and node/server/group upserts', () => {
    expect(
      resolveCapacityDrainForMerge(
        { minInstances: 1, maxInstances: 3, cooldownPeriod: 60, capacityDrain: { startedAt: '2026-01-01', kickMessage: 'bye' } },
        { minInstances: 1, maxInstances: 3, cooldownPeriod: 60, lastScaleEvent: { at: '2026-01-02', action: 'scale_down', message: 'Capacity drain complete' } },
      ),
    ).toBeUndefined()

    expect(
      resolveCapacityDrainForMerge(
        { minInstances: 1, maxInstances: 3, cooldownPeriod: 60, capacityDrain: { startedAt: '2026-01-01', kickMessage: 'keep' } },
        { minInstances: 1, maxInstances: 3, cooldownPeriod: 60, capacityDrain: { startedAt: '2026-01-02' } },
      ),
    ).toEqual({ startedAt: '2026-01-02', kickMessage: 'keep' })

    expect(
      resolveCapacityDrainForMerge(
        { minInstances: 1, maxInstances: 3, cooldownPeriod: 60, capacityDrain: { startedAt: '2026-01-01' } },
        { minInstances: 1, maxInstances: 3, cooldownPeriod: 60, lastScaleEvent: { at: '2026-01-02', action: 'scale_up', message: 'Scaled up' } },
      ),
    ).toBeUndefined()

    expect(
      resolveCapacityDrainForMerge(
        undefined,
        { minInstances: 1, maxInstances: 3, cooldownPeriod: 60, lastScaleEvent: { at: '2026-01-02', action: 'scale_down', message: 'Capacity drain started' } },
      ),
    ).toEqual({ startedAt: '2026-01-02' })

    const g1 = { id: 'g1', name: 'G1', servers: ['s1'], template: { id: 't1', name: 'T1' }, templateId: 't1', templateDeploy: { status: 'ok' }, templateDrift: { drifted: false }, templateSync: { synced: true } } as unknown as Parameters<typeof mergeGroupUpdate>[0]
    const merged = mergeGroupUpdate(g1, { id: 'g1', name: 'G1-new', templateId: 't1' } as unknown as Parameters<typeof mergeGroupUpdate>[1])
    expect(merged.template).toEqual({ id: 't1', name: 'T1' })
    expect(merged.templateDeploy).toBeDefined()

    const moved = syncGroupMembershipOnServerChange(
      [{ id: 'g1', servers: ['s1'] }, { id: 'g2', servers: [] }] as Parameters<typeof syncGroupMembershipOnServerChange>[0],
      { id: 's1', groupId: 'g1' },
      { id: 's1', groupId: 'g2' },
    )
    expect(moved?.[0].servers).toEqual([])
    expect(moved?.[1].servers).toEqual(['s1'])
    expect(syncGroupMembershipOnServerChange(undefined, { id: 's1' }, undefined)).toBeUndefined()
    expect(upsertServerInList(undefined, { id: 's1', status: 1, statusRaw: 'running' })).toBeUndefined()
    expect(upsertServerInList([], { id: 's1', status: 1, statusRaw: 'running' })).toHaveLength(1)
    expect(removeServerFromList(undefined, 's1')).toBeUndefined()
    expect(upsertGroupInList(undefined, g1)).toBeUndefined()
    expect(upsertGroupInList([], g1)).toHaveLength(1)
    expect(removeGroupFromList(undefined, 'g1')).toBeUndefined()
    expect(upsertNodeInList(undefined, { id: 'n1' } as Parameters<typeof upsertNodeInList>[1])).toBeUndefined()
    expect(upsertNodeInList([], { id: 'n1' } as Parameters<typeof upsertNodeInList>[1])).toHaveLength(1)

    const qc = new QueryClient()
    patchDashboardServerStatus(qc, 's1', ServerStatus.RUNNING)
    patchDashboardNodeLiveFields(qc, 'n1', {})
    qc.setQueryData(['nodes'], [{ id: 'n1', resources: { cpu: 4, memory: 8192, disk: 100 }, allocatedResources: { cpu: 1, memory: 1024, disk: 10 } }])
    qc.setQueryData(['node', 'n1'], { id: 'n1', resources: { cpu: 4, memory: 8192, disk: 100 }, allocatedResources: { cpu: 1, memory: 1024, disk: 10 } })
    patchDashboardNodeLiveFields(qc, 'n1', {
      resources: { cpu: 8, memory: 16384, disk: 200 },
      allocatedResources: { cpu: 2, memory: 2048, disk: 20 },
    })
    expect((qc.getQueryData(['node', 'n1']) as { resources: { cpu: number } }).resources.cpu).toBe(8)
  })

  it('covers server-normalize, server-bulk-actions, workload-health, template-variables, api-url, debug-source, registration, setup-url, snapshot-settings, idempotency, and jobs-ui edges', () => {
    // server-normalize
    expect(getServerDisplayStatus({ statusRaw: 'provisioning', liveStatus: ServerStatus.RUNNING })).toBe(ServerStatus.PROVISIONING)
    expect(getServerDisplayStatus({ liveStatusRaw: 'running' })).toBe(ServerStatus.RUNNING)
    expect(getServerDisplayStatus({ statusRaw: 'starting' })).toBe(ServerStatus.STARTING)
    expect(getServerDisplayStatus({ status: 'crashed' })).toBe(ServerStatus.CRASHED)
    expect(getServerDisplayStatus({})).toBe(ServerStatus.STOPPED)
    expect(getServerDisplayStatusRaw({ statusRaw: 'ERROR' })).toBe('error')
    expect(getServerDisplayStatusRaw({ status: ServerStatus.RUNNING })).toBe('running')
    expect(getServerDisplayStatusRaw({ status: 'stopped' })).toBe('stopped')
    expect(getServerDisplayStatusRaw({})).toBe('stopped')
    expect(normalizeServersFromApi(null)).toEqual([])
    expect(normalizeServerFromApi({ status: 'running', liveStatus: 'running', managementType: 'standalone', type: 'java', software: 'paper' }).statusRaw).toBe('running')

    // server-bulk-actions
    const prov = { id: 'p1', name: 'P1', status: ServerStatus.PROVISIONING, statusRaw: 'provisioning' }
    const grpStopped = { id: 'g1', name: 'G1', status: ServerStatus.STOPPED, managementType: ServerManagementType.GROUP }
    const grpCrashed = { id: 'g2', name: 'G2', status: ServerStatus.CRASHED, managementType: ServerManagementType.GROUP }
    expect(classifyBulkTargets([prov], 'start').skipped[0]?.reason).toBe('provisioning')
    expect(classifyBulkTargets([grpStopped, grpCrashed], 'start').eligible).toHaveLength(1)
    expect(classifyBulkTargets([grpStopped], 'delete').skipped[0]?.reason).toBe('group-managed')
    expect(formatBulkSummaryToast({ action: 'start', succeeded: 0, failed: 0, skipped: [] })).toBe('No servers to start')
    expect(formatBulkSummaryToast({ action: 'stop', succeeded: 0, failed: 0, skipped: [{ server: prov, reason: 'provisioning' }] })).toContain('1 provisioning')
    expect(bulkSummaryToastLevel({ succeeded: 0, failed: 2 })).toBe('error')
    expect(bulkSummaryToastLevel({ succeeded: 1, failed: 1 })).toBe('message')
    expect(bulkSummaryToastLevel({ succeeded: 0, failed: 0 })).toBe('message')
    expect(bulkActionDisabledReason('start', classifyBulkTargets([prov], 'start'))).toBe('All selected are still provisioning')
    expect(bulkActionDisabledReason('console', classifyBulkTargets([grpStopped], 'console'))).toBe('No selected servers are running')
    expect(selectAllVisibleIds([{ id: 'a' }, { id: 'b' }])).toEqual(new Set(['a', 'b']))
    expect(pruneSelectedIds(new Set(['a', 'b']), ['a'])).toEqual(new Set(['a']))
    expect(capMultiConsoleIds(Array.from({ length: 25 }, (_, i) => `s${i}`)).truncated).toBe(5)

    // workload-health
    expect(isGroupErrorStatus(null)).toBe(false)
    expect(isGroupErrorStatus(GroupStatus.ERROR)).toBe(true)
    expect(isGroupErrorStatus('error')).toBe(true)
    expect(countProblemServers(undefined)).toBe(0)
    expect(countErrorGroups(undefined)).toBe(0)
    const issues = buildWorkloadHealthIssues({
      servers: [
        normalizeServerFromApi({ id: 's1', name: 'S1', status: 'crashed', groupId: 'g-auto' }),
        normalizeServerFromApi({ id: 's2', name: 'S2', status: 'error', groupId: 'g-warn' }),
        normalizeServerFromApi({ id: 's3', name: 'S3', status: 'running', groupId: 'g-warn' }),
        normalizeServerFromApi({ id: 's4', name: 'S4', status: 'error', groupId: null }),
        normalizeServerFromApi({ id: 's5', name: 'S5', status: 'crashed', groupId: null }),
      ] as unknown as Parameters<typeof buildWorkloadHealthIssues>[0]['servers'],
      groups: [
        { id: 'g-err-1', name: 'Err1', status: 'error' },
        { id: 'g-err-2', name: 'Err2', status: 'error' },
        { id: 'g-err-3', name: 'Err3', status: 'error' },
        { id: 'g-err-4', name: 'Err4', status: 'error' },
        { id: 'g-auto', name: 'AutoAllBad', status: 'active', managementType: 'group', scaling: { enabled: true, minInstances: 1, maxInstances: 2, cooldownPeriod: 60 } },
        { id: 'g-warn', name: 'WarnGrp', status: 'active', scaling: { minInstances: 1, maxInstances: 2, cooldownPeriod: 60, lastScaleEvent: { action: 'warning', message: 'Quota tight' } } },
      ] as unknown as Parameters<typeof buildWorkloadHealthIssues>[0]['groups'],
    })
    expect(issues.map((i) => i.id)).toEqual(['servers-problem', 'groups-error', 'groups-warning'])
    expect(issues[0]?.description).toContain('+1 more')
    expect(issues[1]?.description).toContain('+2 more')

    // template-variables
    expect(getVariablesByCategory('network').length).toBeGreaterThan(0)
    expect(findVariablesInContent('{{SERVER_NAME}} {{SERVER_NAME}}')).toEqual(['SERVER_NAME'])
    expect(replaceVariables('Hi {{SERVER_NAME}} {{UNKNOWN}}', { SERVER_NAME: 'A' })).toBe('Hi A {{UNKNOWN}}')
    expect(getPreviewValues().SERVER_IP).toBe('node-01.example.com')
    expect(highlightVariables('a {{MOTD}} b')).toEqual([{ start: 2, end: 10, variable: 'MOTD' }])

    // api-url
    const origApiBase = config.api.baseUrl
    config.api.baseUrl = `https://${TEST_PUBLIC_HOST}`
    expect(buildApiUrl('/api/health')).toBe(`https://${TEST_PUBLIC_HOST}/api/health`)
    config.api.baseUrl = 'http://[::bad'
    expect(buildApiUrl('/api/health')).toBe('/api/health')
    config.api.baseUrl = origApiBase

    // debug-request-source
    expect(deriveDebugSourceFromPath('/')).toBe('home-page')
    expect(deriveDebugSourceFromPath('/servers/12345/console')).toBe('servers-detail-console-page')
    expect(deriveDebugSourceFromPath('/servers/abc12345def/files')).toBe('servers-detail-files-page')
    expect(createDebugHeaders('custom-source')[DEBUG_SOURCE_HEADER]).toBe('custom-source')
    const rec: Record<string, string> = { [DEBUG_SOURCE_HEADER]: 'already-set' }
    applyDebugSourceHeader(rec, 'new-src')
    expect(rec[DEBUG_SOURCE_HEADER]).toBe('already-set')
    expect(mergeDebugHeaders(undefined, 'merged-src').get(DEBUG_SOURCE_HEADER)).toBe('merged-src')

    // registration-snippet
    config.api.baseUrl = ''
    expect(getRegistrationBackendUrl()).toContain('http')
    config.api.baseUrl = origApiBase
    expect(buildRegistrationSnippet('token', 'tok-1')).toBe('tok-1')
    expect(buildRegistrationSnippet('aelion-daemon', 'tok-1', `https://${TEST_PUBLIC_HOST}`)).toContain('aelion-daemon register')

    // setup-url-warnings (no private IPs)
    expect(isTrustedInsecureHost(null)).toBe(false)
    expect(isTrustedInsecureHost('localhost')).toBe(true)
    expect(isTrustedInsecureHost('127.0.0.1')).toBe(true)
    expect(isTrustedInsecureHost('[::1]')).toBe(true)
    expect(isTrustedInsecureHost(TEST_PUBLIC_HOST)).toBe(false)
    expect(getSetupUrlWarnings('http://localhost:8080', TEST_PUBLIC_HOST).length).toBe(1)
    expect(getSetupUrlWarnings(`http://${TEST_PUBLIC_IP}:8080`, TEST_PUBLIC_HOST).length).toBe(1)
    expect(getSetupUrlWarnings('not-a-url', TEST_PUBLIC_HOST)).toEqual([])

    // snapshot-settings
    expect(flatToSnapshotForms({ scheduleEnabled: false, intervalMinutes: 60, includeWorlds: true, includeLogs: false, includeCache: false, offsiteEnabled: true, offsiteTarget: 'minio', offsiteConfig: { endpoint: `https://${TEST_PUBLIC_HOST}` } }).offsite.provider).toBe('MinIO')
    expect(offsiteFormToFlatPayload({ enabled: true, provider: 'MinIO', bucket: 'b', region: '', endpoint: `https://${TEST_PUBLIC_HOST}`, accessKeyId: 'k', secretAccessKey: 's' }).offsiteTarget).toBe('minio')
    expect(formatOffsiteTargetLabel(false, 's3', 'b')).toBe('Disabled')
    expect(formatOffsiteTargetLabel(true, 'minio', 'b')).toBe('MinIO (b)')

    // idempotency
    const k1 = getIdempotencyKey('scope-a')
    expect(getIdempotencyKey('scope-a')).toBe(k1)
    clearIdempotencyKey('scope-a')
    expect(getIdempotencyKey('scope-a')).not.toBe(k1)

    // jobs-ui
    expect(canReadJobs(null)).toBe(false)
    expect(canReadAllJobs({ role: 'user', permissions: ['jobs.read.all'] })).toBe(true)
    expect(canManageJobs({ role: 'user', permissions: ['jobs.delete'] })).toBe(true)
    expect(getJobDetail({ id: 'j', type: 't', status: JobStatus.COMPLETED, progress: 100, createdAt: '2026-01-01', result: 'not-json' })).toBe('not-json')
    const trigger = document.createElement('button')
    trigger.setAttribute('data-global-jobs-trigger', '')
    const clickSpy = vi.fn()
    trigger.addEventListener('click', clickSpy)
    document.body.appendChild(trigger)
    openJobsDrawer()
    expect(clickSpy).toHaveBeenCalledTimes(1)
    trigger.remove()
  })
})
