'use client'

import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { JobStatus } from '@aelion/shared'
import {
  Puzzle,
  RefreshCw,
  Package,
  Pin,
  RotateCcw,
  SlidersHorizontal,
  SearchCheck,
} from 'lucide-react'
import { toast } from 'sonner'
import { useJob } from '@/hooks/use-job'
import { api } from '@/lib/api'
import { formatBytes } from '@/lib/format-memory'
import { cn } from '@/lib/utils'
import {
  ActionButton,
  CheckboxControl,
  ConfirmModal,
  Divider,
  EmptyView,
  Field,
  LedgerTable,
  ProgressMeter,
  SelectField,
  SkeletonBlock,
  SwitchControl,
  Tag,
  VantageModal,
  type LedgerColumn,
} from '@/ui'
import { BackendOfflineNotice } from './backend-offline-notice'
import { CustomSourcesSection } from './custom-sources-section'
import { PluginScopeDialog, formatPluginScopeSummary } from './plugin-scope-dialog'
import { PluginInventorySection } from './plugin-inventory-section'
import { AdminPanel, AdminPanelBody, AdminPanelHeader, formatAdminError } from './admin-surface'
import type { PluginRollbackResult, PluginScope, PluginUpdateCheckResult } from '@/types/api-responses'

interface PluginsTabProps {
  enabled: boolean
}

interface AeroPluginSettings {
  'plugins.enabled'?: boolean | string
  pluginVersion?: string
  githubRepo?: string
  controlPort?: number | string
  panelInsecureSsl?: boolean | string
}

interface CachedVersionSummary {
  version: string
  jarCount: number
  totalBytes: number
  modifiedAt: string | null
}

interface PluginStatus {
  enabled: boolean
  pinnedVersion: string
  tracking: 'latest' | 'pinned'
  selectedVersion: string | null
  latestRemoteVersion: string | null
  githubRepo: string
  tokenConfigured: boolean
  cachePath: string
  cachedVersions: string[]
  cachedVersionSummaries: CachedVersionSummary[]
  remoteError: string | null
}

interface CatalogPackage {
  id: string
  displayName: string
  description: string
  role: 'required' | 'recommended' | 'optional' | 'planned'
  availability: 'available' | 'coming_soon'
  defaultGithubRepo: string
  softwares: string[]
  moduleOnly?: boolean
  artifacts: Array<{ kind: string; prefix?: string }>
  scope?: PluginScope | null
  status: PluginStatus | null
}

interface CatalogResponse {
  packages: CatalogPackage[]
  aero: PluginStatus | null
}

type CacheConfirm =
  | { kind: 'delete'; packageId: string; displayName: string; version: string }
  | { kind: 'clear'; packageId: string; displayName: string; mode: 'unused' | 'all' }

function roleLabel(role: CatalogPackage['role']): string {
  if (role === 'required') return 'Required'
  if (role === 'recommended') return 'Recommended'
  if (role === 'optional') return 'Optional'
  return 'Planned'
}

function jobResultRecord(job: { result?: unknown } | undefined): Record<string, unknown> | null {
  if (typeof job?.result !== 'object' || !job?.result) return null
  return job.result as Record<string, unknown>
}

function jobResultField(job: { result?: unknown } | undefined, key: string): string | null {
  const result = jobResultRecord(job)
  if (!result) return null
  const nested = result.data
  if (nested && typeof nested === 'object') {
    const value = (nested as Record<string, unknown>)[key]
    if (typeof value === 'string' && value.trim().length > 0) return value
  }
  const flat = result[key]
  return typeof flat === 'string' && flat.trim().length > 0 ? flat : null
}

function jobResultNumber(job: { result?: unknown } | undefined, key: string): number {
  const result = jobResultRecord(job)
  if (!result) return 0
  const nested = result.data
  if (nested && typeof nested === 'object' && key in (nested as Record<string, unknown>)) {
    const value = (nested as Record<string, unknown>)[key]
    const parsed = Number(value)
    if (Number.isFinite(parsed)) return parsed
  }
  if (key in result) {
    const parsed = Number(result[key])
    if (Number.isFinite(parsed)) return parsed
  }
  return 0
}

export function PluginsTab({ enabled }: PluginsTabProps) {
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState({
    pluginsEnabled: true,
    pluginVersion: '',
    githubRepo: 'Aelion-Solutions/aelion-aero',
    controlPort: '25580',
    panelInsecureSsl: false,
  })
  const [cachePackageId, setCachePackageId] = useState<string>('aero')
  const [activePrefetchJobId, setActivePrefetchJobId] = useState<string | null>(null)
  const [prefetchPackageId, setPrefetchPackageId] = useState<string | null>(null)
  const [cacheConfirm, setCacheConfirm] = useState<CacheConfirm | null>(null)
  const [pinTarget, setPinTarget] = useState<CatalogPackage | null>(null)
  const [pinVersionInput, setPinVersionInput] = useState('')
  const [rollbackTarget, setRollbackTarget] = useState<CatalogPackage | null>(null)
  const [rollbackVersion, setRollbackVersion] = useState('')
  const [rollbackRolloutGroups, setRollbackRolloutGroups] = useState(true)
  const [scopeTarget, setScopeTarget] = useState<CatalogPackage | null>(null)

  const catalogQuery = useQuery({
    queryKey: ['plugins', 'aelion'],
    queryFn: async () => {
      const response = await api.get('/api/plugins/aelion')
      return response.data.data as CatalogResponse
    },
    enabled,
  })

  const settingsQuery = useQuery({
    queryKey: ['settings', 'aero'],
    queryFn: async () => {
      const response = await api.get('/api/settings/category/aero')
      return response.data.data as AeroPluginSettings
    },
    enabled,
  })

  const { data: prefetchJob } = useJob(activePrefetchJobId, !!activePrefetchJobId)

  useEffect(() => {
    if (!settingsQuery.data) return
    const s = settingsQuery.data
    setDraft({
      pluginsEnabled:
        String(s['plugins.enabled'] ?? true) !== 'false' && s['plugins.enabled'] !== false,
      pluginVersion: String(s.pluginVersion ?? ''),
      githubRepo: String(s.githubRepo ?? 'Aelion-Solutions/aelion-aero'),
      controlPort: String(s.controlPort ?? '25580'),
      panelInsecureSsl:
        String(s.panelInsecureSsl ?? false) === 'true' || s.panelInsecureSsl === true,
    })
  }, [settingsQuery.data])

  useEffect(() => {
    if (!prefetchJob || !activePrefetchJobId) return

    if (prefetchJob.status === JobStatus.COMPLETED) {
      const message = jobResultField(prefetchJob, 'message')
      const failedCount = jobResultNumber(prefetchJob, 'failedCount')
      if (failedCount > 0) {
        toast.error(message || `Prefetch completed with ${failedCount} failure(s)`)
      } else {
        toast.success(message || 'Plugin JARs cached')
      }
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'aelion'] })
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
      setActivePrefetchJobId(null)
      setPrefetchPackageId(null)
    } else if (prefetchJob.status === JobStatus.FAILED || prefetchJob.status === JobStatus.CANCELLED) {
      toast.error(prefetchJob.error || 'Plugin prefetch failed')
      setActivePrefetchJobId(null)
      setPrefetchPackageId(null)
    }
  }, [prefetchJob, activePrefetchJobId, queryClient])

  const saveMutation = useMutation({
    mutationFn: async () => {
      await api.put('/api/settings/category/aero', {
        settings: {
          'plugins.enabled': draft.pluginsEnabled,
          pluginVersion: draft.pluginVersion,
          githubRepo: draft.githubRepo,
          controlPort: Number(draft.controlPort) || 25580,
          panelInsecureSsl: draft.panelInsecureSsl,
        },
      })
    },
    onSuccess: async () => {
      toast.success('Plugin settings saved')
      await queryClient.invalidateQueries({ queryKey: ['settings', 'aero'] })
      await queryClient.invalidateQueries({ queryKey: ['plugins', 'aelion'] })
    },
    onError: (error) => toast.error(formatAdminError(error, 'Failed to save plugin settings')),
  })

  const prefetchMutation = useMutation({
    mutationFn: async (packageId: string) => {
      const response = await api.post(`/api/plugins/aelion/${packageId}/prefetch`)
      return response.data.data as { jobId: string }
    },
    onSuccess: (data, packageId) => {
      if (!data?.jobId) {
        toast.error('Failed to queue plugin prefetch')
        return
      }
      setPrefetchPackageId(packageId)
      setActivePrefetchJobId(data.jobId)
      toast.info('Plugin prefetch started')
      void queryClient.invalidateQueries({ queryKey: ['jobs'] })
    },
    onError: (error) => toast.error(formatAdminError(error, 'Failed to prefetch plugin JARs')),
  })

  const deleteVersionMutation = useMutation({
    mutationFn: async ({ packageId, version }: { packageId: string; version: string }) => {
      const response = await api.delete(
        `/api/plugins/aelion/${packageId}/cache/${encodeURIComponent(version)}`,
      )
      return response.data.data as { packageId: string; version: string; deleted: boolean }
    },
    onSuccess: (data) => {
      toast.success(`Deleted cached v${data.version}`)
      setCacheConfirm(null)
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'aelion'] })
    },
    onError: (error) => toast.error(formatAdminError(error, 'Failed to delete cached version')),
  })

  const clearCacheMutation = useMutation({
    mutationFn: async ({ packageId, mode }: { packageId: string; mode: 'unused' | 'all' }) => {
      const response = await api.delete(`/api/plugins/aelion/${packageId}/cache`, {
        params: { mode },
      })
      return response.data.data as {
        packageId: string
        mode: 'unused' | 'all'
        keptVersion: string | null
        deletedVersions: string[]
      }
    },
    onSuccess: (data) => {
      if (data.deletedVersions.length === 0) {
        toast.success(data.mode === 'unused' ? 'No unused cache versions' : 'Cache already empty')
      } else if (data.mode === 'unused') {
        toast.success(
          data.keptVersion
            ? `Cleared ${data.deletedVersions.length} unused version(s); kept v${data.keptVersion}`
            : `Cleared ${data.deletedVersions.length} unused version(s)`,
        )
      } else {
        toast.success(`Cleared ${data.deletedVersions.length} cached version(s)`)
      }
      setCacheConfirm(null)
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'aelion'] })
    },
    onError: (error) => toast.error(formatAdminError(error, 'Failed to clear plugin cache')),
  })

  const checkUpdatesMutation = useMutation({
    mutationFn: async () => {
      const response = await api.post('/api/plugins/check-updates')
      return (response.data?.data ?? {}) as PluginUpdateCheckResult
    },
    onSuccess: (data) => {
      const updates = data.updatesAvailable ?? 0
      toast.success(
        updates > 0
          ? `Update check complete: ${updates} update(s) available`
          : 'Plugin update check complete — all up to date',
      )
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'aelion'] })
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'custom'] })
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'inventory'] })
    },
    onError: (error) => toast.error(formatAdminError(error, 'Failed to check for plugin updates')),
  })

  const pinVersionMutation = useMutation({
    mutationFn: async ({ packageId, version }: { packageId: string; version: string }) => {
      const normalized = version.trim().replace(/^v/, '')
      await api.put(`/api/plugins/aelion/${encodeURIComponent(packageId)}/pin`, {
        version: normalized,
      })
      return { packageId, version: normalized }
    },
    onSuccess: ({ version }) => {
      toast.success(version ? `Pinned version to v${version}` : 'Unpinned — tracking latest release')
      setPinTarget(null)
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'aelion'] })
      void queryClient.invalidateQueries({ queryKey: ['settings', 'aero'] })
    },
    onError: (error) => toast.error(formatAdminError(error, 'Failed to update pinned version')),
  })

  const rollbackMutation = useMutation({
    mutationFn: async ({
      packageId,
      targetVersion,
      rolloutAffectedGroups,
    }: {
      packageId: string
      targetVersion?: string
      rolloutAffectedGroups: boolean
    }) => {
      const body: Record<string, unknown> = { rolloutAffectedGroups }
      if (targetVersion && targetVersion !== '__previous__') {
        body.targetVersion = targetVersion
      }
      const response = await api.post(`/api/plugins/${encodeURIComponent(packageId)}/rollback`, body)
      return (response.data?.data ?? {}) as PluginRollbackResult
    },
    onSuccess: (data) => {
      const ver = data.rolledBackTo || data.targetVersion
      toast.success(
        data.message || (ver ? `Rolled back plugin to v${ver}` : 'Plugin rollback initiated'),
      )
      setRollbackTarget(null)
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'aelion'] })
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'inventory'] })
      void queryClient.invalidateQueries({ queryKey: ['groups'] })
    },
    onError: (error) => toast.error(formatAdminError(error, 'Failed to roll back plugin')),
  })

  const packages = useMemo(() => catalogQuery.data?.packages ?? [], [catalogQuery.data?.packages])
  const availablePackages = useMemo(
    () => packages.filter((pkg) => pkg.availability === 'available'),
    [packages],
  )

  useEffect(() => {
    if (availablePackages.length === 0) return
    if (!availablePackages.some((pkg) => pkg.id === cachePackageId)) {
      setCachePackageId(availablePackages[0].id)
    }
  }, [availablePackages, cachePackageId])

  const aero = useMemo(() => packages.find((pkg) => pkg.id === 'aero') ?? null, [packages])
  const aeroStatus = aero?.status ?? catalogQuery.data?.aero ?? null
  const cachePackage = availablePackages.find((pkg) => pkg.id === cachePackageId) ?? null
  const cacheStatus = cachePackage?.status ?? null
  const prefetchBusy = prefetchMutation.isPending || !!activePrefetchJobId
  const cacheBusy =
    deleteVersionMutation.isPending || clearCacheMutation.isPending || prefetchBusy

  const prefetchMessage =
    jobResultField(prefetchJob, 'message') ||
    (jobResultField(prefetchJob, 'stage')
      ? `Stage: ${jobResultField(prefetchJob, 'stage')}`
      : null)
  const prefetchPackageName =
    packages.find((pkg) => pkg.id === prefetchPackageId)?.displayName ?? prefetchPackageId

  const catalogColumns = useMemo<LedgerColumn<CatalogPackage>[]>(
    () => [
      {
        id: 'plugin',
        header: 'Plugin',
        render: (pkg) => (
          <div className="min-w-0 space-y-0.5">
            <p className="font-medium text-[var(--ae-text-primary)]">{pkg.displayName}</p>
            <p className="text-[0.75rem] text-[var(--ae-text-secondary)]">{pkg.description}</p>
            <p className="font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
              {pkg.defaultGithubRepo}
              {pkg.softwares.length > 0 ? ` · ${pkg.softwares.join(', ')}` : ''}
            </p>
            {pkg.status?.remoteError ? (
              <p className="text-[0.75rem] text-[var(--ae-status-warn)]">
                GitHub: {pkg.status.remoteError}
              </p>
            ) : null}
          </div>
        ),
      },
      {
        id: 'role',
        header: 'Role and scope',
        render: (pkg) => (
          <div className="space-y-1">
            <p className="text-[0.8125rem] text-[var(--ae-text-secondary)]">{roleLabel(pkg.role)}</p>
            {pkg.availability === 'available' ? (
              <Tag tone="neutral">
                {pkg.moduleOnly ? 'Module list' : formatPluginScopeSummary(pkg.scope)}
              </Tag>
            ) : null}
          </div>
        ),
      },
      {
        id: 'version',
        header: 'Version',
        render: (pkg) => {
          const status = pkg.status
          const selected = status?.selectedVersion
          const latest = status?.latestRemoteVersion
          const versionText =
            pkg.availability !== 'available'
              ? 'Coming soon'
              : selected
                ? `v${selected}${status?.tracking === 'latest' ? ' · latest' : status?.tracking === 'pinned' ? ' · pinned' : ''}${latest && latest !== selected ? ` (GitHub ${latest})` : ''}`
                : latest
                  ? `GitHub v${latest}`
                  : '—'
          return (
            <span className="font-mono text-[0.75rem] text-[var(--ae-text-secondary)]">
              {versionText}
            </span>
          )
        },
      },
      {
        id: 'cache',
        header: 'Cache',
        render: (pkg) => {
          const cacheText =
            pkg.availability !== 'available'
              ? '—'
              : pkg.status?.cachedVersions.length
                ? pkg.status.cachedVersions.map((v) => `v${v}`).join(', ')
                : 'empty'
          return (
            <span className="font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
              {cacheText}
            </span>
          )
        },
      },
      {
        id: 'actions',
        header: 'Actions',
        align: 'right',
        render: (pkg) => {
          if (pkg.availability !== 'available') return null
          const status = pkg.status
          const isPrefetchingThis =
            prefetchBusy && (prefetchPackageId === pkg.id || prefetchMutation.isPending)
          const canRollback = (status?.cachedVersions?.length ?? 0) > 0
          return (
            <div className="inline-grid grid-cols-2 gap-1.5">
              <ActionButton
                variant="outline"
                size="sm"
                aria-label={`Pin ${pkg.displayName}`}
                leadingIcon={<Pin size={13} strokeWidth={1.5} />}
                onClick={() => {
                  setPinTarget(pkg)
                  setPinVersionInput(status?.pinnedVersion ?? '')
                }}
              >
                Pin
              </ActionButton>
              {pkg.moduleOnly ? null : (
                <ActionButton
                  variant="outline"
                  size="sm"
                  aria-label={`Scope ${pkg.displayName}`}
                  leadingIcon={<SlidersHorizontal size={13} strokeWidth={1.5} />}
                  onClick={() => setScopeTarget(pkg)}
                >
                  Scope
                </ActionButton>
              )}
              <ActionButton
                variant="outline"
                size="sm"
                disabled={!canRollback}
                aria-label={`Rollback ${pkg.displayName}`}
                leadingIcon={<RotateCcw size={13} strokeWidth={1.5} />}
                onClick={() => {
                  setRollbackTarget(pkg)
                  setRollbackVersion('__previous__')
                  setRollbackRolloutGroups(true)
                }}
              >
                Rollback
              </ActionButton>
              <ActionButton
                variant="outline"
                size="sm"
                disabled={prefetchBusy}
                onClick={() => prefetchMutation.mutate(pkg.id)}
              >
                {isPrefetchingThis ? 'Prefetching' : 'Prefetch'}
              </ActionButton>
            </div>
          )
        },
      },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [prefetchBusy, prefetchPackageId, prefetchMutation.isPending],
  )

  const cacheColumns = useMemo<LedgerColumn<CachedVersionSummary>[]>(
    () => [
      {
        id: 'version',
        header: 'Version',
        render: (summary) => {
          const isActive = cacheStatus?.selectedVersion === summary.version
          return (
            <div className="flex items-center gap-2">
              <span className="font-mono text-[0.8125rem]">v{summary.version}</span>
              {isActive ? <Tag tone="live">Active</Tag> : null}
            </div>
          )
        },
      },
      {
        id: 'jars',
        header: 'JARs',
        numeric: true,
        render: (summary) => (
          <span className="text-[var(--ae-text-secondary)]">{summary.jarCount}</span>
        ),
      },
      {
        id: 'size',
        header: 'Size',
        align: 'right',
        numeric: true,
        render: (summary) => (
          <span className="text-[var(--ae-text-muted)]">
            {summary.totalBytes > 0 ? formatBytes(summary.totalBytes) : '—'}
          </span>
        ),
      },
      {
        id: 'action',
        header: '',
        align: 'right',
        render: (summary) => (
          <ActionButton
            variant="outline"
            size="sm"
            disabled={cacheBusy}
            onClick={() => {
              if (!cachePackage) return
              setCacheConfirm({
                kind: 'delete',
                packageId: cachePackage.id,
                displayName: cachePackage.displayName,
                version: summary.version,
              })
            }}
          >
            Delete
          </ActionButton>
        ),
      },
    ],
    [cacheBusy, cachePackage, cacheStatus?.selectedVersion],
  )

  const confirmTitle = (() => {
    if (!cacheConfirm) return ''
    if (cacheConfirm.kind === 'delete') return `Delete cached v${cacheConfirm.version}?`
    return cacheConfirm.mode === 'unused' ? 'Clear unused cache?' : 'Clear all cache?'
  })()

  const confirmDescription = (() => {
    if (!cacheConfirm) return ''
    if (cacheConfirm.kind === 'delete') {
      return `Delete cached v${cacheConfirm.version} for ${cacheConfirm.displayName}? This removes JARs from the panel cache only.`
    }
    if (cacheConfirm.mode === 'unused') {
      return `Clear unused cached versions for ${cacheConfirm.displayName}? The active version is kept.`
    }
    return `Clear all cached versions for ${cacheConfirm.displayName}? This cannot be undone.`
  })()

  if (catalogQuery.isLoading || settingsQuery.isLoading) {
    return (
      <div className="space-y-4">
        <h2 className="sr-only">Aelion Plugins</h2>
        {[1, 2, 3].map((i) => (
          <AdminPanel key={i}>
            <AdminPanelHeader
              title={<SkeletonBlock className="h-4 w-28" />}
              actions={<SkeletonBlock className="h-8 w-20" />}
            />
            <AdminPanelBody className="space-y-2">
              {Array.from({ length: 3 }).map((_, j) => (
                <SkeletonBlock key={j} className="h-8 w-full" />
              ))}
            </AdminPanelBody>
          </AdminPanel>
        ))}
      </div>
    )
  }

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Aelion Plugins</h2>

      {(catalogQuery.isError || settingsQuery.isError) ? (
        <BackendOfflineNotice
          onRetry={() => {
            void catalogQuery.refetch()
            void settingsQuery.refetch()
          }}
        />
      ) : null}

      <AdminPanel>
        <AdminPanelHeader
          icon={Puzzle}
          title="Catalog"
          actions={
            <>
              <ActionButton
                variant="outline"
                size="sm"
                loading={checkUpdatesMutation.isPending}
                leadingIcon={<SearchCheck size={14} strokeWidth={1.5} />}
                onClick={() => checkUpdatesMutation.mutate()}
              >
                Check for Updates
              </ActionButton>
              <ActionButton
                variant="outline"
                size="sm"
                disabled={catalogQuery.isFetching}
                leadingIcon={
                  <RefreshCw
                    size={14}
                    strokeWidth={1.5}
                    className={cn(catalogQuery.isFetching ? 'animate-spin' : undefined)}
                  />
                }
                onClick={() => void catalogQuery.refetch()}
              >
                Refresh
              </ActionButton>
            </>
          }
        />
        <AdminPanelBody className="p-0">
          <LedgerTable
            rows={packages}
            columns={catalogColumns}
            getRowKey={(pkg) => pkg.id}
            getRowStatus={(pkg) =>
              pkg.availability === 'available'
                ? pkg.status?.remoteError
                  ? 'warn'
                  : 'live'
                : 'muted'
            }
            getRowDegradedLabel={() => undefined}
            caption="Aelion plugin catalog"
            className="rounded-none border-0"
            emptyState={
              <EmptyView
                icon={Package}
                title="No plugins in catalog"
                description="Plugin catalog is empty or unavailable"
                className="rounded-none border-0 py-8"
              />
            }
          />

          {activePrefetchJobId && prefetchJob ? (
            <div className="flex items-center gap-3 border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/50 px-4 py-2.5">
              <p className="min-w-0 flex-1 truncate text-[0.75rem] text-[var(--ae-text-secondary)]">
                Prefetching {prefetchPackageName ?? 'plugins'}
                {prefetchMessage ? ` · ${prefetchMessage}` : ''}
              </p>
              <ProgressMeter
                value={prefetchJob.progress ?? 0}
                tone="active"
                size="sm"
                className="w-28 shrink-0"
                aria-label="Prefetch progress"
              />
              <span className="w-9 shrink-0 text-right font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
                {prefetchJob.progress ?? 0}%
              </span>
            </div>
          ) : null}
        </AdminPanelBody>
      </AdminPanel>

      <AdminPanel>
        <AdminPanelHeader
          title="Local cache"
          description={
            cacheStatus?.cachePath ? (
              <code className="font-mono text-[0.75rem]">{cacheStatus.cachePath}</code>
            ) : undefined
          }
          actions={
            <>
              {availablePackages.length > 1 ? (
                <div className="flex items-center gap-1" role="group" aria-label="Cache package">
                  {availablePackages.map((pkg) => (
                    <ActionButton
                      key={pkg.id}
                      size="sm"
                      variant={cachePackageId === pkg.id ? 'primary' : 'outline'}
                      aria-pressed={cachePackageId === pkg.id}
                      aria-label={`Show ${pkg.displayName} cache`}
                      onClick={() => setCachePackageId(pkg.id)}
                    >
                      {pkg.displayName}
                    </ActionButton>
                  ))}
                </div>
              ) : null}
              <ActionButton
                variant="outline"
                size="sm"
                disabled={
                  !cachePackage ||
                  cacheBusy ||
                  (cacheStatus?.cachedVersionSummaries.length ?? 0) === 0
                }
                onClick={() => {
                  if (!cachePackage) return
                  setCacheConfirm({
                    kind: 'clear',
                    packageId: cachePackage.id,
                    displayName: cachePackage.displayName,
                    mode: 'unused',
                  })
                }}
              >
                Clear unused
              </ActionButton>
              <ActionButton
                variant="danger-outline"
                size="sm"
                disabled={
                  !cachePackage ||
                  cacheBusy ||
                  (cacheStatus?.cachedVersionSummaries.length ?? 0) === 0
                }
                onClick={() => {
                  if (!cachePackage) return
                  setCacheConfirm({
                    kind: 'clear',
                    packageId: cachePackage.id,
                    displayName: cachePackage.displayName,
                    mode: 'all',
                  })
                }}
              >
                Clear all
              </ActionButton>
            </>
          }
        />
        <AdminPanelBody className="p-0">
          <LedgerTable
            rows={cacheStatus?.cachedVersionSummaries ?? []}
            columns={cacheColumns}
            getRowKey={(summary) => summary.version}
            getRowStatus={(summary) =>
              cacheStatus?.selectedVersion === summary.version ? 'live' : 'muted'
            }
            getRowDegradedLabel={() => undefined}
            caption="Cached plugin versions"
            className="rounded-none border-0"
            emptyState={
              <EmptyView
                icon={Package}
                title="Nothing cached yet"
                description="Prefetch or provision a compatible server"
                className="rounded-none border-0 py-8"
              />
            }
          />
        </AdminPanelBody>
      </AdminPanel>

      <CustomSourcesSection enabled={enabled} />

      <PluginInventorySection enabled={enabled} />

      <AdminPanel>
        <AdminPanelHeader
          title="Delivery settings"
          badge={
            <Tag tone="mono">
              {aeroStatus?.tracking === 'pinned'
                ? `pinned v${aeroStatus.pinnedVersion}`
                : 'tracking latest'}
            </Tag>
          }
        />
        <AdminPanelBody className="space-y-4">
          <SwitchControl
            id="aero-plugins-enabled"
            label="Auto-install on provision/start"
            description="Install matching Aero JARs when servers start"
            checked={draft.pluginsEnabled}
            onCheckedChange={(checked) => setDraft((d) => ({ ...d, pluginsEnabled: checked }))}
          />

          <SwitchControl
            id="aero-panel-insecure-ssl"
            label="Allow insecure panel TLS"
            description="Inject panelInsecureSsl into aero.ae (self-signed / local panels only)"
            checked={draft.panelInsecureSsl}
            onCheckedChange={(checked) => setDraft((d) => ({ ...d, panelInsecureSsl: checked }))}
          />

          <Divider />

          <div className="grid gap-4 md:grid-cols-2">
            <Field
              id="aero-plugin-version"
              label="Pinned version"
              placeholder="Blank tracks latest (e.g. 0.2.1)"
              value={draft.pluginVersion}
              onChange={(e) => setDraft((d) => ({ ...d, pluginVersion: e.target.value }))}
            />
            <Field
              id="aero-github-repo"
              label="GitHub repo"
              value={draft.githubRepo}
              onChange={(e) => setDraft((d) => ({ ...d, githubRepo: e.target.value }))}
            />
            <Field
              id="aero-control-port"
              label="Default control port fallback"
              value={draft.controlPort}
              onChange={(e) => setDraft((d) => ({ ...d, controlPort: e.target.value }))}
            />
          </div>

          <ActionButton
            variant="primary"
            size="sm"
            loading={saveMutation.isPending}
            onClick={() => saveMutation.mutate()}
          >
            {saveMutation.isPending ? 'Saving' : 'Save plugin settings'}
          </ActionButton>
        </AdminPanelBody>
      </AdminPanel>

      <ConfirmModal
        open={!!cacheConfirm}
        onOpenChange={(open) => {
          if (!open) setCacheConfirm(null)
        }}
        title={confirmTitle}
        description={confirmDescription}
        confirmLabel={
          cacheConfirm?.kind === 'delete'
            ? 'Delete'
            : cacheConfirm?.mode === 'all'
              ? 'Clear all'
              : 'Clear unused'
        }
        destructive={cacheConfirm?.kind === 'delete' || cacheConfirm?.mode === 'all'}
        loading={deleteVersionMutation.isPending || clearCacheMutation.isPending}
        onConfirm={() => {
          if (!cacheConfirm) return
          if (cacheConfirm.kind === 'delete') {
            deleteVersionMutation.mutate({
              packageId: cacheConfirm.packageId,
              version: cacheConfirm.version,
            })
            return
          }
          clearCacheMutation.mutate({
            packageId: cacheConfirm.packageId,
            mode: cacheConfirm.mode,
          })
        }}
      />

      <VantageModal
        open={Boolean(pinTarget)}
        onOpenChange={(open) => {
          if (!open) setPinTarget(null)
        }}
        size="sm"
        title={`Pin Version: ${pinTarget?.displayName ?? ''}`}
        description="Pin a specific release version or clear the pin to automatically track the latest release"
        footer={
          <>
            <ActionButton variant="outline" size="sm" onClick={() => setPinTarget(null)}>
              Cancel
            </ActionButton>
            <ActionButton
              variant="secondary"
              size="sm"
              disabled={!pinTarget || pinVersionMutation.isPending}
              onClick={() => {
                if (!pinTarget) return
                pinVersionMutation.mutate({ packageId: pinTarget.id, version: '' })
              }}
            >
              Unpin (Latest)
            </ActionButton>
            <ActionButton
              variant="primary"
              size="sm"
              loading={pinVersionMutation.isPending}
              disabled={!pinTarget || pinVersionMutation.isPending}
              onClick={() => {
                if (!pinTarget) return
                pinVersionMutation.mutate({ packageId: pinTarget.id, version: pinVersionInput })
              }}
            >
              Save Pin
            </ActionButton>
          </>
        }
      >
        <div className="space-y-3">
          <Field
            id="pin-package-version"
            label="Target Version"
            value={pinVersionInput}
            placeholder="Blank tracks latest (e.g. 0.7.2)"
            onChange={(e) => setPinVersionInput(e.target.value)}
          />
          {(pinTarget?.status?.cachedVersions?.length ?? 0) > 0 ? (
            <div className="space-y-1.5">
              <span className="text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                Cached versions
              </span>
              <div className="flex flex-wrap gap-1.5">
                {pinTarget?.status?.cachedVersions.map((ver) => (
                  <ActionButton
                    key={ver}
                    size="sm"
                    variant={pinVersionInput === ver ? 'primary' : 'outline'}
                    className="font-mono"
                    onClick={() => setPinVersionInput(ver)}
                  >
                    v{ver}
                  </ActionButton>
                ))}
              </div>
            </div>
          ) : null}
        </div>
      </VantageModal>

      <ConfirmModal
        open={Boolean(rollbackTarget)}
        onOpenChange={(open) => {
          if (!open) setRollbackTarget(null)
        }}
        title={`Rollback ${rollbackTarget?.displayName ?? ''}`}
        description="Re-pin this plugin to a previous cached version on disk and optionally trigger a gradual rollout across affected server groups"
        confirmLabel="Confirm Rollback"
        destructive
        loading={rollbackMutation.isPending}
        onConfirm={() => {
          if (!rollbackTarget) return
          rollbackMutation.mutate({
            packageId: rollbackTarget.id,
            targetVersion: rollbackVersion,
            rolloutAffectedGroups: rollbackRolloutGroups,
          })
        }}
      >
        <div className="space-y-3">
          <SelectField
            id="rollback-target-version"
            label="Target version"
            value={rollbackVersion}
            onValueChange={setRollbackVersion}
            options={[
              { value: '__previous__', label: 'Previous cached version (Automatic)' },
              ...(rollbackTarget?.status?.cachedVersions ?? []).map((ver) => ({
                value: ver,
                label: `v${ver}`,
              })),
            ]}
          />

          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
            <CheckboxControl
              id="plugin-rollback-rollout"
              label="Rollout affected groups automatically"
              description="Triggers a gradual template rollout on server groups using this plugin"
              checked={rollbackRolloutGroups}
              onCheckedChange={(checked) => setRollbackRolloutGroups(checked === true)}
            />
          </div>
        </div>
      </ConfirmModal>

      <PluginScopeDialog
        open={Boolean(scopeTarget)}
        onOpenChange={(open) => {
          if (!open) setScopeTarget(null)
        }}
        packageId={scopeTarget?.id ?? null}
        packageName={scopeTarget?.displayName ?? ''}
        initialScope={scopeTarget?.scope}
      />
    </div>
  )
}
