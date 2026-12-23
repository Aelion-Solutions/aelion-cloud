'use client'

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { LEGAL_INFO, VERSION_INFO } from '@/lib/constants'
import { Scale, FileText, ScrollText, Shield } from 'lucide-react'
import Link from 'next/link'

const legalPages = [
  {
    title: 'Terms of Service',
    description: 'Terms and conditions for using Aelion Cloud System',
    href: '/docs/legal/terms',
    icon: FileText,
  },
  {
    title: 'Privacy Policy',
    description: 'How we collect, use, and protect your data',
    href: '/docs/legal/privacy',
    icon: Shield,
  },
  {
    title: 'Licenses',
    description: 'Open source licenses and third-party attributions',
    href: '/docs/legal/licenses',
    icon: ScrollText,
  },
]

export default function LegalPage() {
  return (
    <div className="space-y-8">
      {/* Header */}
      <div>
        <div className="flex items-center gap-3 mb-2">
          <Scale className="h-8 w-8 text-slate-400" />
          <h1 className="text-3xl font-bold text-white">Legal Information</h1>
        </div>
        <p className="text-slate-400">
          Legal documents, terms of service, and licensing information for {LEGAL_INFO.productName}.
        </p>
      </div>

      {/* Important Distinction */}
      <Card className="bg-slate-800/60 border-slate-600">
        <CardHeader>
          <CardTitle className="text-white">Software Vendor vs. Instance Operator</CardTitle>
          <CardDescription>Understanding who is responsible for what</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4 text-sm">
          <div className="grid gap-4 md:grid-cols-2">
            <div className="p-4 rounded-lg bg-slate-800/50 border border-slate-700">
              <h4 className="font-medium text-white mb-2">Software Vendor</h4>
              <p className="text-slate-400 mb-2">
                <strong className="text-slate-300">{LEGAL_INFO.company.name}</strong> develops and distributes {LEGAL_INFO.productName}.
              </p>
              <p className="text-slate-500 text-xs">
                Responsible for: Software licensing, intellectual property, open source compliance, software warranties.
              </p>
            </div>
            <div className="p-4 rounded-lg bg-slate-800/50 border border-slate-700">
              <h4 className="font-medium text-white mb-2">Instance Operator</h4>
              <p className="text-slate-400 mb-2">
                The organization or individual running this specific installation.
              </p>
              <p className="text-slate-500 text-xs">
                Responsible for: Data handling, user management, server security, compliance with local laws, their own terms of service.
              </p>
            </div>
          </div>
          <p className="text-slate-400">
            The legal documents below pertain to the <strong className="text-slate-300">software itself</strong>. 
            Your instance operator may have additional policies that apply to your use of this installation.
          </p>
        </CardContent>
      </Card>

      {/* Software Vendor Info */}
      <Card className="border-slate-700 bg-slate-800/50">
        <CardHeader>
          <CardTitle className="text-white">Software Vendor Information</CardTitle>
          <CardDescription>About the company behind {LEGAL_INFO.productNameShort}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex items-center gap-2">
            <Badge variant="secondary">{LEGAL_INFO.license.type}</Badge>
            <Badge variant="outline">v{VERSION_INFO.version} {VERSION_INFO.label}</Badge>
          </div>
          
          <p className="text-sm text-slate-300">
            {LEGAL_INFO.disclaimer}
          </p>
          
          <p className="text-sm text-slate-400 italic">
            {LEGAL_INFO.trademarkNotice}
          </p>
          
          <div className="pt-4 border-t border-slate-700">
            <p className="text-sm text-slate-400">
              <strong className="text-slate-300">Company:</strong> {LEGAL_INFO.company.name}
            </p>
            <p className="text-sm text-slate-400">
              <strong className="text-slate-300">Country:</strong> {LEGAL_INFO.company.country}
            </p>
            <p className="text-sm text-slate-400">
              <strong className="text-slate-300">Website:</strong>{' '}
              <a 
                href={LEGAL_INFO.company.website} 
                target="_blank" 
                rel="noopener noreferrer"
                className="text-slate-300 underline-offset-2 hover:text-white hover:underline"
              >
                {LEGAL_INFO.company.website}
              </a>
            </p>
          </div>
        </CardContent>
      </Card>

      {/* Legal Pages Grid */}
      <div className="grid gap-4 md:grid-cols-3">
        {legalPages.map((page) => (
          <Link key={page.href} href={page.href}>
            <Card className="border-slate-700 bg-slate-800/50 hover:bg-slate-800 transition-colors cursor-pointer h-full">
              <CardHeader>
                <div className="flex items-center gap-3">
                  <div className="p-2 rounded-lg bg-slate-700/50">
                    <page.icon className="h-5 w-5 text-slate-400" />
                  </div>
                  <CardTitle className="text-white text-lg">{page.title}</CardTitle>
                </div>
              </CardHeader>
              <CardContent>
                <p className="text-sm text-slate-400">{page.description}</p>
              </CardContent>
            </Card>
          </Link>
        ))}
      </div>

      {/* Copyright */}
      <div className="text-center pt-8 border-t border-slate-700">
        <p className="text-sm text-slate-500">
          {LEGAL_INFO.getCopyrightNotice()}
        </p>
      </div>
    </div>
  )
}
