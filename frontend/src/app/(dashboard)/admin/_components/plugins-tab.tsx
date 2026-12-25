'use client'

import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { JobStatus } from '@aelion/shared'
import { PanelShell, PanelToolbar, PanelBody, PanelEmpty } from '@/components/shell'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { Separator } from '@/components/ui/separator'
import { Badge } from '@/components/ui/badge'
import { Progress } from '@/components/ui/progress'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Puzzle, RefreshCw, Package, Loader2 } from 'lucide-react'
import { Skeleton } from '@/components/ui/skeleton'
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog'
import { useJob } from '@/hooks/use-job'
import { api, getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'
import { BackendOfflineNotice } from './backend-offline-notice'
import { CustomSourcesSection } from './custom-sources-section'
import { cn } from '@/lib/utils'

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
  role: 'required' | 'recommended' | 'planned'
  availability: 'available' | 'coming_soon'
  defaultGithubRepo: string
  softwares: string[]
  artifacts: Array<{ kind: string; prefix?: string }>
  status: PluginStatus | null
}

interface CatalogResponse {
  packages: CatalogPackage[]
  aero: PluginStatus | null
}

type CacheConfirm =
  | { kind: 'delete'; packageId: string; displayName: string; version: string }
  | { kind: 'clear'; packageId: string; displayName: string; mode: 'unused' | 'all' }

function formatBytes(size: number): string {
  if (!Number.isFinite(size) || size <= 0) return '-'
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  return `${(size / (1024 * 1024)).toFixed(2)} MB`
}

function roleLabel(role: CatalogPackage['role']): string {
  if (role === 'required') return 'Required'
  if (role === 'recommended') return 'Recommended'
  return 'Planned'
}

function jobResultRecord(job: { result?: unknown } | undefined): Record<string, unknown> | null {
  if (typeof job?.result !== 'object' || !job?.result) return null
  return job.result as Record<string, unknown>
}

// Reads a field from `job.result.data.<key>` (final `JobCompletionResult` shape)
// with a fallback to `job.result.<key>` (progress-update shape written by
// `jobQueue.updateProgress`). The plugin-prefetch processor nests the completion
// payload under `data`, so completed jobs must go through `data` first.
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
      pluginsEnabled: String(s['plugins.enabled'] ?? true) !== 'false' && s['plugins.enabled'] !== false,
      pluginVersion: String(s.pluginVersion ?? ''),
      githubRepo: String(s.githubRepo ?? 'Aelion-Solutions/aelion-aero'),
      controlPort: String(s.controlPort ?? '25580'),
      panelInsecureSsl: String(s.panelInsecureSsl ?? false) === 'true' || s.panelInsecureSsl === true,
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
    onError: (error) => toast.error(getApiErrorMessage(error, 'Failed to save plugin settings')),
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
    onError: (error) => toast.error(getApiErrorMessage(error, 'Failed to prefetch plugin JARs')),
  })

  const deleteVersionMutation = useMutation({
    mutationFn: async ({ packageId, version }: { packageId: string; version: string }) => {
      const response = await api.delete(`/api/plugins/aelion/${packageId}/cache/${encodeURIComponent(version)}`)
      return response.data.data as { packageId: string; version: string; deleted: boolean }
    },
    onSuccess: (data) => {
      toast.success(`Deleted cached v${data.version}`)
      setCacheConfirm(null)
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'aelion'] })
    },
    onError: (error) => toast.error(getApiErrorMessage(error, 'Failed to delete cached version')),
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
    onError: (error) => toast.error(getApiErrorMessage(error, 'Failed to clear plugin cache')),
  })

  const packages = catalogQuery.data?.packages ?? []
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

  const aero = useMemo(
    () => packages.find((pkg) => pkg.id === 'aero') ?? null,
    [packages],
  )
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
    return `Clear ALL cached versions for ${cacheConfirm.displayName}? This cannot be undone.`
  })()

  if (catalogQuery.isLoading || settingsQuery.isLoading) {
    return (
      <div className="space-y-3">
        <h2 className="sr-only">Aelion Plugins</h2>
        {[1, 2, 3].map((i) => (
          <PanelShell key={i}>
            <PanelToolbar>
              <Skeleton className="h-4 w-28" />
              <Skeleton className="h-8 w-20" />
            </PanelToolbar>
            <PanelBody className="space-y-2">
              {Array.from({ length: 3 }).map((_, j) => (
                <Skeleton key={j} className="h-8 w-full" />
              ))}
            </PanelBody>
          </PanelShell>
        ))}
      </div>
    )
  }

  return (
    <div className="space-y-3">
      <h2 className="sr-only">Aelion Plugins</h2>

      {(catalogQuery.isError || settingsQuery.isError) && (
        <BackendOfflineNotice onRetry={() => { void catalogQuery.refetch(); void settingsQuery.refetch() }} />
      )}

      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Puzzle className="h-4 w-4" />
            Catalog
          </p>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={catalogQuery.isFetching}
            onClick={() => void catalogQuery.refetch()}
          >
            <RefreshCw className={cn('mr-2 h-3.5 w-3.5', catalogQuery.isFetching && 'animate-spin')} />
            Refresh
          </Button>
        </PanelToolbar>
        <PanelBody className="space-y-0 p-0">
          {packages.length === 0 ? (
            <PanelEmpty
              icon={Package}
              title="No plugins in catalog"
              description="Plugin catalog is empty or unavailable."
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Plugin</TableHead>
                  <TableHead>Role</TableHead>
                  <TableHead>Version</TableHead>
                  <TableHead>Cache</TableHead>
                  <TableHead className="w-[1%] text-right"> </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {packages.map((pkg) => {
                  const status = pkg.status
                  const selected = status?.selectedVersion
                  const latest = status?.latestRemoteVersion
                  const versionText = pkg.availability !== 'available'
                    ? 'Coming soon'
                    : selected
                      ? `v${selected}${status?.tracking === 'latest' ? ' · latest' : status?.tracking === 'pinned' ? ' · pinned' : ''}${latest && latest !== selected ? ` (GitHub ${latest})` : ''}`
                      : latest
                        ? `GitHub v${latest}`
                        : '-'
                  const cacheText = pkg.availability !== 'available'
                    ? '-'
                    : status?.cachedVersions.length
                      ? status.cachedVersions.map((v) => `v${v}`).join(', ')
                      : 'empty'
                  const isPrefetchingThis =
                    prefetchBusy && (prefetchPackageId === pkg.id || prefetchMutation.isPending)

                  return (
                    <TableRow key={pkg.id}>
                      <TableCell className="h-auto whitespace-normal align-middle py-3">
                        <p className="text-sm font-medium">{pkg.displayName}</p>
                        <p className="text-xs text-muted-foreground">{pkg.description}</p>
                        <p className="mt-0.5 text-xs text-muted-foreground">
                          {pkg.defaultGithubRepo}
                          {pkg.softwares.length > 0 ? ` · ${pkg.softwares.join(', ')}` : ''}
                        </p>
                        {status?.remoteError && (
                          <p className="mt-1 text-xs text-amber-600 dark:text-amber-300">
                            GitHub: {status.remoteError}
                          </p>
                        )}
                      </TableCell>
                      <TableCell className="h-auto whitespace-normal align-middle text-sm text-muted-foreground">
                        {roleLabel(pkg.role)}
                      </TableCell>
                      <TableCell className="h-auto whitespace-normal align-middle text-sm text-muted-foreground">
                        {versionText}
                      </TableCell>
                      <TableCell className="h-auto whitespace-normal align-middle text-sm text-muted-foreground">
                        {cacheText}
                      </TableCell>
                      <TableCell className="h-auto align-middle text-right">
                        {pkg.availability === 'available' && (
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={prefetchBusy}
                            onClick={() => prefetchMutation.mutate(pkg.id)}
                          >
                            {isPrefetchingThis ? (
                              <>
                                <RefreshCw className="mr-2 h-3.5 w-3.5 animate-spin" />
                                Prefetching
                              </>
                            ) : (
                              'Prefetch'
                            )}
                          </Button>
                        )}
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          )}
          {activePrefetchJobId && prefetchJob && (
            <div className="flex items-center gap-3 border-t px-4 py-2">
              <p className="min-w-0 flex-1 truncate text-xs text-muted-foreground">
                Prefetching {prefetchPackageName ?? 'plugins'}
                {prefetchMessage ? ` · ${prefetchMessage}` : ''}
              </p>
              <Progress
                value={prefetchJob.progress ?? 0}
                className="h-1 w-24 shrink-0"
                aria-label="Prefetch progress"
              />
              <span className="w-8 shrink-0 text-right text-xs tabular-nums text-muted-foreground">
                {prefetchJob.progress ?? 0}%
              </span>
            </div>
          )}
        </PanelBody>
      </PanelShell>

      <PanelShell>
        <PanelToolbar>
          <p className="text-sm font-medium">
            Local cache
            {cacheStatus?.cachePath ? (
              <span className="ml-2 font-normal text-xs text-muted-foreground">
                <code className="text-xs">{cacheStatus.cachePath}</code>
              </span>
            ) : null}
          </p>
          <div className="flex flex-wrap items-center gap-2">
            {availablePackages.length > 1 && (
              <div className="flex items-center gap-1" role="group" aria-label="Cache package">
                {availablePackages.map((pkg) => (
                  <Button
                    key={pkg.id}
                    type="button"
                    size="sm"
                    variant={cachePackageId === pkg.id ? 'default' : 'outline'}
                    aria-pressed={cachePackageId === pkg.id}
                    aria-label={`Show ${pkg.displayName} cache`}
                    onClick={() => setCachePackageId(pkg.id)}
                  >
                    {pkg.displayName}
                  </Button>
                ))}
              </div>
            )}
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={!cachePackage || cacheBusy || (cacheStatus?.cachedVersionSummaries.length ?? 0) === 0}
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
            </Button>
            <Button
              type="button"
              variant="destructive"
              size="sm"
              disabled={!cachePackage || cacheBusy || (cacheStatus?.cachedVersionSummaries.length ?? 0) === 0}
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
            </Button>
          </div>
        </PanelToolbar>
        <PanelBody className="p-0">
          {(cacheStatus?.cachedVersionSummaries.length ?? 0) === 0 ? (
            <PanelEmpty
              icon={Package}
              title="Nothing cached yet"
              description="Prefetch or provision a compatible server."
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Version</TableHead>
                  <TableHead>JARs</TableHead>
                  <TableHead className="text-right">Size</TableHead>
                  <TableHead className="w-[1%] text-right"> </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {cacheStatus?.cachedVersionSummaries.map((summary) => {
                  const isActive = cacheStatus.selectedVersion === summary.version
                  return (
                    <TableRow key={summary.version}>
                      <TableCell className="align-middle">
                        <div className="flex items-center gap-2">
                          <span className="text-sm">v{summary.version}</span>
                          {isActive && <Badge variant="secondary">Active</Badge>}
                        </div>
                      </TableCell>
                      <TableCell className="align-middle text-sm text-muted-foreground">
                        {summary.jarCount}
                      </TableCell>
                      <TableCell className="align-middle text-right text-sm text-muted-foreground">
                        {formatBytes(summary.totalBytes)}
                      </TableCell>
                      <TableCell className="align-middle text-right">
                        <Button
                          type="button"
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
                        </Button>
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          )}
        </PanelBody>
      </PanelShell>

      <CustomSourcesSection enabled={enabled} />

      <PanelShell>
        <PanelToolbar>
          <p className="text-sm font-medium">
            Delivery settings
            <span className="ml-2 font-normal text-xs text-muted-foreground">
              {aeroStatus?.tracking === 'pinned'
                ? `pinned v${aeroStatus.pinnedVersion}`
                : 'tracking latest'}
            </span>
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="flex items-center justify-between">
            <div className="space-y-0.5">
              <Label htmlFor="aero-plugins-enabled">Auto-install on provision/start</Label>
              <p className="text-xs text-muted-foreground">Install matching Aero JARs when servers start</p>
            </div>
            <Switch
              id="aero-plugins-enabled"
              checked={draft.pluginsEnabled}
              onCheckedChange={(checked) => setDraft((d) => ({ ...d, pluginsEnabled: checked }))}
            />
          </div>

          <div className="flex items-center justify-between">
            <div className="space-y-0.5">
              <Label htmlFor="aero-panel-insecure-ssl">Allow insecure panel TLS</Label>
              <p className="text-xs text-muted-foreground">
                Inject panelInsecureSsl into aero.ae (self-signed / local panels only)
              </p>
            </div>
            <Switch
              id="aero-panel-insecure-ssl"
              checked={draft.panelInsecureSsl}
              onCheckedChange={(checked) => setDraft((d) => ({ ...d, panelInsecureSsl: checked }))}
            />
          </div>

          <Separator />

          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="aero-plugin-version">Pinned version</Label>
              <Input
                id="aero-plugin-version"
                placeholder="empty = latest (e.g. 0.2.1)"
                value={draft.pluginVersion}
                onChange={(e) => setDraft((d) => ({ ...d, pluginVersion: e.target.value }))}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="aero-github-repo">GitHub repo</Label>
              <Input
                id="aero-github-repo"
                value={draft.githubRepo}
                onChange={(e) => setDraft((d) => ({ ...d, githubRepo: e.target.value }))}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="aero-control-port">Default control port fallback</Label>
              <Input
                id="aero-control-port"
                value={draft.controlPort}
                onChange={(e) => setDraft((d) => ({ ...d, controlPort: e.target.value }))}
              />
            </div>
          </div>

          <Button type="button" onClick={() => saveMutation.mutate()} disabled={saveMutation.isPending}>
            {saveMutation.isPending ? (
              <><Loader2 className="mr-2 h-4 w-4 animate-spin" /> Saving...</>
            ) : (
              'Save plugin settings'
            )}
          </Button>
        </PanelBody>
      </PanelShell>

      <ConfirmDialog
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
        variant={
          cacheConfirm?.kind === 'delete' || cacheConfirm?.mode === 'all'
            ? 'destructive'
            : 'default'
        }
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
    </div>
  )
}
