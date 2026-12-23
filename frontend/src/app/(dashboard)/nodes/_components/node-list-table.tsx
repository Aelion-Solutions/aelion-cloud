'use client'

import { DataTableFrame } from '@/components/shell'
import {
  Table,
  TableBody,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import type { NodeData } from './node-card'
import { NodeListTableRow, type NodeListTableOptions } from './node-list-table-row'

interface NodeListTableProps {
  nodes: NodeData[]
  options: NodeListTableOptions
}

export function NodeListTable({ nodes, options }: NodeListTableProps) {
  return (
    <DataTableFrame className="animate-fade-in-up">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead className="w-10"></TableHead>
            <TableHead>Name</TableHead>
            <TableHead className="hidden md:table-cell">Host</TableHead>
            <TableHead>Status</TableHead>
            <TableHead className="hidden sm:table-cell">Servers</TableHead>
            <TableHead className="hidden lg:table-cell">Memory</TableHead>
            <TableHead className="w-10 hidden sm:table-cell">Auth</TableHead>
            <TableHead className="text-right w-12">Actions</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {nodes.map((node) => (
            <NodeListTableRow key={node.id} node={node} options={options} />
          ))}
        </TableBody>
      </Table>
    </DataTableFrame>
  )
}

export type { NodeListTableActions, NodeListTableOptions } from './node-list-table-row'
