'use client'

import { useId, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import * as PopoverPrimitive from '@radix-ui/react-popover'
import type { ApiResponse, Node } from '@aelion/shared'
import { api } from '@/lib/api'
import { ActionButton, Divider, Field, Tag } from '@/ui'
import { Check, ChevronsUpDown, Search, X } from 'lucide-react'
import { cn } from '@/lib/utils'

export interface GroupNodeSelectorValue {
  preferredNodes: string[]
  excludeNodes: string[]
}

interface GroupNodeSelectorProps {
  value: GroupNodeSelectorValue
  onChange: (value: GroupNodeSelectorValue) => void
}

export function GroupNodeSelector({ value, onChange }: GroupNodeSelectorProps) {
  const baseId = useId()
  const [queries, setQueries] = useState<{ preferredNodes: string; excludeNodes: string }>({
    preferredNodes: '',
    excludeNodes: '',
  })

  const { data: nodes = [] } = useQuery<Node[]>({
    queryKey: ['nodes'],
    queryFn: async () => {
      const response = await api.get<ApiResponse<Node[]>>('/api/nodes')
      return response.data.data || []
    },
  })

  const toggleNode = (field: 'preferredNodes' | 'excludeNodes', nodeId: string) => {
    const current = value[field]
    const next = current.includes(nodeId)
      ? current.filter((id) => id !== nodeId)
      : [...current, nodeId]
    onChange({ ...value, [field]: next })
  }

  const renderSelector = (
    field: 'preferredNodes' | 'excludeNodes',
    label: string,
    description: string,
  ) => {
    const descId = `${baseId}-${field}-desc`
    const query = queries[field].trim().toLowerCase()
    const filteredNodes = query
      ? nodes.filter((node) => node.name.toLowerCase().includes(query))
      : nodes

    return (
      <div className="space-y-1.5">
        <div className="space-y-0.5">
          <p className="text-[0.8125rem] font-medium leading-5 text-[var(--ae-text-primary)]">
            {label}
          </p>
          <p id={descId} className="text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
            {description}
          </p>
        </div>

        <PopoverPrimitive.Root>
          <PopoverPrimitive.Trigger asChild>
            <ActionButton
              type="button"
              variant="secondary"
              aria-describedby={descId}
              className="w-full justify-between"
              trailingIcon={
                <ChevronsUpDown
                  size={14}
                  strokeWidth={1.5}
                  className="text-[var(--ae-text-muted)]"
                />
              }
            >
              <span
                className={cn(
                  'truncate',
                  value[field].length === 0 ? 'text-[var(--ae-text-muted)]' : undefined,
                )}
              >
                {value[field].length > 0
                  ? `${value[field].length} node${value[field].length === 1 ? '' : 's'} selected`
                  : 'Select nodes'}
              </span>
            </ActionButton>
          </PopoverPrimitive.Trigger>
          <PopoverPrimitive.Portal>
            <PopoverPrimitive.Content
              align="start"
              sideOffset={6}
              className="z-50 w-[300px] overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] text-[var(--ae-text-primary)] shadow-lg outline-none"
            >
              <div className="border-b border-[var(--ae-border-subtle)] p-2">
                <Field
                  value={queries[field]}
                  onChange={(e) => setQueries((prev) => ({ ...prev, [field]: e.target.value }))}
                  placeholder="Filter nodes"
                  aria-label={`Filter ${label.toLowerCase()}`}
                  leadingAdornment={<Search size={14} strokeWidth={1.5} aria-hidden="true" />}
                />
              </div>
              <div className="max-h-56 overflow-y-auto p-1">
                {filteredNodes.length === 0 ? (
                  <p className="px-2 py-4 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
                    No matching nodes
                  </p>
                ) : (
                  filteredNodes.map((node) => {
                    const selected = value[field].includes(node.id)
                    return (
                      <button
                        key={node.id}
                        type="button"
                        onClick={() => toggleNode(field, node.id)}
                        className="flex w-full items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-left text-[0.8125rem] text-[var(--ae-text-primary)] transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-elevated)]"
                      >
                        <Check
                          size={14}
                          strokeWidth={1.5}
                          aria-hidden="true"
                          className={cn(
                            'shrink-0 text-[var(--ae-accent)]',
                            selected ? 'opacity-100' : 'opacity-0',
                          )}
                        />
                        <span className="truncate">{node.name}</span>
                      </button>
                    )
                  })
                )}
              </div>
            </PopoverPrimitive.Content>
          </PopoverPrimitive.Portal>
        </PopoverPrimitive.Root>

        {value[field].length > 0 ? (
          <div className="flex flex-wrap gap-1.5 pt-1">
            {value[field].map((nodeId) => {
              const node = nodes.find((entry) => entry.id === nodeId)
              const labelText = node?.name || nodeId
              return (
                <Tag key={nodeId} tone="neutral" className="gap-1.5">
                  {labelText}
                  <button
                    type="button"
                    onClick={() => toggleNode(field, nodeId)}
                    aria-label={`Remove ${labelText}`}
                    className="inline-flex h-4 w-4 items-center justify-center rounded-[var(--ae-radius-xs)] text-[var(--ae-text-muted)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-status-fault)]"
                  >
                    <X size={12} strokeWidth={1.5} aria-hidden="true" />
                  </button>
                </Tag>
              )
            })}
          </div>
        ) : null}
      </div>
    )
  }

  return (
    <div className="mt-2 space-y-4">
      <Divider />
      <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">Node targeting</p>
      {renderSelector(
        'preferredNodes',
        'Preferred nodes',
        'Scale-up prefers these nodes when capacity is available',
      )}
      {renderSelector(
        'excludeNodes',
        'Excluded nodes',
        'Never provision group servers on these nodes',
      )}
    </div>
  )
}
