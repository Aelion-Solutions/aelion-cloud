'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { api, getApiErrorMessage } from '@/lib/api'
import { cn } from '@/lib/utils'
import { toast } from 'sonner'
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
      <div className="grid gap-1.5">
        <Label>Deployment Scope Mode</Label>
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
                  'rounded-md border px-2.5 py-2 text-left transition-colors',
                  active
                    ? 'border-primary bg-primary/15 text-foreground'
                    : 'border-border bg-background text-muted-foreground hover:bg-accent hover:text-foreground',
                )}
              >
                <span className="block text-xs font-semibold">{opt.label}</span>
                <span className="block text-[11px] opacity-80">{opt.desc}</span>
              </button>
            )
          })}
        </div>
      </div>

      {draft.mode === 'scoped' && (
        <div className="space-y-3 rounded-md border bg-muted/20 p-3">
          <div className="space-y-1.5">
            <Label className="text-xs">Group Types</Label>
            <div className="flex flex-wrap gap-3">
              {PLUGIN_SCOPE_GROUP_TYPES.map((gt) => (
                <label key={gt} className="flex cursor-pointer items-center gap-1.5 text-xs">
                  <Checkbox
                    checked={draft.groupTypes.includes(gt)}
                    onCheckedChange={(checked) => toggleGroupType(gt, checked === true)}
                  />
                  <span>{gt}</span>
                </label>
              ))}
            </div>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="grid gap-1.5">
              <Label htmlFor={`${idPrefix}-group-ids`} className="text-xs">
                Include Group IDs (comma-separated)
              </Label>
              <Input
                id={`${idPrefix}-group-ids`}
                value={draft.groupIdsText}
                placeholder="grp_lobby, grp_hub"
                onChange={(e) => onChange({ ...draft, groupIdsText: e.target.value })}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor={`${idPrefix}-tags`} className="text-xs">
                Include Tags (comma-separated)
              </Label>
              <Input
                id={`${idPrefix}-tags`}
                value={draft.tagsText}
                placeholder="lobby, hub"
                onChange={(e) => onChange({ ...draft, tagsText: e.target.value })}
              />
            </div>
          </div>
        </div>
      )}

      {draft.mode !== 'manual' && (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor={`${idPrefix}-exclude-groups`} className="text-xs">
              Exclude Group IDs (Optional)
            </Label>
            <Input
              id={`${idPrefix}-exclude-groups`}
              value={draft.excludeGroupIdsText}
              placeholder="grp_staging"
              onChange={(e) => onChange({ ...draft, excludeGroupIdsText: e.target.value })}
            />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor={`${idPrefix}-exclude-tags`} className="text-xs">
              Exclude Tags (Optional)
            </Label>
            <Input
              id={`${idPrefix}-exclude-tags`}
              value={draft.excludeTagsText}
              placeholder="no-signs, dev"
              onChange={(e) => onChange({ ...draft, excludeTagsText: e.target.value })}
            />
          </div>
        </div>
      )}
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

function PluginScopeDialogBody({
  packageId,
  packageName,
  initialScope,
  onClose,
}: {
  packageId: string | null
  packageName: string
  initialScope?: PluginScope | null
  onClose: () => void
}) {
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
      onClose()
      void queryClient.invalidateQueries({ queryKey: ['plugins', 'aelion'] })
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to update plugin scope'))
    },
  })

  return (
    <>
      <div className="flex-1 overflow-y-auto py-3 pr-2">
        <PluginScopeFields draft={draft} onChange={setDraft} idPrefix={`scope-${packageId ?? 'pkg'}`} />
      </div>

      <DialogFooter className="shrink-0 border-t pt-3">
        <Button type="button" variant="outline" onClick={onClose}>
          Cancel
        </Button>
        <Button
          type="button"
          disabled={!packageId || saveMutation.isPending}
          onClick={() => saveMutation.mutate()}
        >
          {saveMutation.isPending ? (
            <>
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              Saving...
            </>
          ) : (
            'Save Scope'
          )}
        </Button>
      </DialogFooter>
    </>
  )
}

export function PluginScopeDialog({
  open,
  onOpenChange,
  packageId,
  packageName,
  initialScope,
}: PluginScopeDialogProps) {
  const resetKey = `${packageId ?? ''}:${JSON.stringify(initialScope ?? null)}:${String(open)}`

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[90vh] flex-col overflow-hidden sm:max-w-[560px]">
        <DialogHeader className="shrink-0">
          <DialogTitle>Edit Plugin Scope: {packageName}</DialogTitle>
          <DialogDescription>
            Control which server groups and tags automatically receive {packageName} JARs.
          </DialogDescription>
        </DialogHeader>

        {open && (
          <PluginScopeDialogBody
            key={resetKey}
            packageId={packageId}
            packageName={packageName}
            initialScope={initialScope}
            onClose={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}
