import { useState } from 'react'
import { Eye, EyeOff } from 'lucide-react'
import { Field } from '@/ui'
import type { SetupData } from '@/types/setup'
import { generateSetupPassword, type SetupErrors } from './setup-validation'
import { StepHeading } from './step-heading'

interface AccountStepProps {
  formData: Pick<SetupData, 'adminUsername' | 'adminEmail' | 'adminPassword'>
  updateFormData: (data: Partial<SetupData>) => void
  errors: SetupErrors
}

export function AccountStep({ formData, updateFormData, errors }: AccountStepProps) {
  const [showPassword, setShowPassword] = useState(false)
  const [isGenerated, setIsGenerated] = useState(false)

  const generatePassword = () => {
    updateFormData({ adminPassword: generateSetupPassword() })
    setShowPassword(true)
    setIsGenerated(true)
  }

  return (
    <div className="space-y-5">
      <StepHeading
        title="Create your account"
        description="This is the administrator. You can add more people later."
      />

      <div className="space-y-4">
        <Field
          id="adminUsername"
          label="Username"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          autoFocus
          value={formData.adminUsername}
          onChange={(e) => updateFormData({ adminUsername: e.target.value })}
          error={errors.adminUsername}
        />

        <Field
          id="adminEmail"
          label="Email"
          type="email"
          autoComplete="email"
          placeholder="you@example.com"
          hint="You can sign in with your username or your email"
          value={formData.adminEmail}
          onChange={(e) => updateFormData({ adminEmail: e.target.value })}
          error={errors.adminEmail}
        />

        <div className="relative">
          <Field
            id="adminPassword"
            label="Password"
            type={showPassword ? 'text' : 'password'}
            autoComplete="new-password"
            autoCapitalize="none"
            spellCheck={false}
            hint={
              isGenerated
                ? 'Save it in your password manager. You will see it once more at the end.'
                : 'At least 8 characters'
            }
            value={formData.adminPassword}
            onChange={(e) => {
              setIsGenerated(false)
              updateFormData({ adminPassword: e.target.value })
            }}
            error={errors.adminPassword}
            className={showPassword ? 'pr-10 font-mono' : 'pr-10'}
            trailingAdornment={
              <button
                type="button"
                aria-label={showPassword ? 'Hide password' : 'Show password'}
                aria-pressed={showPassword}
                onClick={() => setShowPassword((shown) => !shown)}
                className="ae-hit-target -mr-1.5 inline-flex h-7 w-7 items-center justify-center rounded-[var(--ae-radius-xs)] hover:text-[var(--ae-text-primary)]"
              >
                {showPassword ? (
                  <EyeOff size={16} strokeWidth={1.5} aria-hidden="true" />
                ) : (
                  <Eye size={16} strokeWidth={1.5} aria-hidden="true" />
                )}
              </button>
            }
          />
          <button
            type="button"
            onClick={generatePassword}
            className="absolute top-0 right-0 rounded-[var(--ae-radius-xs)] text-[0.8125rem] font-medium leading-5 text-[var(--ae-accent)] underline-offset-2 hover:underline"
          >
            Generate one for me
          </button>
        </div>
      </div>
    </div>
  )
}
