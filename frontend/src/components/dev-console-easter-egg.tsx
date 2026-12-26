'use client'

import { useEffect } from 'react'
import { VERSION, PRODUCT_NAME_SHORT } from '@aelion/shared'

interface AelionConsoleApi {
  version: string
  debug: () => void
  party: () => void
  help: () => void
}

declare global {
  interface Window {
    __aelion?: AelionConsoleApi
  }
}

/**
 * Registers clean developer console diagnostics in non-production environments.
 * Zero emojis, zero purple gradients.
 */
export function DevConsoleEasterEgg() {
  useEffect(() => {
    if (process.env.NODE_ENV === 'production') return

    const banner = `%c${PRODUCT_NAME_SHORT} %cv${VERSION}`
    console.log(
      banner,
      'background: #181B22; color: #EDEFF4; padding: 3px 8px; border-radius: 4px; font-weight: 600; font-family: monospace;',
      'color: #A98FFF; padding: 3px 6px; font-weight: 500; font-family: monospace;',
    )

    console.log(
      '%cDo not paste unknown scripts or share session tokens in console screenshots.',
      'color: #949CAE; font-size: 11px; font-family: monospace;',
    )

    console.groupCollapsed(
      '%cKeyboard shortcuts',
      'color: #B0B7C5; font-size: 11px; font-family: monospace; cursor: pointer;',
    )
    console.table({
      'Cmd/Ctrl + K': 'Open command palette',
      'Esc': 'Close active dialog or menu',
    })
    console.groupEnd()

    if (typeof window !== 'undefined') {
      window.__aelion = {
        version: VERSION,
        debug: () => {
          console.log(
            '%cDebug mode enabled. Refresh to collect verbose client logs.',
            'color: #E5A93B; font-size: 12px; font-family: monospace;',
          )
          localStorage.setItem('aelion_debug', 'true')
        },
        party: () => {
          console.log(
            `%c[${PRODUCT_NAME_SHORT}] All flight systems nominal (v${VERSION})`,
            'color: #4CC38A; font-size: 12px; font-weight: 600; font-family: monospace;',
          )
        },
        help: () => {
          console.log(
            [
              `%c${PRODUCT_NAME_SHORT} Console API`,
              '',
              '  __aelion.version  - Current panel version',
              '  __aelion.debug()  - Enable verbose debug logging',
              '  __aelion.party()  - Print nominal status banner',
              '  __aelion.help()   - Print this reference',
            ].join('\n'),
            'color: #A98FFF; font-size: 11px; font-family: monospace;',
          )
        },
      }

      console.log(
        '%cType __aelion.help() for developer console commands.',
        'color: #949CAE; font-size: 11px; font-family: monospace;',
      )
    }
  }, [])

  return null
}
