'use client'

import { DataTableFrame } from '@/components/shell'
import {
  Table,
  TableBody,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import type { GroupListItem } from './group-helpers'
import { GroupListTableRow, type GroupListTableOptions } from './group-list-table-row'

interface GroupListTableProps {
  groups: GroupListItem[]
  options: GroupListTableOptions
}

export function GroupListTable({ groups, options }: GroupListTableProps) {
  return (
    <DataTableFrame className="animate-fade-in-up">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            <TableHead>Status</TableHead>
            <TableHead className="hidden sm:table-cell">Mode</TableHead>
            <TableHead className="hidden md:table-cell">Template</TableHead>
            <TableHead>Servers</TableHead>
            <TableHead className="hidden lg:table-cell">Scaling</TableHead>
            <TableHead className="text-right w-12">Actions</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {groups.map((group) => (
            <GroupListTableRow key={group.id} group={group} options={options} />
          ))}
        </TableBody>
      </Table>
    </DataTableFrame>
  )
}

export type { GroupListTableActions, GroupListTableOptions } from './group-list-table-row'
