'use client'

import Image from 'next/image'
import { cn } from '@/lib/utils'
import { PRODUCT_SLOGAN } from '@aelion/shared'

export interface AelionLogoProps {
  className?: string
  size?: 'sm' | 'md' | 'lg' | 'xl'
  variant?: 'full' | 'icon' | 'text' | 'wordmark'
  showSlogan?: boolean
}

const sizes = {
  sm: { icon: 24, text: 'text-lg', slogan: 'text-xs', wordmarkH: 28 },
  md: { icon: 32, text: 'text-xl', slogan: 'text-sm', wordmarkH: 36 },
  lg: { icon: 48, text: 'text-3xl', slogan: 'text-base', wordmarkH: 44 },
  xl: { icon: 64, text: 'text-4xl', slogan: 'text-lg', wordmarkH: 48 },
}

const WORDMARK_ASPECT = 389 / 135

function AelionIcon({ size = 32, className }: { size?: number; className?: string }) {
  return (
    <>
      <Image
        src="/logo-light.svg"
        alt="Aelion Cloud"
        width={size}
        height={size}
        className={cn('shrink-0 object-contain dark:hidden', className)}
        unoptimized
      />
      <Image
        src="/logo.svg"
        alt="Aelion Cloud"
        width={size}
        height={size}
        className={cn('hidden shrink-0 object-contain dark:block', className)}
        unoptimized
      />
    </>
  )
}

function AelionWordmark({ height, className }: { height: number; className?: string }) {
  const width = Math.round(height * WORDMARK_ASPECT)
  return (
    <>
      <Image
        src="/logo-wordmark-light.svg"
        alt="Aelion Cloud"
        width={width}
        height={height}
        className={cn('shrink-0 object-contain dark:hidden', className)}
        unoptimized
      />
      <Image
        src="/logo-wordmark.svg"
        alt="Aelion Cloud"
        width={width}
        height={height}
        className={cn('hidden shrink-0 object-contain dark:block', className)}
        unoptimized
      />
    </>
  )
}

export function AelionLogo({
  className,
  size = 'md',
  variant = 'full',
  showSlogan = false,
}: AelionLogoProps) {
  const sizeConfig = sizes[size]

  if (variant === 'icon') {
    return (
      <div className={cn('inline-flex items-center', className)}>
        <AelionIcon size={sizeConfig.icon} />
      </div>
    )
  }

  if (variant === 'wordmark') {
    return (
      <div className={cn('inline-flex items-center', className)}>
        <AelionWordmark height={sizeConfig.wordmarkH} />
      </div>
    )
  }

  if (variant === 'text') {
    return (
      <div className={cn('inline-flex flex-col', className)}>
        <span className={cn('font-bold tracking-tight', sizeConfig.text)}>
          Aelion Cloud
        </span>
        {showSlogan && (
          <span className={cn('text-muted-foreground', sizeConfig.slogan)}>
            {PRODUCT_SLOGAN}
          </span>
        )}
      </div>
    )
  }

  return (
    <div className={cn('inline-flex items-center gap-2', className)}>
      <AelionIcon size={sizeConfig.icon} />
      <div className="flex flex-col">
        <span className={cn('font-bold tracking-tight leading-none', sizeConfig.text)}>
          Aelion Cloud
        </span>
        {showSlogan && (
          <span className={cn('text-muted-foreground leading-none mt-0.5', sizeConfig.slogan)}>
            {PRODUCT_SLOGAN}
          </span>
        )}
      </div>
    </div>
  )
}
