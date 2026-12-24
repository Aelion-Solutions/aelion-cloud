import { randomUuid } from '@/lib/random-uuid'

export interface TemplateVariable {
  name: string
  placeholder: string
  description: string
  example: string
  category: 'server' | 'network' | 'system'
}

export const TEMPLATE_VARIABLES: TemplateVariable[] = [
  {
    name: 'SERVER_NAME',
    placeholder: '{{SERVER_NAME}}',
    description: 'The name of the server',
    example: 'Survival-01',
    category: 'server',
  },
  {
    name: 'SERVER_ID',
    placeholder: '{{SERVER_ID}}',
    description: 'Unique identifier of the server',
    example: 'srv_abc123',
    category: 'server',
  },
  {
    name: 'SERVER_PORT',
    placeholder: '{{SERVER_PORT}}',
    description: 'The port the server runs on',
    example: '25565',
    category: 'server',
  },
  {
    name: 'SERVER_IP',
    placeholder: '{{SERVER_IP}}',
    description: 'Advertised IP of the host node',
    example: 'node-01.example.com',
    category: 'server',
  },
  {
    name: 'SERVER_VERSION',
    placeholder: '{{SERVER_VERSION}}',
    description: 'Minecraft version of the server',
    example: '1.20.4',
    category: 'server',
  },
  {
    name: 'MAX_PLAYERS',
    placeholder: '{{MAX_PLAYERS}}',
    description: 'Maximum player slots',
    example: '100',
    category: 'server',
  },
  {
    name: 'SERVER_TYPE',
    placeholder: '{{SERVER_TYPE}}',
    description: 'Server software type',
    example: 'paper',
    category: 'server',
  },
  {
    name: 'MOTD',
    placeholder: '{{MOTD}}',
    description: 'Message of the day (defaults to the server name)',
    example: 'Welcome to our server!',
    category: 'server',
  },
  {
    name: 'MEMORY_MIN',
    placeholder: '{{MEMORY_MIN}}',
    description: 'Minimum memory allocation (MB)',
    example: '1024',
    category: 'server',
  },
  {
    name: 'MEMORY_MAX',
    placeholder: '{{MEMORY_MAX}}',
    description: 'Maximum memory allocation (MB)',
    example: '4096',
    category: 'server',
  },
  {
    name: 'NODE_NAME',
    placeholder: '{{NODE_NAME}}',
    description: 'Name of the host node',
    example: 'Node-US-East-1',
    category: 'network',
  },
  {
    name: 'NODE_ID',
    placeholder: '{{NODE_ID}}',
    description: 'Unique identifier of the node',
    example: 'node_xyz789',
    category: 'network',
  },
  {
    name: 'GROUP_NAME',
    placeholder: '{{GROUP_NAME}}',
    description: 'Server group name (empty for standalone servers)',
    example: 'Survival Servers',
    category: 'network',
  },
  {
    name: 'DATE',
    placeholder: '{{DATE}}',
    description: 'Current date (YYYY-MM-DD) at provision time',
    example: '2024-01-15',
    category: 'system',
  },
  {
    name: 'TIMESTAMP',
    placeholder: '{{TIMESTAMP}}',
    description: 'Unix timestamp at provision time',
    example: '1705334400',
    category: 'system',
  },
  {
    name: 'UUID',
    placeholder: '{{UUID}}',
    description: 'Random unique identifier generated at provision time',
    example: 'a1b2c3d4-e5f6-7890-abcd-ef1234567890',
    category: 'system',
  },
]

export const VARIABLE_CATEGORIES = [
  { id: 'server', label: 'Server', description: 'Server-specific variables' },
  { id: 'network', label: 'Network', description: 'Node and group variables' },
  { id: 'system', label: 'System', description: 'System-generated values' },
] as const

export function getVariablesByCategory(category: TemplateVariable['category']): TemplateVariable[] {
  return TEMPLATE_VARIABLES.filter(v => v.category === category)
}

export function findVariablesInContent(content: string): string[] {
  const regex = /\{\{([A-Z_]+)\}\}/g
  const matches = new Set<string>()
  let match
  while ((match = regex.exec(content)) !== null) {
    matches.add(match[1])
  }
  return Array.from(matches)
}

export function replaceVariables(
  content: string,
  values: Record<string, string>
): string {
  return content.replace(/\{\{([A-Z_]+)\}\}/g, (match, name) => {
    return values[name] ?? match
  })
}

export function getPreviewValues(): Record<string, string> {
  return {
    SERVER_NAME: 'My-Server',
    SERVER_ID: 'srv_example',
    SERVER_PORT: '25565',
    SERVER_IP: 'node-01.example.com',
    SERVER_VERSION: '1.20.4',
    MAX_PLAYERS: '100',
    SERVER_TYPE: 'paper',
    MOTD: 'A Minecraft Server',
    MEMORY_MIN: '1024',
    MEMORY_MAX: '4096',
    NODE_NAME: 'Node-1',
    NODE_ID: 'node_example',
    GROUP_NAME: 'Default Group',
    DATE: new Date().toISOString().split('T')[0] ?? '',
    TIMESTAMP: Math.floor(Date.now() / 1000).toString(),
    UUID: randomUuid(),
  }
}

export function highlightVariables(content: string): { start: number; end: number; variable: string }[] {
  const highlights: { start: number; end: number; variable: string }[] = []
  const regex = /\{\{([A-Z_]+)\}\}/g
  let match
  while ((match = regex.exec(content)) !== null) {
    highlights.push({
      start: match.index,
      end: match.index + match[0].length,
      variable: match[1],
    })
  }
  return highlights
}

export const BUILTIN_TEMPLATE_VARIABLE_NAMES = TEMPLATE_VARIABLES.map(v => v.name)
