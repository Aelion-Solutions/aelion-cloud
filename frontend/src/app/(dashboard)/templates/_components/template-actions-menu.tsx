'use client'

import * as DropdownMenuPrimitive from '@radix-ui/react-dropdown-menu'
import { CloudUpload, FolderOpen, GitCompareArrows, MoreVertical, Puzzle } from 'lucide-react'
import { useT } from '@/lib/i18n'
import { ActionButton } from '@/ui'
import type { EditableTemplate, TemplateItemActions } from './template-helpers'

const MENU_ITEM_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-text-primary)] outline-none transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] data-[highlighted]:bg-[var(--ae-bg-elevated)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

const MENU_DANGER_CLASS =
  'relative flex cursor-pointer select-none items-center gap-2 rounded-[var(--ae-radius-sm)] px-2.5 py-1.5 text-[0.8125rem] text-[var(--ae-status-fault)] outline-none transition-[background-color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] data-[highlighted]:bg-[var(--ae-status-fault-soft)] data-[disabled]:pointer-events-none data-[disabled]:opacity-45'

interface TemplateActionsMenuProps {
  template: EditableTemplate
  syncing: boolean
  actions: TemplateItemActions
}

export function TemplateActionsMenu({ template, syncing, actions }: TemplateActionsMenuProps) {
  const t = useT()
  const canUpdate = actions.canUpdate ?? true
  const canDelete = actions.canDelete ?? true

  return (
    <DropdownMenuPrimitive.Root>
      <DropdownMenuPrimitive.Trigger asChild>
        <ActionButton
          variant="ghost"
          size="icon"
          aria-label={`Actions for ${template.name}`}
          className="h-8 w-8 shrink-0"
        >
          <MoreVertical size={15} strokeWidth={1.5} aria-hidden="true" />
        </ActionButton>
      </DropdownMenuPrimitive.Trigger>
      <DropdownMenuPrimitive.Portal>
        <DropdownMenuPrimitive.Content
          align="end"
          sideOffset={4}
          className="z-50 min-w-[172px] rounded-[var(--ae-radius-md)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-overlay)] p-1 text-[var(--ae-text-primary)] shadow-lg outline-none"
        >
          {canUpdate ? (
            <DropdownMenuPrimitive.Item
              className={MENU_ITEM_CLASS}
              onSelect={() => actions.onEdit(template)}
            >
              <span>{t('common.edit')}</span>
            </DropdownMenuPrimitive.Item>
          ) : null}
          <DropdownMenuPrimitive.Item
            className={MENU_ITEM_CLASS}
            onSelect={() => actions.onManageFiles(template)}
          >
            <FolderOpen
              size={14}
              strokeWidth={1.5}
              className="text-[var(--ae-text-secondary)]"
              aria-hidden="true"
            />
            <span>{t('templates.action.manageFiles')}</span>
          </DropdownMenuPrimitive.Item>
          <DropdownMenuPrimitive.Item
            className={MENU_ITEM_CLASS}
            onSelect={() => actions.onModules(template)}
          >
            <Puzzle
              size={14}
              strokeWidth={1.5}
              className="text-[var(--ae-text-secondary)]"
              aria-hidden="true"
            />
            <span>{t('modules.action')}</span>
          </DropdownMenuPrimitive.Item>
          {canUpdate ? (
            <DropdownMenuPrimitive.Item
              className={MENU_ITEM_CLASS}
              disabled={syncing}
              onSelect={() => actions.onSync(template.id)}
            >
              <CloudUpload
                size={14}
                strokeWidth={1.5}
                className="text-[var(--ae-text-secondary)]"
                aria-hidden="true"
              />
              <span>
                {syncing ? t('templates.action.syncing') : t('templates.action.syncToNodes')}
              </span>
            </DropdownMenuPrimitive.Item>
          ) : null}
          <DropdownMenuPrimitive.Item
            className={MENU_ITEM_CLASS}
            onSelect={() => actions.onCheckDrift(template)}
          >
            <GitCompareArrows
              size={14}
              strokeWidth={1.5}
              className="text-[var(--ae-text-secondary)]"
              aria-hidden="true"
            />
            <span>{t('templates.action.checkDrift')}</span>
          </DropdownMenuPrimitive.Item>
          {canDelete ? (
            <>
              <DropdownMenuPrimitive.Separator className="my-1 h-px bg-[var(--ae-border-subtle)]" />
              <DropdownMenuPrimitive.Item
                className={MENU_DANGER_CLASS}
                onSelect={() => actions.onDelete(template)}
              >
                <span>{t('common.delete')}</span>
              </DropdownMenuPrimitive.Item>
            </>
          ) : null}
        </DropdownMenuPrimitive.Content>
      </DropdownMenuPrimitive.Portal>
    </DropdownMenuPrimitive.Root>
  )
}
