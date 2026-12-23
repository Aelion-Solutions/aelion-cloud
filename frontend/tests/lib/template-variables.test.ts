import { describe, expect, it } from 'vitest'
import {
  BUILTIN_TEMPLATE_VARIABLE_NAMES,
  findVariablesInContent,
  getPreviewValues,
  replaceVariables,
  TEMPLATE_VARIABLES,
} from '@/lib/template-variables'

describe('template variables', () => {
  it('catalogs the provision-time built-in set', () => {
    expect(BUILTIN_TEMPLATE_VARIABLE_NAMES).toEqual([
      'SERVER_NAME',
      'SERVER_ID',
      'SERVER_PORT',
      'SERVER_IP',
      'SERVER_VERSION',
      'MAX_PLAYERS',
      'SERVER_TYPE',
      'MOTD',
      'MEMORY_MIN',
      'MEMORY_MAX',
      'NODE_NAME',
      'NODE_ID',
      'GROUP_NAME',
      'DATE',
      'TIMESTAMP',
      'UUID',
    ])
    expect(TEMPLATE_VARIABLES.some(v => v.name === 'RANDOM_PORT')).toBe(false)
  })

  it('replaces known placeholders and leaves unknown ones', () => {
    const source = 'name={{SERVER_NAME}} extra={{UNKNOWN}}'
    const preview = replaceVariables(source, { SERVER_NAME: 'My-Server' })
    expect(preview).toBe('name=My-Server extra={{UNKNOWN}}')
    expect(source).toBe('name={{SERVER_NAME}} extra={{UNKNOWN}}')
  })

  it('preview values cover every catalog placeholder', () => {
    const preview = getPreviewValues()
    for (const variable of TEMPLATE_VARIABLES) {
      expect(preview[variable.name], variable.name).toBeTruthy()
    }
  })

  it('finds placeholders without mutating source', () => {
    const source = '{{SERVER_NAME}} {{SERVER_PORT}}'
    expect(findVariablesInContent(source)).toEqual(['SERVER_NAME', 'SERVER_PORT'])
    expect(source).toContain('{{SERVER_NAME}}')
  })
})
