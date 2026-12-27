'use client'

import * as React from 'react'
import { buildApiUrl } from '@/lib/api-url'
import { cn } from '@/lib/utils'

export type PlayerHeadSize = 'xs' | 'sm' | 'md' | 'lg'

export const PLAYER_HEAD_SIZES: Record<PlayerHeadSize, number> = {
  xs: 16,
  sm: 20,
  md: 24,
  lg: 32,
}

export interface PlayerHeadProps
  extends Omit<React.ImgHTMLAttributes<HTMLImageElement>, 'src' | 'width' | 'height'> {
  uuid?: string | null
  username?: string
  size?: PlayerHeadSize
  /** Set true when rendered without an adjacent visible username (sets accessible alt). */
  standalone?: boolean
}

const UUID_HEX_REGEX = /^[0-9a-f]{32}$/i

/**
 * Strip dashes and validate a canonical 32-hex Minecraft UUID.
 */
export function normalizePlayerUuid(uuid: string | null | undefined): string | null {
  if (!uuid) return null
  const compact = uuid.trim().replace(/-/g, '').toLowerCase()
  return UUID_HEX_REGEX.test(compact) ? compact : null
}

/**
 * Validate a standard Minecraft username (3-16 ASCII chars in [A-Za-z0-9_]).
 * Uses a pure linear character scan with zero regex backtracking.
 */
export function normalizePlayerUsername(username: string | null | undefined): string | null {
  if (!username) return null
  const trimmed = username.trim()
  if (trimmed.length < 3 || trimmed.length > 16) return null
  for (let i = 0; i < trimmed.length; i += 1) {
    const code = trimmed.charCodeAt(i)
    const ok =
      (code >= 48 && code <= 57) ||
      (code >= 65 && code <= 90) ||
      (code >= 97 && code <= 122) ||
      code === 95
    if (!ok) return null
  }
  return trimmed
}

/**
 * Deterministic Mojang skin model parity: XOR the four 32-bit words of the UUID;
 * odd LSB => Alex, even LSB => Steve.
 */
export function getDefaultSkinModel(uuid: string | null | undefined): 'steve' | 'alex' {
  const compact = normalizePlayerUuid(uuid)
  if (!compact) return 'steve'
  const w0 = Number.parseInt(compact.slice(0, 8), 16)
  const w1 = Number.parseInt(compact.slice(8, 16), 16)
  const w2 = Number.parseInt(compact.slice(16, 24), 16)
  const w3 = Number.parseInt(compact.slice(24, 32), 16)
  return ((w0 ^ w1 ^ w2 ^ w3) & 1) === 1 ? 'alex' : 'steve'
}

function svgToDataUri(svg: string): string {
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`
}

const STEVE_HEAD_SVG = svgToDataUri(
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8" shape-rendering="crispEdges">' +
    '<rect width="8" height="8" fill="#B98A68"/>' +
    '<rect x="0" y="0" width="8" height="2" fill="#2B1E14"/>' +
    '<rect x="0" y="2" width="1" height="1" fill="#2B1E14"/>' +
    '<rect x="7" y="2" width="1" height="1" fill="#2B1E14"/>' +
    '<rect x="1" y="4" width="1" height="1" fill="#FFFFFF"/>' +
    '<rect x="2" y="4" width="1" height="1" fill="#463480"/>' +
    '<rect x="5" y="4" width="1" height="1" fill="#463480"/>' +
    '<rect x="6" y="4" width="1" height="1" fill="#FFFFFF"/>' +
    '<rect x="3" y="5" width="2" height="1" fill="#9E6E4F"/>' +
    '<rect x="2" y="6" width="4" height="2" fill="#3D2618"/>' +
    '<rect x="3" y="6" width="2" height="1" fill="#8C5941"/>' +
  '</svg>',
)

const ALEX_HEAD_SVG = svgToDataUri(
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8" shape-rendering="crispEdges">' +
    '<rect width="8" height="8" fill="#F2C9A5"/>' +
    '<rect x="0" y="0" width="8" height="2" fill="#C96F28"/>' +
    '<rect x="0" y="2" width="2" height="1" fill="#C96F28"/>' +
    '<rect x="6" y="2" width="2" height="1" fill="#C96F28"/>' +
    '<rect x="0" y="3" width="1" height="1" fill="#C96F28"/>' +
    '<rect x="1" y="4" width="1" height="1" fill="#FFFFFF"/>' +
    '<rect x="2" y="4" width="1" height="1" fill="#3C7D42"/>' +
    '<rect x="5" y="4" width="1" height="1" fill="#3C7D42"/>' +
    '<rect x="6" y="4" width="1" height="1" fill="#FFFFFF"/>' +
    '<rect x="3" y="6" width="2" height="1" fill="#C97D67"/>' +
  '</svg>',
)

export function getFallbackPlayerHeadDataUri(uuid: string | null | undefined): string {
  return getDefaultSkinModel(uuid) === 'alex' ? ALEX_HEAD_SVG : STEVE_HEAD_SVG
}

/**
 * Crisp pixelated 2D Minecraft player head backed by the same-origin PNG proxy
 * (`/api/players/{uuid}/avatar?size={px}`) with deterministic Steve/Alex SVG fallback.
 */
export function PlayerHead({
  uuid,
  username,
  size = 'md',
  standalone = false,
  alt,
  className,
  onError,
  style,
  ...props
}: PlayerHeadProps) {
  const px = PLAYER_HEAD_SIZES[size]
  const normalizedUuid = normalizePlayerUuid(uuid)
  const normalizedUsername = normalizedUuid ? null : normalizePlayerUsername(username)
  const identifier = normalizedUuid ?? normalizedUsername
  const fallbackSrc = React.useMemo(() => getFallbackPlayerHeadDataUri(uuid), [uuid])
  const proxySrc = identifier
    ? buildApiUrl(`/api/players/${encodeURIComponent(identifier)}/avatar?size=${px}`)
    : null

  const [failedSrc, setFailedSrc] = React.useState<string | null>(null)
  const useFallback = !proxySrc || failedSrc === proxySrc
  const resolvedSrc = useFallback ? fallbackSrc : proxySrc
  const resolvedAlt = alt ?? (standalone ? (username ?? 'Player avatar') : '')

  const handleError = (event: React.SyntheticEvent<HTMLImageElement, Event>) => {
    if (proxySrc && failedSrc !== proxySrc) {
      setFailedSrc(proxySrc)
    }
    onError?.(event)
  }

  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src={resolvedSrc}
      alt={resolvedAlt}
      width={px}
      height={px}
      loading="lazy"
      decoding="async"
      data-slot="player-head"
      data-size={size}
      data-fallback={useFallback ? getDefaultSkinModel(uuid) : undefined}
      onError={handleError}
      style={{ imageRendering: 'pixelated', ...style }}
      className={cn('ae-player-head', className)}
      {...props}
    />
  )
}
