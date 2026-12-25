'use client'

import { useEffect, useMemo, useState } from 'react'
import { ChevronsDownUp, ChevronsUpDown, Search } from 'lucide-react'
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from '@/components/ui/accordion'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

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
  const totalPermissions = categories.reduce((total, category) => total + category.permissions.length, 0)
  const filteredCategories = useMemo(
    () =>
      categories
        .map((category) => {
          if (!normalizedSearchQuery) {
            return category
          }

          const categoryMatches = [category.name, category.description, category.slug]
            .some((value) => value.toLowerCase().includes(normalizedSearchQuery))

          const permissions = categoryMatches
            ? category.permissions
            : category.permissions.filter((permission) =>
                [permission.key, permission.label, permission.description]
                  .some((value) => value.toLowerCase().includes(normalizedSearchQuery))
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
    0
  )

  useEffect(() => {
    if (!normalizedSearchQuery) {
      return
    }

    setExpandedCategories(filteredCategories.map((category) => category.slug))
  }, [filteredCategories, normalizedSearchQuery])

  const setAllPermissions = () => {
    onChange(categories.flatMap((category) => category.permissions.map((permission) => permission.key)))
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

  const togglePermission = (permissionKey: string, checked: boolean) => {
    if (checked) {
      onChange(Array.from(new Set([...selectedPermissions, permissionKey])))
      return
    }

    onChange(selectedPermissions.filter((permission) => permission !== permissionKey))
  }

  if (categories.length === 0) {
    return (
      <div className="rounded-lg border border-dashed p-4 text-sm text-muted-foreground">
        No grantable permissions are available for this API key.
      </div>
    )
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
        <div className="relative flex-1">
          <Search className="pointer-events-none absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
          <Input
            value={searchQuery}
            onChange={(event) => setSearchQuery(event.target.value)}
            placeholder="Search permissions or categories..."
            className="pl-8"
            disabled={disabled && categories.length === 0}
          />
        </div>
        <div className="flex items-center gap-2">
          <Button type="button" variant="outline" size="sm" onClick={expandAllCategories} disabled={filteredCategories.length === 0}>
            <ChevronsUpDown className="mr-2 h-4 w-4" />
            Expand all
          </Button>
          <Button type="button" variant="ghost" size="sm" onClick={collapseAllCategories} disabled={expandedCategories.length === 0}>
            <ChevronsDownUp className="mr-2 h-4 w-4" />
            Collapse all
          </Button>
        </div>
      </div>

      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <span>{selectedPermissions.length} selected</span>
          <Badge variant="outline">{totalPermissions} available</Badge>
          {normalizedSearchQuery ? <Badge variant="secondary">{visiblePermissions} matching</Badge> : null}
        </div>
        <div className="flex items-center gap-2">
          <Button type="button" variant="outline" size="sm" onClick={setAllPermissions} disabled={disabled}>
            Select all
          </Button>
          <Button type="button" variant="ghost" size="sm" onClick={clearPermissions} disabled={disabled}>
            Clear
          </Button>
        </div>
      </div>

      {filteredCategories.length === 0 ? (
        <div className="rounded-lg border border-dashed p-4 text-sm text-muted-foreground">
          No permissions match your search.
        </div>
      ) : (
      <Accordion
        type="multiple"
        className="w-full"
        value={expandedCategories}
        onValueChange={(value) => setExpandedCategories(value as string[])}
      >
        {filteredCategories.map((category) => (
          <AccordionItem key={category.slug} value={category.slug}>
            <AccordionTrigger>
              <div className="text-left">
                <div className="font-medium">{category.name}</div>
                <div className="text-xs text-muted-foreground">
                  {category.description} • {category.permissions.length} permission{category.permissions.length === 1 ? '' : 's'}
                </div>
              </div>
            </AccordionTrigger>
            <AccordionContent>
              <div className="space-y-3">
                {category.permissions.map((permission) => {
                  const checked = selectedPermissions.includes(permission.key)

                  return (
                    <div key={permission.key} className="flex items-start gap-3 rounded-md border p-3">
                      <Checkbox
                        id={permission.key}
                        checked={checked}
                        disabled={disabled}
                        onCheckedChange={(value) => togglePermission(permission.key, value === true)}
                      />
                      <div className="space-y-1">
                        <Label htmlFor={permission.key} className="cursor-pointer font-medium">
                          {permission.label}
                        </Label>
                        <p className="text-xs text-muted-foreground">{permission.description}</p>
                        <code className="text-xs text-muted-foreground">{permission.key}</code>
                      </div>
                    </div>
                  )
                })}
              </div>
            </AccordionContent>
          </AccordionItem>
        ))}
      </Accordion>
      )}
    </div>
  )
}