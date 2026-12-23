'use client'

import { useQuery } from '@tanstack/react-query'
import type { ApiResponse, Node } from '@aelion/shared'
import { api } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Badge } from '@/components/ui/badge'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Check, X } from 'lucide-react'

export interface GroupNodeSelectorValue {
  preferredNodes: string[]
  excludeNodes: string[]
}

interface GroupNodeSelectorProps {
  value: GroupNodeSelectorValue
  onChange: (value: GroupNodeSelectorValue) => void
}

export function GroupNodeSelector({ value, onChange }: GroupNodeSelectorProps) {
  const { data: nodes } = useQuery<Node[]>({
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
  ) => (
    <div className="grid gap-2">
      <Label>{label}</Label>
      <p className="text-xs text-muted-foreground">{description}</p>
      <Popover>
        <PopoverTrigger asChild>
          <Button type="button" variant="outline" className="justify-start">
            {value[field].length > 0
              ? `${value[field].length} node(s) selected`
              : 'Select nodes...'}
          </Button>
        </PopoverTrigger>
        <PopoverContent className="w-[300px] p-0" align="start">
          <Command>
            <CommandInput placeholder="Search nodes..." />
            <CommandList>
              <CommandEmpty>No nodes found.</CommandEmpty>
              <CommandGroup>
                {nodes?.map((node) => (
                  <CommandItem
                    key={node.id}
                    onSelect={() => toggleNode(field, node.id)}
                  >
                    <Check
                      className={`mr-2 h-4 w-4 ${value[field].includes(node.id) ? 'opacity-100' : 'opacity-0'}`}
                    />
                    {node.name}
                  </CommandItem>
                ))}
              </CommandGroup>
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
      {value[field].length > 0 && (
        <div className="flex flex-wrap gap-1">
          {value[field].map((nodeId) => {
            const node = nodes?.find((entry) => entry.id === nodeId)
            return (
              <Badge key={nodeId} variant="secondary" className="gap-1">
                {node?.name || nodeId}
                <button
                  type="button"
                  onClick={() => toggleNode(field, nodeId)}
                  className="ml-1 hover:text-destructive"
                >
                  <X className="h-3 w-3" />
                </button>
              </Badge>
            )
          })}
        </div>
      )}
    </div>
  )

  return (
    <div className="space-y-4 border-t pt-4 mt-2">
      <Label className="text-sm font-medium">Node Targeting</Label>
      {renderSelector(
        'preferredNodes',
        'Preferred Nodes',
        'Scale-up will prefer these nodes when they have capacity.',
      )}
      {renderSelector(
        'excludeNodes',
        'Excluded Nodes',
        'Never provision group servers on these nodes.',
      )}
    </div>
  )
}
