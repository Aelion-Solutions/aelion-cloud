'use client'

import { loader } from '@monaco-editor/react'

type MonacoModule = typeof import('monaco-editor')

interface MonacoEnvironmentGlobal {
  getWorker?: (moduleId: string, label: string) => Worker
}

type GlobalWithMonaco = typeof globalThis & {
  MonacoEnvironment?: MonacoEnvironmentGlobal
}

let isConfigured = false
let pendingLoad: Promise<MonacoModule> | null = null

export function createMonacoWorker(_moduleId: string, label: string): Worker {
  if (label === 'json') {
    return new Worker(
      new URL('monaco-editor/esm/vs/language/json/json.worker.js', import.meta.url),
      { type: 'module' },
    )
  }

  return new Worker(
    new URL('monaco-editor/esm/vs/editor/editor.worker.js', import.meta.url),
    { type: 'module' },
  )
}

function configureMonacoEnvironment(): void {
  const globalScope = globalThis as GlobalWithMonaco
  globalScope.MonacoEnvironment = {
    getWorker: createMonacoWorker,
  }
}

function registerCustomMonacoLanguages(monaco: MonacoModule): void {
  const registered = new Set(monaco.languages.getLanguages().map((lang) => lang.id))

  if (!registered.has('properties')) {
    monaco.languages.register({
      id: 'properties',
      extensions: ['.properties'],
      aliases: ['Properties', 'properties'],
    })
    monaco.languages.setLanguageConfiguration('properties', {
      comments: { lineComment: '#' },
    })
    monaco.languages.setMonarchTokensProvider('properties', {
      defaultToken: '',
      tokenPostfix: '.properties',
      tokenizer: {
        root: [
          [/^[ \t]*[#!][^\r\n]*/, 'comment'],
          [/\{\{[A-Z0-9_]+\}\}/, 'variable'],
          [/^([ \t]*)([^#!=:\s][^=:\r\n \t]*)([ \t]*[=:])/, ['', 'key', 'delimiter']],
          [/\b(?:true|false)\b/i, 'keyword'],
          [/-?\d+(?:\.\d+)?/, 'number'],
          [/"/, 'string', '@doubleString'],
          [/'/, 'string', '@singleString'],
        ],
        doubleString: [
          [/[^\\"]+/, 'string'],
          [/\\./, 'string.escape'],
          [/"/, 'string', '@pop'],
        ],
        singleString: [
          [/[^\\']+/, 'string'],
          [/\\./, 'string.escape'],
          [/'/, 'string', '@pop'],
        ],
      },
    })
  }

  if (!registered.has('toml')) {
    monaco.languages.register({
      id: 'toml',
      extensions: ['.toml'],
      aliases: ['TOML', 'toml'],
    })
    monaco.languages.setLanguageConfiguration('toml', {
      comments: { lineComment: '#' },
      brackets: [
        ['{', '}'],
        ['[', ']'],
      ],
      autoClosingPairs: [
        { open: '{', close: '}' },
        { open: '[', close: ']' },
        { open: '"', close: '"' },
        { open: "'", close: "'" },
      ],
    })
    monaco.languages.setMonarchTokensProvider('toml', {
      defaultToken: '',
      tokenPostfix: '.toml',
      tokenizer: {
        root: [
          [/#[^\r\n]*/, 'comment'],
          [/^[ \t]*\[\[[^[\]\r\n]*\]\]/, 'metatag'],
          [/^[ \t]*\[[^[\]\r\n]*\]/, 'metatag'],
          [/^([ \t]*)([A-Za-z0-9_.-]+)([ \t]*=)/, ['', 'key', 'delimiter']],
          [/\b(?:true|false)\b/, 'keyword'],
          [/\b\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})?)?\b/, 'number'],
          [/-?\d[\d_]*(?:\.[\d_]+)?/, 'number'],
          [/"/, 'string', '@doubleString'],
          [/'/, 'string', '@singleString'],
        ],
        doubleString: [
          [/[^\\"]+/, 'string'],
          [/\\./, 'string.escape'],
          [/"/, 'string', '@pop'],
        ],
        singleString: [
          [/[^']+/, 'string'],
          [/'/, 'string', '@pop'],
        ],
      },
    })
  }

  if (!registered.has('log')) {
    monaco.languages.register({
      id: 'log',
      extensions: ['.log'],
      aliases: ['Log', 'log'],
    })
    monaco.languages.setMonarchTokensProvider('log', {
      defaultToken: '',
      tokenPostfix: '.log',
      tokenizer: {
        root: [
          [/\[\d{2}:\d{2}:\d{2}(?:[.,]\d{3})?\]/, 'number'],
          [/\b\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:[.,]\d{3})?Z?\b/, 'number'],
          [/\b(?:ERROR|FATAL|SEVERE)\b/, 'invalid'],
          [/\b(?:WARN|WARNING)\b/, 'keyword'],
          [/\bINFO\b/, 'type'],
          [/\b(?:DEBUG|TRACE)\b/, 'comment'],
          [/\[[^[\]\r\n]{1,64}\]/, 'metatag'],
        ],
      },
    })
  }
}

export function isLocalMonacoReady(): boolean {
  return isConfigured
}

export function ensureLocalMonaco(): Promise<MonacoModule> {
  if (typeof window === 'undefined') {
    return Promise.reject(new Error('Monaco editor can only be initialized in a browser environment'))
  }

  if (pendingLoad !== null) {
    return pendingLoad
  }

  configureMonacoEnvironment()

  pendingLoad = import('monaco-editor')
    .then((monaco) => {
      registerCustomMonacoLanguages(monaco)
      loader.config({ monaco })
      isConfigured = true
      return monaco
    })
    .catch((error: unknown) => {
      pendingLoad = null
      throw error
    })

  return pendingLoad
}
