'use client'

import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as PopoverPrimitive from '@radix-ui/react-popover'
import type { ApiResponse, RestTag } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { ActionButton, Divider, Field } from '@/ui'
import { toast } from 'sonner'
import { Check, Plus, Tag as TagIcon, X } from 'lucide-react'
import { cn } from '@/lib/utils'

const PRESET_COLORS = [
  '#d73a4a',
  '#0075ca',
  '#a2eeef',
  '#7057ff',
  '#008672',
  '#e4e669',
  '#d93f0b',
  '#0e8a16',
  '#fbca04',
  '#5319e7',
] as const

function contrastText(hex: string): string {
  const cleaned = hex.replace('#', '')
  if (cleaned.length < 6) return '#ffffff'
  const r = Number.parseInt(cleaned.slice(0, 2), 16)
  const g = Number.parseInt(cleaned.slice(2, 4), 16)
  const b = Number.parseInt(cleaned.slice(4, 6), 16)
  const luminance = (0.299 * r + 0.587 * g + 0.114 * b) / 255
  return luminance > 0.6 ? '#14161B' : '#FFFFFF'
}

export function TagChip({
  tag,
  onRemove,
  className,
}: {
  tag: Pick<RestTag, 'name' | 'color'>
  onRemove?: () => void
  className?: string
}) {
  return (
    <span
      data-slot="tag-chip"
      className={cn(
        'inline-flex items-center gap-1 rounded-[var(--ae-radius-sm)] px-2 py-0.5 text-[0.75rem] font-medium leading-4',
        className,
      )}
      style={{ backgroundColor: tag.color, color: contrastText(tag.color) }}
    >
      <span>{tag.name}</span>
      {onRemove ? (
        <button
          type="button"
          onClick={onRemove}
          className="inline-flex h-4 w-4 items-center justify-center rounded-[var(--ae-radius-xs)] opacity-80 transition-[opacity] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:opacity-100"
          aria-label={`Remove ${tag.name}`}
        >
          <X size={12} strokeWidth={1.5} aria-hidden="true" />
        </button>
      ) : null}
    </span>
  )
}

export function ResourceTagEditor({
  resourceType,
  resourceId,
  canEdit,
}: {
  resourceType: 'servers' | 'groups'
  resourceId: string
  canEdit: boolean
}) {
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  const [newName, setNewName] = useState('')
  const [newColor, setNewColor] = useState<string>(PRESET_COLORS[0])

  const { data: allTags = [] } = useQuery({
    queryKey: ['tags'],
    queryFn: async () => {
      const res = await api.get<ApiResponse<RestTag[]>>('/api/tags')
      return res.data.data ?? []
    },
  })

  const { data: assigned = [] } = useQuery({
    queryKey: [resourceType, resourceId, 'tags'],
    queryFn: async () => {
      const res = await api.get<ApiResponse<RestTag[]>>(`/api/${resourceType}/${resourceId}/tags`)
      return res.data.data ?? []
    },
    enabled: !!resourceId,
  })

  const assignedIds = useMemo(() => new Set(assigned.map((t) => t.id)), [assigned])

  const setMutation = useMutation({
    mutationFn: async (tagIds: string[]) => {
      const res = await api.put<ApiResponse<RestTag[]>>(`/api/${resourceType}/${resourceId}/tags`, {
        tagIds,
      })
      return res.data.data ?? []
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [resourceType, resourceId, 'tags'] })
      void queryClient.invalidateQueries({ queryKey: [resourceType] })
    },
    onError: (err) => {
      toast.error(formatError(getApiErrorMessage(err, 'Failed to update tags'), 'Failed to update tags'))
    },
  })

  const createMutation = useMutation({
    mutationFn: async () => {
      const res = await api.post<ApiResponse<RestTag>>('/api/tags', {
        name: newName.trim(),
        color: newColor,
      })
      return res.data.data!
    },
    onSuccess: async (created) => {
      void queryClient.invalidateQueries({ queryKey: ['tags'] })
      setNewName('')
      await setMutation.mutateAsync([...assignedIds, created.id])
      toast.success('Tag created')
    },
    onError: (err) => {
      toast.error(formatError(getApiErrorMessage(err, 'Failed to create tag'), 'Failed to create tag'))
    },
  })

  const toggle = (tagId: string) => {
    if (!canEdit) return
    const next = new Set(assignedIds)
    if (next.has(tagId)) next.delete(tagId)
    else next.add(tagId)
    setMutation.mutate([...next])
  }

  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {assigned.map((tag) => (
        <TagChip
          key={tag.id}
          tag={tag}
          onRemove={canEdit ? () => toggle(tag.id) : undefined}
        />
      ))}
      {canEdit ? (
        <PopoverPrimitive.Root open={open} onOpenChange={setOpen}>
          <PopoverPrimitive.Trigger asChild>
            <ActionButton
              type="button"
              variant="outline"
              size="sm"
              leadingIcon={<TagIcon size={13} strokeWidth={1.5} />}
            >
              Tags
            </ActionButton>
          </PopoverPrimitive.Trigger>
          <PopoverPrimitive.Portal>
            <PopoverPrimitive.Content
              align="start"
              sideOffset={6}
              className="z-50 w-72 space-y-3 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-3.5 text-[var(--ae-text-primary)] shadow-lg outline-none"
            >
              <div className="space-y-1.5">
                <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                  Apply tags
                </p>
                <div className="max-h-48 space-y-0.5 overflow-y-auto">
                  {allTags.length === 0 ? (
                    <p className="py-1 text-[0.75rem] text-[var(--ae-text-muted)]">
                      No tags yet — create one below
                    </p>
                  ) : (
                    allTags.map((tag) => {
                      const selected = assignedIds.has(tag.id)
                      return (
                        <button
                          key={tag.id}
                          type="button"
                          className="flex w-full items-center gap-2 rounded-[var(--ae-radius-sm)] px-2 py-1.5 text-left text-[0.8125rem] text-[var(--ae-text-primary)] transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-elevated)]"
                          onClick={() => toggle(tag.id)}
                        >
                          <span
                            className="h-3 w-3 shrink-0 rounded-[var(--ae-radius-xs)]"
                            style={{ backgroundColor: tag.color }}
                            aria-hidden="true"
                          />
                          <span className="flex-1 truncate">{tag.name}</span>
                          {selected ? (
                            <Check
                              size={14}
                              strokeWidth={1.5}
                              className="shrink-0 text-[var(--ae-accent)]"
                              aria-hidden="true"
                            />
                          ) : null}
                        </button>
                      )
                    })
                  )}
                </div>
              </div>

              <Divider />

              <div className="space-y-2.5">
                <Field
                  id={`new-tag-name-${resourceId}`}
                  label="New tag"
                  value={newName}
                  onChange={(e) => setNewName(e.target.value)}
                  placeholder="Tag name"
                  maxLength={50}
                />
                <div className="flex flex-wrap gap-1.5" role="group" aria-label="Tag color">
                  {PRESET_COLORS.map((color) => {
                    const selected = newColor === color
                    return (
                      <button
                        key={color}
                        type="button"
                        aria-label={`Color ${color}`}
                        aria-pressed={selected}
                        className={cn(
                          'h-5 w-5 rounded-[var(--ae-radius-xs)] border transition-[transform] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                          selected
                            ? 'border-[var(--ae-text-primary)] ring-2 ring-[var(--ae-accent)] ring-offset-1 ring-offset-[var(--ae-bg-overlay)]'
                            : 'border-[var(--ae-border-subtle)]',
                        )}
                        style={{ backgroundColor: color }}
                        onClick={() => setNewColor(color)}
                      />
                    )
                  })}
                </div>
                <ActionButton
                  type="button"
                  variant="primary"
                  size="sm"
                  className="w-full"
                  loading={createMutation.isPending}
                  disabled={!newName.trim() || createMutation.isPending}
                  leadingIcon={<Plus size={14} strokeWidth={1.5} />}
                  onClick={() => createMutation.mutate()}
                >
                  Create & apply
                </ActionButton>
              </div>
            </PopoverPrimitive.Content>
          </PopoverPrimitive.Portal>
        </PopoverPrimitive.Root>
      ) : null}
    </div>
  )
}
