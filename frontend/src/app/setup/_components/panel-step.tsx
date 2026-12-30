import { useState } from 'react'
import { ChevronDown } from 'lucide-react'
import { Field, InlineNotice, SwitchControl } from '@/ui'
import { getSetupUrlWarnings } from '@/lib/setup-url-warnings'
import { cn } from '@/lib/utils'
import type { SetupData } from '@/types/setup'
import {
  LOGIN_ATTEMPTS_RANGE,
  SESSION_TIMEOUT_RANGE,
  type SetupErrors,
} from './setup-validation'
import { StepHeading } from './step-heading'

interface PanelStepProps {
  formData: Pick<
    SetupData,
    | 'siteName'
    | 'siteDescription'
    | 'backendUrl'
    | 'twoFactorEnabled'
    | 'sessionTimeout'
    | 'maxLoginAttempts'
  >
  updateFormData: (data: Partial<SetupData>) => void
  errors: SetupErrors
}

export function PanelStep({ formData, updateFormData, errors }: PanelStepProps) {
  const [showMore, setShowMore] = useState(false)
  const warnings = getSetupUrlWarnings(formData.backendUrl.trim())
  // A hidden field with an error would leave the button without a visible reason.
  const isExpanded = showMore || Boolean(errors.sessionTimeout || errors.maxLoginAttempts)

  return (
    <div className="space-y-5">
      <StepHeading
        title="Set up your panel"
        description="You can change all of this later in the panel settings."
      />

      <div className="space-y-4">
        <Field
          id="siteName"
          label="Name"
          hint="Shown at the top of the panel and on the sign-in page"
          autoFocus
          value={formData.siteName}
          onChange={(e) => updateFormData({ siteName: e.target.value })}
          error={errors.siteName}
        />

        <div className="space-y-2">
          <Field
            id="panelUrl"
            label="Address"
            type="url"
            inputMode="url"
            autoCapitalize="none"
            spellCheck={false}
            placeholder="https://panel.example.com"
            hint="Where you and your nodes reach this panel. Usually already right."
            value={formData.backendUrl}
            onChange={(e) =>
              updateFormData({ frontendUrl: e.target.value, backendUrl: e.target.value })
            }
            error={errors.backendUrl}
          />
          {warnings.map((warning) => (
            <InlineNotice
              key={warning}
              tone="warn"
              title="Check this address"
              description={warning}
            />
          ))}
        </div>

        <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-3">
          <SwitchControl
            id="twoFactorEnabled"
            label="Require two-factor sign-in"
            description="Everyone needs a code from an authenticator app. You set yours up after the first sign-in."
            checked={formData.twoFactorEnabled}
            onCheckedChange={(checked) => updateFormData({ twoFactorEnabled: checked })}
          />
        </div>
      </div>

      <div className="space-y-4">
        <button
          type="button"
          aria-expanded={isExpanded}
          aria-controls="setup-more-options"
          onClick={() => setShowMore(!isExpanded)}
          className="ae-hit-target inline-flex items-center gap-1.5 rounded-[var(--ae-radius-xs)] text-[0.8125rem] font-medium leading-5 text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]"
        >
          <ChevronDown
            size={15}
            strokeWidth={1.5}
            aria-hidden="true"
            className={cn(
              'transition-transform duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
              isExpanded ? undefined : '-rotate-90',
            )}
          />
          More options
        </button>

        {isExpanded ? (
          <div id="setup-more-options" className="space-y-4">
            <Field
              id="siteDescription"
              label="Description"
              hint="Shown under the name on the sign-in page"
              value={formData.siteDescription}
              onChange={(e) => updateFormData({ siteDescription: e.target.value })}
            />
            <div className="grid items-start gap-4 sm:grid-cols-2">
              <Field
                id="sessionTimeout"
                label="Sign out after (minutes)"
                type="number"
                min={SESSION_TIMEOUT_RANGE.min}
                max={SESSION_TIMEOUT_RANGE.max}
                hint="Time without the panel open"
                value={Number.isNaN(formData.sessionTimeout) ? '' : formData.sessionTimeout}
                onChange={(e) => updateFormData({ sessionTimeout: e.target.valueAsNumber })}
                error={errors.sessionTimeout}
              />
              <Field
                id="maxLoginAttempts"
                label="Wrong passwords allowed"
                type="number"
                min={LOGIN_ATTEMPTS_RANGE.min}
                max={LOGIN_ATTEMPTS_RANGE.max}
                hint="Then the account is locked for a while"
                value={Number.isNaN(formData.maxLoginAttempts) ? '' : formData.maxLoginAttempts}
                onChange={(e) => updateFormData({ maxLoginAttempts: e.target.valueAsNumber })}
                error={errors.maxLoginAttempts}
              />
            </div>
          </div>
        ) : null}
      </div>
    </div>
  )
}
