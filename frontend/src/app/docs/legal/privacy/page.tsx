'use client'

import { Card, CardContent } from '@/components/ui/card'
import { LEGAL_INFO } from '@/lib/constants'
import { Shield, ArrowLeft } from 'lucide-react'
import Link from 'next/link'
import { Button } from '@/components/ui/button'

export default function PrivacyPolicyPage() {
  const lastUpdated = 'November 30, 2025'
  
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
          <Shield className="h-8 w-8 text-muted-foreground" />
          <h1 className="text-3xl font-bold text-foreground">Privacy Policy</h1>
        </div>
        <p className="text-muted-foreground">
          Last updated: {lastUpdated}
        </p>
      </div>

      <Card className="border-border bg-card">
        <CardContent className="prose prose-invert max-w-none pt-6">
          <section className="space-y-4">
            <div className="p-4 rounded-lg bg-muted/60 border border-border mb-6">
              <p className="text-foreground/90 text-sm">
                <strong>Note:</strong> This Privacy Policy describes how the {LEGAL_INFO.productName} software handles data. 
                The operator of this specific instance may have additional privacy practices. Contact your instance 
                administrator for operator-specific privacy information.
              </p>
            </div>
            
            <h2 className="text-xl font-semibold text-foreground">1. Introduction</h2>
            <p className="text-foreground/90">
              This Privacy Policy explains how {LEGAL_INFO.productName}, developed by {LEGAL_INFO.company.name} (&quot;the Software Vendor&quot;), 
              collects, uses, and safeguards information. This policy covers the software&apos;s built-in data handling. 
              The operator running this instance (&quot;the Operator&quot;) is responsible for their own data practices and compliance with applicable laws.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-foreground">2. Information We Collect</h2>
            <p className="text-foreground/90">
              We may collect information about you in a variety of ways:
            </p>
            
            <h3 className="text-lg font-medium text-foreground mt-4">2.1 Personal Data</h3>
            <p className="text-foreground/90">
              When you register for an account, we collect:
            </p>
            <ul className="list-disc pl-6 text-foreground/90 space-y-2">
              <li>Username and display name</li>
              <li>Email address</li>
              <li>Encrypted password (hashed, never stored in plain text)</li>
              <li>Account preferences and settings</li>
            </ul>

            <h3 className="text-lg font-medium text-foreground mt-4">2.2 Technical Data</h3>
            <p className="text-foreground/90">
              When you use the Software, we may automatically collect:
            </p>
            <ul className="list-disc pl-6 text-foreground/90 space-y-2">
              <li>IP address and approximate location</li>
              <li>Browser type and version</li>
              <li>Operating system information</li>
              <li>Access times and dates</li>
              <li>Pages viewed and actions taken within the Software</li>
            </ul>

            <h3 className="text-lg font-medium text-foreground mt-4">2.3 Server Management Data</h3>
            <p className="text-foreground/90">
              In the course of managing servers through the Software, we may process:
            </p>
            <ul className="list-disc pl-6 text-foreground/90 space-y-2">
              <li>Server configuration details</li>
              <li>Server console logs and output</li>
              <li>File system data for managed servers</li>
              <li>Performance metrics and resource usage</li>
            </ul>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-foreground">3. How We Use Your Information</h2>
            <p className="text-foreground/90">
              We use the information we collect to:
            </p>
            <ul className="list-disc pl-6 text-foreground/90 space-y-2">
              <li>Provide, operate, and maintain the Software</li>
              <li>Improve, personalize, and expand the Software</li>
              <li>Understand and analyze how you use the Software</li>
              <li>Develop new products, services, features, and functionality</li>
              <li>Communicate with you for customer service, updates, and promotional purposes</li>
              <li>Process transactions and send related information</li>
              <li>Detect, prevent, and address technical issues and security breaches</li>
              <li>Comply with legal obligations</li>
            </ul>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-foreground">4. Data Storage and Security</h2>
            <p className="text-foreground/90">
              We implement appropriate technical and organizational security measures to protect your personal information against unauthorized access, alteration, disclosure, or destruction. These measures include:
            </p>
            <ul className="list-disc pl-6 text-foreground/90 space-y-2">
              <li>Encryption of sensitive data in transit and at rest</li>
              <li>Secure password hashing using industry-standard algorithms</li>
              <li>Regular security assessments and updates</li>
              <li>Access controls and authentication mechanisms</li>
              <li>Secure token-based session management</li>
            </ul>
            <p className="text-foreground/90 mt-4">
              However, no method of transmission over the Internet or method of electronic storage is 100% secure. While we strive to use commercially acceptable means to protect your personal information, we cannot guarantee its absolute security.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-foreground">5. Data Retention</h2>
            <p className="text-foreground/90">
              We retain your personal information only for as long as necessary to fulfill the purposes for which it was collected, including to satisfy any legal, accounting, or reporting requirements. Upon request for account deletion, we will remove your personal data within 30 days, except where retention is required by law.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-foreground">6. Disclosure of Your Information</h2>
            <p className="text-foreground/90">
              We may share your information in the following situations:
            </p>
            <ul className="list-disc pl-6 text-foreground/90 space-y-2">
              <li><strong>Legal Requirements:</strong> If required to do so by law or in response to valid requests by public authorities</li>
              <li><strong>Business Transfers:</strong> In connection with any merger, sale of company assets, financing, or acquisition</li>
              <li><strong>With Your Consent:</strong> We may disclose your personal information for any other purpose with your consent</li>
              <li><strong>Service Providers:</strong> We may share information with third-party vendors who assist us in operating the Software</li>
            </ul>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-foreground">7. Your Data Protection Rights</h2>
            <p className="text-foreground/90">
              Depending on your location, you may have the following rights regarding your personal data:
            </p>
            <ul className="list-disc pl-6 text-foreground/90 space-y-2">
              <li><strong>Right to Access:</strong> Request copies of your personal data</li>
              <li><strong>Right to Rectification:</strong> Request correction of inaccurate personal data</li>
              <li><strong>Right to Erasure:</strong> Request deletion of your personal data</li>
              <li><strong>Right to Restrict Processing:</strong> Request restriction of processing of your personal data</li>
              <li><strong>Right to Data Portability:</strong> Request transfer of your data to another organization</li>
              <li><strong>Right to Object:</strong> Object to our processing of your personal data</li>
            </ul>
            <p className="text-foreground/90 mt-4">
              To exercise any of these rights, please contact us using the information provided below.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-foreground">8. Cookies and Tracking Technologies</h2>
            <p className="text-foreground/90">
              The Software uses cookies and similar tracking technologies to enhance your experience. These may include:
            </p>
            <ul className="list-disc pl-6 text-foreground/90 space-y-2">
              <li><strong>Essential Cookies:</strong> Required for the Software to function properly (authentication, security)</li>
              <li><strong>Preference Cookies:</strong> Remember your settings and preferences</li>
              <li><strong>Analytics Cookies:</strong> Help us understand how users interact with the Software</li>
            </ul>
            <p className="text-foreground/90 mt-4">
              You can control cookies through your browser settings. However, disabling certain cookies may affect the functionality of the Software.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-foreground">9. Children&apos;s Privacy</h2>
            <p className="text-foreground/90">
              The Software is not intended for use by children under the age of 16. We do not knowingly collect personal information from children under 16. If we become aware that we have collected personal data from a child under 16 without verification of parental consent, we will take steps to remove that information from our servers.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-foreground">10. International Data Transfers</h2>
            <p className="text-foreground/90">
              Your information may be transferred to and maintained on computers located outside of your state, province, country, or other governmental jurisdiction where the data protection laws may differ from those in your jurisdiction. By using the Software, you consent to such transfers.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-foreground">11. Changes to This Privacy Policy</h2>
            <p className="text-foreground/90">
              We may update this Privacy Policy from time to time. We will notify you of any changes by posting the new Privacy Policy on this page and updating the &quot;Last updated&quot; date. You are advised to review this Privacy Policy periodically for any changes.
            </p>
          </section>

          <section className="space-y-4 mt-8">
            <h2 className="text-xl font-semibold text-foreground">12. Contact Us</h2>
            <p className="text-foreground/90">
              If you have any questions about this Privacy Policy, please contact us at:
            </p>
            <p className="text-foreground/90">
              <strong>{LEGAL_INFO.company.name}</strong><br />
              Website: <a href={LEGAL_INFO.company.website} target="_blank" rel="noopener noreferrer" className="text-foreground/90 underline-offset-2 hover:text-foreground hover:underline">{LEGAL_INFO.company.website}</a>
            </p>
          </section>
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
