'use client'

import { useState, useMemo } from 'react'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from '@/components/ui/tabs'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  TEMPLATE_VARIABLES,
  VARIABLE_CATEGORIES,
  getVariablesByCategory,
  findVariablesInContent,
  type TemplateVariable,
} from '@/lib/template-variables'
import { Variable, Server, Network, Settings, Search, Copy, Check } from 'lucide-react'
import { cn } from '@/lib/utils'

interface TemplateVariablesPanelProps {
  content: string
  onInsert: (placeholder: string) => void
}

const categoryIcons: Record<string, typeof Server> = {
  server: Server,
  network: Network,
  system: Settings,
}

export function TemplateVariablesPanel({ content, onInsert }: TemplateVariablesPanelProps) {
  const [isOpen, setIsOpen] = useState(false)
  const [search, setSearch] = useState('')
  const [copiedVar, setCopiedVar] = useState<string | null>(null)

  const usedVariables = useMemo(() => findVariablesInContent(content), [content])

  const filteredVariables = useMemo(() => {
    if (!search) return TEMPLATE_VARIABLES
    const q = search.toLowerCase()
    return TEMPLATE_VARIABLES.filter(
      v => v.name.toLowerCase().includes(q) || v.description.toLowerCase().includes(q)
    )
  }, [search])

  const handleCopy = async (placeholder: string, name: string) => {
    await navigator.clipboard.writeText(placeholder)
    setCopiedVar(name)
    setTimeout(() => setCopiedVar(null), 1500)
  }

  const handleInsert = (placeholder: string) => {
    onInsert(placeholder)
    setIsOpen(false)
  }

  const VariableItem = ({ variable }: { variable: TemplateVariable }) => {
    const isUsed = usedVariables.includes(variable.name)
    const Icon = categoryIcons[variable.category] || Variable

    return (
      <div
        className={cn(
          'group flex items-start gap-3 p-2 rounded-lg hover:bg-accent/50 transition-colors',
          isUsed && 'bg-primary/5'
        )}
      >
        <button
          type="button"
          className="flex flex-1 items-start gap-3 min-w-0 text-left cursor-pointer bg-transparent border-0 p-0"
          onClick={() => handleInsert(variable.placeholder)}
        >
          <div className="mt-0.5">
            <Icon className="h-4 w-4 text-muted-foreground" />
          </div>
          <div className="flex-1 min-w-0">
            <div className="flex items-center gap-2">
              <code className="text-xs font-mono bg-muted px-1.5 py-0.5 rounded">
                {variable.placeholder}
              </code>
              {isUsed && (
                <Badge variant="secondary" className="text-[10px] px-1.5 py-0">
                  In use
                </Badge>
              )}
            </div>
            <p className="text-xs text-muted-foreground mt-1 line-clamp-1">
              {variable.description}
            </p>
            <p className="text-[10px] text-muted-foreground/70 mt-0.5">
              Example: <span className="font-mono">{variable.example}</span>
            </p>
          </div>
        </button>
        <div className="flex items-center gap-1 opacity-0 group-hover:opacity-100 transition-opacity">
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                className="h-6 w-6"
                onClick={(e) => {
                  e.stopPropagation()
                  void handleCopy(variable.placeholder, variable.name)
                }}
              >
                {copiedVar === variable.name ? (
                  <Check className="h-3 w-3 text-success" />
                ) : (
                  <Copy className="h-3 w-3" />
                )}
              </Button>
            </TooltipTrigger>
            <TooltipContent side="left">Copy to clipboard</TooltipContent>
          </Tooltip>
        </div>
      </div>
    )
  }

  return (
    <Popover open={isOpen} onOpenChange={setIsOpen}>
      <PopoverTrigger asChild>
        <Button variant="outline" size="sm" className="h-8 gap-2">
          <Variable className="h-3.5 w-3.5" />
          Variables
          {usedVariables.length > 0 && (
            <Badge variant="secondary" className="text-[10px] px-1.5 py-0 ml-1">
              {usedVariables.length}
            </Badge>
          )}
        </Button>
      </PopoverTrigger>
      <PopoverContent
        className="w-[380px] p-0"
        align="end"
        side="bottom"
        sideOffset={8}
      >
        <div className="p-3 border-b space-y-2">
          <div className="flex items-center justify-between">
            <h4 className="font-medium text-sm">Template Variables</h4>
            <span className="text-xs text-muted-foreground">
              Click to insert
            </span>
          </div>
          <div className="relative">
            <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted-foreground" />
            <Input
              placeholder="Search variables..."
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              className="pl-8 h-8 text-sm"
            />
          </div>
        </div>

        {search ? (
          <ScrollArea className="h-[280px]">
            <div className="p-2 space-y-1">
              {filteredVariables.length === 0 ? (
                <div className="text-center py-8 text-sm text-muted-foreground">
                  No variables found
                </div>
              ) : (
                filteredVariables.map((variable) => (
                  <VariableItem key={variable.name} variable={variable} />
                ))
              )}
            </div>
          </ScrollArea>
        ) : (
          <Tabs defaultValue="server" className="w-full">
            <TabsList className="w-full grid grid-cols-3 h-9 rounded-none border-b bg-transparent p-0">
              {VARIABLE_CATEGORIES.map((cat) => {
                const Icon = categoryIcons[cat.id] || Variable
                const count = getVariablesByCategory(cat.id as TemplateVariable['category']).length
                return (
                  <TabsTrigger
                    key={cat.id}
                    value={cat.id}
                    className="rounded-none border-b-2 border-transparent data-[state=active]:border-primary data-[state=active]:bg-transparent text-xs gap-1"
                  >
                    <Icon className="h-3 w-3" />
                    {cat.label}
                    <span className="text-muted-foreground">({count})</span>
                  </TabsTrigger>
                )
              })}
            </TabsList>
            {VARIABLE_CATEGORIES.map((cat) => (
              <TabsContent key={cat.id} value={cat.id} className="m-0">
                <ScrollArea className="h-60">
                  <div className="p-2 space-y-1">
                    {getVariablesByCategory(cat.id as TemplateVariable['category']).map((variable) => (
                      <VariableItem key={variable.name} variable={variable} />
                    ))}
                    {getVariablesByCategory(cat.id as TemplateVariable['category']).length === 0 && (
                      <div className="text-center py-6 text-sm text-muted-foreground">
                        No variables in this category
                      </div>
                    )}
                  </div>
                </ScrollArea>
              </TabsContent>
            ))}
          </Tabs>
        )}

        {usedVariables.length > 0 && (
          <div className="p-2 border-t">
            <p className="text-xs text-muted-foreground mb-2">Variables in this file:</p>
            <div className="flex flex-wrap gap-1">
              {usedVariables.map((name) => (
                <Badge key={name} variant="secondary" className="text-[10px] font-mono">
                  {`{{${name}}}`}
                </Badge>
              ))}
            </div>
          </div>
        )}
      </PopoverContent>
    </Popover>
  )
}
