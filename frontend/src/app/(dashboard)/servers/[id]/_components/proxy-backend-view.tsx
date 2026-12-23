'use client'

import { useState } from 'react'
import Link from 'next/link'
import { useMutation } from '@tanstack/react-query'
import type { ApiResponse } from '@aelion/shared'
import {
  PROXY_RELATION_ROLE_OPTIONS_STRINGS,
  proxyRelationRoleToJSON,
  ProxyRelationRole,
} from '@aelion/shared'
import { api, getApiErrorMessage } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Link2, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import { TabBody, TabEmpty, TabFooter, TabNotice, TabShell, TabToolbar } from './tab-shell'
import { RelationEditRow } from './proxy-relation-edit-row'
import { isRunningOrStarting } from './proxy-tab-helpers'
import type { ProxyChildrenPayload, ProxyRole, ProxySyncResult, ServerListItem } from './proxy-tab-types'

const DEFAULT_PROXY_ROLE = proxyRelationRoleToJSON(ProxyRelationRole.BACKEND) as ProxyRole

interface ProxyBackendViewProps {
  serverId: string
  backends: ProxyChildrenPayload['children']
  liveApplyFailed?: boolean
  isLoading: boolean
  attachCandidates: ServerListItem[]
  runningEligible: number
  resyncPending: boolean
  attachPending: boolean
  detachPending: boolean
  onResync: () => void
  onAttach: (payload: { childId: string; role: ProxyRole; configName: string }) => void
  onDetach: (childId: string) => void
  onRelationSaved: (result?: ProxySyncResult) => void
}

export function ProxyBackendView({
  serverId,
  backends,
  liveApplyFailed = false,
  isLoading,
  attachCandidates,
  runningEligible,
  resyncPending,
  attachPending,
  detachPending,
  onResync,
  onAttach,
  onDetach,
  onRelationSaved,
}: ProxyBackendViewProps) {
  const [attachChildId, setAttachChildId] = useState('')
  const [attachRole, setAttachRole] = useState<ProxyRole>(DEFAULT_PROXY_ROLE)
  const [attachConfigName, setAttachConfigName] = useState('')
  const [resyncConfirmOpen, setResyncConfirmOpen] = useState(false)

  const handleAttach = () => {
    onAttach({ childId: attachChildId, role: attachRole, configName: attachConfigName })
    setAttachChildId('')
    setAttachConfigName('')
  }

  return (
    <TabShell>
      <TabToolbar>
        <div>
          <p className="text-sm font-medium">Backends</p>
          <p className="text-xs text-muted-foreground">
            {backends.length} registered · {runningEligible} running/starting
          </p>
        </div>
        <Button
          variant="destructive"
          size="sm"
          className="h-7"
          onClick={() => setResyncConfirmOpen(true)}
          disabled={resyncPending}
        >
          <RefreshCw className={`h-3.5 w-3.5 mr-1.5 ${resyncPending ? 'animate-spin' : ''}`} />
          Force resync
        </Button>
      </TabToolbar>

      <TabBody className="space-y-3 pt-3">
        {liveApplyFailed && (
          <TabNotice variant="warning">
            Live backend registry was not applied - Aelion Aero is missing or unreachable. Panel
            relations are saved, but players will not see backends until Aero loads and you Force
            resync.
          </TabNotice>
        )}

        <TabNotice>
          Attached backends are pushed to Aelion Aero in memory (including stopped). Only
          running/starting lobby/try roles auto-join. A backend belongs to one proxy. Force resync
          re-applies the live registry from panel relations.
        </TabNotice>

        {isLoading ? (
          <p className="py-6 text-center text-sm text-muted-foreground">Loading backends…</p>
        ) : backends.length === 0 ? (
          <TabEmpty
            title="No backends attached"
            description="Attach a standalone server below, or set proxyServerId on a scale group."
          />
        ) : (
          <div className="ae-panel overflow-hidden">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Server</TableHead>
                  <TableHead>Config name</TableHead>
                  <TableHead>Role</TableHead>
                  <TableHead>Address</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead className="text-right">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {backends.map((row) => (
                  <RelationEditRow
                    key={row.id}
                    row={row}
                    proxyId={serverId}
                    onSaved={onRelationSaved}
                    detachPending={detachPending}
                    onDetach={() => onDetach(row.childId)}
                  />
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </TabBody>

      <TabFooter className="items-end">
        <div className="flex flex-wrap items-end gap-2">
          <div className="space-y-1">
            <p className="text-xs text-muted-foreground">Attach server</p>
            <Select value={attachChildId || undefined} onValueChange={setAttachChildId}>
              <SelectTrigger className="h-8 w-56" disabled={attachCandidates.length === 0}>
                <SelectValue placeholder="Select a non-proxy server" />
              </SelectTrigger>
              <SelectContent>
                {attachCandidates.map((s) => (
                  <SelectItem key={s.id} value={s.id}>
                    {s.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="space-y-1">
            <p className="text-xs text-muted-foreground">Config name</p>
            <Input
              value={attachConfigName}
              placeholder="optional"
              className="h-8 w-36 font-mono text-xs"
              onChange={(e) => setAttachConfigName(e.target.value)}
            />
          </div>
          <div className="space-y-1">
            <p className="text-xs text-muted-foreground">Role</p>
            <Select value={attachRole} onValueChange={(v) => setAttachRole(v as ProxyRole)}>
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
          </div>
          <Button
            size="sm"
            className="h-8"
            onClick={handleAttach}
            disabled={!attachChildId || attachPending}
          >
            <Link2 className="h-3.5 w-3.5 mr-1.5" />
            Attach
          </Button>
        </div>
      </TabFooter>

      <AlertDialog open={resyncConfirmOpen} onOpenChange={setResyncConfirmOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Force-resync proxy registry?</AlertDialogTitle>
            <AlertDialogDescription>
              This re-applies all {backends.length} attached backend
              {backends.length === 1 ? '' : 's'} to the live in-memory registry via Aelion Aero (
              {runningEligible} currently running/starting for auto-join). If none are attached, the
              registry is cleared.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={resyncPending}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              disabled={resyncPending}
              onClick={(e) => {
                e.preventDefault()
                onResync()
                setResyncConfirmOpen(false)
              }}
            >
              {resyncPending ? 'Resyncing…' : 'Force resync'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </TabShell>
  )
}
