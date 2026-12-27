'use client'

import Link from 'next/link'
import { ActionButton, Tag } from '@/ui'
import { ArrowUpRight, BookOpen, Unlink } from 'lucide-react'
import { TabBody, TabEmpty, TabShell, TabToolbar } from './tab-shell'
import type { ServerRelationRow } from './proxy-tab-types'

interface ProxyParentViewProps {
  serverId: string
  parents: ServerRelationRow[]
  isLoading: boolean
  detachPending: boolean
  onDetach: (proxyId: string) => void
}

export function ProxyParentView({
  parents,
  isLoading,
  detachPending,
  onDetach,
}: ProxyParentViewProps) {
  return (
    <TabShell>
      <TabToolbar>
        <div>
          <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">Proxies</p>
          <p className="font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)]">
            {parents.length} proxy{parents.length === 1 ? '' : 'ies'} listing this server
          </p>
        </div>
        <Link
          href="/docs/networking"
          className="inline-flex items-center gap-1.5 text-[0.75rem] font-medium text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
        >
          <BookOpen size={14} strokeWidth={1.5} aria-hidden="true" />
          <span>Proxy routing guide</span>
          <ArrowUpRight size={13} strokeWidth={1.5} aria-hidden="true" />
        </Link>
      </TabToolbar>

      <TabBody className="space-y-3 pt-3">

        {isLoading ? (
          <p className="py-6 text-center text-[0.8125rem] text-[var(--ae-text-muted)]">
            Loading proxies
          </p>
        ) : parents.length === 0 ? (
          <TabEmpty
            title="Not registered under any proxy"
            description="Open a Velocity/Bungee server and use Proxy → Attach, or set proxyServerId on this server's group"
          />
        ) : (
          <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-left">
                <thead>
                  <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
                    <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Proxy
                    </th>
                    <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Config name
                    </th>
                    <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Role
                    </th>
                    <th className="px-4 py-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Address used
                    </th>
                    <th className="px-4 py-2 text-right text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                      Actions
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--ae-border-subtle)]">
                  {parents.map((row) => (
                    <tr
                      key={row.id}
                      className="transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:bg-[var(--ae-bg-hover)]"
                    >
                      <td className="px-4 py-2.5">
                        <Link
                          href={`/servers/${row.parentId}`}
                          className="font-mono text-[0.8125rem] font-medium text-[var(--ae-accent)] hover:underline"
                        >
                          {row.parentName}
                        </Link>
                      </td>
                      <td className="px-4 py-2.5 font-mono text-[0.75rem] text-[var(--ae-text-primary)]">
                        {row.registryName ?? row.childName}
                      </td>
                      <td className="px-4 py-2.5">
                        <Tag tone="neutral">{row.role}</Tag>
                      </td>
                      <td className="px-4 py-2.5 font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-secondary)]">
                        {row.address}
                      </td>
                      <td className="px-4 py-2.5 text-right">
                        <ActionButton
                          variant="ghost"
                          size="sm"
                          leadingIcon={<Unlink size={13} strokeWidth={1.5} />}
                          disabled={detachPending}
                          onClick={() => onDetach(row.parentId)}
                        >
                          Detach
                        </ActionButton>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}
      </TabBody>
    </TabShell>
  )
}
