'use client'

import { useState } from 'react'
import Link from 'next/link'
import {
  PROXY_RELATION_ROLE_OPTIONS_STRINGS,
  proxyRelationRoleToJSON,
  ProxyRelationRole,
} from '@aelion/shared'
import { ActionButton, ConfirmModal, Field, SelectField } from '@/ui'
import { ArrowUpRight, BookOpen, Link2, RefreshCw } from 'lucide-react'
import { TabBody, TabEmpty, TabFooter, TabNotice, TabShell, TabToolbar } from './tab-shell'
import { RelationEditRow } from './proxy-relation-edit-row'
import type {
  ProxyChildrenPayload,
  ProxyRole,
  ProxySyncResult,
  ServerListItem,
} from './proxy-tab-types'

const DEFAULT_PROXY_ROLE = proxyRelationRoleToJSON(ProxyRelationRole.BACKEND) as ProxyRole

const PROXY_ROLE_OPTIONS = PROXY_RELATION_ROLE_OPTIONS_STRINGS.map((option) => ({
  value: option,
  label: option,
}))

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
          <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">Backends</p>
          <p className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
            {backends.length} registered · {runningEligible} running/starting
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <Link
            href="/docs/networking"
            className="inline-flex items-center gap-1.5 text-[0.75rem] font-medium text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
          >
            <BookOpen size={14} strokeWidth={1.5} aria-hidden="true" />
            <span>Proxy routing guide</span>
            <ArrowUpRight size={13} strokeWidth={1.5} aria-hidden="true" />
          </Link>
          <ActionButton
            variant="danger-outline"
            size="sm"
            leadingIcon={
              <RefreshCw
                size={14}
                strokeWidth={1.5}
                className={resyncPending ? 'animate-spin' : undefined}
              />
            }
            onClick={() => setResyncConfirmOpen(true)}
            disabled={resyncPending}
          >
            Force resync
          </ActionButton>
        </div>
      </TabToolbar>

      <TabBody className="space-y-3 pt-3">
        {liveApplyFailed && (
          <TabNotice variant="warning">
            Live backend registry was not applied - Aelion Aero is missing or unreachable. Panel
            relations are saved, but players will not see backends until Aero loads and you Force
            resync
          </TabNotice>
        )}

        {isLoading ? (
          <p className="py-6 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
            Loading backends
          </p>
        ) : backends.length === 0 ? (
          <TabEmpty
            title="No backends attached"
            description="Attach a standalone server below, or set proxyServerId on a scale group"
          />
        ) : (
          <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-left">
                <thead>
                  <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
                    <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Server
                    </th>
                    <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Config name
                    </th>
                    <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Role
                    </th>
                    <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Address
                    </th>
                    <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Status
                    </th>
                    <th className="px-4 py-2 text-right text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Actions
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--ae-border-subtle)]">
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
                </tbody>
              </table>
            </div>
          </div>
        )}
      </TabBody>

      <TabFooter className="items-end">
        <div className="flex flex-wrap items-end gap-2.5">
          <SelectField
            label="Attach server"
            placeholder="Select a non-proxy server"
            value={attachChildId || undefined}
            onValueChange={setAttachChildId}
            disabled={attachCandidates.length === 0}
            options={attachCandidates.map((s) => ({ value: s.id, label: s.name }))}
            className="w-56"
          />
          <Field
            label="Config name"
            value={attachConfigName}
            placeholder="optional"
            wrapperClassName="w-36"
            className="font-mono text-[0.8125rem]"
            onChange={(e) => setAttachConfigName(e.target.value)}
          />
          <SelectField
            label="Role"
            value={attachRole}
            onValueChange={(v) => setAttachRole(v as ProxyRole)}
            options={PROXY_ROLE_OPTIONS}
            className="w-32"
          />
          <ActionButton
            variant="primary"
            size="md"
            leadingIcon={<Link2 size={14} strokeWidth={1.5} />}
            onClick={handleAttach}
            disabled={!attachChildId || attachPending}
          >
            Attach
          </ActionButton>
        </div>
      </TabFooter>

      <ConfirmModal
        open={resyncConfirmOpen}
        onOpenChange={setResyncConfirmOpen}
        title="Force-resync proxy registry?"
        description={`This re-applies all ${backends.length} attached backend${backends.length === 1 ? '' : 's'} to the live in-memory registry via Aelion Aero (${runningEligible} currently running/starting for auto-join). If none are attached, the registry is cleared`}
        confirmLabel={resyncPending ? 'Resyncing' : 'Force resync'}
        loading={resyncPending}
        onConfirm={() => {
          onResync()
          setResyncConfirmOpen(false)
        }}
      />
    </TabShell>
  )
}
