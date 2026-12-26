'use client'

import type { NodeData } from './node-card'
import { NodeListTableRow, type NodeListTableOptions } from './node-list-table-row'

interface NodeListTableProps {
  nodes: NodeData[]
  options: NodeListTableOptions
}

export function NodeListTable({ nodes, options }: NodeListTableProps) {
  return (
    <div className="overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
      <div className="overflow-x-auto">
        <table className="w-full border-collapse text-left">
          <caption className="sr-only">Nodes inventory table</caption>
          <thead>
            <tr className="border-b border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]">
              <th scope="col" className="w-12 py-2.5 pl-6 pr-2 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                <span className="sr-only">Connection</span>
              </th>
              <th scope="col" className="px-3 py-2.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                Name
              </th>
              <th scope="col" className="hidden px-3 py-2.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)] md:table-cell">
                Host
              </th>
              <th scope="col" className="px-3 py-2.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                Status
              </th>
              <th scope="col" className="hidden px-3 py-2.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)] sm:table-cell">
                Servers
              </th>
              <th scope="col" className="hidden px-3 py-2.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)] lg:table-cell">
                Memory
              </th>
              <th scope="col" className="hidden w-12 px-3 py-2.5 text-[0.75rem] font-medium text-[var(--ae-text-muted)] sm:table-cell">
                Auth
              </th>
              <th scope="col" className="w-16 py-2.5 pl-3 pr-4 text-right text-[0.75rem] font-medium text-[var(--ae-text-muted)]">
                Actions
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--ae-border-subtle)]">
            {nodes.map((node) => (
              <NodeListTableRow key={node.id} node={node} options={options} />
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}

export type { NodeListTableActions, NodeListTableOptions } from './node-list-table-row'
