'use client'

import Link from 'next/link'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Unlink } from 'lucide-react'
import { TabBody, TabEmpty, TabNotice, TabShell, TabToolbar } from './tab-shell'
import type { ServerRelationRow } from './proxy-tab-types'

interface ProxyParentViewProps {
  serverId: string
  parents: ServerRelationRow[]
  isLoading: boolean
  detachPending: boolean
  onDetach: (proxyId: string) => void
}

export function ProxyParentView({
  serverId,
  parents,
  isLoading,
  detachPending,
  onDetach,
}: ProxyParentViewProps) {
  return (
    <TabShell>
      <TabToolbar>
        <div>
          <p className="text-sm font-medium">Proxies</p>
          <p className="text-xs text-muted-foreground">
            {parents.length} proxy{parents.length === 1 ? '' : 'ies'} listing this server
          </p>
        </div>
      </TabToolbar>

      <TabBody className="space-y-3 pt-3">
        <TabNotice>
          This server appears in a proxy&apos;s backend list when attached here or via a group&apos;s{' '}
          <code className="text-[10px]">proxyServerId</code>. Detaching restores online-mode when no
          proxy remains.
        </TabNotice>

        {isLoading ? (
          <p className="py-6 text-center text-sm text-muted-foreground">Loading…</p>
        ) : parents.length === 0 ? (
          <TabEmpty
            title="Not registered under any proxy"
            description="Open a Velocity/Bungee server and use Proxy → Attach, or set proxyServerId on this server's group."
          />
        ) : (
          <div className="ae-panel overflow-hidden">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Proxy</TableHead>
                  <TableHead>Config name</TableHead>
                  <TableHead>Role</TableHead>
                  <TableHead>Address used</TableHead>
                  <TableHead className="text-right">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {parents.map((row) => (
                  <TableRow key={row.id}>
                    <TableCell>
                      <Link
                        href={`/servers/${row.parentId}`}
                        className="font-medium text-primary hover:underline"
                      >
                        {row.parentName}
                      </Link>
                    </TableCell>
                    <TableCell className="font-mono text-xs">
                      {row.registryName ?? row.childName}
                    </TableCell>
                    <TableCell>
                      <Badge variant="outline">{row.role}</Badge>
                    </TableCell>
                    <TableCell className="font-mono text-xs">{row.address}</TableCell>
                    <TableCell className="text-right">
                      <Button
                        variant="ghost"
                        size="sm"
                        className="h-7"
                        disabled={detachPending}
                        onClick={() => onDetach(row.parentId)}
                      >
                        <Unlink className="h-3.5 w-3.5 mr-1" />
                        Detach
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </TabBody>
    </TabShell>
  )
}
