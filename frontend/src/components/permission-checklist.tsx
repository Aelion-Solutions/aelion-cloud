'use client'

import { useEffect, useMemo, useState } from 'react'
import { ChevronDown, ChevronsDownUp, ChevronsUpDown, Search } from 'lucide-react'
import { cn } from '@/lib/utils'
import { ActionButton, CheckboxControl, EmptyView, Field, Tag } from '@/ui'

export interface PermissionCategory {
  slug: string
  name: string
  description: string
  icon: string
  sortOrder: number
  permissions: {
    key: string
    label: string
    description: string
  }[]
}

interface PermissionChecklistProps {
  categories: PermissionCategory[]
  selectedPermissions: string[]
  onChange: (permissions: string[]) => void
  disabled?: boolean
}

export function PermissionChecklist({
  categories,
  selectedPermissions,
  onChange,
  disabled = false,
}: PermissionChecklistProps) {
  const [searchQuery, setSearchQuery] = useState('')
  const [expandedCategories, setExpandedCategories] = useState<string[]>([])

  const normalizedSearchQuery = searchQuery.trim().toLowerCase()
  const totalPermissions = categories.reduce(
    (total, category) => total + category.permissions.length,
    0,
  )
  const filteredCategories = useMemo(
    () =>
      categories
        .map((category) => {
          if (!normalizedSearchQuery) {
            return category
          }

          const categoryMatches = [category.name, category.description, category.slug].some(
            (value) => value.toLowerCase().includes(normalizedSearchQuery),
          )

          const permissions = categoryMatches
            ? category.permissions
            : category.permissions.filter((permission) =>
                [permission.key, permission.label, permission.description].some((value) =>
                  value.toLowerCase().includes(normalizedSearchQuery),
                ),
              )

          return {
            ...category,
            permissions,
          }
        })
        .filter((category) => category.permissions.length > 0),
    [categories, normalizedSearchQuery],
  )

  const visiblePermissions = filteredCategories.reduce(
    (total, category) => total + category.permissions.length,
    0,
  )

  useEffect(() => {
    if (!normalizedSearchQuery) {
      return
    }

    setExpandedCategories(filteredCategories.map((category) => category.slug))
  }, [filteredCategories, normalizedSearchQuery])

  const setAllPermissions = () => {
    onChange(
      categories.flatMap((category) => category.permissions.map((permission) => permission.key)),
    )
  }

  const clearPermissions = () => {
    onChange([])
  }

  const expandAllCategories = () => {
    setExpandedCategories(filteredCategories.map((category) => category.slug))
  }

  const collapseAllCategories = () => {
    setExpandedCategories([])
  }

  const toggleCategoryOpen = (slug: string) => {
    setExpandedCategories((prev) =>
      prev.includes(slug) ? prev.filter((item) => item !== slug) : [...prev, slug],
    )
  }

  const togglePermission = (permissionKey: string, checked: boolean) => {
    if (checked) {
      onChange(Array.from(new Set([...selectedPermissions, permissionKey])))
      return
    }

    onChange(selectedPermissions.filter((permission) => permission !== permissionKey))
  }

  if (categories.length === 0) {
    return (
      <EmptyView
        title="No permissions available"
        description="No grantable permissions are configured for this API key"
        className="py-6"
      />
    )
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
        <Field
          wrapperClassName="flex-1"
          leadingAdornment={<Search size={15} strokeWidth={1.5} aria-hidden="true" />}
          value={searchQuery}
          onChange={(event) => setSearchQuery(event.target.value)}
          placeholder="Search permissions or categories"
          disabled={disabled && categories.length === 0}
        />
        <div className="flex items-center gap-2">
          <ActionButton
            type="button"
            variant="outline"
            size="sm"
            leadingIcon={<ChevronsUpDown size={14} strokeWidth={1.5} />}
            onClick={expandAllCategories}
            disabled={filteredCategories.length === 0}
          >
            Expand all
          </ActionButton>
          <ActionButton
            type="button"
            variant="ghost"
            size="sm"
            leadingIcon={<ChevronsDownUp size={14} strokeWidth={1.5} />}
            onClick={collapseAllCategories}
            disabled={expandedCategories.length === 0}
          >
            Collapse all
          </ActionButton>
        </div>
      </div>

      <div className="flex items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2 text-[0.8125rem] text-[var(--ae-text-secondary)]">
          <span className="tabular-nums">{selectedPermissions.length} selected</span>
          <Tag tone="neutral">{totalPermissions} available</Tag>
          {normalizedSearchQuery ? <Tag tone="mono">{visiblePermissions} matching</Tag> : null}
        </div>
        <div className="flex items-center gap-2">
          <ActionButton
            type="button"
            variant="outline"
            size="sm"
            onClick={setAllPermissions}
            disabled={disabled}
          >
            Select all
          </ActionButton>
          <ActionButton
            type="button"
            variant="ghost"
            size="sm"
            onClick={clearPermissions}
            disabled={disabled}
          >
            Clear
          </ActionButton>
        </div>
      </div>

      {filteredCategories.length === 0 ? (
        <EmptyView title="No permissions match your search" className="py-6" />
      ) : (
        <div className="divide-y divide-[var(--ae-border-subtle)] rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
          {filteredCategories.map((category) => {
            const isOpen = expandedCategories.includes(category.slug)
            const panelId = `perm-cat-panel-${category.slug}`

            return (
              <div key={category.slug}>
                <button
                  type="button"
                  aria-expanded={isOpen}
                  aria-controls={panelId}
                  onClick={() => toggleCategoryOpen(category.slug)}
                  className={cn(
                    'ae-hit-target flex w-full items-center justify-between gap-3 px-4 py-3 text-left',
                    'transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                    'hover:bg-[var(--ae-bg-hover)]',
                  )}
                >
                  <div className="min-w-0">
                    <div className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                      {category.name}
                    </div>
                    <div className="text-[0.75rem] text-[var(--ae-text-muted)]">
                      {category.description} · {category.permissions.length} permission
                      {category.permissions.length === 1 ? '' : 's'}
                    </div>
                  </div>
                  <ChevronDown
                    size={16}
                    strokeWidth={1.5}
                    aria-hidden="true"
                    className={cn(
                      'shrink-0 text-[var(--ae-text-muted)] transition-[transform] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                      isOpen ? 'rotate-180' : undefined,
                    )}
                  />
                </button>

                {isOpen ? (
                  <div
                    id={panelId}
                    className="space-y-2 border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 px-4 py-3"
                  >
                    {category.permissions.map((permission) => {
                      const checked = selectedPermissions.includes(permission.key)

                      return (
                        <div
                          key={permission.key}
                          className="flex items-start gap-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-3"
                        >
                          <div className="pt-0.5">
                            <CheckboxControl
                              id={permission.key}
                              checked={checked}
                              disabled={disabled}
                              onCheckedChange={(value) => togglePermission(permission.key, value === true)}
                            />
                          </div>
                          <div className="min-w-0 space-y-1">
                            <label
                              htmlFor={permission.key}
                              className="cursor-pointer text-[0.875rem] font-medium text-[var(--ae-text-primary)]"
                            >
                              {permission.label}
                            </label>
                            <p className="text-[0.75rem] text-[var(--ae-text-secondary)]">
                              {permission.description}
                            </p>
                            <code className="block font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                              {permission.key}
                            </code>
                          </div>
                        </div>
                      )
                    })}
                  </div>
                ) : null}
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
