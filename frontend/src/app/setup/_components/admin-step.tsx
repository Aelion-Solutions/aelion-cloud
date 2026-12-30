import { Shield } from 'lucide-react'
import { Field, SwitchControl } from '@/ui'
import type { SetupData } from '@/types/setup'
import { isValidSetupEmail } from '@aelion/shared'
import { SetupDocsLink } from './setup-docs'

interface AdminStepProps {
  formData: Pick<SetupData, 'adminUsername' | 'adminEmail' | 'adminPassword'>
  updateFormData: (data: Partial<SetupData>) => void
  useCustomPassword: boolean
  setUseCustomPassword: (value: boolean) => void
  confirmPassword: string
  setConfirmPassword: (value: string) => void
}

export function AdminStep({
  formData,
  updateFormData,
  useCustomPassword,
  setUseCustomPassword,
  confirmPassword,
  setConfirmPassword,
}: AdminStepProps) {
  const passwordMismatch =
    Boolean(confirmPassword) && formData.adminPassword !== confirmPassword

  return (
    <div className="space-y-4">
      <div className="space-y-1.5">
        <h2 className="text-[1.125rem] font-medium leading-6 tracking-[-0.015em] text-[var(--ae-text-primary)]">
          Admin account
        </h2>
        <p className="text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">
          Create the first operator account for this panel
        </p>
        <SetupDocsLink step="admin" />
      </div>

      <div className="space-y-3.5">
        <Field
          id="adminUsername"
          label="Username"
          placeholder="admin"
          hint="Used for panel login"
          value={formData.adminUsername}
          onChange={(e) => updateFormData({ adminUsername: e.target.value })}
        />

        <Field
          id="adminEmail"
          label="Email"
          type="email"
          placeholder="admin@example.com"
          hint="Recovery and notifications"
          value={formData.adminEmail}
          onChange={(e) => updateFormData({ adminEmail: e.target.value })}
          error={
            formData.adminEmail && !isValidSetupEmail(formData.adminEmail)
              ? 'Enter an address like admin@example.com'
              : undefined
          }
        />

        <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-2.5">
          <SwitchControl
            id="useCustomPassword"
            label="Custom password"
            description="Off auto-generates a 20-character password (recommended)"
            checked={useCustomPassword}
            onCheckedChange={setUseCustomPassword}
          />
        </div>

        {useCustomPassword ? (
          <>
            <Field
              id="adminPassword"
              label="Password"
              type="password"
              placeholder="Enter password"
              hint="Minimum 8 characters"
              value={formData.adminPassword}
              onChange={(e) => updateFormData({ adminPassword: e.target.value })}
            />

            <Field
              id="confirmPassword"
              label="Confirm password"
              type="password"
              placeholder="Confirm password"
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              error={passwordMismatch ? 'Passwords do not match' : undefined}
            />
          </>
        ) : (
          <div className="flex items-start gap-2.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-2.5">
            <Shield
              size={15}
              strokeWidth={1.5}
              className="mt-0.5 shrink-0 text-[var(--ae-text-muted)]"
              aria-hidden="true"
            />
            <div className="space-y-0.5">
              <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                Auto-generated password
              </p>
              <p className="text-[0.75rem] leading-4 text-[var(--ae-text-secondary)]">
                A 20-character password will be shown on the final screen — copy it before leaving
              </p>
            </div>
          </div>
        )}
      </div>
    </div>
  )
}
