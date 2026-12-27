'use client'

import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  GitBranch,
  Package,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
  KeyRound,
  RotateCcw,
  X,
} from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'
import {
  ActionButton,
  CheckboxControl,
  ConfirmModal,
  EmptyView,
  Field,
  LedgerTable,
  SwitchControl,
  Tag,
  VantageModal,
  type LedgerColumn,
  type TagTone,
} from '@/ui'
import {
  PluginScopeFields,
  draftToScope,
  formatPluginScopeSummary,
  scopeToDraft,
  type PluginScopeDraft,
} from './plugin-scope-dialog'
import { AdminPanel, AdminPanelBody, AdminPanelHeader, formatAdminError } from './admin-surface'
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
    description: 'Download release JARs from a public or private GitHub repository',
  },
  {
    id: 'forgejo',
    label: 'Forgejo / Gitea',
    shortLabel: 'Forgejo / Gitea',
    description: 'Download release JARs from a self-hosted Forgejo or Gitea instance',
  },
  {
    id: 'maven',
    label: 'Maven / Reposilite',
    shortLabel: 'Maven / Reposilite',
    description: 'Resolve versioned JARs from maven-metadata.xml on Reposilite or Maven',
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

function getProviderTone(provider?: string): TagTone {
  const normalized = normalizeProvider(provider)
  if (normalized === 'forgejo') return 'live'
  if (normalized === 'maven') return 'warn'
  return 'active'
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
    return [source.baseUrl, repo].filter(Boolean).join(' · ') || '—'
  }
  if (provider === 'maven') {
    return [source.mavenRepoUrl, source.groupId].filter(Boolean).join(' · ') || '—'
  }
  return source.githubRepo || '—'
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
      toast.error(formatAdminError(error, 'Failed to save custom plugin source'))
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
      toast.error(formatAdminError(error, 'Failed to delete custom plugin source'))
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
        toast.error(failed[0]?.error || `Prefetch completed with ${failed.length} failure(s)`)
      } else {
        toast.success('Custom plugin artifacts prefetched')
      }
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'custom'] })
    },
    onError: (error) => {
      toast.error(formatAdminError(error, 'Failed to prefetch custom plugin'))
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
      toast.error(formatAdminError(error, 'Failed to roll back custom plugin'))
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

  const columns = useMemo<LedgerColumn<CustomPluginSourceView>[]>(
    () => [
      {
        id: 'source',
        header: 'Source',
        render: (src) => (
          <div className="min-w-0 space-y-1">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="font-medium text-[var(--ae-text-primary)]">
                {src.displayName || src.id}
              </span>
              {!src.enabled ? <Tag tone="neutral">Disabled</Tag> : null}
              <Tag tone="neutral">
                {formatPluginScopeSummary(
                  src.scope ?? { mode: src.autoInstall ? 'global' : 'manual' },
                )}
              </Tag>
            </div>
            <p className="font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
              {src.id}
              {src.softwares && src.softwares.length > 0 ? ` · ${src.softwares.join(', ')}` : ''}
            </p>
          </div>
        ),
      },
      {
        id: 'provider',
        header: 'Provider',
        render: (src) => {
          const provider = normalizeProvider(src.provider)
          return <Tag tone={getProviderTone(provider)}>{getProviderLabel(provider)}</Tag>
        },
      },
      {
        id: 'location',
        header: 'Repository / endpoint',
        className: 'max-w-[260px]',
        render: (src) => (
          <span className="block truncate font-mono text-[0.75rem] text-[var(--ae-text-secondary)]">
            {formatSourceLocation(src)}
          </span>
        ),
      },
      {
        id: 'version',
        header: 'Version and auth',
        render: (src) => (
          <div className="space-y-0.5 text-[0.75rem] text-[var(--ae-text-muted)]">
            <p className="font-mono">{src.pinnedVersion ? `v${src.pinnedVersion}` : 'latest'}</p>
            {(src.tokenConfigured || src.tokenEnv || src.usernameConfigured || src.usernameEnv) ? (
              <p className="inline-flex items-center gap-1">
                <KeyRound size={12} strokeWidth={1.5} aria-hidden="true" />
                <span>
                  {src.tokenEnv || (src.tokenConfigured ? 'Token configured' : 'Auth configured')}
                </span>
              </p>
            ) : null}
          </div>
        ),
      },
      {
        id: 'actions',
        header: 'Actions',
        align: 'right',
        render: (src) => {
          const isPrefetching = prefetchingId === src.id && prefetchMutation.isPending
          return (
            <div className="inline-flex items-center justify-end gap-1">
              <ActionButton
                variant="outline"
                size="sm"
                disabled={!src.enabled || prefetchMutation.isPending}
                onClick={() => prefetchMutation.mutate(src.id)}
              >
                {isPrefetching ? (
                  <RefreshCw size={13} strokeWidth={1.5} className="animate-spin" aria-hidden="true" />
                ) : (
                  'Prefetch'
                )}
              </ActionButton>
              <ActionButton
                variant="outline"
                size="icon"
                className="h-7 w-7"
                disabled={!src.enabled || rollbackMutation.isPending}
                aria-label={`Rollback ${src.displayName || src.id}`}
                onClick={() => {
                  setRollbackTarget(src)
                  setRollbackRolloutGroups(true)
                }}
              >
                <RotateCcw size={13} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
              <ActionButton
                variant="ghost"
                size="icon"
                className="h-7 w-7"
                aria-label={`Edit ${src.displayName || src.id}`}
                onClick={() => openEditDialog(src)}
              >
                <Pencil size={13} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
              <ActionButton
                variant="ghost"
                size="icon"
                className="h-7 w-7 hover:text-[var(--ae-status-fault)]"
                aria-label={`Delete ${src.displayName || src.id}`}
                onClick={() => setDeleteTarget(src)}
              >
                <Trash2 size={13} strokeWidth={1.5} aria-hidden="true" />
              </ActionButton>
            </div>
          )
        },
      },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [prefetchingId, prefetchMutation.isPending, rollbackMutation.isPending],
  )

  return (
    <>
      <AdminPanel>
        <AdminPanelHeader
          icon={GitBranch}
          title="Custom plugin sources"
          badge={sources.length > 0 ? <Tag tone="mono">{sources.length}</Tag> : undefined}
          actions={
            <ActionButton
              variant="primary"
              size="sm"
              leadingIcon={<Plus size={14} strokeWidth={1.5} />}
              onClick={openCreateDialog}
            >
              Add source
            </ActionButton>
          }
        />
        <AdminPanelBody className="p-0">
          <LedgerTable
            rows={sources}
            columns={columns}
            getRowKey={(src) => src.id}
            getRowStatus={(src) => (src.enabled ? 'live' : 'muted')}
            getRowDegradedLabel={() => undefined}
            caption="Custom plugin sources"
            className="rounded-none border-0"
            emptyState={
              <EmptyView
                icon={Package}
                title="No custom plugin sources"
                description="Configure GitHub Releases, Forgejo / Gitea, or Maven / Reposilite sources for custom or private plugins"
                className="rounded-none border-0 py-8"
              />
            }
          />
        </AdminPanelBody>
      </AdminPanel>

      <VantageModal
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        size="lg"
        title={isEditing ? 'Edit Custom Plugin Source' : 'Add Custom Plugin Source'}
        description="Configure a GitHub Releases, Forgejo / Gitea, or Maven / Reposilite repository"
        footer={
          <>
            <ActionButton variant="outline" size="sm" onClick={() => setDialogOpen(false)}>
              Cancel
            </ActionButton>
            <ActionButton
              type="submit"
              form="custom-source-form"
              variant="primary"
              size="sm"
              loading={saveMutation.isPending}
            >
              {saveMutation.isPending ? 'Saving' : isEditing ? 'Save Source' : 'Add Source'}
            </ActionButton>
          </>
        }
      >
        <form id="custom-source-form" onSubmit={handleSave} className="space-y-4">
          <div className="space-y-2">
            <span className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
              Provider
            </span>
            <div role="group" aria-label="Plugin provider" className="grid grid-cols-3 gap-2">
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
                      'rounded-[var(--ae-radius-sm)] border px-3 py-2 text-left text-[0.75rem] font-medium',
                      'transition-[background-color,border-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                      active
                        ? 'border-[var(--ae-accent)] bg-[var(--ae-accent-soft)] text-[var(--ae-text-primary)]'
                        : 'border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-hover)] hover:text-[var(--ae-text-primary)]',
                    )}
                  >
                    {option.label}
                  </button>
                )
              })}
            </div>
            <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
              {selectedProviderMeta.description}
            </p>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Field
              id="custom-source-id"
              label="Source ID"
              value={form.id}
              disabled={isEditing}
              placeholder="my-custom-plugin"
              onChange={(e) => setForm((prev) => ({ ...prev, id: e.target.value }))}
            />
            <Field
              id="custom-source-name"
              label="Display Name"
              value={form.displayName}
              placeholder="My Custom Plugin"
              onChange={(e) => setForm((prev) => ({ ...prev, displayName: e.target.value }))}
            />
          </div>

          {form.provider === 'github' ? (
            <Field
              id="custom-source-github-repo"
              label="GitHub Repository"
              value={form.githubRepo}
              placeholder="owner/repo"
              onChange={(e) => setForm((prev) => ({ ...prev, githubRepo: e.target.value }))}
            />
          ) : null}

          {form.provider === 'forgejo' ? (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Field
                id="custom-source-base-url"
                label="Forgejo / Gitea Base URL"
                value={form.baseUrl}
                placeholder="https://git.example.com"
                onChange={(e) => setForm((prev) => ({ ...prev, baseUrl: e.target.value }))}
              />
              <Field
                id="custom-source-forgejo-repo"
                label="Repository"
                value={form.repo}
                placeholder="owner/repo"
                onChange={(e) => setForm((prev) => ({ ...prev, repo: e.target.value }))}
              />
            </div>
          ) : null}

          {form.provider === 'maven' ? (
            <div className="space-y-3">
              <Field
                id="custom-source-maven-url"
                label="Maven / Reposilite URL"
                value={form.mavenRepoUrl}
                placeholder="https://repo.example.com/releases"
                onChange={(e) => setForm((prev) => ({ ...prev, mavenRepoUrl: e.target.value }))}
              />
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <Field
                  id="custom-source-group-id"
                  label="Group ID"
                  value={form.groupId}
                  placeholder="com.example.plugins"
                  onChange={(e) => setForm((prev) => ({ ...prev, groupId: e.target.value }))}
                />
                <Field
                  id="custom-source-classifier"
                  label="Classifier (Optional)"
                  value={form.classifier}
                  placeholder="shaded"
                  onChange={(e) => setForm((prev) => ({ ...prev, classifier: e.target.value }))}
                />
              </div>
            </div>
          ) : null}

          <div className="space-y-2">
            <div className="flex items-center justify-between gap-2">
              <span className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                {form.provider === 'maven'
                  ? 'Artifacts by software'
                  : 'Asset prefixes by software'}
              </span>
              <ActionButton
                variant="outline"
                size="sm"
                leadingIcon={<Plus size={13} strokeWidth={1.5} />}
                onClick={handleAddMapping}
              >
                Add mapping
              </ActionButton>
            </div>
            <div className="space-y-2">
              {form.mappings.map((row, idx) => (
                <div key={idx} className="flex items-center gap-2">
                  <Field
                    aria-label={`Software ${idx + 1}`}
                    wrapperClassName="w-36"
                    value={row.software}
                    placeholder="PAPER"
                    onChange={(e) => handleMappingChange(idx, 'software', e.target.value)}
                  />
                  <Field
                    aria-label={
                      form.provider === 'maven'
                        ? `Artifact ID ${idx + 1}`
                        : `Asset prefix ${idx + 1}`
                    }
                    wrapperClassName="flex-1"
                    value={row.value}
                    placeholder={
                      form.provider === 'maven' ? 'my-plugin-paper' : 'my-plugin-paper-'
                    }
                    onChange={(e) => handleMappingChange(idx, 'value', e.target.value)}
                  />
                  {form.mappings.length > 1 ? (
                    <ActionButton
                      variant="ghost"
                      size="icon"
                      className="h-8 w-8 shrink-0"
                      aria-label={`Remove mapping ${idx + 1}`}
                      onClick={() => handleRemoveMapping(idx)}
                    >
                      <X size={14} strokeWidth={1.5} aria-hidden="true" />
                    </ActionButton>
                  ) : null}
                </div>
              ))}
            </div>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Field
              id="custom-source-pinned-version"
              label="Pinned Version (Optional)"
              value={form.pinnedVersion}
              placeholder="Blank tracks latest (e.g. 1.2.0)"
              onChange={(e) => setForm((prev) => ({ ...prev, pinnedVersion: e.target.value }))}
            />
            <Field
              id="custom-source-token-env"
              label="Token Env Variable (Optional)"
              value={form.tokenEnv}
              placeholder="CUSTOM_PLUGIN_TOKEN"
              onChange={(e) => setForm((prev) => ({ ...prev, tokenEnv: e.target.value }))}
            />
          </div>

          {form.provider === 'maven' ? (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Field
                id="custom-source-username-env"
                label="Username Env Variable (Optional)"
                value={form.usernameEnv}
                placeholder="MAVEN_REPO_USER"
                onChange={(e) => setForm((prev) => ({ ...prev, usernameEnv: e.target.value }))}
              />
              <div className="space-y-2">
                <Field
                  id="custom-source-username"
                  label="Inline Username (Optional)"
                  value={form.username}
                  placeholder={
                    editingSource?.usernameConfigured
                      ? 'Saved (leave blank to keep)'
                      : 'deploy-user'
                  }
                  onChange={(e) => setForm((prev) => ({ ...prev, username: e.target.value }))}
                />
                {isEditing && editingSource?.usernameConfigured && !form.username ? (
                  <CheckboxControl
                    id="custom-source-clear-user"
                    label="Clear saved inline username"
                    checked={form.clearUsername}
                    onCheckedChange={(checked) =>
                      setForm((prev) => ({ ...prev, clearUsername: checked === true }))
                    }
                  />
                ) : null}
              </div>
            </div>
          ) : null}

          <div className="space-y-2">
            <Field
              id="custom-source-token"
              label={
                form.provider === 'maven'
                  ? 'Inline Password / Token (Optional)'
                  : 'Inline Token (Optional)'
              }
              type="password"
              value={form.token}
              placeholder={
                editingSource?.tokenConfigured
                  ? 'Saved (leave blank to keep existing token)'
                  : 'Prefer Token Env variable for production'
              }
              onChange={(e) => setForm((prev) => ({ ...prev, token: e.target.value }))}
            />
            {isEditing && editingSource?.tokenConfigured && !form.token ? (
              <CheckboxControl
                id="custom-source-clear-token"
                label="Clear saved inline token"
                checked={form.clearToken}
                onCheckedChange={(checked) =>
                  setForm((prev) => ({ ...prev, clearToken: checked === true }))
                }
              />
            ) : null}
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
              <SwitchControl
                id="custom-source-enabled"
                label="Enabled"
                checked={form.enabled}
                onCheckedChange={(checked) => setForm((prev) => ({ ...prev, enabled: checked }))}
              />
            </div>
            <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
              <SwitchControl
                id="custom-source-autoinstall"
                label="Auto-install"
                checked={form.autoInstall}
                onCheckedChange={(checked) =>
                  setForm((prev) => {
                    const currentDraft =
                      prev.scopeDraft ??
                      scopeToDraft({ mode: prev.autoInstall ? 'global' : 'manual' })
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

          {formError ? (
            <p role="alert" className="text-[0.75rem] font-medium text-[var(--ae-status-fault)]">
              {formError}
            </p>
          ) : null}
        </form>
      </VantageModal>

      <ConfirmModal
        open={Boolean(deleteTarget)}
        onOpenChange={(next) => {
          if (!next) setDeleteTarget(null)
        }}
        title={`Delete custom source "${deleteTarget?.displayName || deleteTarget?.id || ''}"?`}
        description="This removes the custom plugin source configuration. Already installed JARs on servers are not removed."
        confirmLabel="Delete"
        destructive
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (!deleteTarget) return
          deleteMutation.mutate(deleteTarget.id)
        }}
      />

      <ConfirmModal
        open={Boolean(rollbackTarget)}
        onOpenChange={(open) => {
          if (!open) setRollbackTarget(null)
        }}
        title={`Rollback ${rollbackTarget?.displayName || rollbackTarget?.id || ''}`}
        description="Re-pin this custom source to its previous cached version and optionally roll out affected groups"
        confirmLabel="Confirm Rollback"
        destructive
        loading={rollbackMutation.isPending}
        onConfirm={() => {
          if (!rollbackTarget) return
          rollbackMutation.mutate({
            sourceId: rollbackTarget.id,
            rolloutAffectedGroups: rollbackRolloutGroups,
          })
        }}
      >
        <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
          <CheckboxControl
            id="custom-rollback-rollout"
            label="Rollout affected groups"
            description="Trigger gradual template rollout on groups matching this source's scope"
            checked={rollbackRolloutGroups}
            onCheckedChange={(checked) => setRollbackRolloutGroups(checked === true)}
          />
        </div>
      </ConfirmModal>
    </>
  )
}
