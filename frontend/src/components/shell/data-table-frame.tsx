'use client'

import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { PanelBody, PanelShell, PanelToolbar } from './panel-shell'

/**
 * Unified bordered frame for data tables (toolbar optional).
 * Puts the table flush against the panel edges.
 */
export function DataTableFrame({
  toolbar,
  children,
  className,
  bodyClassName,
}: {
  toolbar?: ReactNode
  children: ReactNode
  className?: string
  bodyClassName?: string
}) {
  return (
    <PanelShell className={cn('overflow-hidden', className)}>
      {toolbar ? <PanelToolbar>{toolbar}</PanelToolbar> : null}
      <PanelBody className={cn('p-0', bodyClassName)}>{children}</PanelBody>
    </PanelShell>
  )
}
