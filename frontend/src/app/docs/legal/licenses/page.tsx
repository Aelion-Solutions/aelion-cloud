'use client'

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { LEGAL_INFO, CREDITS_INFO } from '@/lib/constants'
import { ScrollText, ArrowLeft, ExternalLink, Package } from 'lucide-react'
import Link from 'next/link'
import { Button } from '@/components/ui/button'

// Third-party licenses used in the project
const licenses = [
  {
    name: 'Next.js',
    license: 'MIT',
    url: 'https://github.com/vercel/next.js/blob/canary/license.md',
    description: 'The React Framework for the Web',
  },
  {
    name: 'React',
    license: 'MIT',
    url: 'https://github.com/facebook/react/blob/main/LICENSE',
    description: 'A JavaScript library for building user interfaces',
  },
  {
    name: 'TypeScript',
    license: 'Apache-2.0',
    url: 'https://github.com/microsoft/TypeScript/blob/main/LICENSE.txt',
    description: 'TypeScript is a superset of JavaScript that compiles to clean JavaScript output',
  },
  {
    name: 'TailwindCSS',
    license: 'MIT',
    url: 'https://github.com/tailwindlabs/tailwindcss/blob/master/LICENSE',
    description: 'A utility-first CSS framework for rapid UI development',
  },
  {
    name: 'shadcn/ui',
    license: 'MIT',
    url: 'https://github.com/shadcn-ui/ui/blob/main/LICENSE.md',
    description: 'Beautifully designed components built with Radix UI and Tailwind CSS',
  },
  {
    name: 'Radix UI',
    license: 'MIT',
    url: 'https://github.com/radix-ui/primitives/blob/main/LICENSE',
    description: 'Unstyled, accessible components for building high-quality design systems',
  },
  {
    name: 'Lucide Icons',
    license: 'ISC',
    url: 'https://github.com/lucide-icons/lucide/blob/main/LICENSE',
    description: 'Beautiful & consistent icon toolkit',
  },
  {
    name: 'Connect RPC',
    license: 'Apache-2.0',
    url: 'https://github.com/connectrpc/connect-es/blob/main/LICENSE',
    description: 'Type-safe RPC for browser and Node.js (gRPC-compatible)',
  },
  {
    name: 'chi',
    license: 'MIT',
    url: 'https://github.com/go-chi/chi/blob/master/LICENSE',
    description: 'Lightweight HTTP router for the Go backend',
  },
  {
    name: 'sqlc',
    license: 'Apache-2.0',
    url: 'https://github.com/sqlc-dev/sqlc/blob/main/LICENSE',
    description: 'Compile SQL to type-safe Go for the backend data layer',
  },
  {
    name: 'Zustand',
    license: 'MIT',
    url: 'https://github.com/pmndrs/zustand/blob/main/LICENSE',
    description: 'A small, fast and scalable state management solution',
  },
  {
    name: 'Axios',
    license: 'MIT',
    url: 'https://github.com/axios/axios/blob/v1.x/LICENSE',
    description: 'Promise based HTTP client for the browser and Node.js',
  },
  {
    name: 'date-fns',
    license: 'MIT',
    url: 'https://github.com/date-fns/date-fns/blob/main/LICENSE.md',
    description: 'Modern JavaScript date utility library',
  },
  {
    name: 'Sonner',
    license: 'MIT',
    url: 'https://github.com/emilkowalski/sonner/blob/main/LICENSE',
    description: 'An opinionated toast component for React',
  },
]

export default function LicensesPage() {
  return (
    <div className="space-y-8">
      {/* Header */}
      <div>
        <Link href="/docs/legal">
          <Button variant="ghost" size="sm" className="text-muted-foreground hover:text-foreground mb-4 -ml-2">
            <ArrowLeft className="h-4 w-4 mr-1" />
            Back to Legal
          </Button>
        </Link>
        <div className="flex items-center gap-3 mb-2">
          <ScrollText className="h-8 w-8 text-amber-600 dark:text-amber-400" />
          <h1 className="text-3xl font-bold text-foreground">Open Source Licenses</h1>
        </div>
        <p className="text-muted-foreground">
          Third-party software and open source licenses used in {LEGAL_INFO.productName}.
        </p>
      </div>

      {/* Acknowledgment */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">Acknowledgments</CardTitle>
          <CardDescription>
            {LEGAL_INFO.productName} is built upon the work of many talented open source developers and projects.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <p className="text-foreground/90 text-sm">
            We are grateful to the open source community for providing the tools and libraries that make this software possible. Below is a list of the major third-party dependencies used in this project, along with their respective licenses.
          </p>
        </CardContent>
      </Card>

      {/* Technology Stack */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground flex items-center gap-2">
            <Package className="h-5 w-5" />
            Technology Stack
          </CardTitle>
        </CardHeader>
        <CardContent>
          <div className="flex flex-wrap gap-2">
            {CREDITS_INFO.technologies.map((tech) => (
              <Badge key={tech} variant="secondary" className="text-sm">
                {tech}
              </Badge>
            ))}
          </div>
        </CardContent>
      </Card>

      {/* Licenses List */}
      <div className="space-y-4">
        <h2 className="text-xl font-semibold text-foreground">Third-Party Licenses</h2>
        <div className="grid gap-3">
          {licenses.map((lib) => (
            <Card key={lib.name} className="border-border bg-muted/30">
              <CardContent className="py-4">
                <div className="flex items-start justify-between gap-4">
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2 mb-1">
                      <h3 className="font-medium text-foreground">{lib.name}</h3>
                      <Badge variant="outline" className="text-xs">
                        {lib.license}
                      </Badge>
                    </div>
                    <p className="text-sm text-muted-foreground truncate">{lib.description}</p>
                  </div>
                  <a
                    href={lib.url}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="text-muted-foreground hover:text-foreground transition-colors shrink-0"
                    title="View license"
                  >
                    <ExternalLink className="h-4 w-4" />
                  </a>
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      </div>

      {/* License Notice */}
      <Card className="border-border bg-card">
        <CardHeader>
          <CardTitle className="text-foreground">License Compliance</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-foreground/90 text-sm">
            All third-party software included in {LEGAL_INFO.productName} is used in compliance with their respective licenses. The licenses listed above (MIT, Apache-2.0, ISC) are permissive open source licenses that allow for commercial use, modification, and distribution.
          </p>
          <p className="text-foreground/90 text-sm">
            If you believe any license terms have been violated or if you have questions about the use of any third-party software in this project, please contact us at{' '}
            <a href={LEGAL_INFO.company.website} target="_blank" rel="noopener noreferrer" className="text-foreground/90 underline-offset-2 hover:text-foreground hover:underline">
              {LEGAL_INFO.company.website}
            </a>.
          </p>
        </CardContent>
      </Card>

      {/* Our License */}
      <Card className="bg-muted/60 border-border">
        <CardHeader>
          <CardTitle className="text-foreground">{LEGAL_INFO.productName} License</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center gap-2">
            <Badge className="bg-muted text-amber-600 dark:text-amber-400 border-border">
              {LEGAL_INFO.license.type}
            </Badge>
            <span className="text-muted-foreground text-sm">{LEGAL_INFO.license.fullText}</span>
          </div>
          <p className="text-foreground/90 text-sm">
            {LEGAL_INFO.disclaimer}
          </p>
          <p className="text-muted-foreground text-sm italic">
            {LEGAL_INFO.trademarkNotice}
          </p>
        </CardContent>
      </Card>

      {/* Copyright */}
      <div className="text-center pt-4 border-t border-border">
        <p className="text-sm text-muted-foreground">
          {LEGAL_INFO.getCopyrightNotice()}
        </p>
      </div>
    </div>
  )
}
