'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'
import { ActionButton, CheckboxControl, Field, VantageModal } from '@/ui'
import { formatAdminError } from './admin-surface'
import type { PluginScope, PluginScopeMode } from '@/types/api-responses'

export const PLUGIN_SCOPE_GROUP_TYPES = [
  'LOBBY',
  'GAME',
  'MINIGAME',
  'SURVIVAL',
  'CREATIVE',
  'PROXY',
  'CUSTOM',
] as const

export interface PluginScopeDraft {
  mode: PluginScopeMode
  groupTypes: string[]
  groupIdsText: string
  tagsText: string
  excludeGroupIdsText: string
  excludeTagsText: string
}

export function scopeToDraft(scope?: PluginScope | null): PluginScopeDraft {
  const mode: PluginScopeMode =
    scope?.mode === 'global' || scope?.mode === 'scoped' || scope?.mode === 'manual'
      ? scope.mode
      : 'manual'
  return {
    mode,
    groupTypes: Array.isArray(scope?.groupTypes)
      ? scope.groupTypes.map((t) => t.toUpperCase())
      : [],
    groupIdsText: (scope?.groupIds ?? []).join(', '),
    tagsText: (scope?.tags ?? []).join(', '),
    excludeGroupIdsText: (scope?.excludeGroupIds ?? []).join(', '),
    excludeTagsText: (scope?.excludeTags ?? []).join(', '),
  }
}

function parseCsvList(raw: string): string[] {
  return raw
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)
}

export function draftToScope(draft: PluginScopeDraft): PluginScope {
  const scope: PluginScope = { mode: draft.mode }
  if (draft.mode === 'scoped') {
    if (draft.groupTypes.length > 0) scope.groupTypes = draft.groupTypes
    const groupIds = parseCsvList(draft.groupIdsText)
    if (groupIds.length > 0) scope.groupIds = groupIds
    const tags = parseCsvList(draft.tagsText)
    if (tags.length > 0) scope.tags = tags
  }
  if (draft.mode !== 'manual') {
    const excludeGroupIds = parseCsvList(draft.excludeGroupIdsText)
    if (excludeGroupIds.length > 0) scope.excludeGroupIds = excludeGroupIds
    const excludeTags = parseCsvList(draft.excludeTagsText)
    if (excludeTags.length > 0) scope.excludeTags = excludeTags
  }
  return scope
}

export function formatPluginScopeSummary(scope?: PluginScope | null): string {
  if (!scope || !scope.mode) return 'Global'
  if (scope.mode === 'global') return 'Global'
  if (scope.mode === 'manual') return 'Manual'
  const parts: string[] = []
  if (scope.groupTypes?.length) parts.push(scope.groupTypes.join(', '))
  if (scope.groupIds?.length) parts.push(`${scope.groupIds.length} group(s)`)
  if (scope.tags?.length) parts.push(`tags: ${scope.tags.join(', ')}`)
  return parts.length > 0 ? `Scoped (${parts.join(' · ')})` : 'Scoped'
}

export function PluginScopeFields({
  draft,
  onChange,
  idPrefix = 'plugin-scope',
}: {
  draft: PluginScopeDraft
  onChange: (next: PluginScopeDraft) => void
  idPrefix?: string
}) {
  const toggleGroupType = (groupType: string, checked: boolean) => {
    const next = checked
      ? Array.from(new Set([...draft.groupTypes, groupType]))
      : draft.groupTypes.filter((item) => item !== groupType)
    onChange({ ...draft, groupTypes: next })
  }

  return (
    <div className="space-y-3">
      <div className="space-y-1.5">
        <span className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
          Deployment scope mode
        </span>
        <div role="group" aria-label="Plugin scope mode" className="grid grid-cols-3 gap-2">
          {(
            [
              { id: 'global', label: 'Global', desc: 'All compatible servers' },
              { id: 'scoped', label: 'Scoped', desc: 'Matching groups/tags' },
              { id: 'manual', label: 'Manual', desc: 'No auto-install' },
            ] as const
          ).map((opt) => {
            const active = draft.mode === opt.id
            return (
              <button
                key={opt.id}
                type="button"
                aria-pressed={active}
                onClick={() => onChange({ ...draft, mode: opt.id })}
                className={cn(
                  'rounded-[var(--ae-radius-sm)] border px-2.5 py-2 text-left',
                  'transition-[background-color,border-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  active
                    ? 'border-[var(--ae-accent)] bg-[var(--ae-accent-soft)] text-[var(--ae-text-primary)]'
                    : 'border-[var(--ae-border-control)] bg-[var(--ae-bg-elevated)] text-[var(--ae-text-secondary)] hover:bg-[var(--ae-bg-hover)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                <span className="block text-[0.75rem] font-medium">{opt.label}</span>
                <span className="block text-[0.75rem] text-[var(--ae-text-muted)]">{opt.desc}</span>
              </button>
            )
          })}
        </div>
      </div>

      {draft.mode === 'scoped' ? (
        <div className="space-y-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-3">
          <div className="space-y-1.5">
            <span className="text-[0.75rem] font-medium text-[var(--ae-text-secondary)]">
              Group types
            </span>
            <div className="flex flex-wrap gap-3">
              {PLUGIN_SCOPE_GROUP_TYPES.map((gt) => (
                <CheckboxControl
                  key={gt}
                  id={`${idPrefix}-gt-${gt}`}
                  label={gt}
                  checked={draft.groupTypes.includes(gt)}
                  onCheckedChange={(checked) => toggleGroupType(gt, checked === true)}
                />
              ))}
            </div>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Field
              id={`${idPrefix}-group-ids`}
              label="Include Group IDs (comma-separated)"
              value={draft.groupIdsText}
              placeholder="grp_lobby, grp_hub"
              onChange={(e) => onChange({ ...draft, groupIdsText: e.target.value })}
            />
            <Field
              id={`${idPrefix}-tags`}
              label="Include Tags (comma-separated)"
              value={draft.tagsText}
              placeholder="lobby, hub"
              onChange={(e) => onChange({ ...draft, tagsText: e.target.value })}
            />
          </div>
        </div>
      ) : null}

      {draft.mode !== 'manual' ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Field
            id={`${idPrefix}-exclude-groups`}
            label="Exclude Group IDs (Optional)"
            value={draft.excludeGroupIdsText}
            placeholder="grp_staging"
            onChange={(e) => onChange({ ...draft, excludeGroupIdsText: e.target.value })}
          />
          <Field
            id={`${idPrefix}-exclude-tags`}
            label="Exclude Tags (Optional)"
            value={draft.excludeTagsText}
            placeholder="no-signs, dev"
            onChange={(e) => onChange({ ...draft, excludeTagsText: e.target.value })}
          />
        </div>
      ) : null}
    </div>
  )
}

interface PluginScopeDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  packageId: string | null
  packageName: string
  initialScope?: PluginScope | null
}

function PluginScopeModalContent({
  open,
  onOpenChange,
  packageId,
  packageName,
  initialScope,
}: PluginScopeDialogProps) {
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<PluginScopeDraft>(() => scopeToDraft(initialScope))

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!packageId) return
      const payload = draftToScope(draft)
      await api.put(`/api/plugins/aelion/${encodeURIComponent(packageId)}/scope`, payload)
    },
    onSuccess: () => {
      toast.success(`Updated scope for ${packageName}`)
      onOpenChange(false)
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'aelion'] })
    },
    onError: (error) => {
      toast.error(formatAdminError(error, 'Failed to update plugin scope'))
    },
  })

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={`Edit Plugin Scope: ${packageName}`}
      description={`Control which server groups and tags automatically receive ${packageName} JARs`}
      footer={
        <>
          <ActionButton variant="outline" size="sm" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton
            variant="primary"
            size="sm"
            loading={saveMutation.isPending}
            disabled={!packageId || saveMutation.isPending}
            onClick={() => saveMutation.mutate()}
          >
            {saveMutation.isPending ? 'Saving' : 'Save Scope'}
          </ActionButton>
        </>
      }
    >
      <PluginScopeFields
        draft={draft}
        onChange={setDraft}
        idPrefix={`scope-${packageId ?? 'pkg'}`}
      />
    </VantageModal>
  )
}

export function PluginScopeDialog(props: PluginScopeDialogProps) {
  const resetKey = `${props.packageId ?? ''}:${JSON.stringify(props.initialScope ?? null)}:${String(props.open)}`
  return <PluginScopeModalContent key={resetKey} {...props} />
}
