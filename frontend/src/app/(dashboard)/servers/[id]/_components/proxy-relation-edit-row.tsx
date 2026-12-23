'use client'

import { useState } from 'react'
import Link from 'next/link'
import { useMutation } from '@tanstack/react-query'
import type { ApiResponse } from '@aelion/shared'
import { PROXY_RELATION_ROLE_OPTIONS_STRINGS } from '@aelion/shared'
import { formatServerStatusLabel } from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { TableCell, TableRow } from '@/components/ui/table'
import { Save, Unlink } from 'lucide-react'
import { toast } from 'sonner'
import type { ProxyRole, ProxySyncResult, ServerRelationRow } from './proxy-tab-types'
import { statusBadgeVariant } from './proxy-tab-helpers'

interface RelationEditRowProps {
  row: ServerRelationRow
  proxyId: string
  onSaved: (result?: ProxySyncResult) => void
  onDetach: () => void
  detachPending: boolean
}

export function RelationEditRow({
  row,
  proxyId,
  onSaved,
  onDetach,
  detachPending,
}: RelationEditRowProps) {
  const [role, setRole] = useState<ProxyRole>(row.role)
  const [configName, setConfigName] = useState(row.configName ?? '')

  const dirty =
    role !== row.role || (configName.trim() || null) !== (row.configName ?? null)

  const saveMutation = useMutation({
    mutationFn: async () => {
      const response = await api.patch<ApiResponse<ProxySyncResult>>(
        `/api/servers/${proxyId}/proxy-children/${row.childId}`,
        {
          role,
          configName: configName.trim() || null,
        },
      )
      return response.data.data
    },
    onSuccess: (data) => {
      onSaved(data)
    },
    onError: (error) => {
      toast.error(getApiErrorMessage(error, 'Failed to update backend'))
    },
  })

  return (
    <TableRow>
      <TableCell>
        <Link
          href={`/servers/${row.childId}`}
          className="font-medium text-primary hover:underline"
        >
          {row.childName}
        </Link>
      </TableCell>
      <TableCell>
        <Input
          value={configName}
          placeholder={row.childName}
          className="h-8 font-mono text-xs min-w-[8rem] w-40"
          onChange={(e) => setConfigName(e.target.value)}
        />
      </TableCell>
      <TableCell>
        <Select value={role} onValueChange={(v) => setRole(v as ProxyRole)}>
          <SelectTrigger className="h-8 w-[110px]">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {PROXY_RELATION_ROLE_OPTIONS_STRINGS.map((option) => (
              <SelectItem key={option} value={option}>
                {option}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </TableCell>
      <TableCell className="font-mono text-xs">{row.address}</TableCell>
      <TableCell>
        <Badge variant={statusBadgeVariant(row.childStatus)}>
          {formatServerStatusLabel(row.childStatus)}
        </Badge>
      </TableCell>
      <TableCell className="text-right space-x-1">
        <Button
          variant="ghost"
          size="sm"
          className="h-7"
          disabled={!dirty || saveMutation.isPending}
          onClick={() => saveMutation.mutate()}
        >
          <Save className="h-3.5 w-3.5 mr-1" />
          Save
        </Button>
        <Button
          variant="ghost"
          size="sm"
          className="h-7"
          disabled={detachPending}
          onClick={onDetach}
        >
          <Unlink className="h-3.5 w-3.5 mr-1" />
          Detach
        </Button>
      </TableCell>
    </TableRow>
  )
}
