import type { Metadata } from 'next'
import { Barlow, IBM_Plex_Mono } from 'next/font/google'
import '@/ui/tokens.css'
import '@/ui/vantage.css'
import './globals.css'
import { Providers } from '@/components/providers'
import { UIErrorBoundary } from '@/components/ui-error-boundary'
import { PRODUCT_NAME_SHORT, PRODUCT_DESCRIPTION } from '@aelion/shared'

const barlow = Barlow({
  subsets: ['latin'],
  weight: ['400', '500', '600', '700'],
  variable: '--font-barlow',
  display: 'swap',
})

const ibmPlexMono = IBM_Plex_Mono({
  subsets: ['latin'],
  weight: ['400', '500', '600'],
  variable: '--font-ibm-plex-mono',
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
      className={`${barlow.variable} ${ibmPlexMono.variable}`}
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
