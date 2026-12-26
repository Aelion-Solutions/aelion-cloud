'use client'

import { CheckCircle2, Lock, Server, ShieldCheck } from 'lucide-react'
import { PanelBody, PanelShell, PanelToolbar } from '@/components/shell'
import { DetailGrid, DetailItem } from '@/components/overview'
import { Badge } from '@/components/ui/badge'
import { Separator } from '@/components/ui/separator'
import { Skeleton } from '@/components/ui/skeleton'
import type { SystemHaStatus } from '@/types/api-responses'

export interface HighAvailabilityCardProps {
  ha: SystemHaStatus | null | undefined
  isLoading?: boolean
  isBackendOffline?: boolean
}

export function HighAvailabilityCard({
  ha,
  isLoading = false,
  isBackendOffline = false,
}: HighAvailabilityCardProps) {
  const activeLocks = ha?.activeLocks ?? []
  const isMultiPanel = Boolean(ha?.enabled)

  return (
    <PanelShell className={isBackendOffline ? 'opacity-60' : ''}>
      <PanelToolbar className="flex-wrap gap-2">
        <p className="flex items-center gap-2 text-sm font-medium">
          <ShieldCheck className="h-4 w-4" />
          High Availability &amp; Leader Locks
        </p>
        {!isLoading ? (
          isMultiPanel ? (
            <Badge
              variant="outline"
              className="border-emerald-500/35 bg-emerald-500/15 text-xs text-emerald-800 dark:text-emerald-300"
            >
              <CheckCircle2 className="mr-1 h-3 w-3" />
              Multi-Panel HA
            </Badge>
          ) : (
            <Badge variant="secondary" className="text-xs">
              <Server className="mr-1 h-3 w-3" />
              Single-Node
            </Badge>
          )
        ) : null}
      </PanelToolbar>

      <PanelBody className="space-y-3">
        {isLoading ? (
          <div className="space-y-2.5">
            <Skeleton className="h-4 w-48" />
            <Skeleton className="h-6 w-full" />
          </div>
        ) : !isMultiPanel ? (
          <div className="space-y-2">
            <p className="text-sm text-muted-foreground">
              Running in single-node mode. Connect multiple panel replicas to a shared Redis
              instance to enable distributed leader election for singleton background loops.
            </p>
            {ha?.instanceId ? (
              <DetailGrid className="grid-cols-1 sm:grid-cols-2">
                <DetailItem
                  label="Instance ID"
                  value={ha.instanceId}
                  mono
                  copyable={ha.instanceId}
                />
                <DetailItem label="Lock coordination" value="Local (always leader)" />
              </DetailGrid>
            ) : null}
          </div>
        ) : (
          <div className="space-y-3">
            <DetailGrid className="grid-cols-1 sm:grid-cols-2">
              <DetailItem
                label="Instance ID"
                value={ha?.instanceId || '-'}
                mono
                copyable={ha?.instanceId || undefined}
              />
              <DetailItem
                label="Owned Leader Locks"
                value={
                  activeLocks.length > 0
                    ? `${activeLocks.length} active ${activeLocks.length === 1 ? 'lock' : 'locks'}`
                    : 'Standby (0 locks held)'
                }
              />
            </DetailGrid>

            <Separator />

            <div className="space-y-1.5">
              <p className="text-xs font-medium text-muted-foreground">
                Active lease ownership on this replica
              </p>
              {activeLocks.length === 0 ? (
                <p className="text-xs text-muted-foreground">
                  Another panel replica currently holds the singleton loop leases.
                </p>
              ) : (
                <div className="flex flex-wrap gap-1.5">
                  {activeLocks.map((lockName) => (
                    <Badge
                      key={lockName}
                      variant="outline"
                      className="gap-1 border-emerald-500/35 bg-emerald-500/10 font-mono text-[11px] text-emerald-900 dark:text-emerald-200"
                    >
                      <Lock className="h-2.5 w-2.5 shrink-0" aria-hidden="true" />
                      <span>{lockName}</span>
                    </Badge>
                  ))}
                </div>
              )}
            </div>
          </div>
        )}
      </PanelBody>
    </PanelShell>
  )
}
