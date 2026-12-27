'use client'

import { DocsCard, DocsCardContent } from '@/components/docs'
import { ActionButton } from '@/ui'
import { LEGAL_INFO } from '@/lib/constants'
import { FileText, ArrowLeft } from 'lucide-react'
import Link from 'next/link'

export default function TermsOfServicePage() {
  const lastUpdated = 'November 30, 2025'
  
  return (
    <div className="space-y-8">
      {/* Header */}
      <div>
        <Link href="/docs/legal">
          <ActionButton variant="ghost" size="sm" className="text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)] mb-4 -ml-2">
            <ArrowLeft strokeWidth={1.5} className="h-4 w-4 mr-1" />
            Back to Legal
          </ActionButton>
        </Link>
        <div className="flex items-center gap-3 mb-2">
          <FileText strokeWidth={1.5} className="h-8 w-8 text-[var(--ae-text-secondary)]" />
          <h1 className="text-3xl font-medium text-[var(--ae-text-primary)]">Terms of Service</h1>
        </div>
        <p className="text-[var(--ae-text-secondary)]">
          Last updated: {lastUpdated}
        </p>
      </div>

      <DocsCard className="border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)]">
        <DocsCardContent className="prose prose-invert max-w-none pt-6">
          <section className="space-y-4">
            <div className="p-4 rounded-lg bg-[var(--ae-bg-elevated)] border border-[var(--ae-border-subtle)] mb-6">
              <p className="text-[var(--ae-text-primary)] text-sm">
                <strong>Note:</strong> These Terms govern your use of the {LEGAL_INFO.productName} software. 
                The operator of this instance may have additional terms of service for using their specific deployment.
              </p>
            </div>
            
            <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">1. Acceptance of Terms</h2>
            <p className="text-[var(--ae-text-primary)]">
              By accessing or using {LEGAL_INFO.productName} (&quot;the Software&quot;), developed and owned by {LEGAL_INFO.company.name} (&quot;the Software Vendor&quot;), you agree to be bound by these Terms of Service (&quot;Terms&quot;). These Terms apply to the software itself. The operator running this instance (&quot;the Operator&quot;) may have additional terms that also apply to your use.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">2. License Grant</h2>
            <p className="text-[var(--ae-text-primary)]">
              Subject to your compliance with these Terms, the Software Vendor grants a limited, non-exclusive, non-transferable license to use the Software. End users access the Software through licensed Operators. This license does not include the right to:
            </p>
            <ul className="list-disc pl-6 text-[var(--ae-text-primary)] space-y-2">
              <li>Modify, adapt, or create derivative works based on the Software</li>
              <li>Reverse engineer, disassemble, or decompile the Software</li>
              <li>Redistribute or resell the Software without authorization</li>
              <li>Remove or alter any proprietary notices or labels on the Software</li>
              <li>Use the Software for any unlawful purpose or in violation of any applicable laws</li>
            </ul>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">3. Proprietary Rights</h2>
            <p className="text-[var(--ae-text-primary)]">
              The Software, including all intellectual property rights therein, is and shall remain the exclusive property of {LEGAL_INFO.company.name}. These Terms do not convey to you any rights of ownership in or related to the Software. All rights not expressly granted herein are reserved by the Software Vendor.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">4. User Responsibilities</h2>
            <p className="text-[var(--ae-text-primary)]">
              You are responsible for:
            </p>
            <ul className="list-disc pl-6 text-[var(--ae-text-primary)] space-y-2">
              <li>Maintaining the confidentiality of your account credentials</li>
              <li>All activities that occur under your account</li>
              <li>Ensuring that your use of the Software complies with all applicable laws and regulations</li>
              <li>Obtaining and maintaining all hardware, software, and network connections necessary to access the Software</li>
              <li>The security and proper configuration of servers managed through the Software</li>
            </ul>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">5. Disclaimer of Warranties</h2>
            <p className="text-[var(--ae-text-primary)]">
              THE SOFTWARE IS PROVIDED &quot;AS IS&quot; AND &quot;AS AVAILABLE&quot; WITHOUT WARRANTIES OF ANY KIND, EITHER EXPRESS OR IMPLIED, INCLUDING, BUT NOT LIMITED TO, IMPLIED WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE, TITLE, AND NON-INFRINGEMENT. WE DO NOT WARRANT THAT THE SOFTWARE WILL BE UNINTERRUPTED, ERROR-FREE, OR COMPLETELY SECURE.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">6. Limitation of Liability</h2>
            <p className="text-[var(--ae-text-primary)]">
              TO THE MAXIMUM EXTENT PERMITTED BY APPLICABLE LAW, IN NO EVENT SHALL {LEGAL_INFO.company.name.toUpperCase()}, ITS OFFICERS, DIRECTORS, EMPLOYEES, OR AGENTS BE LIABLE FOR ANY INDIRECT, INCIDENTAL, SPECIAL, CONSEQUENTIAL, OR PUNITIVE DAMAGES, INCLUDING WITHOUT LIMITATION, LOSS OF PROFITS, DATA, USE, GOODWILL, OR OTHER INTANGIBLE LOSSES, RESULTING FROM YOUR ACCESS TO OR USE OF OR INABILITY TO ACCESS OR USE THE SOFTWARE.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">7. Indemnification</h2>
            <p className="text-[var(--ae-text-primary)]">
              You agree to indemnify, defend, and hold harmless {LEGAL_INFO.company.name} and its officers, directors, employees, agents, and successors from and against any claims, liabilities, damages, losses, and expenses, including reasonable attorneys&apos; fees, arising out of or in any way connected with your access to or use of the Software or your violation of these Terms.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">8. Termination</h2>
            <p className="text-[var(--ae-text-primary)]">
              We may terminate or suspend your access to the Software immediately, without prior notice or liability, for any reason whatsoever, including without limitation if you breach these Terms. Upon termination, your right to use the Software will immediately cease.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">9. Governing Law</h2>
            <p className="text-[var(--ae-text-primary)]">
              These Terms shall be governed by and construed in accordance with the laws of {LEGAL_INFO.company.country}, without regard to its conflict of law provisions. Any disputes arising under or in connection with these Terms shall be subject to the exclusive jurisdiction of the courts located in {LEGAL_INFO.company.country}.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">10. Changes to Terms</h2>
            <p className="text-[var(--ae-text-primary)]">
              We reserve the right to modify or replace these Terms at any time at our sole discretion. If a revision is material, we will provide at least 30 days&apos; notice prior to any new terms taking effect. What constitutes a material change will be determined at our sole discretion. Your continued use of the Software after any such changes constitutes your acceptance of the new Terms.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-[var(--ae-text-primary)]">11. Contact Information</h2>
            <p className="text-[var(--ae-text-primary)]">
              If you have any questions about these Terms, please contact us at:
            </p>
            <p className="text-[var(--ae-text-primary)]">
              <strong>{LEGAL_INFO.company.name}</strong><br />
              Website: <a href={LEGAL_INFO.company.website} target="_blank" rel="noopener noreferrer" className="text-[var(--ae-text-primary)] underline-offset-2 hover:text-[var(--ae-text-primary)] hover:underline">{LEGAL_INFO.company.website}</a>
            </p>
          </section>
        </DocsCardContent>
      </DocsCard>

      {/* Copyright */}
      <div className="text-center pt-4 border-t border-[var(--ae-border-subtle)]">
        <p className="text-sm text-[var(--ae-text-secondary)]">
          {LEGAL_INFO.getCopyrightNotice()}
        </p>
      </div>
    </div>
  )
}
