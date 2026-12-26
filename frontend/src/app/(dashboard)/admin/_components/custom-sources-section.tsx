'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  GitBranch,
  Package,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
  Loader2,
  KeyRound,
  RotateCcw,
  X,
} from 'lucide-react'
import { PanelShell, PanelToolbar, PanelBody, PanelEmpty } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ConfirmDialog } from '@/components/dialogs/confirm-dialog'
import { api, getApiErrorMessage } from '@/lib/api'
import { cn } from '@/lib/utils'
import { toast } from 'sonner'
import {
  PluginScopeFields,
  draftToScope,
  formatPluginScopeSummary,
  scopeToDraft,
  type PluginScopeDraft,
} from './plugin-scope-dialog'
import type { PluginScope } from '@/types/api-responses'

export type CustomPluginProvider = 'github' | 'forgejo' | 'maven'

export interface CustomPluginSourceView {
  id: string
  displayName: string
  provider?: CustomPluginProvider
  githubRepo?: string
  baseUrl?: string
  repo?: string
  mavenRepoUrl?: string
  groupId?: string
  artifacts?: Record<string, string>
  classifier?: string
  pinnedVersion?: string
  tokenEnv?: string
  tokenConfigured?: boolean
  usernameEnv?: string
  usernameConfigured?: boolean
  softwares?: string[]
  assetPrefixes?: Record<string, string>
  cleanupPrefix?: Record<string, string>
  enabled: boolean
  autoInstall: boolean
  scope?: PluginScope | null
}

export interface CustomPluginSourcePayload {
  id: string
  displayName: string
  provider: CustomPluginProvider
  githubRepo?: string
  baseUrl?: string
  repo?: string
  mavenRepoUrl?: string
  groupId?: string
  artifacts?: Record<string, string>
  classifier?: string
  pinnedVersion?: string
  tokenEnv?: string
  token?: string
  usernameEnv?: string
  username?: string
  softwares: string[]
  assetPrefixes?: Record<string, string>
  cleanupPrefix?: Record<string, string>
  enabled: boolean
  autoInstall: boolean
  scope?: PluginScope
  clearToken?: boolean
  clearUsername?: boolean
}

interface MappingRow {
  software: string
  value: string
}

interface CustomSourceFormState {
  id: string
  displayName: string
  provider: CustomPluginProvider
  githubRepo: string
  baseUrl: string
  repo: string
  mavenRepoUrl: string
  groupId: string
  classifier: string
  pinnedVersion: string
  tokenEnv: string
  token: string
  clearToken: boolean
  usernameEnv: string
  username: string
  clearUsername: boolean
  mappings: MappingRow[]
  enabled: boolean
  autoInstall: boolean
  scopeDraft?: PluginScopeDraft
}

export const PROVIDER_OPTIONS: ReadonlyArray<{
  id: CustomPluginProvider
  label: string
  shortLabel: string
  description: string
}> = [
  {
    id: 'github',
    label: 'GitHub Releases',
    shortLabel: 'GitHub',
    description: 'Download release JARs from a public or private GitHub repository.',
  },
  {
    id: 'forgejo',
    label: 'Forgejo / Gitea',
    shortLabel: 'Forgejo / Gitea',
    description: 'Download release JARs from a self-hosted Forgejo or Gitea instance.',
  },
  {
    id: 'maven',
    label: 'Maven / Reposilite',
    shortLabel: 'Maven / Reposilite',
    description: 'Resolve versioned JARs from maven-metadata.xml on Reposilite or Maven.',
  },
]

export function normalizeProvider(provider?: string): CustomPluginProvider {
  if (provider === 'forgejo' || provider === 'maven') return provider
  return 'github'
}

export function getProviderLabel(provider?: string): string {
  const normalized = normalizeProvider(provider)
  return PROVIDER_OPTIONS.find((opt) => opt.id === normalized)?.label ?? 'GitHub Releases'
}

function getProviderBadgeClass(provider?: string): string {
  const normalized = normalizeProvider(provider)
  if (normalized === 'forgejo') {
    return 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
  }
  if (normalized === 'maven') {
    return 'border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300'
  }
  return 'border-sky-500/30 bg-sky-500/10 text-sky-700 dark:text-sky-300'
}

function isAsciiAlphaNum(code: number): boolean {
  return (
    (code >= 48 && code <= 57) ||
    (code >= 65 && code <= 90) ||
    (code >= 97 && code <= 122)
  )
}

function isLowerAlphaNum(code: number): boolean {
  return (code >= 48 && code <= 57) || (code >= 97 && code <= 122)
}

function isUpperAlphaNum(code: number): boolean {
  return (code >= 48 && code <= 57) || (code >= 65 && code <= 90)
}

function isValidSourceId(raw: string): boolean {
  const value = raw.trim()
  if (value.length === 0 || value.length > 64) return false
  if (!isLowerAlphaNum(value.charCodeAt(0))) return false
  for (let i = 1; i < value.length; i += 1) {
    const c = value.charCodeAt(i)
    if (!isLowerAlphaNum(c) && c !== 45) return false
  }
  return true
}

function isValidSegmentChars(segment: string): boolean {
  if (segment.length === 0 || segment.includes('..')) return false
  for (let i = 0; i < segment.length; i += 1) {
    const c = segment.charCodeAt(i)
    if (!isAsciiAlphaNum(c) && c !== 95 && c !== 46 && c !== 45) return false
  }
  return true
}

function isValidOwnerRepo(raw: string): boolean {
  const value = raw.trim()
  const parts = value.split('/')
  if (parts.length !== 2) return false
  return isValidSegmentChars(parts[0]!) && isValidSegmentChars(parts[1]!)
}

function isValidHttpUrl(raw: string): boolean {
  const value = raw.trim()
  if (!value) return false
  try {
    const parsed = new URL(value)
    return parsed.protocol === 'https:' || parsed.protocol === 'http:'
  } catch {
    return false
  }
}

function isValidEnvName(raw: string, suffixes: readonly string[]): boolean {
  const value = raw.trim()
  if (!value) return true
  const first = value.charCodeAt(0)
  if (first < 65 || first > 90) return false
  for (let i = 1; i < value.length; i += 1) {
    const c = value.charCodeAt(i)
    if (!isUpperAlphaNum(c) && c !== 95) return false
  }
  return suffixes.some((suffix) => value.endsWith(suffix) && value.length > suffix.length)
}

function createEmptyFormState(provider: CustomPluginProvider = 'github'): CustomSourceFormState {
  return {
    id: '',
    displayName: '',
    provider,
    githubRepo: '',
    baseUrl: '',
    repo: '',
    mavenRepoUrl: '',
    groupId: '',
    classifier: '',
    pinnedVersion: '',
    tokenEnv: '',
    token: '',
    clearToken: false,
    usernameEnv: '',
    username: '',
    clearUsername: false,
    mappings: [{ software: 'PAPER', value: '' }],
    enabled: true,
    autoInstall: false,
    scopeDraft: scopeToDraft({ mode: 'manual' }),
  }
}

function formStateFromSource(source: CustomPluginSourceView): CustomSourceFormState {
  const provider = normalizeProvider(source.provider)
  const mapSource = provider === 'maven' ? source.artifacts : source.assetPrefixes
  const entries = mapSource ? Object.entries(mapSource) : []
  return {
    id: source.id,
    displayName: source.displayName || source.id,
    provider,
    githubRepo: source.githubRepo ?? '',
    baseUrl: source.baseUrl ?? '',
    repo: source.repo ?? source.githubRepo ?? '',
    mavenRepoUrl: source.mavenRepoUrl ?? '',
    groupId: source.groupId ?? '',
    classifier: source.classifier ?? '',
    pinnedVersion: source.pinnedVersion ?? '',
    tokenEnv: source.tokenEnv ?? '',
    token: '',
    clearToken: false,
    usernameEnv: source.usernameEnv ?? '',
    username: '',
    clearUsername: false,
    mappings:
      entries.length > 0
        ? entries.map(([software, value]) => ({ software, value }))
        : [{ software: 'PAPER', value: '' }],
    enabled: source.enabled,
    autoInstall: source.autoInstall,
    scopeDraft: scopeToDraft(
      source.scope ?? { mode: source.autoInstall ? 'global' : 'manual' },
    ),
  }
}

export function validateCustomSourceForm(form: CustomSourceFormState): string | null {
  if (!isValidSourceId(form.id)) {
    return 'Source ID must be lowercase alphanumeric and hyphens (e.g. my-plugin).'
  }
  if (!form.displayName.trim()) {
    return 'Display name is required.'
  }
  if (form.provider === 'github' && !isValidOwnerRepo(form.githubRepo)) {
    return 'GitHub repository must be in owner/repo format.'
  }
  if (form.provider === 'forgejo') {
    if (!isValidHttpUrl(form.baseUrl)) {
      return 'Forgejo / Gitea base URL must be a valid http(s) URL.'
    }
    if (!isValidOwnerRepo(form.repo)) {
      return 'Forgejo / Gitea repository must be in owner/repo format.'
    }
  }
  if (form.provider === 'maven') {
    if (!isValidHttpUrl(form.mavenRepoUrl)) {
      return 'Maven / Reposilite URL must be a valid http(s) URL.'
    }
    if (!isValidSegmentChars(form.groupId.trim())) {
      return 'Maven Group ID is required (e.g. com.example.plugins).'
    }
    if (!isValidEnvName(form.usernameEnv, ['_USER', '_USERNAME'])) {
      return 'Username env variable must be UPPER_SNAKE_CASE ending in _USER or _USERNAME.'
    }
  }
  if (!isValidEnvName(form.tokenEnv, ['_TOKEN', '_PAT'])) {
    return 'Token env variable must be UPPER_SNAKE_CASE ending in _TOKEN or _PAT.'
  }
  const validRows = form.mappings.filter(
    (row) => row.software.trim().length > 0 && row.value.trim().length > 0,
  )
  if (validRows.length === 0) {
    return form.provider === 'maven'
      ? 'Add at least one software-to-artifact mapping.'
      : 'Add at least one software-to-asset-prefix mapping.'
  }
  return null
}

function buildCustomSourcePayload(
  form: CustomSourceFormState,
  isEditing: boolean,
): CustomPluginSourcePayload {
  const mappingsRecord: Record<string, string> = {}
  const softwares: string[] = []
  for (const row of form.mappings) {
    const sw = row.software.trim().toUpperCase()
    const val = row.value.trim()
    if (!sw || !val) continue
    mappingsRecord[sw] = val
    if (!softwares.includes(sw)) {
      softwares.push(sw)
    }
  }

  const scope = draftToScope(
    form.scopeDraft ?? scopeToDraft({ mode: form.autoInstall ? 'global' : 'manual' }),
  )
  const base: CustomPluginSourcePayload = {
    id: form.id.trim(),
    displayName: form.displayName.trim(),
    provider: form.provider,
    softwares,
    enabled: form.enabled,
    autoInstall: scope.mode !== 'manual',
    scope,
  }

  if (form.pinnedVersion.trim()) {
    base.pinnedVersion = form.pinnedVersion.trim().replace(/^v/, '')
  }
  if (form.tokenEnv.trim()) {
    base.tokenEnv = form.tokenEnv.trim()
  }
  if (form.token.trim()) {
    base.token = form.token.trim()
  } else if (isEditing && form.clearToken) {
    base.clearToken = true
  }

  if (form.provider === 'github') {
    base.githubRepo = form.githubRepo.trim()
    base.assetPrefixes = mappingsRecord
  } else if (form.provider === 'forgejo') {
    base.baseUrl = form.baseUrl.trim()
    base.repo = form.repo.trim()
    base.assetPrefixes = mappingsRecord
  } else {
    base.mavenRepoUrl = form.mavenRepoUrl.trim()
    base.groupId = form.groupId.trim()
    base.artifacts = mappingsRecord
    if (form.classifier.trim()) {
      base.classifier = form.classifier.trim()
    }
    if (form.usernameEnv.trim()) {
      base.usernameEnv = form.usernameEnv.trim()
    }
    if (form.username.trim()) {
      base.username = form.username.trim()
    } else if (isEditing && form.clearUsername) {
      base.clearUsername = true
    }
  }

  return base
}

function formatSourceLocation(source: CustomPluginSourceView): string {
  const provider = normalizeProvider(source.provider)
  if (provider === 'forgejo') {
    const repo = source.repo || source.githubRepo || ''
    return [source.baseUrl, repo].filter(Boolean).join(' · ') || '-'
  }
  if (provider === 'maven') {
    return [source.mavenRepoUrl, source.groupId].filter(Boolean).join(' · ') || '-'
  }
  return source.githubRepo || '-'
}

interface CustomSourcesSectionProps {
  enabled: boolean
}

export function CustomSourcesSection({ enabled }: CustomSourcesSectionProps) {
  const queryClient = useQueryClient()
  const [dialogOpen, setDialogOpen] = useState(false)
  const [editingSource, setEditingSource] = useState<CustomPluginSourceView | null>(null)
  const [form, setForm] = useState<CustomSourceFormState>(() => createEmptyFormState())
  const [formError, setFormError] = useState<string | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<CustomPluginSourceView | null>(null)
  const [prefetchingId, setPrefetchingId] = useState<string | null>(null)
  const [rollbackTarget, setRollbackTarget] = useState<CustomPluginSourceView | null>(null)
  const [rollbackRolloutGroups, setRollbackRolloutGroups] = useState(true)

  const sourcesQuery = useQuery({
    queryKey: ['plugins', 'custom'],
    queryFn: async () => {
      const response = await api.get('/api/plugins/custom')
      const sources = response.data?.data?.sources
      return Array.isArray(sources) ? (sources as CustomPluginSourceView[]) : []
    },
    enabled,
    retry: false,
  })

  const saveMutation = useMutation({
    mutationFn: async ({
      payload,
      isEditing,
    }: {
      payload: CustomPluginSourcePayload
      isEditing: boolean
    }) => {
      if (isEditing) {
        const response = await api.put(
          `/api/plugins/custom/${encodeURIComponent(payload.id)}`,
          payload,
        )
        return response.data
      }
      const response = await api.post('/api/plugins/custom', payload)
      return response.data
    },
    onSuccess: (_data, variables) => {
      toast.success(
        variables.isEditing ? 'Custom plugin source updated' : 'Custom plugin source added',
      )
      setDialogOpen(false)
      setEditingSource(null)
      setFormError(null)
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'custom'] })
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to save custom plugin source'))
    },
  })

  const deleteMutation = useMutation({
    mutationFn: async (sourceId: string) => {
      await api.delete(`/api/plugins/custom/${encodeURIComponent(sourceId)}`)
    },
    onSuccess: () => {
      toast.success('Custom plugin source deleted')
      setDeleteTarget(null)
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'custom'] })
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to delete custom plugin source'))
    },
  })

  const prefetchMutation = useMutation({
    mutationFn: async (sourceId: string) => {
      setPrefetchingId(sourceId)
      const response = await api.post(`/api/plugins/custom/${encodeURIComponent(sourceId)}/prefetch`)
      return response.data?.data as {
        sourceId: string
        results?: Array<{ software: string; success: boolean; error?: string }>
      }
    },
    onSuccess: (data) => {
      const results = data?.results ?? []
      const failed = results.filter((r) => !r.success)
      if (failed.length > 0) {
        toast.error(
          failed[0]?.error || `Prefetch completed with ${failed.length} failure(s)`,
        )
      } else {
        toast.success('Custom plugin artifacts prefetched')
      }
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'custom'] })
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to prefetch custom plugin'))
    },
    onSettled: () => {
      setPrefetchingId(null)
    },
  })

  const rollbackMutation = useMutation({
    mutationFn: async ({
      sourceId,
      rolloutAffectedGroups,
    }: {
      sourceId: string
      rolloutAffectedGroups: boolean
    }) => {
      const response = await api.post(`/api/plugins/${encodeURIComponent(sourceId)}/rollback`, {
        rolloutAffectedGroups,
      })
      return response.data?.data as { rolledBackTo?: string; targetVersion?: string; message?: string }
    },
    onSuccess: (data) => {
      const ver = data?.rolledBackTo || data?.targetVersion
      toast.success(data?.message || (ver ? `Rolled back custom plugin to v${ver}` : 'Rollback triggered'))
      setRollbackTarget(null)
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'custom'] })
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'inventory'] })
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to roll back custom plugin'))
    },
  })

  const openCreateDialog = () => {
    setEditingSource(null)
    setForm(createEmptyFormState('github'))
    setFormError(null)
    setDialogOpen(true)
  }

  const openEditDialog = (source: CustomPluginSourceView) => {
    setEditingSource(source)
    setForm(formStateFromSource(source))
    setFormError(null)
    setDialogOpen(true)
  }

  const handleMappingChange = (index: number, field: 'software' | 'value', next: string) => {
    setForm((prev) => ({
      ...prev,
      mappings: prev.mappings.map((row, idx) =>
        idx === index ? { ...row, [field]: next } : row,
      ),
    }))
  }

  const handleAddMapping = () => {
    setForm((prev) => ({
      ...prev,
      mappings: [...prev.mappings, { software: '', value: '' }],
    }))
  }

  const handleRemoveMapping = (index: number) => {
    setForm((prev) => ({
      ...prev,
      mappings: prev.mappings.filter((_, idx) => idx !== index),
    }))
  }

  const handleSave = (event: React.FormEvent) => {
    event.preventDefault()
    const validationError = validateCustomSourceForm(form)
    if (validationError) {
      setFormError(validationError)
      return
    }
    setFormError(null)
    const isEditing = Boolean(editingSource)
    const payload = buildCustomSourcePayload(form, isEditing)
    saveMutation.mutate({ payload, isEditing })
  }

  const sources = sourcesQuery.data ?? []
  const isEditing = Boolean(editingSource)
  const selectedProviderMeta =
    PROVIDER_OPTIONS.find((opt) => opt.id === form.provider) ?? PROVIDER_OPTIONS[0]!

  return (
    <>
      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <GitBranch className="h-4 w-4" />
            Custom plugin sources
            {sources.length > 0 && (
              <Badge variant="secondary" className="text-xs font-normal">
                {sources.length}
              </Badge>
            )}
          </p>
          <Button type="button" size="sm" onClick={openCreateDialog}>
            <Plus className="mr-1.5 h-3.5 w-3.5" />
            Add source
          </Button>
        </PanelToolbar>
        <PanelBody className="p-0">
          {sources.length === 0 ? (
            <PanelEmpty
              icon={Package}
              title="No custom plugin sources"
              description="Configure GitHub Releases, Forgejo / Gitea, or Maven / Reposilite sources for custom or private plugins."
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Source</TableHead>
                  <TableHead>Provider</TableHead>
                  <TableHead>Repository / Endpoint</TableHead>
                  <TableHead>Version &amp; Auth</TableHead>
                  <TableHead className="w-[1%] text-right">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {sources.map((src) => {
                  const provider = normalizeProvider(src.provider)
                  const isPrefetching = prefetchingId === src.id && prefetchMutation.isPending
                  return (
                    <TableRow key={src.id}>
                      <TableCell className="h-auto whitespace-normal align-middle py-3">
                        <div className="flex items-center gap-2 flex-wrap">
                          <span className="text-sm font-medium">{src.displayName || src.id}</span>
                          {!src.enabled && (
                            <Badge variant="secondary" className="text-[11px]">
                              Disabled
                            </Badge>
                          )}
                          <Badge variant="outline" className="text-[11px]">
                            {formatPluginScopeSummary(
                              src.scope ?? { mode: src.autoInstall ? 'global' : 'manual' },
                            )}
                          </Badge>
                        </div>
                        <p className="text-xs text-muted-foreground font-mono">
                          {src.id}
                          {src.softwares && src.softwares.length > 0
                            ? ` · ${src.softwares.join(', ')}`
                            : ''}
                        </p>
                      </TableCell>
                      <TableCell className="h-auto align-middle">
                        <Badge
                          variant="outline"
                          className={cn('text-xs font-medium', getProviderBadgeClass(provider))}
                        >
                          {getProviderLabel(provider)}
                        </Badge>
                      </TableCell>
                      <TableCell className="h-auto whitespace-normal align-middle text-xs text-muted-foreground">
                        {formatSourceLocation(src)}
                      </TableCell>
                      <TableCell className="h-auto whitespace-normal align-middle text-xs text-muted-foreground">
                        <div className="space-y-0.5">
                          <p>{src.pinnedVersion ? `v${src.pinnedVersion}` : 'latest'}</p>
                          {(src.tokenConfigured || src.tokenEnv || src.usernameConfigured || src.usernameEnv) && (
                            <p className="inline-flex items-center gap-1 text-[11px]">
                              <KeyRound className="h-3 w-3" />
                              {src.tokenEnv || (src.tokenConfigured ? 'Token configured' : 'Auth configured')}
                            </p>
                          )}
                        </div>
                      </TableCell>
                      <TableCell className="h-auto align-middle text-right">
                        <div className="flex items-center justify-end gap-1.5">
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={!src.enabled || prefetchMutation.isPending}
                            onClick={() => prefetchMutation.mutate(src.id)}
                          >
                            {isPrefetching ? (
                              <RefreshCw className="h-3.5 w-3.5 animate-spin" />
                            ) : (
                              'Prefetch'
                            )}
                          </Button>
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={!src.enabled || rollbackMutation.isPending}
                            aria-label={`Rollback ${src.displayName || src.id}`}
                            onClick={() => {
                              setRollbackTarget(src)
                              setRollbackRolloutGroups(true)
                            }}
                          >
                            <RotateCcw className="h-3.5 w-3.5" />
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8"
                            aria-label={`Edit ${src.displayName || src.id}`}
                            onClick={() => openEditDialog(src)}
                          >
                            <Pencil className="h-3.5 w-3.5" />
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8 text-destructive hover:text-destructive"
                            aria-label={`Delete ${src.displayName || src.id}`}
                            onClick={() => setDeleteTarget(src)}
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          )}
        </PanelBody>
      </PanelShell>

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="flex max-h-[90vh] flex-col overflow-hidden sm:max-w-[620px]">
          <DialogHeader className="shrink-0">
            <DialogTitle>
              {isEditing ? 'Edit Custom Plugin Source' : 'Add Custom Plugin Source'}
            </DialogTitle>
            <DialogDescription>
              Configure a GitHub Releases, Forgejo / Gitea, or Maven / Reposilite repository.
            </DialogDescription>
          </DialogHeader>

          <form onSubmit={handleSave} className="flex min-h-0 flex-1 flex-col overflow-hidden">
            <div className="flex-1 grid gap-3 overflow-y-auto py-3 pr-2">
              <div className="grid gap-2">
                <Label>Provider</Label>
                <div
                  role="group"
                  aria-label="Plugin provider"
                  className="grid grid-cols-3 gap-2"
                >
                  {PROVIDER_OPTIONS.map((option) => {
                    const active = form.provider === option.id
                    return (
                      <button
                        key={option.id}
                        type="button"
                        aria-pressed={active}
                        onClick={() => {
                          setForm((prev) => ({ ...prev, provider: option.id }))
                          setFormError(null)
                        }}
                        className={cn(
                          'rounded-md border px-3 py-2 text-left text-xs font-medium transition-colors',
                          active
                            ? 'border-primary bg-primary/10 text-foreground'
                            : 'border-border bg-background text-muted-foreground hover:bg-accent hover:text-foreground',
                        )}
                      >
                        {option.label}
                      </button>
                    )
                  })}
                </div>
                <p className="text-xs text-muted-foreground">{selectedProviderMeta.description}</p>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div className="grid gap-1.5">
                  <Label htmlFor="custom-source-id">Source ID</Label>
                  <Input
                    id="custom-source-id"
                    value={form.id}
                    disabled={isEditing}
                    placeholder="my-custom-plugin"
                    onChange={(e) => setForm((prev) => ({ ...prev, id: e.target.value }))}
                  />
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="custom-source-name">Display Name</Label>
                  <Input
                    id="custom-source-name"
                    value={form.displayName}
                    placeholder="My Custom Plugin"
                    onChange={(e) => setForm((prev) => ({ ...prev, displayName: e.target.value }))}
                  />
                </div>
              </div>

              {form.provider === 'github' && (
                <div className="grid gap-1.5">
                  <Label htmlFor="custom-source-github-repo">GitHub Repository</Label>
                  <Input
                    id="custom-source-github-repo"
                    value={form.githubRepo}
                    placeholder="owner/repo"
                    onChange={(e) => setForm((prev) => ({ ...prev, githubRepo: e.target.value }))}
                  />
                </div>
              )}

              {form.provider === 'forgejo' && (
                <div className="grid grid-cols-2 gap-3">
                  <div className="grid gap-1.5">
                    <Label htmlFor="custom-source-base-url">Forgejo / Gitea Base URL</Label>
                    <Input
                      id="custom-source-base-url"
                      value={form.baseUrl}
                      placeholder="https://git.example.com"
                      onChange={(e) => setForm((prev) => ({ ...prev, baseUrl: e.target.value }))}
                    />
                  </div>
                  <div className="grid gap-1.5">
                    <Label htmlFor="custom-source-forgejo-repo">Repository</Label>
                    <Input
                      id="custom-source-forgejo-repo"
                      value={form.repo}
                      placeholder="owner/repo"
                      onChange={(e) => setForm((prev) => ({ ...prev, repo: e.target.value }))}
                    />
                  </div>
                </div>
              )}

              {form.provider === 'maven' && (
                <>
                  <div className="grid gap-1.5">
                    <Label htmlFor="custom-source-maven-url">Maven / Reposilite URL</Label>
                    <Input
                      id="custom-source-maven-url"
                      value={form.mavenRepoUrl}
                      placeholder="https://repo.example.com/releases"
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, mavenRepoUrl: e.target.value }))
                      }
                    />
                  </div>
                  <div className="grid grid-cols-2 gap-3">
                    <div className="grid gap-1.5">
                      <Label htmlFor="custom-source-group-id">Group ID</Label>
                      <Input
                        id="custom-source-group-id"
                        value={form.groupId}
                        placeholder="com.example.plugins"
                        onChange={(e) => setForm((prev) => ({ ...prev, groupId: e.target.value }))}
                      />
                    </div>
                    <div className="grid gap-1.5">
                      <Label htmlFor="custom-source-classifier">Classifier (Optional)</Label>
                      <Input
                        id="custom-source-classifier"
                        value={form.classifier}
                        placeholder="shaded"
                        onChange={(e) =>
                          setForm((prev) => ({ ...prev, classifier: e.target.value }))
                        }
                      />
                    </div>
                  </div>
                </>
              )}

              <div className="grid gap-2">
                <div className="flex items-center justify-between">
                  <Label>
                    {form.provider === 'maven'
                      ? 'Artifacts by Software'
                      : 'Asset Prefixes by Software'}
                  </Label>
                  <Button type="button" variant="outline" size="sm" onClick={handleAddMapping}>
                    <Plus className="mr-1 h-3 w-3" />
                    Add mapping
                  </Button>
                </div>
                <div className="space-y-2">
                  {form.mappings.map((row, idx) => (
                    <div key={idx} className="flex items-center gap-2">
                      <Input
                        aria-label={`Software ${idx + 1}`}
                        value={row.software}
                        placeholder="PAPER"
                        className="w-36"
                        onChange={(e) => handleMappingChange(idx, 'software', e.target.value)}
                      />
                      <Input
                        aria-label={
                          form.provider === 'maven'
                            ? `Artifact ID ${idx + 1}`
                            : `Asset prefix ${idx + 1}`
                        }
                        value={row.value}
                        placeholder={
                          form.provider === 'maven' ? 'my-plugin-paper' : 'my-plugin-paper-'
                        }
                        onChange={(e) => handleMappingChange(idx, 'value', e.target.value)}
                      />
                      {form.mappings.length > 1 && (
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon"
                          className="h-8 w-8 shrink-0"
                          aria-label={`Remove mapping ${idx + 1}`}
                          onClick={() => handleRemoveMapping(idx)}
                        >
                          <X className="h-3.5 w-3.5" />
                        </Button>
                      )}
                    </div>
                  ))}
                </div>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div className="grid gap-1.5">
                  <Label htmlFor="custom-source-pinned-version">Pinned Version (Optional)</Label>
                  <Input
                    id="custom-source-pinned-version"
                    value={form.pinnedVersion}
                    placeholder="blank = latest (e.g. 1.2.0)"
                    onChange={(e) =>
                      setForm((prev) => ({ ...prev, pinnedVersion: e.target.value }))
                    }
                  />
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="custom-source-token-env">Token Env Variable (Optional)</Label>
                  <Input
                    id="custom-source-token-env"
                    value={form.tokenEnv}
                    placeholder="CUSTOM_PLUGIN_TOKEN"
                    onChange={(e) => setForm((prev) => ({ ...prev, tokenEnv: e.target.value }))}
                  />
                </div>
              </div>

              {form.provider === 'maven' && (
                <div className="grid grid-cols-2 gap-3">
                  <div className="grid gap-1.5">
                    <Label htmlFor="custom-source-username-env">
                      Username Env Variable (Optional)
                    </Label>
                    <Input
                      id="custom-source-username-env"
                      value={form.usernameEnv}
                      placeholder="MAVEN_REPO_USER"
                      onChange={(e) =>
                        setForm((prev) => ({ ...prev, usernameEnv: e.target.value }))
                      }
                    />
                  </div>
                  <div className="grid gap-1.5">
                    <Label htmlFor="custom-source-username">Inline Username (Optional)</Label>
                    <Input
                      id="custom-source-username"
                      value={form.username}
                      placeholder={
                        editingSource?.usernameConfigured
                          ? 'Saved (leave blank to keep)'
                          : 'deploy-user'
                      }
                      onChange={(e) => setForm((prev) => ({ ...prev, username: e.target.value }))}
                    />
                    {isEditing && editingSource?.usernameConfigured && !form.username && (
                      <label className="flex items-center gap-2 text-xs text-muted-foreground">
                        <Checkbox
                          checked={form.clearUsername}
                          onCheckedChange={(checked) =>
                            setForm((prev) => ({ ...prev, clearUsername: checked === true }))
                          }
                        />
                        Clear saved inline username
                      </label>
                    )}
                  </div>
                </div>
              )}

              <div className="grid gap-1.5">
                <Label htmlFor="custom-source-token">
                  {form.provider === 'maven'
                    ? 'Inline Password / Token (Optional)'
                    : 'Inline Token (Optional)'}
                </Label>
                <Input
                  id="custom-source-token"
                  type="password"
                  value={form.token}
                  placeholder={
                    editingSource?.tokenConfigured
                      ? 'Saved (leave blank to keep existing token)'
                      : 'Prefer Token Env variable for production'
                  }
                  onChange={(e) => setForm((prev) => ({ ...prev, token: e.target.value }))}
                />
                {isEditing && editingSource?.tokenConfigured && !form.token && (
                  <label className="flex items-center gap-2 text-xs text-muted-foreground">
                    <Checkbox
                      checked={form.clearToken}
                      onCheckedChange={(checked) =>
                        setForm((prev) => ({ ...prev, clearToken: checked === true }))
                      }
                    />
                    Clear saved inline token
                  </label>
                )}
              </div>

              <div className="grid grid-cols-2 gap-3 pt-1">
                <div className="flex items-center justify-between rounded-lg border p-2.5">
                  <Label htmlFor="custom-source-enabled" className="text-xs cursor-pointer">
                    Enabled
                  </Label>
                  <Switch
                    id="custom-source-enabled"
                    checked={form.enabled}
                    onCheckedChange={(checked) => setForm((prev) => ({ ...prev, enabled: checked }))}
                  />
                </div>
                <div className="flex items-center justify-between rounded-lg border p-2.5">
                  <Label htmlFor="custom-source-autoinstall" className="text-xs cursor-pointer">
                    Auto-install
                  </Label>
                  <Switch
                    id="custom-source-autoinstall"
                    checked={form.autoInstall}
                    onCheckedChange={(checked) =>
                      setForm((prev) => {
                        const currentDraft =
                          prev.scopeDraft ?? scopeToDraft({ mode: prev.autoInstall ? 'global' : 'manual' })
                        const nextMode = checked
                          ? currentDraft.mode === 'manual'
                            ? 'scoped'
                            : currentDraft.mode
                          : 'manual'
                        return {
                          ...prev,
                          autoInstall: checked,
                          scopeDraft: { ...currentDraft, mode: nextMode },
                        }
                      })
                    }
                  />
                </div>
              </div>

              <PluginScopeFields
                draft={
                  form.scopeDraft ?? scopeToDraft({ mode: form.autoInstall ? 'global' : 'manual' })
                }
                onChange={(scopeDraft) =>
                  setForm((prev) => ({
                    ...prev,
                    scopeDraft,
                    autoInstall: scopeDraft.mode !== 'manual',
                  }))
                }
                idPrefix="custom-source-scope"
              />

              {formError && (
                <p role="alert" className="text-xs text-destructive">
                  {formError}
                </p>
              )}
            </div>

            <DialogFooter className="shrink-0 border-t pt-3">
              <Button type="button" variant="outline" onClick={() => setDialogOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={saveMutation.isPending}>
                {saveMutation.isPending ? (
                  <>
                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                    Saving...
                  </>
                ) : isEditing ? (
                  'Save Source'
                ) : (
                  'Add Source'
                )}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(next) => {
          if (!next) setDeleteTarget(null)
        }}
        title={`Delete custom source "${deleteTarget?.displayName || deleteTarget?.id || ''}"?`}
        description="This removes the custom plugin source configuration. Already installed JARs on servers are not removed."
        confirmLabel="Delete"
        variant="destructive"
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (!deleteTarget) return
          deleteMutation.mutate(deleteTarget.id)
        }}
      />

      <Dialog
        open={Boolean(rollbackTarget)}
        onOpenChange={(open) => {
          if (!open) setRollbackTarget(null)
        }}
      >
        <DialogContent className="flex max-h-[90vh] flex-col overflow-hidden sm:max-w-[460px]">
          <DialogHeader className="shrink-0">
            <DialogTitle>
              Rollback {rollbackTarget?.displayName || rollbackTarget?.id}
            </DialogTitle>
            <DialogDescription>
              Re-pin this custom source to its previous cached version and optionally roll out
              affected groups.
            </DialogDescription>
          </DialogHeader>
          <div className="flex-1 overflow-y-auto py-2">
            <label className="flex cursor-pointer items-start gap-2.5 rounded-md border p-3 text-xs">
              <Checkbox
                checked={rollbackRolloutGroups}
                onCheckedChange={(checked) => setRollbackRolloutGroups(checked === true)}
              />
              <span className="leading-snug">
                <span className="block font-medium text-foreground">
                  Rollout affected groups
                </span>
                <span className="text-muted-foreground">
                  Trigger gradual template rollout on groups matching this source&apos;s scope.
                </span>
              </span>
            </label>
          </div>
          <DialogFooter className="shrink-0 border-t pt-3">
            <Button type="button" variant="outline" onClick={() => setRollbackTarget(null)}>
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={!rollbackTarget || rollbackMutation.isPending}
              onClick={() => {
                if (!rollbackTarget) return
                rollbackMutation.mutate({
                  sourceId: rollbackTarget.id,
                  rolloutAffectedGroups: rollbackRolloutGroups,
                })
              }}
            >
              {rollbackMutation.isPending ? (
                <Loader2 className="mr-1.5 h-4 w-4 animate-spin" />
              ) : null}
              Confirm Rollback
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
