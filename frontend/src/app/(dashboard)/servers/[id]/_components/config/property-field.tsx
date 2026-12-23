'use client'

import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { cn } from '@/lib/utils'
import type { ImportantServerPropertyKey } from '@/lib/server-config'

const FIELD_LABELS: Record<ImportantServerPropertyKey, string> = {
  motd: 'MOTD',
  'max-players': 'Max players',
  gamemode: 'Gamemode',
  difficulty: 'Difficulty',
  'online-mode': 'Online mode',
  'white-list': 'Whitelist',
  'enforce-whitelist': 'Enforce whitelist',
  pvp: 'PvP',
  'view-distance': 'View distance',
  'simulation-distance': 'Simulation distance',
  'spawn-protection': 'Spawn protection',
  hardcore: 'Hardcore',
  'level-name': 'Level name',
  'server-port': 'Server port',
}

const FIELD_HINTS: Partial<Record<ImportantServerPropertyKey, string>> = {
  'online-mode': 'Authenticate with Mojang / Microsoft',
  'white-list': 'Only allow listed players',
  'enforce-whitelist': 'Kick players not on the whitelist',
  pvp: 'Allow player vs player combat',
  hardcore: 'Hardcore world rules',
  motd: 'Shown in the multiplayer server list',
  'server-port': 'May differ from the panel port allocation',
  'max-players': 'May differ from the panel max players value',
}

type FieldWidth = 'xs' | 'sm' | 'md' | 'lg' | 'full'

const FIELD_WIDTH: Partial<Record<ImportantServerPropertyKey, FieldWidth>> = {
  motd: 'lg',
  'level-name': 'md',
  'server-port': 'xs',
  'max-players': 'xs',
  gamemode: 'sm',
  difficulty: 'sm',
  'view-distance': 'xs',
  'simulation-distance': 'xs',
  'spawn-protection': 'xs',
}

const ENUM_OPTIONS: Partial<Record<ImportantServerPropertyKey, string[]>> = {
  gamemode: ['survival', 'creative', 'adventure', 'spectator'],
  difficulty: ['peaceful', 'easy', 'normal', 'hard'],
}

const BOOLEAN_KEYS = new Set<ImportantServerPropertyKey>([
  'online-mode',
  'white-list',
  'enforce-whitelist',
  'pvp',
  'hardcore',
])

const NUMERIC_KEYS = new Set<ImportantServerPropertyKey>([
  'max-players',
  'view-distance',
  'simulation-distance',
  'spawn-protection',
  'server-port',
])

function widthClass(width: FieldWidth | undefined): string {
  switch (width) {
    case 'xs':
      return 'w-24'
    case 'sm':
      return 'w-36'
    case 'md':
      return 'w-48'
    case 'lg':
      return 'w-full max-w-xl'
    case 'full':
      return 'w-full'
    default:
      return 'w-48'
  }
}

interface PropertyFieldProps {
  fieldKey: ImportantServerPropertyKey
  value: string
  behindProxy: boolean
  onChange: (key: ImportantServerPropertyKey, value: string) => void
}

export function PropertyField({ fieldKey, value, behindProxy, onChange }: PropertyFieldProps) {
  const label = FIELD_LABELS[fieldKey]
  const hint = FIELD_HINTS[fieldKey]
  const lockedOnlineMode = fieldKey === 'online-mode' && behindProxy

  if (BOOLEAN_KEYS.has(fieldKey)) {
    return (
      <div className="flex items-center justify-between gap-4 py-1.5">
        <div className="min-w-0">
          <Label
            htmlFor={`prop-${fieldKey}`}
            className={cn(
              'text-sm font-medium',
              lockedOnlineMode ? 'text-muted-foreground' : 'cursor-pointer',
            )}
          >
            {label}
          </Label>
          {(hint || lockedOnlineMode) && (
            <p className="text-xs text-muted-foreground">
              {lockedOnlineMode ? 'Locked while behind a proxy' : hint}
            </p>
          )}
        </div>
        <Switch
          id={`prop-${fieldKey}`}
          checked={lockedOnlineMode ? false : value === 'true'}
          disabled={lockedOnlineMode}
          onCheckedChange={(checked) => onChange(fieldKey, checked ? 'true' : 'false')}
        />
      </div>
    )
  }

  const enums = ENUM_OPTIONS[fieldKey]
  const width = widthClass(FIELD_WIDTH[fieldKey])

  return (
    <div className="flex flex-col gap-1.5 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
      <div className="min-w-0 sm:max-w-[14rem]">
        <Label htmlFor={`prop-${fieldKey}`} className="text-sm font-medium">
          {label}
        </Label>
        {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
      </div>
      <div className={cn('shrink-0', width)}>
        {enums ? (
          <Select value={value || enums[0]} onValueChange={(v) => onChange(fieldKey, v)}>
            <SelectTrigger id={`prop-${fieldKey}`} className="h-8 w-full">
              <SelectValue placeholder={label} />
            </SelectTrigger>
            <SelectContent>
              {enums.map((opt) => (
                <SelectItem key={opt} value={opt}>
                  {opt}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        ) : (
          <Input
            id={`prop-${fieldKey}`}
            type={NUMERIC_KEYS.has(fieldKey) ? 'number' : 'text'}
            value={value}
            onChange={(e) => onChange(fieldKey, e.target.value)}
            className="h-8"
          />
        )}
      </div>
    </div>
  )
}

export interface PropertySection {
  id: string
  title: string
  keys: ImportantServerPropertyKey[]
}

export const PROPERTY_SECTIONS: PropertySection[] = [
  {
    id: 'identity',
    title: 'Server Identity',
    keys: ['motd', 'level-name', 'server-port'],
  },
  {
    id: 'gameplay',
    title: 'Gameplay',
    keys: ['gamemode', 'difficulty', 'pvp', 'hardcore'],
  },
  {
    id: 'players',
    title: 'Players and Access',
    keys: ['max-players', 'online-mode', 'white-list', 'enforce-whitelist'],
  },
  {
    id: 'world',
    title: 'World and Network',
    keys: ['view-distance', 'simulation-distance', 'spawn-protection'],
  },
]
