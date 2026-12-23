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
 * Prints a fun ASCII art message to the console for developers
 * Only runs once on mount in non-production environments
 */
export function DevConsoleEasterEgg() {
  useEffect(() => {
    // Only show in development
    if (process.env.NODE_ENV === 'production') return

    // Aelion-themed ASCII art and message
    const asciiArt = `
%c     ___           _   _                  
    /   |   ___  | | (_)  ___   _ __    
   / /| |  / _ \\ | | | | / _ \\ | '_ \\   
  / ___ | |  __/ | | | || (_) || | | |  
 /_/  |_|  \\___| |_| |_| \\___/ |_| |_|  
                                        
        %c☁️  C L O U D  ☁️%c

`

    const welcomeMessage = `
%c👋 Hey there!

%cPeeking under the hood?

%c${PRODUCT_NAME_SHORT} v${VERSION}
%cBuilt with ❤️ by Variiuz

%cFound a bug? Use the bug reporter (🐛 icon) or open an issue on GitHub (https://github.com/Aelion-Solutions/aelion-cloud/issues)!

%cRemember: With great power comes great responsibility.
    Don't share tokens or sensitive data in console screenshots!

`

    // Print the ASCII art with colors
    console.log(
      asciiArt,
      'color: #6366f1; font-weight: bold; font-size: 10px;',
      'background: linear-gradient(90deg, #6366f1, #8b5cf6); color: white; padding: 4px 8px; border-radius: 4px; font-weight: bold;',
      'color: #6366f1; font-weight: bold; font-size: 10px;'
    )

    console.log(
      welcomeMessage,
      'color: #22c55e; font-size: 16px; font-weight: bold;',  // Hey there
      'color: #f59e0b; font-size: 13px;',                     // Peeking
      'color: #6366f1; font-size: 12px; font-weight: bold;',  // Version
      'color: #8b5cf6; font-size: 11px;',                     // Built with
      'color: #06b6d4; font-size: 11px;',                     // Pro tips
      'color: #ec4899; font-size: 11px;',                     // Bug
      'color: #f97316; font-size: 10px; font-style: italic;'  // Warning
    )

    // Fun collapsible group with more info
    console.groupCollapsed('%c🎮 Click here for keyboard shortcuts', 'color: #10b981; font-size: 11px; cursor: pointer;')
    console.table({
      'Alt + D': 'Toggle dev mode indicator',
      'Alt + S': 'Quick server status',
      'Ctrl + K': 'Command palette (coming soon)',
    })
    console.groupEnd()

    // Secret interactive element
    if (typeof window !== 'undefined') {
      window.__aelion = {
        version: VERSION,
        debug: () => {
          console.log('%cDebug mode activated.', 'color: #f97316; font-size: 14px;')
          localStorage.setItem('aelion_debug', 'true')
          console.log('Debug logging enabled. Refresh to see verbose logs.')
        },
        party: () => {
          console.log('%c🎉🎊🥳 PARTY MODE! 🥳🎊🎉', 'color: #ec4899; font-size: 20px; font-weight: bold; text-shadow: 2px 2px #6366f1;')
          console.log('%c' + '🎈'.repeat(100), 'font-size: 20px;')
        },
        help: () => {
          console.log(`
%c📚 Aelion Cloud Console API:

  __aelion.version    - Current version
  __aelion.debug()    - Enable debug logging  
  __aelion.party()    - 🎉 You know what this does
  __aelion.help()     - This help message

`, 'color: #6366f1; font-size: 11px;')
        }
      }
      
      console.log('%cType __aelion.help() for console commands.', 'color: #a855f7; font-size: 10px;')
    }
  }, [])

  return null
}
