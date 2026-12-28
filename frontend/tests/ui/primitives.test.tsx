import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { Server, Shield } from 'lucide-react'
import {
  ActionButton,
  CheckboxControl,
  Divider,
  Field,
  Keycap,
  ResourceSlider,
  SelectField,
  Sightline,
  StatusMark,
  SwitchControl,
  Tag,
  TextAreaField,
  VantageIcon,
  VantageTooltip,
  ViewModeToggle,
} from '@/ui'
import vantagePlugin from '../../eslint/vantage-rules.mjs'

describe('@/ui primitives', () => {
  it('renders ActionButton across variants, sizes, loading, icons, and asChild', () => {
    const onClick = vi.fn()
    const { rerender } = render(
      <ActionButton
        variant="primary"
        size="md"
        leadingIcon={<Server size={16} strokeWidth={1.5} />}
        trailingIcon={<Shield size={16} strokeWidth={1.5} />}
        onClick={onClick}
      >
        Start server
      </ActionButton>,
    )

    const btn = screen.getByRole('button', { name: 'Start server' })
    expect(btn).toHaveAttribute('data-variant', 'primary')
    expect(btn).toHaveAttribute('data-size', 'md')
    expect(btn.className).toContain('ae-hit-target')
    expect(btn.className).not.toContain('transition-all')
    fireEvent.click(btn)
    expect(onClick).toHaveBeenCalledTimes(1)

    rerender(
      <ActionButton variant="danger" size="sm" loading>
        Delete server
      </ActionButton>,
    )
    const loadingBtn = screen.getByRole('button', { name: 'Delete server' })
    expect(loadingBtn).toBeDisabled()
    expect(loadingBtn).toHaveAttribute('aria-busy', 'true')

    rerender(
      <ActionButton variant="ghost" size="icon" asChild>
        <a href="https://docs.example.com">Docs</a>
      </ActionButton>,
    )
    const link = screen.getByRole('link', { name: 'Docs' })
    expect(link).toHaveAttribute('data-variant', 'ghost')
    expect(link).toHaveAttribute('data-size', 'icon')

    rerender(<ActionButton variant="secondary">Secondary</ActionButton>)
    expect(screen.getByRole('button', { name: 'Secondary' })).toHaveAttribute('data-variant', 'secondary')

    rerender(<ActionButton variant="outline">Outline</ActionButton>)
    expect(screen.getByRole('button', { name: 'Outline' })).toHaveAttribute('data-variant', 'outline')

    rerender(<ActionButton variant="danger-outline">Danger Outline</ActionButton>)
    expect(screen.getByRole('button', { name: 'Danger Outline' })).toHaveAttribute('data-variant', 'danger-outline')

    rerender(<ActionButton variant="accent">Accent</ActionButton>)
    expect(screen.getByRole('button', { name: 'Accent' })).toHaveAttribute('data-variant', 'accent')
  })

  it('renders Field and TextAreaField with label, hint, error, and adornments', () => {
    const { rerender } = render(
      <Field
        label="Server name"
        required
        hint="Lowercase letters and hyphens"
        leadingAdornment={<span>#</span>}
        trailingAdornment={<span>MC</span>}
        placeholder="lobby-01"
      />,
    )

    const input = screen.getByLabelText(/Server name/)
    expect(input).toHaveAttribute('aria-describedby')
    expect(screen.getByText('Lowercase letters and hyphens')).toBeInTheDocument()

    rerender(<Field label="Server name" error="Name is already in use" />)
    expect(screen.getByRole('alert')).toHaveTextContent('Name is already in use')
    expect(screen.getByLabelText('Server name')).toHaveAttribute('aria-invalid', 'true')

    rerender(
      <TextAreaField
        label="Startup flags"
        required
        hint="One JVM argument per line"
        placeholder="-XX:+UseG1GC"
      />,
    )
    expect(screen.getByLabelText(/Startup flags/)).toBeInTheDocument()
    expect(screen.getByText('One JVM argument per line')).toBeInTheDocument()

    rerender(<TextAreaField label="Startup flags" error="Invalid flag syntax" />)
    expect(screen.getByRole('alert')).toHaveTextContent('Invalid flag syntax')
  })

  it('renders SelectField with label, placeholder, hint, and error state', () => {
    const onValueChange = vi.fn()
    const { rerender } = render(
      <SelectField
        label="Node region"
        required
        hint="Select deployment region"
        value="eu-central"
        onValueChange={onValueChange}
        options={[
          { value: 'eu-central', label: 'eu-central-01' },
          { value: 'us-east', label: 'us-east-01', disabled: true },
        ]}
      />,
    )

    const trigger = screen.getByRole('combobox')
    expect(trigger).toHaveTextContent('eu-central-01')
    expect(screen.getByText('Select deployment region')).toBeInTheDocument()

    rerender(
      <SelectField
        label="Node region"
        value="eu-central"
        onValueChange={onValueChange}
        error="Node region is required"
        options={[{ value: 'eu-central', label: 'eu-central-01' }]}
      />,
    )
    expect(screen.getByRole('alert')).toHaveTextContent('Node region is required')
    expect(screen.getByRole('combobox')).toHaveAttribute('aria-invalid', 'true')
  })

  it('renders SwitchControl and CheckboxControl both labeled and standalone', () => {
    const onSwitch = vi.fn()
    const onCheck = vi.fn()
    const { rerender } = render(
      <>
        <SwitchControl
          label="Auto-restart"
          description="Restart crashed instances automatically"
          checked={false}
          onCheckedChange={onSwitch}
        />
        <CheckboxControl
          label="Accept EULA"
          description="Required for Paper servers"
          checked={false}
          onCheckedChange={onCheck}
        />
      </>,
    )

    fireEvent.click(screen.getByRole('switch'))
    expect(onSwitch).toHaveBeenCalledWith(true)

    fireEvent.click(screen.getByRole('checkbox'))
    expect(onCheck).toHaveBeenCalledWith(true)

    rerender(
      <>
        <SwitchControl aria-label="Standalone switch" checked />
        <CheckboxControl aria-label="Standalone check" checked="indeterminate" />
      </>,
    )
    expect(screen.getByRole('switch', { name: 'Standalone switch' })).toHaveAttribute(
      'data-state',
      'checked',
    )
    expect(screen.getByRole('checkbox', { name: 'Standalone check' })).toHaveAttribute(
      'data-state',
      'indeterminate',
    )
  })

  it('renders ResourceSlider, clamps numeric input, handles presets, over-allocation, and errors', () => {
    const onChange = vi.fn()
    const { rerender } = render(
      <ResourceSlider
        label="Memory"
        value={2048}
        onChange={onChange}
        min={512}
        max={8192}
        step={256}
        unit="MiB"
        showAvailable
        available={4096}
        description="Allocated heap size"
        presets={[
          { label: '1 GiB', value: 1024 },
          { label: '4 GiB', value: 4096 },
        ]}
      />,
    )

    expect(screen.getByText('4096MiB available')).toBeInTheDocument()
    expect(screen.getByText('Allocated heap size')).toBeInTheDocument()

    // Click preset
    fireEvent.click(screen.getByRole('button', { name: '4 GiB' }))
    expect(onChange).toHaveBeenCalledWith(4096)

    // Keyboard step on Radix slider thumb exercises handleSliderChange
    const slider = screen.getByRole('slider', { name: 'Memory' })
    fireEvent.keyDown(slider, { key: 'ArrowRight' })
    expect(onChange).toHaveBeenCalledWith(2304)

    // Edit input beyond max -> clamps to 8192 on Enter
    const numInput = screen.getByRole('spinbutton', { name: 'Memory' })
    fireEvent.focus(numInput)
    fireEvent.change(numInput, { target: { value: '99999' } })
    fireEvent.keyDown(numInput, { key: 'Enter' })
    expect(onChange).toHaveBeenCalledWith(8192)

    // Invalid input -> reverts to current value
    fireEvent.focus(numInput)
    fireEvent.change(numInput, { target: { value: '' } })
    fireEvent.blur(numInput)
    expect(onChange).toHaveBeenCalledWith(2048)

    // Over-allocated + error state
    rerender(
      <ResourceSlider
        label="Memory"
        value={6144}
        onChange={onChange}
        min={512}
        max={8192}
        step={0.5}
        showAvailable
        available={4096}
        formatValue={(v) => `${(v / 1024).toFixed(1)} GiB`}
        error="Exceeds available node memory"
      />,
    )
    expect(screen.getByText('4.0 GiB available')).toBeInTheDocument()
    expect(screen.getByRole('alert')).toHaveTextContent('Exceeds available node memory')
  })

  it('renders StatusMark as pure semantic colored text across all 5 tones with zero dot or container box', () => {
    const tones = ['live', 'warn', 'fault', 'active', 'neutral'] as const
    const expectedToneClass: Record<(typeof tones)[number], string> = {
      live: 'text-[var(--ae-status-live)]',
      warn: 'text-[var(--ae-status-warn)]',
      fault: 'text-[var(--ae-status-fault)]',
      active: 'text-[var(--ae-status-active)]',
      neutral: 'text-[var(--ae-text-muted)]',
    }

    render(
      <div>
        {tones.map((tone) => (
          <StatusMark key={`inline-${tone}`} tone={tone} label={`Inline ${tone}`} />
        ))}
        {tones.map((tone) => (
          <StatusMark key={`tag-${tone}`} tone={tone} variant="tag" label={`Tag ${tone}`} />
        ))}
        <StatusMark tone="live" variant="tag" />
      </div>,
    )

    for (const tone of tones) {
      const inline = screen.getByText(`Inline ${tone}`).closest('[data-slot="status-mark"]')!
      const tag = screen.getByText(`Tag ${tone}`).closest('[data-slot="status-mark"]')!
      expect(inline).toHaveAttribute('data-tone', tone)
      expect(tag).toHaveAttribute('data-tone', tone)
      expect(inline.className).toContain(expectedToneClass[tone])
      expect(tag.className).toContain(expectedToneClass[tone])
      // Pure colored text: zero SVG dots/glyphs, zero background box, zero border
      expect(inline.querySelector('svg')).toBeNull()
      expect(tag.querySelector('svg')).toBeNull()
      expect(tag.className).not.toContain('bg-[')
      expect(tag.className).not.toContain('border')
      expect(tag.className).not.toContain('rounded-full')
    }
  })

  it('renders ViewModeToggle and switches between list and cards modes', () => {
    const onChange = vi.fn()
    const { rerender } = render(<ViewModeToggle value="list" onChange={onChange} />)

    const listBtn = screen.getByRole('button', { name: 'List view' })
    const cardsBtn = screen.getByRole('button', { name: 'Grid view' })
    expect(listBtn).toHaveAttribute('aria-pressed', 'true')
    expect(cardsBtn).toHaveAttribute('aria-pressed', 'false')

    fireEvent.click(cardsBtn)
    expect(onChange).toHaveBeenCalledWith('cards')

    rerender(<ViewModeToggle value="cards" onChange={onChange} />)
    expect(screen.getByRole('button', { name: 'Grid view' })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('button', { name: 'List view' })).toHaveAttribute('aria-pressed', 'false')
  })

  it('renders Sightline, Keycap, Tag, Divider, VantageIcon, and VantageTooltip cleanly', () => {
    render(
      <div>
        <Sightline orientation="horizontal" tone="accent" active data-testid="sl-h" />
        <Sightline orientation="horizontal" tone="accent" active={false} data-testid="sl-h-inactive" />
        <Sightline orientation="horizontal" tone="accent" data-testid="sl-h-default" />
        <Sightline orientation="vertical" tone="fault" data-testid="sl-v" />
        <Sightline orientation="status-line" tone="live" data-testid="sl-s" />
        <Keycap>⌘K</Keycap>
        <Tag tone="mono">Paper 1.21.4</Tag>
        <Tag tone="accent">Iris</Tag>
        <Divider orientation="horizontal" decorative={false} />
        <Divider orientation="vertical" emphasis="control" />
        <VantageIcon icon={Server} size="default" tone="secondary" label="Fleet server" />
        <VantageIcon icon={Shield} size="dock" tone="muted" />
        <VantageTooltip content="Restart instance">
          <button type="button">Hover me</button>
        </VantageTooltip>
      </div>,
    )

    expect(screen.getByTestId('sl-h').className).toContain('ae-sightline')
    expect(screen.getByTestId('sl-h')).toHaveAttribute('data-active', 'true')
    expect(screen.getByTestId('sl-h-inactive')).toHaveAttribute('data-active', 'false')
    expect(screen.getByTestId('sl-h-default')).not.toHaveAttribute('data-active')
    expect(screen.getByTestId('sl-v').className).toContain('ae-sightline-vertical')
    expect(screen.getByTestId('sl-s').className).toContain('ae-status-line')
    expect(screen.getByText('⌘K').tagName).toBe('KBD')
    const paperTag = screen.getByText('Paper 1.21.4')
    expect(paperTag.className).toContain('rounded-[var(--ae-radius-sm)]')
    expect(paperTag.className).not.toContain('rounded-full')
    expect(screen.getByRole('separator')).toHaveAttribute('aria-orientation', 'horizontal')
    expect(screen.getByRole('img', { name: 'Fleet server' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Hover me' })).toBeInTheDocument()
  })

  it('enforces all 4 custom ESLint vantage rules against violations and allows compliant classes', () => {
    const runRule = (ruleName: keyof typeof vantagePlugin.rules, literal: string) => {
      const reported: string[] = []
      const visitor = vantagePlugin.rules[ruleName].create({
        report: ({ messageId }: { messageId: string }) => reported.push(messageId),
      })
      visitor.Literal({ value: literal })
      return reported
    }

    expect(runRule('no-transition-all', 'px-2 hover:transition-all duration-150')).toEqual([
      'avoidTransitionAll',
    ])
    expect(
      runRule('no-transition-all', 'px-2 transition-[color,background-color] duration-150'),
    ).toEqual([])

    expect(runRule('no-bold-headings', 'text-lg md:font-bold')).toEqual(['avoidBoldWeight'])
    expect(runRule('no-bold-headings', 'text-lg font-medium')).toEqual([])

    expect(runRule('no-uppercase-tracked', 'text-xs uppercase tracking-wider')).toEqual([
      'avoidUppercaseTracked',
    ])
    expect(runRule('no-uppercase-tracked', 'text-xs font-medium')).toEqual([])

    expect(runRule('no-hardcoded-tailwind-hues', 'hover:dark:bg-purple-500/80 text-white')).toEqual([
      'avoidHardcodedHue',
    ])
    expect(runRule('no-hardcoded-tailwind-hues', 'bg-[var(--ae-accent)]')).toEqual([])
  })
})
