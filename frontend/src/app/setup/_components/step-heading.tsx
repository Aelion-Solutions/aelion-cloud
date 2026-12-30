interface StepHeadingProps {
  title: string
  description: string
}

export function StepHeading({ title, description }: StepHeadingProps) {
  return (
    <div className="space-y-1">
      <h2 className="text-[1.125rem] font-medium leading-6 tracking-[-0.015em] text-[var(--ae-text-primary)]">
        {title}
      </h2>
      <p className="text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">{description}</p>
    </div>
  )
}
