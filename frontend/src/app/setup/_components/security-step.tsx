import { Smartphone } from 'lucide-react'
import { DEFAULT_SECURITY } from '@aelion/shared'
import { Field, SwitchControl, Tag } from '@/ui'
import type { SetupData } from '@/types/setup'
import { SetupDocsLink } from './setup-docs'

interface SecurityStepProps {
  formData: Pick<
    SetupData,
    | 'allowRegistration'
    | 'requireEmailVerification'
    | 'twoFactorEnabled'
    | 'sessionTimeout'
    | 'maxLoginAttempts'
  >
  updateFormData: (data: Partial<SetupData>) => void
}

export function SecurityStep({ formData, updateFormData }: SecurityStepProps) {
  return (
    <div className="space-y-4">
      <div className="space-y-1.5">
        <h2 className="text-[1.125rem] font-medium leading-6 tracking-[-0.015em] text-[var(--ae-text-primary)]">
          Security
        </h2>
        <p className="text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">
          Defaults for registration, sessions, and authentication on this panel
        </p>
        <SetupDocsLink step="security" />
      </div>

      <div className="space-y-2.5">
        <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-2.5">
          <SwitchControl
            id="allowRegistration"
            label="Allow user registration"
            description="Users can create their own accounts"
            checked={formData.allowRegistration}
            onCheckedChange={(checked) => updateFormData({ allowRegistration: checked })}
          />
        </div>

        <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-2.5">
          <SwitchControl
            id="requireEmailVerification"
            label="Require email verification"
            description="Verify email before granting access"
            checked={formData.requireEmailVerification}
            onCheckedChange={(checked) => updateFormData({ requireEmailVerification: checked })}
          />
        </div>

        <div className="flex items-center justify-between gap-3 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-2.5">
          <div className="flex flex-col gap-0.5">
            <div className="flex items-center gap-2">
              <label
                htmlFor="twoFactorEnabled"
                className="cursor-pointer text-[var(--ae-type-body)] font-medium leading-5 text-[var(--ae-text-primary)]"
              >
                Two-factor authentication
              </label>
              <Tag tone="neutral">Recommended</Tag>
            </div>
            <p className="flex items-center gap-1 text-[0.75rem] leading-4 text-[var(--ae-text-muted)]">
              <Smartphone size={13} strokeWidth={1.5} aria-hidden="true" />
              <span>Enable TOTP-based 2FA for accounts</span>
            </p>
          </div>
          <SwitchControl
            id="twoFactorEnabled"
            checked={formData.twoFactorEnabled}
            onCheckedChange={(checked) => updateFormData({ twoFactorEnabled: checked })}
          />
        </div>

        <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-3">
          <Field
            id="sessionTimeout"
            label="Session timeout (minutes)"
            type="number"
            min="1"
            max="525600"
            value={formData.sessionTimeout}
            onChange={(e) =>
              updateFormData({
                sessionTimeout:
                  Number.parseInt(e.target.value, 10) || DEFAULT_SECURITY.sessionTimeout,
              })
            }
            hint={`Signs users out after this long without an open dashboard (default: ${DEFAULT_SECURITY.sessionTimeout})`}
          />
        </div>

        <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3.5 py-3">
          <Field
            id="maxLoginAttempts"
            label="Max login attempts"
            type="number"
            min="3"
            max="20"
            value={formData.maxLoginAttempts}
            onChange={(e) =>
              updateFormData({
                maxLoginAttempts:
                  Number.parseInt(e.target.value, 10) || DEFAULT_SECURITY.maxLoginAttempts,
              })
            }
            hint={`Failed attempts before lockout (default: ${DEFAULT_SECURITY.maxLoginAttempts})`}
          />
        </div>
      </div>
    </div>
  )
}
