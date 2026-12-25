'use client'

import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { ApiResponse, RestTag } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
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
]

function contrastText(hex: string): string {
  const c = hex.replace('#', '')
  const r = Number.parseInt(c.slice(0, 2), 16)
  const g = Number.parseInt(c.slice(2, 4), 16)
  const b = Number.parseInt(c.slice(4, 6), 16)
  const luminance = (0.299 * r + 0.587 * g + 0.114 * b) / 255
  return luminance > 0.6 ? '#1f2937' : '#ffffff'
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
      className={cn(
        'inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium',
        className,
      )}
      style={{ backgroundColor: tag.color, color: contrastText(tag.color) }}
    >
      {tag.name}
      {onRemove ? (
        <button type="button" onClick={onRemove} className="opacity-80 hover:opacity-100" aria-label={`Remove ${tag.name}`}>
          <X className="h-3 w-3" />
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
  const [newColor, setNewColor] = useState(PRESET_COLORS[0])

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
      const res = await api.put<ApiResponse<RestTag[]>>(`/api/${resourceType}/${resourceId}/tags`, { tagIds })
      return res.data.data ?? []
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [resourceType, resourceId, 'tags'] })
      void queryClient.invalidateQueries({ queryKey: [resourceType] })
    },
    onError: (err) => toast.error(getApiErrorMessage(err, 'Failed to update tags')),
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
    onError: (err) => toast.error(getApiErrorMessage(err, 'Failed to create tag')),
  })

  const toggle = (tagId: string) => {
    if (!canEdit) return
    const next = new Set(assignedIds)
    if (next.has(tagId)) next.delete(tagId)
    else next.add(tagId)
    setMutation.mutate([...next])
  }

  return (
    <div className="flex flex-wrap items-center gap-2">
      {assigned.map((tag) => (
        <TagChip
          key={tag.id}
          tag={tag}
          onRemove={canEdit ? () => toggle(tag.id) : undefined}
        />
      ))}
      {canEdit ? (
        <Popover open={open} onOpenChange={setOpen}>
          <PopoverTrigger asChild>
            <Button type="button" variant="outline" size="sm" className="h-7 gap-1 px-2 text-xs">
              <TagIcon className="h-3.5 w-3.5" />
              Tags
            </Button>
          </PopoverTrigger>
          <PopoverContent className="w-72 space-y-3" align="start">
            <div className="space-y-1">
              <p className="text-sm font-medium">Apply tags</p>
              <div className="max-h-48 space-y-1 overflow-y-auto">
                {allTags.length === 0 ? (
                  <p className="text-xs text-muted-foreground">No tags yet. Create one below.</p>
                ) : (
                  allTags.map((tag) => {
                    const selected = assignedIds.has(tag.id)
                    return (
                      <button
                        key={tag.id}
                        type="button"
                        className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted"
                        onClick={() => toggle(tag.id)}
                      >
                        <span
                          className="h-3 w-3 shrink-0 rounded-full"
                          style={{ backgroundColor: tag.color }}
                        />
                        <span className="flex-1 truncate">{tag.name}</span>
                        {selected ? <Check className="h-4 w-4 text-primary" /> : null}
                      </button>
                    )
                  })
                )}
              </div>
            </div>
            <div className="space-y-2 border-t pt-3">
              <Label htmlFor="new-tag-name">New tag</Label>
              <Input
                id="new-tag-name"
                value={newName}
                onChange={(e) => setNewName(e.target.value)}
                placeholder="Name"
                maxLength={50}
              />
              <div className="flex flex-wrap gap-1.5">
                {PRESET_COLORS.map((color) => (
                  <button
                    key={color}
                    type="button"
                    className={cn(
                      'h-5 w-5 rounded-full border-2',
                      newColor === color ? 'border-foreground' : 'border-transparent',
                    )}
                    style={{ backgroundColor: color }}
                    onClick={() => setNewColor(color)}
                    aria-label={`Color ${color}`}
                  />
                ))}
              </div>
              <Button
                type="button"
                size="sm"
                className="w-full"
                disabled={!newName.trim() || createMutation.isPending}
                onClick={() => createMutation.mutate()}
              >
                <Plus className="mr-1 h-3.5 w-3.5" />
                Create & apply
              </Button>
            </div>
          </PopoverContent>
        </Popover>
      ) : null}
    </div>
  )
}
