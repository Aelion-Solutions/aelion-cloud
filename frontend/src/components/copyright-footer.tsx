'use client'

import { useState } from 'react'
import Image from 'next/image'
import { cn } from '@/lib/utils'
import { LEGAL_INFO, VERSION_INFO, CREDITS_INFO } from '@/lib/constants'
import Link from 'next/link'
import { Info, ExternalLink, Heart, Code2 } from 'lucide-react'
import { AelionLogo } from '@/components/aelion-logo'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { Badge } from '@/components/ui/badge'
import { Separator } from '@/components/ui/separator'

interface CopyrightFooterProps {
  className?: string
  variant?: 'default' | 'minimal' | 'inline'
  showLinks?: boolean
  showInfoButton?: boolean
}

/**
 * Product information modal showing developer credits and legal information
 */
function ProductInfoModal({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useState(false)
  
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        {children}
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Code2 className="h-5 w-5 text-primary" />
            {LEGAL_INFO.productName}
          </DialogTitle>
          <DialogDescription>
            {LEGAL_INFO.tagline}
          </DialogDescription>
        </DialogHeader>
        
        <div className="space-y-4">
          {/* Version Info */}
          <div className="flex items-center gap-2">
            <Badge variant="secondary">
              v{VERSION_INFO.version}
            </Badge>
            <Badge variant="outline">
              {VERSION_INFO.label}
            </Badge>
          </div>
          
          <Separator />
          
          {/* Developer Info */}
          <div className="space-y-2">
            <h4 className="text-sm font-medium flex items-center gap-2">
              <Heart className="h-4 w-4 text-destructive" />
              Developed by
            </h4>
            <div className="flex items-center justify-between">
              <span className="text-sm text-muted-foreground">
                {CREDITS_INFO.developer.name}
              </span>
              <a
                href={CREDITS_INFO.developer.website}
                target="_blank"
                rel="noopener noreferrer"
                className="text-sm text-primary hover:underline flex items-center gap-1"
              >
                Website
                <ExternalLink className="h-3 w-3" />
              </a>
            </div>
          </div>
          
          <Separator />
          
          {/* Legal Info */}
          <div className="space-y-2">
            <h4 className="text-sm font-medium">Legal Information</h4>
            <p className="text-xs text-muted-foreground">
              {LEGAL_INFO.disclaimer}
            </p>
            <p className="text-xs text-muted-foreground italic">
              {LEGAL_INFO.trademarkNotice}
            </p>
          </div>
          
          <Separator />
          
          {/* Copyright */}
          <div className="text-center">
            <p className="text-xs text-muted-foreground">
              {LEGAL_INFO.getCopyrightNotice()}
            </p>
            <p className="text-xs text-muted-foreground mt-2 inline-flex items-center justify-center gap-2">
              <Image
                src="/brand/aelion-solutions-logo.png"
                alt="Aelion Solutions"
                width={40}
                height={40}
                className="h-10 w-10 rounded-md object-contain"
              />
              <span>
                A product of{' '}
                <a
                  href={LEGAL_INFO.company.website}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="text-primary hover:underline"
                >
                  {LEGAL_INFO.company.name}
                </a>
              </span>
            </p>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}

function ProductInfoButton() {
  return (
    <ProductInfoModal>
      <button
        className="text-muted-foreground hover:text-foreground transition-colors inline-flex items-center gap-1"
        title="About this software"
      >
        <Info className="h-3 w-3" />
      </button>
    </ProductInfoModal>
  )
}

export function CopyrightFooter({ 
  className, 
  variant = 'default',
  showLinks = false,
  showInfoButton = false,
}: CopyrightFooterProps) {
  const currentYear = new Date().getFullYear()

  if (variant === 'inline') {
    return (
      <span className={cn('text-xs text-muted-foreground inline-flex items-center gap-1', className)}>
        {LEGAL_INFO.productNameShort} © {currentYear} {LEGAL_INFO.company.name}
        {showInfoButton && <ProductInfoButton />}
      </span>
    )
  }

  if (variant === 'minimal') {
    return (
      <div className={cn('flex flex-col items-center gap-3 py-2', className)}>
        <AelionLogo size="sm" variant="wordmark" />
        <p className="text-xs text-muted-foreground flex items-center gap-1.5">
          {LEGAL_INFO.productNameShort} © {currentYear} {LEGAL_INFO.company.name}
          {showInfoButton && <ProductInfoButton />}
        </p>
      </div>
    )
  }

  return (
    <footer className={cn('border-t border-border/50 py-4 mt-auto', className)}>
      <div className="container mx-auto px-4">
        <div className="flex flex-col sm:flex-row items-center justify-between gap-3 text-xs text-muted-foreground">
          <div className="flex flex-col items-center sm:items-start gap-3">
            <AelionLogo size="sm" variant="wordmark" />
            <p className="flex items-center gap-1.5">
              {LEGAL_INFO.productNameShort} © {currentYear} {LEGAL_INFO.company.name}. All rights reserved.
              {showInfoButton && <ProductInfoButton />}
            </p>
          </div>
          {showLinks && (
            <div className="flex items-center gap-4">
              <Link 
                href="/docs" 
                className="hover:text-foreground transition-colors"
              >
                Documentation
              </Link>
              <span className="text-muted-foreground/50">•</span>
              <a 
                href={LEGAL_INFO.company.website}
                target="_blank" 
                rel="noopener noreferrer"
                className="hover:text-foreground transition-colors"
              >
                {LEGAL_INFO.company.shortName}
              </a>
            </div>
          )}
        </div>
      </div>
    </footer>
  )
}

export { ProductInfoModal }
export default CopyrightFooter
