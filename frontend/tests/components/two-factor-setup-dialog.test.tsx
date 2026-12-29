import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen } from '@testing-library/react'
import { TwoFactorSetupDialog } from '@/components/two-factor-setup-dialog'
import { useAuthStore } from '@/stores/auth'
import { renderWithProviders } from '../utils/render'
import { testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'

vi.mock('next/image', () => ({
  default: (props: Record<string, unknown>) => (
    // eslint-disable-next-line @next/next/no-img-element
    <img alt={String(props.alt ?? '')} src={String(props.src ?? '')} />
  ),
}))

describe('TwoFactorSetupDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()
  const writeText = vi.fn()

  beforeEach(() => {
    vi.clearAllMocks()
    Object.assign(navigator, { clipboard: { writeText } })
    document.elementFromPoint = vi.fn(() => null)
    useAuthStore.setState({
      user: { ...testUser, twoFactorEnabled: false },
      isAuthenticated: true,
      requiresTwoFactorSetup: true,
    })
  })

  it('walks through setup -> verify -> backup codes and updates auth store', async () => {
    apiMocks.post
      .mockRejectedValueOnce({ response: { data: { error: { message: 'Init failed' } } } })
      .mockResolvedValueOnce({
        data: {
          data: {
            secret: 'JBSWY3DPEHPK3PXP',
            qrCodeUrl: 'data:image/png;base64,AAA',
            backupCodes: ['CODE-1111', 'CODE-2222'],
          },
        },
      })
      .mockRejectedValueOnce({ response: { data: { error: { message: 'Wrong TOTP' } } } })
      .mockResolvedValueOnce({ data: { success: true } })

    const onOpenChange = vi.fn()
    const onSuccess = vi.fn()

    renderWithProviders(
      <TwoFactorSetupDialog open onOpenChange={onOpenChange} onSuccess={onSuccess} />,
    )

    // First setup fails and shows alert
    fireEvent.click(screen.getByRole('button', { name: /Continue Setup/i }))
    expect(await screen.findByText('Init failed')).toBeInTheDocument()

    // Second setup succeeds and transitions to verify step
    fireEvent.click(screen.getByRole('button', { name: /Continue Setup/i }))
    expect(await screen.findByText('Verify Your Authenticator')).toBeInTheDocument()
    expect(screen.getByText('••••••••••••••••')).toBeInTheDocument()

    // Toggle secret visibility & copy secret
    fireEvent.click(screen.getByRole('button', { name: /Show setup secret/i }))
    expect(screen.getByText('JBSWY3DPEHPK3PXP')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Copy setup secret/i }))
    expect(writeText).toHaveBeenCalledWith('JBSWY3DPEHPK3PXP')

    // Enter wrong 6-digit code -> auto-submits and shows error
    const otpInput = document.querySelector('input[autocomplete="one-time-code"]') as HTMLInputElement
    fireEvent.change(otpInput, { target: { value: '000000' } })
    expect(await screen.findByText('Wrong TOTP')).toBeInTheDocument()

    // Enter valid 6-digit code -> verifies and advances to backup codes step
    fireEvent.change(otpInput, { target: { value: '123456' } })
    expect(await screen.findByText('Save Your Backup Codes')).toBeInTheDocument()
    expect(screen.getByText('CODE-1111')).toBeInTheDocument()
    expect(useAuthStore.getState().user?.twoFactorEnabled).toBe(true)
    expect(useAuthStore.getState().requiresTwoFactorSetup).toBe(false)
    expect(toastMocks.success).toHaveBeenCalledWith('Two-factor authentication enabled')

    // Copy backup codes and close
    fireEvent.click(screen.getByRole('button', { name: /Copy All Codes/i }))
    expect(writeText).toHaveBeenCalledWith('CODE-1111\nCODE-2222')
    expect(await screen.findByText('Copied')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Saved My Codes/i }))
    expect(onSuccess).toHaveBeenCalledTimes(1)
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})
