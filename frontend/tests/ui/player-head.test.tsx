import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import {
  PLAYER_HEAD_SIZES,
  PlayerHead,
  getDefaultSkinModel,
  getFallbackPlayerHeadDataUri,
  normalizePlayerUuid,
} from '@/ui'

const STEVE_UUID = '00000000-0000-0000-0000-000000000000'
const ALEX_UUID = '00000000-0000-0000-0000-000000000001'

describe('PlayerHead', () => {
  it('normalizes dashed and undashed UUIDs and rejects invalid values', () => {
    expect(normalizePlayerUuid('069a79f4-44e9-4726-a5be-fca90e38aaf5')).toBe(
      '069a79f444e94726a5befca90e38aaf5',
    )
    expect(normalizePlayerUuid('069A79F444E94726A5BEFCA90E38AAF5')).toBe(
      '069a79f444e94726a5befca90e38aaf5',
    )
    expect(normalizePlayerUuid('not-a-uuid')).toBeNull()
    expect(normalizePlayerUuid('')).toBeNull()
    expect(normalizePlayerUuid(null)).toBeNull()
  })

  it('computes deterministic Steve vs Alex skin parity from UUID', () => {
    expect(getDefaultSkinModel(STEVE_UUID)).toBe('steve')
    expect(getDefaultSkinModel(ALEX_UUID)).toBe('alex')
    expect(getDefaultSkinModel(undefined)).toBe('steve')

    const steveUri = getFallbackPlayerHeadDataUri(STEVE_UUID)
    const alexUri = getFallbackPlayerHeadDataUri(ALEX_UUID)
    expect(steveUri).toMatch(/^data:image\/svg\+xml;charset=utf-8,/)
    expect(alexUri).toMatch(/^data:image\/svg\+xml;charset=utf-8,/)
    expect(steveUri).not.toBe(alexUri)
  })

  it('renders crisp pixelated avatar img pointing to same-origin proxy for all 4 sizes', () => {
    const sizes = ['xs', 'sm', 'md', 'lg'] as const
    render(
      <div>
        {sizes.map((size) => (
          <PlayerHead
            key={size}
            uuid={ALEX_UUID}
            username="AlexPvP"
            size={size}
            standalone
          />
        ))}
      </div>,
    )

    const imgs = screen.getAllByRole('img', { name: 'AlexPvP' })
    expect(imgs).toHaveLength(4)

    sizes.forEach((size, idx) => {
      const px = PLAYER_HEAD_SIZES[size]
      const img = imgs[idx]
      expect(img).toHaveAttribute('src', `/api/players/00000000000000000000000000000001/avatar?size=${px}`)
      expect(img).toHaveAttribute('width', String(px))
      expect(img).toHaveAttribute('height', String(px))
      expect(img).toHaveAttribute('loading', 'lazy')
      expect(img).toHaveAttribute('decoding', 'async')
      expect(img.className).toContain('ae-player-head')
      expect(img.getAttribute('style')).toContain('image-rendering: pixelated')
    })
  })

  it('switches to deterministic inline SVG fallback on image load error and notifies caller', () => {
    const onError = vi.fn()
    render(<PlayerHead uuid={ALEX_UUID} username="NoraMC" size="sm" standalone onError={onError} />)

    const img = screen.getByRole('img', { name: 'NoraMC' })
    expect(img.getAttribute('src')).toBe('/api/players/00000000000000000000000000000001/avatar?size=20')

    fireEvent.error(img)
    expect(onError).toHaveBeenCalledTimes(1)
    expect(img).toHaveAttribute('data-fallback', 'alex')
    expect(img.getAttribute('src')).toBe(getFallbackPlayerHeadDataUri(ALEX_UUID))
  })

  it('resolves by username via same-origin proxy when uuid is missing and username is valid', () => {
    const { container } = render(<PlayerHead uuid={null} username="Variiuz" size="xs" />)
    const img = container.querySelector('img')
    expect(img).not.toBeNull()
    expect(img).toHaveAttribute('alt', '')
    expect(img).not.toHaveAttribute('data-fallback')
    expect(img?.getAttribute('src')).toBe('/api/players/Variiuz/avatar?size=16')

    fireEvent.error(img!)
    expect(img).toHaveAttribute('data-fallback', 'steve')
    expect(img?.getAttribute('src')).toBe(getFallbackPlayerHeadDataUri(null))
  })

  it('uses fallback immediately when uuid is missing and username is absent or invalid', () => {
    const { container } = render(<PlayerHead uuid={null} username="bad-name!" />)
    const img = container.querySelector('img')
    expect(img).not.toBeNull()
    expect(img).toHaveAttribute('alt', '')
    expect(img).toHaveAttribute('data-fallback', 'steve')
    expect(img?.getAttribute('src')).toBe(getFallbackPlayerHeadDataUri(null))
  })
})
