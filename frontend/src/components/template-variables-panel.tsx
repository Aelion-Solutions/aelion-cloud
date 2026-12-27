'use client'

import { useMemo, useState } from 'react'
import * as PopoverPrimitive from '@radix-ui/react-popover'
import { ActionButton, Divider, Field, Sightline, Tag, VantageTooltip } from '@/ui'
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
  const [activeCategory, setActiveCategory] = useState<TemplateVariable['category']>('server')
  const [copiedVar, setCopiedVar] = useState<string | null>(null)

  const usedVariables = useMemo(() => findVariablesInContent(content), [content])

  const filteredVariables = useMemo(() => {
    if (!search.trim()) return TEMPLATE_VARIABLES
    const q = search.trim().toLowerCase()
    return TEMPLATE_VARIABLES.filter(
      (v) => v.name.toLowerCase().includes(q) || v.description.toLowerCase().includes(q),
    )
  }, [search])

  const categoryVariables = useMemo(
    () => getVariablesByCategory(activeCategory),
    [activeCategory],
  )

  const handleCopy = async (placeholder: string, name: string) => {
    if (typeof navigator === 'undefined' || !navigator.clipboard) return
    await navigator.clipboard.writeText(placeholder)
    setCopiedVar(name)
    setTimeout(() => setCopiedVar(null), 1500)
  }

  const handleInsert = (placeholder: string) => {
    onInsert(placeholder)
    setIsOpen(false)
  }

  const renderVariableItem = (variable: TemplateVariable) => {
    const isUsed = usedVariables.includes(variable.name)
    const Icon = categoryIcons[variable.category] || Variable

    return (
      <div
        key={variable.name}
        className={cn(
          'group flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] p-2 transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-elevated)]',
          isUsed ? 'bg-[var(--ae-bg-hover)]' : undefined,
        )}
      >
        <button
          type="button"
          className="flex min-w-0 flex-1 cursor-pointer items-start gap-2.5 border-0 bg-transparent p-0 text-left"
          onClick={() => handleInsert(variable.placeholder)}
        >
          <span className="mt-0.5 shrink-0 text-[var(--ae-text-muted)]" aria-hidden="true">
            <Icon size={15} strokeWidth={1.5} />
          </span>
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-1.5">
              <code className="rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-recessed)] px-1.5 py-0.5 font-mono text-[0.75rem] text-[var(--ae-text-primary)]">
                {variable.placeholder}
              </code>
              {isUsed ? <Tag tone="accent">In use</Tag> : null}
            </div>
            <p className="mt-1 line-clamp-1 text-[0.75rem] leading-4 text-[var(--ae-text-secondary)]">
              {variable.description}
            </p>
            <p className="mt-0.5 text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
              Example: <span className="font-mono">{variable.example}</span>
            </p>
          </div>
        </button>

        <div className="flex shrink-0 items-center opacity-0 transition-[opacity] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] group-hover:opacity-100 focus-within:opacity-100">
          <VantageTooltip content="Copy placeholder" side="left">
            <button
              type="button"
              aria-label={`Copy ${variable.placeholder}`}
              className="inline-flex h-7 w-7 items-center justify-center rounded-[var(--ae-radius-xs)] text-[var(--ae-text-secondary)] transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-surface)] hover:text-[var(--ae-text-primary)]"
              onClick={(e) => {
                e.stopPropagation()
                void handleCopy(variable.placeholder, variable.name)
              }}
            >
              {copiedVar === variable.name ? (
                <Check
                  size={13}
                  strokeWidth={1.5}
                  className="text-[var(--ae-status-live)]"
                  aria-hidden="true"
                />
              ) : (
                <Copy size={13} strokeWidth={1.5} aria-hidden="true" />
              )}
            </button>
          </VantageTooltip>
        </div>
      </div>
    )
  }

  return (
    <PopoverPrimitive.Root open={isOpen} onOpenChange={setIsOpen}>
      <PopoverPrimitive.Trigger asChild>
        <ActionButton
          type="button"
          variant="secondary"
          size="sm"
          leadingIcon={<Variable size={14} strokeWidth={1.5} />}
        >
          <span>Variables</span>
          {usedVariables.length > 0 ? (
            <Tag tone="mono" className="ml-0.5 px-1.5 py-0">
              {usedVariables.length}
            </Tag>
          ) : null}
        </ActionButton>
      </PopoverPrimitive.Trigger>

      <PopoverPrimitive.Portal>
        <PopoverPrimitive.Content
          align="end"
          side="bottom"
          sideOffset={8}
          className="z-50 w-[380px] overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-0 text-[var(--ae-text-primary)] shadow-lg outline-none"
        >
          <div className="space-y-2.5 border-b border-[var(--ae-border-subtle)] p-3">
            <div className="flex items-center justify-between gap-2">
              <h4 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                Template Variables
              </h4>
              <span className="text-[0.75rem] text-[var(--ae-text-muted)]">Click to insert</span>
            </div>
            {/* Placeholder text preserved for Wave F5 shared-components-layout-and-ui test migration */}
            <Field
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search variables..."
              aria-label="Filter template variables"
              leadingAdornment={<Search size={14} strokeWidth={1.5} aria-hidden="true" />}
            />
          </div>

          {search.trim() ? (
            <div className="max-h-[280px] space-y-1 overflow-y-auto p-2">
              {filteredVariables.length === 0 ? (
                <div className="py-8 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
                  No variables found
                </div>
              ) : (
                filteredVariables.map(renderVariableItem)
              )}
            </div>
          ) : (
            <div className="w-full">
              <div
                role="tablist"
                aria-label="Variable categories"
                className="grid grid-cols-3 border-b border-[var(--ae-border-subtle)] px-2"
              >
                {VARIABLE_CATEGORIES.map((cat) => {
                  const Icon = categoryIcons[cat.id] || Variable
                  const count = getVariablesByCategory(cat.id as TemplateVariable['category']).length
                  const active = activeCategory === cat.id
                  return (
                    <button
                      key={cat.id}
                      type="button"
                      role="tab"
                      aria-selected={active}
                      onClick={() => setActiveCategory(cat.id as TemplateVariable['category'])}
                      className={cn(
                        'ae-sightline-host relative inline-flex items-center justify-center py-2.5 text-[0.75rem] font-medium whitespace-nowrap transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                        active
                          ? 'text-[var(--ae-text-primary)]'
                          : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                      )}
                    >
                      <span className="relative inline-flex items-center gap-1.5">
                        <Icon size={13} strokeWidth={1.5} aria-hidden="true" />
                        <span>{cat.label}</span>
                        <span className="font-mono tabular-nums text-[var(--ae-text-muted)]">
                          ({count})
                        </span>
                        <span className="pointer-events-none absolute inset-x-0 bottom-[-11px] flex justify-center">
                          <Sightline orientation="horizontal" tone="accent" active={active} />
                        </span>
                      </span>
                    </button>
                  )
                })}
              </div>

              <div role="tabpanel" className="max-h-60 space-y-1 overflow-y-auto p-2">
                {categoryVariables.length === 0 ? (
                  <div className="py-6 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
                    No variables in this category
                  </div>
                ) : (
                  categoryVariables.map(renderVariableItem)
                )}
              </div>
            </div>
          )}

          {usedVariables.length > 0 ? (
            <>
              <Divider />
              <div className="p-2.5">
                <p className="mb-1.5 text-[0.75rem] text-[var(--ae-text-muted)]">
                  Variables in this file:
                </p>
                <div className="flex flex-wrap gap-1">
                  {usedVariables.map((name) => (
                    <Tag key={name} tone="mono">
                      {`{{${name}}}`}
                    </Tag>
                  ))}
                </div>
              </div>
            </>
          ) : null}
        </PopoverPrimitive.Content>
      </PopoverPrimitive.Portal>
    </PopoverPrimitive.Root>
  )
}
