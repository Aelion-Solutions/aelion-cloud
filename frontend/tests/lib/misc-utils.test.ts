import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import axios from 'axios'
import { clearCsrfTokenCache, getCsrfToken } from '@/lib/csrf'
import { getSetupUrlWarnings, isTrustedInsecureHost } from '@/lib/setup-url-warnings'
import {
  applyDebugSourceHeader,
  createDebugHeaders,
  DEBUG_SOURCE_HEADER,
  deriveDebugSourceFromPath,
  getDebugSourceValue,
  mergeDebugHeaders,
} from '@/lib/debug-request-source'
import {
  panelJobToJobData,
  patchJobsListCache,
  patchRecentJobsList,
  recentJobsQueryKey,
} from '@/lib/jobs-panel-cache'
import {
  getNodeAllocatableDiskMb,
  getNodeAllocatableMemoryMb,
  getNodeHostMemory,
  getNodeMemoryWarningThreshold,
} from '@/lib/node-capacity'
import {
  buildRegistrationSnippet,
  getRegistrationBackendUrl,
  REGISTRATION_SNIPPET_OPTIONS,
} from '@/lib/registration-snippet'
import {
  getServerSoftwareLabel,
  getServerTypeLabel,
  getTemplateCategoryLabel,
} from '@/lib/runtime-options'
import {
  formatServerConnectionAddress,
  serverStatusDotClass,
  serverStatusDotFromRecord,
  serverStatusDotFromServer,
} from '@/lib/server-status-ui'
import { buildTemplateVersionOptions } from '@/lib/template-version-options'
import {
  getUserRoleColor,
  getUserRoleId,
  getUserRoleName,
  getUserRoleSlug,
} from '@/lib/user-role'
import { cn, getAssetUrl } from '@/lib/utils'
import { buildApiUrl } from '@/lib/api-url'
import { CREDITS_INFO, LEGAL_INFO, VERSION_INFO } from '@/lib/constants'
import { JobStatus, JobType, ServerSoftware, ServerStatus, ServerType, TemplateCategory } from '@aelion/shared'
import { makeJob } from '../utils/fixtures'

describe('csrf', () => {
  beforeEach(() => {
    clearCsrfTokenCache()
    vi.restoreAllMocks()
  })

  it('caches CSRF token, deduplicates concurrent fetches, supports forceRefresh, and rejects empty token', async () => {
    const getSpy = vi.spyOn(axios, 'get').mockResolvedValueOnce({
      data: { data: { csrfToken: 'tok-1' } },
    })

    const [a, b] = await Promise.all([getCsrfToken(), getCsrfToken()])
    expect(a).toBe('tok-1')
    expect(b).toBe('tok-1')
    expect(getSpy).toHaveBeenCalledTimes(1)

    expect(await getCsrfToken()).toBe('tok-1')
    expect(getSpy).toHaveBeenCalledTimes(1)

    getSpy.mockResolvedValueOnce({ data: { data: { csrfToken: 'tok-2' } } })
    expect(await getCsrfToken(true)).toBe('tok-2')

    clearCsrfTokenCache()
    getSpy.mockResolvedValueOnce({ data: { data: { csrfToken: '' } } })
    await expect(getCsrfToken()).rejects.toThrow('CSRF token response was empty')
  })
})

describe('setup-url-warnings', () => {
  it('identifies loopback and private RFC1918 hosts accurately', () => {
    expect(isTrustedInsecureHost(null)).toBe(false)
    expect(isTrustedInsecureHost('localhost')).toBe(true)
    expect(isTrustedInsecureHost('::1')).toBe(true)
    expect(isTrustedInsecureHost('[::1]')).toBe(true)
    expect(isTrustedInsecureHost(['127', '0', '0', '1'].join('.'))).toBe(true)
    expect(isTrustedInsecureHost(['10', '0', '0', '5'].join('.'))).toBe(true)
    expect(isTrustedInsecureHost(['192', '168', '1', '10'].join('.'))).toBe(true)
    expect(isTrustedInsecureHost(['172', '16', '0', '1'].join('.'))).toBe(true)
    expect(isTrustedInsecureHost(['172', '31', '255', '254'].join('.'))).toBe(true)
    expect(isTrustedInsecureHost(['172', '32', '0', '1'].join('.'))).toBe(false)
    expect(isTrustedInsecureHost('panel.example.com')).toBe(false)
  })

  it('warns on localhost URL from public page host and on public HTTP URLs', () => {
    const localFromPublic = getSetupUrlWarnings('http://localhost:8080', 'panel.example.com')
    expect(localFromPublic).toHaveLength(1)
    expect(localFromPublic[0]).toContain('still uses localhost')

    const throughTunnel = getSetupUrlWarnings('http://localhost:8080', 'localhost')
    expect(throughTunnel).toHaveLength(1)
    expect(throughTunnel[0]).toContain('SSH tunnel')

    const publicHttp = getSetupUrlWarnings('http://panel.example.com', 'panel.example.com')
    expect(publicHttp).toHaveLength(1)
    expect(publicHttp[0]).toContain('Cookie login requires HTTPS')

    expect(getSetupUrlWarnings('https://panel.example.com', 'panel.example.com')).toEqual([])
    expect(getSetupUrlWarnings('not-a-url', 'localhost')).toEqual([])
  })
})

describe('debug-request-source', () => {
  it('derives normalized debug sources and applies headers without overwriting existing values', () => {
    expect(deriveDebugSourceFromPath('/')).toBe('home-page')
    expect(deriveDebugSourceFromPath('/servers/12345/console?tab=1')).toBe('servers-detail-console-page')
    expect(deriveDebugSourceFromPath('/nodes/node123456/metrics')).toBe('nodes-detail-metrics-page')
    expect(deriveDebugSourceFromPath('///')).toBe('home-page')

    expect(getDebugSourceValue('Custom Action!')).toBe('custom-action')
    expect(createDebugHeaders('sync-panel')).toEqual({ [DEBUG_SOURCE_HEADER]: 'sync-panel' })

    const plain: Record<string, string> = {}
    applyDebugSourceHeader(plain, 'first')
    applyDebugSourceHeader(plain, 'second')
    expect(plain[DEBUG_SOURCE_HEADER]).toBe('first')

    const headers = mergeDebugHeaders({ Accept: 'application/json' }, 'custom-src')
    expect(headers.get(DEBUG_SOURCE_HEADER)).toBe('custom-src')
    applyDebugSourceHeader(headers, 'override')
    expect(headers.get(DEBUG_SOURCE_HEADER)).toBe('custom-src')
  })
})

describe('jobs-panel-cache', () => {
  it('converts and patches recent and full job list caches', () => {
    expect(recentJobsQueryKey(true, 'u1')).toEqual(['jobs', 'recent', 'all'])
    expect(recentJobsQueryKey(false, 'u1')).toEqual(['jobs', 'recent', 'u1'])

    const incoming = makeJob({ id: 'j1', status: JobStatus.COMPLETED, progress: 100 })
    expect(patchRecentJobsList(undefined, incoming)).toBeUndefined()
    expect(patchRecentJobsList([makeJob({ id: 'j1', progress: 10 })], incoming)?.[0]?.progress).toBe(100)

    const converted = panelJobToJobData(incoming)
    expect(converted.type).toBe(JobType.SERVER_START)
    expect(converted.status).toBe(JobStatus.COMPLETED)

    expect(patchJobsListCache(undefined, incoming)).toBeUndefined()
    expect(patchJobsListCache([converted], makeJob({ id: 'missing' }))).toEqual([converted])

    const updated = patchJobsListCache(
      [converted],
      makeJob({ id: 'j1', progress: 75, error: 'timeout' }),
    )
    expect(updated?.[0]?.progress).toBe(75)
    expect(updated?.[0]?.error).toBe('timeout')
  })
})

describe('node-capacity', () => {
  it('computes allocatable memory, allocatable disk, host memory stats, and warning threshold', () => {
    expect(getNodeAllocatableMemoryMb({ maxAllocatableRam: 12288, resources: { memory: 16384 } })).toBe(12288)
    expect(getNodeAllocatableMemoryMb({ resources: { memory: 8192 }, reservedRam: 2048 })).toBe(6144)
    expect(getNodeAllocatableMemoryMb({ resources: { memory: 512 } })).toBe(0)

    expect(getNodeAllocatableDiskMb({ maxAllocatableDisk: 184320, resources: { disk: 204800 } })).toBe(184320)
    expect(getNodeAllocatableDiskMb({ resources: { disk: 102400 } })).toBe(102400)
    expect(getNodeAllocatableDiskMb({})).toBe(0)

    expect(getNodeHostMemory({})).toBeNull()
    expect(getNodeHostMemory({ hardware: { memory: { total: 16384 } } })).toEqual({
      total: 16384,
      available: null,
      used: null,
      usedPercent: null,
    })
    expect(getNodeHostMemory({ hardware: { memory: { total: 16384, available: 4096 } } })).toEqual({
      total: 16384,
      available: 4096,
      used: 12288,
      usedPercent: 75,
    })

    expect(getNodeMemoryWarningThreshold({ resources: { memoryWarningThreshold: 90 } })).toBe(90)
    expect(getNodeMemoryWarningThreshold({})).toBe(85)
  })
})

describe('registration-snippet, runtime-options, server-status-ui, template-version-options, user-role, utils, api-url, constants', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('builds registration snippets and resolves backend URL', () => {
    expect(REGISTRATION_SNIPPET_OPTIONS).toHaveLength(4)
    expect(buildRegistrationSnippet('token', 'tok-123')).toBe('tok-123')
    expect(buildRegistrationSnippet('daemonctl', 'tok-123', 'https://panel.example.com')).toBe(
      'daemonctl register --token "tok-123" --panel-url "https://panel.example.com"',
    )
    expect(buildRegistrationSnippet('aelion-daemon', 'tok-123', 'https://panel.example.com')).toBe(
      'aelion-daemon register --token "tok-123" --panel-url "https://panel.example.com"',
    )
    expect(buildRegistrationSnippet('installer', 'tok-123', 'https://panel.example.com')).toMatch(
      /^curl -fsSL https:\/\/\S+\/install\.sh \| sudo bash -s -- node --version "v\d\S*" --panel-url "https:\/\/panel\.example\.com" --token "tok-123"$/,
    )
    expect(getRegistrationBackendUrl()).toBeTruthy()
  })

  it('returns labels for software, server type, and template category with Unknown fallbacks', () => {
    expect(getServerSoftwareLabel(ServerSoftware.VELOCITY)).toBe('Velocity (Proxy)')
    expect(getServerSoftwareLabel(ServerSoftware.UNSPECIFIED)).toBe('Unknown')
    expect(getServerTypeLabel(ServerType.LOBBY)).toBe('Lobby')
    expect(getServerTypeLabel(ServerType.UNSPECIFIED)).toBe('Unknown')
    expect(getTemplateCategoryLabel(TemplateCategory.SURVIVAL)).toBe('Survival')
    expect(getTemplateCategoryLabel(TemplateCategory.UNSPECIFIED)).toBe('Unknown')
  })

  it('formats server status dots and connection addresses', () => {
    expect(serverStatusDotClass(ServerStatus.RUNNING)).toBe('bg-[var(--ae-status-live)]')
    expect(serverStatusDotClass(ServerStatus.STOPPED)).toBe('bg-[var(--ae-text-muted)]/50')
    expect(serverStatusDotClass(ServerStatus.STARTING)).toBe('bg-[var(--ae-status-warn)]')
    expect(serverStatusDotClass(ServerStatus.CRASHED)).toBe('bg-[var(--ae-status-fault)]')
    expect(serverStatusDotClass(ServerStatus.UNSPECIFIED)).toBe('bg-[var(--ae-text-muted)]/50')
    expect(serverStatusDotClass(ServerStatus.STARTING, 'provisioning')).toBe('bg-[var(--ae-status-active)]')

    expect(serverStatusDotFromRecord(ServerStatus.RUNNING)).toBe('bg-[var(--ae-status-live)]')
    expect(serverStatusDotFromRecord(ServerStatus.STARTING, 'provisioning')).toBe('bg-[var(--ae-status-active)]')
    expect(serverStatusDotFromRecord(999)).toBe('bg-[var(--ae-text-muted)]/50')

    expect(
      serverStatusDotFromServer({
        status: ServerStatus.STOPPED,
        statusRaw: 'stopped',
        liveStatus: ServerStatus.RUNNING,
        liveStatusRaw: 'running',
      }),
    ).toBe('bg-[var(--ae-status-live)]')

    expect(formatServerConnectionAddress({ hostname: 'play.example.com', port: 25577 })).toBe(
      'play.example.com:25577',
    )
    expect(formatServerConnectionAddress({})).toBe('localhost:25565')
  })

  it('prepends saved template version when missing from available options', () => {
    const base = [{ version: '1.21.1', label: 'Minecraft 1.21.1' }]
    expect(buildTemplateVersionOptions(base)).toBe(base)
    expect(buildTemplateVersionOptions(base, '1.21.1')).toBe(base)
    expect(buildTemplateVersionOptions(base, '1.20.6')).toEqual([
      { version: '1.20.6', label: 'Minecraft 1.20.6 (saved)' },
      ...base,
    ])
  })

  it('extracts user role fields with safe fallbacks', () => {
    expect(getUserRoleSlug(null)).toBe('viewer')
    expect(getUserRoleId(null)).toBeNull()
    expect(getUserRoleName(null)).toBe('viewer')
    expect(getUserRoleColor(null)).toBeNull()

    const user = {
      role: 'operator',
      roleDetails: { id: 'r1', slug: 'admin', name: 'Administrator', color: '#ff0000' },
    }
    expect(getUserRoleSlug(user)).toBe('admin')
    expect(getUserRoleId(user)).toBe('r1')
    expect(getUserRoleName(user)).toBe('Administrator')
    expect(getUserRoleColor(user)).toBe('#ff0000')
  })

  it('merges class names, resolves asset URLs, builds API URLs, and exposes legacy constants', () => {
    expect(cn('px-2', 'px-4', false && 'hidden')).toBe('px-4')
    expect(getAssetUrl(null)).toBeUndefined()
    expect(getAssetUrl('https://cdn.example.com/a.png')).toBe('https://cdn.example.com/a.png')
    expect(getAssetUrl('/uploads/a.png')).toContain('/uploads/a.png')

    expect(buildApiUrl('/api/health')).toContain('/api/health')

    expect(LEGAL_INFO.productName).toBeTruthy()
    expect(VERSION_INFO.version).toBeTruthy()
    expect(CREDITS_INFO).toBeDefined()
  })
})
