import { Check } from 'lucide-react'
import { cn } from '@/lib/utils'

export const WIZARD_STEPS = [
  { id: 'connect', title: 'Connect' },
  { id: 'account', title: 'Account' },
  { id: 'panel', title: 'Panel' },
] as const

export type WizardStepId = (typeof WIZARD_STEPS)[number]['id']

interface SetupStepperProps {
  currentStep: WizardStepId | 'complete'
  onSelect: (step: WizardStepId) => void
  disabled?: boolean
}

export function SetupStepper({ currentStep, onSelect, disabled = false }: SetupStepperProps) {
  const found = WIZARD_STEPS.findIndex((step) => step.id === currentStep)
  const currentIndex = found === -1 ? WIZARD_STEPS.length : found

  return (
    <nav aria-label="Setup steps">
      <ol className="flex items-center">
        {WIZARD_STEPS.map((step, index) => {
          const isActive = index === currentIndex
          const isPast = index < currentIndex
          const canGoBack = isPast && currentStep !== 'complete' && !disabled

          return (
            <li
              key={step.id}
              aria-current={isActive ? 'step' : undefined}
              className={cn('flex items-center', index > 0 && 'flex-1')}
            >
              {index > 0 ? (
                <span
                  aria-hidden="true"
                  className={cn(
                    'mx-3 h-px flex-1',
                    isActive || isPast
                      ? 'bg-[var(--ae-status-live)]'
                      : 'bg-[var(--ae-border-control)]',
                  )}
                />
              ) : null}
              <button
                type="button"
                disabled={!canGoBack}
                onClick={() => onSelect(step.id)}
                className="ae-hit-target group flex items-center gap-2 rounded-[var(--ae-radius-sm)] disabled:cursor-default"
              >
                <span
                  className={cn(
                    'flex h-6 w-6 shrink-0 items-center justify-center rounded-full border text-[0.75rem] font-medium leading-none tabular-nums',
                    isActive &&
                      'border-[var(--ae-accent)] bg-[var(--ae-accent-soft)] text-[var(--ae-accent-soft-fg)]',
                    isPast &&
                      'border-transparent bg-[var(--ae-status-live-soft)] text-[var(--ae-status-live-soft-fg)]',
                    !isActive &&
                      !isPast &&
                      'border-[var(--ae-border-control)] text-[var(--ae-text-muted)]',
                  )}
                >
                  {isPast ? <Check size={13} strokeWidth={2} aria-hidden="true" /> : index + 1}
                </span>
                <span
                  className={cn(
                    'text-[0.8125rem] font-medium leading-none',
                    isActive ? 'text-[var(--ae-text-primary)]' : 'text-[var(--ae-text-muted)]',
                    canGoBack && 'group-hover:text-[var(--ae-text-primary)]',
                  )}
                >
                  {step.title}
                  {isPast ? <span className="sr-only"> (done)</span> : null}
                </span>
              </button>
            </li>
          )
        })}
      </ol>
    </nav>
  )
}
