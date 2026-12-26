import type { Metadata } from 'next'
import { IBM_Plex_Mono, IBM_Plex_Sans } from 'next/font/google'
import '@/styles/index.scss'
import '@/ui/tokens.css'
import '@/ui/vantage.css'
import './globals.css'
import { Providers } from '@/components/providers'
import { UIErrorBoundary } from '@/components/ui-error-boundary'
import { PRODUCT_NAME_SHORT, PRODUCT_DESCRIPTION } from '@aelion/shared'

const ibmPlexSans = IBM_Plex_Sans({
  subsets: ['latin'],
  weight: ['400', '500', '600'],
  variable: '--font-ae-sans',
  display: 'swap',
})

const ibmPlexMono = IBM_Plex_Mono({
  subsets: ['latin'],
  weight: ['400', '500', '600'],
  variable: '--font-ae-mono',
  display: 'swap',
})

export const metadata: Metadata = {
  title: {
    default: PRODUCT_NAME_SHORT,
    template: `%s | ${PRODUCT_NAME_SHORT}`,
  },
  description: PRODUCT_DESCRIPTION,
  icons: {
    icon: [
      { url: '/logo.svg', type: 'image/svg+xml' },
    ],
    shortcut: '/logo.svg',
    apple: '/logo.svg',
  },
  robots: {
    index: false,
    follow: false,
    googleBot: {
      index: false,
      follow: false,
    },
  },
}

export default function RootLayout({
  children,
}: {
  children: React.ReactNode
}) {
  return (
    <html
      lang="en"
      className={`${ibmPlexSans.variable} ${ibmPlexMono.variable}`}
      suppressHydrationWarning
    >
      <body className="font-sans antialiased">
        <UIErrorBoundary>
          <Providers>
            {children}
          </Providers>
        </UIErrorBoundary>
      </body>
    </html>
  )
}
